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
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/ecr"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

// The repositories the trials name. Pushed is the one a push creates and
// leaves. Made starts the name of one a call would make, and Absent of one
// that isn't there, for a policy that must not be set. Each of those two
// ends with a mark drawn for the trial, so that neither is ever a
// repository someone has: a role that is wrongly allowed must change
// nothing real.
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
	// Named returns the digest of the image that a tag names.
	Named(ctx context.Context, repository, tag string) (digest string, err error)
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
