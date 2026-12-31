package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Sunit-Kulkarni/aws-foundation-actions/gha"
)

const commit = "0123456789abcdef0123456789abcdef01234567"

// fake is GitHub as a release sees it.
type fake struct {
	tagged    []string
	main      string
	checked   []check
	fail      map[string]error
	published []string
	// duringChecks runs while the checks are read: what happens meanwhile.
	duringChecks func()
}

func (f *fake) tags(context.Context) ([]string, error) { return f.tagged, f.fail["tags"] }
func (f *fake) head(context.Context) (string, error)   { return f.main, f.fail["head"] }
func (f *fake) checks(context.Context, string) ([]check, error) {
	if f.duringChecks != nil {
		f.duringChecks()
	}
	return f.checked, f.fail["checks"]
}
func (f *fake) publish(_ context.Context, tag, sha, notes string) (string, error) {
	if err := f.fail["publish"]; err != nil {
		return "", err
	}
	f.published = append(f.published, tag+" on "+sha+": "+notes)
	return "https://github.example/releases/" + tag, nil
}

const changes = "# Changelog\n\nNewest first.\n\n## v0.2.0\n\nSecond.\n\n### Added\n\n- A thing.\n\n## v0.1.0\n\nThe first release.\n\n## v0.0.9\n\n"

// ready is a repository in which v0.2.0 can be released: v0.1.0 is out,
// main's newest commit is the run's, and its checks passed.
func ready() (*fake, map[string]string) {
	return &fake{
		tagged: []string{"v0.1.0", "v-not-a-release", "v0.1"}, main: commit,
		checked: []check{
			{"Build and test", "completed", "success", "11", 1}, {"Lint", "completed", "success", "11", 2},
			{"Optional", "completed", "skipped", "11", 3}, {"Release", "in_progress", "", "22", 9},
		},
		fail: map[string]error{},
	}, map[string]string{
		"VERSION": "v0.2.0", "GITHUB_REF": "refs/heads/main", "GITHUB_SHA": commit, "GITHUB_RUN_ID": "22",
	}
}

func try(t *testing.T, f *fake, env map[string]string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	runner := &gha.Runner{Getenv: func(name string) string { return env[name] }, Out: &out, Err: &out}
	err := release(t.Context(), runner, f, changes)
	return out.String(), err
}

// A release is the tag on the run's commit with the changelog's entry as
// its notes. The release's own check, still going, isn't waited for.
func TestAReleaseIsMadeWithItsNotes(t *testing.T) {
	f, env := ready()
	out, err := try(t, f, env)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"v0.2.0 on " + commit + ": Second.\n\n### Added\n\n- A thing."}; len(f.published) != 1 || f.published[0] != want[0] {
		t.Errorf("published %q, want %q", f.published, want)
	}
	for _, line := range []string{"sha=" + commit, "**[v0.2.0](https://github.example/releases/v0.2.0) is released**", "`@" + commit + " # v0.2.0`"} {
		if !strings.Contains(out, line) {
			t.Errorf("printed %q, which lacks %q", out, line)
		}
	}
}

// An earlier run of the release on the same commit is a check of that
// commit too. One that failed, such as a dry run for a version that was
// mistyped, mustn't be in the way of the next: only the newest run of a
// check counts, and for the release that is the run itself.
func TestAnEarlierRunOfTheReleaseIsntInTheWay(t *testing.T) {
	f, env := ready()
	f.checked = append(f.checked,
		check{"Release", "completed", "failure", "20", 5}, check{"Release", "completed", "success", "19", 4},
		// A check that failed and passed when it was run again.
		check{"Flaky", "completed", "failure", "11", 6}, check{"Flaky", "completed", "success", "13", 8},
	)
	if _, err := try(t, f, env); err != nil || len(f.published) != 1 {
		t.Errorf("%v, published %v", err, f.published)
	}
}

func TestADryRunChecksEverythingAndMakesNothing(t *testing.T) {
	f, env := ready()
	env["DRY_RUN"] = "true"
	out, err := try(t, f, env)
	if err != nil || len(f.published) != 0 || !strings.Contains(out, "**v0.2.0 would be released**") || !strings.Contains(out, "- A thing.") {
		t.Errorf("%v, published %v, printed %q", err, f.published, out)
	}
	// A dry run fails where a release would.
	f.checked[0].conclusion = "failure"
	if _, err := try(t, f, env); err == nil {
		t.Error("a dry run passed on a commit whose checks failed")
	}
}

