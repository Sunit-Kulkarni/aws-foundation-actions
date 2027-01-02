package workload

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
)

// The port a trial's service is reached at, and its name in the task
// definition, which ECS Service Connect asks for.
const (
	servicePort     = 8080
	servicePortName = "http"
)

// serviceLooks is how often a namespace that a service was just put in is
// looked at again after the first look, at five seconds a look: half a
// minute in all. drainLooks is how often a deleted service is: three
// minutes. Half a minute wasn't enough for a service with no tasks when it
// was tried against AWS on 1 January 2027.
const (
	serviceLooks = 6
	drainLooks   = 36
)

// TryService makes a service of the application's in its cluster, with no
// tasks, and deletes it. It makes the cluster and a task definition first
// and removes them after, so what TryCluster says about running beside
// another trial or a first deployment holds here too. Nothing runs and no
// image is pulled: the service asks for no tasks.
//
// With a namespace, the service uses ECS Service Connect in it, and the
// outcome notes how many services Cloud Map then counted there. AWS doesn't
// say whether the caller needs a permission in Cloud Map for that, nor
// whether a service without tasks is put in the namespace at all: the
// trial is how to find out. Without a namespace the service is a plain one.
func (w Workload) TryService(ctx context.Context, task Task, namespace string) (Outcome, error) {
	family, group, err := w.taskNames()
	if err != nil {
		return Outcome{}, err
	}
	task.Port = servicePort
	cluster, definition, noted := w.App.Cluster(), "", ""
	steps := append(w.cluster(), w.definition(task, family, group, &definition), step{what: "make the service", do: func(ctx context.Context) error {
		in := &ecs.CreateServiceInput{
			Cluster: &cluster, ServiceName: &family, TaskDefinition: &definition,
			DesiredCount: aws.Int32(0), LaunchType: ecstypes.LaunchTypeFargate,
			NetworkConfiguration: &ecstypes.NetworkConfiguration{AwsvpcConfiguration: &ecstypes.AwsVpcConfiguration{
				Subnets: task.Subnets, SecurityGroups: task.SecurityGroups, AssignPublicIp: ecstypes.AssignPublicIpDisabled,
			}},
		}
		if namespace != "" {
			// Named after the trial, so that it can't take a name one of
			// the application's services will use.
			in.ServiceConnectConfiguration = &ecstypes.ServiceConnectConfiguration{
				Enabled: true, Namespace: &namespace,
				Services: []ecstypes.ServiceConnectService{{
					PortName: aws.String(servicePortName), DiscoveryName: &family,
					ClientAliases: []ecstypes.ServiceConnectClientAlias{{Port: aws.Int32(servicePort), DnsName: &family}},
				}},
			}
		}
		_, err := w.ECS.CreateService(ctx, in)
		return err
	}, undo: func(ctx context.Context) error { return w.deleteService(ctx, cluster, family) }})
	if namespace != "" {
		steps = append(steps, step{what: "count the namespace's services", do: func(ctx context.Context) error {
			count, err := w.servicesIn(ctx, namespace)
			noted = fmt.Sprintf("the namespace then held %d of Cloud Map's services", count)
			return err
		}})
	}
	thing := "service " + family
	if namespace != "" {
		thing += ", with Service Connect"
	}
	outcome, err := try(ctx, thing, steps...)
	if outcome.Allowed() {
		outcome.Noted = noted
	}
	return outcome, err
}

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
