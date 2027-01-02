# Packages

Five Go packages for writing a pipeline's command. This page says what each is for; `go doc` has the rest.

```bash
go doc -all ./contract
```

## contract

The foundation's names. An application's role is allowed what is its own by name or by tag and refused anything else, so a deployment has to name things the foundation's way.

```go
app, err := contract.NewApplication("booking")
cluster := app.Cluster()                   // booking
family, err := app.TaskDefinition("edge")  // booking-edge
group, err := app.LogGroup("edge")         // /booking/edge
role := app.Role(contract.ExecutionRole)   // aws-foundation-app-booking-execution
```

| What | Named |
| --- | --- |
| The ECS cluster | `<name>` |
| A task definition's family, a target group | `<name>-<part>` |
| A log group | `/<name>/<part>` |
| A secret, an image repository | `<name>/<part>` |
| A released image's repository | `<name>/release/<part>` |
| The registry's address | `<account>.dkr-ecr.<region>.on.aws`, from `RegistryAddress` |
| A security group, a listener rule | Tagged `application` = `<name>` when made |
| Its Cloud Map namespace | Made by the foundation, which publishes its ARN. An application can't make one |
| The foundation's roles | `aws-foundation-app-<name>-<role>` |

A name is a lowercase letter, then lowercase letters, digits and single hyphens, 27 characters at most.

It also reads what the foundation publishes as SSM parameters: `ReadNetwork`, `ReadFrontDoor`, `ReadCluster`, `ReadDatabase`, and an application's `Read`. What an account doesn't have answers `ErrAbsent`.

These names are also in `aws-foundation`. Until one package serves both, they are kept in step by hand, and a test here lists every one.

## gha

What a command tells the GitHub Actions runner. Every value is written so that it can't add an output or start a workflow command of its own. Outside GitHub the same calls print to the terminal.

| Call | Does |
| --- | --- |
| `SetOutput`, `SetEnv` | Sets a step's output, or a variable for later steps |
| `Summary`, `NewTable` | Adds Markdown or a table to the job's summary, with account IDs hidden |
| `Mask` | Hides a value in the log |
| `Exit` | Reports an error as an annotation and returns the exit code |

```go
func main() {
	runner := gha.New()
	os.Exit(runner.Exit(run(runner)))
}
```

## signin

`Verify` asks AWS who the job is and compares the answer with the role, the account and the session the job meant. The job signs in with `aws-actions/configure-aws-credentials`; this package doesn't.

## workload

Trials of what an application's role may do. Each makes one of the application's things, removes it, and reports AWS's answer.

**It is not a way to deploy.** It keeps nothing in place.

| Trial | Makes, then removes |
| --- | --- |
| `TryCluster` | The ECS cluster |
| `TryLogGroup`, `TrySecret` | A log group, a secret |
| `TrySecurityGroup`, `TryNamespace` | A tagged security group, a tagged Cloud Map namespace |
| `TryNamespaceUntagged` | A Cloud Map namespace with no tag |
| `ReadNamespace` | Nothing: it reads the namespace the foundation made |
| `TryFrontDoor` | A target group, and a tagged rule on the shared listener |
| `TryService` | The cluster, a task definition, and a service with no tasks: in a namespace with ECS Service Connect, or plain. Nothing runs |
| `TryServiceElsewhere` | The cluster and a task definition, and tries a service in a namespace that isn't the application's own and doesn't exist |
| `TryTaskDefinition` | A task definition with the application's roles. Nothing runs |
| `RunOnce` | A cluster, a log group and a task definition, and runs the task once on Fargate |
| `TryClusterUnseen`, `TryRule` | One creation by itself, for a name that isn't the role's own: the cluster without a look first, and a rule on the shared listener without a target group |

- **A refusal is the answer, not a failure.** An `Outcome` says which step AWS refused, and what was made before it.
- **A trial leaves nothing behind,** also when it was refused part-way, failed or was cancelled. What it can't remove is an error.
- **Trials mark their things' names at random,** so they don't collide. The cluster can't be marked: `TryCluster` and `RunOnce` must not run twice at once for one application and account, nor beside its first deployment.
- **`RunOnce` also says what became of the task:** whether it started, its exit code, why it stopped, and what it printed.

Tests use fakes. Against AWS, the cluster, a log group, a secret, a security group, a task definition and a target group with its rule have been made and removed; a task run once has not.

## images

Trials of what the role that pushes an application's images may do in the registry. Each reports the registry's answer as a `workload.Outcome`.

| Trial | Does |
| --- | --- |
| `TryPush` | Pushes a small image to `<name>/verify-push`, which the push creates, then another under the same tag, which must be turned away, and reads that the tag still names the first |
| `TryPushRelease` | Pushes to `<name>/release/verify-push` |
| `TryCreate` | Makes `<name>/verify-made-<mark>` by a call, and deletes it |
| `TrySetPolicy` | One call on `<name>/verify-absent-<mark>`, which isn't there: the mark is drawn at random |
| `TryDeleteRepository`, `TryDeleteImage` | One call each on `<name>/verify-push`, made so that it deletes nothing if allowed |

- **The push leaves the repository and the image.** The role can't delete them. It is the same repository and image every time.
- **`OCI` pushes through the registry's address,** with the requests any tool that pushes makes. Every request goes through one place, which sends the job's token to the registry's address over TLS and nowhere else, and follows no redirect. It notes every request that wrote, so a push says what it had written however far it got, and every trial counts that.

Tests use fakes. None of it has run against AWS.
