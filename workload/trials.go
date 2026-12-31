package workload

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ec2types "github.com/aws/aws-sdk-go-v2/service/ec2/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	sdtypes "github.com/aws/aws-sdk-go-v2/service/servicediscovery/types"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// TryCluster makes the application's ECS cluster and deletes it.
//
// The cluster is the one thing a trial makes under the name an application
// really uses: its role is allowed the cluster of its own name and no
// other. So the trial first looks for it, and if the cluster is there it
// is an error and nothing is touched. Amazon ECS would otherwise answer
// the create with the cluster that exists, and the trial would delete it.
//
// The look and the create are two calls, and AWS has no way to make them
// one. So this trial must not run twice at once for one application in one
// account, nor beside the application's first deployment: of two that both
// look before either creates, each takes the cluster for its own and one
// deletes it under the other. Whoever calls it keeps that from happening,
// as a workflow does with a concurrency group named after the application
// and the account. Every other trial is safe to overlap.
func (w Workload) TryCluster(ctx context.Context) (Outcome, error) {
	name := w.App.Cluster()
	return try(ctx, "cluster "+name,
		step{what: "look for it", do: func(ctx context.Context) error {
			found, err := w.ECS.DescribeClusters(ctx, &ecs.DescribeClustersInput{Clusters: []string{name}})
			if err != nil {
				return err
			}
			for _, cluster := range found.Clusters {
				if aws.ToString(cluster.Status) != "INACTIVE" {
					return errors.New("it is already there, so the application has deployed: a trial is for before that, and would delete it")
				}
			}
			return nil
		}},
		step{what: "make it", do: func(ctx context.Context) error {
			_, err := w.ECS.CreateCluster(ctx, &ecs.CreateClusterInput{
				ClusterName: &name,
				Tags:        []ecstypes.Tag{{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())}},
			})
			return err
		}, undo: func(ctx context.Context) error {
			_, err := w.ECS.DeleteCluster(ctx, &ecs.DeleteClusterInput{Cluster: &name})
			return err
		}},
	)
}

// TryLogGroup makes one of the application's log groups, sets how long it
// keeps, and deletes it.
func (w Workload) TryLogGroup(ctx context.Context) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name, err := w.App.LogGroup("try-" + own)
	if err != nil {
		return Outcome{}, err
	}
	return try(ctx, "log group "+name,
		step{what: "make it", do: func(ctx context.Context) error {
			_, err := w.Logs.CreateLogGroup(ctx, &cloudwatchlogs.CreateLogGroupInput{LogGroupName: &name, Tags: w.App.Tags()})
			return err
		}, undo: func(ctx context.Context) error {
			_, err := w.Logs.DeleteLogGroup(ctx, &cloudwatchlogs.DeleteLogGroupInput{LogGroupName: &name})
			return err
		}},
		step{what: "set how long it keeps", do: func(ctx context.Context) error {
			_, err := w.Logs.PutRetentionPolicy(ctx, &cloudwatchlogs.PutRetentionPolicyInput{LogGroupName: &name, RetentionInDays: aws.Int32(1)})
			return err
		}},
	)
}

// TrySecret makes one of the application's own secrets, gives it a value
// that is no secret, and deletes it at once, without the days Secrets
// Manager otherwise keeps a deleted secret.
func (w Workload) TrySecret(ctx context.Context) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name, err := w.App.Secret("try-" + own)
	if err != nil {
		return Outcome{}, err
	}
	return try(ctx, "secret "+name,
		step{what: "make it", do: func(ctx context.Context) error {
			_, err := w.Secrets.CreateSecret(ctx, &secretsmanager.CreateSecretInput{
				Name: &name, Description: aws.String("A trial of what the application's role may do. Safe to delete."),
			})
			return err
		}, undo: func(ctx context.Context) error {
			_, err := w.Secrets.DeleteSecret(ctx, &secretsmanager.DeleteSecretInput{SecretId: &name, ForceDeleteWithoutRecovery: aws.Bool(true)})
			return err
		}},
		step{what: "give it a value", do: func(ctx context.Context) error {
			_, err := w.Secrets.PutSecretValue(ctx, &secretsmanager.PutSecretValueInput{SecretId: &name, SecretString: aws.String("not a secret")})
			return err
		}},
	)
}

// TrySecurityGroup makes a security group in the VPC with the
// application's tag, lets its own members reach each other on one port,
// and deletes it. The tag is put on as the group is made: without it the
// application's role can neither make a group nor change one.
func (w Workload) TrySecurityGroup(ctx context.Context, vpc string) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name := w.App.Name() + "-try-" + own
	var id *string
	return try(ctx, "security group "+name,
		step{what: "make it", do: func(ctx context.Context) error {
			made, err := w.EC2.CreateSecurityGroup(ctx, &ec2.CreateSecurityGroupInput{
				GroupName: &name, VpcId: &vpc,
				Description: aws.String("A trial of what the application's role may do. Safe to delete."),
				TagSpecifications: []ec2types.TagSpecification{{
					ResourceType: ec2types.ResourceTypeSecurityGroup,
					Tags: []ec2types.Tag{
						{Key: aws.String("Name"), Value: &name},
						{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())},
					},
				}},
			})
			if err != nil {
				return err
			}
			id = made.GroupId
			return nil
		}, undo: func(ctx context.Context) error {
			_, err := w.EC2.DeleteSecurityGroup(ctx, &ec2.DeleteSecurityGroupInput{GroupId: id})
			return err
		}},
		step{what: "let its own members in", do: func(ctx context.Context) error {
			_, err := w.EC2.AuthorizeSecurityGroupIngress(ctx, &ec2.AuthorizeSecurityGroupIngressInput{
				GroupId: id,
				IpPermissions: []ec2types.IpPermission{{
					IpProtocol: aws.String("tcp"), FromPort: aws.Int32(8080), ToPort: aws.Int32(8080),
					UserIdGroupPairs: []ec2types.UserIdGroupPair{{GroupId: id}},
				}},
			})
			return err
		}},
	)
}

