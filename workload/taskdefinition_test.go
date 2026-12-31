package workload

import (
	"maps"
	"slices"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// A task definition names the application's two roles, its secrets by ARN
// and the log group it writes to, for Fargate with a network interface of
// its own.
func TestATaskDefinitionSaysWhatTheTaskIsHanded(t *testing.T) {
	w, f := booking(t)
	if outcome, err := w.TryTaskDefinition(t.Context(), migration); err != nil || !outcome.Allowed() {
		t.Fatalf("%+v, %v", outcome, err)
	}
	in := f.asked["RegisterTaskDefinition"].(*ecs.RegisterTaskDefinitionInput)
	if *in.Family != "booking-try-ab12" || in.NetworkMode != "awsvpc" || !slices.Equal(in.RequiresCompatibilities, []ecstypes.Compatibility{"FARGATE"}) ||
		*in.ExecutionRoleArn != "arn:role/execution" || *in.TaskRoleArn != "arn:role/task" || in.RuntimePlatform.CpuArchitecture != "ARM64" || in.RuntimePlatform.OperatingSystemFamily != "LINUX" {
		t.Errorf("definition: %+v", in)
	}
	c := in.ContainerDefinitions[0]
	if len(in.ContainerDefinitions) != 1 || *c.Name != "try" || *c.Image != migration.Image || !slices.Equal(c.EntryPoint, migration.EntryPoint) || !slices.Equal(c.Command, migration.Command) || !*c.Essential {
		t.Errorf("container: %+v", c)
	}
	// In the names' order, whatever order the map gave them in.
	if len(c.Secrets) != 2 || *c.Secrets[0].Name != "DATABASE" || *c.Secrets[0].ValueFrom != "arn:secret:database" || *c.Secrets[1].Name != "PGPASSWORD" || *c.Secrets[1].ValueFrom != "arn:secret:password::" {
		t.Errorf("secrets: %+v", c.Secrets)
	}
	want := map[string]string{"awslogs-group": "/booking/try-ab12", "awslogs-region": "us-east-2", "awslogs-stream-prefix": "try"}
	if c.LogConfiguration.LogDriver != "awslogs" || !maps.Equal(c.LogConfiguration.Options, want) {
		t.Errorf("log: %+v", c.LogConfiguration)
	}
	if gone := f.asked["DeregisterTaskDefinition"].(*ecs.DeregisterTaskDefinitionInput); *gone.TaskDefinition != "arn:definition/booking-try-ab12:1" {
		t.Errorf("retired %q", *gone.TaskDefinition)
	}
	// An image whose architecture isn't said is left to Fargate's default.
	plain := migration
	plain.Architecture = ""
	if _, err := w.TryTaskDefinition(t.Context(), plain); err != nil || f.asked["RegisterTaskDefinition"].(*ecs.RegisterTaskDefinitionInput).RuntimePlatform != nil {
		t.Errorf("without an architecture: %v", err)
	}
}
