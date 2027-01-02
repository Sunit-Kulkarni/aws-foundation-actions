package images

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// A push looks for the layer and for the config, opens an upload for each
// that the repository lacks, sends it to where the registry said with its
// digest, and then the manifest that names both, under the tag.
func TestAPushUploadsTheLayerTheConfigAndTheManifest(t *testing.T) {
	r := &registry{}
	image := small("")
	sent, err := serve(t, r).Push(t.Context(), "booking/verify-push", "run-7", image)
	if err != nil || !slices.Equal(sent, all) {
		t.Fatalf("Push() = %v, %v", sent, err)
	}
	const blobs, uploads = "/v2/booking/verify-push/blobs/", "/v2/booking/verify-push/blobs/uploads/"
	want := []string{
		"HEAD " + blobs + digest(image.Layer), "POST " + uploads, "PUT " + uploads + "upload-1",
		"HEAD " + blobs + digest(image.Config), "POST " + uploads, "PUT " + uploads + "upload-1",
		"PUT /v2/booking/verify-push/manifests/run-7",
	}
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

// What a push wrote is every request that wrote, as far as it got: a part
// the repository has is not sent again, and an upload that was opened and
// then refused was still opened.
func TestAPushSaysWhatItWrote(t *testing.T) {
	r := &registry{has: true}
	if sent, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small("")); err != nil || !slices.Equal(sent, all[4:]) || len(r.requests) != 3 {
		t.Errorf("parts that are there: sent %v, %v, after %v", sent, err, r.requests)
	}
	r = &registry{deny: map[string]string{"PUT /v2/x/y/blobs/uploads/upload-1": "no"}}
	if sent, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small("")); !refused(err) || !slices.Equal(sent, all[:1]) {
		t.Errorf("an upload opened and refused: sent %v, %v", sent, err)
	}
	// A look that is refused is a refusal with nothing written.
	r = &registry{deny: map[string]string{"HEAD /v2/x/y/blobs/" + digest(small("").Layer): ""}}
	if sent, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small("")); !refused(err) || len(sent) != 0 || len(r.requests) != 1 {
		t.Errorf("a look refused: sent %v, %v, after %v", sent, err, r.requests)
	}
}

// What a tag names is read from the registry, with the job's token.
func TestTheImageATagNamesIsRead(t *testing.T) {
	r := &registry{has: true}
	if named, err := serve(t, r).Named(t.Context(), "x/y", "run-7"); err != nil || named != "sha256:named" || !slices.Equal(r.requests, []string{"HEAD /v2/x/y/manifests/run-7"}) {
		t.Errorf("Named() = %q, %v, after %v", named, err, r.requests)
	}
	if _, err := serve(t, &registry{}).Named(t.Context(), "x/y", "run-7"); err == nil {
		t.Error("a tag that isn't there was read")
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
// tells a refusal from anything else.
func TestTheRegistrysAnswerIsRead(t *testing.T) {
	denial := `{"errors":[{"code":"DENIED","message":"User: arn:aws:sts::1:assumed-role/r/s is not authorized to perform: ecr:InitiateLayerUpload on resource: arn:aws:ecr:us-east-2:1:repository/x/y"}]}`
	r := &registry{deny: map[string]string{"POST /v2/x/y/blobs/uploads/": denial}}
	_, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small(""))
	var answer *Answer
	if !errors.As(err, &answer) || answer.To != "open an upload for the layer" || answer.Status != 403 || answer.Code != "DENIED" || !refused(err) {
		t.Fatalf("a denial: %v", err)
	}
	if want := "the registry answered 403 DENIED: not allowed ecr:InitiateLayerUpload on arn:aws:ecr:us-east-2:1:repository/x/y"; err.Error() != want {
		t.Errorf("the error is %q, want %q", err, want)
	}
	if len(r.requests) != 2 {
		t.Errorf("it went on after a refusal: %v", r.requests)
	}
	// An answer that is no JSON is still a refusal by its status, and is
	// named by the status and not by its body.
	r = &registry{deny: map[string]string{"PUT /v2/x/y/manifests/run-7": "no"}}
	sent, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small(""))
	if !refused(err) || !slices.Equal(sent, all[:4]) || err.Error() != "the registry answered 403 Forbidden" {
		t.Errorf("a bare 403 at the tag: %v, after %v", err, sent)
	}
	if !errors.As(err, &answer) || answer.To != Tagging || kept(err) {
		t.Errorf("a refusal at the tag is an answer to %q, and kept: %v", answer.To, kept(err))
	}
	if refused(taken) || !kept(taken) || !refused(shut) || kept(shut) || refused(errBroken) || kept(errBroken) || !refused(denied) {
		t.Error("the answers aren't told apart")
	}
}

// The job's token goes to the registry and nowhere else: not to another
// host, not to the registry without TLS, and not to a port beside its own.
func TestNothingIsSentToAnotherAddress(t *testing.T) {
	for _, elsewhere := range []string{"https://elsewhere.example/upload", "http://%s/upload", "https://sub.%s/upload"} {
		r := &registry{}
		o := serve(t, r)
		r.elsewhere = strings.ReplaceAll(elsewhere, "%s", o.Address)
		sent, err := o.Push(t.Context(), "x/y", "run-7", small(""))
		if err == nil || !strings.Contains(err.Error(), "another address") || len(r.requests) != 2 || !slices.Equal(sent, all[:1]) {
			t.Errorf("%s: got %v after %v, sent %v", r.elsewhere, err, r.requests, sent)
		}
	}
}

// A redirect is not followed, even to the registry itself: Go would send
// the token along before anything here saw where it led.
func TestARedirectIsNotFollowed(t *testing.T) {
	r := &registry{redirect: "/redirected"}
	_, err := serve(t, r).Push(t.Context(), "x/y", "run-7", small(""))
	var answer *Answer
	if !errors.As(err, &answer) || answer.Status != http.StatusTemporaryRedirect || refused(err) || r.redirected != 0 || len(r.requests) != 2 {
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
	o = OCI{Address: "127.0.0.1:1", Tokens: tokens{}}
	if _, err := o.Push(t.Context(), "x/y", "run-7", small("")); err == nil || refused(err) || strings.Contains(err.Error(), "127.0.0.1:1/v2") || !strings.HasPrefix(err.Error(), "reach the registry: ") {
		t.Errorf("no registry: %v", err)
	}
}
