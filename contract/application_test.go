package contract

import (
	"strings"
	"testing"
)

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
