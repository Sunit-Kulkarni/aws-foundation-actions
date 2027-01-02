package workload

import (
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// Task is a container to run once on Fargate, as one of the application's
// tasks.
type Task struct {
	// ExecutionRole is the ARN of the role ECS starts the task with: it
	// pulls the image, fetches the secrets and writes the log.
	ExecutionRole string
	// TaskRole is the ARN of the role the container's own calls to AWS are
	// made with.
	TaskRole string
	// Image is the container's image, best named by its digest.
	Image string
	// Architecture is the image's: ARM64 or X86_64. Empty leaves it to
	// Fargate's default, X86_64.
	Architecture string
	// EntryPoint and Command are what the container runs. An empty
	// EntryPoint leaves the image's own, which then gets Command as its
	// arguments.
	EntryPoint, Command []string
	// Secrets are handed to the container as environment variables: each
	// variable's name, and the ARN of the secret its value is fetched from,
	// which may end in a JSON key. ECS fetches them as the execution role
	// before the container starts.
	Secrets map[string]string
	// Region is where the task's log group is.
	Region string
	// Subnets and SecurityGroups are where the task runs and what guards
	// it. It gets no public IPv4 address.
	Subnets        []string
	SecurityGroups []string
	// Lines is how many lines of what the container printed to read back,
	// at most. Zero reads none.
	Lines int32
	// Port is a port the container listens on, given a name in the task
	// definition. Zero is none. A service that others reach needs one.
	Port int32
}

// container names the one container of a trial's task.
const container = "try"

// definition is the steps that register a task definition for the task and
// retire it. family and group are the definition's family and the log group
// it writes to; arn receives the registered revision.
func (w Workload) definition(task Task, family, group string, arn *string) step {
	return step{what: "register the task definition", do: func(ctx context.Context) error {
		in := &ecs.RegisterTaskDefinitionInput{
			Family: &family, NetworkMode: ecstypes.NetworkModeAwsvpc,
			RequiresCompatibilities: []ecstypes.Compatibility{ecstypes.CompatibilityFargate},
			Cpu:                     aws.String("256"), Memory: aws.String("512"),
			ExecutionRoleArn: &task.ExecutionRole, TaskRoleArn: &task.TaskRole,
			ContainerDefinitions: []ecstypes.ContainerDefinition{{
				Name: aws.String(container), Image: &task.Image, EntryPoint: task.EntryPoint, Command: task.Command, Essential: aws.Bool(true),
				LogConfiguration: &ecstypes.LogConfiguration{LogDriver: ecstypes.LogDriverAwslogs, Options: map[string]string{
					"awslogs-group": group, "awslogs-region": task.Region, "awslogs-stream-prefix": container,
				}},
			}},
		}
		if task.Port != 0 {
			in.ContainerDefinitions[0].PortMappings = []ecstypes.PortMapping{{
				Name: aws.String(servicePortName), ContainerPort: &task.Port, Protocol: ecstypes.TransportProtocolTcp,
			}}
		}
		if task.Architecture != "" {
			in.RuntimePlatform = &ecstypes.RuntimePlatform{
				CpuArchitecture: ecstypes.CPUArchitecture(task.Architecture), OperatingSystemFamily: ecstypes.OSFamilyLinux,
			}
		}
		// In the names' order, so that the same task always asks the same.
		for _, name := range slices.Sorted(maps.Keys(task.Secrets)) {
			in.ContainerDefinitions[0].Secrets = append(in.ContainerDefinitions[0].Secrets,
				ecstypes.Secret{Name: aws.String(name), ValueFrom: aws.String(task.Secrets[name])})
		}
		made, err := w.ECS.RegisterTaskDefinition(ctx, in)
		if err != nil {
			return err
		}
		if made.TaskDefinition == nil || made.TaskDefinition.TaskDefinitionArn == nil {
			return errors.New("AWS registered it and named none")
		}
		*arn = *made.TaskDefinition.TaskDefinitionArn
		return nil
	}, undo: func(ctx context.Context) error {
		_, err := w.ECS.DeregisterTaskDefinition(ctx, &ecs.DeregisterTaskDefinitionInput{TaskDefinition: arn})
		return err
	}}
}

// TryTaskDefinition registers a task definition of the application's with
// the task's two roles, and retires it. Registering is where AWS decides
// whether the caller may hand those roles to a task. Nothing runs.
//
// A retired definition stays listed as inactive. Deleting it for good is
// another permission, which an application's role isn't given.
func (w Workload) TryTaskDefinition(ctx context.Context, task Task) (Outcome, error) {
	family, group, err := w.taskNames()
	if err != nil {
		return Outcome{}, err
	}
	var arn string
	return try(ctx, "task definition "+family, w.definition(task, family, group, &arn))
}

// taskNames are the family of a trial's task definition and the log group
// its task writes to, with the trial's mark.
func (w Workload) taskNames() (family, group string, err error) {
	own, err := w.own()
	if err != nil {
		return "", "", err
	}
	if family, err = w.App.TaskDefinition("try-" + own); err != nil {
		return "", "", err
	}
	group, err = w.App.LogGroup("try-" + own)
	return family, group, err
}