// TryNamespace makes a Cloud Map namespace with the application's tag and
// deletes it. It is an HTTP namespace, the kind ECS Service Connect uses,
// which makes no DNS zone and costs nothing.
//
// Cloud Map makes a namespace in its own time and names it only when it
// has. If the wait for that fails, the namespace may be there with an ID
// this trial never learned: that is an error that says so.
func (w Workload) TryNamespace(ctx context.Context) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name := w.App.Name() + "-try-" + own
	var operation *string
	var id string
	notMade := false
	return try(ctx, "namespace "+name,
		step{what: "make it", do: func(ctx context.Context) error {
			started, err := w.CloudMap.CreateHttpNamespace(ctx, &servicediscovery.CreateHttpNamespaceInput{
				Name: &name, Description: aws.String("A trial of what the application's role may do. Safe to delete."),
				Tags: []sdtypes.Tag{{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())}},
			})
			if err != nil {
				return err
			}
			operation = started.OperationId
			return nil
		}, undo: func(ctx context.Context) error {
			if notMade {
				return nil
			}
			if id == "" {
				return errors.New("its ID was never learned from Cloud Map; look for it by name")
			}
			started, err := w.CloudMap.DeleteNamespace(ctx, &servicediscovery.DeleteNamespaceInput{Id: &id})
			if err != nil {
				return err
			}
			_, err = w.finished(ctx, started.OperationId)
			return err
		}},
		step{what: "wait for it", do: func(ctx context.Context) error {
			var err error
			id, err = w.finished(ctx, operation)
			notMade = errors.Is(err, errOperationFailed)
			return err
		}},
	)
}

// errOperationFailed says that Cloud Map gave up on an operation, so what
// it was to make isn't there.
var errOperationFailed = errors.New("its operation failed")

// finished waits for one of Cloud Map's operations and returns the ID of
// the namespace it was about.
func (w Workload) finished(ctx context.Context, operation *string) (string, error) {
	for range 60 {
		got, err := w.CloudMap.GetOperation(ctx, &servicediscovery.GetOperationInput{OperationId: operation})
		if err != nil {
			return "", err
		}
		if got.Operation == nil {
			return "", errors.New("its operation wasn't named by Cloud Map")
		}
		switch got.Operation.Status {
		case sdtypes.OperationStatusSuccess:
			return got.Operation.Targets[string(sdtypes.OperationTargetTypeNamespace)], nil
		case sdtypes.OperationStatusFail:
			return "", fmt.Errorf("%w: %s", errOperationFailed, aws.ToString(got.Operation.ErrorMessage))
		}
		if err := w.pause(ctx, 2*time.Second); err != nil {
			return "", err
		}
	}
	return "", errors.New("its operation hadn't finished after two minutes")
}

// TryFrontDoor makes one of the application's target groups in the VPC,
// puts a rule with the application's tag on the foundation's listener that
// sends to it, and deletes both.
//
// The rule matches one path that nothing serves, /<group's name>/*, so that no
// request is sent to the empty group while the rule is there. The priority
// must be one that no rule of the listener has: AWS refuses a second rule
// at a priority, which is an error here and changes nothing.
func (w Workload) TryFrontDoor(ctx context.Context, vpc, listener string, priority int32) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	// A target group's name has room for the mark alone after the longest
	// application name.
	name, err := w.App.TargetGroup(own)
	if err != nil {
		return Outcome{}, err
	}
	tags := []elbtypes.Tag{{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())}}
	var group, rule *string
	return try(ctx, "target group "+name+" and its rule",
		step{what: "make the target group", do: func(ctx context.Context) error {
			made, err := w.ELB.CreateTargetGroup(ctx, &elb.CreateTargetGroupInput{
				Name: &name, VpcId: &vpc, Port: aws.Int32(8080),
				Protocol: elbtypes.ProtocolEnumHttp, TargetType: elbtypes.TargetTypeEnumIp, IpAddressType: elbtypes.TargetGroupIpAddressTypeEnumIpv6,
				Tags: tags,
			})
			if err != nil {
				return err
			}
			if len(made.TargetGroups) == 0 {
				return errors.New("AWS made it and named none")
			}
			group = made.TargetGroups[0].TargetGroupArn
			return nil
		}, undo: func(ctx context.Context) error {
			_, err := w.ELB.DeleteTargetGroup(ctx, &elb.DeleteTargetGroupInput{TargetGroupArn: group})
			return err
		}},
		step{what: "put a rule on the listener", do: func(ctx context.Context) error {
			made, err := w.ELB.CreateRule(ctx, &elb.CreateRuleInput{
				ListenerArn: &listener, Priority: &priority,
				Conditions: []elbtypes.RuleCondition{{
					Field: aws.String("path-pattern"), PathPatternConfig: &elbtypes.PathPatternConditionConfig{Values: []string{"/" + name + "/*"}},
				}},
				Actions: []elbtypes.Action{{Type: elbtypes.ActionTypeEnumForward, TargetGroupArn: group}},
				Tags:    tags,
			})
			if err != nil {
				return err
			}
			if len(made.Rules) == 0 {
				return errors.New("AWS made it and named none")
			}
			rule = made.Rules[0].RuleArn
			return nil
		}, undo: func(ctx context.Context) error {
			_, err := w.ELB.DeleteRule(ctx, &elb.DeleteRuleInput{RuleArn: rule})
			return err
		}},
	)
}
