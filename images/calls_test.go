package images

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// A role that may upload an image's parts to a repository and is refused
// only at its tag was allowed to write there. That is no refusal outright,
// so a row that expects another application's push to be refused fails.
// The repositories that a call makes, or that must not be there, are named
// with a mark drawn for each trial: a fixed name could be a repository
// someone has, which a role that is wrongly allowed would change.
func TestTheNamesThatMustBeFreeAreDrawnForEachTrial(t *testing.T) {
	r, f := booking(t, map[string]error{"CreateRepository": denied, "SetRepositoryPolicy": denied})
	r.Run = ""
	for range 2 {
		_, _ = r.TryCreate(t.Context())
		_, _ = r.TrySetPolicy(t.Context())
	}
	names := map[string]bool{}
	for _, call := range f.calls {
		name := call[strings.Index(call, " ")+1:]
		if !regexp.MustCompile(`^booking/verify-(made|absent)-[a-z0-9]{8}$`).MatchString(name) || names[name] {
			t.Errorf("%q is not a fresh name of the application's", name)
		}
		names[name] = true
	}
}

// The push goes to the one repository the trial keeps to, under the run's
// tag, and a second, different image under the same tag must be turned
// away.
// A registry that lets the second image take the tag has tags that move:
// that fails the trial whatever was expected of it.
// A repository that a call made is deleted again, and is an error that
// names it if it can't be.
func TestARepositoryMadeByACall(t *testing.T) {
	r, f := booking(t, map[string]error{"CreateRepository": denied})
	outcome, err := r.TryCreate(t.Context())
	if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.calls, []string{"CreateRepository booking/verify-made-ab12cd34"}) {
		t.Errorf("refused: %+v, %v, %v", outcome, err, f.calls)
	}
	if want := "make the repository by a call: AccessDeniedException: not allowed ecr:Thing on arn:aws:ecr:us-east-2:1:repository/booking/x"; outcome.Refused != want {
		t.Errorf("the reason is %q, want %q", outcome.Refused, want)
	}
	r, f = booking(t, nil)
	if outcome, err := r.TryCreate(t.Context()); err != nil || !outcome.Allowed() || !slices.Equal(f.calls, []string{"CreateRepository booking/verify-made-ab12cd34", "DeleteRepository booking/verify-made-ab12cd34"}) {
		t.Errorf("allowed: %+v, %v, %v", outcome, err, f.calls)
	}
	r, _ = booking(t, map[string]error{"DeleteRepository": denied})
	if _, err := r.TryCreate(t.Context()); err == nil || !strings.Contains(err.Error(), "repository booking/verify-made-ab12cd34: it was made and is still there") {
		t.Errorf("left behind: %v", err)
	}
	r, _ = booking(t, map[string]error{"CreateRepository": errBroken})
	if _, err := r.TryCreate(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("failed: %v", err)
	}
}

// A policy is set on a repository that isn't there, and the two deletes
// are tried on the repository the push made, in a way that deletes nothing:
// without force, and by a tag that no run pushes. Being let past and told
// there is nothing to change is being allowed.
func TestCallsThatMustBeRefusedChangeNothingIfTheyAreNot(t *testing.T) {
	for call, test := range map[string]struct {
		try   func(Registry) func(context.Context) (workload.Outcome, error)
		names string
	}{
		"SetRepositoryPolicy": {func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TrySetPolicy }, "booking/verify-absent-ab12cd34"},
		"DeleteRepository":    {func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TryDeleteRepository }, "booking/verify-push"},
		"BatchDeleteImage":    {func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TryDeleteImage }, "booking/verify-push:run-7.never-pushed"},
	} {
		r, f := booking(t, map[string]error{call: denied})
		outcome, err := test.try(r)(t.Context())
		if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.calls, []string{call + " " + test.names}) {
			t.Errorf("%s refused: %+v, %v, %v", call, outcome, err, f.calls)
		}
		for name, answer := range map[string]error{"taken": nil, "not there": missing, "not empty": notEmpty} {
			r, _ = booking(t, map[string]error{call: answer})
			if outcome, err := test.try(r)(t.Context()); err != nil || !outcome.Allowed() || outcome.Noted == "" {
				t.Errorf("%s %s: %+v, %v", call, name, outcome, err)
			}
		}
		r, _ = booking(t, map[string]error{call: errBroken})
		if _, err := test.try(r)(t.Context()); !errors.Is(err, errBroken) {
			t.Errorf("%s failed: %v", call, err)
		}
	}
}

// Under another application's name every trial names that application's
// repositories, and none of the role's own.
