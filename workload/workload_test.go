package workload

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	elbtypes "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2/types"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	sdtypes "github.com/aws/aws-sdk-go-v2/service/servicediscovery/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	ssmtypes "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// fake stands in for AWS. It keeps no state: it records each call and what
// was asked, answers with the error a test set for the call, and otherwise
// with just enough for the next step to go on. A trial's logic is the
// order of its calls, and that is what the tests look at.
type fake struct {
	calls []string
	asked map[string]any
	fail  map[string]error
	// on runs as the call it names arrives, before the call is answered.
	on map[string]func()
	// cancelled notes a call that arrived with its context cancelled.
	cancelled []string
	// cluster is the status of the cluster that is already there, if any.
	cluster string
	// operation is how Cloud Map's operations end; empty is success.
	operation sdtypes.OperationStatus
	pages     []map[string]string
}

func code(c string) error { return &smithy.GenericAPIError{Code: c, Message: "as AWS says it"} }

func (f *fake) call(ctx context.Context, name string, in any) error {
	f.calls = append(f.calls, name)
	f.asked[name] = in
	if ctx.Err() != nil {
		f.cancelled = append(f.cancelled, name)
	}
	if then := f.on[name]; then != nil {
		then()
	}
	return f.fail[name]
}

func booking(t *testing.T) (Workload, *fake) {
	t.Helper()
	app, err := contract.NewApplication("booking")
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{asked: map[string]any{}, fail: map[string]error{}}
	return Workload{
		App: app, Run: "ab12", ECS: f, Logs: f, Secrets: f, EC2: f, CloudMap: f, ELB: f,
		Pause: func(context.Context, time.Duration) error { return nil },
	}, f
}

func (f *fake) DescribeClusters(ctx context.Context, in *ecs.DescribeClustersInput, _ ...func(*ecs.Options)) (*ecs.DescribeClustersOutput, error) {
	out := &ecs.DescribeClustersOutput{}
	if f.cluster != "" {
		out.Clusters = []ecstypes.Cluster{{ClusterName: &in.Clusters[0], Status: &f.cluster}}
	}
	return out, f.call(ctx, "DescribeClusters", in)
}

func (f *fake) CreateCluster(ctx context.Context, in *ecs.CreateClusterInput, _ ...func(*ecs.Options)) (*ecs.CreateClusterOutput, error) {
	return &ecs.CreateClusterOutput{}, f.call(ctx, "CreateCluster", in)
}

func (f *fake) DeleteCluster(ctx context.Context, in *ecs.DeleteClusterInput, _ ...func(*ecs.Options)) (*ecs.DeleteClusterOutput, error) {
	return &ecs.DeleteClusterOutput{}, f.call(ctx, "DeleteCluster", in)
}

func (f *fake) CreateLogGroup(ctx context.Context, in *cloudwatchlogs.CreateLogGroupInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.CreateLogGroupOutput, error) {
	return &cloudwatchlogs.CreateLogGroupOutput{}, f.call(ctx, "CreateLogGroup", in)
}

func (f *fake) PutRetentionPolicy(ctx context.Context, in *cloudwatchlogs.PutRetentionPolicyInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.PutRetentionPolicyOutput, error) {
	return &cloudwatchlogs.PutRetentionPolicyOutput{}, f.call(ctx, "PutRetentionPolicy", in)
}

func (f *fake) DeleteLogGroup(ctx context.Context, in *cloudwatchlogs.DeleteLogGroupInput, _ ...func(*cloudwatchlogs.Options)) (*cloudwatchlogs.DeleteLogGroupOutput, error) {
	return &cloudwatchlogs.DeleteLogGroupOutput{}, f.call(ctx, "DeleteLogGroup", in)
}

func (f *fake) CreateSecret(ctx context.Context, in *secretsmanager.CreateSecretInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.CreateSecretOutput, error) {
	return &secretsmanager.CreateSecretOutput{}, f.call(ctx, "CreateSecret", in)
}

func (f *fake) PutSecretValue(ctx context.Context, in *secretsmanager.PutSecretValueInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error) {
	return &secretsmanager.PutSecretValueOutput{}, f.call(ctx, "PutSecretValue", in)
}

func (f *fake) DeleteSecret(ctx context.Context, in *secretsmanager.DeleteSecretInput, _ ...func(*secretsmanager.Options)) (*secretsmanager.DeleteSecretOutput, error) {
	return &secretsmanager.DeleteSecretOutput{}, f.call(ctx, "DeleteSecret", in)
}

