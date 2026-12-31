package workload

import (
	"slices"
	"strings"
	"testing"
)

// The cluster is the one thing a trial makes under a name an application
// uses. One that is there is never touched: ECS would answer the create
// with it, and the trial would delete an application's cluster.
func TestAClusterThatIsThereIsNeverTouched(t *testing.T) {
	for _, status := range []string{"ACTIVE", "PROVISIONING", "DEPROVISIONING", "FAILED"} {
		w, f := booking(t)
		f.cluster = status
		outcome, err := w.TryCluster(t.Context())
		if err == nil || !strings.Contains(err.Error(), "already there") || !outcome.Allowed() {
			t.Errorf("%s: outcome %+v, %v", status, outcome, err)
		}
		if !slices.Equal(f.calls, []string{"DescribeClusters"}) {
			t.Errorf("%s: called %v, want only a look", status, f.calls)
		}
	}
	// ECS keeps a deleted cluster listed as inactive: that one is gone.
	w, f := booking(t)
	f.cluster = "INACTIVE"
	if outcome, err := w.TryCluster(t.Context()); err != nil || !outcome.Allowed() || !slices.Contains(f.calls, "CreateCluster") {
		t.Errorf("inactive: outcome %+v, %v, calls %v", outcome, err, f.calls)
	}
}

// A task runs in the application's cluster, so what holds for the cluster's
// trial holds here: one that is there is never touched.
func TestATaskIsntRunInAClusterThatIsThere(t *testing.T) {
	w, f := booking(t)
	f.cluster = "ACTIVE"
	if _, err := w.RunOnce(t.Context(), migration); err == nil || !slices.Equal(f.calls, []string{"DescribeClusters"}) {
		t.Errorf("%v, calls %v", err, f.calls)
	}
}
