package main

import (
	"fmt"
	"strings"
)

// entry returns what the changelog says of a version: the text below the
// heading "## <version>", up to the next heading of that level. A release
// has to have one, because it is the release's notes.
func entry(changelog string, v version) (string, error) {
	var lines []string
	found := false
	for line := range strings.SplitSeq(changelog, "\n") {
		if heading, is := strings.CutPrefix(line, "## "); is {
			if found {
				break
			}
			found = strings.TrimSpace(heading) == v.String()
			continue
		}
		if found {
			lines = append(lines, line)
		}
	}
	notes := strings.TrimSpace(strings.Join(lines, "\n"))
	switch {
	case !found:
		return "", fmt.Errorf("CHANGELOG.md has no entry for %s: add the heading \"## %s\" and what the release changes", v, v)
	case notes == "":
		return "", fmt.Errorf("CHANGELOG.md's entry for %s is empty", v)
	}
	return notes, nil
}
