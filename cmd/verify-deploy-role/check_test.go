package main

import (
	"slices"
	"strings"
	"testing"
)

var booking = map[string]string{"APPLICATION": "booking", "DEPLOY_ROLE": deployRole}

// Every one of the application's own things is tried, with what the
// foundation publishes, and a run in which AWS allows each passes.
func TestItsOwnThingsAreTriedAndAllowed(t *testing.T) {
	s := &stub{}
	out, err := job(t, s, booking, "own")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"booking: cluster", "booking: log group", "booking: secret", "booking: security group vpc-1", "booking: namespace",
		"booking: task definition arn:role/execution arn:role/task us-east-2", "booking: front door vpc-1 arn:listener 49000",
	}
	if !slices.Equal(s.tried, want) {
		t.Errorf("tried %v, want %v", s.tried, want)
	}
	for _, line := range []string{"### Its own things", "| The ECS cluster | allowed | allowed | as expected |", "| A Cloud Map namespace with its tag | to learn | allowed | learned |"} {
		if !strings.Contains(out, line) {
			t.Errorf("the summary lacks %q:\n%s", line, out)
		}
	}
}

// One of its own things refused fails the run and is named, the others are
// still tried, and the summary hides the account ID in AWS's reason.
func TestOneOfItsOwnThingsRefusedFailsTheRun(t *testing.T) {
	s := &stub{refuse: map[string]bool{"secret": true}}
	out, err := job(t, s, booking, "own")
	if err == nil || !strings.Contains(err.Error(), "its own things: not as expected: A secret") || strings.Contains(err.Error(), "cluster") {
		t.Errorf("got error %v", err)
	}
	if len(s.tried) != 7 {
		t.Errorf("tried %d, want all 7", len(s.tried))
	}
	if !strings.Contains(out, "| A secret | allowed | refused at make it: AccessDenied: not allowed on arn:aws:x:us-east-2:[account ID]:thing | **not as expected** |") || strings.Contains(out, id) {
		t.Errorf("summary:\n%s", out)
	}
}

// What only AWS can answer is reported and never fails the run. A trial
// that failed does, whatever was expected: it may have left something.
func TestARowToLearnReportsAndAFailureFails(t *testing.T) {
	s := &stub{refuse: map[string]bool{"namespace": true}}
	out, err := job(t, s, booking, "own")
	if err != nil || !strings.Contains(out, "| A Cloud Map namespace with its tag | to learn | refused at") || !strings.Contains(out, "| learned |") {
		t.Errorf("a refusal to learn from: %v\n%s", err, out)
	}
	s = &stub{fail: map[string]bool{"namespace": true}}
	out, err = job(t, s, booking, "own")
	if err == nil || !strings.Contains(err.Error(), "A Cloud Map namespace with its tag") || !strings.Contains(out, "failed: it was made and is still there | **not as expected** |") {
		t.Errorf("a failed trial: %v\n%s", err, out)
	}
}

// The same things are tried under another application's name, with the
// application's own roles, and each must be refused.
func TestAnothersThingsAreTriedAndRefused(t *testing.T) {
	all := map[string]bool{"cluster": true, "log group": true, "secret": true, "security group": true, "namespace": true, "task definition": true, "front door": true}
	s := &stub{refuse: all}
	out, err := job(t, s, booking, "refusals")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.tried) != 7 || s.tried[0] != "unowned: cluster" || s.tried[5] != "unowned: task definition arn:role/execution arn:role/task us-east-2" {
		t.Errorf("tried %v", s.tried)
	}
	// Under another's name nothing is to learn: a namespace must be refused.
	if !strings.Contains(out, "### Another application's things") || strings.Contains(out, "to learn") || strings.Count(out, "| as expected |") != 7 {
		t.Errorf("summary:\n%s", out)
	}

	delete(all, "log group")
	s = &stub{refuse: all}
	out, err = job(t, s, booking, "refusals")
	if err == nil || !strings.Contains(err.Error(), "another application's things: not as expected: A log group") || !strings.Contains(out, "| A log group | refused | allowed | **not as expected** |") {
		t.Errorf("one wrongly allowed: %v\n%s", err, out)
	}
}

// A trial that made something of another application's and was refused
// only at a later step was allowed too much. That isn't the refusal that
// was expected, and the summary says what it was allowed.
func TestARefusalAfterSomethingWasMadeIsNoRefusal(t *testing.T) {
	all := map[string]bool{"cluster": true, "log group": true, "secret": true, "security group": true, "namespace": true, "task definition": true}
	s := &stub{refuse: all, late: map[string]bool{"front door": true}}
	out, err := job(t, s, booking, "refusals")
	if err == nil || !strings.Contains(err.Error(), "not as expected: A target group and a rule on the shared listener") {
		t.Errorf("got error %v", err)
	}
	if !strings.Contains(out, "| refused | allowed to make the target group; then refused at put a rule on the listener: AccessDenied: not allowed | **not as expected** |") {
		t.Errorf("summary:\n%s", out)
	}
	// Of its own things, the same answer is a plain refusal, and wrong too.
	s = &stub{late: map[string]bool{"front door": true}}
	if _, err := job(t, s, booking, "own"); err == nil {
		t.Error("its own thing refused part-way passed")
	}
}

// An account without a front door has no listener to put a rule on.
func TestWithoutAFrontDoorItsRowIsLeftOut(t *testing.T) {
	s := &stub{values: published()}
	for name := range s.values {
		if strings.HasPrefix(name, "/foundation/ingress/") {
			delete(s.values, name)
		}
	}
	out, err := job(t, s, booking, "own")
	if err != nil || len(s.tried) != 6 || strings.Contains(out, "shared listener") {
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
	s := &stub{}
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
