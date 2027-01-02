package images

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
)

var (
	// all are the parts of a push that went through.
	all       = []string{"open an upload for the layer", "upload the layer", "open an upload for the config", "upload the config", "tag the image"}
	denied    = &smithy.GenericAPIError{Code: "AccessDeniedException", Message: "User: arn:aws:sts::1:assumed-role/r/s is not authorized to perform: ecr:Thing on resource: arn:aws:ecr:us-east-2:1:repository/booking/x"}
	missing   = &smithy.GenericAPIError{Code: "RepositoryNotFoundException", Message: "The repository with name 'booking/verify-absent' does not exist"}
	errBroken = errors.New("the network is down")
	shut      = &Answer{Status: 403, Code: "DENIED", Message: "User: arn:aws:sts::1:assumed-role/r/s is not authorized to perform: ecr:InitiateLayerUpload on resource: arn:aws:ecr:us-east-2:1:repository/booking/verify-push"}
	taken     = &Answer{To: Tagging, Status: 400, Code: "TAG_INVALID", Message: "The image tag 'run-7' already exists in the 'booking/verify-push' repository and cannot be overwritten because the repository is immutable."}
)

// fake stands in for AWS and the registry: it notes each call, and answers
// with the error a test set for it.
type fake struct {
	calls []string
	fail  map[string]error
	// pushed are the images pushed, as "<repository>:<tag>", and distinct
	// whether each push sent a different image from the one before it.
	pushed   []string
	last     string
	distinct []bool
	// partial is what a push that didn't go through says the registry
	// took before, by call. One that went through took all.
	partial map[string][]string
	// first is the digest of the first image pushed, which the tag names
	// unless moved says it names another.
	first string
	moved bool
}

func (f *fake) Named(_ context.Context, repository, _ string) (string, error) {
	if f.moved {
		return "sha256:another", f.answer("Named", repository)
	}
	return f.first, f.answer("Named", repository)
}

func (f *fake) answer(call, repository string) error {
	f.calls = append(f.calls, call+" "+repository)
	return f.fail[call]
}

func (f *fake) Push(_ context.Context, repository, tag string, image Image) ([]string, error) {
	f.pushed = append(f.pushed, repository+":"+tag)
	f.distinct = append(f.distinct, string(image.manifest()) != f.last)
	f.last = string(image.manifest())
	if len(f.pushed) == 1 {
		f.first = image.digest()
	}
	call := "Push"
	if len(f.pushed) > 1 {
		call = "PushAgain"
	}
	if err := f.answer(call, repository); err != nil {
		return f.partial[call], err
	}
	return all, nil
}

func (f *fake) CreateRepository(_ context.Context, in *ecr.CreateRepositoryInput, _ ...func(*ecr.Options)) (*ecr.CreateRepositoryOutput, error) {
	return &ecr.CreateRepositoryOutput{}, f.answer("CreateRepository", *in.RepositoryName)
}

func (f *fake) DeleteRepository(_ context.Context, in *ecr.DeleteRepositoryInput, _ ...func(*ecr.Options)) (*ecr.DeleteRepositoryOutput, error) {
	// A delete with force is a trial removing what it made.
	if in.Force {
		return &ecr.DeleteRepositoryOutput{}, f.answer("Remove", *in.RepositoryName)
	}
	return &ecr.DeleteRepositoryOutput{}, f.answer("DeleteRepository", *in.RepositoryName)
}

func (f *fake) SetRepositoryPolicy(_ context.Context, in *ecr.SetRepositoryPolicyInput, _ ...func(*ecr.Options)) (*ecr.SetRepositoryPolicyOutput, error) {
	return &ecr.SetRepositoryPolicyOutput{}, f.answer("SetRepositoryPolicy", *in.RepositoryName)
}

func (f *fake) BatchDeleteImage(_ context.Context, in *ecr.BatchDeleteImageInput, _ ...func(*ecr.Options)) (*ecr.BatchDeleteImageOutput, error) {
	return &ecr.BatchDeleteImageOutput{}, f.answer("BatchDeleteImage", *in.RepositoryName+":"+*in.ImageIds[0].ImageTag)
}

func booking(t *testing.T, fail map[string]error) (Registry, *fake) {
	t.Helper()
	app, err := contract.NewApplication("booking")
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{fail: fail}
	return Registry{App: app, ECR: f, Pusher: f, Tag: "run-7", Run: "ab12cd34"}, f
}
