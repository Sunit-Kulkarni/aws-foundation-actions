package workload

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
)

// TryLogGroup makes one of the application's log groups, sets how long it
// keeps, and deletes it.
func (w Workload) TryLogGroup(ctx context.Context) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name, err := w.App.LogGroup("try-" + own)
	if err != nil {
		return Outcome{}, err
	}
	return try(ctx, "log group "+name,
		w.logGroup(name),
		step{what: "set how long it keeps", do: func(ctx context.Context) error {
			_, err := w.Logs.PutRetentionPolicy(ctx, &cloudwatchlogs.PutRetentionPolicyInput{LogGroupName: &name, RetentionInDays: aws.Int32(1)})
			return err
		}},
	)
}

// logGroup is the step that makes a log group of the application's, for as
// long as a trial needs one.
func (w Workload) logGroup(name string) step {
	return step{what: "make the log group", do: func(ctx context.Context) error {
		_, err := w.Logs.CreateLogGroup(ctx, &cloudwatchlogs.CreateLogGroupInput{LogGroupName: &name, Tags: w.App.Tags()})
		return err
	}, undo: func(ctx context.Context) error {
		_, err := w.Logs.DeleteLogGroup(ctx, &cloudwatchlogs.DeleteLogGroupInput{LogGroupName: &name})
		return err
	}}
}
