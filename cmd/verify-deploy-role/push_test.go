package main

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

var (
	pushRole = "arn:aws:iam::" + id + ":role/aws-foundation-app-booking-push"
	pushing  = map[string]string{"APPLICATION": "booking", "DEPLOY_ROLE": pushRole, "ROLE_SESSION": "run-7"}
)

// kept is what a role that pushes is refused under its own name:
// everything but the push.
func kept() map[string]bool {
	return map[string]bool{"push release": true, "create": true, "set policy": true, "delete repository": true, "delete image": true}
}

func pusher(refuse map[string]bool) *stub {
	return &stub{caller: "aws-foundation-app-booking-push", refuse: refuse}
}

// The push goes to the registry of the role's own account, at its
// dual-stack address, tagged with the run's session. Everything else is
// tried under the role's own name too, and must be refused.
func TestItsOwnImagesAreTried(t *testing.T) {
	s := pusher(kept())
	out, err := job(t, s, pushing, "push")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"booking: push " + id + ".dkr-ecr.us-east-2.on.aws run-7", "booking: push release", "booking: create",
		"booking: set policy", "booking: delete repository", "booking: delete image",
	}
	if !slices.Equal(s.tried, want) {
		t.Errorf("tried %v, want %v", s.tried, want)
	}
	for _, line := range []string{
		"### Its own images",
		"| An image pushed to a new repository, its tag pushed again, and the repository removed | allowed | allowed; a second image under the same tag was turned away | as expected |",
		"| An image pushed under the release name | refused | refused at make it: AccessDenied: not allowed on arn:aws:x:us-east-2:[account ID]:thing | as expected |",
		"| A repository's policy set | refused | refused at",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("the summary lacks %q:\n%s", line, out)
		}
	}
	if strings.Contains(out, id) {
		t.Errorf("the summary shows the account:\n%s", out)
	}
}

// A role that can't push fails the run, and so does one that is allowed
// any of what it must be refused. Every row is still tried.
func TestAPushRoleWithTooLittleOrTooMuchFailsTheRun(t *testing.T) {
	for trial, label := range map[string]string{
		"push release": "An image pushed under the release name", "create": "A repository made by a call",
		"set policy": "A repository's policy set", "delete repository": "A repository deleted that isn't the check's", "delete image": "An image deleted",
	} {
		refuse := kept()
		delete(refuse, trial)
		s := pusher(refuse)
		out, err := job(t, s, pushing, "push")
		if err == nil || !strings.Contains(err.Error(), "its own images: not as expected: "+label) || !strings.Contains(out, "| "+label+" | refused | allowed | **not as expected** |") || len(s.tried) != 6 {
			t.Errorf("allowed %s: %v\n%s", trial, err, out)
		}
	}
	refuse := kept()
	refuse["push"] = true
	if _, err := job(t, pusher(refuse), pushing, "push"); err == nil || !strings.Contains(err.Error(), "An image pushed to a new repository") {
		t.Errorf("refused the push: %v", err)
	}
	s := pusher(kept())
	s.fail = map[string]bool{"push": true}
	if out, err := job(t, s, pushing, "push"); err == nil || !strings.Contains(out, "failed: it was made and is still there | **not as expected** |") {
		t.Errorf("a push that failed: %v\n%s", err, out)
	}
}

// Under another application's name the push must be refused too, before
// anything is made.
func TestAnotherApplicationsImagesAreRefused(t *testing.T) {
	refuse := kept()
	refuse["push"] = true
	s := pusher(refuse)
	out, err := job(t, s, pushing, "push-refusals")
	if err != nil || len(s.tried) != 6 || !strings.HasPrefix(s.tried[0], "unowned: push ") || !strings.Contains(out, "### Another application's images") {
		t.Errorf("%v, tried %v\n%s", err, s.tried, out)
	}
	s = pusher(kept())
	if _, err := job(t, s, pushing, "push-refusals"); err == nil || !strings.Contains(err.Error(), "another application's images: not as expected: An image pushed") {
		t.Errorf("allowed another's push: %v", err)
	}
}

func TestAPushChecksItsInputsAndWhoTheJobIs(t *testing.T) {
	with := func(name, value string) map[string]string {
		env := maps.Clone(pushing)
		env[name] = value
		return env
	}
	for want, env := range map[string]map[string]string{
		`application ""`:              with("APPLICATION", ""),
		"the name the refusals are":   with("APPLICATION", "unowned"),
		`ROLE_SESSION is ""`:          with("ROLE_SESSION", ""),
		`ROLE_SESSION is "a b"`:       with("ROLE_SESSION", "a b"),
		"DEPLOY_ROLE is empty":        with("DEPLOY_ROLE", ""),
		"not as the role":             with("DEPLOY_ROLE", deployRole),
		"the job's session is run-7,": with("ROLE_SESSION", "run-8"),
	} {
		for _, step := range []string{"push", "push-refusals"} {
			s := pusher(kept())
			if _, err := job(t, s, env, step); err == nil || !strings.Contains(err.Error(), want) || len(s.tried) != 0 {
				t.Errorf("%s, %v: got error %v after %v", step, env, err, s.tried)
			}
		}
	}
}

// in is the stub's trials of one application's images, in a registry.
type in struct {
	of
	address, tag string
}

func (i in) TryPush(context.Context) (workload.Outcome, error) {
	outcome, err := i.try("push", i.address, i.tag)
	if outcome.Allowed() {
		outcome.Noted = "a second image under the same tag was turned away"
	}
	return outcome, err
}
func (i in) TryPushRelease(context.Context) (workload.Outcome, error) { return i.try("push release") }
func (i in) TryCreate(context.Context) (workload.Outcome, error)      { return i.try("create") }
func (i in) TrySetPolicy(context.Context) (workload.Outcome, error)   { return i.try("set policy") }
func (i in) TryDeleteRepository(context.Context) (workload.Outcome, error) {
	return i.try("delete repository")
}
func (i in) TryDeleteImage(context.Context) (workload.Outcome, error) { return i.try("delete image") }
