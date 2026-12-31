package workload

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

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
