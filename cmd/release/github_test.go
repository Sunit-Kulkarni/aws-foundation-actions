package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// served is GitHub's API: what it answers for each method and path, and
// what it was asked.
type served struct {
	answers map[string]string
	status  int
	asked   []string
	headers http.Header
	body    string
}

func hubAt(t *testing.T, s *served) github {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.asked = append(s.asked, r.Method+" "+r.URL.RequestURI())
		s.headers = r.Header
		sent, _ := io.ReadAll(r.Body)
		s.body = string(sent)
		if s.status != 0 {
			w.WriteHeader(s.status)
		}
		_, _ = io.WriteString(w, s.answers[r.Method+" "+r.URL.Path])
	}))
	t.Cleanup(server.Close)
	return github{api: server.URL, repository: "owner/repo", token: "the-token", client: server.Client()}
}

func TestWhatIsAskedOfGitHub(t *testing.T) {
	s := &served{answers: map[string]string{
		"GET /repos/owner/repo/git/matching-refs/tags/v": `[{"ref":"refs/tags/v0.1.0"},{"ref":"refs/tags/v0.2.0"}]`,
		"GET /repos/owner/repo/commits/main":             `{"sha":"` + commit + `"}`,
		"GET /repos/owner/repo/commits/" + commit + "/check-runs": `{"total_count":2,"check_runs":[
			{"id":77,"name":"Lint","status":"completed","conclusion":"success","details_url":"https://github.example/o/r/actions/runs/11/job/5"},
			{"name":"Other","status":"queued","conclusion":null,"details_url":"https://elsewhere.example/1"}]}`,
		"POST /repos/owner/repo/releases": `{"html_url":"https://github.example/o/r/releases/tag/v0.3.0"}`,
	}}
	hub := hubAt(t, s)
	if tags, err := hub.tags(t.Context()); err != nil || strings.Join(tags, " ") != "v0.1.0 v0.2.0" {
		t.Errorf("tags = %v, %v", tags, err)
	}
	if head, err := hub.head(t.Context()); err != nil || head != commit {
		t.Errorf("head = %q, %v", head, err)
	}
	checks, err := hub.checks(t.Context(), commit)
	if err != nil || len(checks) != 2 || checks[0] != (check{"Lint", "completed", "success", "11", 77}) || checks[1] != (check{"Other", "queued", "", "", 0}) {
		t.Errorf("checks = %+v, %v", checks, err)
	}
	address, err := hub.publish(t.Context(), "v0.3.0", commit, "The notes.")
	if err != nil || address != "https://github.example/o/r/releases/tag/v0.3.0" {
		t.Errorf("publish = %q, %v", address, err)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(s.body), &sent); err != nil || sent["tag_name"] != "v0.3.0" || sent["target_commitish"] != commit || sent["name"] != "v0.3.0" || sent["body"] != "The notes." || len(sent) != 4 {
		t.Errorf("sent %q", s.body)
	}
	if s.headers.Get("Authorization") != "Bearer the-token" || s.headers.Get("X-GitHub-Api-Version") == "" {
		t.Errorf("headers %v", s.headers)
	}
	want := []string{
		"GET /repos/owner/repo/git/matching-refs/tags/v?per_page=100", "GET /repos/owner/repo/commits/main",
		"GET /repos/owner/repo/commits/" + commit + "/check-runs?per_page=100", "POST /repos/owner/repo/releases",
	}
	if strings.Join(s.asked, "|") != strings.Join(want, "|") {
		t.Errorf("asked %v", s.asked)
	}
}

// Reading only part of a list would let a release through that the rest
// would have refused, so a list that doesn't fit one page is an error.
func TestAListThatDoesntFitOnePageIsAnError(t *testing.T) {
	refs := "[" + strings.TrimSuffix(strings.Repeat(`{"ref":"refs/tags/v0.0.1"},`, 100), ",") + "]"
	hub := hubAt(t, &served{answers: map[string]string{
		"GET /repos/owner/repo/git/matching-refs/tags/v":          refs,
		"GET /repos/owner/repo/commits/" + commit + "/check-runs": `{"total_count":101,"check_runs":[{"name":"Lint"}]}`,
	}})
	if _, err := hub.tags(t.Context()); err == nil || !strings.Contains(err.Error(), "a hundred tags or more") {
		t.Errorf("tags: %v", err)
	}
	if _, err := hub.checks(t.Context(), commit); err == nil || !strings.Contains(err.Error(), "101 checks, and only 1 were read") {
		t.Errorf("checks: %v", err)
	}
}

func TestAnAnswerThatIsAnErrorSaysWhatGitHubSaid(t *testing.T) {
	hub := hubAt(t, &served{status: 422, answers: map[string]string{"POST /repos/owner/repo/releases": `{"message":"Validation Failed"}`}})
	if _, err := hub.publish(t.Context(), "v0.3.0", commit, "notes"); err == nil || !strings.Contains(err.Error(), "422") || !strings.Contains(err.Error(), "Validation Failed") {
		t.Errorf("publish: %v", err)
	}
	hub = hubAt(t, &served{answers: map[string]string{"GET /repos/owner/repo/commits/main": `not json`}})
	if _, err := hub.head(t.Context()); err == nil {
		t.Error("an answer that isn't JSON was taken")
	}
	hub.api = "http://127.0.0.1:1"
	if _, err := hub.head(t.Context()); err == nil {
		t.Error("no answer at all was taken")
	}
}
