package gha

import (
	"regexp"
)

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
