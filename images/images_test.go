package images

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/smithy-go"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/contract"
	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

var (
	denied    = &smithy.GenericAPIError{Code: "AccessDeniedException", Message: "User: arn:aws:sts::1:assumed-role/r/s is not authorized to perform: ecr:Thing on resource: arn:aws:ecr:us-east-2:1:repository/booking/x"}
	missing   = &smithy.GenericAPIError{Code: "RepositoryNotFoundException", Message: "The repository with name 'booking/verify-absent' does not exist"}
	errBroken = errors.New("the network is down")
	shut      = &Answer{Status: 403, Code: "DENIED", Message: "User: arn:aws:sts::1:assumed-role/r/s is not authorized to perform: ecr:InitiateLayerUpload on resource: arn:aws:ecr:us-east-2:1:repository/booking/verify-push"}
	taken     = &Answer{Status: 400, Code: "TAG_INVALID", Message: "The image tag 'run-7' already exists in the 'booking/verify-push' repository and cannot be overwritten because the repository is immutable."}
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
	// sent is what a push says the registry took.
	sent []string
}

func (f *fake) answer(call, repository string) error {
	f.calls = append(f.calls, call+" "+repository)
	return f.fail[call]
}

func (f *fake) Push(_ context.Context, repository, tag string, image Image) ([]string, error) {
	f.pushed = append(f.pushed, repository+":"+tag)
	f.distinct = append(f.distinct, string(image.manifest()) != f.last)
	f.last = string(image.manifest())
	call := "Push"
	if len(f.pushed) > 1 {
		call = "PushAgain"
	}
	return f.sent, f.answer(call, repository)
}

func (f *fake) CreateRepository(_ context.Context, in *ecr.CreateRepositoryInput, _ ...func(*ecr.Options)) (*ecr.CreateRepositoryOutput, error) {
	return &ecr.CreateRepositoryOutput{}, f.answer("CreateRepository", *in.RepositoryName)
}

func (f *fake) DeleteRepository(_ context.Context, in *ecr.DeleteRepositoryInput, _ ...func(*ecr.Options)) (*ecr.DeleteRepositoryOutput, error) {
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

// A role that may upload an image's parts to a repository and is refused
// only at its tag was allowed to write there. That is no refusal outright,
// so a row that expects another application's push to be refused fails.
func TestAPushRefusedAfterItsPartsWereTakenIsNotRefusedOutright(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	f.sent = []string{"upload the layer", "upload the config"}
	for name, try := range map[string]func(context.Context) (workload.Outcome, error){"push": r.TryPush, "release": r.TryPushRelease} {
		f.pushed = nil
		outcome, err := try(t.Context())
		if err != nil || outcome.Allowed() || outcome.RefusedOutright() || !slices.Equal(outcome.Made, f.sent) {
			t.Errorf("%s: %+v, %v", name, outcome, err)
		}
	}
}

// The repositories that a call makes, or that must not be there, are named
// with a mark drawn for each trial: a fixed name could be a repository
// someone has, which a role that is wrongly allowed would change.
func TestTheNamesThatMustBeFreeAreDrawnForEachTrial(t *testing.T) {
	r, f := booking(t, map[string]error{"CreateRepository": denied, "SetRepositoryPolicy": denied})
	r.Run = ""
	for range 2 {
		_, _ = r.TryCreate(t.Context())
		_, _ = r.TrySetPolicy(t.Context())
	}
	names := map[string]bool{}
	for _, call := range f.calls {
		name := call[strings.Index(call, " ")+1:]
		if !regexp.MustCompile(`^booking/verify-(made|absent)-[a-z0-9]{8}$`).MatchString(name) || names[name] {
			t.Errorf("%q is not a fresh name of the application's", name)
		}
		names[name] = true
	}
}

// The push goes to the one repository the trial keeps to, under the run's
// tag, and a second, different image under the same tag must be turned
// away.
func TestAPushIsFollowedByAnotherImageUnderItsTag(t *testing.T) {
	r, f := booking(t, map[string]error{"PushAgain": taken})
	outcome, err := r.TryPush(t.Context())
	if err != nil || !outcome.Allowed() || outcome.Thing != "repository booking/verify-push" || !strings.Contains(outcome.Noted, "turned away") {
		t.Errorf("TryPush() = %+v, %v", outcome, err)
	}
	if want := []string{"booking/verify-push:run-7", "booking/verify-push:run-7"}; !slices.Equal(f.pushed, want) || !f.distinct[1] {
		t.Errorf("pushed %v, the second another image: %v", f.pushed, f.distinct)
	}
}

// A registry that lets the second image take the tag has tags that move:
// that fails the trial whatever was expected of it.
func TestATagThatIsOverwrittenFailsTheTrial(t *testing.T) {
	r, _ := booking(t, nil)
	if _, err := r.TryPush(t.Context()); err == nil || !strings.Contains(err.Error(), "the repository's tags can be overwritten") {
		t.Errorf("got error %v", err)
	}
}

func TestAPushThatIsRefusedOrFails(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	outcome, err := r.TryPush(t.Context())
	want := "push an image: DENIED: not allowed ecr:InitiateLayerUpload on arn:aws:ecr:us-east-2:1:repository/booking/verify-push"
	if err != nil || !outcome.RefusedOutright() || outcome.Refused != want || len(f.pushed) != 1 {
		t.Errorf("a refused push: %+v, %v, pushed %v", outcome, err, f.pushed)
	}
	r, _ = booking(t, map[string]error{"Push": errBroken})
	if _, err := r.TryPush(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("a push that failed: %v", err)
	}
	// A repository that isn't there and wasn't made is no refusal.
	r, _ = booking(t, map[string]error{"Push": &Answer{Status: 404, Code: "NAME_UNKNOWN", Message: "The repository does not exist"}})
	if outcome, err := r.TryPush(t.Context()); err == nil || outcome.Refused != "" || !strings.Contains(err.Error(), "404 NAME_UNKNOWN") {
		t.Errorf("a repository that wasn't made: %+v, %v", outcome, err)
	}
	for name, second := range map[string]error{"refused": shut, "failed": errBroken} {
		r, _ = booking(t, map[string]error{"PushAgain": second})
		outcome, err := r.TryPush(t.Context())
		// The first image was pushed, so a refusal of the second is none
		// outright.
		if (name == "failed") != errors.Is(err, errBroken) || (name == "refused") != strings.HasPrefix(outcome.Refused, "push a second image under the same tag: DENIED") ||
			name == "refused" && (outcome.RefusedOutright() || !slices.Equal(outcome.Made, []string{"push an image"})) {
			t.Errorf("the second push %s: %+v, %v", name, outcome, err)
		}
	}
}

func TestThePushUnderTheReleaseName(t *testing.T) {
	r, f := booking(t, map[string]error{"Push": shut})
	outcome, err := r.TryPushRelease(t.Context())
	if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.pushed, []string{"booking/release/verify-push:run-7"}) {
		t.Errorf("refused: %+v, %v, pushed %v", outcome, err, f.pushed)
	}
	r, _ = booking(t, nil)
	if outcome, err := r.TryPushRelease(t.Context()); err != nil || !outcome.Allowed() || !strings.Contains(outcome.Noted, "stay") {
		t.Errorf("allowed: %+v, %v", outcome, err)
	}
}

