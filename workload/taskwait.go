package workload

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// taskWait is how long a task is waited for, and taskLooks how often it is
// looked at in that time, at five seconds a look. logPages is how many
// pages of a task's log are read at most.
var taskWait = 10 * time.Minute

const (
	taskLooks = 120
	logPages  = 20
)

var errNotStopped = errors.New("the task hadn't stopped after ten minutes")

// waitForTask waits until a task has stopped, and returns it. It ends when
// the context does.
//
// ECS doesn't always show a task in the first moments after it took the
// request to run it. A task it doesn't show is looked for again like one
// that is still running.
func (w Workload) waitForTask(ctx context.Context, cluster, task string) (ecstypes.Task, error) {
	for range taskLooks {
		if err := ctx.Err(); err != nil {
			return ecstypes.Task{}, err
		}
		got, err := w.ECS.DescribeTasks(ctx, &ecs.DescribeTasksInput{Cluster: &cluster, Tasks: []string{task}})
		if err != nil {
			return ecstypes.Task{}, err
		}
		if len(got.Tasks) > 0 && aws.ToString(got.Tasks[0].LastStatus) == "STOPPED" {
			return got.Tasks[0], nil
		}
		if err := w.pause(ctx, 5*time.Second); err != nil {
			return ecstypes.Task{}, err
		}
	}
	return ecstypes.Task{}, errNotStopped
}
