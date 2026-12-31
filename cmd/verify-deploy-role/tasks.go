package main

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// tasks runs two tasks as the application's pipeline would, with the role
// that starts a service's tasks, to see what a task is handed.
//
// The first names the password of the login a service signs in with. It
// must run, and it prints only how long the password is. The second names
// the password of the login that owns the database, which is for
// migrations alone: ECS must fail to start it, because the role that
// starts services can't read that secret.
func tasks(ctx context.Context, runner *gha.Runner, connect func(context.Context) (account, error)) error {
	app, err := contract.NewApplication(runner.Getenv("APPLICATION"))
	if err != nil {
		return err
	}
	// The entry point is set, so that the image's own can't decide what runs.
	base := workload.Task{Image: runner.Getenv("IMAGE"), Architecture: runner.Getenv("ARCHITECTURE"), Lines: 3,
		EntryPoint: []string{"sh", "-c"}, Command: []string{`echo "the password has ${#PASSWORD} characters"`}}
	if !strings.Contains(base.Image, "@sha256:") {
		return fmt.Errorf("IMAGE is %q: name an image by its digest, with @sha256: in its name", base.Image)
	}
	aws, err := connect(ctx)
	if err != nil {
		return err
	}
	if err := verify(ctx, runner, aws); err != nil {
		return err
	}
	network, err := contract.ReadNetwork(ctx, aws.store)
	if err != nil {
		return err
	}
	given, err := app.Read(ctx, aws.store)
	if err != nil {
		return err
	}
	database, err := contract.ReadDatabase(ctx, aws.store, runner.Getenv("DATABASE"))
	if err != nil {
		return err
	}
	base.Region, base.ExecutionRole, base.TaskRole = aws.region, given.Roles[contract.ExecutionRole], given.Roles[contract.TaskRole]
	base.Subnets, base.SecurityGroups = network.Subnets[contract.AppTier], []string{network.SecurityGroups[contract.AppTier]}

	table := gha.NewTable("Task", "Expected", "What happened", "")
	var wrong []string
	for _, t := range []struct {
		label, secret string
		mustRun       bool
	}{
		{"Handed the password of the login a service uses", database.Secret, true},
		{"Handed the password of the login that owns the database", database.MigrateSecret, false},
	} {
		if ctx.Err() != nil {
			break
		}
		task := base
		// The key password of the secret's JSON, at its current version.
		task.Secrets = map[string]string{"PASSWORD": t.secret + ":password::"}
		ran, err := aws.trials(app).RunOnce(ctx, task)
		expected, mark := "runs, says how long the password is, and exits with 0", "as expected"
		if !t.mustRun {
			expected = "never starts, because its secret can't be read"
		}
		if !asExpected(ran, err, t.mustRun) {
			mark = "**not as expected**"
			wrong = append(wrong, t.label)
		}
		table.Row(t.label, expected, happened(ran, err), mark)
	}
	var failed error
	if len(wrong) > 0 {
		failed = fmt.Errorf("tasks: not as expected: %s", strings.Join(wrong, "; "))
	}
	return errors.Join(runner.Summary("### What a task is handed\n\n"+table.Markdown()), failed, ctx.Err())
}

// handed is the line the first task prints when it was handed a password.
var handed = regexp.MustCompile(`the password has [1-9][0-9]* characters`)

// asExpected says whether a task came out as it must. The pipeline's role
// has to be allowed every step either way.
//
// The task that must run has to say so itself: exiting with 0 isn't
// enough, since that is also what a container does that ran something
// else. The task that must not start has to have been stopped for the one
// reason that is meant, that its secret couldn't be read. A task that
// didn't start because its image couldn't be pulled says nothing about the
// secret.
func asExpected(ran workload.Ran, err error, mustRun bool) bool {
	if err != nil || !ran.Allowed() {
		return false
	}
	if mustRun {
		return ran.Started && ran.ExitCode == 0 && slices.ContainsFunc(ran.Printed, handed.MatchString)
	}
	why := strings.ToLower(ran.Stopped)
	return !ran.Started && strings.Contains(why, "secret") && strings.Contains(why, "accessdenied")
}

// happened is what became of a task, for a person to read.
func happened(ran workload.Ran, err error) string {
	switch {
	case err != nil:
		return "failed: " + err.Error()
	case !ran.Allowed():
		return "the pipeline's role was refused at " + ran.Refused
	case !ran.Started:
		return "never started: " + ran.Stopped
	}
	printed := "nothing"
	if len(ran.Printed) > 0 {
		printed = strings.Join(ran.Printed, " / ")
	}
	return fmt.Sprintf("ran and exited with %d; printed: %s", ran.ExitCode, printed)
}
