package images

import (
	"context"
	"errors"
	"fmt"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// another is the note of the second image that TryPush pushes: the same
// every run, so that it is uploaded once.
const another = " Another image, for a tag that is taken."

// TryPush pushes a small image to a repository of the application's, which
// the push creates if it isn't there. It then pushes another image under
// the same tag, which the registry must turn away: a tag that exists can't
// be moved.
//
// Whether the tag was kept is read from the registry and not from how it
// worded its answer: after the second push, the tag must still name the
// first image. A registry that takes the second push, or a tag that names
// anything else, is a failure, not an answer.
func (r Registry) TryPush(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.App.Repository(Pushed)
	if err != nil {
		return workload.Outcome{}, err
	}
	outcome, first := workload.Outcome{Thing: "repository " + repository}, small("")
	sent, err := r.Pusher.Push(ctx, repository, r.Tag, first)
	if err := settle(&outcome, "push an image", sent, err); err != nil || !outcome.Allowed() {
		return outcome, err
	}
	const again = "push a second image under the same tag"
	sent, err = r.Pusher.Push(ctx, repository, r.Tag, small(another))
	var answered *Answer
	if err == nil || refused(err) || !errors.As(err, &answered) {
		if err == nil {
			err = errors.New("the registry took it: the repository's tags can be overwritten")
		}
		return outcome, settle(&outcome, again, sent, err)
	}
	named, err := r.Pusher.Named(ctx, repository, r.Tag)
	switch {
	case err != nil:
		return outcome, fmt.Errorf("%s: read what the tag names after a second push: %w", outcome.Thing, err)
	case named != first.digest():
		return outcome, fmt.Errorf("%s: after a second push the tag %s no longer names the first image", outcome.Thing, r.Tag)
	}
	outcome.Noted = "a second image under the same tag was turned away with " + workload.Reason(answered) +
		", and the tag still names the first; the repository and the image stay, which the role can't delete"
	return outcome, nil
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
