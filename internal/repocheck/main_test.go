package main

import (
	"slices"
	"strings"
	"testing"
)

// TestCheck builds its IDs and addresses at run time so that this file passes
// the check it tests.
func TestCheck(t *testing.T) {
	id := strings.Repeat("7", 12)
	dashedID := strings.Join([]string{"7777", "7777", "7777"}, "-")
	address := "someone" + "@" + "mail.example.org"

	tests := []struct {
		name    string
		content string
		want    []finding
	}{
		{"clean", "nothing here\n", nil},
		{"account ID", "id: " + id, []finding{{1, "AWS account ID"}}},
		{"account ID in an ARN", "arn:aws:iam::" + id + ":role/x", []finding{{1, "AWS account ID"}}},
		{"dashed account ID", dashedID, []finding{{1, "AWS account ID"}}},
		{"dashed account ID after a number", "2026-" + dashedID, []finding{{1, "AWS account ID"}}},
		{"dashed account ID before a number", dashedID + "-01", []finding{{1, "AWS account ID"}}},
		{"dashed account ID after a placeholder", "1234-5678-9012 " + dashedID, []finding{{1, "AWS account ID"}}},
		{"account ID between underscores", "foundation_" + id + "_bootstrap", []finding{{1, "AWS account ID"}}},
		{"account ID after letters", "foundation" + id, []finding{{1, "AWS account ID"}}},
		{"account ID after a placeholder", "123456789012," + id, []finding{{1, "AWS account ID"}}},
		{"account ID after a dashed number", "2026-" + id, []finding{{1, "AWS account ID"}}},
		{"email before an underscore", "someone" + "@" + "example.org_x", []finding{{1, "email address"}}},
		{"email on the second line", "a\nto: " + address, []finding{{2, "email address"}}},
		{"both on one line", id + " " + address, []finding{{1, "AWS account ID"}, {1, "email address"}}},
		{"placeholders", "123456789012 1234-5678-9012 me@example.com git@github.com", nil},
		{"longer number", id + "7", nil},
		{"date and time", "2026-12-22 2026-12-22-1504", nil},
		{"commit hash", "a" + id + strings.Repeat("b", 27), nil},
		{"module and action versions", "x/vuln@v1.11.0 actions/checkout@3d3c42e5", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := check([]byte(tt.content)); !slices.Equal(got, tt.want) {
				t.Errorf("check() = %v, want %v", got, tt.want)
			}
		})
	}
}
