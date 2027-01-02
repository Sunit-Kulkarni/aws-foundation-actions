# verify-push-role

Checks the role an application's pipeline pushes its images with, in the account that holds them: that the job is let in or kept out as expected, that a push makes the application's repository, and that the role is refused everything else.

**Status:** written, and not yet run against AWS. It isn't in a release: [`v0.5.0`](../CHANGELOG.md) doesn't have it. [What only a first run shows](#not-known-until-it-runs) is listed.

## Calling it

[`examples/verify-push-role.yml`](../examples/verify-push-role.yml) is a whole caller. Name the workflow by the full commit SHA of the release that has it.

```yaml
jobs:
  verify:
    permissions:
      contents: read
      id-token: write
    uses: <owner>/aws-foundation-actions/.github/workflows/verify-push-role.yml@<commit> # <version>
    with:
      application: <name>
      region: us-east-2
    secrets:
      push-role: ${{ secrets.PUSH_ROLE }}
```

| Input | Default | Meaning |
| --- | --- | --- |
| `application` | Required | The application's name, as the foundation lists it |
| `region` | Required | The Region of the registry that holds the application's images |
| `runner` | `ubuntu-26.04-arm` | The runner's label. It must reach the internet over IPv4 or IPv6 |
| `expect-sign-in` | `allowed` | `refused` for a run from a branch the role's trust doesn't name. `none` for a run with no role, which tries no sign-in and shows nothing about AWS |

| Secret | Meaning |
| --- | --- |
| `push-role` | The ARN of the application's push role. It holds the account's ID |

## What it checks

The job's summary gets a table of what was tried, what was expected and what was answered, with account IDs hidden. The run fails if a row differs.

| Step | Passes when |
| --- | --- |
| `sign-in` | The sign-in ended as expected, and a job that was let in is the role it asked for |
| `push` | A small image is pushed to a repository that isn't there, `<application>/verify-<eight characters>`, through the registry's dual-stack address, and the push makes it. A second image under the same tag must be turned away: the registry has to refuse the request that tags it, as a request that is wrong, and afterwards the tag must still name the first image, which is read from the registry. A second push that stops earlier, or is throttled, fails the row. The repository is then deleted. Under its own name the role is also refused: a push under `<application>/release/`, a repository made by a call, a repository's policy set, a repository deleted that isn't the check's, and an image deleted |
| `push-refusals` | The same six under another application's name are all refused, the push before anything is written: a push that wrote part of an image and was then refused fails the row |

The push is made with the requests every tool that pushes an image makes, not with AWS's client, so that what is tried is what a pipeline does: it looks for each part, uploads what the repository lacks, and tags the image.

The image is pushed with this run's session as its tag, `verify-<run>-<attempt>`.

## What it leaves

**Nothing.** Each run pushes to a repository of its own and deletes it, with its image. The foundation lets the role delete a repository named `<application>/verify-…`, and no other, for this. A repository that can't be deleted fails the run and is named.

A call that must be refused is made so that a role wrongly allowed changes nothing of anyone's:

| Call | Made on | If it is allowed |
| --- | --- | --- |
| Set a policy, delete a repository, delete an image | `<application>/absent-<eight characters>`, drawn at random for each | There is no such repository |
| Make a repository by a call | `<application>/verify-made-<eight characters>`, drawn at random | It is deleted again; if it can't be, the run fails and names it |
| Push under the release name | `<application>/release/verify-push` | The repository stays: the role is denied everything there, deleting too. It is one fixed name, so at most one is left, and the run fails |

## What a green run doesn't show

- **Each request of a push by itself, where a refusal is expected.** A push stops at the first request the registry refuses. A role refused the upload and allowed the tag is reported as refused.
- **That the repository got the foundation's template.** The role can't read a repository's settings or its policy, and the repository is gone when the run ends. The foundation's own check reads the repositories that stay.
- **That anyone can pull.** Nothing is pulled here.
- **That the role is refused a real repository's policy, or deleting a real one that isn't the check's.** An allowed call would change it, so each names a repository that isn't there. A role refused that name and allowed another is not found out: read its policy. A refusal shows that AWS decided the permission before it looked; a role that is allowed is told the repository isn't there, and the row reports that as allowed. That order is AWS's and isn't written down.
- **That AWS refused the sign-in,** for a run that expects a refusal: see [verify-deploy-role](verify-deploy-role.md#what-a-green-run-doesnt-show).

## Not known until it runs

- **What a push needs for the registry to make the repository.** If the role lacks it, the first row fails and says what the registry answered.
- **That deleting a repository with its images needs only the leave to delete the repository.**
- **How the registry answers a push to a repository that isn't there and can't be made,** under another application's name. A refusal is expected. If the registry says instead that the repository doesn't exist, the row fails though the role is right, and the check is changed.
- **How the registry turns away a tag that is taken.** The check doesn't depend on the wording. It takes any answer to the request that tags with a status from 400 to 499, other than a refusal or a throttle, and then reads which image the tag names. The row shows the registry's answer.
- **That a tag can be read with a `HEAD` request,** and that the registry names the image in `Docker-Content-Digest`.
- **That the registry takes an upload sent whole,** in one request after it is opened.

## What a caller must know

- **The foundation must let the role delete repositories named `<application>/verify-…`.** Against one that doesn't, the first row fails and names the repository it left.
- **Don't name a service `verify-…`.** Its repository is one the role may delete.
- **A run that expects a refusal still needs the role,** as for [verify-deploy-role](verify-deploy-role.md#what-a-caller-must-know).
- **It holds the concurrency group `foundation-<application>-images`.**
- **The job's token goes to the registry's address, over TLS, and nowhere else.** A registry that sends an upload to another host, or answers with a redirect, fails the row.
- **The role's ARN is a secret of the caller's.** The foundation publishes it as a parameter in the account that holds the images, which a job can't read before it has signed in there.
- **It checks out this repository** to run its own code. See [how a reusable workflow finds its own code](architecture.md#how-a-reusable-workflow-finds-its-own-code).

## The command by itself

The steps are subcommands of `cmd/verify-deploy-role`, which was first written for the deploy role and names its variable for it.

```bash
go run ./cmd/verify-deploy-role push
```

| Variable | Meaning |
| --- | --- |
| `DEPLOY_ROLE` | The push role's ARN. Each step checks the job is this role |
| `ROLE_SESSION` | The session name given to the sign-in action. It is also the image's tag, so it must be this run's own |
| `APPLICATION` | The application's name |
