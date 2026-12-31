# Contributing

## Before a pull request

Run what CI runs. Requires [golangci-lint](https://golangci-lint.run/docs/welcome/install/) v2.

```bash
go build ./...
go vet ./...
go test ./...
golangci-lint run
go run ./internal/repocheck      # no account IDs or emails
go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

Add or update tests for behaviour you change.

## What goes where

- **Logic goes in Go, with tests.** A workflow step and a composite action's step are one line that calls a command. No logic in shell.
- **AWS is reached through a small interface with a fake,** so that every test runs without AWS. This repository's own CI has no access to AWS.
- **Nothing names an application, an account or an organization.** A command takes what it needs as inputs, from the environment.
- **Actions are named verb first,** for what they do.
- **A reusable workflow takes its runner as the input `runner`,** with GitHub's own as the default. Nothing names a runner's vendor.

## Comments

Keep them to a minimum: use clear names first. Put what a reader still needs in a [doc comment](https://go.dev/doc/comment) or in `docs/`, not inside function bodies.

## Pull requests

One change per pull request. Say what changed and how you checked it. Pull requests are squash-merged, so the title becomes the commit subject.

A pull request from outside the repository waits for the owner's approval before its checks run.

## Dependencies

Dependabot checks Go modules and GitHub Actions weekly. Security fixes share one pull request, as do minor and patch updates, and as do major updates: read a major one's release notes before merging it. Every action is pinned by its full commit SHA, with the tag as a comment. The versions of golangci-lint, actionlint and govulncheck in `go-checks.yml` are updated by hand.

## Documentation

- Update the docs in the same pull request as the code.
- Lead with what the reader needs, and keep it short. Prefer a table or a command to a paragraph.
- Say each thing once and link to it elsewhere. A package's detail is in its doc comments, not in `docs/`.
- The README is a landing page: what is here, a quickstart, the layout, and a list of links. A topic gets a page in `docs/`.
- Describe what exists, and mark anything planned. Don't add placeholder pages.
