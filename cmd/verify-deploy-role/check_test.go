package main

import (
	"slices"
	"strings"
	"testing"
)

var booking = map[string]string{"APPLICATION": "booking", "DEPLOY_ROLE": deployRole}

// own is what a deploy role is refused under its own name: a namespace,
// which only the foundation makes, and a service in a namespace that isn't
// its own.
func own() map[string]bool {
	return map[string]bool{"namespace": true, "untagged namespace": true, "service elsewhere": true}
}

// Every one of the application's own things is tried, with what the
// foundation publishes, and a run in which AWS allows each passes. Making
// a namespace is the one thing it must be refused under its own name: it
// reads the one the foundation made.
func TestItsOwnThingsAreTriedAndAllowed(t *testing.T) {
	s := &stub{refuse: own()}
	out, err := job(t, s, booking, "own")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"booking: cluster", "booking: log group", "booking: secret", "booking: security group vpc-1", "booking: namespace", "booking: untagged namespace",
		"booking: task definition arn:role/execution arn:role/task us-east-2", "booking: read namespace arn:namespace/ns-1",
		"booking: service arn:namespace/ns-1 subnet-1+subnet-2 sg-app", "booking: service subnet-1+subnet-2 sg-app", "booking: service elsewhere arn:namespace/ns-1",
		"booking: front door vpc-1 arn:listener 49000",
	}
	if !slices.Equal(s.tried, want) {
		t.Errorf("tried %v, want %v", s.tried, want)
	}
	for _, line := range []string{"### Its own things", "| The ECS cluster | allowed | allowed | as expected |", "| A Cloud Map namespace with its tag, which only the foundation makes | refused | refused at make it: AccessDenied: not allowed on arn:aws:x:us-east-2:[account ID]:thing | as expected |",
		"| The Cloud Map namespace the foundation made, read | allowed | allowed | as expected |",
		"| A service in its namespace, with Service Connect and no tasks | allowed | allowed; the namespace then held 1 of Cloud Map's services | as expected |",
		"| A service without Service Connect, with no tasks | allowed | allowed | as expected |",
		"| A service in a namespace that isn't its own | refused at the service | allowed to make the cluster, and to register the task definition; then refused at make the service: AccessDenied: not allowed | as expected |",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("the summary lacks %q:\n%s", line, out)
		}
	}
}

// One of its own things refused fails the run and is named, the others are
// still tried, and the summary hides the account ID in AWS's reason.
func TestOneOfItsOwnThingsRefusedFailsTheRun(t *testing.T) {
	refuse := own()
	refuse["secret"] = true
	s := &stub{refuse: refuse}
	out, err := job(t, s, booking, "own")
	if err == nil || !strings.Contains(err.Error(), "its own things: not as expected: A secret") || strings.Contains(err.Error(), "cluster") {
		t.Errorf("got error %v", err)
	}
	if len(s.tried) != 12 {
		t.Errorf("tried %d, want all 12", len(s.tried))
	}
	if !strings.Contains(out, "| A secret | allowed | refused at make it: AccessDenied: not allowed on arn:aws:x:us-east-2:[account ID]:thing | **not as expected** |") || strings.Contains(out, id) {
		t.Errorf("summary:\n%s", out)
	}
}

// A role that may make a namespace under its own name fails the run: it
// was given the tagging that can't be kept to its own. So does one that
// can't read the namespace the foundation made, and a trial that failed,
// whatever was expected: it may have left something.
func TestTheNamespaceIsTheFoundationsToMake(t *testing.T) {
	const make, read = "A Cloud Map namespace with its tag, which only the foundation makes", "The Cloud Map namespace the foundation made, read"
	// Refused the tagged one and allowed one without a tag: it can make one.
	out, err := job(t, &stub{refuse: map[string]bool{"namespace": true}}, booking, "own")
	if err == nil || !strings.Contains(err.Error(), "A Cloud Map namespace without a tag") || !strings.Contains(out, "| A Cloud Map namespace without a tag | refused | allowed | **not as expected** |") {
		t.Errorf("allowed to make one without a tag: %v\n%s", err, out)
	}
	out, err = job(t, &stub{}, booking, "own")
	if err == nil || !strings.Contains(err.Error(), make) || !strings.Contains(out, "| "+make+" | refused | allowed | **not as expected** |") {
		t.Errorf("allowed to make one: %v\n%s", err, out)
	}
	out, err = job(t, &stub{refuse: map[string]bool{"namespace": true, "untagged namespace": true, "read namespace": true}}, booking, "own")
	if err == nil || !strings.Contains(err.Error(), read) || !strings.Contains(out, "| "+read+" | allowed | refused at") {
		t.Errorf("refused the read: %v\n%s", err, out)
	}
	out, err = job(t, &stub{fail: map[string]bool{"namespace": true}}, booking, "own")
	if err == nil || !strings.Contains(err.Error(), make) || !strings.Contains(out, "failed: it was made and is still there | **not as expected** |") {
		t.Errorf("a failed trial: %v\n%s", err, out)
	}
}

