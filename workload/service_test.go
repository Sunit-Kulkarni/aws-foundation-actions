package workload

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
)

const ownNamespace = "arn:aws:servicediscovery:us-east-2:1:namespace/ns-9"

// A service with Service Connect names the application's namespace and a
// named port of its task definition, asks for no tasks, and notes what the
// namespace then held. Cloud Map is asked again until it counts a service.
func TestAServiceWithServiceConnect(t *testing.T) {
	w, f := booking(t)
	f.services, f.servicesLate = 1, 2
	outcome, err := w.TryService(t.Context(), migration, ownNamespace)
	if err != nil || !outcome.Allowed() || outcome.Thing != "service booking-try-ab12, with Service Connect" {
		t.Fatalf("outcome %+v, %v", outcome, err)
	}
	if outcome.Noted != "the namespace then held 1 of Cloud Map's services" {
		t.Errorf("noted %q", outcome.Noted)
	}
	want := []string{
		"DescribeClusters", "CreateCluster", "RegisterTaskDefinition", "CreateService", "GetNamespace", "GetNamespace", "GetNamespace",
		"DeleteService", "DeregisterTaskDefinition", "DeleteCluster",
	}
	if !slices.Equal(f.calls, want) {
		t.Errorf("called %v, want %v", f.calls, want)
	}
	made := f.asked["CreateService"].(*ecs.CreateServiceInput)
	connect := made.ServiceConnectConfiguration
	if *made.Cluster != "booking" || *made.ServiceName != "booking-try-ab12" || aws.ToInt32(made.DesiredCount) != 0 || !connect.Enabled || *connect.Namespace != ownNamespace {
		t.Errorf("service: %+v, %+v", made, connect)
	}
	if s := connect.Services[0]; *s.PortName != "http" || *s.DiscoveryName != "booking-try-ab12" || *s.ClientAliases[0].Port != 8080 {
		t.Errorf("its Service Connect service: %+v", s)
	}
	network := made.NetworkConfiguration.AwsvpcConfiguration
	if !slices.Equal(network.Subnets, migration.Subnets) || !slices.Equal(network.SecurityGroups, migration.SecurityGroups) || network.AssignPublicIp != "DISABLED" {
		t.Errorf("its network: %+v", network)
	}
	ports := f.asked["RegisterTaskDefinition"].(*ecs.RegisterTaskDefinitionInput).ContainerDefinitions[0].PortMappings
	if len(ports) != 1 || *ports[0].Name != "http" || *ports[0].ContainerPort != 8080 {
		t.Errorf("the task definition's ports: %+v", ports)
	}
	if got := f.asked["GetNamespace"].(*servicediscovery.GetNamespaceInput); *got.Id != "ns-9" {
		t.Errorf("the namespace was read by %q", *got.Id)
	}
	if gone := f.asked["DeleteService"].(*ecs.DeleteServiceInput); *gone.Cluster != "booking" || *gone.Service != "booking-try-ab12" || !aws.ToBool(gone.Force) {
		t.Errorf("its removal: %+v", gone)
	}
}

// A namespace that never counts a service is an answer too, after half a
// minute of looks. A plain service names no namespace and reads none.
func TestAServiceThatCloudMapNeverCounts(t *testing.T) {
	w, f := booking(t)
	var waited time.Duration
	w.Pause = func(_ context.Context, d time.Duration) error { waited += d; return nil }
	outcome, err := w.TryService(t.Context(), migration, ownNamespace)
	if err != nil || outcome.Noted != "the namespace then held 0 of Cloud Map's services" || f.namespaceLooks != 7 || waited != 30*time.Second {
		t.Errorf("outcome %+v, %v, after %d looks and %s", outcome, err, f.namespaceLooks, waited)
	}
	w, f = booking(t)
	outcome, err = w.TryService(t.Context(), migration, "")
	if err != nil || outcome.Noted != "" || slices.Contains(f.calls, "GetNamespace") {
		t.Errorf("plain: outcome %+v, %v, calls %v", outcome, err, f.calls)
	}
	if made := f.asked["CreateService"].(*ecs.CreateServiceInput); made.ServiceConnectConfiguration != nil {
		t.Errorf("plain: it names Service Connect: %+v", made.ServiceConnectConfiguration)
	}
}

// A refusal to read the namespace is the outcome, with the service made
// before it, and notes nothing. The service is still removed.
func TestAServiceWhoseNamespaceCantBeRead(t *testing.T) {
	w, f := booking(t)
	f.fail["GetNamespace"] = code("AccessDeniedException")
	outcome, err := w.TryService(t.Context(), migration, ownNamespace)
	if err != nil || outcome.Allowed() || outcome.RefusedOutright() || outcome.Noted != "" || !strings.HasPrefix(outcome.Refused, "count the namespace's services") {
		t.Errorf("outcome %+v, %v", outcome, err)
	}
	if !slices.Contains(f.calls, "DeleteService") || !slices.Contains(f.calls, "DeleteCluster") {
		t.Errorf("not removed: %v", f.calls)
	}
}

