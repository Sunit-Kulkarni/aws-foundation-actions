package main

import (
	"slices"
	"strings"
	"testing"
)

// everyRefusal is every trial of another application's things, refused.
func everyRefusal() map[string]bool {
	return map[string]bool{
		"cluster unseen": true, "log group": true, "secret": true, "security group": true,
		"namespace": true, "untagged namespace": true, "task definition": true, "front door": true, "rule": true,
	}
}

// The same things are tried under another application's name, with the
// application's own roles, and each must be refused. The cluster is made
// without a look, and a rule is tried by itself, so that no creation hides
// behind the refusal of a step before it.
func TestAnothersThingsAreTriedAndRefused(t *testing.T) {
	s := &stub{refuse: everyRefusal()}
	out, err := job(t, s, booking, "refusals")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"unowned: cluster unseen", "unowned: log group", "unowned: secret", "unowned: security group vpc-1", "unowned: namespace", "unowned: untagged namespace",
		"unowned: task definition arn:role/execution arn:role/task us-east-2", "unowned: front door vpc-1 arn:listener 49000", "unowned: rule arn:listener 49000",
	}
	if !slices.Equal(s.tried, want) {
		t.Errorf("tried %v, want %v", s.tried, want)
	}
	// The foundation's namespace is the application's own, and isn't read here.
	if !strings.Contains(out, "### Another application's things") || strings.Contains(out, "read") || strings.Count(out, "| as expected |") != 9 {
		t.Errorf("summary:\n%s", out)
	}
}

// Each creation that AWS allows under another application's name fails
// the run and is named, also the two that a refused step before them used
// to hide: making the cluster, and a rule on the shared listener.
func TestEachThingOfAnothersThatIsAllowedFailsTheRun(t *testing.T) {
	for trial, label := range map[string]string{
		"log group": "A log group",
		// Refused the tagged namespace only for its tagging.
		"untagged namespace": "A Cloud Map namespace without a tag",
		"cluster unseen":     "The ECS cluster, made without a look",
		"rule":               "A rule on the shared listener, by itself",
	} {
		refuse := everyRefusal()
		delete(refuse, trial)
		s := &stub{refuse: refuse}
		out, err := job(t, s, booking, "refusals")
		if err == nil || !strings.Contains(err.Error(), "another application's things: not as expected: "+label) || !strings.Contains(out, "| "+label+" | refused | allowed | **not as expected** |") {
			t.Errorf("%s allowed: %v\n%s", trial, err, out)
		}
		if len(s.tried) != 9 {
			t.Errorf("%s allowed: tried %d, want all 9", trial, len(s.tried))
		}
	}
}

// A trial that made something of another application's and was refused
// only at a later step was allowed too much. That isn't the refusal that
// was expected, and the summary says what it was allowed.
func TestARefusalAfterSomethingWasMadeIsNoRefusal(t *testing.T) {
	all := everyRefusal()
	delete(all, "front door")
	s := &stub{refuse: all, late: map[string]bool{"front door": true}}
	out, err := job(t, s, booking, "refusals")
	if err == nil || !strings.Contains(err.Error(), "not as expected: A target group and a rule on the shared listener") {
		t.Errorf("got error %v", err)
	}
	if !strings.Contains(out, "| refused | allowed to make the target group; then refused at put a rule on the listener: AccessDenied: not allowed | **not as expected** |") {
		t.Errorf("summary:\n%s", out)
	}
	// Of its own things, the same answer is a plain refusal, and wrong too.
	s = &stub{refuse: own(), late: map[string]bool{"front door": true}}
	if _, err := job(t, s, booking, "own"); err == nil {
		t.Error("its own thing refused part-way passed")
	}
}