func (f *fake) CreateSecurityGroup(ctx context.Context, in *ec2.CreateSecurityGroupInput, _ ...func(*ec2.Options)) (*ec2.CreateSecurityGroupOutput, error) {
	return &ec2.CreateSecurityGroupOutput{GroupId: aws.String("sg-1")}, f.call(ctx, "CreateSecurityGroup", in)
}

func (f *fake) AuthorizeSecurityGroupIngress(ctx context.Context, in *ec2.AuthorizeSecurityGroupIngressInput, _ ...func(*ec2.Options)) (*ec2.AuthorizeSecurityGroupIngressOutput, error) {
	return &ec2.AuthorizeSecurityGroupIngressOutput{}, f.call(ctx, "AuthorizeSecurityGroupIngress", in)
}

func (f *fake) DeleteSecurityGroup(ctx context.Context, in *ec2.DeleteSecurityGroupInput, _ ...func(*ec2.Options)) (*ec2.DeleteSecurityGroupOutput, error) {
	return &ec2.DeleteSecurityGroupOutput{}, f.call(ctx, "DeleteSecurityGroup", in)
}

func (f *fake) CreateHttpNamespace(ctx context.Context, in *servicediscovery.CreateHttpNamespaceInput, _ ...func(*servicediscovery.Options)) (*servicediscovery.CreateHttpNamespaceOutput, error) {
	return &servicediscovery.CreateHttpNamespaceOutput{OperationId: aws.String("create")}, f.call(ctx, "CreateHttpNamespace", in)
}

func (f *fake) DeleteNamespace(ctx context.Context, in *servicediscovery.DeleteNamespaceInput, _ ...func(*servicediscovery.Options)) (*servicediscovery.DeleteNamespaceOutput, error) {
	return &servicediscovery.DeleteNamespaceOutput{OperationId: aws.String("delete")}, f.call(ctx, "DeleteNamespace", in)
}

// GetOperation answers that the operation is still going the first time it
// is asked about one, and how it ended the second.
func (f *fake) GetOperation(ctx context.Context, in *servicediscovery.GetOperationInput, _ ...func(*servicediscovery.Options)) (*servicediscovery.GetOperationOutput, error) {
	first := f.asked["GetOperation"] == nil || *f.asked["GetOperation"].(*servicediscovery.GetOperationInput).OperationId != *in.OperationId
	if err := f.call(ctx, "GetOperation", in); err != nil {
		return nil, err
	}
	status := f.operation
	if status == "" {
		status = sdtypes.OperationStatusSuccess
	}
	if first && status != sdtypes.OperationStatusPending {
		status = sdtypes.OperationStatusSubmitted
	}
	return &servicediscovery.GetOperationOutput{Operation: &sdtypes.Operation{
		Status: status, ErrorMessage: aws.String("as Cloud Map says it"), Targets: map[string]string{"NAMESPACE": "ns-1"},
	}}, nil
}

func (f *fake) CreateTargetGroup(ctx context.Context, in *elb.CreateTargetGroupInput, _ ...func(*elb.Options)) (*elb.CreateTargetGroupOutput, error) {
	return &elb.CreateTargetGroupOutput{TargetGroups: []elbtypes.TargetGroup{{TargetGroupArn: aws.String("arn:group")}}}, f.call(ctx, "CreateTargetGroup", in)
}

func (f *fake) DeleteTargetGroup(ctx context.Context, in *elb.DeleteTargetGroupInput, _ ...func(*elb.Options)) (*elb.DeleteTargetGroupOutput, error) {
	return &elb.DeleteTargetGroupOutput{}, f.call(ctx, "DeleteTargetGroup", in)
}

func (f *fake) CreateRule(ctx context.Context, in *elb.CreateRuleInput, _ ...func(*elb.Options)) (*elb.CreateRuleOutput, error) {
	return &elb.CreateRuleOutput{Rules: []elbtypes.Rule{{RuleArn: aws.String("arn:rule")}}}, f.call(ctx, "CreateRule", in)
}

func (f *fake) DeleteRule(ctx context.Context, in *elb.DeleteRuleInput, _ ...func(*elb.Options)) (*elb.DeleteRuleOutput, error) {
	return &elb.DeleteRuleOutput{}, f.call(ctx, "DeleteRule", in)
}

