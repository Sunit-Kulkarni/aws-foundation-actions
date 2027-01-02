package main

import (
	"context"
	"errors"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// facts are what the trials need to know of the account.
type facts struct {
	vpc string
	// listener is the shared listener's ARN, or empty in an account
	// without a front door.
	listener string
	priority int32
	// namespace is the ARN of the application's own Cloud Map namespace,
	// which the foundation made.
	namespace string
	// task names the application's own roles, whoever's name is tried, and
	// where a service's tasks would run.
	task workload.Task
}

// read reads the facts from what the foundation publishes.
func read(ctx context.Context, aws account, app contract.Application) (facts, error) {
	network, err := contract.ReadNetwork(ctx, aws.store)
	if err != nil {
		return facts{}, err
	}
	given, err := app.Read(ctx, aws.store)
	if err != nil {
		return facts{}, err
	}
	found := facts{vpc: network.VPC, namespace: given.Namespace, task: workload.Task{
		ExecutionRole: given.Roles[contract.ExecutionRole], TaskRole: given.Roles[contract.TaskRole],
		Image: image, Region: aws.region,
		Subnets: network.Subnets[contract.AppTier], SecurityGroups: []string{network.SecurityGroups[contract.AppTier]},
	}}
	door, err := contract.ReadFrontDoor(ctx, aws.store)
	if err != nil && !errors.Is(err, contract.ErrAbsent) {
		return facts{}, err
	}
	found.listener = door.Listener
	return found, nil
}
