package images

import (
	"context"
	"errors"
	"fmt"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/workload"
)

// another is the note of the second image that TryPush pushes.
const another = " Another image, for a tag that is taken."

// TryPush pushes a small image to a repository of the application's that
// isn't there, under a name drawn for the trial, so that the push has to
// make it. It then pushes another image under the same tag, which the
// registry must turn away: a tag that exists can't be moved. Last it
// deletes the repository, which a role that pushes may do for a repository
// named as the check's and for no other.
//
// That the tag was kept takes two facts, and neither is how the registry
// worded its answer. The registry must have turned away the request that
// tags, as wrong in itself: a second push that stopped earlier, or was
// throttled, never asked. And afterwards the tag must still name the first
// image, which is read from the registry. Anything else is a failure, not
// an answer.
func (r Registry) TryPush(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.marked(Check)
	if err != nil {
		return workload.Outcome{}, err
	}
	outcome := workload.Outcome{Thing: "repository " + repository}
	failed := r.pushTwice(ctx, repository, &outcome)
	if len(outcome.Made) == 0 {
		return outcome, failed
	}
	if err := r.remove(ctx, repository); err != nil {
		return outcome, errors.Join(failed, err)
	}
	if failed == nil && outcome.Allowed() {
		outcome.Noted += "; the repository was then deleted"
	}
	return outcome, failed
}

// pushTwice pushes the first image, and then the second under its tag.
func (r Registry) pushTwice(ctx context.Context, repository string, outcome *workload.Outcome) error {
	first := small("")
	sent, err := r.Pusher.Push(ctx, repository, r.Tag, first)
	if err := settle(outcome, "push an image", sent, err); err != nil || !outcome.Allowed() {
		return err
	}
	sent, err = r.Pusher.Push(ctx, repository, r.Tag, small(another))
	if !kept(err) {
		if err == nil {
			err = errors.New("the registry took it: the repository's tags can be overwritten")
		}
		return settle(outcome, "push a second image under the same tag", sent, err)
	}
	turned := workload.Reason(err)
	named, err := r.Pusher.Named(ctx, repository, r.Tag)
	switch {
	case err != nil:
		return fmt.Errorf("%s: read what the tag names after a second push: %w", outcome.Thing, err)
	case named != first.digest():
		return fmt.Errorf("%s: after a second push the tag %s no longer names the first image", outcome.Thing, r.Tag)
	}
	outcome.Noted = "the push made the repository; a second image under the same tag was turned away with " +
		turned + ", and the tag still names the first"
	return nil
}

// TryPushRelease pushes to a repository under the application's release
// name, which is for a role that promotes and never for the one that
// pushes. The role is denied everything there, deleting too. So if the
// push is allowed, the repository stays: it is always the same one, so
// that however often that happens, one is left.
func (r Registry) TryPushRelease(ctx context.Context) (workload.Outcome, error) {
	repository, err := r.App.ReleaseRepository(Release)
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

// settle adds what one push came to: every request of it that wrote, and
// the refusal if it ended in one. Any other failure is returned.
//
// What was written counts whatever the end was. A role that may upload an
// image's parts to a repository and is refused only its tag was allowed to
// write there, and an outcome that says so is no refusal outright. Every
// push goes through here, so no trial can leave that out.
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
