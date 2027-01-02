package workload

import (
	"context"
	"slices"
)

// trial is one of the package's trials, with the calls it makes in order.
// undoes names, for each call that makes something, the call that removes
// it.
type trial struct {
	run     func(Workload, context.Context) (Outcome, error)
	thing   string
	calls   []string
	undoes  map[string]string
	removal []string
	// leaves names a call whose refusal leaves the trial unable to remove
	// what it made, which is an error.
	leaves string
}

// migration is a task to run once.
var migration = Task{
	ExecutionRole: "arn:role/execution", TaskRole: "arn:role/task", Image: "registry/booking/migrate@sha256:abc", Architecture: "ARM64",
	EntryPoint: []string{"/migrate"}, Command: []string{"up"}, Secrets: map[string]string{"PGPASSWORD": "arn:secret:password::", "DATABASE": "arn:secret:database"},
	Region: "us-east-2", Subnets: []string{"subnet-1", "subnet-2"}, SecurityGroups: []string{"sg-app", "sg-own"}, Lines: 5,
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
		leaves:  "GetOperation",
	},
	"task definition": {
		run:   func(w Workload, ctx context.Context) (Outcome, error) { return w.TryTaskDefinition(ctx, migration) },
		thing: "task definition booking-try-ab12",
		calls: []string{"RegisterTaskDefinition"}, undoes: map[string]string{"RegisterTaskDefinition": "DeregisterTaskDefinition"},
	},
	"run once": {
		run: func(w Workload, ctx context.Context) (Outcome, error) {
			ran, err := w.RunOnce(ctx, migration)
			return ran.Outcome, err
		},
		thing: "task booking-try-ab12",
		calls: []string{"DescribeClusters", "CreateCluster", "CreateLogGroup", "RegisterTaskDefinition", "RunTask", "DescribeTasks", "DescribeTasks", "GetLogEvents", "GetLogEvents"},
		undoes: map[string]string{
			"CreateCluster": "DeleteCluster", "CreateLogGroup": "DeleteLogGroup", "RegisterTaskDefinition": "DeregisterTaskDefinition",
		},
		// A task that can't be looked at can't be waited for, so the
		// cluster it runs in can't be deleted.
		leaves: "DescribeTasks",
	},
	"service": {
		run:   func(w Workload, ctx context.Context) (Outcome, error) { return w.TryService(ctx, migration, "") },
		thing: "service booking-try-ab12",
		calls: []string{"DescribeClusters", "CreateCluster", "RegisterTaskDefinition", "CreateService"},
		undoes: map[string]string{
			"CreateCluster": "DeleteCluster", "RegisterTaskDefinition": "DeregisterTaskDefinition", "CreateService": "DeleteService",
		},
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
