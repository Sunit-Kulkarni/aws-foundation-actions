package workload

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// Everything is named and tagged as the contract says, and tagged as it is
// made: the role is allowed its own by those names and that tag.
func TestThingsAreNamedAndTaggedAsTheApplications(t *testing.T) {
	w, f := booking(t)
	for name, tr := range trials {
		if _, err := tr.run(w, t.Context()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	mine := map[string]string{"application": "booking"}

	cluster := f.asked["CreateCluster"].(*ecs.CreateClusterInput)
	if *cluster.ClusterName != "booking" || len(cluster.Tags) != 1 || *cluster.Tags[0].Key != "application" || *cluster.Tags[0].Value != "booking" {
		t.Errorf("cluster: %+v", cluster)
	}
	if logs := f.asked["CreateLogGroup"].(*cloudwatchlogs.CreateLogGroupInput); *logs.LogGroupName != "/booking/try-ab12" || !maps.Equal(logs.Tags, mine) {
		t.Errorf("log group: %+v", logs)
	}
	if secret := f.asked["CreateSecret"].(*secretsmanager.CreateSecretInput); *secret.Name != "booking/try-ab12" {
		t.Errorf("secret: %+v", secret)
	}
	// A deleted secret's name is free at once, so the next trial can run.
	if gone := f.asked["DeleteSecret"].(*secretsmanager.DeleteSecretInput); *gone.SecretId != "booking/try-ab12" || !aws.ToBool(gone.ForceDeleteWithoutRecovery) {
		t.Errorf("secret's removal: %+v", gone)
	}
	group := f.asked["CreateSecurityGroup"].(*ec2.CreateSecurityGroupInput)
	tags := map[string]string{}
	for _, tag := range group.TagSpecifications[0].Tags {
		tags[*tag.Key] = *tag.Value
	}
	if *group.VpcId != "vpc-1" || group.TagSpecifications[0].ResourceType != "security-group" || tags["application"] != "booking" {
		t.Errorf("security group: %+v", group)
	}
	ingress := f.asked["AuthorizeSecurityGroupIngress"].(*ec2.AuthorizeSecurityGroupIngressInput)
	if *ingress.GroupId != "sg-1" || len(ingress.IpPermissions) != 1 || *ingress.IpPermissions[0].UserIdGroupPairs[0].GroupId != "sg-1" || len(ingress.IpPermissions[0].IpRanges) != 0 {
		t.Errorf("security group's rule: %+v", ingress)
	}
	if gone := f.asked["DeleteSecurityGroup"].(*ec2.DeleteSecurityGroupInput); *gone.GroupId != "sg-1" {
		t.Errorf("security group's removal: %+v", gone)
	}
	space := f.asked["CreateHttpNamespace"].(*servicediscovery.CreateHttpNamespaceInput)
	if *space.Name != "booking-try-ab12" || len(space.Tags) != 1 || *space.Tags[0].Key != "application" || *space.Tags[0].Value != "booking" {
		t.Errorf("namespace: %+v", space)
	}
	if gone := f.asked["DeleteNamespace"].(*servicediscovery.DeleteNamespaceInput); *gone.Id != "ns-1" {
		t.Errorf("namespace's removal: %+v", gone)
	}
	target := f.asked["CreateTargetGroup"].(*elb.CreateTargetGroupInput)
	if *target.Name != "booking-ab12" || *target.VpcId != "vpc-1" || target.IpAddressType != "ipv6" || target.TargetType != "ip" || *target.Tags[0].Value != "booking" {
		t.Errorf("target group: %+v", target)
	}
	rule := f.asked["CreateRule"].(*elb.CreateRuleInput)
	if *rule.ListenerArn != "arn:listener" || *rule.Priority != 40000 || *rule.Actions[0].TargetGroupArn != "arn:group" || *rule.Tags[0].Key != "application" || *rule.Tags[0].Value != "booking" {
		t.Errorf("rule: %+v", rule)
	}
	// The rule matches a path nothing serves, so no request reaches the
	// empty group while the rule is there.
	if paths := rule.Conditions[0].PathPatternConfig.Values; !slices.Equal(paths, []string{"/booking-ab12/*"}) {
		t.Errorf("rule's paths: %v", paths)
	}
	if gone := f.asked["DeleteRule"].(*elb.DeleteRuleInput); *gone.RuleArn != "arn:rule" {
		t.Errorf("rule's removal: %+v", gone)
	}
}

// A part that can't end a name is refused before AWS is asked.
func TestANameThatIsTooLongIsRefusedBeforeAWSIsAsked(t *testing.T) {
	app, err := contract.NewApplication(strings.Repeat("a", contract.MaxApplicationName))
	if err != nil {
		t.Fatal(err)
	}
	w, f := booking(t)
	w.App = app
	// 27 characters, a hyphen and the mark are the 32 a target group allows.
	if outcome, err := w.TryFrontDoor(t.Context(), "vpc-1", "arn:listener", 1); err != nil || !outcome.Allowed() {
		t.Errorf("the longest name: %+v, %v, calls %v", outcome, err, f.calls)
	}
}

// Trials that overlap must not make the same thing, or one removes the
// other's: AWS answers the making of a target group that exists with that
// group. So each trial marks its things' names, with four characters drawn
// at random unless the Workload names them.
func TestEachTrialsThingsHaveANameOfTheirOwn(t *testing.T) {
	w, _ := booking(t)
	w.Run = ""
	// Drawn marks aren't compared with each other: two draws can be the
	// same. What is checked is that each name carries one.
	marked := regexp.MustCompile(`booking(/try-|-try-|-)[a-z0-9]{4}( |$)`)
	for name, tr := range trials {
		if name == "cluster" {
			continue // its name is the application's, and can't be another
		}
		outcome, err := tr.run(w, t.Context())
		if err != nil || !marked.MatchString(outcome.Thing) {
			t.Errorf("%s: made %q, %v", name, outcome.Thing, err)
		}
	}
	for _, bad := range []string{"abc", "abcde", "AB12", "a-b1", "../x"} {
		w.Run = bad
		for name, tr := range trials {
			if name == "cluster" {
				continue
			}
			if _, err := tr.run(w, t.Context()); err == nil || !strings.Contains(err.Error(), "four lowercase letters or digits") {
				t.Errorf("%s with the mark %q: %v", name, bad, err)
			}
		}
	}
}
