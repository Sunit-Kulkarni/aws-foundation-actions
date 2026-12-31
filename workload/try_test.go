package workload

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// A trial that AWS allows makes its thing and removes it, and says so.
func TestAnAllowedTrialMakesItsThingAndRemovesIt(t *testing.T) {
	for name, tr := range trials {
		w, f := booking(t)
		outcome, err := tr.run(w, t.Context())
		if err != nil || !outcome.Allowed() || outcome.Thing != tr.thing {
			t.Errorf("%s: outcome %+v, %v", name, outcome, err)
		}
		if want := slices.Concat(tr.calls, tr.removed(len(tr.calls))); !slices.Equal(f.calls, want) {
			t.Errorf("%s: called %v, want %v", name, f.calls, want)
		}
	}
}

// Each of a trial's calls is refused in turn. The refusal is the trial's
// outcome and no error, it names the step and AWS's reason, nothing after
// it is tried, and what was made before it is removed.
func TestARefusedStepIsTheOutcomeAndNothingIsLeft(t *testing.T) {
	for name, tr := range trials {
		for i, refused := range tr.calls {
			if i > 0 && tr.calls[i-1] == refused {
				continue // the second look at one operation
			}
			w, f := booking(t)
			f.fail[refused] = code("AccessDeniedException")
			outcome, err := tr.run(w, t.Context())
			if refused == tr.leaves {
				// What was made can't be removed without this call: it may
				// still be there, and that is said.
				if err == nil || !strings.Contains(err.Error(), "still there") || outcome.Allowed() {
					t.Errorf("%s: %s refused: outcome %+v, %v", name, refused, outcome, err)
				}
				continue
			}
			if err != nil || outcome.Allowed() || !strings.Contains(outcome.Refused, "AccessDeniedException: as AWS says it") || outcome.Thing != tr.thing {
				t.Errorf("%s: %s refused: outcome %+v, %v", name, refused, outcome, err)
			}
			// It was refused outright only if nothing had been made: none
			// of the calls before this one has something to take back.
			nothingMade := len(tr.removed(i)) == 0
			if outcome.RefusedOutright() != nothingMade {
				t.Errorf("%s: %s refused: made %v, outright %v, with %v to take back", name, refused, outcome.Made, outcome.RefusedOutright(), tr.removed(i))
			}
			if want := slices.Concat(tr.calls[:i+1], tr.removed(i)); !slices.Equal(f.calls, want) {
				t.Errorf("%s: %s refused: called %v, want %v", name, refused, f.calls, want)
			}
		}
	}
}

// A failure that isn't a refusal is an error and not an outcome: it says
// nothing about what the role may do. What was made is still removed.
func TestAFailureThatIsNoRefusalIsAnError(t *testing.T) {
	for name, tr := range trials {
		// The first time the trial's last call goes out.
		last := slices.Index(tr.calls, tr.calls[len(tr.calls)-1])
		if tr.calls[last] == tr.leaves {
			continue // covered by its own tests
		}
		w, f := booking(t)
		f.fail[tr.calls[last]] = code("ThrottlingException")
		outcome, err := tr.run(w, t.Context())
		if err == nil || !outcome.Allowed() || !strings.Contains(err.Error(), tr.thing) {
			t.Errorf("%s: outcome %+v, %v", name, outcome, err)
		}
		if want := slices.Concat(tr.calls[:last+1], tr.removed(last)); !slices.Equal(f.calls, want) {
			t.Errorf("%s: called %v, want %v", name, f.calls, want)
		}
	}
}

// What can't be removed is an error that names it, also when the role was
// allowed everything else: a trial that leaves something behind hasn't
// passed.
func TestWhatCantBeRemovedIsAnError(t *testing.T) {
	for name, tr := range trials {
		for _, undo := range tr.undoes {
			w, f := booking(t)
			f.fail[undo] = code("AccessDeniedException")
			outcome, err := tr.run(w, t.Context())
			if err == nil || !strings.Contains(err.Error(), tr.thing+": it was made and is still there") || !outcome.Allowed() {
				t.Errorf("%s: %s refused: outcome %+v, %v", name, undo, outcome, err)
			}
			// The other things the trial made are still removed.
			for _, other := range tr.undoes {
				if !slices.Contains(f.calls, other) {
					t.Errorf("%s: %s refused: %s was never tried", name, undo, other)
				}
			}
		}
	}
}

// A run that is cancelled part-way still removes what it made: the calls
// that remove don't go out with the cancelled context.
func TestACancelledRunStillRemovesWhatItMade(t *testing.T) {
	for name, tr := range trials {
		if tr.calls[len(tr.calls)-1] == tr.leaves {
			continue // its wait is covered by its own test
		}
		w, f := booking(t)
		ctx, cancel := context.WithCancel(t.Context())
		// The run is cancelled as the trial's last call goes out.
		last := slices.Index(tr.calls, tr.calls[len(tr.calls)-1])
		f.on = map[string]func(){tr.calls[last]: cancel}
		f.fail[tr.calls[last]] = context.Canceled
		outcome, err := tr.run(w, ctx)
		if !errors.Is(err, context.Canceled) || !outcome.Allowed() {
			t.Errorf("%s: outcome %+v, %v", name, outcome, err)
		}
		if want := slices.Concat(tr.calls[:last+1], tr.removed(last)); !slices.Equal(f.calls, want) {
			t.Errorf("%s: called %v, want %v", name, f.calls, want)
		}
		if len(f.cancelled) != 0 {
			t.Errorf("%s: %v went out with the cancelled context", name, f.cancelled)
		}
	}
}
