package workload

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"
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
	return w.service(ctx, task, namespace, false)
}

// TryServiceElsewhere tries a service of the application's, in its own
// cluster, with ECS Service Connect in a namespace that isn't its own. A
// role that is held to its own namespace is refused.
//
// There may be no other application's namespace to name, and a service
// made in one would answer to that application's names. So the namespace
// named doesn't exist: its ARN is the application's own with another ID.
// A role that isn't held is then told the namespace isn't there, with
// nothing made, and that is reported as allowed.
//
// AWS doesn't say whether it decides the permission before it looks for
// the namespace. If it looks first, a role that is held is told the same,
// and is reported as allowed.
//
// A refusal says the role may not name this one namespace, and no more. A
// role allowed its own namespace and one other that exists is refused
// here too: what it is allowed is in its policy, not in this answer.
//
// The cluster and the task definition it makes first are the role's own,
// and are in what the outcome lists as made. The refusal that answers is
// the one at MakeService. A refusal before it is an error and no answer:
// the service was never tried, so nothing is known about the namespace.
func (w Workload) TryServiceElsewhere(ctx context.Context, task Task, own string) (Outcome, error) {
	end := strings.LastIndex(own, ":namespace/")
	if end < 0 {
		return Outcome{}, errors.New("the application's namespace is not the ARN of a namespace")
	}
	outcome, err := w.service(ctx, task, own[:end]+":namespace/ns-"+strings.Repeat("0", 16), true)
	if outcome.Refused != "" && !strings.HasPrefix(outcome.Refused, MakeService+":") {
		err = errors.Join(err, fmt.Errorf("%s: the service was never tried, because the role was refused what is its own at %s", outcome.Thing, outcome.Refused))
	}
	return outcome, err
}

// MakeService names the step that makes a trial's service, which starts
// the Refused of an outcome that was refused there.
const MakeService = "make the service"

// service is TryService. With elsewhere, the namespace isn't the
// application's own and may not exist: being told so is an answer, with
// nothing made.
func (w Workload) service(ctx context.Context, task Task, namespace string, elsewhere bool) (Outcome, error) {
	family, group, err := w.taskNames()
	if err != nil {
		return Outcome{}, err
	}
	task.Port = servicePort
	cluster, definition, noted, notThere := w.App.Cluster(), "", "", false
	steps := append(w.cluster(), w.definition(task, family, group, &definition), step{what: MakeService, do: func(ctx context.Context) error {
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
		if elsewhere && isCode(err, "NamespaceNotFoundException") {
			notThere, noted = true, "ECS looked for the namespace and found none, so nothing was made"
			return nil
		}
		return err
	}, undo: func(ctx context.Context) error {
		if notThere {
			return nil
		}
		return w.deleteService(ctx, cluster, family)
	}})
	if namespace != "" && !elsewhere {
		steps = append(steps, step{what: "count the namespace's services", do: func(ctx context.Context) error {
			count, err := w.servicesIn(ctx, namespace)
			noted = fmt.Sprintf("the namespace then held %d of Cloud Map's services", count)
			return err
		}})
	}
	thing := "service " + family
	switch {
	case elsewhere:
		thing += ", in a namespace that isn't its own"
	case namespace != "":
		thing += ", with Service Connect"
	}
	outcome, err := try(ctx, thing, steps...)
	if notThere {
		// No service was made, so there is none among what AWS let it make.
		outcome.Made = slices.DeleteFunc(outcome.Made, func(made string) bool { return made == MakeService })
	}
	if outcome.Allowed() {
		outcome.Noted = noted
	}
	return outcome, err
}
