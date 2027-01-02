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

// A repository that a call made is deleted again, and is an error that
// names it if it can't be. It is named as the check's, which is what lets
// the role delete it.
func TestARepositoryMadeByACall(t *testing.T) {
	const made = "booking/verify-made-ab12cd34"
	r, f := booking(t, map[string]error{"CreateRepository": denied})
	outcome, err := r.TryCreate(t.Context())
	if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.calls, []string{"CreateRepository " + made}) {
		t.Errorf("refused: %+v, %v, %v", outcome, err, f.calls)
	}
	if want := "make the repository by a call: AccessDeniedException: not allowed ecr:Thing on arn:aws:ecr:us-east-2:1:repository/booking/x"; outcome.Refused != want {
		t.Errorf("the reason is %q, want %q", outcome.Refused, want)
	}
	r, f = booking(t, nil)
	if outcome, err := r.TryCreate(t.Context()); err != nil || !outcome.Allowed() || !slices.Equal(f.calls, []string{"CreateRepository " + made, "Remove " + made}) {
		t.Errorf("allowed: %+v, %v, %v", outcome, err, f.calls)
	}
	r, _ = booking(t, map[string]error{"Remove": denied})
	if _, err := r.TryCreate(t.Context()); err == nil || !strings.Contains(err.Error(), "repository "+made+": it was made and is still there") {
		t.Errorf("left behind: %v", err)
	}
	r, _ = booking(t, map[string]error{"CreateRepository": errBroken})
	if _, err := r.TryCreate(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("failed: %v", err)
	}
}

// The three calls that must be refused name a repository that isn't there
// and isn't the check's, so that a role which is allowed changes nothing.
// Being told it isn't there is being allowed.
func TestCallsThatMustBeRefusedChangeNothingIfTheyAreNot(t *testing.T) {
	for call, test := range map[string]struct {
		try   func(Registry) func(context.Context) (workload.Outcome, error)
		names string
	}{
		"SetRepositoryPolicy": {func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TrySetPolicy }, "booking/absent-ab12cd34"},
		"DeleteRepository":    {func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TryDeleteRepository }, "booking/absent-ab12cd34"},
		"BatchDeleteImage":    {func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TryDeleteImage }, "booking/absent-ab12cd34:run-7"},
	} {
		r, f := booking(t, map[string]error{call: denied})
		outcome, err := test.try(r)(t.Context())
		if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.calls, []string{call + " " + test.names}) {
			t.Errorf("%s refused: %+v, %v, %v", call, outcome, err, f.calls)
		}
		for name, answer := range map[string]error{"taken": nil, "not there": missing} {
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

// Every name but the release's is drawn for its trial, so that none is a
// repository someone has. Only what the role may delete is named as the
// check's: a call that must be refused is tried on a name that isn't, or
// the role's own leave to delete would answer for it.
func TestTheNamesAreDrawnForEachTrial(t *testing.T) {
	r, f := booking(t, map[string]error{"CreateRepository": denied, "SetRepositoryPolicy": denied, "DeleteRepository": denied})
	r.Run = ""
	for range 2 {
		_, _ = r.TryCreate(t.Context())
		_, _ = r.TrySetPolicy(t.Context())
		_, _ = r.TryDeleteRepository(t.Context())
	}
	names := map[string]bool{}
	for _, call := range f.calls {
		what, name, _ := strings.Cut(call, " ")
		want := `^booking/absent-[a-z0-9]{8}$`
		if what == "CreateRepository" {
			want = `^booking/verify-made-[a-z0-9]{8}$`
		}
		if !regexp.MustCompile(want).MatchString(name) || names[name] {
			t.Errorf("%s: %q is not a fresh name of the right kind", what, name)
		}
		names[name] = true
	}
}
