// Package workload tries what an application's role may do in the account
// it deploys to. Each trial makes one of the application's own things,
// named or tagged as the contract package says, and removes it again. What
// it reports is AWS's answer: allowed or refused.
//
// It is for checking a role before an application's first deployment, and
// for nothing else. It keeps nothing in place and is no way to deploy: an
// application's real resources are made by its own deployment tool.
//
// A trial is run as the application's own role to see that it is allowed
// its own, and with another application's name to see that it is refused
// another's.
//
// AWS is reached through the small interfaces in this file, so that every
// test runs without it.
package workload

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// The parts of AWS's clients that this package uses.
type (
	ECS interface {
		DescribeClusters(context.Context, *ecs.DescribeClustersInput, ...func(*ecs.Options)) (*ecs.DescribeClustersOutput, error)
		CreateCluster(context.Context, *ecs.CreateClusterInput, ...func(*ecs.Options)) (*ecs.CreateClusterOutput, error)
		DeleteCluster(context.Context, *ecs.DeleteClusterInput, ...func(*ecs.Options)) (*ecs.DeleteClusterOutput, error)
	}
	Logs interface {
		CreateLogGroup(context.Context, *cloudwatchlogs.CreateLogGroupInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.CreateLogGroupOutput, error)
		PutRetentionPolicy(context.Context, *cloudwatchlogs.PutRetentionPolicyInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.PutRetentionPolicyOutput, error)
		DeleteLogGroup(context.Context, *cloudwatchlogs.DeleteLogGroupInput, ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DeleteLogGroupOutput, error)
	}
	Secrets interface {
		CreateSecret(context.Context, *secretsmanager.CreateSecretInput, ...func(*secretsmanager.Options)) (*secretsmanager.CreateSecretOutput, error)
		PutSecretValue(context.Context, *secretsmanager.PutSecretValueInput, ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error)
		DeleteSecret(context.Context, *secretsmanager.DeleteSecretInput, ...func(*secretsmanager.Options)) (*secretsmanager.DeleteSecretOutput, error)
	}
	EC2 interface {
		CreateSecurityGroup(context.Context, *ec2.CreateSecurityGroupInput, ...func(*ec2.Options)) (*ec2.CreateSecurityGroupOutput, error)
		AuthorizeSecurityGroupIngress(context.Context, *ec2.AuthorizeSecurityGroupIngressInput, ...func(*ec2.Options)) (*ec2.AuthorizeSecurityGroupIngressOutput, error)
		DeleteSecurityGroup(context.Context, *ec2.DeleteSecurityGroupInput, ...func(*ec2.Options)) (*ec2.DeleteSecurityGroupOutput, error)
	}
	CloudMap interface {
		CreateHttpNamespace(context.Context, *servicediscovery.CreateHttpNamespaceInput, ...func(*servicediscovery.Options)) (*servicediscovery.CreateHttpNamespaceOutput, error)
		DeleteNamespace(context.Context, *servicediscovery.DeleteNamespaceInput, ...func(*servicediscovery.Options)) (*servicediscovery.DeleteNamespaceOutput, error)
		GetOperation(context.Context, *servicediscovery.GetOperationInput, ...func(*servicediscovery.Options)) (*servicediscovery.GetOperationOutput, error)
	}
	ELB interface {
		CreateTargetGroup(context.Context, *elb.CreateTargetGroupInput, ...func(*elb.Options)) (*elb.CreateTargetGroupOutput, error)
		DeleteTargetGroup(context.Context, *elb.DeleteTargetGroupInput, ...func(*elb.Options)) (*elb.DeleteTargetGroupOutput, error)
		CreateRule(context.Context, *elb.CreateRuleInput, ...func(*elb.Options)) (*elb.CreateRuleOutput, error)
		DeleteRule(context.Context, *elb.DeleteRuleInput, ...func(*elb.Options)) (*elb.DeleteRuleOutput, error)
	}
)

// Workload is one application in one account, and the clients that reach
// the account as the role being tried.
type Workload struct {
	App      contract.Application
	ECS      ECS
	Logs     Logs
	Secrets  Secrets
	EC2      EC2
	CloudMap CloudMap
	ELB      ELB
	// Run marks what this Workload's trials make, in place of four
	// characters drawn at random for each trial. A test sets it.
	Run string
	// Pause waits between two looks at something AWS is still doing. Nil
	// waits for real; a test hands in one that doesn't.
	Pause func(context.Context, time.Duration) error
}

// mark tells one trial's things from another's. It is four characters, so
// that it fits after the longest application name in a target group's 32.
var mark = regexp.MustCompile(`^[a-z0-9]{4}$`)

// own returns the mark of one trial: the Workload's Run, or four characters
// drawn at random.
//
// Everything a trial makes, except the cluster, carries the mark in its
// name. Two trials that overlap then never make the same thing, so neither
// removes the other's, and no trial takes a name an application uses.
func (w Workload) own() (string, error) {
	if w.Run != "" {
		if !mark.MatchString(w.Run) {
			return "", fmt.Errorf("the run's mark %q isn't four lowercase letters or digits", w.Run)
		}
		return w.Run, nil
	}
	// Four of 32 characters: about a million marks. Two trials that draw
	// the same one would share a name, which is why a caller that can keep
	// one application's trials from overlapping should.
	return strings.ToLower(rand.Text())[:4], nil
}

// Outcome is AWS's answer to one trial.
type Outcome struct {
	// Thing is what was tried, such as "log group /booking/try".
	Thing string
	// Refused is the step AWS refused and its reason in AWS's words. It is
	// empty when every step was allowed.
	Refused string
}

// Allowed says whether AWS allowed every step of the trial.
func (o Outcome) Allowed() bool { return o.Refused == "" }

// step is one call of a trial. undo takes back what do made, and is nil
// for a step that leaves nothing of its own behind.
type step struct {
	what string
	do   func(context.Context) error
	undo func(context.Context) error
}

// cleanup is how long a trial may take to remove what it made.
const cleanup = 2 * time.Minute

// try runs a trial's steps in order and then takes them back, last first.
//
// A step that AWS refuses ends the trial with that as its outcome. Any
// other failure is an error. Either way, what the earlier steps made is
// removed, also when the run was cancelled in the meantime: a trial leaves
// nothing behind. If something can't be removed, that is an error that
// names it, whatever the outcome.
func try(ctx context.Context, thing string, steps ...step) (Outcome, error) {
	outcome := Outcome{Thing: thing}
	var failed error
	done := 0
	for ; done < len(steps) && failed == nil; done++ {
		if err := steps[done].do(ctx); Refused(err) {
			outcome.Refused = steps[done].what + ": " + Reason(err)
			break
		} else if err != nil {
			failed = fmt.Errorf("%s: %s: %w", thing, steps[done].what, err)
			break
		}
	}
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanup)
	defer cancel()
	for i := done - 1; i >= 0; i-- {
		if steps[i].undo == nil {
			continue
		}
		if err := steps[i].undo(after); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: it was made and is still there; undoing %q failed: %w", thing, steps[i].what, err))
		}
	}
	return outcome, failed
}

func (w Workload) pause(ctx context.Context, d time.Duration) error {
	if w.Pause != nil {
		return w.Pause(ctx, d)
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
