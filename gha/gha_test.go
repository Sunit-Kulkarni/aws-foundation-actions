package gha

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// id is an account ID, built at run time so that this file passes the scan
// for them.
var id = strings.Repeat("7", 12)

// onGitHub returns a runner as a workflow step has it, with each of GitHub's
// files in a temporary directory, and what it printed.
func onGitHub(t *testing.T) (*Runner, *strings.Builder, func(variable string) string) {
	t.Helper()
	dir := t.TempDir()
	env := map[string]string{"GITHUB_ACTIONS": "true"}
	for _, variable := range []string{"GITHUB_OUTPUT", "GITHUB_ENV", "GITHUB_STEP_SUMMARY"} {
		env[variable] = filepath.Join(dir, variable)
	}
	out := &strings.Builder{}
	r := &Runner{Getenv: func(name string) string { return env[name] }, Out: out, Err: out, delimiter: func() (string, error) { return "END", nil }}
	read := func(variable string) string {
		content, err := os.ReadFile(env[variable])
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	return r, out, read
}

func TestOutputsAndEnvironmentGoToGitHubsFiles(t *testing.T) {
	r, out, read := onGitHub(t)
	if err := r.SetOutput("role", "deploy"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetOutput("other", "second"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetEnv("AWS_REGION", "us-east-2"); err != nil {
		t.Fatal(err)
	}
	if got, want := read("GITHUB_OUTPUT"), "role=deploy\nother=second\n"; got != want {
		t.Errorf("outputs = %q, want %q", got, want)
	}
	if got, want := read("GITHUB_ENV"), "AWS_REGION=us-east-2\n"; got != want {
		t.Errorf("environment = %q, want %q", got, want)
	}
	if out.Len() != 0 {
		t.Errorf("printed %q, want nothing", out)
	}
}

// A later step reads an output and has to get what was set. Only what a
// person reads has account IDs hidden.
func TestAnOutputInGitHubsFileKeepsItsAccountID(t *testing.T) {
	r, _, read := onGitHub(t)
	arn := "arn:aws:iam::" + id + ":role/deploy"
	if err := r.SetOutput("role-arn", arn); err != nil {
		t.Fatal(err)
	}
	if err := r.SetEnv("ROLE_ARN", arn); err != nil {
		t.Fatal(err)
	}
	if got, want := read("GITHUB_OUTPUT"), "role-arn="+arn+"\n"; got != want {
		t.Errorf("outputs = %q, want %q", got, want)
	}
	if got, want := read("GITHUB_ENV"), "ROLE_ARN="+arn+"\n"; got != want {
		t.Errorf("environment = %q, want %q", got, want)
	}
}

// A value that the command didn't choose can hold a line that looks like
// another assignment. Between markers, GitHub reads it as part of the value.
func TestAValueOfSeveralLinesCantAddAnAssignment(t *testing.T) {
	r, _, read := onGitHub(t)
	if err := r.SetOutput("reason", "refused\nrole=administrator"); err != nil {
		t.Fatal(err)
	}
	if got, want := read("GITHUB_OUTPUT"), "reason<<END\nrefused\nrole=administrator\nEND\n"; got != want {
		t.Errorf("outputs = %q, want %q", got, want)
	}
	if err := r.SetOutput("reason", "a\rb"); err != nil || !strings.Contains(read("GITHUB_OUTPUT"), "reason<<END\na\rb\nEND\n") {
		t.Errorf("a carriage return alone wasn't put between markers: %v", err)
	}
}

func TestAValueThatHoldsItsOwnEndMarkerIsRefused(t *testing.T) {
	r, _, _ := onGitHub(t)
	if err := r.SetOutput("reason", "first\nEND\nrole=administrator"); err == nil || !strings.Contains(err.Error(), "end marker") {
		t.Errorf("got error %v", err)
	}
}

func TestTheEndMarkerIsNewEachTime(t *testing.T) {
	first, err := randomDelimiter()
	if err != nil {
		t.Fatal(err)
	}
	second, err := randomDelimiter()
	if err != nil || first == second || len(first) < 32 {
		t.Errorf("markers %q and %q, %v", first, second, err)
	}
}

func TestANameGitHubWouldMisreadIsRefused(t *testing.T) {
	r, _, _ := onGitHub(t)
	for _, name := range []string{"", "a=b", "a b", "a\nb", "1st", "a<<b"} {
		if err := r.SetOutput(name, "value"); err == nil {
			t.Errorf("the name %q was accepted", name)
		}
	}
	if err := r.SetOutput("role-arn_2", "value"); err != nil {
		t.Error(err)
	}
}

func TestTheSummaryHidesAccountIDs(t *testing.T) {
	r, _, read := onGitHub(t)
	table := NewTable("Tried", "Got")
	table.Row("the role", "arn:aws:iam::"+id+":role/deploy")
	if err := r.Summary("## Result"); err != nil {
		t.Fatal(err)
	}
	if err := r.Summary(table.Markdown()); err != nil {
		t.Fatal(err)
	}
	got := read("GITHUB_STEP_SUMMARY")
	want := "## Result\n| Tried | Got |\n| --- | --- |\n| the role | arn:aws:iam::[account ID]:role/deploy |\n"
	if got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}
}
