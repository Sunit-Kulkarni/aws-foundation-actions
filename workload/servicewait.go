package workload

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
)

// deleteService deletes a service and waits until ECS has let go of it: a
// cluster can't be deleted while a service in it is still draining.
func (w Workload) deleteService(ctx context.Context, cluster, name string) error {
	gone, err := w.ECS.DeleteService(ctx, &ecs.DeleteServiceInput{Cluster: &cluster, Service: &name, Force: aws.Bool(true)})
	if err != nil {
		return err
	}
	if gone.Service == nil || aws.ToString(gone.Service.Status) == "INACTIVE" {
		return nil
	}
	for range drainLooks {
		if err := w.pause(ctx, 5*time.Second); err != nil {
			return err
		}
		found, err := w.ECS.DescribeServices(ctx, &ecs.DescribeServicesInput{Cluster: &cluster, Services: []string{name}})
		if err != nil {
			return err
		}
		if len(found.Services) == 0 || aws.ToString(found.Services[0].Status) == "INACTIVE" {
			return nil
		}
	}
	return errors.New("the service was still draining after three minutes")
}

// servicesIn is how many services Cloud Map counts in a namespace. ECS
// puts a service there in its own time, so a count of none is looked at
// again for half a minute before it is taken as the answer.
func (w Workload) servicesIn(ctx context.Context, namespace string) (int32, error) {
	id := namespace[strings.LastIndex(namespace, "/")+1:]
	for look := 0; ; look++ {
		got, err := w.CloudMap.GetNamespace(ctx, &servicediscovery.GetNamespaceInput{Id: &id})
		if err != nil {
			return 0, err
		}
		count := int32(0)
		if got.Namespace != nil {
			count = aws.ToInt32(got.Namespace.ServiceCount)
		}
		// The first look is at once, so serviceLooks more make half a minute.
		if count > 0 || look == serviceLooks {
			return count, nil
		}
		if err := w.pause(ctx, 5*time.Second); err != nil {
			return 0, err
		}
	}
}
