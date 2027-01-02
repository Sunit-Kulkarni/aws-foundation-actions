package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	elb "github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/servicediscovery"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/images"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/signin"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// account is the AWS account the job is signed in to, as this command
// reaches it.
type account struct {
	region string
	sts    signin.STS
	// store reads the foundation's parameters.
	store contract.Store
	// trials returns the trials of one application's things.
	trials func(contract.Application) trials
	// pushes returns the trials of one application's images, in the
	// registry at the address, with a tag for this run's image.
	pushes func(app contract.Application, address, tag string) pushes
}

// connect reaches AWS with the credentials and the Region that the sign-in
// action left in the job's environment.
func connect(ctx context.Context) (account, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return account{}, fmt.Errorf("the job's AWS settings: %w", err)
	}
	if cfg.Region == "" {
		return account{}, fmt.Errorf("the job names no Region: the sign-in action sets AWS_REGION")
	}
	reached := workload.Workload{
		ECS: ecs.NewFromConfig(cfg), Logs: cloudwatchlogs.NewFromConfig(cfg), Secrets: secretsmanager.NewFromConfig(cfg),
		EC2: ec2.NewFromConfig(cfg), CloudMap: servicediscovery.NewFromConfig(cfg), ELB: elb.NewFromConfig(cfg),
	}
	return account{
		region: cfg.Region, sts: sts.NewFromConfig(cfg), store: workload.Parameters{SSM: ssm.NewFromConfig(cfg)},
		trials: func(app contract.Application) trials {
			of := reached
			of.App = app
			return of
		},
		pushes: func(app contract.Application, address, tag string) pushes {
			registry := ecr.NewFromConfig(cfg)
			return images.Registry{App: app, ECR: registry, Tag: tag, Pusher: images.OCI{
				Address: address, Tokens: registry, HTTP: &http.Client{Timeout: time.Minute},
			}}
		},
	}, nil
}
