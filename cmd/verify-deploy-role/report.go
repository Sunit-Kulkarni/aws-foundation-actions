package main

import (
	"fmt"
	"strings"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
)

// report writes the results as a table for the job's summary, and returns
// an error that names every row that came out other than expected.
func report(title string, results []result) (markdown string, failed error) {
	table := gha.NewTable("Tried", "Expected", "AWS answered", "")
	var wrong []string
	for _, r := range results {
		mark := "as expected"
		switch {
		case !r.passed():
			mark = "**not as expected**"
			wrong = append(wrong, r.label)
		case r.expect == toLearn:
			mark = "learned"
		}
		table.Row(r.label, string(r.expect), r.answer(), mark)
	}
	markdown = "### " + title + "\n\n" + table.Markdown()
	if len(wrong) > 0 {
		failed = fmt.Errorf("%s: not as expected: %s", strings.ToLower(title), strings.Join(wrong, "; "))
	}
	return markdown, failed
}
