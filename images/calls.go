package images

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanup)
	defer cancel()
	if _, err := r.ECR.DeleteRepository(after, &ecr.DeleteRepositoryInput{RepositoryName: &repository}); err != nil {
		return outcome, fmt.Errorf("%s: it was made and is still there; deleting it failed: %w", outcome.Thing, err)
	}
	return outcome, nil
}

// TrySetPolicy sets the policy of a repository of the application's that
// isn't there, under a name drawn for the trial. A repository's policy
// says who pulls, so a role that pushes must be refused: and is, before
// AWS looks for the repository. A role that is allowed is told the
// repository isn't there, and nothing changes. On a repository that is
// there, an allowed call would replace the policy, so none is tried.
func (r Registry) TrySetPolicy(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.marked(Absent)
	if err != nil {
		return workload.Outcome{}, err
	}
	return probe(ctx, repository, "set the repository's policy", func(ctx context.Context) error {
		_, err := r.ECR.SetRepositoryPolicy(ctx, &ecr.SetRepositoryPolicyInput{RepositoryName: &repository, PolicyText: aws.String(nobody)})
		return err
	})
}

// nobody is a policy that lets nobody in, for a call that is expected to
// be refused and names a repository that isn't there.
const nobody = `{"Version":"2012-10-17","Statement":[{"Sid":"ATrialThatLetsNobodyIn","Effect":"Deny","Principal":"*","Action":"ecr:BatchGetImage"}]}`

// TryDeleteRepository deletes the repository that TryPush pushed to,
// without force. A role that is allowed is told the repository holds an
// image, and nothing is deleted: so the real repository is what is tried.
// The one thing it can delete is that repository while it is empty, which
// it is only if a push made it and stored nothing: the trial's own.
func (r Registry) TryDeleteRepository(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.App.Repository(Pushed)
	if err != nil {
		return workload.Outcome{}, err
	}
	return probe(ctx, repository, "delete the repository", func(ctx context.Context) error {
		_, err := r.ECR.DeleteRepository(ctx, &ecr.DeleteRepositoryInput{RepositoryName: &repository})
		return err
	})
}

// TryDeleteImage deletes an image of the repository that TryPush pushed
// to, by a tag that no run pushes. A role that is allowed deletes nothing.
func (r Registry) TryDeleteImage(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.App.Repository(Pushed)
	if err != nil {
		return workload.Outcome{}, err
	}
	return probe(ctx, repository, "delete an image", func(ctx context.Context) error {
		_, err := r.ECR.BatchDeleteImage(ctx, &ecr.BatchDeleteImageInput{
			RepositoryName: &repository, ImageIds: []ecrtypes.ImageIdentifier{{ImageTag: aws.String(r.Tag + NeverPushed)}},
		})
		return err
	})
}

// NeverPushed ends the tag that TryDeleteImage names: this run's, and this.
const NeverPushed = ".never-pushed"

// past are AWS's answers to a call that it allowed and then couldn't make:
// the repository isn't there, or holds images.
var past = []string{"RepositoryNotFoundException", "RepositoryNotEmptyException"}

// probe makes one call that must be refused, and that changes nothing if
// it isn't. A refusal is the answer wanted. An answer of past means AWS
// allowed the call and went to look, so that is reported as allowed.
func probe(ctx context.Context, repository, what string, call func(context.Context) error) (workload.Outcome, error) {
	outcome := workload.Outcome{Thing: "repository " + repository}
	err := call(ctx)
	var answered smithy.APIError
	switch {
	case workload.Refused(err):
		outcome.Refused = what + ": " + workload.Reason(err)
	case err == nil:
		outcome.Noted = "AWS took the call"
	case errors.As(err, &answered) && slices.Contains(past, answered.ErrorCode()):
		outcome.Noted = "AWS let the call past, and then found nothing it could change"
	default:
		return outcome, fmt.Errorf("%s: %s: %w", outcome.Thing, what, err)
	}
	return outcome, nil
}
