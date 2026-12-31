// Command repocheck fails if a file tracked by git contains an AWS account ID
// or an email address. Run it from the repository root.
//
// It is a command rather than a test because Go's test cache would not notice a
// newly added file.
package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

var (
	digits     = regexp.MustCompile(`\d+(?:-\d+)*`)
	commitHash = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
	email      = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
)

// placeholderID is the account ID used in AWS documentation.
const placeholderID = "123456789012"

// finding is one match, without the matched text so that CI logs don't leak it.
type finding struct {
	line int
	kind string
}

func main() {
	count, err := checkTracked()
	if err != nil {
		fmt.Fprintln(os.Stderr, "repocheck:", err)
		os.Exit(2)
	}
	if count > 0 {
		fmt.Fprintf(os.Stderr, "repocheck: %d found; keep them in a secret or a variable of the calling repository\n", count)
		os.Exit(1)
	}
}

// checkTracked prints and counts the findings in tracked files. It skips files
// that are deleted but not yet committed.
func checkTracked() (int, error) {
	out, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		return 0, fmt.Errorf("list tracked files: %w", err)
	}
	names := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	if len(names) == 0 {
		return 0, errors.New("no tracked files; run from the repository root")
	}

	count := 0
	for _, name := range names {
		content, err := os.ReadFile(name) //nolint:gosec // The names come from git.
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return count, err
		}
		for _, f := range check(content) {
			fmt.Printf("%s:%d: %s\n", name, f.line, f.kind)
			count++
		}
	}
	return count, nil
}

// check returns the email addresses in content and the lines with an account ID.
func check(content []byte) []finding {
	var found []finding
	for i, line := range bytes.Split(content, []byte("\n")) {
		if slices.ContainsFunc(accountIDs(string(line)), func(id string) bool { return id != placeholderID }) {
			found = append(found, finding{i + 1, "AWS account ID"})
		}
		for _, m := range email.FindAllString(string(line), -1) {
			if !allowedEmail(m) {
				found = append(found, finding{i + 1, "email address"})
			}
		}
	}
	return found
}

// accountIDs returns the account IDs in line, without dashes. It accepts the
// console's 1234-5678-9012 form and IDs inside longer names, and ignores commit
// hashes, which can contain 12 digits in a row by chance.
func accountIDs(line string) []string {
	line = commitHash.ReplaceAllString(line, "")

	var ids []string
	for _, m := range digits.FindAllString(line, -1) {
		parts := strings.Split(m, "-")
		for i, part := range parts {
			if len(part) == 12 {
				ids = append(ids, part)
			}
			if i >= 2 && len(parts[i-2]) == 4 && len(parts[i-1]) == 4 && len(part) == 4 {
				ids = append(ids, strings.Join(parts[i-2:i+1], ""))
			}
		}
	}
	return ids
}

// allowedEmail accepts the reserved example domain and GitHub's SSH address.
func allowedEmail(address string) bool {
	return strings.HasSuffix(address, "@example.com") || address == "git@github.com"
}