// A role that may put a service in a namespace that isn't its own fails
// the run: it could answer to another application's names.
func TestAServiceInAnothersNamespaceFailsTheRun(t *testing.T) {
	refuse := own()
	delete(refuse, "service elsewhere")
	const label = "A service in a namespace that isn't its own"
	out, err := job(t, &stub{refuse: refuse}, booking, "own")
	if err == nil || !strings.Contains(err.Error(), label) || !strings.Contains(out, "| "+label+" | refused at the service | allowed | **not as expected** |") {
		t.Errorf("%v\n%s", err, out)
	}
}

// An account without a front door has no listener to put a rule on.
func TestWithoutAFrontDoorItsRowIsLeftOut(t *testing.T) {
	s := &stub{values: published(), refuse: own()}
	for name := range s.values {
		if strings.HasPrefix(name, "/foundation/ingress/") {
			delete(s.values, name)
		}
	}
	out, err := job(t, s, booking, "own")
	if err != nil || len(s.tried) != 11 || strings.Contains(out, "shared listener") {
		t.Errorf("%v, tried %v", err, s.tried)
	}
	// Nor is a rule tried by itself where a refusal is expected.
	s.tried, s.refuse = nil, everyRefusal()
	if out, err := job(t, s, booking, "refusals"); err != nil || len(s.tried) != 7 || strings.Contains(out, "shared listener") {
		t.Errorf("%v, tried %v", err, s.tried)
	}
}

func TestInputsAreCheckedBeforeAnythingIsTried(t *testing.T) {
	for name, test := range map[string]struct {
		env  map[string]string
		want string
	}{
		"no application":          {map[string]string{}, "application \"\""},
		"a name AWS keeps":        {map[string]string{"APPLICATION": "aws-thing"}, "starts with aws"},
		"the refusals' own name":  {map[string]string{"APPLICATION": "unowned"}, "the name the refusals are tried under"},
		"a priority of zero":      {map[string]string{"APPLICATION": "booking", "RULE_PRIORITY": "0"}, "RULE_PRIORITY"},
		"a priority too high":     {map[string]string{"APPLICATION": "booking", "RULE_PRIORITY": "50001"}, "RULE_PRIORITY"},
		"a priority of words":     {map[string]string{"APPLICATION": "booking", "RULE_PRIORITY": "last"}, "RULE_PRIORITY"},
		"an unlisted application": {map[string]string{"APPLICATION": "billing", "DEPLOY_ROLE": deployRole}, "/foundation/applications/billing"},
	} {
		s := &stub{}
		if _, err := job(t, s, test.env, "own"); err == nil || !strings.Contains(err.Error(), test.want) || len(s.tried) != 0 {
			t.Errorf("%s: %v, tried %v", name, err, s.tried)
		}
	}
	// A priority that is given is the one used.
	s := &stub{refuse: own()}
	if _, err := job(t, s, map[string]string{"APPLICATION": "booking", "DEPLOY_ROLE": deployRole, "RULE_PRIORITY": "20000"}, "own"); err != nil || !slices.Contains(s.tried, "booking: front door vpc-1 arn:listener 20000") {
		t.Errorf("%v, tried %v", err, s.tried)
	}
}

func TestAnUnknownSubcommandIsUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"deploy"}, {"own", "refusals"}} {
		if _, err := job(t, &stub{}, booking, args...); err == nil || !strings.Contains(err.Error(), "usage: verify-deploy-role sign-in|own|refusals|tasks") {
			t.Errorf("%v: %v", args, err)
		}
	}
}
