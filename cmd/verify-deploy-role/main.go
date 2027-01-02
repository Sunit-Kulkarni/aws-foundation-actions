// Command verify-deploy-role checks that the role an application's pipeline
// deploys with does what the foundation says: that it is allowed the
// application's own things and refused another application's. Each
// subcommand is one step of a workflow, after the job has signed in with
// aws-actions/configure-aws-credentials.
//
//	verify-deploy-role sign-in    # was the sign-in allowed or refused as expected, and is the job the role?
//	verify-deploy-role own        # try each of the application's own things: each must be allowed
//	verify-deploy-role refusals   # try the same under another application's name: each must be refused
//	verify-deploy-role tasks      # run two tasks: one that must be handed its password, one that must not start
//
// Two more steps are for the role the pipeline pushes its images with, in
// the account that holds them. There DEPLOY_ROLE is that role's ARN:
//
//	verify-deploy-role push            # push an image, which must create its repository, and try what the role must be refused
//	verify-deploy-role push-refusals   # try the same under another application's name: each must be refused
//
// It reads its inputs from the environment:
//
//	APPLICATION      the application's name
//	DEPLOY_ROLE      the ARN of its deploy role; every step checks the job is that role
//	ROLE_SESSION     the session name given to the sign-in action, if any
//	EXPECT_SIGN_IN   allowed (the default), refused, or none for a run with no role
//	SIGN_IN_OUTCOME  the outcome of the sign-in step: success or failure
//	RULE_PRIORITY    a priority no rule of the shared listener has; 49000 if unset
//	DATABASE         for tasks: the database whose logins the tasks are handed
//	IMAGE            for tasks: an image with a shell, named by its digest
//	ARCHITECTURE     for tasks: the image's, ARM64 or X86_64; X86_64 if unset
//
// Every trial removes what it made. The trials of one application in one
// account must not run twice at once, nor beside its first deployment: the
// workflow that calls this holds a concurrency group for that.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runner := gha.New()
	os.Exit(runner.Exit(run(ctx, os.Args[1:], runner, connect)))
}

// run does one subcommand. connect reaches AWS, and is called only by a
// subcommand that needs it.
func run(ctx context.Context, args []string, runner *gha.Runner, connect func(context.Context) (account, error)) error {
	if len(args) != 1 {
		return usage()
	}
	switch args[0] {
	case "sign-in":
		return signIn(ctx, runner, connect)
	case "own":
		return check(ctx, runner, connect, false)
	case "refusals":
		return check(ctx, runner, connect, true)
	case "tasks":
		return tasks(ctx, runner, connect)
	case "push":
		return push(ctx, runner, connect, false)
	case "push-refusals":
		return push(ctx, runner, connect, true)
	}
	return usage()
}

func usage() error {
	return fmt.Errorf("usage: verify-deploy-role sign-in|own|refusals|tasks|push|push-refusals")
}
