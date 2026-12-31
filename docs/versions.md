# What a version promises

Releases are numbered `vMAJOR.MINOR.PATCH`.

## What is promised

A caller can rely on these not changing under it within a major version:

| What | The promise covers |
| --- | --- |
| A reusable workflow | Its inputs and secrets, their defaults, and what it requires of the caller's permissions |
| An action | Its inputs and outputs |
| A command | Its subcommands, the environment variables it reads, and the outputs it sets |
| The package `contract` | Every exported name, and what each name's value is |
| The other packages | Their exported names and what they do |
| The concurrency group `foundation-<application>-<environment>` | Its form, since an application's deployment has to hold the same one |

## What is not

- The wording of a job's summary, an error or a log line.
- What a workflow or an action does inside: which actions it uses, which steps it has.
- Anything under `internal/`.
- The tools' versions that `go-checks` uses by default. A newer linter can find something an older one didn't.

## Which number rises

- **PATCH:** a fix that changes nothing a caller relies on.
- **MINOR:** something new that leaves what exists as it was.
- **MAJOR:** a change to something promised.

## Before v1.0.0

The promise is weaker until `v1.0.0`: **a rise of the MINOR number may change something promised.** When it does, the release's entry in [CHANGELOG.md](../CHANGELOG.md) says what, under **Breaking**, and what a caller has to change. A rise of the PATCH number never does.

`v1.0.0` is not planned before the checks here have run against AWS from an application's own repository.

## A release is never changed

A tag is put once, on a commit of `main` whose checks passed, and stays there. A mistake in a release is fixed by the next one.
