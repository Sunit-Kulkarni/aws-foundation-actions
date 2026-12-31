package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

const (
	service = "task with arn:secret:service:password::"
	migrate = "task with arn:secret:migrate:password::"
)

var tasksEnv = map[string]string{"DEPLOY_ROLE": deployRole, "APPLICATION": "booking", "DATABASE": "appointments", "IMAGE": "registry/shell@sha256:abc", "ARCHITECTURE": "ARM64"}

// as is how the two tasks ended, in a run that is as it should be.
func asItShouldBe() map[string]workload.Ran {
	return map[string]workload.Ran{
		service: {Started: true, Stopped: "EssentialContainerExited", Printed: []string{"the password has 32 characters"}},
		migrate: {Stopped: "TaskFailedToStart: unable to pull secrets (AccessDeniedException)"},
	}
}

// The task that is handed the service login's password runs, and the one
// that is handed the migration login's never starts. Both run with the
// role that starts a service's tasks, in the app tier.
func TestATaskIsHandedOnlyWhatItsRoleMayRead(t *testing.T) {
	s := &stub{ran: asItShouldBe()}
	out, err := job(t, s, tasksEnv, "tasks")
	if err != nil {
		t.Fatal(err)
	}
	with := " arn:role/execution registry/shell@sha256:abc ARM64 subnet-1+subnet-2 sg-app"
	if want := []string{"booking: " + service + with, "booking: " + migrate + with}; !slices.Equal(s.tried, want) {
		t.Errorf("tried %v, want %v", s.tried, want)
	}
	// The command is the trial's own, whatever the image's entry point is.
	if !slices.Equal(s.ranWith.EntryPoint, []string{"sh", "-c"}) || len(s.ranWith.Command) != 1 || !strings.Contains(s.ranWith.Command[0], "${#PASSWORD}") {
		t.Errorf("ran %v %v", s.ranWith.EntryPoint, s.ranWith.Command)
	}
	for _, line := range []string{
		"### What a task is handed",
		"| runs, says how long the password is, and exits with 0 | ran and exited with 0; printed: the password has 32 characters | as expected |",
		"| never starts, because its secret can't be read | never started: TaskFailedToStart: unable to pull secrets (AccessDeniedException) | as expected |",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("the summary lacks %q:\n%s", line, out)
		}
	}
}

func TestATaskThatComesOutOtherwiseFailsTheRun(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*stub)
		wrong  string
		says   string
	}{
		"the migration login's password is handed over": {func(s *stub) { s.ran[migrate] = workload.Ran{Started: true} },
			"Handed the password of the login that owns the database", "ran and exited with 0"},
		"the service's task never starts": {func(s *stub) { s.ran[service] = workload.Ran{Stopped: "TaskFailedToStart: no image"} },
			"Handed the password of the login a service uses", "never started: TaskFailedToStart: no image"},
		"the service's task exits with an error": {func(s *stub) { s.ran[service] = workload.Ran{Started: true, ExitCode: 2} },
			"Handed the password of the login a service uses", "ran and exited with 2"},
		// Not starting for want of an image says nothing about the secret.
		"the migration task doesn't start for another reason": {func(s *stub) {
			s.ran[migrate] = workload.Ran{Stopped: "TaskFailedToStart: CannotPullContainerError: no such image"}
		},
			"Handed the password of the login that owns the database", "never started: TaskFailedToStart: CannotPullContainerError"},
		// Exiting with 0 is also what a container does that ran something else.
		"the service's task exits with 0 and says nothing": {func(s *stub) { s.ran[service] = workload.Ran{Started: true} },
			"Handed the password of the login a service uses", "ran and exited with 0; printed: nothing"},
		"the service's task is handed an empty password": {func(s *stub) {
			s.ran[service] = workload.Ran{Started: true, Printed: []string{"the password has 0 characters"}}
		},
			"Handed the password of the login a service uses", "the password has 0 characters"},
		"the pipeline's role is refused a step": {func(s *stub) { s.refuse = map[string]bool{migrate: true} },
			"Handed the password of the login that owns the database", "the pipeline's role was refused at make it"},
		"a trial fails": {func(s *stub) { s.fail = map[string]bool{service: true} },
			"Handed the password of the login a service uses", "failed: it was made and is still there"},
	} {
		s := &stub{ran: asItShouldBe()}
		test.change(s)
		out, err := job(t, s, tasksEnv, "tasks")
		if err == nil || !strings.Contains(err.Error(), "tasks: not as expected: "+test.wrong) || strings.Count(err.Error(), ";") != 0 {
			t.Errorf("%s: got error %v", name, err)
		}
		if !strings.Contains(out, test.says) || strings.Count(out, "**not as expected**") != 1 || len(s.tried) != 2 {
			t.Errorf("%s: tried %d, summary:\n%s", name, len(s.tried), out)
		}
	}
}

func TestATasksInputsAreCheckedBeforeAnythingRuns(t *testing.T) {
	with := func(name, value string) map[string]string {
		env := map[string]string{}
		for k, v := range tasksEnv {
			env[k] = v
		}
		env[name] = value
		return env
	}
	for name, test := range map[string]struct {
		env  map[string]string
		want string
	}{
		"an image named by a tag": {with("IMAGE", "registry/shell:latest"), "name an image by its digest"},
		"no image":                {with("IMAGE", ""), "name an image by its digest"},
		"no database":             {with("DATABASE", ""), "database \"\""},
		"an unlisted database":    {with("DATABASE", "billing"), "/foundation/database/applications/billing"},
		"no application":          {with("APPLICATION", ""), "application \"\""},
	} {
		s := &stub{}
		if _, err := job(t, s, test.env, "tasks"); err == nil || !strings.Contains(err.Error(), test.want) || len(s.tried) != 0 {
			t.Errorf("%s: %v, tried %v", name, err, s.tried)
		}
	}
	if asExpected(workload.Ran{Started: true}, errors.New("left behind"), true) {
		t.Error("a trial that failed counted as expected")
	}
}
