# Making a release

A release is a tag on a commit of `main`, with notes. It is made by the **Release** workflow, never by typing `git tag`.

## Steps

1. Add the version's entry to [CHANGELOG.md](../CHANGELOG.md), under the heading `## vX.Y.Z`, and merge it. [versions.md](versions.md) says which number rises.
2. Wait for the checks on `main` to pass.
3. Start **Release** from `main`, with the version. It runs as a dry run unless you turn that off: it checks everything and says what it would release.
4. Start it again with dry-run off.
5. Put the release's commit SHA where the docs and the example name one.

```bash
gh workflow run release.yml --ref main -f version=vX.Y.Z
gh workflow run release.yml --ref main -f version=vX.Y.Z -f dry-run=false
```

## What it refuses

| Refused | Why |
| --- | --- |
| A version that isn't above every released one | A release is never made twice, and never below another |
| A run that isn't on `main`, or `main` having moved since it started | The release is of `main`'s newest commit |
| A commit with a check that failed, hasn't finished, or with no checks | Only checked code is released. A check that ran more than once counts by its newest run, so an earlier dry run that failed isn't in the way |
| A version with no entry in the changelog, or an empty one | The entry is the release's notes |

## After a release

A release is never changed. GitHub's immutable releases are on for this repository, so a published release's tag can't be moved. A mistake in a release is fixed by the next one.
