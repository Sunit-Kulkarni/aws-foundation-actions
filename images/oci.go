package images

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
// The job's token goes to the registry and nowhere else. That is kept in
// one place, send, which every request goes through: it sends nothing to
// another address, and follows no redirect.
type OCI struct {
	// Address is the registry's, such as its dual-stack one, with no scheme.
	Address string
	Tokens  Tokens
	// Transport carries the requests. Nil is Go's own.
	Transport http.RoundTripper
}

// patience is how long one request may take.
const patience = time.Minute

// Push implements Pusher: it signs in, uploads the layer and the config,
// and then the manifest under the tag. It returns the parts the registry
// took.
func (o OCI) Push(ctx context.Context, repository, tag string, image Image) ([]string, error) {
	token, err := o.Tokens.GetAuthorizationToken(ctx, &ecr.GetAuthorizationTokenInput{})
	if err != nil {
		return nil, err
	}
	if len(token.AuthorizationData) == 0 {
		return nil, errors.New("AWS gave no token for the registry")
	}
	pass := "Basic " + aws.ToString(token.AuthorizationData[0].AuthorizationToken)
	base := "https://" + o.Address + "/v2/" + repository
	var sent []string
	for _, part := range []struct {
		what string
		blob []byte
	}{{"upload the layer", image.Layer}, {"upload the config", image.Config}} {
		if err := o.upload(ctx, pass, base+"/blobs/uploads/", part.blob); err != nil {
			return sent, err
		}
		sent = append(sent, part.what)
	}
	if _, err = o.send(ctx, pass, http.MethodPut, base+"/manifests/"+tag, manifestType, image.manifest(), http.StatusCreated); err != nil {
		return sent, err
	}
	return append(sent, "tag the image"), nil
}

// upload sends one part of an image: it opens an upload, and sends the
// whole part to where the registry says, which it may give from the
// address that was asked.
func (o OCI) upload(ctx context.Context, pass, uploads string, blob []byte) error {
	opened, err := o.send(ctx, pass, http.MethodPost, uploads, "", nil, http.StatusAccepted)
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
	_, err = o.send(ctx, pass, http.MethodPut, to.String(), "application/octet-stream", blob, http.StatusCreated)
	return err
}

// send makes one request with the job's token, and returns the answer's
// headers if its status is the one wanted. Any other status is an Answer,
// a redirect among them: none is followed, since Go would send the token
// along before anything here saw where it led.
func (o OCI) send(ctx context.Context, pass, method, to, contentType string, body []byte, want int) (http.Header, error) {
	request, err := http.NewRequestWithContext(ctx, method, to, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if request.URL.Scheme != "https" || request.URL.Host != o.Address {
		return nil, errors.New("the registry asked for a request to another address, which wasn't sent: it would carry the job's token")
	}
	request.Header.Set("Authorization", pass)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	client := http.Client{Transport: o.Transport, Timeout: patience, CheckRedirect: func(*http.Request, []*http.Request) error {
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
	if response.StatusCode == want {
		return response.Header, nil
	}
	return nil, read(response)
}

// read makes an Answer of a response the registry gave in place of the one
// wanted. Without a reason of the registry's, it is named by its status,
// and never by whatever else its body held.
func read(response *http.Response) *Answer {
	answer := &Answer{Status: response.StatusCode, Code: http.StatusText(response.StatusCode)}
	var said struct {
		Errors []struct{ Code, Message string }
	}
	content, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	if json.Unmarshal(content, &said) == nil && len(said.Errors) > 0 && said.Errors[0].Code != "" {
		answer.Code, answer.Message = said.Errors[0].Code, said.Errors[0].Message
	}
	return answer
}
