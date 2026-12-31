package main

import (
	"strings"
	"testing"
)

// A runner can have AWS credentials of its own. A step that used them
// would try things in someone else's account, so every step that reaches
// AWS first checks that the job is the application's deploy role.
func TestNothingIsTriedUnlessTheJobIsTheDeployRole(t *testing.T) {
	for _, step := range []string{"own", "refusals", "tasks"} {
		env := map[string]string{"APPLICATION": "booking", "DATABASE": "appointments", "IMAGE": "registry/shell@sha256:abc", "DEPLOY_ROLE": deployRole, "ROLE_SESSION": "run-7"}
		s := &stub{caller: "the-runners-own-role", ran: asItShouldBe()}
		if _, err := job(t, s, env, step); err == nil || !strings.Contains(err.Error(), "not as the role aws-foundation-app-booking-deploy") || len(s.tried) != 0 {
			t.Errorf("%s as the runner's own role: %v, tried %v", step, err, s.tried)
		}
		env["ROLE_SESSION"] = "another-run"
		s = &stub{ran: asItShouldBe()}
		if _, err := job(t, s, env, step); err == nil || !strings.Contains(err.Error(), "the job's session is run-7") || len(s.tried) != 0 {
			t.Errorf("%s under another session: %v, tried %v", step, err, s.tried)
		}
		delete(env, "DEPLOY_ROLE")
		s = &stub{ran: asItShouldBe()}
		if _, err := job(t, s, env, step); err == nil || !strings.Contains(err.Error(), "DEPLOY_ROLE is empty") || len(s.tried) != 0 {
			t.Errorf("%s with no role named: %v, tried %v", step, err, s.tried)
		}
	}
}
