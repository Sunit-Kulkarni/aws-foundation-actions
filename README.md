# aws-foundation-actions

Shared GitHub actions and Go packages for the pipelines of applications that deploy onto [aws-foundation](https://github.com/Sunit-Kulkarni/aws-foundation).

An application's workflow calls an action from here, pinned by commit, and each of its steps is one line. The logic is in Go, with tests, and not in shell inside a workflow.

**Status:** being set up. There is one reusable workflow, [`go-checks`](#go-checks), and two packages, [`gha`](#gha) and [`contract`](#contract). There is no action and no release yet. The repository is private, and nothing outside it calls it.

## What it holds, and will

| Path | Holds |
| --- | --- |
| `contract/` | The foundation's names: parameter paths, the tag that says whose a resource is, role names, and the naming rules an application follows |
| `gha/` | What a command tells a GitHub Actions runner: step outputs, the job summary, masking, errors |
| `signin/` | Verifying who a job is signed in as |
| `workload/` | Making and removing an application's own resources, and running a task |
| `cmd/<name>/` | One Go command for each action |
| `actions/<name>/` | Composite actions, each a few lines that build a command and call it |
| `.github/workflows/<name>.yml` | Reusable workflows, and this repository's own CI |

Each is added by its own pull request. A path that doesn't exist yet isn't built yet: so far there are `gha/`, `contract/` and the workflows.

## Using it

Not yet. When there is a release, a caller will name an action or a workflow by the release's full commit SHA, with the tag as a comment:

```yaml
- uses: Sunit-Kulkarni/aws-foundation-actions/actions/<name>@<sha> # vX.Y.Z
```

A tag can be moved and a commit can't, and the shared code runs with the caller's own access to AWS. So read what changed before raising the SHA.

While the repository is private, GitHub lets only the owner's other private repositories call it.

## Runners

Nothing here names a runner's vendor.

| Part | Runs on |
| --- | --- |
| A reusable workflow | The runner the caller passes as the input `runner`. Without it, GitHub's own |
| A composite action | The runner of the caller's job |
| This repository's CI | Its variable `RUNNER`. Without it, GitHub's own |

## go-checks

The checks a Go repository runs on a pull request, as two jobs: build, vet, tests, a scan for AWS account IDs and email addresses, a linter for workflows and actions, and a vulnerability check; and `golangci-lint`.

```yaml
jobs:
  checks:
    uses: Sunit-Kulkarni/aws-foundation-actions/.github/workflows/go-checks.yml@<sha> # vX.Y.Z
    with:
      runner: ${{ vars.RUNNER || 'ubuntu-26.04-arm' }}
```

| Input | Default | Meaning |
| --- | --- | --- |
| `runner` | `ubuntu-26.04-arm` | The runner for both jobs |
| `goflags` | Empty | `GOFLAGS` for the build and the tests |
| `cache-dependency-path` | `go.sum` | The files whose change makes a new Go cache |
| `scan` | `go run ./internal/repocheck` | The caller's own command that fails on an account ID or an email address. Empty to skip it |
| `actionlint-version` | `v1.7.12` | Empty to skip the linter for workflows |
| `golangci-lint-version`, `govulncheck-version` | `v2.16.0`, `v1.11.0` | |

The scan is the caller's own command for now: this repository's isn't offered to callers yet.

## gha

How a command talks to the runner it runs on. Every value is written in the form that can't add an output or start a workflow command of its own, because a command passes on text it didn't choose, such as an error from AWS.

| Call | Does |
| --- | --- |
| `SetOutput`, `SetEnv` | Sets a step's output, or a variable for the steps that follow |
| `Summary` | Adds Markdown to the job's summary, with AWS account IDs hidden |
| `NewTable`, `Row`, `Markdown` | A table for the summary, a row at a time: what was tried, what was expected, what happened |
| `Mask` | Hides a value wherever the log would show it |
| `Exit` | Reports an error as an annotation, and returns the code to exit with |
| `Redact` | Hides AWS account IDs in a text |

Run outside GitHub, the same calls print to the terminal, with account IDs hidden, so a command can be tried by hand. What is written to GitHub's own files is left whole: a later step reads it.

```go
func main() {
	runner := gha.New()
	os.Exit(runner.Exit(run(runner)))
}
```

## contract

What the foundation promises an application, and what it asks of one. An application's pipeline is allowed what is its own by name or by tag and is refused anything else, so a deployment has to name things the foundation's way. This package is where the right name comes from. It holds names only and reaches nothing in AWS.

```go
app, err := contract.NewApplication("booking")
cluster := app.Cluster()                        // booking
family, err := app.TaskDefinition("edge")       // booking-edge
group, err := app.LogGroup("edge")              // /booking/edge
tags := app.Tags()                              // application = booking
role := app.Role(contract.ExecutionRole)        // aws-foundation-app-booking-execution
```

| What | Named |
| --- | --- |
| The ECS cluster | `<name>` |
| A task definition's family, a target group | `<name>-<part>`; a target group within 32 characters |
| A log group | `/<name>/<part>` |
| One of its own secrets, an image repository | `<name>/<part>` |
| A security group, a rule on the shared listener, a Cloud Map namespace | Tagged `application` = `<name>` when it is made |
| The roles the foundation makes | `aws-foundation-app-<name>-` and `deploy`, `execution`, `migrate-execution` or `task` |

A name is a lowercase letter, then lowercase letters, digits and single hyphens, 27 characters at most. A part is checked too, so that it can't make a name that reaches outside the application's own.

It also reads what the foundation publishes as SSM parameters, typed: `ReadNetwork`, `ReadFrontDoor`, `ReadCluster`, `ReadDatabase`, and an application's `Read` for its roles and its registry. The caller hands it something that fetches parameters by path. An account without a front door or a cluster, or one that doesn't list the application, answers `ErrAbsent`.

**These names are the foundation's.** They are also in `aws-foundation`, and until one package serves both, the two are kept in step by hand. One test lists every name as plain text, with the foundation's commit it was compared with.

## What it never holds

No AWS account ID, no email address, and no name of an application or of an organization. Everything a command needs comes from its inputs. A check fails a pull request that adds an account ID or an email address.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Licence

Not chosen yet. Until it is, all rights are reserved.
