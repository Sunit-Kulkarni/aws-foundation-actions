package workload

import (
	"context"
	"strconv"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	logstypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

func (f *fake) DescribeClusters(ctx context.Context, in *ecs.DescribeClustersInput, _ ...func(*ecs.Options)) (*ecs.DescribeClustersOutput, error) {
	out := &ecs.DescribeClustersOutput{}
	if f.cluster != "" {
		out.Clusters = []ecstypes.Cluster{{ClusterName: &in.Clusters[0], Status: &f.cluster}}
	}
	return out, f.call(ctx, "DescribeClusters", in)
}

func (f *fake) CreateCluster(ctx context.Context, in *ecs.CreateClusterInput, _ ...func(*ecs.Options)) (*ecs.CreateClusterOutput, error) {
	// ECS answers with the cluster: the one it made, with the tags asked
	// for, or the one that was there, with its own.
	out := &ecs.CreateClusterOutput{Cluster: &ecstypes.Cluster{ClusterName: in.ClusterName, Tags: in.Tags}}
	if f.cluster != "" {
		out.Cluster.Tags = nil
	}
	return out, f.call(ctx, "CreateCluster", in)
}

func (f *fake) DeleteCluster(ctx context.Context, in *ecs.DeleteClusterInput, _ ...func(*ecs.Options)) (*ecs.DeleteClusterOutput, error) {
	return &ecs.DeleteClusterOutput{}, f.call(ctx, "DeleteCluster", in)
}

func (f *fake) RegisterTaskDefinition(ctx context.Context, in *ecs.RegisterTaskDefinitionInput, _ ...func(*ecs.Options)) (*ecs.RegisterTaskDefinitionOutput, error) {
	return &ecs.RegisterTaskDefinitionOutput{TaskDefinition: &ecstypes.TaskDefinition{TaskDefinitionArn: aws.String("arn:definition/" + *in.Family + ":1")}}, f.call(ctx, "RegisterTaskDefinition", in)
}

func (f *fake) DeregisterTaskDefinition(ctx context.Context, in *ecs.DeregisterTaskDefinitionInput, _ ...func(*ecs.Options)) (*ecs.DeregisterTaskDefinitionOutput, error) {
	return &ecs.DeregisterTaskDefinitionOutput{}, f.call(ctx, "DeregisterTaskDefinition", in)
}

func (f *fake) RunTask(ctx context.Context, in *ecs.RunTaskInput, _ ...func(*ecs.Options)) (*ecs.RunTaskOutput, error) {
	if err := f.call(ctx, "RunTask", in); err != nil {
		return nil, err
	}
	if f.noTask != "" {
		return &ecs.RunTaskOutput{Failures: []ecstypes.Failure{{Reason: &f.noTask}}}, nil
	}
	return &ecs.RunTaskOutput{Tasks: []ecstypes.Task{{TaskArn: aws.String("arn:task/booking/0123abcd")}}}, nil
}

func (f *fake) DescribeTasks(ctx context.Context, in *ecs.DescribeTasksInput, _ ...func(*ecs.Options)) (*ecs.DescribeTasksOutput, error) {
	if err := f.call(ctx, "DescribeTasks", in); err != nil {
		return nil, err
	}
	f.looks++
	if f.looks <= f.missing {
		return &ecs.DescribeTasksOutput{}, nil
	}
	task := f.task
	task.LastStatus = aws.String("RUNNING")
	if f.askedToStop || f.looks > f.missing+1 && !f.neverStops {
		task.LastStatus = aws.String("STOPPED")
	}
	return &ecs.DescribeTasksOutput{Tasks: []ecstypes.Task{task}}, nil
}

func (f *fake) StopTask(ctx context.Context, in *ecs.StopTaskInput, _ ...func(*ecs.Options)) (*ecs.StopTaskOutput, error) {
	if err := f.call(ctx, "StopTask", in); err != nil {
		return nil, err
	}
	f.askedToStop = true
	return &ecs.StopTaskOutput{}, nil
}

func (f *fake) GetLogEvents(ctx context.Context, in *cloudwatchlogs.GetLogEventsInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.GetLogEventsOutput, error) {
	if err := f.call(ctx, "GetLogEvents", in); err != nil {
		return nil, err
	}
	if f.printed == nil {
		return nil, code("ResourceNotFoundException")
	}
	// As CloudWatch Logs does: a page from where the token says, and at
	// the end the same token again.
	from, size := 0, len(f.printed)
	if in.NextToken != nil {
		from, _ = strconv.Atoi(*in.NextToken)
	}
	if f.pageSize > 0 {
		size = f.pageSize
	}
	to := min(from+size, from+int(*in.Limit), len(f.printed))
	out := &cloudwatchlogs.GetLogEventsOutput{NextForwardToken: aws.String(strconv.Itoa(to))}
	for _, line := range f.printed[from:to] {
		out.Events = append(out.Events, logstypes.OutputLogEvent{Message: aws.String(line)})
	}
	return out, nil
}

// counted is the namespace's count of services at this look.
func (f *fake) counted() *int32 {
	f.namespaceLooks++
	if f.namespaceLooks <= f.servicesLate {
		return aws.Int32(0)
	}
	return &f.services
}

func (f *fake) CreateService(ctx context.Context, in *ecs.CreateServiceInput, _ ...func(*ecs.Options)) (*ecs.CreateServiceOutput, error) {
	return &ecs.CreateServiceOutput{}, f.call(ctx, "CreateService", in)
}

// DeleteService answers with a service that is gone, or one that drains.
func (f *fake) DeleteService(ctx context.Context, in *ecs.DeleteServiceInput, _ ...func(*ecs.Options)) (*ecs.DeleteServiceOutput, error) {
	status := "INACTIVE"
	if f.drains > 0 {
		status = "DRAINING"
	}
	return &ecs.DeleteServiceOutput{Service: &ecstypes.Service{Status: &status}}, f.call(ctx, "DeleteService", in)
}

func (f *fake) DescribeServices(ctx context.Context, in *ecs.DescribeServicesInput, _ ...func(*ecs.Options)) (*ecs.DescribeServicesOutput, error) {
	status := "INACTIVE"
	if f.drainLooks++; f.drainLooks < f.drains {
		status = "DRAINING"
	}
	return &ecs.DescribeServicesOutput{Services: []ecstypes.Service{{Status: &status}}}, f.call(ctx, "DescribeServices", in)
}