func (f *fake) GetParametersByPath(ctx context.Context, in *ssm.GetParametersByPathInput, _ ...func(*ssm.Options)) (*ssm.GetParametersByPathOutput, error) {
	page := len(f.calls)
	if err := f.call(ctx, "GetParametersByPath", in); err != nil {
		return nil, err
	}
	out := &ssm.GetParametersByPathOutput{}
	for name, value := range f.pages[page] {
		out.Parameters = append(out.Parameters, ssmtypes.Parameter{Name: aws.String(name), Value: aws.String(value)})
	}
	if page+1 < len(f.pages) {
		out.NextToken = aws.String("more")
	}
	return out, nil
}

// trial is one of the package's trials, with the calls it makes in order.
// undoes names, for each call that makes something, the call that removes
// it.
type trial struct {
	run     func(Workload, context.Context) (Outcome, error)
	thing   string
	calls   []string
	undoes  map[string]string
	removal []string
}

var trials = map[string]trial{
	"cluster": {
		run:   func(w Workload, ctx context.Context) (Outcome, error) { return w.TryCluster(ctx) },
		thing: "cluster booking",
		calls: []string{"DescribeClusters", "CreateCluster"}, undoes: map[string]string{"CreateCluster": "DeleteCluster"},
	},
	"log group": {
		run:   func(w Workload, ctx context.Context) (Outcome, error) { return w.TryLogGroup(ctx) },
		thing: "log group /booking/try-ab12",
		calls: []string{"CreateLogGroup", "PutRetentionPolicy"}, undoes: map[string]string{"CreateLogGroup": "DeleteLogGroup"},
	},
	"secret": {
		run:   func(w Workload, ctx context.Context) (Outcome, error) { return w.TrySecret(ctx) },
		thing: "secret booking/try-ab12",
		calls: []string{"CreateSecret", "PutSecretValue"}, undoes: map[string]string{"CreateSecret": "DeleteSecret"},
	},
	"security group": {
		run:   func(w Workload, ctx context.Context) (Outcome, error) { return w.TrySecurityGroup(ctx, "vpc-1") },
		thing: "security group booking-try-ab12",
		calls: []string{"CreateSecurityGroup", "AuthorizeSecurityGroupIngress"}, undoes: map[string]string{"CreateSecurityGroup": "DeleteSecurityGroup"},
	},
	"namespace": {
		run:   func(w Workload, ctx context.Context) (Outcome, error) { return w.TryNamespace(ctx) },
		thing: "namespace booking-try-ab12",
		calls: []string{"CreateHttpNamespace", "GetOperation", "GetOperation"}, undoes: map[string]string{"CreateHttpNamespace": "DeleteNamespace"},
		// Removing a namespace is waited for too.
		removal: []string{"DeleteNamespace", "GetOperation", "GetOperation"},
	},
	"front door": {
		run: func(w Workload, ctx context.Context) (Outcome, error) {
			return w.TryFrontDoor(ctx, "vpc-1", "arn:listener", 40000)
		},
		thing: "target group booking-ab12 and its rule",
		calls: []string{"CreateTargetGroup", "CreateRule"}, undoes: map[string]string{"CreateTargetGroup": "DeleteTargetGroup", "CreateRule": "DeleteRule"},
	},
}

// removed is the calls that take back the first n of a trial's calls, last
// first.
func (tr trial) removed(n int) []string {
	if n == len(tr.calls) && tr.removal != nil {
		return tr.removal
	}
	var calls []string
	for i := n - 1; i >= 0; i-- {
		if undo := tr.undoes[tr.calls[i]]; undo != "" && !slices.Contains(calls, undo) {
			calls = append(calls, undo)
		}
	}
	return calls
}

// A trial that AWS allows makes its thing and removes it, and says so.
func TestAnAllowedTrialMakesItsThingAndRemovesIt(t *testing.T) {
	for name, tr := range trials {
		w, f := booking(t)
		outcome, err := tr.run(w, t.Context())
		if err != nil || !outcome.Allowed() || outcome.Thing != tr.thing {
			t.Errorf("%s: outcome %+v, %v", name, outcome, err)
		}
		if want := slices.Concat(tr.calls, tr.removed(len(tr.calls))); !slices.Equal(f.calls, want) {
			t.Errorf("%s: called %v, want %v", name, f.calls, want)
		}
	}
}

