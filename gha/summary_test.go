package gha

import (
	"strings"
	"testing"
)

// A summary is shown only on the run's page and GitHub's API doesn't give
// it, so on GitHub it is written to the log as well. A summary can hold
// text the command didn't choose, and the runner reads workflow commands
// out of a step's lines, wherever in a line they stand. So the summary is
// printed between the runner's own stop and start: nothing in it is read
// as a command.
func TestTheSummaryAlsoGoesToTheLogWithCommandsStopped(t *testing.T) {
	r, out, read := onGitHub(t)
	summary := "### What was tried\n\n| A rule | refused |\n::error::made up by what AWS said\ntext, then ##[add-mask]x\nan ID: " + id
	if err := r.Summary(summary); err != nil {
		t.Fatal(err)
	}
	if got := read("GITHUB_STEP_SUMMARY"); !strings.Contains(got, "### What was tried\n\n| A rule | refused |\n") || strings.Contains(got, id) {
		t.Errorf("the summary's file holds %q", got)
	}
	want := "::stop-commands::END\n### What was tried\n\n| A rule | refused |\n::error::made up by what AWS said\ntext, then ##[add-mask]x\nan ID: [account ID]\n::END::\n"
	if out.String() != want {
		t.Errorf("the log holds\n%q\nwant\n%q", out.String(), want)
	}
}

// The word that starts commands again is made for each summary, and a
// summary that holds it is refused: it could start them early.
func TestASummaryCantStartCommandsAgainItself(t *testing.T) {
	r, out, _ := onGitHub(t)
	if err := r.Summary("a line\n::END::\n::add-mask::x"); err == nil || out.Len() != 0 {
		t.Errorf("got error %v, and the log holds %q", err, out.String())
	}
	fresh := New()
	one, _ := fresh.delimiter()
	two, _ := fresh.delimiter()
	if one == two || len(one) < 20 {
		t.Errorf("the words were %q and %q", one, two)
	}
}

// On a terminal the summary is printed once, as it was.
func TestOnATerminalTheSummaryIsPrintedOnce(t *testing.T) {
	out := &strings.Builder{}
	r := &Runner{Getenv: func(string) string { return "" }, Out: out, Err: out}
	if err := r.Summary("### Tried"); err != nil || out.String() != "### Tried\n" {
		t.Errorf("printed %q, %v", out.String(), err)
	}
}
