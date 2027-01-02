package workload

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// description is what a trial says of a thing that takes a description. It
// keeps to the characters Amazon EC2 allows in a security group's, the
// narrowest rule of the services here: letters, digits, spaces and
// ._-:/()#,@[]+=&;{}!$*, so no apostrophe and no quotation mark.
const description = "A trial of what a deploy role may do. Safe to delete."

// Outcome is AWS's answer to one trial.
type Outcome struct {
	// Thing is what was tried, such as "log group /booking/try".
	Thing string
	// Refused is the step AWS refused and its reason in AWS's words. It is
	// empty when every step was allowed.
	Refused string
	// Made is what AWS let the trial make before it was through: the steps
	// that left something to remove. A trial refused at its second step
	// was still allowed its first, and a caller that expects a refusal has
	// to know that.
	Made []string
	// Noted is something a trial that was allowed learned on the way, for
	// a person to read. Most trials note nothing.
	Noted string
}

// RefusedOutright says whether AWS refused the trial before it made
// anything. That is what being refused another application's things means:
// a refusal that comes after something was made is not one.
func (o Outcome) RefusedOutright() bool { return o.Refused != "" && len(o.Made) == 0 }

// Allowed says whether AWS allowed every step of the trial.
func (o Outcome) Allowed() bool { return o.Refused == "" }

// step is one call of a trial. undo takes back what do made, and is nil
// for a step that leaves nothing of its own behind.
type step struct {
	what string
	do   func(context.Context) error
	undo func(context.Context) error
}

// cleanup is how long a trial may take to remove what it made. The longest
// wait in it is for a deleted service to drain.
const cleanup = 5 * time.Minute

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
		err := steps[done].do(ctx)
		if err == nil && steps[done].undo != nil {
			outcome.Made = append(outcome.Made, steps[done].what)
		}
		if Refused(err) {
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
