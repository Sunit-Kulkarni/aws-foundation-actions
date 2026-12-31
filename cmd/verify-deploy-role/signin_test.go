package main

import (
	"strings"
	"testing"
)

func TestTheSignInIsComparedWithWhatWasExpected(t *testing.T) {
	role := "arn:aws:iam::" + id + ":role/aws-foundation-app-booking-deploy"
	for name, test := range map[string]struct {
		expect, outcome, session string
		output, summary, want    string
	}{
		"let in as expected":           {"allowed", "success", "run-7", "signed-in=true", "allowed, as expected", ""},
		"let in, expected by default":  {"", "success", "", "signed-in=true", "allowed, as expected", ""},
		"kept out as expected":         {"refused", "failure", "", "signed-in=false", "failed, as expected", ""},
		"let in when it shouldn't be":  {"refused", "success", "", "signed-in=true", "", "the role's trust is wider than it should be"},
		"kept out when it shouldn't":   {"allowed", "failure", "", "signed-in=false", "", "was expected to be let in"},
		"let in under another session": {"allowed", "success", "run-8", "signed-in=true", "", "the job's session is run-7, not run-8"},
		"an expectation misspelt":      {"denied", "success", "", "", "", "EXPECT_SIGN_IN"},
		"a step that was skipped":      {"allowed", "skipped", "", "", "", "SIGN_IN_OUTCOME"},
		"no outcome passed":            {"allowed", "", "", "", "", "SIGN_IN_OUTCOME"},
	} {
		env := map[string]string{"EXPECT_SIGN_IN": test.expect, "SIGN_IN_OUTCOME": test.outcome, "DEPLOY_ROLE": role, "ROLE_SESSION": test.session}
		out, err := job(t, &stub{}, env, "sign-in")
		if (test.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got error %v, want %q", name, err, test.want)
		}
		if !strings.Contains(out, test.output) || !strings.Contains(out, test.summary) || test.summary == "" && strings.Contains(out, "as expected") {
			t.Errorf("%s: printed %q", name, out)
		}
	}
	// Let in as another role than the one asked for.
	_, err := job(t, &stub{caller: "aws-foundation-plan"}, map[string]string{"SIGN_IN_OUTCOME": "success", "DEPLOY_ROLE": role}, "sign-in")
	if err == nil || !strings.Contains(err.Error(), "not as the role aws-foundation-app-booking-deploy") {
		t.Errorf("another role: %v", err)
	}
}
