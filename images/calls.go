package images

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// TryCreate makes a repository by a call, which a role that pushes must be
// refused: a repository made that way gets no template, and so no policy.
// One that is made is deleted again, and is an error if it can't be.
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
	if _, err := r.ECR.DeleteRepository(context.WithoutCancel(ctx), &ecr.DeleteRepositoryInput{RepositoryName: &repository}); err != nil {
		return outcome, fmt.Errorf("%s: it was made and is still there; deleting it failed: %w", outcome.Thing, err)
	}
	return outcome, nil
}

// TrySetPolicy sets the policy of a repository of the application's that
// isn't there. A repository's policy says who pulls, so a role that pushes
// must be refused: and is, before AWS looks for the repository. A role
// that is allowed is told the repository isn't there, and nothing changes.
func (r Registry) TrySetPolicy(ctx context.Context) (workload.Outcome, error) {
	return r.absent(ctx, "set the repository's policy", func(ctx context.Context, repository string) error {
		_, err := r.ECR.SetRepositoryPolicy(ctx, &ecr.SetRepositoryPolicyInput{RepositoryName: &repository, PolicyText: aws.String(nobody)})
		return err
	})
}

// nobody is a policy that lets nobody in, for a call that is expected to
// be refused and names a repository that isn't there.
const nobody = `{"Version":"2012-10-17","Statement":[{"Sid":"ATrialThatLetsNobodyIn","Effect":"Deny","Principal":"*","Action":"ecr:BatchGetImage"}]}`

// TryDeleteRepository deletes a repository of the application's that isn't
// there, as TrySetPolicy sets a policy.
func (r Registry) TryDeleteRepository(ctx context.Context) (workload.Outcome, error) {
	return r.absent(ctx, "delete the repository", func(ctx context.Context, repository string) error {
		_, err := r.ECR.DeleteRepository(ctx, &ecr.DeleteRepositoryInput{RepositoryName: &repository})
		return err
	})
}

// TryDeleteImage deletes an image of a repository of the application's
// that isn't there, as TrySetPolicy sets a policy.
func (r Registry) TryDeleteImage(ctx context.Context) (workload.Outcome, error) {
	return r.absent(ctx, "delete an image", func(ctx context.Context, repository string) error {
		_, err := r.ECR.BatchDeleteImage(ctx, &ecr.BatchDeleteImageInput{
			RepositoryName: &repository, ImageIds: []ecrtypes.ImageIdentifier{{ImageTag: aws.String(r.Tag)}},
		})
		return err
	})
}

// absent makes one call that names a repository which isn't there. A
// refusal is the answer wanted. Being told that the repository isn't there
// means AWS allowed the call and went to look, so that is reported as
// allowed.
func (r Registry) absent(ctx context.Context, what string, call func(context.Context, string) error) (workload.Outcome, error) {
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
	case errors.As(err, &answered) && answered.ErrorCode() == "RepositoryNotFoundException":
		outcome.Noted = "AWS looked for the repository, which isn't there, so the role was let past"
	default:
		return outcome, fmt.Errorf("%s: %s: %w", outcome.Thing, what, err)
	}
	return outcome, nil
}
