package workload

import (
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// How the task ended is told apart from whether AWS let the caller run it.
// A container that ran and failed, and a task that ECS couldn't start, are
// both allowed trials; Started tells the two apart.
func TestATaskRunOnceSaysWhatBecameOfIt(t *testing.T) {
	exited := func(code int32) ecstypes.Task {
		return ecstypes.Task{StopCode: "EssentialContainerExited", StoppedReason: aws.String("Essential container in task exited"),
			Containers: []ecstypes.Container{{Name: aws.String("other"), ExitCode: aws.Int32(9)}, {Name: aws.String("try"), ExitCode: &code}}}
	}
	for name, test := range map[string]struct {
		task     ecstypes.Task
		started  bool
		exitCode int32
		stopped  string
	}{
		"it ran and succeeded": {exited(0), true, 0, "EssentialContainerExited: Essential container in task exited"},
		"it ran and failed":    {exited(3), true, 3, "EssentialContainerExited: Essential container in task exited"},
		"it never started": {ecstypes.Task{StopCode: "TaskFailedToStart", StoppedReason: aws.String("ResourceInitializationError: unable to pull secrets"),
			Containers: []ecstypes.Container{{Name: aws.String("try"), Reason: aws.String("AccessDeniedException: not the role's secret")}}},
			false, 0, "TaskFailedToStart: ResourceInitializationError: unable to pull secrets (AccessDeniedException: not the role's secret)"},
	} {
		w, f := booking(t)
		f.task, f.printed = test.task, []string{"password has 32 characters", "done"}
		ran, err := w.RunOnce(t.Context(), migration)
		if err != nil || !ran.Allowed() || ran.Started != test.started || ran.ExitCode != test.exitCode || ran.Stopped != test.stopped {
			t.Errorf("%s: %+v, %v", name, ran, err)
		}
		if !slices.Equal(ran.Printed, f.printed) {
			t.Errorf("%s: printed %v", name, ran.Printed)
		}
		for _, removed := range []string{"DeregisterTaskDefinition", "DeleteLogGroup", "DeleteCluster"} {
			if !slices.Contains(f.calls, removed) {
				t.Errorf("%s: %s wasn't called", name, removed)
			}
		}
		// It stopped by itself, so it isn't asked to.
		if slices.Contains(f.calls, "StopTask") {
			t.Errorf("%s: a stopped task was asked to stop", name)
		}
	}

	w, f := booking(t)
	if _, err := w.RunOnce(t.Context(), migration); err != nil {
		t.Fatal(err)
	}
	run := f.asked["RunTask"].(*ecs.RunTaskInput)
	network := run.NetworkConfiguration.AwsvpcConfiguration
	if *run.Cluster != "booking" || *run.TaskDefinition != "arn:definition/booking-try-ab12:1" || run.LaunchType != "FARGATE" || *run.Count != 1 ||
		!slices.Equal(network.Subnets, migration.Subnets) || !slices.Equal(network.SecurityGroups, migration.SecurityGroups) || network.AssignPublicIp != "DISABLED" {
		t.Errorf("run: %+v, network %+v", run, network)
	}
	look := f.asked["DescribeTasks"].(*ecs.DescribeTasksInput)
	if *look.Cluster != "booking" || !slices.Equal(look.Tasks, []string{"arn:task/booking/0123abcd"}) {
		t.Errorf("look: %+v", look)
	}
	log := f.asked["GetLogEvents"].(*cloudwatchlogs.GetLogEventsInput)
	if *log.LogGroupName != "/booking/try-ab12" || *log.LogStreamName != "try/try/0123abcd" || !*log.StartFromHead {
		t.Errorf("log: %+v", log)
	}
}

// A task that printed nothing has no log stream, which is no error. And no
// lines are read unless some are asked for.
func TestWhatATaskPrintedIsReadOnlyIfAskedFor(t *testing.T) {
	w, f := booking(t)
	f.printed = nil
	if ran, err := w.RunOnce(t.Context(), migration); err != nil || !ran.Allowed() || len(ran.Printed) != 0 {
		t.Errorf("no stream: %+v, %v", ran, err)
	}
	w, f = booking(t)
	quiet := migration
	quiet.Lines = 0
	if _, err := w.RunOnce(t.Context(), quiet); err != nil || slices.Contains(f.calls, "GetLogEvents") {
		t.Errorf("no lines asked for: %v, calls %v", err, f.calls)
	}
}

// CloudWatch Logs can answer with a short page while more follows. The log
// group is deleted after the trial, so what isn't read now is lost: pages
// are followed until enough lines are read or the log ends.
func TestWhatATaskPrintedIsReadPageByPage(t *testing.T) {
	lines := []string{"one", "two", "three", "four", "five", "six", "seven"}
	for name, test := range map[string]struct {
		pageSize int
		want     []string
		calls    int
	}{
		"short pages, more than asked for": {2, lines[:5], 3},
		"one page with all of it":          {0, lines[:5], 1},
	} {
		w, f := booking(t)
		f.printed, f.pageSize = lines, test.pageSize
		ran, err := w.RunOnce(t.Context(), migration)
		reads := 0
		for _, call := range f.calls {
			if call == "GetLogEvents" {
				reads++
			}
		}
		if err != nil || !slices.Equal(ran.Printed, test.want) || reads != test.calls {
			t.Errorf("%s: printed %v in %d reads, %v", name, ran.Printed, reads, err)
		}
	}
	// Fewer lines than asked for: read to the end, which is a token that
	// no longer changes.
	w, f := booking(t)
	f.printed, f.pageSize = lines[:3], 2
	if ran, err := w.RunOnce(t.Context(), migration); err != nil || !slices.Equal(ran.Printed, lines[:3]) {
		t.Errorf("a short log: %v, %v", ran.Printed, err)
	}
}

// ECS can take the request and start nothing, for want of capacity or of a
// subnet. That is an error with ECS's reason, and what was made is removed.
func TestATaskThatECSStartsNoneOfIsAnError(t *testing.T) {
	w, f := booking(t)
	f.noTask = "RESOURCE:ENI"
	ran, err := w.RunOnce(t.Context(), migration)
	if err == nil || !strings.Contains(err.Error(), "ECS started none: RESOURCE:ENI") || !ran.Allowed() || ran.Started {
		t.Errorf("%+v, %v", ran, err)
	}
	if !slices.Contains(f.calls, "DeleteCluster") || slices.Contains(f.calls, "StopTask") || slices.Contains(f.calls, "DescribeTasks") {
		t.Errorf("calls %v", f.calls)
	}
}
