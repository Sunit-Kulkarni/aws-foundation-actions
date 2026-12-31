package workload

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// ECS doesn't always show a task in the first moments after it took the
// request to run it. That is waited out, not taken for a task that is gone.
func TestATaskECSDoesntShowYetIsWaitedFor(t *testing.T) {
	w, f := booking(t)
	f.missing = 3
	f.task = ecstypes.Task{StopCode: "EssentialContainerExited", Containers: []ecstypes.Container{{Name: aws.String("try"), ExitCode: aws.Int32(0)}}}
	ran, err := w.RunOnce(t.Context(), migration)
	if err != nil || !ran.Started || slices.Contains(f.calls, "StopTask") || f.looks != 5 {
		t.Errorf("%+v, %v, %d looks, calls %v", ran, err, f.looks, f.calls)
	}
}

// The wait is bounded by time too, since a look can itself be slow.
func TestTheWaitForATaskEndsOnTime(t *testing.T) {
	defer func(was time.Duration) { taskWait = was }(taskWait)
	taskWait = 20 * time.Millisecond
	w, f := booking(t)
	f.neverStops = true
	f.on = map[string]func(){"DescribeTasks": func() { time.Sleep(15 * time.Millisecond) }}
	_, err := w.RunOnce(t.Context(), migration)
	if err == nil || !strings.Contains(err.Error(), "hadn't stopped after ten minutes") || f.looks > 10 {
		t.Errorf("%v after %d looks", err, f.looks)
	}
	// The task is stopped and everything removed, in time of its own.
	if !slices.Contains(f.calls, "StopTask") || !slices.Contains(f.calls, "DeleteCluster") || len(f.cancelled) != 0 {
		t.Errorf("calls %v, cancelled %v", f.calls, f.cancelled)
	}
}

// The wait for a task gives up after a stated time. The task is then asked
// to stop and waited for again, because the cluster can't be deleted while
// a task of it runs.
func TestATaskThatDoesntStopIsStopped(t *testing.T) {
	w, f := booking(t)
	f.neverStops = true
	ran, err := w.RunOnce(t.Context(), migration)
	if err == nil || !strings.Contains(err.Error(), "hadn't stopped after ten minutes") || strings.Contains(err.Error(), "still there") || ran.Started {
		t.Errorf("%+v, %v", ran, err)
	}
	stop := f.asked["StopTask"].(*ecs.StopTaskInput)
	if *stop.Cluster != "booking" || *stop.Task != "arn:task/booking/0123abcd" {
		t.Errorf("stop: %+v", stop)
	}
	at := slices.Index(f.calls, "StopTask")
	if at != 5+120 || !slices.Equal(f.calls[at:], []string{"StopTask", "DescribeTasks", "DeregisterTaskDefinition", "DeleteLogGroup", "DeleteCluster"}) {
		t.Errorf("StopTask at %d, then %v", at, f.calls[max(at, 0):])
	}

	// A run that is cancelled while it waits stops the task too.
	w, f = booking(t)
	f.neverStops = true
	ctx, cancel := context.WithCancel(t.Context())
	w.Pause = func(ctx context.Context, _ time.Duration) error { cancel(); return ctx.Err() }
	if _, err := w.RunOnce(ctx, migration); !errors.Is(err, context.Canceled) || !slices.Contains(f.calls, "StopTask") || !slices.Contains(f.calls, "DeleteCluster") || len(f.cancelled) != 0 {
		t.Errorf("cancelled: %v, calls %v, cancelled %v", err, f.calls, f.cancelled)
	}
}
