---
title: Deploy
description: Promote an integrated change through your environments and check what is actually being served.
---

Deploy is a stage of its own, after the change is integrated. One run can carry several tickets and moves them through the environments your repository declares in its `## Hive` section, one at a time and in order; each ticket moves in the tracker its key belongs to.

## When to use

Use Deploy when you ask to promote or deploy, or to promote the integrated fix of an urgent production defect, as [urgent fixes](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/flow-deploy/references/urgent-fixes.md) defines one. It starts from commits already on the base branch. A defect whose fix is not integrated yet goes first to [Hive mode](/flows/hive-mode/) while its cause is unknown, or to [Build](/flows/build/) once it is known.

Example requests:

```text wrap
Promote what is on development to the next environment and check it.
Deploy the fix for the checkout error to production now.
```

## What it asks

One authorization question per environment the run reaches, with production kept apart. Asking to promote to a named environment is itself the delivery choice; it covers production only when you name production. The production question also names the recovery action for each rollback trigger, so one answer covers what the agent may do if a signal fires. A review finding only you can settle is asked before the first deployment to production that carries it. When the promotion is a task of a plan, and the scope you approved in that plan's effects round names an environment or an effect, the agent does not ask for it again, production included when the scope's table carries a warning for that deployment and you did not keep it for its moment, which covers one deployment to production of the plan's candidate, or of the route step the warning names, and not a later fix, while a later fix of the same work reaches the earlier environments under the same answer, unless your project requires approving its exact versions; the agent reads that answer from the plan's `## Effects` section or its summary, as the [outside the repository reference](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/plan/external-effects.md) describes. A run that does not come from that plan, or that carries other work, asks as above, with production apart. When your project requires you to approve the exact versions, the agent asks that once per candidate, together with the activation; approving a plan's route does not approve them. If you told it to reach a later point without asking, such as leaving you only the traffic switch, those words approve the exact versions of the steps before it and putting them in place; in production that covers only a step it has checked changes nothing your users get, and it never approves in place of a reviewer. See [the objective rule](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/build/background-wait.md#the-users-objective). Publishing a release is a critical effect with its own question unless you asked for it or the scope you approved names it. A functional walk of the environment runs only when your project declares one, you ask for it or a step of the approved route is checked by using the product there, and the effects no approved scope covers are asked first. When it runs, it closes the acceptance criteria whose `Observed in:` place is that environment; when it does not, they are reported as not verified, and a criterion naming the environment does not ask for the walk. The walk uses the accounts and records that already exist there, found through your project's account index; it creates accounts or test data in that environment only when the scope you approved covers them, as the [test accounts rule](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/local/test-accounts.md) sets.

## What it produces

- A statement of the candidate, the environments in order and the tickets the run carries.
- A comparison of the candidate with its destination before you see the selection and again before activation. It includes changes delivered outside pull requests and accounts for squash commits and reversals. If the candidate changes, the agent checks what your approval still covers.
- A check of migrations, compatibility, recovery and the rollback triggers decided before any production deployment.
- The promotion itself, through a pull request between environment branches or through the mechanism your project documents. The [promotion path rule](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/git/promotion-path.md) says that changes reach an environment after the base only through the declared promotion path, and the [merge gate rule](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/git/merge-gate.md) sets the CI wait, the current-base check and the reviewer hold before a pull request merges.
- After each deployment, a check that the served version is the one you promoted and that the targets are healthy. A mismatch, an unfinished rollout or an error is reported as not verified, never as healthy.

During a rollout the agent monitors the original run. If the watch expires, it checks the run before proceeding. A stalled job alone gives it no permission to restart a service, switch environments or repeat the deployment.

When a deployment fails because of a defect, the fix goes through [Build](/flows/build/) and the run starts again with it.

## How it ends

The agent reports the delivery with the observed identity, health and functional acceptance for each environment, each as met, failed, blocked or not run. It lists remaining actions with owners and blockers, or says none remain. It reports skipped checks separately. [Close](/flows/close/) runs when you explicitly ask to close the work. The steps and checks are in the [flow-deploy skill](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/flow-deploy/SKILL.md) and its [deployment checks](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/flow-deploy/references/deployment-checks.md).

## What it does not do

- It does not commit, open pull requests for or merge the work itself; that belongs to the stage that integrates it, following [git-workflow](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/git-workflow/SKILL.md). It opens and merges only the promotion pull request when the environments are branches.
- It does not run a recovery action that neither your production answer nor the scope you approved covers; it reports the trigger and asks.
- It does not skip an environment in the chain.

## Related flows

- [Verify](/flows/verify/) integrates the candidate that Deploy promotes.
- [Close](/flows/close/) finishes the work after integration, when you ask for it; Deploy comes after integration.
- [Changes and loops](/flows/overview/) shows what happens when you add or remove tickets during a run.

## FAQ

### What about an urgent fix for production?
The fix enters the base branch and is promoted at once, in order. If the promotion would also carry work you are holding back, the agent stops and offers a hotfix branch only where your branch policy accepts it.

Source: [content/skills/flow-deploy/SKILL.md](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/flow-deploy/SKILL.md)
