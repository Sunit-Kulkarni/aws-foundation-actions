package workload

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Outcome is AWS's answer to one trial.
type Outcome struct {
	// Thing is what was tried, such as "log group /booking/try".
	Thing string
	// Refused is the step AWS refused and its reason in AWS's words. It is
	// empty when every step was allowed.
	Refused string
}

// Allowed says whether AWS allowed every step of the trial.
func (o Outcome) Allowed() bool { return o.Refused == "" }

// step is one call of a trial. undo takes back what do made, and is nil
// for a step that leaves nothing of its own behind.
type step struct {
	what string
	do   func(context.Context) error
	undo func(context.Context) error
}

// cleanup is how long a trial may take to remove what it made.
const cleanup = 2 * time.Minute

// try runs a trial's steps in order and then takes them back, last first.
//
// A step that AWS refuses ends the trial with that as its outcome. Any
// other failure is an error. Either way, what the earlier steps made is
// removed, also when the run was cancelled in the meantime: a trial leaves
// nothing behind. If something can't be removed, that is an error that
// names it, whatever the outcome.
func try(ctx context.Context, thing string, steps ...step) (Outcome, error) {
	outcome := Outcome{Thing: thing}
	var failed error
	done := 0
	for ; done < len(steps) && failed == nil; done++ {
		if err := steps[done].do(ctx); Refused(err) {
			outcome.Refused = steps[done].what + ": " + Reason(err)
			break
		} else if err != nil {
			failed = fmt.Errorf("%s: %s: %w", thing, steps[done].what, err)
			break
		}
	}
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanup)
	defer cancel()
	for i := done - 1; i >= 0; i-- {
		if steps[i].undo == nil {
			continue
		}
		if err := steps[i].undo(after); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: it was made and is still there; undoing %q failed: %w", thing, steps[i].what, err))
		}
	}
	return outcome, failed
}
