# Security

## What runs with whose access

The actions, workflows and commands here run inside a caller's job, **with the caller's own access to AWS.** A workflow from here that signs in as an application's deploy role can do in that account whatever the role can. So:

- **Pin by full commit SHA,** never by a tag or a branch. [docs/pinning.md](docs/pinning.md) says how.
- **Read what changed before raising a pin.** The changelog says what a release changed; the diff between the two commits says all of it.
- **Give a role's ARN as a secret.** It holds the account's ID.

This repository's own checks have no access to AWS.

## What the code does to limit harm

- Every step of `verify-deploy-role` and `verify-push-role` that reaches AWS first checks that the job is the role it was given, with this run's session. A runner can have credentials of its own, and a step that used them would act in someone else's account.
- Every trial removes what it made, also when it was refused part-way, failed or was cancelled. What it couldn't remove is an error that names it. The one exception is the image that `verify-push-role` pushes: the role can't delete it, so it [stays](docs/verify-push-role.md#what-it-leaves).
- The token that signs a job in to a registry is sent to that registry's address and nowhere else.
- Account IDs are hidden in a job's summary and in errors.
- Every action this repository uses is pinned by its full commit SHA.

## Reporting a problem

Please don't open a public issue for a problem that could be used against someone.

Report it privately through GitHub: on this repository's **Security** tab, choose **Report a vulnerability**. Say what you found, how to see it, and which commit you looked at.

One person maintains this, and no response time is promised. A fix is released as a new version, with the problem described in the changelog once callers have had time to raise their pin.

Only the latest release is fixed.
