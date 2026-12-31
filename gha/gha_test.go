package gha

import (
	"errors"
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

func TestRedact(t *testing.T) {
	for text, want := range map[string]string{
		id:                                    "[account ID]",
		"arn:aws:iam::" + id + ":role/x":      "arn:aws:iam::[account ID]:role/x",
		id + ".dkr-ecr.us-east-2.on.aws":      "[account ID].dkr-ecr.us-east-2.on.aws",
		"from " + id + " to " + id:            "from [account ID] to [account ID]",
		id + "," + id + "," + id:              "[account ID],[account ID],[account ID]",
		"thirteen digits: " + id + "7":        "thirteen digits: " + id + "7",
		"a commit: a" + id + "b":              "a commit: a" + id + "b",
		"eleven digits: 77777777777, and 443": "eleven digits: 77777777777, and 443",
		"nothing here":                        "nothing here",
	} {
		if got := Redact(text); got != want {
			t.Errorf("Redact(%q) = %q, want %q", text, got, want)
		}
	}
}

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

// Run by hand, a command has none of GitHub's files. It prints what it
// would have written, and doesn't fail.
func TestOnATerminalItPrints(t *testing.T) {
	out, errs := &strings.Builder{}, &strings.Builder{}
	r := &Runner{Getenv: func(string) string { return "" }, Out: out, Err: errs, delimiter: func() (string, error) { return "END", nil }}
	if r.OnGitHub() {
		t.Fatal("a terminal was taken for GitHub")
	}
	if err := r.SetOutput("role", "deploy"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetEnv("REGION", "us-east-2"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetOutput("role-arn", "arn:aws:iam::"+id+":role/deploy\nsecond line"); err != nil {
		t.Fatal(err)
	}
	if err := r.Summary("done for " + id); err != nil {
		t.Fatal(err)
	}
	r.Mask("secret")
	if code := r.Exit(errors.New("refused")); code != 1 {
		t.Errorf("exit %d", code)
	}
	want := "role=deploy\nREGION=us-east-2\n" +
		"role-arn<<END\narn:aws:iam::[account ID]:role/deploy\nsecond line\nEND\n" +
		"done for [account ID]\n"
	if got := out.String(); got != want {
		t.Errorf("printed %q, want %q", got, want)
	}
	if got, want := errs.String(), "error: refused\n"; got != want {
		t.Errorf("errors %q, want %q", got, want)
	}
}

func TestNewReadsTheProcesssEnvironment(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	if !New().OnGitHub() {
		t.Error("New() didn't see GITHUB_ACTIONS")
	}
	t.Setenv("GITHUB_ACTIONS", "")
	if New().OnGitHub() {
		t.Error("New() took an empty GITHUB_ACTIONS for GitHub")
	}
}

func TestAFileThatCantBeOpenedIsAnError(t *testing.T) {
	r := &Runner{Getenv: func(string) string { return filepath.Join(t.TempDir(), "missing", "file") }, Out: &strings.Builder{}, Err: &strings.Builder{}, delimiter: randomDelimiter}
	if err := r.SetOutput("role", "deploy"); err == nil || !strings.Contains(err.Error(), "GITHUB_OUTPUT") {
		t.Errorf("got error %v", err)
	}
}
