package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// github reaches GitHub's API for one repository.
type github struct {
	api, repository, token string
	client                 *http.Client
}

// call sends a request and decodes the answer into out, which may be nil.
func (g github) call(ctx context.Context, method, path string, body, out any) error {
	var sent io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, g.api+"/repos/"+g.repository+path, sent)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("Authorization", "Bearer "+g.token)
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	response, err := g.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		var said struct{ Message string }
		_ = json.Unmarshal(answer, &said)
		return fmt.Errorf("GitHub answered %s: %s", response.Status, said.Message)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(answer, out)
}

func (g github) tags(ctx context.Context) ([]string, error) {
	var refs []struct{ Ref string }
	// One page holds a hundred tags, which is more releases than a
	// repository that asks for this has. Past that, the newest would be
	// missed, so it is an error.
	if err := g.call(ctx, http.MethodGet, "/git/matching-refs/tags/v?per_page=100", nil, &refs); err != nil {
		return nil, err
	}
	if len(refs) == 100 {
		return nil, fmt.Errorf("the repository has a hundred tags or more, and only the first hundred were read")
	}
	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, strings.TrimPrefix(ref.Ref, "refs/tags/"))
	}
	return names, nil
}

func (g github) head(ctx context.Context) (string, error) {
	var commit struct{ SHA string }
	err := g.call(ctx, http.MethodGet, "/commits/main", nil, &commit)
	return commit.SHA, err
}

// run finds the workflow run in the address of a check's details.
var run = regexp.MustCompile(`/actions/runs/([0-9]+)`)

func (g github) checks(ctx context.Context, commit string) ([]check, error) {
	var got struct {
		Total  int `json:"total_count"`
		Checks []struct {
			ID                       int64
			Name, Status, Conclusion string
			Details                  string `json:"details_url"`
		} `json:"check_runs"`
	}
	if err := g.call(ctx, http.MethodGet, "/commits/"+commit+"/check-runs?per_page=100", nil, &got); err != nil {
		return nil, err
	}
	if got.Total > len(got.Checks) {
		return nil, fmt.Errorf("the commit has %d checks, and only %d were read", got.Total, len(got.Checks))
	}
	all := make([]check, 0, len(got.Checks))
	for _, c := range got.Checks {
		found := check{name: c.Name, status: c.Status, conclusion: c.Conclusion, id: c.ID}
		if in := run.FindStringSubmatch(c.Details); in != nil {
			found.run = in[1]
		}
		all = append(all, found)
	}
	return all, nil
}

func (g github) publish(ctx context.Context, tag, commit, notes string) (string, error) {
	var made struct {
		Address string `json:"html_url"`
	}
	err := g.call(ctx, http.MethodPost, "/releases", map[string]any{
		"tag_name": tag, "target_commitish": commit, "name": tag, "body": notes,
	}, &made)
	return made.Address, err
}
