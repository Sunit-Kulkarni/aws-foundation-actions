package contract

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func mustApplication(t *testing.T, name string) Application {
	t.Helper()
	a, err := NewApplication(name)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func must(t *testing.T) func(string, error) string {
	return func(name string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return name
	}
}

// TestEveryNameOfAnApplication lists, as plain text, every name this package
// gives. The same names are in aws-foundation, in internal/foundation and
// projects/applications, and the two are kept in step by hand: a difference
// here is a deployment that the application's role refuses. Compared with
// aws-foundation at 5da8b2f.
func TestEveryNameOfAnApplication(t *testing.T) {
	a, ok := mustApplication(t, "booking"), must(t)
	var b strings.Builder
	line := func(what, name string) { fmt.Fprintf(&b, "%-28s %s\n", what, name) }
	line("cluster", a.Cluster())
	line("task definition, edge", ok(a.TaskDefinition("edge")))
	line("target group, edge", ok(a.TargetGroup("edge")))
	line("log group, edge", ok(a.LogGroup("edge")))
	line("secret, service-auth-key", ok(a.Secret("service-auth-key")))
	line("repository, edge", ok(a.Repository("edge")))
	line("release repository, edge", ok(a.ReleaseRepository("edge")))
	line("registry", RegistryAddress("account", "us-east-2"))
	line("role, "+PushRole, a.Role(PushRole))
	line("tag", fmt.Sprint(a.Tags()))
	for _, role := range Roles() {
		line("role, "+role, a.Role(role))
	}
	line("its parameters", a.Parameters())
	line("network parameters", NetworkParameters)
	line("ingress parameters", IngressParameters)
	line("database parameters", DatabaseParameters)
	line("shared load balancer", LoadBalancer)
	line("tiers", LoadBalancerTier+" "+AppTier+" "+DatabaseTier)
	line("longest application name", fmt.Sprint(MaxApplicationName))
	want := `cluster                      booking
task definition, edge        booking-edge
target group, edge           booking-edge
log group, edge              /booking/edge
secret, service-auth-key     booking/service-auth-key
repository, edge             booking/edge
release repository, edge     booking/release/edge
registry                     account.dkr-ecr.us-east-2.on.aws
role, push                   aws-foundation-app-booking-push
tag                          map[application:booking]
role, deploy                 aws-foundation-app-booking-deploy
role, execution              aws-foundation-app-booking-execution
role, migrate-execution      aws-foundation-app-booking-migrate-execution
role, task                   aws-foundation-app-booking-task
its parameters               /foundation/applications/booking
network parameters           /foundation/network
ingress parameters           /foundation/ingress
database parameters          /foundation/database
shared load balancer         foundation
tiers                        load-balancer app database
longest application name     27
`
	if got := b.String(); got != want {
		t.Errorf("names:\n%s\nwant:\n%s", got, want)
	}
}

// A read requires a parameter for each role. A caller that changed the list
// it was given must not change what the next read requires.
func TestACallerCantChangeTheRoles(t *testing.T) {
	want := []string{"deploy", "execution", "migrate-execution", "task"}
	mine := Roles()
	if !slices.Equal(mine, want) {
		t.Fatalf("Roles() = %v, want %v", mine, want)
	}
	mine[0] = "administrator"
	mine = append(mine[:1], mine[2:]...)
	if got := Roles(); !slices.Equal(got, want) || len(mine) != 3 {
		t.Errorf("after a caller changed its list, Roles() = %v, want %v", got, want)
	}
	s := account()
	delete(s.values, "/foundation/applications/booking/roles/execution/arn")
	if _, err := mustApplication(t, "booking").Read(t.Context(), s); err == nil || !strings.Contains(err.Error(), "roles/execution/arn is missing") {
		t.Errorf("a read no longer requires the execution role: %v", err)
	}
}
