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
// aws-foundation at 0745c6b.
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

func TestAnApplicationsNameFollowsTheFoundationsRules(t *testing.T) {
	for _, name := range []string{"booking", "trainer-booking", "a", "app2", "a-1-b", strings.Repeat("a", MaxApplicationName)} {
		if _, err := NewApplication(name); err != nil {
			t.Errorf("%q was refused: %v", name, err)
		}
	}
	for name, want := range map[string]string{
		"":         "use a lowercase letter",
		"Booking":  "use a lowercase letter",
		"2booking": "use a lowercase letter",
		"a--b":     "use a lowercase letter",
		"a-":       "use a lowercase letter",
		"a_b":      "use a lowercase letter",
		"a/b":      "use a lowercase letter",
		"a*":       "use a lowercase letter",
		strings.Repeat("a", MaxApplicationName+1): "27 characters at most",
		"foundation":         "the foundation or AWS keeps",
		"rds-db-credentials": "the foundation or AWS keeps",
		"aws-thing":          "starts with aws",
		"booking-migrate":    "ends with -migrate",
	} {
		if _, err := NewApplication(name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got error %v, want %q", name, err, want)
		}
	}
}

// The longest application name must still fit a role's name, which is why
// it is as long as it is.
func TestTheLongestNameFitsARole(t *testing.T) {
	a := mustApplication(t, strings.Repeat("a", MaxApplicationName))
	for _, role := range Roles() {
		if name := a.Role(role); len(name) > 64 {
			t.Errorf("%s has %d characters; IAM allows 64", name, len(name))
		}
	}
	if longest := a.Role(MigrateExecutionRole); len(longest) != 64 {
		t.Errorf("the longest role name has %d characters, want exactly 64", len(longest))
	}
}

// A part of a name comes from a caller. It must not be able to make a name
// that reaches outside the application's own: a wildcard, a path, or a
// name that is another application's.
func TestAPartCantReachOutsideTheApplication(t *testing.T) {
	a := mustApplication(t, "booking")
	for _, bad := range []string{"", "*", "../other", "a/b", "A", "a b", "-a", "a-", "a--b", "a_b", "a.b"} {
		for kind, call := range map[string]func(string) (string, error){
			"task definition": a.TaskDefinition, "target group": a.TargetGroup, "log group": a.LogGroup,
			"secret": a.Secret, "repository": a.Repository,
		} {
			if name, err := call(bad); err == nil {
				t.Errorf("%s %q was accepted, as %q", kind, bad, name)
			}
		}
	}
}

func TestATargetGroupsNameFitsElasticLoadBalancing(t *testing.T) {
	a := mustApplication(t, "trainer-booking")
	if name, err := a.TargetGroup("edge"); err != nil || name != "trainer-booking-edge" {
		t.Errorf("TargetGroup() = %q, %v", name, err)
	}
	// 15 and a hyphen and 16 make 32, which fits; one more doesn't.
	if name, err := a.TargetGroup(strings.Repeat("e", 16)); err != nil || len(name) != 32 {
		t.Errorf("TargetGroup() = %q, %v", name, err)
	}
	if _, err := a.TargetGroup(strings.Repeat("e", 17)); err == nil || !strings.Contains(err.Error(), "allows 32") {
		t.Errorf("got error %v", err)
	}
}
