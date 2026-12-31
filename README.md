# aws-foundation-actions

Shared GitHub actions and Go packages for the pipelines of applications that deploy onto [aws-foundation](https://github.com/Sunit-Kulkarni/aws-foundation).

An application's workflow calls an action from here, pinned by commit, and each of its steps is one line. The logic is in Go, with tests, and not in shell inside a workflow.

**Status:** before its first release. There are two reusable workflows, [`go-checks`](#go-checks) and [`verify-deploy-role`](#verify-deploy-role), one action, four packages: [`gha`](#gha), [`contract`](#contract), [`signin`](#signin) and [`workload`](#workload), and one command: [`verify-deploy-role`](#verify-deploy-role). There is no release yet. The repository is private, and nothing outside it calls it.

## What it holds, and will

| Path | Holds |
| --- | --- |
| `contract/` | The foundation's names: parameter paths, the tag that says whose a resource is, role names, and the naming rules an application follows |
| `gha/` | What a command tells a GitHub Actions runner: step outputs, the job summary, masking, errors |
| `signin/` | Verifying who a job is signed in as |
| `workload/` | Trying what an application's role may do: making one of each of its things and removing it |
| `cmd/<name>/` | One Go command for each action |
| `actions/<name>/` | Composite actions, each a few lines that build a command and call it |
| `.github/workflows/<name>.yml` | Reusable workflows, and this repository's own CI |

Each is added by its own pull request. A path that doesn't exist yet isn't built yet: so far there are `gha/`, `contract/`, `signin/`, `workload/`, `cmd/verify-deploy-role/` and the workflows.

## Using it

There is no release yet. When there is, a caller names an action or a workflow by the release's full commit SHA, with the tag as a comment:

```yaml
- uses: Sunit-Kulkarni/aws-foundation-actions/actions/<name>@<sha> # vX.Y.Z
```

A tag can be moved and a commit can't, and the shared code runs with the caller's own access to AWS. So read what changed before raising the SHA.

While the repository is private, GitHub lets only the owner's other private repositories call it.

- [docs/pinning.md](docs/pinning.md): how to pin, and how Dependabot raises a pin.
- [docs/versions.md](docs/versions.md): what a version promises, and what may change before `v1.0.0`.
- [CHANGELOG.md](CHANGELOG.md): what each release changed, and what hasn't run against AWS.
- [SECURITY.md](SECURITY.md): whose access the shared code runs with, and how to report a problem.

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

## verify-deploy-role

A command, in `cmd/verify-deploy-role`, that checks the role an application's pipeline deploys with: that it is allowed the application's own things and refused another application's. Each subcommand is one step of a workflow, after the job has signed in with `aws-actions/configure-aws-credentials`.

| Subcommand | Does |
| --- | --- |
| `sign-in` | Compares how the sign-in step ended with what was expected, allowed or refused. When the job was let in, checks that it is the role it asked for. Sets the output `signed-in` |
| `own` | Tries each of the application's own things with [`workload`](#workload). Each must be allowed |
| `refusals` | Tries the same things under another application's name. Each must be refused before anything is made: a refusal at a later step doesn't count |
| `tasks` | Runs two tasks with the role that starts a service's tasks. One is handed the password of the login a service uses: it must run and print how long the password is, which is all it prints. The other is handed the password of the login that owns the database: ECS must fail to start it because the secret can't be read, and for no other reason |

Its inputs are environment variables: `APPLICATION`, `DEPLOY_ROLE`, `ROLE_SESSION`, `EXPECT_SIGN_IN`, `SIGN_IN_OUTCOME` and `RULE_PRIORITY`, and for `tasks` also `DATABASE`, `IMAGE` and `ARCHITECTURE`. What it needs to know of the account, it reads from the parameters the foundation publishes.

- **Every row is tried, also after one that came out wrong,** and the job's summary gets a table of what was tried, what was expected and what AWS answered, with account IDs hidden. The run fails if any row differs.
- **One row is to learn:** whether the application's role can make a Cloud Map namespace with its tag. The foundation leaves out the permission that might be needed, and only AWS says whether it is. That row reports and never fails the run for its answer.
- **A trial that fails, as opposed to being refused, fails the run** whatever was expected: it says nothing about the role and may have left something behind.
- **An expected refusal of the sign-in can't be confirmed here.** The sign-in action fails the same way for a refusal as for anything else, such as a workflow without `id-token: write`. The summary says to read that step's log.
- **The trials of one application in one account must not overlap,** nor run beside its first deployment. The reusable workflow holds a concurrency group for that.

### The workflow and the action

`.github/workflows/verify-deploy-role.yml` is the whole check as one job, for an application's repository to call. [`examples/verify-deploy-role.yml`](examples/verify-deploy-role.yml) is a caller.

- **The caller passes the runner,** with GitHub's own as the default, and the application, the environment and the Region. The deploy role's ARN is a secret.
- **It signs in with `aws-actions/configure-aws-credentials`,** pinned by commit, and lets that step fail: the next step compares how it ended with what was expected. The steps after it run only if the job is signed in.
- **Every step that reaches AWS first checks that the job is the deploy role,** with this run's session. A runner can have AWS credentials of its own, and the sign-in action goes on without a role and reports success. Without that check a step could try things in someone else's account. With no role given, the sign-in is skipped and nothing reaches AWS.
- **It holds the concurrency group `foundation-<application>-<environment>`** and never cancels a run in progress. **An application's deployment must hold the same group,** because this check makes and deletes the application's ECS cluster.
- **The tasks run only if an image is given.**
- **It checks out this repository at the commit the caller named,** to use the action `actions/verify-deploy-role`, which runs one subcommand of the command. The workflow sets up Go for it, once, because only there is it known where this repository was checked out. A caller in another repository can do that once this repository is public: while it is private, a caller's token can't read it.

This repository's own checks call the workflow with no role and `expect-sign-in: refused`, which runs the sign-in step and nothing in AWS.

**It has not run against AWS.** The command's tests use a stub in place of the trials.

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

## signin

Checks who a job is signed in to AWS as.

A job signs in with AWS's own action, `aws-actions/configure-aws-credentials`, pinned by commit. This repository doesn't do that again. `Verify` then asks AWS who the job is and compares the answer with the role, the account and the session name the job meant, so that a job never goes on as someone else.

## workload

Tries what an application's role may do in the account it deploys to. Each trial makes one of the application's own things, named or tagged as [`contract`](#contract) says, removes it again, and reports AWS's answer: allowed or refused.

**It is not a way to deploy.** It keeps nothing in place. An application's real resources are made by its own deployment tool. This is for checking a role before an application's first deployment: as the application's role to see that it is allowed its own, and with another application's name to see that it is refused another's.

| Trial | Makes, then removes |
| --- | --- |
| `TryCluster` | The ECS cluster, named after the application |
| `TryLogGroup` | The log group `/<name>/try-<mark>`, with how long it keeps |
| `TrySecret` | The secret `<name>/try-<mark>`, with a value that is no secret |
| `TrySecurityGroup` | A security group with the application's tag, and a rule that lets its own members in |
| `TryNamespace` | A Cloud Map namespace with the application's tag |
| `TryFrontDoor` | The target group `<name>-<mark>`, and a rule with the application's tag on the shared listener |
| `TryTaskDefinition` | A task definition `<name>-try-<mark>` that names the application's execution role and task role. Nothing runs |
| `RunOnce` | The cluster, a log group and a task definition, and runs the task once on Fargate |

- **A refusal is the answer, not a failure.** An `Outcome` says which step AWS refused and why, in AWS's words. It also says what the trial was let make before that, so that a caller expecting a refusal can tell one that came outright from one that came after something was made. Anything else that goes wrong is an error, because it says nothing about what the role may do.
- **A trial leaves nothing behind.** What it made is removed whether it was allowed, refused part-way, failed or cancelled. What can't be removed is an error that names it.
- **Each trial marks its things' names** with four characters drawn at random, so trials that overlap don't make the same thing, short of drawing the same mark, and none takes a name an application uses.
- **The cluster is the exception:** a role is allowed it only under the application's own name. `TryCluster` looks first, and if the cluster is there it stops without touching it. The look and the create are two calls, so **`TryCluster` must not run twice at once for one application in one account, nor beside its first deployment.** Whoever calls it keeps that from happening, as a workflow does with a concurrency group.
- **The trial's rule matches a path nothing serves,** so no request reaches the empty target group while the rule is there. Its priority is the caller's to choose: one that no rule of the listener has.
- **`Refused` and `Reason`** read AWS's answer. **`Parameters`** reads the foundation's SSM parameters, and is what `contract` reads through.
- **`RunOnce` says what became of the task** as well as whether AWS allowed each step: whether the container ran at all, its exit code, why the task stopped in AWS's words, and the first lines it printed if any are asked for. A container that failed and a task that ECS couldn't start, for want of its image or of a secret, are both allowed trials, told apart by `Started`. It waits ten minutes at most, and a task still running then, or when the run is cancelled, is stopped. A task that ECS doesn't show in its first moments is waited for, and what it printed is read page by page, because the log group is deleted afterwards.
- **`RunOnce` makes the cluster,** so it has `TryCluster`'s limit: not twice at once for one application and account, nor beside a first deployment.
- **A retired task definition stays listed as inactive.** Deleting it for good is a permission an application's role isn't given.
- **Not here:** a service. Whether a trial of one is needed isn't decided.

Every test runs against a fake that records the calls and answers what the test sets. **None of it has run against AWS yet.**

## What it never holds

No AWS account ID, no email address, and no name of an application or of an organization. Everything a command needs comes from its inputs. A check fails a pull request that adds an account ID or an email address.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Licence

[Apache-2.0](LICENSE). See [NOTICE](NOTICE).
