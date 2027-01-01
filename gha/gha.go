// Package gha is how a command talks to the GitHub Actions runner it runs
// on: it sets a step's outputs and the job's environment, writes the job's
// summary, hides values in the log, and reports an error as an annotation.
//
// GitHub reads these from files it names in the environment, and from lines
// a step prints. A value that a command didn't choose, such as an error
// from AWS, must not be able to add an output or start a workflow command
// of its own, so every value is written in the form that can't.
//
// Outside GitHub, where those files aren't named, the same calls print to
// the terminal, so that a command can be run by hand.
package gha

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// Runner is the runner a command runs on, or a terminal.
type Runner struct {
	// Getenv reads the environment, where GitHub names its files.
	Getenv func(string) string
	// Out is where a step's own lines go: GitHub reads workflow commands
	// from them. Err is for what only a person reads.
	Out, Err io.Writer
	// delimiter makes the marker that ends a value of several lines.
	delimiter func() (string, error)
}

// New returns the runner that the process runs on.
func New() *Runner {
	return &Runner{Getenv: os.Getenv, Out: os.Stdout, Err: os.Stderr, delimiter: randomDelimiter}
}

func randomDelimiter() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "gha_" + hex.EncodeToString(b), nil
}

// OnGitHub says whether the command runs in a workflow.
func (r *Runner) OnGitHub() bool { return r.Getenv("GITHUB_ACTIONS") == "true" }

// SetOutput sets an output of the step, for later steps to read.
func (r *Runner) SetOutput(name, value string) error {
	return r.assign("GITHUB_OUTPUT", name, value)
}

// SetEnv sets a variable for the steps that follow in the job.
func (r *Runner) SetEnv(name, value string) error {
	return r.assign("GITHUB_ENV", name, value)
}

var assignable = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// assign appends one name and value to the file that the variable names.
// A value of one line is written as name=value. Any other is written
// between a marker that the value can't hold, which is the only form in
// which a line of the value can't be read as another assignment.
func (r *Runner) assign(variable, name, value string) error {
	if !assignable.MatchString(name) {
		return fmt.Errorf("%s: %q is not a name GitHub takes", variable, name)
	}
	entry := name + "=" + value + "\n"
	if strings.ContainsAny(value, "\r\n") {
		marker, err := r.delimiter()
		if err != nil {
			return err
		}
		if strings.Contains(value, marker) {
			return fmt.Errorf("%s: the value of %s holds its own end marker", variable, name)
		}
		entry = name + "<<" + marker + "\n" + value + "\n" + marker + "\n"
	}
	return r.appendTo(variable, entry)
}

// appendTo adds text to the file that the variable names. With no such
// variable it prints the text, as on a terminal, with account IDs hidden:
// what is printed is for a person, and may be kept in a log. What goes to
// GitHub's file is left whole, because a later step reads it.
func (r *Runner) appendTo(variable, text string) error {
	path := r.Getenv(variable)
	if path == "" {
		_, err := io.WriteString(r.Out, Redact(text))
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600) //nolint:gosec // GitHub names the file.
	if err != nil {
		return fmt.Errorf("%s: %w", variable, err)
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
}

// Summary adds Markdown to the job's summary, with AWS account IDs hidden.
//
// On GitHub it also writes the same text to the job's log. A summary is
// shown only on the run's page, to someone signed in, and GitHub's API
// doesn't give it: the log is how a script, or a reader of the log, sees
// what a run found.
//
// A summary can hold text the command didn't choose, such as what AWS
// said, and the runner reads workflow commands out of a step's lines. So
// the runner is told to stop reading commands while the summary is
// printed, and to start again after, with a word made for the occasion
// that the text can't hold.
func (r *Runner) Summary(markdown string) error {
	if !strings.HasSuffix(markdown, "\n") {
		markdown += "\n"
	}
	text := Redact(markdown)
	if r.Getenv("GITHUB_STEP_SUMMARY") != "" {
		if err := r.log(text); err != nil {
			return err
		}
	}
	return r.appendTo("GITHUB_STEP_SUMMARY", text)
}

// log prints text to the job's log with the runner's reading of workflow
// commands stopped for as long as it takes.
func (r *Runner) log(text string) error {
	resume, err := r.delimiter()
	if err != nil {
		return err
	}
	if strings.Contains(text, resume) {
		return errors.New("the summary holds the word that ends it in the log")
	}
	_, err = fmt.Fprintf(r.Out, "::stop-commands::%s\n%s::%s::\n", resume, text, resume)
	return err
}
