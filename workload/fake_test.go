package workload

import (
	"context"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	sdtypes "github.com/aws/aws-sdk-go-v2/service/servicediscovery/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// fake stands in for AWS. It keeps no state: it records each call and what
// was asked, answers with the error a test set for the call, and otherwise
// with just enough for the next step to go on. A trial's logic is the
// order of its calls, and that is what the tests look at.
type fake struct {
	calls []string
	asked map[string]any
	fail  map[string]error
	// on runs as the call it names arrives, before the call is answered.
	on map[string]func()
	// cancelled notes a call that arrived with its context cancelled.
	cancelled []string
	// cluster is the status of the cluster that is already there, if any.
	cluster string
	// operation is how Cloud Map's operations end; empty is success.
	operation sdtypes.OperationStatus
	// namespace is the name of the namespace that is read, and
	// namespaceARN its ARN.
	namespace, namespaceARN string
	// services is how many services the namespace holds, from the look
	// after servicesLate. drains is how many looks a deleted service is
	// still draining for.
	services                   int32
	servicesLate, drains       int
	namespaceLooks, drainLooks int
	pages                      []map[string]string
	// looks counts the looks at a task; it is running at the first and
	// has stopped at the second, unless neverStops, and once it is asked
	// to stop.
	looks       int
	neverStops  bool
	askedToStop bool
	// task is how the task ended, and noTask ECS's reason for starting none.
	task   ecstypes.Task
	noTask string
	// printed is what the task wrote to its log; nil is no log stream.
	// It is read pageSize lines at a time, or all at once if that is zero.
	printed  []string
	pageSize int
	// missing is how many looks at a task ECS answers with none.
	missing int
}

func code(c string) error { return &smithy.GenericAPIError{Code: c, Message: "as AWS says it"} }

func (f *fake) call(ctx context.Context, name string, in any) error {
	f.calls = append(f.calls, name)
	f.asked[name] = in
	if ctx.Err() != nil {
		f.cancelled = append(f.cancelled, name)
	}
	if then := f.on[name]; then != nil {
		then()
	}
	return f.fail[name]
}

func booking(t *testing.T) (Workload, *fake) {
	t.Helper()
	app, err := contract.NewApplication("booking")
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{asked: map[string]any{}, fail: map[string]error{}, printed: []string{}}
	return Workload{
		App: app, Run: "ab12", ECS: f, Logs: f, Secrets: f, EC2: f, CloudMap: f, ELB: f,
		Pause: func(context.Context, time.Duration) error { return nil },
	}, f
}

func (f *fake) CreateLogGroup(ctx context.Context, in *cloudwatchlogs.CreateLogGroupInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.CreateLogGroupOutput, error) {
	return &cloudwatchlogs.CreateLogGroupOutput{}, f.call(ctx, "CreateLogGroup", in)
}

func (f *fake) PutRetentionPolicy(ctx context.Context, in *cloudwatchlogs.PutRetentionPolicyInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.PutRetentionPolicyOutput, error) {
	return &cloudwatchlogs.PutRetentionPolicyOutput{}, f.call(ctx, "PutRetentionPolicy", in)
}

func (f *fake) DeleteLogGroup(ctx context.Context, in *cloudwatchlogs.DeleteLogGroupInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DeleteLogGroupOutput, error) {
	return &cloudwatchlogs.DeleteLogGroupOutput{}, f.call(ctx, "DeleteLogGroup", in)
}

func (f *fake) CreateSecret(ctx context.Context, in *secretsmanager.CreateSecretInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.CreateSecretOutput, error) {
	return &secretsmanager.CreateSecretOutput{}, f.call(ctx, "CreateSecret", in)
}

func (f *fake) PutSecretValue(ctx context.Context, in *secretsmanager.PutSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error) {
	return &secretsmanager.PutSecretValueOutput{}, f.call(ctx, "PutSecretValue", in)
}

func (f *fake) DeleteSecret(ctx context.Context, in *secretsmanager.DeleteSecretInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.DeleteSecretOutput, error) {
	return &secretsmanager.DeleteSecretOutput{}, f.call(ctx, "DeleteSecret", in)
}

func (f *fake) CreateSecurityGroup(ctx context.Context, in *ec2.CreateSecurityGroupInput, _ ...func(*ec2.Options)) (*ec2.CreateSecurityGroupOutput, error) {
	return &ec2.CreateSecurityGroupOutput{GroupId: aws.String("sg-1")}, f.call(ctx, "CreateSecurityGroup", in)
}

func (f *fake) AuthorizeSecurityGroupIngress(ctx context.Context, in *ec2.AuthorizeSecurityGroupIngressInput, _ ...func(*ec2.Options)) (*ec2.AuthorizeSecurityGroupIngressOutput, error) {
	return &ec2.AuthorizeSecurityGroupIngressOutput{}, f.call(ctx, "AuthorizeSecurityGroupIngress", in)
}

func (f *fake) DeleteSecurityGroup(ctx context.Context, in *ec2.DeleteSecurityGroupInput, _ ...func(*ec2.Options)) (*ec2.DeleteSecurityGroupOutput, error) {
	return &ec2.DeleteSecurityGroupOutput{}, f.call(ctx, "DeleteSecurityGroup", in)
}

func (f *fake) CreateHttpNamespace(ctx context.Context, in *servicediscovery.CreateHttpNamespaceInput, _ ...func(*servicediscovery.Options)) (*servicediscovery.CreateHttpNamespaceOutput, error) {
	return &servicediscovery.CreateHttpNamespaceOutput{OperationId: aws.String("create")}, f.call(ctx, "CreateHttpNamespace", in)
}

func (f *fake) GetNamespace(ctx context.Context, in *servicediscovery.GetNamespaceInput, _ ...func(*servicediscovery.Options)) (*servicediscovery.GetNamespaceOutput, error) {
	return &servicediscovery.GetNamespaceOutput{Namespace: &sdtypes.Namespace{Name: aws.String(f.namespace), Arn: aws.String(f.namespaceARN), ServiceCount: f.counted()}}, f.call(ctx, "GetNamespace", in)
}

func (f *fake) DeleteNamespace(ctx context.Context, in *servicediscovery.DeleteNamespaceInput, _ ...func(*servicediscovery.Options)) (*servicediscovery.DeleteNamespaceOutput, error) {
	return &servicediscovery.DeleteNamespaceOutput{OperationId: aws.String("delete")}, f.call(ctx, "DeleteNamespace", in)
}

// GetOperation answers that the operation is still going the first time it
// is asked about one, and how it ended the second.
func (f *fake) GetOperation(ctx context.Context, in *servicediscovery.GetOperationInput, _ ...func(*servicediscovery.Options)) (*servicediscovery.GetOperationOutput, error) {
	first := f.asked["GetOperation"] == nil || *f.asked["GetOperation"].(*servicediscovery.GetOperationInput).OperationId != *in.OperationId
	if err := f.call(ctx, "GetOperation", in); err != nil {
		return nil, err
	}
	status := f.operation
	if status == "" {
		status = sdtypes.OperationStatusSuccess
	}
	if first && status != sdtypes.OperationStatusPending {
		status = sdtypes.OperationStatusSubmitted
	}
	return &servicediscovery.GetOperationOutput{Operation: &sdtypes.Operation{
		Status: status, ErrorMessage: aws.String("as Cloud Map says it"), Targets: map[string]string{"NAMESPACE": "ns-1"},
	}}, nil
}

func (f *fake) CreateTargetGroup(ctx context.Context, in *elb.CreateTargetGroupInput, _ ...func(*elb.Options)) (*elb.CreateTargetGroupOutput, error) {
	return &elb.CreateTargetGroupOutput{TargetGroups: []elbtypes.TargetGroup{{TargetGroupArn: aws.String("arn:group")}}}, f.call(ctx, "CreateTargetGroup", in)
}

func (f *fake) DeleteTargetGroup(ctx context.Context, in *elb.DeleteTargetGroupInput, _ ...func(*elb.Options)) (*elb.DeleteTargetGroupOutput, error) {
	return &elb.DeleteTargetGroupOutput{}, f.call(ctx, "DeleteTargetGroup", in)
}

func (f *fake) CreateRule(ctx context.Context, in *elb.CreateRuleInput, _ ...func(*elb.Options)) (*elb.CreateRuleOutput, error) {
	return &elb.CreateRuleOutput{Rules: []elbtypes.Rule{{RuleArn: aws.String("arn:rule")}}}, f.call(ctx, "CreateRule", in)
}

func (f *fake) DeleteRule(ctx context.Context, in *elb.DeleteRuleInput, _ ...func(*elb.Options)) (*elb.DeleteRuleOutput, error) {
	return &elb.DeleteRuleOutput{}, f.call(ctx, "DeleteRule", in)
}

func (f *fake) GetParametersByPath(ctx context.Context, in *ssm.GetParametersByPathInput, _ ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error) {
	page := len(f.calls)
	if err := f.call(ctx, "GetParametersByPath", in); err != nil {
		return nil, err
	}
	out := &ssm.GetParametersByPathOutput{}
	for name, value := range f.pages[page] {
		out.Parameters = append(out.Parameters, ssmtypes.Parameter{Name: aws.String(name), Value: aws.String(value)})
	}
	if page+1 < len(f.pages) {
		out.NextToken = aws.String("more")
	}
	return out, nil
}
