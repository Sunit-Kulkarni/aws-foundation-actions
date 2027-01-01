package main

import (
	"strings"
	"testing"
)

func TestTheSignInIsComparedWithWhatWasExpected(t *testing.T) {
	for name, test := range map[string]struct {
		expect, outcome, session string
		signedIn                 bool
		summary, want            string
	}{
		"let in as expected":          {"allowed", "success", "run-7", true, "allowed, as expected", ""},
		"let in, expected by default": {"", "success", "", true, "allowed, as expected", ""},
		"kept out as expected":        {"refused", "failure", "", false, "failed, as expected", ""},
		"no role, as expected":        {"none", "skipped", "", false, "not tried, because no role was given", ""},
		// A run with no role shows nothing about AWS, so it can't be the
		// refusal that a run from another branch is there to show.
		"no role when a refusal was meant": {"refused", "skipped", "", false, "", "nothing shows that AWS would refuse this run"},
		"a role when none was meant":       {"none", "failure", "", false, "", "EXPECT_SIGN_IN is none"},
		"let in when no role was meant":    {"none", "success", "", false, "", "EXPECT_SIGN_IN is none"},
		"let in when it shouldn't be":      {"refused", "success", "", false, "", "the role's trust is wider than it should be"},
		"kept out when it shouldn't":       {"allowed", "failure", "", false, "", "the sign-in failed, and the job was expected to be let in"},
		"no role when one was meant":       {"allowed", "skipped", "", false, "", "was skipped for want of a role"},
		"let in under another session":     {"allowed", "success", "run-8", false, "", "the job's session is run-7, not run-8"},
		"an expectation misspelt":          {"denied", "success", "", false, "", "EXPECT_SIGN_IN"},
		"a step that was cancelled":        {"allowed", "cancelled", "", false, "", "SIGN_IN_OUTCOME"},
		"no outcome passed":                {"allowed", "", "", false, "", "SIGN_IN_OUTCOME"},
	} {
		env := map[string]string{"EXPECT_SIGN_IN": test.expect, "SIGN_IN_OUTCOME": test.outcome, "DEPLOY_ROLE": deployRole, "ROLE_SESSION": test.session}
		out, err := job(t, &stub{}, env, "sign-in")
		if (test.want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: got error %v, want %q", name, err, test.want)
		}
		// The steps that follow are told the job is signed in only when
		// everything checked, and never by a run that then failed.
		if strings.Contains(out, "signed-in=true") != test.signedIn || !strings.Contains(out, test.summary) || test.summary == "" && strings.Contains(out, "expected") {
			t.Errorf("%s: printed %q", name, out)
		}
	}
	// The sign-in action goes on without a role and reports success, with
	// whatever credentials the runner has. That is no sign-in as the role.
	for name, test := range map[string]struct {
		s    *stub
		role string
		want string
	}{
		"as another role than the one asked for": {&stub{caller: "the-runners-own-role"}, deployRole, "not as the role aws-foundation-app-booking-deploy"},
		"with no role named":                     {&stub{}, "", "DEPLOY_ROLE is empty"},
	} {
		out, err := job(t, test.s, map[string]string{"SIGN_IN_OUTCOME": "success", "DEPLOY_ROLE": test.role}, "sign-in")
		if err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(out, "signed-in=true") {
			t.Errorf("%s: %v, printed %q", name, err, out)
		}
	}
}