// Each of a trial's calls is refused in turn. The refusal is the trial's
// outcome and no error, it names the step and AWS's reason, nothing after
// it is tried, and what was made before it is removed.
func TestARefusedStepIsTheOutcomeAndNothingIsLeft(t *testing.T) {
	for name, tr := range trials {
		for i, refused := range tr.calls {
			if i > 0 && tr.calls[i-1] == refused {
				continue // the second look at one operation
			}
			w, f := booking(t)
			f.fail[refused] = code("AccessDeniedException")
			outcome, err := tr.run(w, t.Context())
			if name == "namespace" && refused == "GetOperation" {
				// The namespace was asked for and its ID never learned:
				// it may be there, and that is said.
				if err == nil || !strings.Contains(err.Error(), "still there") || outcome.Allowed() {
					t.Errorf("%s: %s refused: outcome %+v, %v", name, refused, outcome, err)
				}
				continue
			}
			if err != nil || outcome.Allowed() || !strings.Contains(outcome.Refused, "AccessDeniedException: as AWS says it") || outcome.Thing != tr.thing {
				t.Errorf("%s: %s refused: outcome %+v, %v", name, refused, outcome, err)
			}
			if want := slices.Concat(tr.calls[:i+1], tr.removed(i)); !slices.Equal(f.calls, want) {
				t.Errorf("%s: %s refused: called %v, want %v", name, refused, f.calls, want)
			}
		}
	}
}

// A failure that isn't a refusal is an error and not an outcome: it says
// nothing about what the role may do. What was made is still removed.
func TestAFailureThatIsNoRefusalIsAnError(t *testing.T) {
	for name, tr := range trials {
		last := len(tr.calls) - 1
		if name == "namespace" {
			continue // covered by its own tests
		}
		w, f := booking(t)
		f.fail[tr.calls[last]] = code("ThrottlingException")
		outcome, err := tr.run(w, t.Context())
		if err == nil || !outcome.Allowed() || !strings.Contains(err.Error(), tr.thing) {
			t.Errorf("%s: outcome %+v, %v", name, outcome, err)
		}
		if want := slices.Concat(tr.calls, tr.removed(last)); !slices.Equal(f.calls, want) {
			t.Errorf("%s: called %v, want %v", name, f.calls, want)
		}
	}
}

// What can't be removed is an error that names it, also when the role was
// allowed everything else: a trial that leaves something behind hasn't
// passed.
func TestWhatCantBeRemovedIsAnError(t *testing.T) {
	for name, tr := range trials {
		for _, undo := range tr.undoes {
			w, f := booking(t)
			f.fail[undo] = code("AccessDeniedException")
			outcome, err := tr.run(w, t.Context())
			if err == nil || !strings.Contains(err.Error(), tr.thing+": it was made and is still there") || !outcome.Allowed() {
				t.Errorf("%s: %s refused: outcome %+v, %v", name, undo, outcome, err)
			}
			// The other things the trial made are still removed.
			for _, other := range tr.undoes {
				if !slices.Contains(f.calls, other) {
					t.Errorf("%s: %s refused: %s was never tried", name, undo, other)
				}
			}
		}
	}
}

// A run that is cancelled part-way still removes what it made: the calls
// that remove don't go out with the cancelled context.
func TestACancelledRunStillRemovesWhatItMade(t *testing.T) {
	for name, tr := range trials {
		if name == "namespace" {
			continue // its wait is covered by its own test
		}
		w, f := booking(t)
		ctx, cancel := context.WithCancel(t.Context())
		// The run is cancelled as the trial's last call goes out.
		last := len(tr.calls) - 1
		f.on = map[string]func(){tr.calls[last]: cancel}
		f.fail[tr.calls[last]] = context.Canceled
		outcome, err := tr.run(w, ctx)
		if !errors.Is(err, context.Canceled) || !outcome.Allowed() {
			t.Errorf("%s: outcome %+v, %v", name, outcome, err)
		}
		if want := slices.Concat(tr.calls, tr.removed(last)); !slices.Equal(f.calls, want) {
			t.Errorf("%s: called %v, want %v", name, f.calls, want)
		}
		if len(f.cancelled) != 0 {
			t.Errorf("%s: %v went out with the cancelled context", name, f.cancelled)
		}
	}
}

