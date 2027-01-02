package images

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
)

// Tokens is the part of AWS's client that signs a job in to the registry.
type Tokens interface {
	GetAuthorizationToken(context.Context, *ecr.GetAuthorizationTokenInput, ...func(*ecr.Options)) (*ecr.GetAuthorizationTokenOutput, error)
}

// OCI pushes through the registry's own address, with the requests that
// every tool that pushes an image makes. A push made with AWS's client
// would be another thing: whether the registry creates a repository for it
// isn't written down, and it isn't what a pipeline does.
//
// Two things are kept in one place, send, which every request goes
// through. The job's token goes to the registry and nowhere else: nothing
// is sent to another address, and no redirect is followed. And every
// request that wrote is noted, so that a push stopped part-way says what
// it had written.
type OCI struct {
	// Address is the registry's, such as its dual-stack one, with no scheme.
	Address string
	Tokens  Tokens
	// Transport carries the requests. Nil is Go's own.
	Transport http.RoundTripper
}

// signIn trades the job's credentials for the registry's token.
func (o OCI) signIn(ctx context.Context) (*pushing, error) {
	token, err := o.Tokens.GetAuthorizationToken(ctx, &ecr.GetAuthorizationTokenInput{})
	if err != nil {
		return nil, err
	}
	if len(token.AuthorizationData) == 0 {
		return nil, errors.New("AWS gave no token for the registry")
	}
	return &pushing{OCI: o, pass: "Basic " + aws.ToString(token.AuthorizationData[0].AuthorizationToken)}, nil
}

// Push implements Pusher: it signs in, sends the layer and the config if
// the repository doesn't have them, and then the manifest under the tag.
// It returns every request that wrote, in order, as far as it got.
func (o OCI) Push(ctx context.Context, repository, tag string, image Image) ([]string, error) {
	p, err := o.signIn(ctx)
	if err != nil {
		return nil, err
	}
	base := "https://" + o.Address + "/v2/" + repository
	for _, part := range []struct {
		what string
		blob []byte
	}{{"the layer", image.Layer}, {"the config", image.Config}} {
		if err := p.upload(ctx, base, part.what, part.blob); err != nil {
			return p.took, err
		}
	}
	_, err = p.send(ctx, Tagging, http.MethodPut, base+"/manifests/"+tag, manifestType, image.manifest(), http.StatusCreated)
	return p.took, err
}

// Named implements Pusher: it asks the registry which image the tag names.
func (o OCI) Named(ctx context.Context, repository, tag string) (string, error) {
	p, err := o.signIn(ctx)
	if err != nil {
		return "", err
	}
	answer, err := p.send(ctx, "read the tag", http.MethodHead, "https://"+o.Address+"/v2/"+repository+"/manifests/"+tag, "", nil, http.StatusOK)
	if err != nil {
		return "", err
	}
	return answer.Get("Docker-Content-Digest"), nil
}

// upload sends one part of an image, unless the repository has it: any
// tool that pushes looks first. It opens an upload, and sends the whole
// part to where the registry says, which it may give from the address that
// was asked.
func (p *pushing) upload(ctx context.Context, base, what string, blob []byte) error {
	_, err := p.send(ctx, "look for "+what, http.MethodHead, base+"/blobs/"+digest(blob), "", nil, http.StatusOK)
	var answered *Answer
	if err == nil || !errors.As(err, &answered) || answered.Status != http.StatusNotFound {
		return err
	}
	uploads := base + "/blobs/uploads/"
	opened, err := p.send(ctx, "open an upload for "+what, http.MethodPost, uploads, "", nil, http.StatusAccepted)
	if err != nil {
		return err
	}
	to, err := url.Parse(uploads)
	if err == nil && opened.Get("Location") != "" {
		to, err = to.Parse(opened.Get("Location"))
	}
	if err != nil || opened.Get("Location") == "" {
		return errors.New("the registry opened an upload and didn't say where")
	}
	query := to.Query()
	query.Set("digest", digest(blob))
	to.RawQuery = query.Encode()
	_, err = p.send(ctx, "upload "+what, http.MethodPut, to.String(), "application/octet-stream", blob, http.StatusCreated)
	return err
}
