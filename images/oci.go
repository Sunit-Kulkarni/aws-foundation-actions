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
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// Tokens is the part of AWS's client that signs a job in to the registry.
type Tokens interface {
	GetAuthorizationToken(context.Context, *ecr.GetAuthorizationTokenInput, ...func(*ecr.Options)) (*ecr.GetAuthorizationTokenOutput, error)
}

// OCI pushes through the registry's own address, with the requests that
// every tool that pushes an image makes. A push made with AWS's client
// would be another thing: whether the registry creates a repository for it
// isn't written down, and it isn't what a pipeline does.
type OCI struct {
	// Address is the registry's, such as its dual-stack one, with no scheme.
	Address string
	Tokens  Tokens
	HTTP    *http.Client
}

// Answer is what the registry said to a request it didn't take.
type Answer struct {
	Status        int
	Code, Message string
}

func (a *Answer) Error() string {
	return fmt.Sprintf("the registry answered %d %s", a.Status, reason(a))
}

// reason is what was refused, as workload.Reason cuts it down. An answer
// with a code and no message ends at its code.
func reason(err error) string {
	return strings.TrimSuffix(workload.Reason(err), ":")
}

// ErrorCode, ErrorMessage and ErrorFault make an Answer read as one of
// AWS's, so that its reason is cut down the same way.
func (a *Answer) ErrorCode() string             { return a.Code }
func (a *Answer) ErrorMessage() string          { return a.Message }
func (a *Answer) ErrorFault() smithy.ErrorFault { return smithy.FaultClient }

// refused says whether AWS or the registry answered that the caller isn't
// allowed. The registry says so with 403, and the code DENIED.
func refused(err error) bool {
	var answered *Answer
	if errors.As(err, &answered) {
		return answered.Status == http.StatusForbidden || answered.Code == "DENIED"
	}
	return workload.Refused(err)
}

// kept says whether the registry turned an image away because its tag is
// taken and can't be moved.
func kept(err error) bool {
	var answered *Answer
	return errors.As(err, &answered) && answered.Status != http.StatusForbidden &&
		(answered.Code == "TAG_INVALID" || strings.Contains(answered.Message, "immutable"))
}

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
		if err := o.upload(ctx, pass, base, part.blob); err != nil {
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
// whole part to where the registry says.
func (o OCI) upload(ctx context.Context, pass, base string, blob []byte) error {
	uploads := base + "/blobs/uploads/"
	opened, err := o.send(ctx, pass, http.MethodPost, uploads, "", nil, http.StatusAccepted)
	if err != nil {
		return err
	}
	// Where the registry says, which it may give from the address asked.
	to, err := url.Parse(uploads)
	if err != nil {
		return err
	}
	if to, err = to.Parse(opened.Get("Location")); err != nil || opened.Get("Location") == "" {
		return errors.New("the registry opened an upload and didn't say where")
	}
	// Only to the registry itself: the request carries the job's token.
	if to.Scheme != "https" || to.Host != o.Address {
		return errors.New("the registry sent the upload to another address")
	}
	query := to.Query()
	query.Set("digest", digest(blob))
	to.RawQuery = query.Encode()
	_, err = o.send(ctx, pass, http.MethodPut, to.String(), "application/octet-stream", blob, http.StatusCreated)
	return err
}

// send makes one request, and returns the answer's headers if its status
// is the one wanted. Any other status is an Answer.
//
// It follows no redirect: the request carries the job's token, and a
// redirect would be followed before anything here saw where it led. A
// registry that redirects is answered with an Answer of that status.
func (o OCI) send(ctx context.Context, pass, method, to, contentType string, body []byte, want int) (http.Header, error) {
	request, err := http.NewRequestWithContext(ctx, method, to, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", pass)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	client := *o.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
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
	answer := &Answer{Status: response.StatusCode}
	var said struct {
		Errors []struct{ Code, Message string }
	}
	content, _ := io.ReadAll(io.LimitReader(response.Body, 1<<16))
	if json.Unmarshal(content, &said) == nil && len(said.Errors) > 0 {
		answer.Code, answer.Message = said.Errors[0].Code, said.Errors[0].Message
	}
	// An answer with no reason of the registry's is named by its status,
	// and never by whatever else its body held.
	if answer.Code == "" {
		answer.Code = http.StatusText(answer.Status)
	}
	return nil, answer
}
