package workload

import (
	"context"
	"errors"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	ecstypes "github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// TryCluster makes the application's ECS cluster and deletes it.
//
// The cluster is the one thing a trial makes under the name an application
// really uses: its role is allowed the cluster of its own name and no
// other. So the trial first looks for it, and if the cluster is there it
// is an error and nothing is touched. Amazon ECS would otherwise answer
// the create with the cluster that exists, and the trial would delete it.
//
// The look and the create are two calls, and AWS has no way to make them
// one. So this trial must not run twice at once for one application in one
// account, nor beside the application's first deployment: of two that both
// look before either creates, each takes the cluster for its own and one
// deletes it under the other. Whoever calls it keeps that from happening,
// as a workflow does with a concurrency group named after the application
// and the account. Every other trial is safe to overlap.
func (w Workload) TryCluster(ctx context.Context) (Outcome, error) {
	return try(ctx, "cluster "+w.App.Cluster(), w.cluster()...)
}

// cluster is the steps that make the application's cluster, for as long as
// a trial needs one.
func (w Workload) cluster() []step {
	name := w.App.Cluster()
	return []step{
		{what: "look for the cluster", do: func(ctx context.Context) error {
			found, err := w.ECS.DescribeClusters(ctx, &ecs.DescribeClustersInput{Clusters: []string{name}})
			if err != nil {
				return err
			}
			for _, cluster := range found.Clusters {
				if aws.ToString(cluster.Status) != "INACTIVE" {
					return errors.New("it is already there, so the application has deployed: a trial is for before that, and would delete it")
				}
			}
			return nil
		}},
		{what: "make the cluster", do: func(ctx context.Context) error {
			_, err := w.ECS.CreateCluster(ctx, &ecs.CreateClusterInput{
				ClusterName: &name,
				Tags:        []ecstypes.Tag{{Key: aws.String(contract.ApplicationTag), Value: aws.String(w.App.Name())}},
			})
			return err
		}, undo: func(ctx context.Context) error {
			_, err := w.ECS.DeleteCluster(ctx, &ecs.DeleteClusterInput{Cluster: &name})
			return err
		}},
	}
}
