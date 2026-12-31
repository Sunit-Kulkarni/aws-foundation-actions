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
func (r *Runner) Summary(markdown string) error {
	if !strings.HasSuffix(markdown, "\n") {
		markdown += "\n"
	}
	return r.appendTo("GITHUB_STEP_SUMMARY", Redact(markdown))
}

// Mask tells the runner to hide a value wherever the log would show it. A
// value of several lines is hidden line by line, which is how the runner
// matches. It does nothing outside GitHub, where there is no log to hide in.
func (r *Runner) Mask(value string) {
	if !r.OnGitHub() {
		return
	}
	for _, line := range strings.FieldsFunc(value, func(c rune) bool { return c == '\r' || c == '\n' }) {
		if strings.TrimSpace(line) != "" {
			_, _ = fmt.Fprintln(r.Out, "::add-mask::"+escape(line))
		}
	}
}

// Exit reports err, if there is one, and returns the code to exit with. On
// GitHub the error is an annotation on the run; elsewhere it is a line on
// the terminal. Account IDs in it are hidden.
func (r *Runner) Exit(err error) int {
	if err == nil {
		return 0
	}
	message := Redact(err.Error())
	if r.OnGitHub() {
		_, _ = fmt.Fprintln(r.Out, "::error::"+escape(message))
	} else {
		_, _ = fmt.Fprintln(r.Err, "error: "+message)
	}
	return 1
}

// escape writes text so that the runner reads it as one command's data: a
// line break in it would otherwise end the command and could start another.
func escape(text string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(text)
}

var accountID = regexp.MustCompile(`(^|[^0-9A-Za-z])[0-9]{12}([^0-9A-Za-z]|$)`)

// Redact hides AWS account IDs: twelve digits with no letter or digit
// beside them, as in an ARN or a registry's address. Twelve digits inside a
// longer word, such as a commit hash, are left. Any other number of twelve
// digits is hidden too: hiding one too many is the safe mistake.
func Redact(text string) string {
	// Twice, because two IDs with one character between them share it.
	for range 2 {
		text = accountID.ReplaceAllString(text, "${1}[account ID]${2}")
	}
	return text
}
