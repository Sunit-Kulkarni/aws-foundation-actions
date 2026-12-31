# Changelog

What changed in each release, newest first. A release's notes on GitHub are its entry here.

[docs/versions.md](docs/versions.md) says what a version promises. Before `v1.0.0`, a release whose second number rises may break a caller, and its entry says how under **Breaking**.

## v0.1.0

The first release.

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