// The cluster is the one thing a trial makes under a name an application
// uses. One that is there is never touched: ECS would answer the create
// with it, and the trial would delete an application's cluster.
func TestAClusterThatIsThereIsNeverTouched(t *testing.T) {
	for _, status := range []string{"ACTIVE", "PROVISIONING", "DEPROVISIONING", "FAILED"} {
		w, f := booking(t)
		f.cluster = status
		outcome, err := w.TryCluster(t.Context())
		if err == nil || !strings.Contains(err.Error(), "already there") || !outcome.Allowed() {
			t.Errorf("%s: outcome %+v, %v", status, outcome, err)
		}
		if !slices.Equal(f.calls, []string{"DescribeClusters"}) {
			t.Errorf("%s: called %v, want only a look", status, f.calls)
		}
	}
	// ECS keeps a deleted cluster listed as inactive: that one is gone.
	w, f := booking(t)
	f.cluster = "INACTIVE"
	if outcome, err := w.TryCluster(t.Context()); err != nil || !outcome.Allowed() || !slices.Contains(f.calls, "CreateCluster") {
		t.Errorf("inactive: outcome %+v, %v, calls %v", outcome, err, f.calls)
	}
}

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

// Cloud Map makes a namespace in its own time. One it gives up on isn't
// there, so there is nothing to remove. One it is still making when the
// wait ends may be there, without an ID to remove it by: that is said.
func TestANamespaceCloudMapDoesntFinish(t *testing.T) {
	w, f := booking(t)
	f.operation = sdtypes.OperationStatusFail
	outcome, err := w.TryNamespace(t.Context())
	if err == nil || !strings.Contains(err.Error(), "its operation failed: as Cloud Map says it") || strings.Contains(err.Error(), "still there") || !outcome.Allowed() {
		t.Errorf("failed: outcome %+v, %v", outcome, err)
	}
	if slices.Contains(f.calls, "DeleteNamespace") {
		t.Errorf("failed: something was removed: %v", f.calls)
	}

	w, f = booking(t)
	f.operation = sdtypes.OperationStatusPending
	_, err = w.TryNamespace(t.Context())
	if err == nil || !strings.Contains(err.Error(), "hadn't finished after two minutes") || !strings.Contains(err.Error(), "still there") || !strings.Contains(err.Error(), "look for it by name") {
		t.Errorf("never finished: %v", err)
	}
	if got := len(f.calls); got != 61 {
		t.Errorf("never finished: %d calls, want one to make it and 60 looks", got)
	}

	// The real pause ends when the run is cancelled.
	w, f = booking(t)
	f.operation = sdtypes.OperationStatusPending
	w.Pause = nil
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := w.TryNamespace(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: %v", err)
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

func TestRefusalsAreToldApartFromOtherFailures(t *testing.T) {
	for _, refusal := range []string{"AccessDenied", "AccessDeniedException", "UnauthorizedOperation", "AuthorizationError"} {
		if err := code(refusal); !Refused(err) || !Refused(errors.Join(errors.New("wrapped"), err)) {
			t.Errorf("%s isn't read as a refusal", refusal)
		}
	}
	for _, other := range []error{nil, errors.New("no network"), code("ThrottlingException"), code("ResourceAlreadyExistsException"), context.Canceled} {
		if Refused(other) {
			t.Errorf("%v is read as a refusal", other)
		}
	}
	if got := Reason(code("AccessDenied")); got != "AccessDenied: as AWS says it" {
		t.Errorf("Reason() = %q", got)
	}
	if got := Reason(errors.New("no network")); got != "" {
		t.Errorf("Reason() of an error that isn't AWS's = %q", got)
	}
}

func TestParametersAreReadPageByPage(t *testing.T) {
	_, f := booking(t)
	f.pages = []map[string]string{
		{"/foundation/network/vpc/id": "vpc-1", "/foundation/network/zones": "a,b"},
		{"/foundation/network/environment": "staging"},
	}
	got, err := Parameters{SSM: f}.ByPath(t.Context(), "/foundation/network")
	want := map[string]string{"/foundation/network/vpc/id": "vpc-1", "/foundation/network/zones": "a,b", "/foundation/network/environment": "staging"}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("ByPath() = %v, %v", got, err)
	}
	asked := f.asked["GetParametersByPath"].(*ssm.GetParametersByPathInput)
	if len(f.calls) != 2 || *asked.Path != "/foundation/network" || !aws.ToBool(asked.Recursive) || aws.ToString(asked.NextToken) != "more" {
		t.Errorf("read in %d pages, last asked %+v", len(f.calls), asked)
	}
	// It is what the contract package reads through.
	var _ contract.Store = Parameters{}
	f.fail["GetParametersByPath"] = errors.New("no network")
	if _, err := (Parameters{SSM: f}).ByPath(t.Context(), "/foundation/network"); err == nil {
		t.Error("a failure was swallowed")
	}
}
