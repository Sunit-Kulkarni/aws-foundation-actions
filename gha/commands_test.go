package gha

import (
	"errors"
	"strings"
	"testing"
)

func TestMaskHidesEachLine(t *testing.T) {
	r, out, _ := onGitHub(t)
	r.Mask("secret")
	r.Mask("first line\nsecond 100%\n\n")
	r.Mask("")
	want := "::add-mask::secret\n::add-mask::first line\n::add-mask::second 100%25\n"
	if out.String() != want {
		t.Errorf("printed %q, want %q", out, want)
	}
}

// An error's text comes from outside: from AWS, or from a name someone
// chose. It must stay one annotation.
func TestAnErrorCantStartAnotherWorkflowCommand(t *testing.T) {
	r, out, _ := onGitHub(t)
	code := r.Exit(errors.New("refused by " + id + "\n::set-env name=PATH::/tmp\r50% done"))
	want := "::error::refused by [account ID]%0A::set-env name=PATH::/tmp%0D50%25 done\n"
	if code != 1 || out.String() != want {
		t.Errorf("exit %d, printed %q, want 1 and %q", code, out, want)
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Errorf("the error is on more than one line: %q", out)
	}
}

func TestNoErrorExitsWithZeroAndSaysNothing(t *testing.T) {
	r, out, _ := onGitHub(t)
	if code := r.Exit(nil); code != 0 || out.Len() != 0 {
		t.Errorf("exit %d, printed %q", code, out)
	}
}
