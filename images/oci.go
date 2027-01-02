package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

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

// patience is how long one request may take.
const patience = time.Minute

// Push implements Pusher: it signs in, sends the layer and the config if
// the repository doesn't have them, and then the manifest under the tag.
// It returns every request that wrote, in order, as far as it got.
func (o OCI) Push(ctx context.Context, repository, tag string, image Image) ([]string, error) {
	token, err := o.Tokens.GetAuthorizationToken(ctx, &ecr.GetAuthorizationTokenInput{})
	if err != nil {
		return nil, err
	}
	if len(token.AuthorizationData) == 0 {
		return nil, errors.New("AWS gave no token for the registry")
	}
	p := &pushing{OCI: o, pass: "Basic " + aws.ToString(token.AuthorizationData[0].AuthorizationToken)}
	base := "https://" + o.Address + "/v2/" + repository
	for _, part := range []struct {
		what string
		blob []byte
	}{{"the layer", image.Layer}, {"the config", image.Config}} {
		if err := p.upload(ctx, base, part.what, part.blob); err != nil {
			return p.took, err
		}
	}
	_, err = p.send(ctx, "tag the image", http.MethodPut, base+"/manifests/"+tag, manifestType, image.manifest(), http.StatusCreated)
	return p.took, err
}

// pushing is one push: the job's token, and each request of it that the
// registry took and that wrote something.
type pushing struct {
	OCI
	pass string
	took []string
}

// upload sends one part of an image, unless the repository has it: any
// tool that pushes looks first. It opens an upload, and sends the whole
// part to where the registry says, which it may give from the address that
// was asked.
func (p *pushing) upload(ctx context.Context, base, what string, blob []byte) error {
	_, err := p.send(ctx, "", http.MethodHead, base+"/blobs/"+digest(blob), "", nil, http.StatusOK)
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

// send makes one request with the job's token, and returns the answer's
// headers if its status is the one wanted. Any other status is an Answer,
// a redirect among them: none is followed, since Go would send the token
// along before anything here saw where it led.
//
// wrote names a request that writes, and is noted once the registry took
// it. Every request goes through here, so what a push wrote is whatever
// was noted, however far the push got.
func (p *pushing) send(ctx context.Context, wrote, method, to, contentType string, body []byte, want int) (http.Header, error) {
	request, err := http.NewRequestWithContext(ctx, method, to, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if request.URL.Scheme != "https" || request.URL.Host != p.Address {
		return nil, errors.New("the registry asked for a request to another address, which wasn't sent: it would carry the job's token")
	}
	request.Header.Set("Authorization", p.pass)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	client := http.Client{Transport: p.Transport, Timeout: patience, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	response, err := client.Do(request)
	if err != nil {
		// The error of a request names its address, and the address the
		// account: only what went wrong is kept.
		var wrapped *url.Error
		if errors.As(err, &wrapped) {
			err = wrapped.Err
		}
		return nil, fmt.Errorf("reach the registry: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != want {
		return nil, read(response)
	}
	if wrote != "" {
		p.took = append(p.took, wrote)
	}
	return response.Header, nil
}
