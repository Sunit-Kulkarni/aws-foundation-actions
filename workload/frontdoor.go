package workload

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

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
