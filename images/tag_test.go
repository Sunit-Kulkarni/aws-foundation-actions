package images

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// A tag that moved fails the trial, whatever the registry said: a second
// push that was taken, one that was turned away while the tag now names
// another image, and a tag that can't be read. An answer that only
// mentions that tags can't move proves nothing. The repository is removed
// all the same.
func TestATagThatMovedFailsTheTrial(t *testing.T) {
	r, f := booking(t, nil)
	if _, err := r.TryPush(t.Context()); err == nil || !strings.Contains(err.Error(), "the repository's tags can be overwritten") || f.calls[len(f.calls)-1] != "Remove "+fresh {
		t.Errorf("a second push that was taken: %v, after %v", err, f.calls)
	}
	named := &Answer{To: Tagging, Status: 404, Code: "NAME_UNKNOWN", Message: "The repository 'immutable/verify-push' does not exist"}
	for _, answer := range []*Answer{taken, named} {
		r, f := booking(t, map[string]error{"PushAgain": answer})
		f.moved = true
		if _, err := r.TryPush(t.Context()); err == nil || !strings.Contains(err.Error(), "the tag run-7 no longer names the first image") || f.calls[len(f.calls)-1] != "Remove "+fresh {
			t.Errorf("a tag that names another image, after %s: %v, after %v", answer.Code, err, f.calls)
		}
	}
	r, _ = booking(t, map[string]error{"PushAgain": taken, "Named": errBroken})
	if _, err := r.TryPush(t.Context()); !errors.Is(err, errBroken) || !strings.Contains(err.Error(), "read what the tag names") {
		t.Errorf("a tag that can't be read: %v", err)
	}
}

// A second push that never asked the registry to move the tag shows
// nothing about the tag, though the tag still names the first image: one
// that stopped before the request that tags, one that was throttled, one
// the registry failed at. Each fails the trial.
func TestASecondPushThatNeverAskedShowsNothing(t *testing.T) {
	for _, answer := range []*Answer{
		{To: "look for the layer", Status: 500, Code: "Internal Server Error"},
		{To: "upload the config", Status: 400, Code: "BLOB_UPLOAD_INVALID"},
		{To: Tagging, Status: 429, Code: "TOOMANYREQUESTS"},
		{To: Tagging, Status: 503, Code: "Service Unavailable"},
	} {
		r, f := booking(t, map[string]error{"PushAgain": answer})
		outcome, err := r.TryPush(t.Context())
		if err == nil || !errors.Is(err, answer) || strings.Contains(outcome.Noted, "turned away") || slices.Contains(f.calls, "Named "+fresh) {
			t.Errorf("%s answered %d: %+v, %v, after %v", answer.To, answer.Status, outcome, err, f.calls)
		}
	}
}
