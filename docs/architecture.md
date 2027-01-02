# How it fits together

A caller's workflow names a reusable workflow here. The workflow runs an action, the action runs a Go command, and the command uses the packages.

```
caller's workflow            a few lines, pinned by commit SHA
  └─ reusable workflow       .github/workflows/verify-deploy-role.yml
       ├─ sign in to AWS     aws-actions/configure-aws-credentials
       └─ action             actions/verify-deploy-role, one step per subcommand
            └─ command       cmd/verify-deploy-role
                 ├─ contract   the foundation's names and parameters
                 ├─ signin     is the job the role it asked for?
                 ├─ workload   make one thing, remove it, report AWS's answer
                 ├─ images     push an image, and try what a push role must be refused
                 └─ gha        outputs, the job's summary, errors
```

`verify-push-role.yml` is the same shape, with the same action and command and other steps.

`go-checks` is simpler: a reusable workflow whose steps call Go's own tools.

## Rules the code follows

| Rule | Why |
| --- | --- |
| Logic is in Go, with tests. A workflow or action step is one line | A step can be read at a glance and its logic can be tested |
| AWS is reached through small interfaces with fakes | Every test runs without AWS. This repository's CI has no access to it |
| A command reads its inputs from the environment | Nothing here names an application, an account or an organization |
| The job signs in with AWS's own action | This repository doesn't handle a token or trade it for a role |
| Every step that reaches AWS first checks the job is the role it was given | A runner can have credentials of its own |
| A reusable workflow takes its runner as an input | The caller chooses; no vendor is named |
| Every action used is pinned by full commit SHA | A tag can be moved |

## How a reusable workflow finds its own code

`verify-deploy-role.yml` runs in the caller's job, where `uses: ./` means the caller's repository. So it checks out this repository at the commit the caller named, from `job.workflow_repository` and `job.workflow_sha`, and uses the action from that checkout.

A caller's token can read this repository because it is public.