// A deleted service that drains is waited for before its cluster is
// deleted. One that never lets go is an error that says so.
func TestADeletedServiceIsWaitedFor(t *testing.T) {
	w, f := booking(t)
	f.drains = 3
	if _, err := w.TryService(t.Context(), migration, ""); err != nil || f.drainLooks != 3 {
		t.Errorf("%v, after %d looks", err, f.drainLooks)
	}
	if last := f.calls[len(f.calls)-1]; last != "DeleteCluster" {
		t.Errorf("the last call was %s", last)
	}
	// It is given three minutes, which fit in the time a trial has to
	// remove what it made.
	w, f = booking(t)
	var waited time.Duration
	w.Pause = func(_ context.Context, d time.Duration) error { waited += d; return nil }
	f.drains = 99
	if _, err := w.TryService(t.Context(), migration, ""); waited != 3*time.Minute || waited >= cleanup {
		t.Errorf("waited %s of the %s a trial has, %v", waited, cleanup, err)
	}
	w, f = booking(t)
	f.drains = 99
	if _, err := w.TryService(t.Context(), migration, ""); err == nil || !strings.Contains(err.Error(), "still draining") || !strings.Contains(err.Error(), "still there") {
		t.Errorf("never gone: %v", err)
	}
}

// A service in a namespace that isn't the role's own names the role's own
// ARN with another ID. A refusal of the service is at MakeService, after
// the role's own cluster and task definition, and all of that is removed.
func TestAServiceInANamespaceThatIsntItsOwn(t *testing.T) {
	w, f := booking(t)
	f.fail["CreateService"] = code("AccessDeniedException")
	outcome, err := w.TryServiceElsewhere(t.Context(), migration, ownNamespace)
	if err != nil || !strings.HasPrefix(outcome.Refused, MakeService+": AccessDeniedException") {
		t.Fatalf("outcome %+v, %v", outcome, err)
	}
	// What was made before the refusal is the role's own, and is listed.
	if want := []string{"make the cluster", "register the task definition"}; !slices.Equal(outcome.Made, want) {
		t.Errorf("made %v, want %v", outcome.Made, want)
	}
	if outcome.Thing != "service booking-try-ab12, in a namespace that isn't its own" {
		t.Errorf("thing %q", outcome.Thing)
	}
	named := *f.asked["CreateService"].(*ecs.CreateServiceInput).ServiceConnectConfiguration.Namespace
	if named != "arn:aws:servicediscovery:us-east-2:1:namespace/ns-0000000000000000" || named == ownNamespace {
		t.Errorf("it named %q", named)
	}
	want := []string{"DescribeClusters", "CreateCluster", "RegisterTaskDefinition", "CreateService", "DeregisterTaskDefinition", "DeleteCluster"}
	if !slices.Equal(f.calls, want) {
		t.Errorf("called %v, want %v", f.calls, want)
	}
}

// A role that isn't held is told the namespace isn't there. That is
// allowed, with nothing made and so no service to delete. A service that
// was made after all is deleted. A refusal before the service, of the
// role's own cluster, is no refusal of the service.
func TestAServiceElsewhereThatIsAllowed(t *testing.T) {
	w, f := booking(t)
	f.fail["CreateService"] = code("NamespaceNotFoundException")
	outcome, err := w.TryServiceElsewhere(t.Context(), migration, ownNamespace)
	if err != nil || !outcome.Allowed() || outcome.Noted != "ECS looked for the namespace and found none, so nothing was made" {
		t.Errorf("not there: outcome %+v, %v", outcome, err)
	}
	// What it made is the cluster and the task definition, and no service.
	if want := []string{"make the cluster", "register the task definition"}; !slices.Equal(outcome.Made, want) {
		t.Errorf("not there: made %v, want %v", outcome.Made, want)
	}
	if slices.Contains(f.calls, "DeleteService") || slices.Contains(f.calls, "GetNamespace") || !slices.Contains(f.calls, "DeleteCluster") {
		t.Errorf("not there: called %v", f.calls)
	}

	w, f = booking(t)
	outcome, err = w.TryServiceElsewhere(t.Context(), migration, ownNamespace)
	if err != nil || !outcome.Allowed() || outcome.Noted != "" || !slices.Contains(f.calls, "DeleteService") {
		t.Errorf("made: outcome %+v, %v, calls %v", outcome, err, f.calls)
	}

	// A refusal of what is the role's own, before the service, is no
	// refusal of the service: the service was never tried, and that is an
	// error, so that the row can't pass untried.
	for _, before := range []string{"DescribeClusters", "CreateCluster", "RegisterTaskDefinition"} {
		w, f = booking(t)
		f.fail[before] = code("AccessDeniedException")
		outcome, err := w.TryServiceElsewhere(t.Context(), migration, ownNamespace)
		if err == nil || !strings.Contains(err.Error(), "the service was never tried") || slices.Contains(f.calls, "CreateService") {
			t.Errorf("%s refused: outcome %+v, %v, calls %v", before, outcome, err, f.calls)
		}
	}

	// In its own namespace, a namespace that isn't there is a failure.
	w, f = booking(t)
	f.fail["CreateService"] = code("NamespaceNotFoundException")
	if _, err := w.TryService(t.Context(), migration, ownNamespace); err == nil {
		t.Error("its own namespace not found passed")
	}
	if _, err := w.TryServiceElsewhere(t.Context(), migration, "ns-9"); err == nil || !strings.Contains(err.Error(), "not the ARN of a namespace") {
		t.Errorf("no ARN: %v", err)
	}
}
