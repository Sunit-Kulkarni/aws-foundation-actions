# aws-foundation-actions

Shared GitHub workflows, an action and Go packages for the pipelines of applications that deploy onto [aws-foundation](https://github.com/Sunit-Kulkarni/aws-foundation).

A caller's workflow is a few lines that name a workflow here by commit. The logic is in Go, with tests, and not in shell inside a workflow.

**Status:** [`v0.5.0`](CHANGELOG.md) is released. `go-checks` is in daily use. `verify-deploy-role` has run against AWS, without its task checks. `verify-push-role` is written, not released and not yet run against AWS.

## What is here

| Use | To | Read |
| --- | --- | --- |
| `go-checks` workflow | Build, test, lint and scan a Go repository on a pull request | [docs/go-checks.md](docs/go-checks.md) |
| `verify-deploy-role` workflow | Check that an application's deploy role is allowed its own things and refused another's | [docs/verify-deploy-role.md](docs/verify-deploy-role.md) |
| `verify-push-role` workflow | Check that the role an application pushes images with can push, and is refused everything else | [docs/verify-push-role.md](docs/verify-push-role.md) |
| Go packages | Write a pipeline's command: the foundation's names, the runner's outputs, trials of a role | [docs/packages.md](docs/packages.md) |

It never holds an AWS account ID, an email address, or the name of an application or an organization. A check fails a pull request that adds an account ID or an email address.

## Quickstart

**To call a workflow,** name it by a release's full commit SHA, with the tag as a comment:

```yaml
jobs:
  checks:
    uses: <owner>/aws-foundation-actions/.github/workflows/go-checks.yml@eb0d7aff5526e5f600ab6631cd4fc8c49a77e787 # v0.5.0
    with:
      runner: ubuntu-26.04-arm
```

The caller passes the runner; nothing here names a runner's vendor.

**To work on it,** you need [Go](https://go.dev/dl/) 1.27.5+. No AWS account is needed.

```bash
go build ./...
go test ./...
```

## Layout

| Path | Contains |
| --- | --- |
| `.github/workflows` | The reusable workflows `go-checks`, `verify-deploy-role` and `verify-push-role`, and this repository's own CI |
| `actions/verify-deploy-role` | The action that runs one step of the check |
| `cmd/verify-deploy-role` | The command behind the action, for both roles |
| `contract` | The foundation's names, and readers of the parameters it publishes |
| `images` | Trials of what an application's push role may do in the registry |
| `gha` | What a command tells the runner: outputs, the summary, masking, errors |
| `signin` | The check of who a job is signed in to AWS as |
| `workload` | Trials of what an application's role may do |
| `internal/repocheck` | The check that no account ID or email address is committed |
| `examples` | A caller's workflow |
| `docs` | Documentation |

## Documentation

- [How it fits together](docs/architecture.md): from a caller's workflow down to a call to AWS
- [go-checks](docs/go-checks.md): the workflow's inputs and what it runs
- [verify-deploy-role](docs/verify-deploy-role.md): how to call it, what it checks, and its limits
- [verify-push-role](docs/verify-push-role.md): the same for the role that pushes images, and what it leaves
- [Packages](docs/packages.md): what each Go package is for
- [Pinning](docs/pinning.md): how to pin a version, and how Dependabot raises it
- [Versions](docs/versions.md): what a version promises
- [Releasing](docs/releasing.md): how a release is made
- [Changelog](CHANGELOG.md): what each release changed, and what hasn't run against AWS
- [Security](SECURITY.md): whose access the shared code runs with, and how to report a problem
- [Contributing](CONTRIBUTING.md): checks, where things go, and documentation style

## Licence

[Apache-2.0](LICENSE). See [NOTICE](NOTICE).
