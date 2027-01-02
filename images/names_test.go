package images

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// If a push under the release name is allowed, the repository stays, and
// the outcome says so. Its name is the same every time.
func TestThePushUnderTheReleaseName(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	outcome, err := r.TryPushRelease(t.Context())
	if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.pushed, []string{"booking/release/verify-push:run-7"}) {
		t.Errorf("refused: %+v, %v, pushed %v", outcome, err, f.pushed)
	}
	r, f = booking(t, nil)
	if outcome, err := r.TryPushRelease(t.Context()); err != nil || !outcome.Allowed() || !strings.Contains(outcome.Noted, "stay") || len(f.calls) != 1 {
		t.Errorf("allowed: %+v, %v, after %v", outcome, err, f.calls)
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
	if len(f.calls) != 10 {
		t.Errorf("%d calls, want 10: %v", len(f.calls), f.calls)
	}
}
