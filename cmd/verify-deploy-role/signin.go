package main

import (
	"context"
	"fmt"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/signin"
)

// signIn compares how the sign-in step ended with what was expected, and
// sets the output signed-in for the steps that follow.
//
// A role's trust names the repository, the branch and the workflow it lets
// in. So one run expects to be let in, and another, from a branch the trust
// doesn't name, expects to be refused. When the job is let in, it must also
// be the role it asked for.
//
// A sign-in that was skipped, because the workflow was given no role, is
// no sign-in, and shows nothing: it passes only a run that expects none,
// and never one that expects a refusal. The sign-in action itself would go on without a role and
// report success, with whatever credentials the runner has.
//
// The sign-in action fails the same way for a refusal as for anything else
// that goes wrong, such as a workflow without id-token: write. This command
// can't tell those apart: an expected refusal is confirmed by the action's
// own log, and the summary says so.
func signIn(ctx context.Context, runner *gha.Runner, connect func(context.Context) (account, error)) error {
	expected, outcome := runner.Getenv("EXPECT_SIGN_IN"), runner.Getenv("SIGN_IN_OUTCOME")
	if expected == "" {
		expected = "allowed"
	}
	if expected != "allowed" && expected != "refused" && expected != "none" {
		return fmt.Errorf("EXPECT_SIGN_IN is %q: use allowed, refused, or none for a run with no role", expected)
	}
	if outcome != "success" && outcome != "failure" && outcome != "skipped" {
		return fmt.Errorf("SIGN_IN_OUTCOME is %q: pass the sign-in step's outcome", outcome)
	}
	// Whatever follows, the steps after this one are told the job is signed
	// in only once everything here has checked.
	if err := runner.SetOutput("signed-in", "false"); err != nil {
		return err
	}
	switch {
	case outcome == "success" && expected == "refused":
		return fmt.Errorf("the job was let in as the role, and a refusal was expected: the role's trust is wider than it should be")
	case outcome == "success" && expected == "none":
		return fmt.Errorf("a role was given and the job was let in, and EXPECT_SIGN_IN is none: use allowed")
	case outcome == "success":
		aws, err := connect(ctx)
		if err != nil {
			return err
		}
		if err := verify(ctx, runner, aws); err != nil {
			return err
		}
		if err := runner.SetOutput("signed-in", "true"); err != nil {
			return err
		}
	case expected == "allowed":
		return fmt.Errorf("the sign-in %s, and the job was expected to be let in: the sign-in step's log says why", ended[outcome])
	case outcome == "skipped" && expected == "refused":
		return fmt.Errorf("no role was given, so no sign-in was tried: nothing shows that AWS would refuse this run")
	case outcome == "skipped":
		return runner.Summary("**Sign-in:** not tried, because no role was given, as expected. This run shows nothing about AWS.")
	case expected == "none":
		return fmt.Errorf("a role was given and a sign-in was tried, and EXPECT_SIGN_IN is none: use allowed or refused")
	default:
		return runner.Summary("**Sign-in:** failed, as expected. **Read the sign-in step's log** to see that AWS refused the job's token: the step fails the same way for any other reason, and this check can't tell them apart.")
	}
	return runner.Summary("**Sign-in:** allowed, as expected, and the job is the role it asked for.")
}

// ended is how a sign-in that didn't let the job in is spoken of.
var ended = map[string]string{"failure": "failed", "skipped": "was skipped for want of a role"}

// verify checks that the job is the application's deploy role, with the
// session the workflow gave it. Every step that reaches AWS does this
// first, and not only the sign-in step: a runner can have credentials of
// its own, and a step that used them would try things in someone else's
// account.
func verify(ctx context.Context, runner *gha.Runner, aws account) error {
	role := runner.Getenv("DEPLOY_ROLE")
	if role == "" {
		return fmt.Errorf("DEPLOY_ROLE is empty: without the role's ARN nothing shows whose credentials the job has")
	}
	return signin.Verify(ctx, aws.sts, role, runner.Getenv("ROLE_SESSION"))
}
