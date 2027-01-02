# Changelog

What changed in each release, newest first. A release's notes on GitHub are its entry here.

[docs/versions.md](docs/versions.md) says what a version promises. Before `v1.0.0`, a release whose second number rises may break a caller, and its entry says how under **Breaking**.

## v0.6.0

A check of the role an application pushes its images with.

### Added

- **The `verify-push-role` workflow.** From an application's repository, it signs in as the push role, pushes a small image to a new repository, `<application>/verify-<mark>`, deletes it afterwards, and expects the push to make the repository and a second image under the same tag to be turned away. It expects a refusal of a push under `<application>/release/`, a repository made by a call, a repository's policy set, and a repository or an image deleted; and of all six under another application's name. [docs/verify-push-role.md](docs/verify-push-role.md).
- **The `images` package,** with those trials, and `OCI`, which pushes through a registry's own address.
- **`contract.PushRole`, `Application.ReleaseRepository` and `contract.RegistryAddress`.**
- **`cmd/verify-deploy-role` takes the steps `push` and `push-refusals`.** The action's inputs keep their names.

### Fixed

- **`workload.Reason` ended an answer that had a code and no message with a colon.** It is now the code alone.

### Needs of the foundation

- **The push role must be allowed to delete repositories named `<application>/verify-…`.** Each run pushes to one of its own and deletes it, so the check leaves nothing. A service must not be named so.

### Not run against AWS

- **Any of it.** What a push needs for the registry to make the repository, how the registry answers a push it won't make a repository for, and whether a tag can be read as the check reads it, are each AWS's to show at the first run.

## v0.5.0

A role must be refused a service in a namespace that isn't its own.

### Breaking

- **A role that may create a service in any Cloud Map namespace now fails `own`.** The role has to be held to its own namespace, with a condition on `ecs:namespace` for `ecs:CreateService`. Without one, an application's pipeline could put a service in another application's namespace and answer to its names.

### Added

- **`own` tries a service in a namespace that isn't the role's own,** and expects a refusal. `workload.TryServiceElsewhere` is the trial. The namespace it names doesn't exist, so nothing can be made in another application's: a role that isn't held is told the namespace isn't there, which the row reports as allowed.

### Not shown by it

- **That no other namespace is allowed.** The row names one namespace that isn't the role's. A role allowed its own and one other real namespace is refused there too, and passes.
- **Which AWS does first.** Whether it decides the permission before it looks for the namespace isn't documented. If it looks first, a role that is held is reported as allowed, and the row fails a role that is right.
- **Updating a service,** which isn't tried.

## v0.4.1

From the first run of `v0.4.0` against AWS.

### Fixed

- **The service trial gave up on a deleted service after half a minute,** and failed its row though AWS had allowed every step. A service with no tasks took longer than that to drain. It is now waited for up to three minutes, and a trial has five minutes, not two, to remove what it made.

### Run against AWS

With `v0.4.0`, from an application's repository, on 1 January 2027: a deploy role with no permission in Cloud Map beyond reads made a service with ECS Service Connect in its namespace. With no tasks, Cloud Map counted no service in the namespace in half a minute, and none was left after.

## v0.4.0

A service is tried, with ECS Service Connect in the application's namespace and without.

### Breaking

- **For Go callers, `workload.ECS` has three new methods:** `CreateService`, `DeleteService` and `DescribeServices`. A client or a fake of your own must have them. AWS's own client does.
- **For Go callers, `workload.Task` has a new field, `Port`, and `workload.Outcome` a new field, `Noted`.** A literal written without field names no longer compiles: name its fields.
- **The role must be allowed to make, describe and delete a service in its own cluster.** A role that isn't fails `own`, which didn't try one before.

### Added

- **`own` makes a service with no tasks, twice:** in the application's namespace with ECS Service Connect, and without. Both must be allowed. `workload.TryService` is the trial; it makes the cluster and a task definition first and removes all of it.
- **A row can note what its trial learned.** The Service Connect row says how many services Cloud Map counted in the namespace while the ECS service existed.

### Why

AWS's documentation doesn't say whether the caller of `ecs:CreateService` needs a permission in Cloud Map for Service Connect, whether a service without tasks is put in the namespace, or whether deleting it cleans up. A run shows it.

## v0.3.0

The foundation now makes each application's Cloud Map namespace, and the check follows it.

### Breaking

- **The foundation must publish `namespace/arn`** under an application's parameters. `contract`'s `Application.Read` returns it as `Given.Namespace` and fails without it, so `verify-deploy-role` stops before trying anything against a foundation that doesn't publish one.
- **Making a namespace under the application's own name must now be refused.** That row used to report AWS's answer without failing the run. A role that can make one was given `servicediscovery:TagResource`, which AWS can't keep to the role's own namespaces.

- **A namespace without a tag must be refused too.** `own` and `refusals` each try one, since a role refused a tagged namespace may have been refused only the tagging.
- **For Go callers, `workload.CloudMap` has a new method, `GetNamespace`.** A client or a fake of your own must have it. AWS's own client does.
- **For Go callers, `contract.Given` has a new field, `Namespace`.** A literal written without field names no longer compiles: name its fields.

