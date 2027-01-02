package images

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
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
	// elsewhere sends an upload to another address, and redirect answers
	// the request that opens one with a redirect to redirected.
	elsewhere  bool
	redirect   string
	redirected int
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
	case request.URL.Path == "/redirected":
		r.redirected++
		w.WriteHeader(http.StatusAccepted)
	case request.Method == http.MethodPost && r.redirect != "":
		http.Redirect(w, request, r.redirect, http.StatusTemporaryRedirect)
	case request.Method == http.MethodPost && r.elsewhere:
		w.Header().Set("Location", "https://elsewhere.example/upload")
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
	return OCI{Address: strings.TrimPrefix(server.URL, "https://"), Tokens: tokens{}, HTTP: server.Client()}
}

// A push opens an upload for the layer and for the config, sends each to
// where the registry said with its digest, and then the manifest that
// names both, under the tag.
func TestAPushUploadsTheLayerTheConfigAndTheManifest(t *testing.T) {
	r := &registry{}
	image := small("")
	sent, err := serve(t, r).Push(t.Context(), "booking/verify-push", "run-7", image)
	if err != nil || !slices.Equal(sent, []string{"upload the layer", "upload the config", "tag the image"}) {
		t.Fatalf("Push() = %v, %v", sent, err)
	}
	const uploads = "/v2/booking/verify-push/blobs/uploads/"
	want := []string{"POST " + uploads, "PUT " + uploads + "upload-1", "POST " + uploads, "PUT " + uploads + "upload-1", "PUT /v2/booking/verify-push/manifests/run-7"}
	if !slices.Equal(r.requests, want) {
		t.Errorf("requests %v, want %v", r.requests, want)
	}
	for name, part := range map[string][]byte{"layer": image.Layer, "config": image.Config} {
		if got := r.bodies["PUT "+uploads+"upload-1?"+digest(part)]; string(got) != string(part) {
			t.Errorf("the %s wasn't sent whole under its digest", name)
		}
	}
	var manifest struct {
		MediaType string
		Config    struct{ Digest string }
		Layers    []struct {
			Digest string
			Size   int
		}
	}
	if err := json.Unmarshal(r.bodies["PUT /v2/booking/verify-push/manifests/run-7?"], &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.MediaType != manifestType || manifest.Config.Digest != digest(image.Config) || len(manifest.Layers) != 1 || manifest.Layers[0].Digest != digest(image.Layer) || manifest.Layers[0].Size != len(image.Layer) {
		t.Errorf("the manifest is %+v", manifest)
	}
}

// The image is the same every time, and another with a note.
func TestTheSmallImageIsAlwaysTheSame(t *testing.T) {
	first, again, noted := small("").manifest(), small("").manifest(), small("run-7").manifest()
	if string(first) != string(again) {
		t.Error("two images with no note differ")
	}
	if string(first) == string(noted) {
		t.Error("an image with a note is the image without")
	}
}

// What the registry refuses is an answer with its code and its reason, and
// tells a refusal from a tag that is kept and from anything else.
func TestTheRegistrysAnswerIsRead(t *testing.T) {
	denial := `{"errors":[{"code":"DENIED","message":"User: arn:aws:sts::1:assumed-role/r/s is not authorized to perform: ecr:InitiateLayerUpload on resource: arn:aws:ecr:us-east-2:1:repository/x/y"}]}`
	r := &registry{deny: map[string]string{"POST /v2/x/y/blobs/uploads/": denial}}
	_, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small(""))
	var answer *Answer
	if !errors.As(err, &answer) || answer.Status != 403 || answer.Code != "DENIED" || !refused(err) || kept(err) {
		t.Fatalf("a denial: %v", err)
	}
	if want := "the registry answered 403 DENIED: not allowed ecr:InitiateLayerUpload on arn:aws:ecr:us-east-2:1:repository/x/y"; err.Error() != want {
		t.Errorf("the error is %q, want %q", err, want)
	}
	if len(r.requests) != 1 {
		t.Errorf("it went on after a refusal: %v", r.requests)
	}
	// An answer that is no JSON is still a refusal by its status, and is
	// named by the status and not by its body.
	r = &registry{deny: map[string]string{"PUT /v2/x/y/manifests/run-7": "no"}}
	sent, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small(""))
	if !refused(err) || !slices.Equal(sent, []string{"upload the layer", "upload the config"}) || err.Error() != "the registry answered 403 Forbidden" {
		t.Errorf("a bare 403 at the tag: %v, after %v", err, sent)
	}
	if !kept(taken) || refused(taken) || kept(shut) || refused(errBroken) || kept(errBroken) || !refused(denied) {
		t.Error("the answers aren't told apart")
	}
}

// The job's token goes to the registry and nowhere else.
func TestAnUploadSentElsewhereIsNotFollowed(t *testing.T) {
	r := &registry{elsewhere: true}
	_, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small(""))
	if err == nil || !strings.Contains(err.Error(), "another address") || len(r.requests) != 1 {
		t.Errorf("got %v after %v", err, r.requests)
	}
}

// A redirect is not followed, even to the registry itself: Go would send
// the token along before anything here saw where it led.
func TestARedirectIsNotFollowed(t *testing.T) {
	r := &registry{redirect: "/redirected"}
	_, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small(""))
	var answer *Answer
	if !errors.As(err, &answer) || answer.Status != http.StatusTemporaryRedirect || refused(err) || r.redirected != 0 || len(r.requests) != 1 {
		t.Errorf("got %v after %v, and %d requests followed", err, r.requests, r.redirected)
	}
}

func TestAPushWithoutATokenOrARegistry(t *testing.T) {
	o := serve(t, &registry{})
	o.Tokens = tokens{err: denied}
	if _, err := o.Push(t.Context(), "x/y", "run-7", small("")); !refused(err) {
		t.Errorf("no token: %v", err)
	}
	// A registry that can't be reached is named by what went wrong, and
	// not by its address, which holds the account.
	o = OCI{Address: "127.0.0.1:1", Tokens: tokens{}, HTTP: &http.Client{}}
	if _, err := o.Push(t.Context(), "x/y", "run-7", small("")); err == nil || refused(err) || strings.Contains(err.Error(), "127.0.0.1:1/v2") || !strings.HasPrefix(err.Error(), "reach the registry: ") {
		t.Errorf("no registry: %v", err)
	}
}
