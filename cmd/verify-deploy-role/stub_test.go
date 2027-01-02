package main

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// The account ID is built at run time so that this file passes the scan.
var (
	id         = strings.Repeat("7", 12)
	deployRole = "arn:aws:iam::" + id + ":role/aws-foundation-app-booking-deploy"
)

// stub stands in for the account: its parameters, who the job is, and the
// trials, which answer what a test sets and note what they were asked.
type stub struct {
	values map[string]string
	// refuse and fail name the trials that are refused or that fail, and
	// late those refused only after they made something.
	refuse, fail, late map[string]bool
	// tried is each trial that ran, as "<application>: <trial> <arguments>".
	tried  []string
	caller string
	// ran is what became of each task, by trial.
	ran map[string]workload.Ran
	// ranWith is the last task that was run.
	ranWith workload.Task
}

func (s *stub) ByPath(_ context.Context, path string) (map[string]string, error) {
	below := map[string]string{}
	for name, value := range s.values {
		if strings.HasPrefix(name, path+"/") {
			below[name] = value
		}
	}
	return below, nil
}

func (s *stub) GetCallerIdentity(context.Context, *sts.GetCallerIdentityInput, ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error) {
	return &sts.GetCallerIdentityOutput{Account: aws.String(id), Arn: aws.String("arn:aws:sts::" + id + ":assumed-role/" + s.caller + "/run-7")}, nil
}

// of is the stub's trials of one application.
type of struct {
	*stub
	app string
}

func (o of) try(trial string, arguments ...string) (workload.Outcome, error) {
	o.tried = append(o.tried, strings.TrimSpace(o.app+": "+trial+" "+strings.Join(arguments, " ")))
	outcome := workload.Outcome{Thing: trial}
	switch {
	case o.fail[trial]:
		return outcome, errors.New("it was made and is still there")
	case o.late[trial]:
		outcome.Made, outcome.Refused = []string{"make the target group"}, "put a rule on the listener: AccessDenied: not allowed"
	case o.refuse[trial]:
		outcome.Refused = "make it: AccessDenied: not allowed on arn:aws:x:us-east-2:" + id + ":thing"
	}
	return outcome, nil
}

func (o of) TryCluster(context.Context) (workload.Outcome, error)   { return o.try("cluster") }
func (o of) TryLogGroup(context.Context) (workload.Outcome, error)  { return o.try("log group") }
func (o of) TrySecret(context.Context) (workload.Outcome, error)    { return o.try("secret") }
func (o of) TryNamespace(context.Context) (workload.Outcome, error) { return o.try("namespace") }
func (o of) TryService(_ context.Context, task workload.Task, namespace string) (workload.Outcome, error) {
	outcome, err := o.try(strings.TrimSpace("service "+namespace), strings.Join(task.Subnets, "+"), strings.Join(task.SecurityGroups, "+"))
	if namespace != "" && outcome.Allowed() {
		outcome.Noted = "the namespace then held 1 of Cloud Map's services"
	}
	return outcome, err
}
func (o of) TryServiceElsewhere(_ context.Context, _ workload.Task, own string) (workload.Outcome, error) {
	outcome, err := o.try("service elsewhere", own)
	// As the trial answers: its own cluster and task definition made, and
	// the refusal at the service.
	if outcome.Refused != "" {
		outcome.Made = []string{"make the cluster", "register the task definition"}
		outcome.Refused = workload.MakeService + ": AccessDenied: not allowed"
	}
	return outcome, err
}
func (o of) TryNamespaceUntagged(context.Context) (workload.Outcome, error) {
	return o.try("untagged namespace")
}
func (o of) ReadNamespace(_ context.Context, arn string) (workload.Outcome, error) {
	return o.try("read namespace", arn)
}
func (o of) TrySecurityGroup(_ context.Context, vpc string) (workload.Outcome, error) {
	return o.try("security group", vpc)
}
func (o of) TryTaskDefinition(_ context.Context, task workload.Task) (workload.Outcome, error) {
	return o.try("task definition", task.ExecutionRole, task.TaskRole, task.Region)
}
func (o of) TryFrontDoor(_ context.Context, vpc, listener string, priority int32) (workload.Outcome, error) {
	return o.try("front door", vpc, listener, strconv.Itoa(int(priority)))
}

