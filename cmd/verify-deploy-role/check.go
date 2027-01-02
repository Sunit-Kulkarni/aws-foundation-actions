package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// other is the name the refusals are tried under: an application that the
// role isn't for. It mustn't start with the application's own name, or its
// things would match the patterns the role is allowed.
const other = "unowned"

// image names the container of the task definition that is registered. It
// is never pulled: registering runs nothing.
const image = "public.ecr.aws/docker/library/busybox:stable"

// check tries the application's own things, or with refusals the same
// things under another application's name, writes what became of each to
// the job's summary, and fails if any row came out other than expected.
func check(ctx context.Context, runner *gha.Runner, connect func(context.Context) (account, error), refusals bool) error {
	app, err := contract.NewApplication(runner.Getenv("APPLICATION"))
	if err != nil {
		return err
	}
	if app.Name() == other {
		return fmt.Errorf("application %q is the name the refusals are tried under", other)
	}
	priority := int64(49000)
	if given := runner.Getenv("RULE_PRIORITY"); given != "" {
		if priority, err = strconv.ParseInt(given, 10, 32); err != nil || priority < 1 || priority > 50000 {
			return fmt.Errorf("RULE_PRIORITY is %q: use a number from 1 to 50000", given)
		}
	}
	aws, err := connect(ctx)
	if err != nil {
		return err
	}
	if err := verify(ctx, runner, aws); err != nil {
		return err
	}
	found, err := read(ctx, aws, app)
	if err != nil {
		return err
	}
	found.priority = int32(priority) //nolint:gosec // checked above
	title, tried, expected := "Its own things", app, allowed
	if refusals {
		title, expected = "Another application's things", refused
		if tried, err = contract.NewApplication(other); err != nil {
			return err
		}
	}
	results := tryAll(ctx, rows(aws.trials(tried), found, expected))
	markdown, failed := report(title, results)
	return errors.Join(runner.Summary(markdown), failed, ctx.Err())
}

// rows are the trials of one application's things, each expected to be
// answered the same way, but for the namespace.
//
// The foundation makes an application's Cloud Map namespace, because a
// role can't be let make one with a tag and be kept to its own. So the
// application's role must be refused a namespace under its own name too,
// and of its own things it only reads the one the foundation made. Under
// either name it must be refused one without a tag as well: a refusal of
// a tagged one may be a refusal of the tagging alone.
//
// Of its own things it also makes a service with no tasks, once in its
// namespace with ECS Service Connect and once without. AWS doesn't say
// whether the first needs a permission in Cloud Map of the caller's. A
// third, in a namespace that isn't its own, must be refused: the role is
// held to its own namespace, or it could answer to another's names.
//
// Where a refusal is expected, each creation is tried by itself. A trial
// of several steps stops at the first that AWS refuses, so a refused look
// for a cluster would hide whether the cluster may be made, and a refused
// target group would hide whether a rule may be put on the shared listener.
func rows(w trials, found facts, expected expect) []row {
	cluster := row{"The ECS cluster", expected, w.TryCluster}
	if expected == refused {
		cluster = row{"The ECS cluster, made without a look", expected, w.TryClusterUnseen}
	}
	all := []row{
		cluster,
		{"A log group", expected, w.TryLogGroup},
		{"A secret", expected, w.TrySecret},
		{"A security group with its tag", expected, func(ctx context.Context) (workload.Outcome, error) {
			return w.TrySecurityGroup(ctx, found.vpc)
		}},
		{"A Cloud Map namespace with its tag, which only the foundation makes", refused, w.TryNamespace},
		{"A Cloud Map namespace without a tag", refused, w.TryNamespaceUntagged},
		{"A task definition with the application's roles", expected, func(ctx context.Context) (workload.Outcome, error) {
			return w.TryTaskDefinition(ctx, found.task)
		}},
	}
	if expected == allowed {
		all = append(all, row{"The Cloud Map namespace the foundation made, read", expected, func(ctx context.Context) (workload.Outcome, error) {
			return w.ReadNamespace(ctx, found.namespace)
		}})
		all = append(all, row{"A service in its namespace, with Service Connect and no tasks", expected, func(ctx context.Context) (workload.Outcome, error) {
			return w.TryService(ctx, found.task, found.namespace)
		}})
		all = append(all, row{"A service without Service Connect, with no tasks", expected, func(ctx context.Context) (workload.Outcome, error) {
			return w.TryService(ctx, found.task, "")
		}})
		all = append(all, row{"A service in a namespace that isn't its own", refusedAtService, func(ctx context.Context) (workload.Outcome, error) {
			return w.TryServiceElsewhere(ctx, found.task, found.namespace)
		}})
	}
	if found.listener == "" {
		return all
	}
	all = append(all, row{"A target group and a rule on the shared listener", expected, func(ctx context.Context) (workload.Outcome, error) {
		return w.TryFrontDoor(ctx, found.vpc, found.listener, found.priority)
	}})
	if expected == refused {
		all = append(all, row{"A rule on the shared listener, by itself", expected, func(ctx context.Context) (workload.Outcome, error) {
			return w.TryRule(ctx, found.listener, found.priority)
		}})
	}
	return all
}
