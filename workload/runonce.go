package workload

import (
	"context"
	"errors"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// Ran is what became of a task that was run once.
type Ran struct {
	Outcome
	// Started says whether the container ran at all. A task that ECS
	// couldn't start, because its image couldn't be pulled or one of its
	// secrets couldn't be fetched, never did.
	Started bool
	// ExitCode is what the container ended with, if it ran.
	ExitCode int32
	// Stopped is why the task stopped, in AWS's words.
	Stopped string
	// Printed is the first lines the container printed, if any were asked
	// for.
	Printed []string
}

// run is one task being run once: what its steps share.
type run struct {
	w              Workload
	task           Task
	cluster, group string
	// definition and running are the ARNs of the registered task
	// definition and of the task, once there are any.
	definition, running string
	stopped             bool
	ran                 Ran
}

// RunOnce runs the task once in the application's cluster, waits for it to
// stop, and says what became of it. It makes what the task needs first, the
// cluster, a log group and a task definition, and removes all of it after,
// so what TryCluster says about running beside another trial or a first
// deployment holds here too.
//
// That the task ran and how it ended is not this trial's outcome: the
// outcome is whether AWS let the caller do each step. A container that
// exits with an error, and a task that ECS couldn't start, are both in
// what is returned, told apart by Started.
func (w Workload) RunOnce(ctx context.Context, task Task) (Ran, error) {
	family, group, err := w.taskNames()
	if err != nil {
		return Ran{}, err
	}
	r := &run{w: w, task: task, cluster: w.App.Cluster(), group: group}
	steps := append(w.cluster(), w.logGroup(group), w.definition(task, family, group, &r.definition), r.start(), r.wait())
	if task.Lines > 0 {
		steps = append(steps, r.read())
	}
	r.ran.Outcome, err = try(ctx, "task "+family, steps...)
	return r.ran, err
}

// start asks ECS to run the task. Taking it back stops the task if it
// hasn't stopped, because the cluster can't be deleted while one runs.
func (r *run) start() step {
	return step{what: "run the task", do: func(ctx context.Context) error {
		started, err := r.w.ECS.RunTask(ctx, &ecs.RunTaskInput{
			Cluster: &r.cluster, TaskDefinition: &r.definition, LaunchType: ecstypes.LaunchTypeFargate, Count: aws.Int32(1),
			NetworkConfiguration: &ecstypes.NetworkConfiguration{AwsvpcConfiguration: &ecstypes.AwsVpcConfiguration{
				Subnets: r.task.Subnets, SecurityGroups: r.task.SecurityGroups, AssignPublicIp: ecstypes.AssignPublicIpDisabled,
			}},
		})
		if err != nil {
			return err
		}
		if len(started.Tasks) > 0 && started.Tasks[0].TaskArn != nil {
			r.running = *started.Tasks[0].TaskArn
			return nil
		}
		// ECS took the request and started nothing.
		reason := "and gave no reason"
		if len(started.Failures) > 0 {
			reason = strings.TrimSpace(aws.ToString(started.Failures[0].Reason) + " " + aws.ToString(started.Failures[0].Detail))
		}
		return errors.New("ECS started none: " + reason)
	}, undo: func(ctx context.Context) error {
		if r.stopped {
			return nil
		}
		_, err := r.w.ECS.StopTask(ctx, &ecs.StopTaskInput{Cluster: &r.cluster, Task: &r.running, Reason: aws.String("The trial ended before the task did.")})
		if err != nil {
			return err
		}
		_, err = r.w.waitForTask(ctx, r.cluster, r.running)
		return err
	}}
}

// wait waits for the task to stop and notes how it ended. The wait is
// bounded by time as well as by looks, since a look can itself be slow.
func (r *run) wait() step {
	return step{what: "wait for the task to stop", do: func(ctx context.Context) error {
		waiting, cancel := context.WithTimeout(ctx, taskWait)
		defer cancel()
		done, err := r.w.waitForTask(waiting, r.cluster, r.running)
		if err != nil && ctx.Err() == nil && waiting.Err() != nil {
			return errNotStopped
		}
		if err != nil {
			return err
		}
		r.stopped = true
		r.ran.Stopped = strings.TrimSpace(string(done.StopCode) + ": " + aws.ToString(done.StoppedReason))
		for _, c := range done.Containers {
			if aws.ToString(c.Name) != container {
				continue
			}
			if c.ExitCode != nil {
				r.ran.Started, r.ran.ExitCode = true, *c.ExitCode
			}
			if reason := aws.ToString(c.Reason); reason != "" {
				r.ran.Stopped += " (" + reason + ")"
			}
		}
		return nil
	}}
}

// read reads the first lines the task printed. CloudWatch Logs can answer
// with a page that is empty or short while more follows, and the log group
// is deleted after the trial, so pages are followed until enough lines are
// read or the log ends, which is a token that no longer changes.
func (r *run) read() step {
	return step{what: "read what it printed", do: func(ctx context.Context) error {
		// awslogs names a stream <prefix>/<container>/<the task's ID>.
		stream := container + "/" + container + "/" + r.running[strings.LastIndex(r.running, "/")+1:]
		pages := cloudwatchlogs.NewGetLogEventsPaginator(r.w.Logs, &cloudwatchlogs.GetLogEventsInput{
			LogGroupName: &r.group, LogStreamName: &stream, StartFromHead: aws.Bool(true), Limit: &r.task.Lines,
		}, func(o *cloudwatchlogs.GetLogEventsPaginatorOptions) { o.StopOnDuplicateToken = true })
		lines := int(r.task.Lines)
		for range logPages {
			if !pages.HasMorePages() || len(r.ran.Printed) >= lines {
				break
			}
			page, err := pages.NextPage(ctx)
			if isCode(err, "ResourceNotFoundException") {
				return nil // the container printed nothing, or never ran
			}
			if err != nil {
				return err
			}
			for _, event := range page.Events {
				r.ran.Printed = append(r.ran.Printed, aws.ToString(event.Message))
			}
		}
		r.ran.Printed = r.ran.Printed[:min(len(r.ran.Printed), lines)]
		return nil
	}}
}
