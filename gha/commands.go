package gha

import (
	"fmt"
	"strings"
)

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
