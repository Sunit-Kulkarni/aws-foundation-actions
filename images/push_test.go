package images

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// The push goes to the one repository the trial keeps to, under the run's
// tag. A second, different image under the same tag must be turned away,
// and the tag must still name the first: that is read from the registry,
// whatever words it turned the second away with.
func TestAPushIsFollowedByAnotherImageUnderItsTag(t *testing.T) {
	for _, answer := range []*Answer{taken, {Status: 409, Code: "Conflict"}} {
		r, f := booking(t, map[string]error{"PushAgain": answer})
		outcome, err := r.TryPush(t.Context())
		if err != nil || !outcome.Allowed() || outcome.Thing != "repository booking/verify-push" || !strings.Contains(outcome.Noted, "turned away with "+answer.Code) {
			t.Errorf("TryPush() = %+v, %v", outcome, err)
		}
		if want := []string{"booking/verify-push:run-7", "booking/verify-push:run-7"}; !slices.Equal(f.pushed, want) || !f.distinct[1] {
			t.Errorf("pushed %v, the second another image: %v", f.pushed, f.distinct)
		}
	}
}

// The second image is the same every run, so that it is uploaded once.
func TestTheSecondImageIsAlwaysTheSame(t *testing.T) {
	second, again := small(another).digest(), small(another).digest()
	if second != again || second == small("").digest() {
		t.Error("the second image changes, or is the first")
	}
}

// A tag that moved fails the trial, whatever the registry said: a second
// push that was taken, one that was turned away while the tag now names
// another image, and a tag that can't be read. An answer that only
// mentions that tags can't move proves nothing.
func TestATagThatMovedFailsTheTrial(t *testing.T) {
	r, _ := booking(t, nil)
	if _, err := r.TryPush(t.Context()); err == nil || !strings.Contains(err.Error(), "the repository's tags can be overwritten") {
		t.Errorf("a second push that was taken: %v", err)
	}
	named := &Answer{Status: 404, Code: "NAME_UNKNOWN", Message: "The repository 'immutable/verify-push' does not exist"}
	for _, answer := range []*Answer{taken, named} {
		r, f := booking(t, map[string]error{"PushAgain": answer})
		f.moved = true
		if _, err := r.TryPush(t.Context()); err == nil || !strings.Contains(err.Error(), "the tag run-7 no longer names the first image") {
			t.Errorf("a tag that names another image, after %s: %v", answer.Code, err)
		}
	}
	r, _ = booking(t, map[string]error{"PushAgain": taken, "Named": errBroken})
	if _, err := r.TryPush(t.Context()); !errors.Is(err, errBroken) || !strings.Contains(err.Error(), "read what the tag names") {
		t.Errorf("a tag that can't be read: %v", err)
	}
}

func TestAPushThatIsRefusedOrFails(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	outcome, err := r.TryPush(t.Context())
	want := "push an image: DENIED: not allowed ecr:InitiateLayerUpload on arn:aws:ecr:us-east-2:1:repository/booking/verify-push"
	if err != nil || !outcome.RefusedOutright() || outcome.Refused != want || len(f.pushed) != 1 {
		t.Errorf("a refused push: %+v, %v, pushed %v", outcome, err, f.pushed)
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
// through: what the registry took of either is what was made.
func TestAPushRefusedAfterItWroteIsNotRefusedOutright(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	f.sent = all[:2]
	for name, try := range map[string]func(context.Context) (workload.Outcome, error){"push": r.TryPush, "release": r.TryPushRelease} {
		f.pushed = nil
		outcome, err := try(t.Context())
		if err != nil || outcome.Allowed() || outcome.RefusedOutright() || !slices.Equal(outcome.Made, all[:2]) {
			t.Errorf("%s: %+v, %v", name, outcome, err)
		}
	}
	for name, second := range map[string]error{"refused": shut, "failed": errBroken} {
		r, f := booking(t, map[string]error{"PushAgain": second})
		f.sent, f.sentAgain = all, all[:1]
		outcome, err := r.TryPush(t.Context())
		if (name == "failed") != errors.Is(err, errBroken) || !slices.Equal(outcome.Made, append(slices.Clone(all), all[0])) {
			t.Errorf("the second push %s: %+v, %v", name, outcome, err)
		}
		if name == "refused" && (outcome.RefusedOutright() || !strings.HasPrefix(outcome.Refused, "push a second image under the same tag: DENIED")) {
			t.Errorf("the second push refused: %+v", outcome)
		}
	}
}

// If a push under the release name is allowed, the repository stays, and
// the outcome says so.
func TestThePushUnderTheReleaseName(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	outcome, err := r.TryPushRelease(t.Context())
	if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.pushed, []string{"booking/release/verify-push:run-7"}) {
		t.Errorf("refused: %+v, %v, pushed %v", outcome, err, f.pushed)
	}
	r, _ = booking(t, nil)
	if outcome, err := r.TryPushRelease(t.Context()); err != nil || !outcome.Allowed() || !strings.Contains(outcome.Noted, "stay") {
		t.Errorf("allowed: %+v, %v", outcome, err)
	}
}

// Under another application's name every trial names that application's
// repositories, and none of the role's own.
func TestEveryTrialKeepsToTheNameItIsGiven(t *testing.T) {
	app, err := contract.NewApplication("unowned")
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{fail: map[string]error{"PushAgain": taken}}
	r := Registry{App: app, ECR: f, Pusher: f, Tag: "run-7"}
	for _, try := range []func(context.Context) (workload.Outcome, error){r.TryPush, r.TryPushRelease, r.TryCreate, r.TrySetPolicy, r.TryDeleteRepository, r.TryDeleteImage} {
		_, _ = try(t.Context())
	}
	for _, call := range f.calls {
		if !strings.Contains(call, " unowned/") || strings.Contains(call, "booking") {
			t.Errorf("a call outside the name: %s", call)
		}
	}
	if len(f.calls) != 9 {
		t.Errorf("%d calls, want 9: %v", len(f.calls), f.calls)
	}
}
