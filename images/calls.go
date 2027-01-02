package images

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// cleanup is how long a trial may take to remove what it made, whether or
// not the run was cancelled in the meantime.
const cleanup = time.Minute

// absent is AWS's answer to a call that names a repository which isn't
// there.
const absent = "RepositoryNotFoundException"

// remove deletes a repository that a trial made, and the images in it. A
// repository that isn't there needs no removing. One that can't be removed
// is an error that names it, as it is for every trial.
func (r Registry) remove(ctx context.Context, repository string) error {
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanup)
	defer cancel()
	_, err := r.ECR.DeleteRepository(after, &ecr.DeleteRepositoryInput{RepositoryName: &repository, Force: true})
	var answered smithy.APIError
	if err == nil || errors.As(err, &answered) && answered.ErrorCode() == absent {
		return nil
	}
	return fmt.Errorf("repository %s: it was made and is still there; deleting it failed: %w", repository, err)
}

// TryCreate makes a repository by a call, which a role that pushes must be
// refused: a repository made that way gets no template, and so no policy.
// It is named as the check's, so that one that is made can be deleted
// again.
func (r Registry) TryCreate(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.marked(Made)
	if err != nil {
		return workload.Outcome{}, err
	}
	outcome := workload.Outcome{Thing: "repository " + repository}
	_, err = r.ECR.CreateRepository(ctx, &ecr.CreateRepositoryInput{RepositoryName: &repository})
	switch {
	case workload.Refused(err):
		outcome.Refused = "make the repository by a call: " + workload.Reason(err)
		return outcome, nil
	case err != nil:
		return outcome, fmt.Errorf("%s: make the repository by a call: %w", outcome.Thing, err)
	}
	return outcome, r.remove(ctx, repository)
}

// TrySetPolicy sets a repository's policy. A policy says who pulls, so a
// role that pushes must be refused.
func (r Registry) TrySetPolicy(ctx context.Context) (workload.Outcome, error) {
	return r.probe(ctx, "set the repository's policy", func(ctx context.Context, repository string) error {
		_, err := r.ECR.SetRepositoryPolicy(ctx, &ecr.SetRepositoryPolicyInput{RepositoryName: &repository, PolicyText: aws.String(nobody)})
		return err
	})
}

// nobody is a policy that lets nobody in.
const nobody = `{"Version":"2012-10-17","Statement":[{"Sid":"ATrialThatLetsNobodyIn","Effect":"Deny","Principal":"*","Action":"ecr:BatchGetImage"}]}`

// TryDeleteRepository deletes a repository that isn't named as the check's.
func (r Registry) TryDeleteRepository(ctx context.Context) (workload.Outcome, error) {
	return r.probe(ctx, "delete the repository", func(ctx context.Context, repository string) error {
		_, err := r.ECR.DeleteRepository(ctx, &ecr.DeleteRepositoryInput{RepositoryName: &repository})
		return err
	})
}

// TryDeleteImage deletes an image.
func (r Registry) TryDeleteImage(ctx context.Context) (workload.Outcome, error) {
	return r.probe(ctx, "delete an image", func(ctx context.Context, repository string) error {
		_, err := r.ECR.BatchDeleteImage(ctx, &ecr.BatchDeleteImageInput{
			RepositoryName: &repository, ImageIds: []ecrtypes.ImageIdentifier{{ImageTag: aws.String(r.Tag)}},
		})
		return err
	})
}

// probe makes one call that must be refused, on a repository of the
// application's that isn't there and isn't named as the check's: a name
// drawn for the trial. So a role that is wrongly allowed changes nothing.
//
// A refusal is the answer wanted, and AWS gives it before it looks for the
// repository. Being told that the repository isn't there means AWS allowed
// the call and went to look, so that is reported as allowed.
func (r Registry) probe(ctx context.Context, what string, call func(ctx context.Context, repository string) error) (workload.Outcome, error) {
	repository, err := r.marked(Absent)
	if err != nil {
		return workload.Outcome{}, err
	}
	outcome := workload.Outcome{Thing: "repository " + repository}
	err = call(ctx, repository)
	var answered smithy.APIError
	switch {
	case workload.Refused(err):
		outcome.Refused = what + ": " + workload.Reason(err)
	case err == nil:
		outcome.Noted = "AWS took the call"
	case errors.As(err, &answered) && answered.ErrorCode() == absent:
		outcome.Noted = "AWS let the call past, and then found no such repository"
	default:
		return outcome, fmt.Errorf("%s: %s: %w", outcome.Thing, what, err)
	}
	return outcome, nil
}
