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
| `push` | A small image is pushed to `<application>/verify-push`, through the registry's dual-stack address, and a second image under the same tag is turned away: afterwards the tag must still name the first image, which is read from the registry. Under its own name the role is also refused: a push under `<application>/release/`, a repository made by a call, a repository's policy set, and the repository it just pushed to, or an image in it, deleted |
| `push-refusals` | The same six under another application's name are all refused, the push before anything is uploaded: a push whose parts were taken and whose tag was refused fails the row |

The push is made with the requests every tool that pushes an image makes, not with AWS's client, so that what is tried is what a pipeline does: it looks for each part, uploads what the repository lacks, and tags the image.

The image is pushed with this run's session as its tag, `verify-<run>-<attempt>`. It is the same image every run.

## What it leaves

**One repository, `<application>/verify-push`, with one small image and a tag for each run.** The role can't delete what it pushed, so this check can't either. Someone with wider access deletes the repository when it is no longer wanted; the next run makes it again. A repository takes 1,000 tags for one image, which is that many runs.

Nothing else. A call that must be refused is made so that a role wrongly allowed changes nothing of anyone's:

| Call | Made on | If it is allowed |
| --- | --- | --- |
| Delete a repository | `<application>/verify-push`, without force | AWS says it holds an image, and deletes nothing. If a push made the repository and stored no image, that empty repository is deleted: the check's own |
| Delete an image | `<application>/verify-push`, by a tag no run pushes | Nothing has that tag |
| Set a policy | `<application>/verify-absent-<eight characters>`, drawn at random | There is no such repository |
| Make a repository | `<application>/verify-made-<eight characters>`, drawn at random | It is deleted again; if it can't be, the run fails and names it |

## What a green run doesn't show

- **That a push makes the repository, after the first run.** The repository stays, so a later run pushes to one that is there. Only a run that finds none shows that the push made it: the first, or one after someone deleted it. To show it again, delete `<application>/verify-push` first.
- **Each request of a push by itself, where a refusal is expected.** A push stops at the first request the registry refuses. A role refused the upload and allowed the tag is reported as refused.
- **That the repository got the foundation's template.** The role can't read a repository's settings or its policy. The foundation's own check does, and fails on a repository that differs.
- **That anyone can pull.** Nothing is pulled here.
- **That the role is refused a real repository's policy.** An allowed call would replace the policy, so it names a repository that isn't there. A role refused that name and allowed another is not found out: read its policy. A refusal shows that AWS decided the permission before it looked; a role that is allowed is told the repository isn't there, and the row reports that as allowed. That order is AWS's and isn't written down.
- **That AWS refused the sign-in,** for a run that expects a refusal: see [verify-deploy-role](verify-deploy-role.md#what-a-green-run-doesnt-show).

## Not known until it runs

- **What a push needs for the registry to make the repository.** If the role lacks it, the first row fails and says what the registry answered.
- **How the registry answers a push to a repository that isn't there and can't be made,** under another application's name. A refusal is expected. If the registry says instead that the repository doesn't exist, the row fails though the role is right, and the check is changed.
- **How the registry turns away a tag that is taken.** The check doesn't depend on it: it reads which image the tag names afterwards. The row shows the registry's answer.
- **That a tag can be read with a `HEAD` request,** and that the registry names the image in `Docker-Content-Digest`.
- **That the registry takes an upload sent whole,** in one request after it is opened.

## What a caller must know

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
