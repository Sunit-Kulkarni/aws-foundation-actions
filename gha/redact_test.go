package gha

import (
	"testing"
)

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
