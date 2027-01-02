package images

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	ecrtypes "github.com/aws/aws-sdk-go-v2/service/ecr/types"
)

type tokens struct{ err error }

func (t tokens) GetAuthorizationToken(context.Context, *ecr.GetAuthorizationTokenInput, ...func(*ecr.Options)) (*ecr.GetAuthorizationTokenOutput, error) {
	return &ecr.GetAuthorizationTokenOutput{AuthorizationData: []ecrtypes.AuthorizationData{{AuthorizationToken: aws.String("dG9rZW4=")}}}, t.err
}

// registry is a registry that takes an image as the specification says,
// notes each request, and answers the request named in deny with that.
type registry struct {
	requests []string
	bodies   map[string][]byte
	deny     map[string]string
	// elsewhere is where an upload is sent, if not to the registry, and
	// redirect answers the request that opens one with a redirect there.
	elsewhere  string
	redirect   string
	redirected int
	// has says the repository has every part that is looked for.
	has bool
}

func (r *registry) ServeHTTP(w http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)
	call := request.Method + " " + request.URL.Path
	r.requests = append(r.requests, call)
	r.bodies[call+"?"+request.URL.Query().Get("digest")] = body
	if request.Header.Get("Authorization") != "Basic dG9rZW4=" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if answer, ok := r.deny[call]; ok {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(answer))
		return
	}
	switch {
	case request.Method == http.MethodHead && r.has:
		w.Header().Set("Docker-Content-Digest", "sha256:named")
		w.WriteHeader(http.StatusOK)
	case request.Method == http.MethodHead:
		w.WriteHeader(http.StatusNotFound)
	case request.URL.Path == "/redirected":
		r.redirected++
		w.WriteHeader(http.StatusAccepted)
	case request.Method == http.MethodPost && r.redirect != "":
		http.Redirect(w, request, r.redirect, http.StatusTemporaryRedirect)
	case request.Method == http.MethodPost && r.elsewhere != "":
		w.Header().Set("Location", r.elsewhere)
		w.WriteHeader(http.StatusAccepted)
	case request.Method == http.MethodPost:
		// From the address asked, as a registry may give it.
		w.Header().Set("Location", "upload-1?state=s")
		w.WriteHeader(http.StatusAccepted)
	default:
		w.WriteHeader(http.StatusCreated)
	}
}

func serve(t *testing.T, r *registry) OCI {
	t.Helper()
	r.bodies = map[string][]byte{}
	server := httptest.NewTLSServer(r)
	t.Cleanup(server.Close)
	return OCI{Address: strings.TrimPrefix(server.URL, "https://"), Tokens: tokens{}, Transport: server.Client().Transport}
}
