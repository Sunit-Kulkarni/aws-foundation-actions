// Command release makes a release of this repository: a tag on a commit of
// main whose checks passed, with the version's entry in CHANGELOG.md as its
// notes. It is the one step of the workflow that a person starts by hand.
//
//	release
//
// It reads its inputs from the environment:
//
//	VERSION            the version to release, as vMAJOR.MINOR.PATCH
//	DRY_RUN            true to check everything and release nothing
//	GITHUB_TOKEN       a token that may read checks and write contents
//	GITHUB_REPOSITORY  the repository, as owner/name
//	GITHUB_REF         the ref the workflow runs on, which must be main
//	GITHUB_SHA         the commit the workflow runs on
//	GITHUB_RUN_ID      this run, whose own check isn't waited for
//	GITHUB_API_URL     GitHub's API; https://api.github.com if unset
//
// It refuses a version that isn't above every released one, a tag that
// exists, a commit that isn't main's newest or whose checks haven't all
// passed, and a version with no entry in the changelog. A release is never
// changed afterwards: a mistake in one is fixed by the next.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runner := gha.New()
	api := runner.Getenv("GITHUB_API_URL")
	if api == "" {
		api = "https://api.github.com"
	}
	hub := github{
		api: api, repository: runner.Getenv("GITHUB_REPOSITORY"), token: runner.Getenv("GITHUB_TOKEN"),
		client: &http.Client{Timeout: 30 * time.Second},
	}
	changelog, err := os.ReadFile("CHANGELOG.md")
	if err == nil {
		err = release(ctx, runner, hub, string(changelog))
	}
	os.Exit(runner.Exit(err))
}
