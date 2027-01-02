package workload

import (
	"regexp"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	"github.com/aws/smithy-go"
)

// What Amazon EC2 allows in a security group's description, from its own
// answer to one it refused: "strings less than 256 characters from the
// following set: a-zA-Z0-9. _-:/()#,@[]+=&;{}!$*".
var ec2Allows = regexp.MustCompile(`^[a-zA-Z0-9. _\-:/()#,@\[\]+=&;{}!$*]{1,255}$`)

// The first run against AWS was refused a security group for an apostrophe
// in its description, before any question of permission. Every trial that
// gives a description gives the one that keeps to EC2's rule.
func TestEveryDescriptionIsOneEC2Allows(t *testing.T) {
	if !ec2Allows.MatchString(description) {
		t.Errorf("EC2 doesn't allow the description %q", description)
	}
	for _, refused := range []string{"An application's", `A "trial"`, "naïve", strings.Repeat("a", 256), ""} {
		if ec2Allows.MatchString(refused) {
			t.Errorf("the rule here lets through %q, which EC2 refuses", refused)
		}
	}
	w, f := booking(t)
	for name, tr := range trials {
		if _, err := tr.run(w, t.Context()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for call, got := range map[string]*string{
		"CreateSecurityGroup": f.asked["CreateSecurityGroup"].(*ec2.CreateSecurityGroupInput).Description,
		"CreateSecret":        f.asked["CreateSecret"].(*secretsmanager.CreateSecretInput).Description,
		"CreateHttpNamespace": f.asked["CreateHttpNamespace"].(*servicediscovery.CreateHttpNamespaceInput).Description,
	} {
		if got == nil || *got != description {
			t.Errorf("%s was given another description: %v", call, got)
		}
	}
}

// AWS's message for a refusal names the role and its session, and EC2's
// adds an encoded message, an ID and a link. A run's summary can be public,
// so a reason keeps the code, the action and the resource, and no more.
// These are the shapes the first run against AWS came back with.
func TestAReasonKeepsTheActionAndTheResourceAndNoMore(t *testing.T) {
	account := strings.Repeat("7", 12)
	who := "User: arn:aws:sts::" + account + ":assumed-role/aws-foundation-app-booking-deploy/verify-1-1 "
	for name, test := range map[string]struct{ code, message, want string }{
		"ECS": {"AccessDeniedException",
			who + "is not authorized to perform: ecs:CreateCluster on resource: arn:aws:ecs:us-east-2:" + account + ":cluster/unowned because no identity-based policy allows the ecs:CreateCluster action",
			"AccessDeniedException: not allowed ecs:CreateCluster on arn:aws:ecs:us-east-2:" + account + ":cluster/unowned"},
		"EC2, with its encoded message and its link": {"UnauthorizedOperation",
			"You are not authorized to perform this operation. " + who + "is not authorized to perform: ec2:CreateSecurityGroup on resource: arn:aws:ec2:us-east-2:" + account + ":security-group/* because no identity-based policy allows the ec2:CreateSecurityGroup action. Go to https://console.example/details/abc for complete details. Encoded authorization failure message: mY0jeX7B6Y6p8eWgf",
			"UnauthorizedOperation: not allowed ec2:CreateSecurityGroup on arn:aws:ec2:us-east-2:" + account + ":security-group/*"},
		"a secret, whose resource is a name": {"AccessDeniedException",
			who + "is not authorized to perform: secretsmanager:CreateSecret on resource: unowned/try-fhio because no identity-based policy allows it",
			"AccessDeniedException: not allowed secretsmanager:CreateSecret on unowned/try-fhio"},
		"Cloud Map, which gives no reason": {"AccessDeniedException", "UnknownError", "AccessDeniedException: UnknownError"},
		"a message of another shape":       {"AccessDenied", "Nothing of the kind is allowed here. Go to https://console.example/x for more.", "AccessDenied: Nothing of the kind is allowed here"},
		// Another shape that names who asked: nothing of it is kept.
		"a message of another shape that names the role": {"AccessDenied",
			who + "may not do this here. See the policy.", "AccessDenied"},
		"one that names an ARN only": {"AccessDenied", "Access to arn:aws:s3:::a-bucket is denied.", "AccessDenied"},
		"a long message":             {"AccessDenied", strings.Repeat("no ", 100), "AccessDenied: " + strings.Repeat("no ", 100)[:200] + "…"},
	} {
		got := Reason(&smithy.GenericAPIError{Code: test.code, Message: test.message})
		if got != test.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, test.want)
		}
		for _, kept := range []string{"assumed-role", "verify-1-1", "https://", "Encoded", "mY0jeX7"} {
			if strings.Contains(got, kept) {
				t.Errorf("%s: the reason keeps %q: %q", name, kept, got)
			}
		}
	}
}

// An answer with a code and no message is its code, with nothing after it.
func TestAReasonWithNoMessageIsItsCode(t *testing.T) {
	if got := Reason(&smithy.GenericAPIError{Code: "AccessDenied"}); got != "AccessDenied" {
		t.Errorf("Reason() = %q", got)
	}
}
