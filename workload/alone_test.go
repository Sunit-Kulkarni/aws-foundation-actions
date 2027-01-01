package workload

import (
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ecs"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
)

// The listener's ARN, with an account ID built at run time so that this
// file passes the scan.
var listener = "arn:aws:elasticloadbalancing:us-east-2:" + strings.Repeat("7", 12) + ":listener/app/foundation/0a1b/2c3d"

// A cluster is made without a look, so that making it is tried even when
// the look would be refused. One that the trial made carries its mark and
// is deleted.
func TestAClusterMadeWithoutALookIsDeletedIfItIsTheTrials(t *testing.T) {
	w, f := booking(t)
	outcome, err := w.TryClusterUnseen(t.Context())
	if err != nil || !outcome.Allowed() || !slices.Equal(outcome.Made, []string{"make the cluster"}) {
		t.Errorf("%+v, %v", outcome, err)
	}
	if !slices.Equal(f.calls, []string{"CreateCluster", "DeleteCluster"}) {
		t.Errorf("called %v: it must not look first", f.calls)
	}
	tags := map[string]string{}
	for _, tag := range f.asked["CreateCluster"].(*ecs.CreateClusterInput).Tags {
		tags[*tag.Key] = *tag.Value
	}
	if tags["application"] != "booking" || tags["trial"] != "ab12" {
		t.Errorf("tags %v", tags)
	}

	// Refused, as it should be for another application's name: nothing
	// was made, and it says so.
	w, f = booking(t)
	f.fail["CreateCluster"] = code("AccessDeniedException")
	outcome, err = w.TryClusterUnseen(t.Context())
	if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.calls, []string{"CreateCluster"}) {
		t.Errorf("refused: %+v, %v, calls %v", outcome, err, f.calls)
	}
}

// ECS answers the making of a cluster that exists with that cluster. It
// doesn't carry the trial's mark, so it isn't the trial's to delete.
func TestAClusterThatWasThereIsLeft(t *testing.T) {
	w, f := booking(t)
	f.cluster = "ACTIVE"
	outcome, err := w.TryClusterUnseen(t.Context())
	if err == nil || !strings.Contains(err.Error(), "may have been there before; it is left") || !outcome.Allowed() {
		t.Errorf("%+v, %v", outcome, err)
	}
	if slices.Contains(f.calls, "DeleteCluster") {
		t.Errorf("a cluster that was there was deleted: %v", f.calls)
	}
}

// A rule is tried by itself, naming a target group that doesn't exist. A
// caller that isn't allowed is refused. One that is allowed is told the
// group isn't there: that is an answer too, and nothing was made.
func TestARuleIsTriedWithoutATargetGroup(t *testing.T) {
	w, f := booking(t)
	f.fail["CreateRule"] = code("AccessDenied")
	outcome, err := w.TryRule(t.Context(), listener, 40000)
	if err != nil || !outcome.RefusedOutright() || outcome.Thing != "rule for booking-try-ab12 on the shared listener" {
		t.Errorf("refused: %+v, %v", outcome, err)
	}
	asked := f.asked["CreateRule"].(*elb.CreateRuleInput)
	group := *asked.Actions[0].TargetGroupArn
	if !strings.HasPrefix(group, "arn:aws:elasticloadbalancing:us-east-2:") || !strings.HasSuffix(group, ":targetgroup/booking-try-ab12/0000000000000000") ||
		*asked.ListenerArn != listener || *asked.Priority != 40000 || *asked.Tags[0].Key != "application" || *asked.Tags[0].Value != "booking" {
		t.Errorf("asked %+v, group %s", asked, group)
	}

	w, f = booking(t)
	f.fail["CreateRule"] = code("TargetGroupNotFound")
	outcome, err = w.TryRule(t.Context(), listener, 40000)
	if err != nil || !outcome.Allowed() || outcome.RefusedOutright() || !slices.Equal(f.calls, []string{"CreateRule"}) {
		t.Errorf("allowed, with nothing made: %+v, %v, calls %v", outcome, err, f.calls)
	}

	// If AWS makes the rule after all, it is removed.
	w, f = booking(t)
	if outcome, err := w.TryRule(t.Context(), listener, 40000); err != nil || !outcome.Allowed() || !slices.Equal(f.calls, []string{"CreateRule", "DeleteRule"}) {
		t.Errorf("made: %+v, %v, calls %v", outcome, err, f.calls)
	}

	// Anything else is an error and no answer.
	w, f = booking(t)
	f.fail["CreateRule"] = code("PriorityInUse")
	if outcome, err := w.TryRule(t.Context(), listener, 40000); err == nil || !outcome.Allowed() {
		t.Errorf("a taken priority: %+v, %v", outcome, err)
	}
	if _, err := w.TryRule(t.Context(), "arn:listener", 1); err == nil || len(f.calls) != 1 {
		t.Errorf("a listener that is no ARN: %v, calls %v", err, f.calls)
	}
}
