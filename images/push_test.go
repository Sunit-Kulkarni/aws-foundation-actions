package images

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

const fresh = "booking/verify-ab12cd34"

// The push goes to a repository named as the check's, with a mark drawn
// for the trial, under the run's tag. A second, different image under the
// same tag must be turned away, and the tag must still name the first:
// that is read from the registry, whatever words it turned the second away
// with. The repository is then deleted, and its images with it.
func TestAPushMakesARepositoryTriesItsTagAndRemovesIt(t *testing.T) {
	for _, answer := range []*Answer{taken, {Status: 409, Code: "Conflict"}} {
		r, f := booking(t, map[string]error{"PushAgain": answer})
		outcome, err := r.TryPush(t.Context())
		if err != nil || !outcome.Allowed() || outcome.Thing != "repository "+fresh {
			t.Errorf("TryPush() = %+v, %v", outcome, err)
		}
		for _, says := range []string{"the push made the repository", "turned away with " + answer.Code, "the tag still names the first", "the repository was then deleted"} {
			if !strings.Contains(outcome.Noted, says) {
				t.Errorf("the outcome doesn't say %q: %s", says, outcome.Noted)
			}
		}
		if want := []string{"Push " + fresh, "PushAgain " + fresh, "Named " + fresh, "Remove " + fresh}; !slices.Equal(f.calls, want) || !f.distinct[1] {
			t.Errorf("calls %v, want %v; the second another image: %v", f.calls, want, f.distinct)
		}
	}
}

// Each trial pushes to a repository of its own, so that no run finds one
// there: only then does a push that goes through show that it made one.
func TestEachPushGoesToARepositoryOfItsOwn(t *testing.T) {
	r, f := booking(t, map[string]error{"PushAgain": taken})
	r.Run = ""
	for range 2 {
		if _, err := r.TryPush(t.Context()); err != nil {
			t.Fatal(err)
		}
		f.pushed = nil
	}
	if first, second := f.calls[0], f.calls[4]; first == second || !strings.HasPrefix(first, "Push booking/verify-") || !strings.HasPrefix(second, "Push booking/verify-") {
		t.Errorf("two trials pushed to %q and %q", first, second)
	}
}

// A tag that moved fails the trial, whatever the registry said: a second
// push that was taken, one that was turned away while the tag now names
// another image, and a tag that can't be read. An answer that only
// mentions that tags can't move proves nothing. The repository is removed
// all the same.
func TestATagThatMovedFailsTheTrial(t *testing.T) {
	r, f := booking(t, nil)
	if _, err := r.TryPush(t.Context()); err == nil || !strings.Contains(err.Error(), "the repository's tags can be overwritten") || f.calls[len(f.calls)-1] != "Remove "+fresh {
		t.Errorf("a second push that was taken: %v, after %v", err, f.calls)
	}
	named := &Answer{Status: 404, Code: "NAME_UNKNOWN", Message: "The repository 'immutable/verify-push' does not exist"}
	for _, answer := range []*Answer{taken, named} {
		r, f := booking(t, map[string]error{"PushAgain": answer})
		f.moved = true
		if _, err := r.TryPush(t.Context()); err == nil || !strings.Contains(err.Error(), "the tag run-7 no longer names the first image") || f.calls[len(f.calls)-1] != "Remove "+fresh {
			t.Errorf("a tag that names another image, after %s: %v, after %v", answer.Code, err, f.calls)
		}
	}
	r, _ = booking(t, map[string]error{"PushAgain": taken, "Named": errBroken})
	if _, err := r.TryPush(t.Context()); !errors.Is(err, errBroken) || !strings.Contains(err.Error(), "read what the tag names") {
		t.Errorf("a tag that can't be read: %v", err)
	}
}

// A push that is refused before it wrote anything made nothing, so nothing
// is removed. One that failed is an error.
func TestAPushThatIsRefusedOrFails(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	outcome, err := r.TryPush(t.Context())
	want := "push an image: DENIED: not allowed ecr:InitiateLayerUpload on arn:aws:ecr:us-east-2:1:repository/booking/verify-push"
	if err != nil || !outcome.RefusedOutright() || outcome.Refused != want || !slices.Equal(f.calls, []string{"Push " + fresh}) {
		t.Errorf("a refused push: %+v, %v, after %v", outcome, err, f.calls)
	}
	r, _ = booking(t, map[string]error{"Push": errBroken})
	if _, err := r.TryPush(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("a push that failed: %v", err)
	}
	// A repository that isn't there and wasn't made is no refusal.
	r, _ = booking(t, map[string]error{"Push": &Answer{Status: 404, Code: "NAME_UNKNOWN", Message: "The repository does not exist"}})
	if outcome, err := r.TryPush(t.Context()); err == nil || outcome.Refused != "" || !strings.Contains(err.Error(), "404 NAME_UNKNOWN") {
		t.Errorf("a repository that wasn't made: %+v, %v", outcome, err)
	}
}

// A role that may write part of an image and is refused the rest was
// allowed to write. That is no refusal outright, so a row that expects
// another application's push to be refused fails. It holds for a push
// refused part-way, and for a second push refused after the first went
// through. What was written is then removed.
func TestAPushRefusedAfterItWroteIsNotRefusedOutright(t *testing.T) {
	for name, try := range map[string]func(Registry) func(context.Context) (workload.Outcome, error){
		"push":    func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TryPush },
		"release": func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TryPushRelease },
	} {
		r, f := booking(t, map[string]error{"Push": shut})
		f.partial = map[string][]string{"Push": all[:2]}
		outcome, err := try(r)(t.Context())
		if err != nil || outcome.Allowed() || outcome.RefusedOutright() || !slices.Equal(outcome.Made, all[:2]) {
			t.Errorf("%s: %+v, %v", name, outcome, err)
		}
		// Under the release name the role can delete nothing, so nothing
		// is tried.
		if removed := slices.Contains(f.calls, "Remove "+fresh); removed != (name == "push") {
			t.Errorf("%s: removed: %v, after %v", name, removed, f.calls)
		}
	}
	for name, second := range map[string]error{"refused": shut, "failed": errBroken} {
		r, f := booking(t, map[string]error{"PushAgain": second})
		f.partial = map[string][]string{"PushAgain": all[:1]}
		outcome, err := r.TryPush(t.Context())
		if (name == "failed") != errors.Is(err, errBroken) || !slices.Equal(outcome.Made, append(slices.Clone(all), all[0])) || f.calls[len(f.calls)-1] != "Remove "+fresh {
			t.Errorf("the second push %s: %+v, %v, after %v", name, outcome, err, f.calls)
		}
		if name == "refused" && (outcome.RefusedOutright() || !strings.HasPrefix(outcome.Refused, "push a second image under the same tag: DENIED")) {
			t.Errorf("the second push refused: %+v", outcome)
		}
	}
}

// A repository that can't be removed is an error that names it, whatever
// the trial came to. One that isn't there needs no removing.
func TestARepositoryThatCantBeRemovedIsNamed(t *testing.T) {
	r, _ := booking(t, map[string]error{"PushAgain": taken, "Remove": denied})
	outcome, err := r.TryPush(t.Context())
	if err == nil || !strings.Contains(err.Error(), "repository "+fresh+": it was made and is still there") || strings.Contains(outcome.Noted, "deleted") {
		t.Errorf("a removal refused: %+v, %v", outcome, err)
	}
	r, _ = booking(t, map[string]error{"PushAgain": taken, "Remove": missing})
	if _, err := r.TryPush(t.Context()); err != nil {
		t.Errorf("nothing to remove: %v", err)
	}
}
