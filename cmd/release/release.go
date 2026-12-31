package main

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
)

// hub is what a release asks of GitHub.
type hub interface {
	// tags lists the names of the repository's tags that start with v.
	tags(context.Context) ([]string, error)
	// head is the newest commit of main.
	head(context.Context) (string, error)
	// checks lists the checks of a commit.
	checks(ctx context.Context, commit string) ([]check, error)
	// publish makes the tag on the commit and the release with its notes,
	// and returns the release's address.
	publish(ctx context.Context, tag, commit, notes string) (string, error)
}

// check is one run of a check of a commit.
type check struct {
	name, status, conclusion string
	// run is the workflow run the check belongs to, if any.
	run string
	// id orders the runs of one check: a newer run has a higher one.
	id int64
}

// release checks everything a release requires and then makes it, or with
// DRY_RUN only says that it would.
func release(ctx context.Context, runner *gha.Runner, github hub, changelog string) error {
	v, err := parseVersion(runner.Getenv("VERSION"))
	if err != nil {
		return err
	}
	commit := runner.Getenv("GITHUB_SHA")
	if ref := runner.Getenv("GITHUB_REF"); ref != "refs/heads/main" || commit == "" {
		return fmt.Errorf("a release is made from main, and this run is on %q", ref)
	}
	notes, err := entry(changelog, v)
	if err != nil {
		return err
	}
	tags, err := github.tags(ctx)
	if err != nil {
		return fmt.Errorf("list the tags: %w", err)
	}
	for _, tag := range tags {
		// A tag that isn't a release's, such as one a person pushed, is
		// neither counted nor in the way.
		if existing, err := parseVersion(tag); err == nil && !v.above(existing) {
			return fmt.Errorf("%s is already released or below a release: %s exists, and a release is never made twice", v, existing)
		}
	}
	if err := isHead(ctx, github, commit); err != nil {
		return err
	}
	checks, err := github.checks(ctx, commit)
	if err != nil {
		return fmt.Errorf("read the commit's checks: %w", err)
	}
	if err := passed(checks, runner.Getenv("GITHUB_RUN_ID")); err != nil {
		return err
	}
	if runner.Getenv("DRY_RUN") == "true" {
		return runner.Summary(fmt.Sprintf("**%s would be released** from `%s`. Nothing was made: this was a dry run.\n\n%s", v, commit, notes))
	}
	// Looked at again, as late as can be: main may have moved while the
	// checks were read. Between this look and the release there is still a
	// moment; what is released is then a commit that was main's newest and
	// whose checks passed, which is all a release promises.
	if err := isHead(ctx, github, commit); err != nil {
		return err
	}
	address, err := github.publish(ctx, v.String(), commit, notes)
	if err != nil {
		return fmt.Errorf("make the release: %w", err)
	}
	if err := runner.SetOutput("sha", commit); err != nil {
		return err
	}
	return runner.Summary(fmt.Sprintf("**[%s](%s) is released** from `%s`.\n\nA caller pins it as `@%s # %s`.", v, address, commit, commit, v))
}

// isHead says whether the commit is still main's newest.
func isHead(ctx context.Context, github hub, commit string) error {
	head, err := github.head(ctx)
	if err != nil {
		return fmt.Errorf("read main's newest commit: %w", err)
	}
	if head != commit {
		return fmt.Errorf("main has moved since this run started: start the release again, on main's newest commit")
	}
	return nil
}

// passed says whether a commit's checks allow a release: there is at least
// one, and each has finished and passed.
//
// A check can have run more than once on a commit, and only its newest run
// counts, as GitHub counts a required check: an older run says nothing
// about the commit now. The release's own run is then left out, since it
// is still going. Together these mean that an earlier run of the release
// on the same commit, such as a dry run that failed, isn't in the way.
func passed(checks []check, ownRun string) error {
	newest := map[string]check{}
	for _, c := range checks {
		if seen, is := newest[c.name]; !is || c.id > seen.id {
			newest[c.name] = c
		}
	}
	var counted int
	var not []string
	for _, name := range slices.Sorted(maps.Keys(newest)) {
		c := newest[name]
		if ownRun != "" && c.run == ownRun {
			continue
		}
		counted++
		if c.status != "completed" {
			not = append(not, c.name+" hasn't finished")
		} else if c.conclusion != "success" && c.conclusion != "skipped" && c.conclusion != "neutral" {
			not = append(not, c.name+" ended as "+c.conclusion)
		}
	}
	switch {
	case counted == 0:
		return fmt.Errorf("the commit has no checks: a release is made only from a commit whose checks passed")
	case len(not) > 0:
		return fmt.Errorf("the commit's checks haven't all passed: %s", strings.Join(not, "; "))
	}
	return nil
}
