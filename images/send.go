package images

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// patience is how long one request may take.
const patience = time.Minute

// pushing is one push: the job's token, and each request of it that the
// registry took and that wrote something.
type pushing struct {
	OCI
	pass string
	took []string
}

// send makes one request with the job's token, and returns the answer's
// headers if its status is the one wanted. Any other status is an Answer,
// a redirect among them: none is followed, since Go would send the token
// along before anything here saw where it led.
//
// what names the request. Every request goes through here, so two more
// things are decided here and nowhere else. A request that writes is noted
// once the registry took it, so that what a push wrote is whatever was
// noted, however far it got. And an Answer says which request it was to,
// so that a caller knows what the registry turned away and not only that
// it turned something away.
func (p *pushing) send(ctx context.Context, what, method, to, contentType string, body []byte, want int) (http.Header, error) {
	request, err := http.NewRequestWithContext(ctx, method, to, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if request.URL.Scheme != "https" || request.URL.Host != p.Address {
		return nil, errors.New("the registry asked for a request to another address, which wasn't sent: it would carry the job's token")
	}
	request.Header.Set("Authorization", p.pass)
	request.Header.Set("Accept", manifestType)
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
		return nil, read(what, response)
	}
	if method != http.MethodHead {
		p.took = append(p.took, what)
	}
	return response.Header, nil
}
