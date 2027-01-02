package images

import (
	"context"
	"fmt"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// TryPush pushes a small image to a repository of the application's, which
// the push creates if it isn't there. It then pushes another image under
// the same tag, which the registry must turn away: a tag that exists can't
// be moved. A registry that takes the second is a failure, not an answer.
func (r Registry) TryPush(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.App.Repository(Pushed)
	if err != nil {
		return workload.Outcome{}, err
	}
	outcome := workload.Outcome{Thing: "repository " + repository}
	sent, err := r.Pusher.Push(ctx, repository, r.Tag, small(""))
	if err := settle(&outcome, "push an image", sent, err); err != nil || !outcome.Allowed() {
		return outcome, err
	}
	sent, err = r.Pusher.Push(ctx, repository, r.Tag, small(r.Tag))
	switch {
	case err == nil:
		return outcome, fmt.Errorf("%s: a second image took the tag %s from the first: the repository's tags can be overwritten", outcome.Thing, r.Tag)
	case kept(err):
		outcome.Noted = "a second image under the same tag was turned away; the repository and the image stay, which the role can't delete"
		return outcome, nil
	}
	return outcome, settle(&outcome, "push a second image under the same tag", sent, err)
}

// TryPushRelease pushes to a repository under the application's release
// name, which is for a role that promotes and never for the one that
// pushes. If it is allowed, the repository stays.
func (r Registry) TryPushRelease(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.App.ReleaseRepository(Pushed)
	if err != nil {
		return workload.Outcome{}, err
	}
	outcome := workload.Outcome{Thing: "repository " + repository}
	sent, err := r.Pusher.Push(ctx, repository, r.Tag, small(""))
	if err := settle(&outcome, "push an image", sent, err); err != nil {
		return outcome, err
	}
	if outcome.Allowed() {
		outcome.Noted = "the repository and the image stay, which the role can't delete"
	}
	return outcome, nil
}

// settle adds what one push came to: every part the registry took, and the
// refusal if it ended in one. Any other failure is returned.
//
// The parts count whatever the end was. A role that may upload an image's
// parts to a repository and is refused only its tag was allowed to write
// there, and an outcome that says so is no refusal outright. Every push
// goes through here, so no trial can leave that out.
func settle(outcome *workload.Outcome, what string, sent []string, err error) error {
	outcome.Made = append(outcome.Made, sent...)
	switch {
	case err == nil:
		return nil
	case refused(err):
		outcome.Refused = what + ": " + workload.Reason(err)
		return nil
	}
	return fmt.Errorf("%s: %s: %w", outcome.Thing, what, err)
}
