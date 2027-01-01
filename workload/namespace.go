package workload

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	sdtypes "github.com/aws/aws-sdk-go-v2/service/servicediscovery/types"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// TryNamespace makes a Cloud Map namespace with the application's tag and
// deletes it. It is an HTTP namespace, the kind ECS Service Connect uses,
// which makes no DNS zone and costs nothing.
//
// Cloud Map makes a namespace in its own time and names it only when it
// has. If the wait for that fails, the namespace may be there with an ID
// this trial never learned: that is an error that says so.
func (w Workload) TryNamespace(ctx context.Context) (Outcome, error) {
	own, err := w.own()
	if err != nil {
		return Outcome{}, err
	}
	name := w.App.Name() + "-try-" + own
	var operation *string
	var id string
	notMade := false
	return try(ctx, "namespace "+name,
		step{what: "make it", do: func(ctx context.Context) error {
			started, err := w.CloudMap.CreateHttpNamespace(ctx, &servicediscovery.CreateHttpNamespaceInput{
				Name: &name, Description: aws.String(description),
				Tags: []sdtypes.Tag{{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())}},
			})
			if err != nil {
				return err
			}
			operation = started.OperationId
			return nil
		}, undo: func(ctx context.Context) error {
			if notMade {
				return nil
			}
			if id == "" {
				return errors.New("its ID was never learned from Cloud Map; look for it by name")
			}
			started, err := w.CloudMap.DeleteNamespace(ctx, &servicediscovery.DeleteNamespaceInput{Id: &id})
			if err != nil {
				return err
			}
			_, err = w.finished(ctx, started.OperationId)
			return err
		}},
		step{what: "wait for it", do: func(ctx context.Context) error {
			var err error
			id, err = w.finished(ctx, operation)
			notMade = errors.Is(err, errOperationFailed)
			return err
		}},
	)
}

// errOperationFailed says that Cloud Map gave up on an operation, so what
// it was to make isn't there.
var errOperationFailed = errors.New("its operation failed")

// finished waits for one of Cloud Map's operations and returns the ID of
// the namespace it was about.
func (w Workload) finished(ctx context.Context, operation *string) (string, error) {
	for range 60 {
		got, err := w.CloudMap.GetOperation(ctx, &servicediscovery.GetOperationInput{OperationId: operation})
		if err != nil {
			return "", err
		}
		if got.Operation == nil {
			return "", errors.New("its operation wasn't named by Cloud Map")
		}
		switch got.Operation.Status {
		case sdtypes.OperationStatusSuccess:
			return got.Operation.Targets[string(sdtypes.OperationTargetTypeNamespace)], nil
		case sdtypes.OperationStatusFail:
			return "", fmt.Errorf("%w: %s", errOperationFailed, aws.ToString(got.Operation.ErrorMessage))
		}
		if err := w.pause(ctx, 2*time.Second); err != nil {
			return "", err
		}
	}
	return "", errors.New("its operation hadn't finished after two minutes")
}

// ReadNamespace reads the namespace that the foundation made for the
// application, by the ARN the foundation publishes, and makes nothing.
// Cloud Map reads a namespace by the ID that ends its ARN.
//
// A namespace that isn't named after the application is an error, not an
// answer about the role: what the foundation published is wrong.
func (w Workload) ReadNamespace(ctx context.Context, arn string) (Outcome, error) {
	id, name := arn[strings.LastIndex(arn, "/")+1:], ""
	outcome, err := try(ctx, "namespace of "+w.App.Name(),
		step{what: "read it", do: func(ctx context.Context) error {
			got, err := w.CloudMap.GetNamespace(ctx, &servicediscovery.GetNamespaceInput{Id: &id})
			if err == nil && got.Namespace != nil {
				name = aws.ToString(got.Namespace.Name)
			}
			return err
		}},
	)
	if err == nil && outcome.Allowed() && name != w.App.Name() {
		err = fmt.Errorf("%s: it is named %q, and the foundation names it %q", outcome.Thing, name, w.App.Name())
	}
	return outcome, err
}