// Each of these refuses the release, and nothing is published.
func TestWhatAReleaseRequiresIsRefusedOtherwise(t *testing.T) {
	for name, test := range map[string]struct {
		change func(*fake, map[string]string)
		want   string
	}{
		"the same version again":    {func(f *fake, _ map[string]string) { f.tagged = append(f.tagged, "v0.2.0") }, "v0.2.0 is already released or below a release: v0.2.0 exists"},
		"a version below a release": {func(f *fake, _ map[string]string) { f.tagged = append(f.tagged, "v0.10.0") }, "below a release: v0.10.0 exists"},
		"no entry in the changelog": {func(_ *fake, env map[string]string) { env["VERSION"] = "v0.3.0" }, "CHANGELOG.md has no entry for v0.3.0"},
		"an empty entry":            {func(f *fake, env map[string]string) { env["VERSION"] = "v0.0.9"; f.tagged = nil }, "CHANGELOG.md's entry for v0.0.9 is empty"},
		"not a version":             {func(_ *fake, env map[string]string) { env["VERSION"] = "0.2.0" }, "is not a version"},
		"a branch that isn't main":  {func(_ *fake, env map[string]string) { env["GITHUB_REF"] = "refs/heads/fix" }, "a release is made from main"},
		"a tag as the ref":          {func(_ *fake, env map[string]string) { env["GITHUB_REF"] = "refs/tags/v0.1.0" }, "a release is made from main"},
		"main has moved":            {func(f *fake, _ map[string]string) { f.main = strings.Repeat("f", 40) }, "main has moved since this run started"},
		"main moves while the checks are read": {func(f *fake, _ map[string]string) {
			f.duringChecks = func() { f.main = strings.Repeat("f", 40) }
		}, "main has moved since this run started"},
		// A check that ran again counts by its newest run, whichever way.
		"a check passed and then failed on a newer run": {func(f *fake, _ map[string]string) {
			f.checked = append(f.checked, check{"Lint", "completed", "failure", "12", 7})
		}, "Lint ended as failure"},
		"a check failed":             {func(f *fake, _ map[string]string) { f.checked[1].conclusion = "failure" }, "haven't all passed: Lint ended as failure"},
		"a check was cancelled":      {func(f *fake, _ map[string]string) { f.checked[0].conclusion = "cancelled" }, "Build and test ended as cancelled"},
		"a check hasn't finished":    {func(f *fake, _ map[string]string) { f.checked[0] = check{"Build and test", "in_progress", "", "11", 1} }, "Build and test hasn't finished"},
		"no check but the release's": {func(f *fake, _ map[string]string) { f.checked = f.checked[3:] }, "the commit has no checks"},
		"no check at all":            {func(f *fake, _ map[string]string) { f.checked = nil }, "the commit has no checks"},
		"the tags can't be listed":   {func(f *fake, _ map[string]string) { f.fail["tags"] = errors.New("no network") }, "list the tags: no network"},
		"main can't be read":         {func(f *fake, _ map[string]string) { f.fail["head"] = errors.New("no network") }, "read main's newest commit"},
		"the checks can't be read":   {func(f *fake, _ map[string]string) { f.fail["checks"] = errors.New("no network") }, "read the commit's checks"},
		"GitHub refuses the release": {func(f *fake, _ map[string]string) { f.fail["publish"] = errors.New("422") }, "make the release: 422"},
	} {
		f, env := ready()
		test.change(f, env)
		out, err := try(t, f, env)
		if err == nil || !strings.Contains(err.Error(), test.want) || len(f.published) != 0 || strings.Contains(out, "released") {
			t.Errorf("%s: %v, published %v, printed %q", name, err, f.published, out)
		}
	}
}

func TestVersionsAreReadAndCompared(t *testing.T) {
	for _, bad := range []string{"", "v1", "v1.2", "1.2.3", "v1.2.3.4", "v01.2.3", "v1.2.3-rc1", "v1.2.x", " v1.2.3", "V1.2.3"} {
		if _, err := parseVersion(bad); err == nil {
			t.Errorf("%q was read as a version", bad)
		}
	}
	for _, order := range [][2]string{{"v0.1.0", "v0.0.9"}, {"v0.10.0", "v0.9.9"}, {"v1.0.0", "v0.99.99"}, {"v0.1.1", "v0.1.0"}} {
		higher, _ := parseVersion(order[0])
		lower, _ := parseVersion(order[1])
		if !higher.above(lower) || lower.above(higher) || higher.above(higher) || higher.String() != order[0] {
			t.Errorf("%s and %s are in the wrong order", order[0], order[1])
		}
	}
}

func TestTheChangelogsEntryIsOneVersionsAndNoMore(t *testing.T) {
	v, _ := parseVersion("v0.1.0")
	if got, err := entry(changes, v); err != nil || got != "The first release." {
		t.Errorf("entry = %q, %v", got, err)
	}
	// A heading that only starts like the version's isn't it.
	ten, _ := parseVersion("v0.1.1")
	if _, err := entry("## v0.1.10\n\nNot this.\n", ten); err == nil {
		t.Error("v0.1.10's entry was taken for v0.1.1's")
	}
}
