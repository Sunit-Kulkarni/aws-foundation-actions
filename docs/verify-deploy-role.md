# verify-deploy-role

Checks the role an application's pipeline deploys with: that the job is let in or kept out as expected, that the role is allowed the application's own things, and that it is refused another application's.

**Status:** run against AWS from an application's repository, with `v0.5.0`: the sign-in, each of the role's own things, the namespace the foundation made, a service with no tasks in it, a service refused in a namespace that isn't the role's, and each refusal. A sign-in from a branch and one from another repository were refused. Not yet shown there: the tasks, and a running task that uses Service Connect.

## Calling it

[`examples/verify-deploy-role.yml`](../examples/verify-deploy-role.yml) is a whole caller.

```yaml
jobs:
  verify:
    permissions:
      contents: read
      id-token: write
    uses: <owner>/aws-foundation-actions/.github/workflows/verify-deploy-role.yml@eb0d7aff5526e5f600ab6631cd4fc8c49a77e787 # v0.5.0
    with:
      application: <name>
      environment: staging
      region: us-east-2
    secrets:
      deploy-role: ${{ secrets.DEPLOY_ROLE }}
```

| Input | Default | Meaning |
| --- | --- | --- |
| `application` | Required | The application's name, as the foundation lists it |
| `environment` | Required | What the account is for, such as `staging`. It names the concurrency group |
| `region` | Required | The Region the application deploys to |
| `runner` | `ubuntu-26.04-arm` | The runner's label |
| `expect-sign-in` | `allowed` | `refused` for a run from a branch the role's trust doesn't name. `none` for a run with no role, which tries no sign-in and shows nothing about AWS |
| `rule-priority` | `49000` | A priority that no rule of the shared listener has |
| `image` | Empty | An image with a shell, named by digest. Empty skips the tasks; otherwise `database` is required |
| `database` | Empty | Required when `image` is set: the database whose logins the two tasks are handed |
| `architecture` | `X86_64` when empty | The image's architecture: `ARM64` or `X86_64` |

| Secret | Meaning |
| --- | --- |
| `deploy-role` | The ARN of the application's deploy role. It holds the account's ID |

## What it checks

Each step is a subcommand of `cmd/verify-deploy-role`. The job's summary gets a table of what was tried, what was expected and what AWS answered, with account IDs hidden, and the job's log gets the same table. A refusal's row names the action and the resource it was refused on. The run fails if a row differs.

| Step | Passes when |
| --- | --- |
| `sign-in` | The sign-in ended as expected, and a job that was let in is the role it asked for |
| `own` | AWS allows each of the application's own things: its cluster, a log group, a secret, a tagged security group, a task definition, a target group with a rule. It reads the Cloud Map namespace the foundation made for it, and is refused one of its own making, with its tag or without. It makes a service with no tasks, once in that namespace with ECS Service Connect and once without, and is refused one in a namespace that isn't its own |
| `refusals` | AWS refuses the same things under another application's name, before anything is made, and a namespace with no tag. Each creation is tried by itself: the cluster without a look first, and a rule on the shared listener without a target group |
| `tasks` | A task handed the service login's password runs and prints the password's length. A task handed the migration login's password never starts, because the secret can't be read |

Every trial removes what it made. A trial that fails, as opposed to being refused, fails the run whatever was expected.

## What a green run doesn't show

- **That the role is refused every namespace but its own.** The run names one namespace that isn't the role's, which doesn't exist, so that nothing can be made in someone else's. A refusal shows the role may not name that one. A role allowed its own namespace and one other real one would be refused here too: read its policy for what it is allowed. A role that isn't held is told the namespace isn't there, and the row reports that as allowed. In a run on 1 January 2027 a role that is held was refused, so AWS decided the permission before it looked for the namespace. That order is AWS's and isn't written down by it: if it were ever the other way round, a role that is held would be reported as allowed too.
- **That a service can't be moved into another namespace later.** Only making a service is tried, not updating one.
- **That a task can use Service Connect.** The run makes a service in the application's namespace with no tasks, so nothing starts: no image is pulled, no proxy runs, and no call goes from one service to another.
- **What Service Connect put in the namespace.** The row says how many services Cloud Map counted there while the ECS service existed. AWS doesn't document whether a service without tasks is counted, so a count of 0 doesn't fail the run. Read the row.
- **That AWS refused the sign-in,** for a run that expects a refusal. The sign-in action fails the same way for a refusal as for a workflow without `id-token: write`. Read that step's log before taking the run as proof that a branch is kept out.
- **Anything, for `expect-sign-in: none`.** With no role, no sign-in is tried and nothing reaches AWS.

## What a caller must know

- **A run that expects a refusal still needs the role.** `expect-sign-in: refused` with no role fails: no sign-in was tried, so nothing shows that AWS would refuse it.
- **The deployment must hold the same concurrency group,** `foundation-<application>-<environment>`. The check makes and deletes the application's ECS cluster, and must not run beside a deployment or beside itself.
- **The role must be held to its own namespace.** A role that may create a service in any namespace fails `own`. In AWS that is a condition on `ecs:namespace` for `ecs:CreateService` and `ecs:UpdateService`.
- **The foundation must publish the application's namespace,** at `namespace/arn` under the application's parameters. Against a foundation that doesn't, the `own`, `refusals` and `tasks` steps stop before trying anything.
- **Someone with wider access must be able to clean up.** A trial that AWS allows and that the role then can't remove fails the run and names what it left. A role wrongly allowed to make a Cloud Map namespace may not be allowed to delete it, and each run would leave another, up to the account's quota. An administrator deletes what is named `<application>-try-<four characters>` or `unowned-try-<four characters>` and described as "A trial of what a deploy role may do. Safe to delete.", before the next run.
- **ECS may leave a service in the namespace.** AWS doesn't say whether deleting an ECS service removes what Service Connect made for it in Cloud Map, and the application's role can't delete there. After a run, someone with wider access checks that the application's namespace holds no service named `<application>-try-<four characters>`, and deletes one that is left.
- **Run it before the application's first deployment.** If the cluster exists, the check stops without touching it.
- **It checks out this repository** to run its own code. See [how a reusable workflow finds its own code](architecture.md#how-a-reusable-workflow-finds-its-own-code).

## The command by itself

After signing in with `aws-actions/configure-aws-credentials`, run one step at a time: `sign-in`, `own`, `refusals` or `tasks`.

```bash
go run ./cmd/verify-deploy-role own
```

| Variable | For | Meaning |
| --- | --- | --- |
| `DEPLOY_ROLE` | Every step | The role's ARN. Each step checks the job is this role |
| `ROLE_SESSION` | Every step | The session name given to the sign-in action |
| `APPLICATION` | `own`, `refusals`, `tasks` | The application's name |
| `EXPECT_SIGN_IN`, `SIGN_IN_OUTCOME` | `sign-in` | What was expected (`allowed`, `refused` or `none`), and how the sign-in step ended |
| `RULE_PRIORITY` | `own`, `refusals` | A free priority on the shared listener |
| `DATABASE`, `IMAGE` | `tasks` | The database, and an image named by digest. Both are required |
| `ARCHITECTURE` | `tasks` | `ARM64` or `X86_64`. `X86_64` when empty |
