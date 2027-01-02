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

func TestAPushRefusedAfterItsPartsWereTakenIsNotRefusedOutright(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	f.sent = []string{"upload the layer", "upload the config"}
	for name, try := range map[string]func(context.Context) (workload.Outcome, error){"push": r.TryPush, "release": r.TryPushRelease} {
		f.pushed = nil
		outcome, err := try(t.Context())
		if err != nil || outcome.Allowed() || outcome.RefusedOutright() || !slices.Equal(outcome.Made, f.sent) {
			t.Errorf("%s: %+v, %v", name, outcome, err)
		}
	}
}

func TestAPushIsFollowedByAnotherImageUnderItsTag(t *testing.T) {
	r, f := booking(t, map[string]error{"PushAgain": taken})
	outcome, err := r.TryPush(t.Context())
	if err != nil || !outcome.Allowed() || outcome.Thing != "repository booking/verify-push" || !strings.Contains(outcome.Noted, "turned away") {
		t.Errorf("TryPush() = %+v, %v", outcome, err)
	}
	if want := []string{"booking/verify-push:run-7", "booking/verify-push:run-7"}; !slices.Equal(f.pushed, want) || !f.distinct[1] {
		t.Errorf("pushed %v, the second another image: %v", f.pushed, f.distinct)
	}
}

func TestATagThatIsOverwrittenFailsTheTrial(t *testing.T) {
	r, _ := booking(t, nil)
	if _, err := r.TryPush(t.Context()); err == nil || !strings.Contains(err.Error(), "the repository's tags can be overwritten") {
		t.Errorf("got error %v", err)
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
	// The first image was pushed, so a refusal of the second is none
	// outright: what the registry took of either is what was made.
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
	if len(f.calls) != 8 {
		t.Errorf("%d calls, want 8: %v", len(f.calls), f.calls)
	}
}