### Added

- **`own` reads the namespace the foundation made,** by the ARN it publishes, and fails if the role can't, or if Cloud Map's ARN for it isn't the one published. `workload.ReadNamespace` is the trial, and `workload.TryNamespaceUntagged` the one without a tag.

### Why

Two runs against AWS showed a deploy role without `servicediscovery:TagResource` is refused a tagged namespace. AWS lists that action as needed to make one with a tag, and it can't be limited to a new namespace.

## v0.2.1

From the first run of `verify-deploy-role` against AWS.

### Fixed

- **The security group trial was refused by Amazon EC2 as malformed,** before any question of permission: its description had an apostrophe, which EC2 doesn't allow in one. So `v0.2.0` can't show whether a role may make and change its security group. Every trial now gives one description, within EC2's rule.

### Changed

- **A refusal's row says the action and the resource, and no more.** AWS's message also names the role and its session, and EC2's adds an encoded message, an ID and a link to the console. A run's summary can be on a public repository.
- **A run's tables are also in the job's log,** printed with the runner's reading of workflow commands stopped, since a table can hold text from AWS. The summary is shown only on the run's page, to someone signed in, and GitHub's API doesn't give it.

### Run against AWS

With `v0.2.0`, from an application's repository, on 1 January 2027: the sign-in, the cluster, a log group, a secret, a task definition, and a target group with a rule on the shared listener were made and removed by a deploy role, and all eight of another application's things were refused. Not yet: a security group, the tasks, and a refused sign-in.

## v0.2.0

What a green run of `verify-deploy-role` shows is now what it says.

### Breaking

- **`expect-sign-in: refused` with no role now fails.** It used to pass, though no sign-in was tried and the run showed nothing. A run that means to be refused passes the role. A run with no role passes the new value `none`.

### Changed

- **Where a refusal is expected, each creation is tried by itself.** A trial of several steps stops at the first that AWS refuses. So, under another application's name, a refused look for a cluster hid whether the cluster may be made, and a refused target group hid whether a rule may be put on the shared listener. A role allowed either passed. The cluster is now made without a look, and a rule is tried without a target group.
- The run's summary says, of a sign-in that failed as expected, to read that step's log.

### Added

- `workload.TryClusterUnseen` and `workload.TryRule`.
- `docs/verify-deploy-role.md`: what a green run doesn't show.

### Not yet run against AWS

As before. One thing in this release rests on how AWS answers and isn't confirmed: that Amazon ECS returns a new cluster's tags when it makes one. If it doesn't, the trial leaves the cluster and says so. That Elastic Load Balancing decides whether a caller may make a rule before it looks for the rule's target group was seen against AWS on 1 January 2027, with a role that may not make one.

## v0.1.1

The first release of this repository since it became public. **Pin this one: `v0.1.0` can't be pinned here.**

It is the code of `v0.1.0`. Nothing a caller relies on has changed.

### Changed

- The documents describe the repository as public: a caller in another repository can use the `verify-deploy-role` workflow.
- The tests of `contract` no longer name a real application.

### Not yet run against AWS

As for `v0.1.0`, below: `go-checks` is in daily use, and `verify-deploy-role` and `workload` have run only against fakes, and on a runner only without a role.

## v0.1.0

Released while the repository was private, and **not available here.** The repository was then published under the same name as a new one, and GitHub doesn't let the tag of an immutable release be made again under a name. The commit it was made from, `3af41a4493bdb32360d329abe35d22fe2dde2527`, is in this repository's history.

It was the first release.

### Added

- **`go-checks`**, a reusable workflow: build, vet, test, a scan for account IDs and email addresses, actionlint, golangci-lint and govulncheck for a Go repository. The caller passes the runner.
- **`verify-deploy-role`**, a reusable workflow, an action and a command: checks that an application's deploy role is let in or kept out as expected, is allowed the application's own things, and is refused another application's. It writes a table to the job's summary and fails on a row that differs.
- **`gha`**, a package: a step's outputs, the job's environment and summary, masking, and errors as annotations, written so that a value can't add an output or start a workflow command of its own. It hides AWS account IDs in what a person reads.
- **`contract`**, a package: the names the foundation gives and asks for, and typed readers of the parameters it publishes.
- **`signin`**, a package: checks that a job is signed in to AWS as the role, the account and the session it meant.
- **`workload`**, a package: trials that make one of an application's things, remove it, and report whether AWS allowed or refused it.

### Not yet run against AWS

Read this before relying on the release.

- **`go-checks` is in daily use** by this repository.
- **`verify-deploy-role` has run on a runner only without a role,** which runs its sign-in step and nothing in AWS. Its trials, its tasks, and a sign-in that is let in have run only against fakes. `workload` is the same.
- **The reusable workflow `verify-deploy-role` checks out this repository,** so a caller in another repository can use it only once this repository is public.
- A task's refusal to start is recognised by the words Amazon ECS uses for a secret it couldn't read. Those words are not yet confirmed against AWS. If they differ, that row fails; it doesn't pass.