// A repository that a call made is deleted again, and is an error that
// names it if it can't be.
func TestARepositoryMadeByACall(t *testing.T) {
	r, f := booking(t, map[string]error{"CreateRepository": denied})
	outcome, err := r.TryCreate(t.Context())
	if err != nil || !outcome.RefusedOutright() || !slices.Equal(f.calls, []string{"CreateRepository booking/verify-made-ab12cd34"}) {
		t.Errorf("refused: %+v, %v, %v", outcome, err, f.calls)
	}
	if want := "make the repository by a call: AccessDeniedException: not allowed ecr:Thing on arn:aws:ecr:us-east-2:1:repository/booking/x"; outcome.Refused != want {
		t.Errorf("the reason is %q, want %q", outcome.Refused, want)
	}
	r, f = booking(t, nil)
	if outcome, err := r.TryCreate(t.Context()); err != nil || !outcome.Allowed() || !slices.Equal(f.calls, []string{"CreateRepository booking/verify-made-ab12cd34", "DeleteRepository booking/verify-made-ab12cd34"}) {
		t.Errorf("allowed: %+v, %v, %v", outcome, err, f.calls)
	}
	r, _ = booking(t, map[string]error{"DeleteRepository": denied})
	if _, err := r.TryCreate(t.Context()); err == nil || !strings.Contains(err.Error(), "repository booking/verify-made-ab12cd34: it was made and is still there") {
		t.Errorf("left behind: %v", err)
	}
	r, _ = booking(t, map[string]error{"CreateRepository": errBroken})
	if _, err := r.TryCreate(t.Context()); !errors.Is(err, errBroken) {
		t.Errorf("failed: %v", err)
	}
}

// The three calls that must be refused name a repository that isn't there,
// so that a role which is allowed changes nothing. Being told it isn't
// there is being allowed.
func TestCallsOnARepositoryThatIsNotThere(t *testing.T) {
	for call, try := range map[string]func(Registry) func(context.Context) (workload.Outcome, error){
		"SetRepositoryPolicy": func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TrySetPolicy },
		"DeleteRepository":    func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TryDeleteRepository },
		"BatchDeleteImage":    func(r Registry) func(context.Context) (workload.Outcome, error) { return r.TryDeleteImage },
	} {
		r, f := booking(t, map[string]error{call: denied})
		outcome, err := try(r)(t.Context())
		if err != nil || !outcome.RefusedOutright() || len(f.calls) != 1 || !strings.HasPrefix(f.calls[0], call+" booking/verify-absent-ab12cd34") {
			t.Errorf("%s refused: %+v, %v, %v", call, outcome, err, f.calls)
		}
		for name, answer := range map[string]error{"taken": nil, "looked for": missing} {
			r, _ = booking(t, map[string]error{call: answer})
			if outcome, err := try(r)(t.Context()); err != nil || !outcome.Allowed() || outcome.Noted == "" {
				t.Errorf("%s %s: %+v, %v", call, name, outcome, err)
			}
		}
		r, _ = booking(t, map[string]error{call: errBroken})
		if _, err := try(r)(t.Context()); !errors.Is(err, errBroken) {
			t.Errorf("%s failed: %v", call, err)
		}
	}
}

// Under another application's name every trial names that application's
// repositories, and none of the role's own.
func TestEveryTrialKeepsToTheNameItIsGiven(t *testing.T) {
	app, err := contract.NewApplication("unowned")
	if err != nil {
		t.Fatal(err)
	}
	f := &fake{fail: map[string]error{"PushAgain": taken}}
	r := Registry{App: app, ECR: f, Pusher: f, Tag: "run-7"}
	for _, try := range []func(context.Context) (workload.Outcome, error){r.TryPush, r.TryPushRelease, r.TryCreate, r.TrySetPolicy, r.TryDeleteRepository, r.TryDeleteImage} {
		_, _ = try(t.Context())
	}
	for _, call := range f.calls {
		if !strings.Contains(call, " unowned/") || strings.Contains(call, "booking") {
			t.Errorf("a call outside the name: %s", call)
		}
	}
	if len(f.calls) != 8 {
		t.Errorf("%d calls, want 8: %v", len(f.calls), f.calls)
	}
}
