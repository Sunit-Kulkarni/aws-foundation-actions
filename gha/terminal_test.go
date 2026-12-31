package gha

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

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
