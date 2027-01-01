package workload

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	sdtypes "github.com/aws/aws-sdk-go-v2/service/servicediscovery/types"
)

// Cloud Map makes a namespace in its own time. One it gives up on isn't
// there, so there is nothing to remove. One it is still making when the
// wait ends may be there, without an ID to remove it by: that is said.
func TestANamespaceCloudMapDoesntFinish(t *testing.T) {
	w, f := booking(t)
	f.operation = sdtypes.OperationStatusFail
	outcome, err := w.TryNamespace(t.Context())
	if err == nil || !strings.Contains(err.Error(), "its operation failed: as Cloud Map says it") || strings.Contains(err.Error(), "still there") || !outcome.Allowed() {
		t.Errorf("failed: outcome %+v, %v", outcome, err)
	}
	if slices.Contains(f.calls, "DeleteNamespace") {
		t.Errorf("failed: something was removed: %v", f.calls)
	}

	w, f = booking(t)
	f.operation = sdtypes.OperationStatusPending
	_, err = w.TryNamespace(t.Context())
	if err == nil || !strings.Contains(err.Error(), "hadn't finished after two minutes") || !strings.Contains(err.Error(), "still there") || !strings.Contains(err.Error(), "look for it by name") {
		t.Errorf("never finished: %v", err)
	}
	if got := len(f.calls); got != 61 {
		t.Errorf("never finished: %d calls, want one to make it and 60 looks", got)
	}

	// The real pause ends when the run is cancelled.
	w, f = booking(t)
	f.operation = sdtypes.OperationStatusPending
	w.Pause = nil
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := w.TryNamespace(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
	}
}

// The namespace the foundation made is read by the ID that ends its ARN,
// and nothing is made. A refusal is an answer. A namespace under another
// name, or one whose ARN isn't the one published, is what the foundation
// published wrong, and an error.
func TestTheFoundationsNamespaceIsRead(t *testing.T) {
	const arn = "arn:aws:servicediscovery:us-east-2:1:namespace/ns-9"
	w, f := booking(t)
	f.namespace, f.namespaceARN = "booking", arn
	outcome, err := w.ReadNamespace(t.Context(), arn)
	if err != nil || !outcome.Allowed() || len(outcome.Made) != 0 || !slices.Equal(f.calls, []string{"GetNamespace"}) {
		t.Errorf("outcome %+v, %v, calls %v", outcome, err, f.calls)
	}
	if got := f.asked["GetNamespace"].(*servicediscovery.GetNamespaceInput); *got.Id != "ns-9" {
		t.Errorf("read by %q", *got.Id)
	}

	w, f = booking(t)
	f.fail["GetNamespace"] = code("AccessDeniedException")
	if outcome, err := w.ReadNamespace(t.Context(), arn); err != nil || !outcome.RefusedOutright() {
		t.Errorf("refused: outcome %+v, %v", outcome, err)
	}

	w, f = booking(t)
	f.namespace, f.namespaceARN = "billing", arn
	if _, err := w.ReadNamespace(t.Context(), arn); err == nil || !strings.Contains(err.Error(), `it is named "billing"`) {
		t.Errorf("another's name: %v", err)
	}

	// The same ID in another account or Region, or after no ARN at all.
	for _, published := range []string{"arn:aws:servicediscovery:eu-west-1:2:namespace/ns-9", "ns-9", "nonsense/ns-9"} {
		w, f = booking(t)
		f.namespace, f.namespaceARN = "booking", arn
		if _, err := w.ReadNamespace(t.Context(), published); err == nil || !strings.Contains(err.Error(), "the foundation published") {
			t.Errorf("%s: %v", published, err)
		}
	}
}

// A namespace with no tag is made like a tagged one, and removed.
func TestANamespaceWithoutATag(t *testing.T) {
	w, f := booking(t)
	outcome, err := w.TryNamespaceUntagged(t.Context())
	if err != nil || !outcome.Allowed() || !strings.HasSuffix(outcome.Thing, ", without a tag") || !slices.Contains(f.calls, "DeleteNamespace") {
		t.Errorf("outcome %+v, %v, calls %v", outcome, err, f.calls)
	}
	if got := f.asked["CreateHttpNamespace"].(*servicediscovery.CreateHttpNamespaceInput); len(got.Tags) != 0 {
		t.Errorf("it was made with tags: %+v", got.Tags)
	}
}
