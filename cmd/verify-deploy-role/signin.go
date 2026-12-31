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
// The sign-in action fails the same way for a refusal as for anything else
// that goes wrong, such as a workflow without id-token: write. This command
// can't tell those apart: an expected refusal is confirmed by the action's
// own log, and the summary says so.
func signIn(ctx context.Context, runner *gha.Runner, connect func(context.Context) (account, error)) error {
	expected, outcome := runner.Getenv("EXPECT_SIGN_IN"), runner.Getenv("SIGN_IN_OUTCOME")
	if expected == "" {
		expected = "allowed"
	}
	if expected != "allowed" && expected != "refused" {
		return fmt.Errorf("EXPECT_SIGN_IN is %q: use allowed or refused", expected)
	}
	if outcome != "success" && outcome != "failure" {
		return fmt.Errorf("SIGN_IN_OUTCOME is %q: pass the sign-in step's outcome, success or failure", outcome)
	}
	in := outcome == "success"
	if err := runner.SetOutput("signed-in", fmt.Sprint(in)); err != nil {
		return err
	}
	switch {
	case in && expected == "refused":
		return fmt.Errorf("the job was let in as the role, and a refusal was expected: the role's trust is wider than it should be")
	case !in && expected == "allowed":
		return fmt.Errorf("the sign-in failed, and the job was expected to be let in: the sign-in step's log says why")
	case !in:
		return runner.Summary("**Sign-in:** failed, as expected. The sign-in step's log shows whether AWS refused the job's token, which is what was meant, or whether it failed for another reason.")
	}
	aws, err := connect(ctx)
	if err != nil {
		return err
	}
	if err := signin.Verify(ctx, aws.sts, runner.Getenv("DEPLOY_ROLE"), runner.Getenv("ROLE_SESSION")); err != nil {
		return err
	}
	return runner.Summary("**Sign-in:** allowed, as expected, and the job is the role it asked for.")
}
