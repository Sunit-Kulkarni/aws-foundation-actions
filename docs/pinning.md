# Pinning a version

A caller names what it uses from here **by the full commit SHA of a release, with the release's tag as a comment:** The examples show `v0.1.0`.

```yaml
jobs:
  checks:
    uses: <owner>/aws-foundation-actions/.github/workflows/go-checks.yml@3af41a4493bdb32360d329abe35d22fe2dde2527 # v0.1.0
```

The same goes for an action:

```yaml
- uses: <owner>/aws-foundation-actions/actions/verify-deploy-role@3af41a4493bdb32360d329abe35d22fe2dde2527 # v0.1.0
```

## Why a SHA and not a tag

A tag is a name that can be pointed at another commit. A commit's SHA can't. What runs from here runs with the caller's own access to AWS, so the caller should decide, each time, which code that is.

A published release of this repository can't have its tag moved: GitHub's immutable releases are on. Pin by SHA anyway. It costs nothing and doesn't depend on that setting staying on.

## Raising the pin

Dependabot reads the comment and raises both the SHA and the tag. In the caller's `.github/dependabot.yml`:

```yaml
version: 2
updates:
  - package-ecosystem: github-actions
    directory: /
    schedule:
      interval: weekly
```

Before merging a raise:

1. **Read the release's entry in [CHANGELOG.md](../CHANGELOG.md).** A change that can break a caller is under **Breaking**.
2. **Read what changed in the code** between the two commits, for a release that touches what you use. `https://github.com/<owner>/aws-foundation-actions/compare/<old sha>...<new sha>` shows it.
3. **Let the caller's own checks run** on the pull request.

While this repository is private, only the owner's other private repositories can call it, and Dependabot needs to be given access to it to see new releases.

## The Go packages

A Go program that imports a package from here pins it in its `go.mod`, as any module. `go get <module>@vX.Y.Z` raises it.
