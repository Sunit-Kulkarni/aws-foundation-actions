package main

import (
	"context"
	"strings"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// trials are the trials of one application's things, as the workload
// package makes them.
type trials interface {
	TryCluster(context.Context) (workload.Outcome, error)
	TryLogGroup(context.Context) (workload.Outcome, error)
	TrySecret(context.Context) (workload.Outcome, error)
	TrySecurityGroup(ctx context.Context, vpc string) (workload.Outcome, error)
	TryNamespace(context.Context) (workload.Outcome, error)
	TryNamespaceUntagged(context.Context) (workload.Outcome, error)
	ReadNamespace(ctx context.Context, arn string) (workload.Outcome, error)
	TryService(ctx context.Context, task workload.Task, namespace string) (workload.Outcome, error)
	TryServiceElsewhere(ctx context.Context, task workload.Task, own string) (workload.Outcome, error)
	TryTaskDefinition(context.Context, workload.Task) (workload.Outcome, error)
	TryFrontDoor(ctx context.Context, vpc, listener string, priority int32) (workload.Outcome, error)
	TryClusterUnseen(context.Context) (workload.Outcome, error)
	TryRule(ctx context.Context, listener string, priority int32) (workload.Outcome, error)
	RunOnce(context.Context, workload.Task) (workload.Ran, error)
}

// expect is what a row's trial is expected to be answered with.
type expect string

const (
	allowed expect = "allowed"
	refused expect = "refused"
	// refusedAtService is for a trial that first makes things that are
	// the role's own: the refusal is expected where it makes the service,
	// and not before anything was made.
	refusedAtService expect = "refused at the service"
)

// row is one thing tried, and what AWS is expected to answer.
type row struct {
	label  string
	expect expect
	try    func(context.Context) (workload.Outcome, error)
}

// result is a row and what became of its trial.
type result struct {
	row
	outcome workload.Outcome
	// err is a failure that is no answer about the role: a trial that
	// couldn't be made, or one that left something behind.
	err error
}

// answer is what AWS said, for a person to read.
func (r result) answer() string {
	switch {
	case r.err != nil:
		return "failed: " + r.err.Error()
	case r.outcome.Allowed() && r.outcome.Noted != "":
		return "allowed; " + r.outcome.Noted
	case r.outcome.Allowed():
		return "allowed"
	case !r.outcome.RefusedOutright():
		return "allowed to " + strings.Join(r.outcome.Made, ", and to ") + "; then refused at " + r.outcome.Refused
	}
	return "refused at " + r.outcome.Refused
}

// passed says whether the row came out as expected. A failure never does,
// whatever was expected: it says nothing about the role, and may have left
// something behind. A refusal is as expected only if nothing was made
// before it: a trial that made another application's target group and was
// refused its rule was allowed too much. A refusal expected at the service
// comes after the role's own cluster and task definition.
func (r result) passed() bool {
	switch {
	case r.err != nil:
		return false
	case r.expect == allowed:
		return r.outcome.Allowed()
	case r.expect == refusedAtService:
		return strings.HasPrefix(r.outcome.Refused, workload.MakeService+":")
	}
	return r.outcome.RefusedOutright()
}

// tryAll runs every row's trial, one after another, and goes on after one
// that fails, so that a run reports on every row. It stops early only when
// the run is cancelled.
func tryAll(ctx context.Context, rows []row) []result {
	var results []result
	for _, r := range rows {
		if ctx.Err() != nil {
			break
		}
		outcome, err := r.try(ctx)
		results = append(results, result{row: r, outcome: outcome, err: err})
	}
	return results
}
