package gha

import (
	"strings"
	"testing"
)

// A summary is shown only on the run's page and GitHub's API doesn't give
// it, so on GitHub it is written to the log as well. Each line there
// starts with a mark: a summary can hold text the command didn't choose,
// and a line of it mustn't start as a workflow command would.
func TestTheSummaryAlsoGoesToTheLog(t *testing.T) {
	r, out, read := onGitHub(t)
	summary := "### What was tried\n\n| A rule | refused |\n::error::made up by what AWS said\n  ::add-mask::x\nan ID: " + id
	if err := r.Summary(summary); err != nil {
		t.Fatal(err)
	}
	if got := read("GITHUB_STEP_SUMMARY"); !strings.Contains(got, "### What was tried\n\n| A rule | refused |\n") || strings.Contains(got, id) {
		t.Errorf("the summary's file holds %q", got)
	}
	want := "> ### What was tried\n> \n> | A rule | refused |\n> ::error::made up by what AWS said\n>   ::add-mask::x\n> an ID: [account ID]\n"
	if out.String() != want {
		t.Errorf("the log holds\n%q\nwant\n%q", out.String(), want)
	}
	for line := range strings.Lines(out.String()) {
		if strings.HasPrefix(strings.TrimSpace(line), "::") {
			t.Errorf("a line of the log starts a workflow command: %q", line)
		}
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
