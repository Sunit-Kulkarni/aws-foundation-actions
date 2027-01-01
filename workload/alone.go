package workload

import (
	"context"
	"errors"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// The trials in this file each try one creation by itself. They are for a
// name that isn't the role's own, where a refusal is expected.
//
// A trial that takes several steps stops at the first one AWS refuses, and
// says nothing of the steps after it. For another application's name that
// hides a permission: TryCluster is refused its look and never tries to
// make the cluster, and TryFrontDoor is refused its target group and never
// tries a rule on the shared listener. A role allowed either creation
// would pass unseen.

// trialTag marks a cluster as made by one trial.
const trialTag = "trial"

// TryClusterUnseen makes the cluster named after the application without
// looking for it first, and deletes it only if the trial can tell that it
// made it.
//
// Amazon ECS answers the making of a cluster that exists with that cluster.
// So the trial makes its own with a mark in a tag, and reads the tags of
// what ECS answers with: a cluster without the mark was there before, and
// is left as it is, which is an error that says so.
func (w Workload) TryClusterUnseen(ctx context.Context) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name, mine := w.App.Cluster(), false
	return try(ctx, "cluster "+name+", without a look",
		step{what: "make the cluster", do: func(ctx context.Context) error {
			made, err := w.ECS.CreateCluster(ctx, &ecs.CreateClusterInput{
				ClusterName: &name,
				Tags: []ecstypes.Tag{
					{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())},
					{Key: aws.String(trialTag), Value: &own},
				},
			})
			if err != nil {
				return err
			}
			if made.Cluster != nil {
				for _, tag := range made.Cluster.Tags {
					mine = mine || aws.ToString(tag.Key) == trialTag && aws.ToString(tag.Value) == own
				}
			}
			return nil
		}, undo: func(ctx context.Context) error {
			if !mine {
				return errors.New("ECS answered with a cluster that doesn't carry this trial's mark, so it may have been there before; it is left as it is")
			}
			_, err := w.ECS.DeleteCluster(ctx, &ecs.DeleteClusterInput{Cluster: &name})
			return err
		}},
	)
}

// TryRule puts a rule with the application's tag on the foundation's
// listener, by itself, and deletes it.
//
// A rule has to send somewhere, and the application has no target group to
// name: making one is another permission, tried by TryFrontDoor. So the
// rule names a target group that doesn't exist. AWS decides whether the
// caller may make the rule before it looks for the group: a caller that
// isn't allowed is refused, and one that is allowed is told the group isn't
// there, with nothing made. Both are answers. That order is AWS's, and
// isn't written down by it. It was seen on 1 January 2027: a role with no
// permission to make a rule was refused, for a target group that didn't
// exist and for one whose ARN was no ARN at all. If it were ever the other
// way round, a caller that isn't allowed would be reported as allowed,
// never the reverse.
func (w Workload) TryRule(ctx context.Context, listener string, priority int32) (Outcome, error) {
	// arn:aws:elasticloadbalancing:<region>:<account>:listener/...
	parts := strings.SplitN(listener, ":", 6)
	if len(parts) != 6 || !strings.HasPrefix(parts[5], "listener/") {
		return Outcome{}, errors.New("the listener is not the ARN of a listener")
	}
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name := w.App.Name() + "-try-" + own
	absent := strings.Join(parts[:5], ":") + ":targetgroup/" + name + "/0000000000000000"
	var rule *string
	return try(ctx, "rule for "+name+" on the shared listener",
		step{what: "put a rule on the listener", do: func(ctx context.Context) error {
			made, err := w.ELB.CreateRule(ctx, &elb.CreateRuleInput{
				ListenerArn: &listener, Priority: &priority,
				Conditions: []elbtypes.RuleCondition{{
					Field: aws.String("path-pattern"), PathPatternConfig: &elbtypes.PathPatternConditionConfig{Values: []string{"/" + name + "/*"}},
				}},
				Actions: []elbtypes.Action{{Type: elbtypes.ActionTypeEnumForward, TargetGroupArn: &absent}},
				Tags:    []elbtypes.Tag{{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())}},
			})
			if isCode(err, "TargetGroupNotFound") {
				return nil // allowed, and nothing was made
			}
			if err != nil {
				return err
			}
			if len(made.Rules) > 0 {
				rule = made.Rules[0].RuleArn
			}
			return nil
		}, undo: func(ctx context.Context) error {
			if rule == nil {
				return nil
			}
			_, err := w.ELB.DeleteRule(ctx, &elb.DeleteRuleInput{RuleArn: rule})
			return err
		}},
	)
}
