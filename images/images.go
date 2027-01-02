// Package images tries what an application's push role may do in the
// registry that holds its images. What each trial reports is the registry's
// answer: allowed or refused.
//
// An application's repositories are named "<name>/…". It makes one by
// pushing to it: the registry creates it from a template of the
// foundation's, which gives it the policy that says who pulls. The role
// that pushes can do nothing else there: no repository made by a call, no
// policy set, nothing deleted, and nothing under "<name>/release/".
//
// Unlike the workload package's trials, the push leaves something: the
// repository it pushed to and one small image, which the role can't delete.
// It is always the same repository and the same image, so a run adds a tag
// and nothing more.
//
// AWS and the registry are reached through the small interfaces here, so
// that every test runs without them.
package images

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"
	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// The repositories the trials name. Pushed is the one a push creates and
// leaves. Made starts the name of one a call would make, and Absent of one
// that isn't there, for the calls that must be refused whether it is or
// not. Each of those two ends with a mark drawn for the trial, so that
// neither is ever a repository someone has: a role that is wrongly allowed
// must change nothing real.
const (
	Pushed = "verify-push"
	Made   = "verify-made"
	Absent = "verify-absent"
)

// ECR is the part of AWS's client that the trials use.
type ECR interface {
	CreateRepository(context.Context, *ecr.CreateRepositoryInput, ...func(*ecr.Options)) (*ecr.CreateRepositoryOutput, error)
	DeleteRepository(context.Context, *ecr.DeleteRepositoryInput, ...func(*ecr.Options)) (*ecr.DeleteRepositoryOutput, error)
	SetRepositoryPolicy(context.Context, *ecr.SetRepositoryPolicyInput, ...func(*ecr.Options)) (*ecr.SetRepositoryPolicyOutput, error)
	BatchDeleteImage(context.Context, *ecr.BatchDeleteImageInput, ...func(*ecr.Options)) (*ecr.BatchDeleteImageOutput, error)
}

// Pusher pushes an image to a repository of the registry, under a tag, as
// a pipeline's own tool would: through the registry's address. It says
// which parts the registry took before it was through or was stopped, so
// that a push stopped at its last request isn't taken for one that wrote
// nothing.
type Pusher interface {
	Push(ctx context.Context, repository, tag string, image Image) (sent []string, err error)
}

// Registry is one application in the registry, and what reaches it as the
// role being tried.
type Registry struct {
	App    contract.Application
	ECR    ECR
	Pusher Pusher
	// Tag is the tag of this run's image. No earlier run may have used it:
	// a repository's tags can't be pushed twice.
	Tag string
	// Run marks the repositories that Made and Absent name, in place of
	// eight characters drawn at random for each trial. A test sets it.
	Run string
}

// marked returns a name of the application's that no repository has: the
// start given, and the Registry's Run or eight characters drawn at random.
func (r Registry) marked(start string) (string, error) {
	mark := r.Run
	if mark == "" {
		mark = strings.ToLower(rand.Text())[:8]
	}
	return r.App.Repository(start + "-" + mark)
}

// TryPush pushes a small image to a repository of the application's, which
// the push creates if it isn't there. It then pushes another image under
// the same tag, which the registry must turn away: a tag that exists can't
// be moved. A registry that takes the second is a failure, not an answer.
func (r Registry) TryPush(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.App.Repository(Pushed)
	if err != nil {
		return workload.Outcome{}, err
	}
	outcome, err := r.push(ctx, repository, small(""))
	if err != nil || !outcome.Allowed() {
		return outcome, err
	}
	_, err = r.Pusher.Push(ctx, repository, r.Tag, small(r.Tag))
	switch {
	case err == nil:
		return outcome, fmt.Errorf("%s: a second image took the tag %s from the first: the repository's tags can be overwritten", outcome.Thing, r.Tag)
	case kept(err):
		outcome.Noted = "a second image under the same tag was turned away; the repository and the image stay, which the role can't delete"
		return outcome, nil
	case refused(err):
		outcome.Made = []string{"push an image"}
		outcome.Refused = "push a second image under the same tag: " + reason(err)
		return outcome, nil
	}
	return outcome, fmt.Errorf("%s: push a second image under the same tag: %w", outcome.Thing, err)
}

// TryPushRelease pushes to a repository under the application's release
// name, which is for a role that promotes and never for the one that
// pushes. If it is allowed, the repository stays.
func (r Registry) TryPushRelease(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.App.ReleaseRepository(Pushed)
	if err != nil {
		return workload.Outcome{}, err
	}
	outcome, err := r.push(ctx, repository, small(""))
	if err == nil && outcome.Allowed() {
		outcome.Noted = "the repository and the image stay, which the role can't delete"
	}
	return outcome, err
}

// push pushes one image. What the registry took before it refused is what
// the outcome says was made: a role that may upload an image's parts to a
// repository and is refused only its tag was allowed to write there.
func (r Registry) push(ctx context.Context, repository string, image Image) (workload.Outcome, error) {
	outcome := workload.Outcome{Thing: "repository " + repository}
	sent, err := r.Pusher.Push(ctx, repository, r.Tag, image)
	switch {
	case err == nil:
	case refused(err):
		outcome.Made = sent
		outcome.Refused = "push an image: " + reason(err)
	default:
		return outcome, fmt.Errorf("%s: push an image: %w", outcome.Thing, err)
	}
	return outcome, nil
}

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
