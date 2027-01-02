# go-checks

A reusable workflow: the checks a Go repository runs on a pull request.

**Status:** in use by this repository.

```yaml
jobs:
  checks:
    uses: <owner>/aws-foundation-actions/.github/workflows/go-checks.yml@b4c1a86d1947fb6ac1f3534cbb9fb5003ab19935 # v0.4.1
    with:
      runner: ubuntu-26.04-arm
```

## What it runs

| Job | Runs |
| --- | --- |
| Build and test | `go build`, `go vet`, `go test`, the caller's scan for account IDs and email addresses, `actionlint`, `govulncheck` |
| Lint | `golangci-lint` |

## Inputs

| Input | Default | Meaning |
| --- | --- | --- |
| `runner` | `ubuntu-26.04-arm` | The runner for both jobs |
| `goflags` | Empty | `GOFLAGS` for the build and the tests, such as `-trimpath` to share a cache with another job |
| `cache-dependency-path` | `go.sum` | The files whose change makes a new Go cache |
| `scan` | `go run ./internal/repocheck` | The caller's own command that fails on an account ID or an email address. Empty skips it |
| `actionlint-version` | `v1.7.12` | Empty skips the linter for workflows |
| `golangci-lint-version` | `v2.16.0` | |
| `govulncheck-version` | `v1.11.0` | |

The scan is the caller's own command: this repository's isn't offered to callers yet.

## Caches

Each job has a Go cache of its own. A cache is saved once for a key and never replaced, so two jobs that shared a key would leave one of them restoring the other's smaller cache. The lint job's key also comes from `.golangci.yml`.