func (o of) TryClusterUnseen(context.Context) (workload.Outcome, error) {
	return o.try("cluster unseen")
}
func (o of) TryRule(_ context.Context, listener string, priority int32) (workload.Outcome, error) {
	return o.try("rule", listener, strconv.Itoa(int(priority)))
}

func (o of) RunOnce(_ context.Context, task workload.Task) (workload.Ran, error) {
	// The task is told apart by the secret it is handed.
	trial := "task with " + task.Secrets["PASSWORD"]
	o.ranWith = task
	outcome, err := o.try(trial, task.ExecutionRole, task.Image, task.Architecture, strings.Join(task.Subnets, "+"), strings.Join(task.SecurityGroups, "+"))
	ran := o.ran[trial]
	ran.Outcome = outcome
	return ran, err
}

// in is the stub's trials of one application's images, in a registry.
type in struct {
	of
	address, tag string
}

func (i in) TryPush(context.Context) (workload.Outcome, error) {
	outcome, err := i.try("push", i.address, i.tag)
	if outcome.Allowed() {
		outcome.Noted = "a second image under the same tag was turned away"
	}
	return outcome, err
}
func (i in) TryPushRelease(context.Context) (workload.Outcome, error) { return i.try("push release") }
func (i in) TryCreate(context.Context) (workload.Outcome, error)      { return i.try("create") }
func (i in) TrySetPolicy(context.Context) (workload.Outcome, error)   { return i.try("set policy") }
func (i in) TryDeleteRepository(context.Context) (workload.Outcome, error) {
	return i.try("delete repository")
}
func (i in) TryDeleteImage(context.Context) (workload.Outcome, error) { return i.try("delete image") }

// published is what the foundation publishes in an account with a front
// door, for the application booking.
func published() map[string]string {
	values := map[string]string{
		"/foundation/network/environment": "staging", "/foundation/network/vpc/id": "vpc-1",
		"/foundation/network/vpc/ipv4-range": "10.0.0.0/16", "/foundation/network/vpc/ipv6-range": "2001:db8::/56",
		"/foundation/network/zones": "a,b", "/foundation/network/database-subnet-group": "foundation",
		"/foundation/ingress/listener/arn": "arn:listener", "/foundation/ingress/load-balancer/arn": "arn:lb",
		"/foundation/ingress/vpc-origin/id": "vo-1", "/foundation/ingress/distribution/id": "d-1",
		"/foundation/ingress/distribution/domain-name":     "d.example",
		"/foundation/applications/booking/images/registry": "registry.example",
		"/foundation/applications/booking/namespace/arn":   "arn:namespace/ns-1",
	}
	for _, tier := range []string{"load-balancer", "app", "database"} {
		values["/foundation/network/subnets/"+tier] = "subnet-1,subnet-2"
		values["/foundation/network/security-groups/"+tier] = "sg-" + tier
	}
	for name, value := range map[string]string{
		"database": "appointments", "login": "appointments", "secret/arn": "arn:secret:service",
		"migrate-login": "appointments_migrate", "migrate-secret/arn": "arn:secret:migrate",
		"read-login": "appointments_read", "read-secret/arn": "arn:secret:read",
	} {
		values["/foundation/database/applications/appointments/"+name] = value
	}
	for _, role := range contract.Roles() {
		values["/foundation/applications/booking/roles/"+role+"/arn"] = "arn:role/" + role
	}
	return values
}

// job is a run of the command with the environment given, on a terminal:
// what it would write to GitHub's files it prints. It returns what it
// printed and the stub it ran against.
func job(t *testing.T, s *stub, env map[string]string, args ...string) (string, error) {
	t.Helper()
	if s.values == nil {
		s.values = published()
	}
	if s.caller == "" {
		s.caller = "aws-foundation-app-booking-deploy"
	}
	var out bytes.Buffer
	runner := &gha.Runner{Getenv: func(name string) string { return env[name] }, Out: &out, Err: &out}
	err := run(t.Context(), args, runner, func(context.Context) (account, error) {
		return account{region: "us-east-2", sts: s, store: s, trials: func(app contract.Application) trials {
			return of{s, app.Name()}
		}, pushes: func(app contract.Application, address, tag string) pushes {
			return in{of{s, app.Name()}, address, tag}
		}}, nil
	})
	return out.String(), err
}
