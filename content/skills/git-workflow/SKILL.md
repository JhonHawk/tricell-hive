---
name: git-workflow
description: Prepare an authorized Git delivery while preserving unrelated work, following repository conventions, and verifying the resulting local or remote state. Use when the work includes creating a Git branch, worktree, commit, push, pull request, or merge, or verifying one of those effects.
---

# Deliver an authorized Git change

For pull request delivery read `stage.md` here before the first applicable commit, validation or publication step. For status, placement or another delivery use only the links at the actions you take.

Global «Scope and authorization» and «Delivery» authorize effects. For E2E assignments, read [coordination](../flow-build/references/e2e-coordination.md) before Git actions.

**State read.** Where a step below reads Git or pull-request state, run `python3 -I <git-workflow-dir>/scripts/git_state.py --base <base>` ([state](scripts/git_state.py)); it prints that step's facts as JSON, and a `<list>_omitted` field counts the reviews or comments the default summary left out: when one is above 0, read the full lists with `--full` before deciding that every comment is answered. When it is missing or exits 2, run the step's own commands; when it exits 1, read each field that holds `error`, and a pull request marked unavailable, with those commands. After a failed fetch it compares nothing, and neither do you until a fetch succeeds. It decides nothing: which commits are this work's, which account is a bot and whether a thread still applies stay with the steps below.

1. **Read the repository.** Read its documented conventions for branches, commits, pull requests, review and merges, and the current branch, upstream, remotes, and staged and unstaged changes. Name the paths that belong to this delivery; everything else, another person's staged changes included, is preserved. Without conventions, `type/short-slug` branches and Conventional Commits with an optional scope are the defaults; they require no branch or commit by themselves.
2. **Analyze the situation before acting.** When another session works in the same checkout, as commits or changes you did not make that appear during the work show, never switch, reset or delete its branch; ask about a worktree as step 3 sets. When the conventions and the state you read do not settle a Git choice, such as which branch to work on, whether to create a branch, how to split the commits, what to do with commits or changes you did not make, or how to resolve a diverged branch, a conflict or a rejected push, ask before acting, as [questions](../hive-core/messages/questions.md) sets; on an approved [route](../flow-plan/references/route.md), take the recommended option and list it, except on commits or changes you did not make.
3. **Choose where to work.** Create a worktree the user asked for in authorized build work (not a question). At the base or on this work's branch, with no tracked changes you did not make, work in place, branching when the delivery commits. Otherwise it is the user's decision whether to create a worktree: ask before any branch or switch, naming what you saw, unless the session already works in one; on an approved route create it and list it, and unattended work decides it to keep working ([step 5](../unattended-delegation/SKILL.md)). A child never creates one, and isolating a child in one is creating one. It goes in the host's native worktree location, or an asked path when that is missing or unverified; inside the repository, add it to `$(git rev-parse --git-common-dir)/info/exclude`. Name it in the checkpoint and report; [branch cleanup](../flow-close/references/branch-cleanup.md) removes it with its branch.
4. **Commit.** Apply [publication text](../hive-core/git/git-commit.md#publication-text) before drafting a commit or pull request, including review comments and replies. Follow [git commit](../hive-core/git/git-commit.md) before staging or committing.
5. **Let hooks run,** as [git commit](../hive-core/git/git-commit.md) sets.

For a publishing delivery check [foreign commits](../hive-core/git/foreign-commits.md) before validation or push and before merge or a `ready` stop.

## Publication

6. **Push and open the pull request.** Before the push, ensure passing evidence covers the repository's CI jobs, as [local CI](../hive-core/build/checks.md#local-ci) sets. Before a Git action that triggers CI, review, preview, deployment or merge, read that automation: resolve an effect the authorization does not cover first, and never change automation settings to avoid one. Under `ready`, when that automation would merge the pull request, such as once its checks pass, ask before opening it. A review grant does not authorize autofix writes, a push or a merge.
   The pull request body is the work's public record, since the plan file stays local. It states:
   - the objective and the problem;
   - the resulting behavior;
   - the checks run;
   - the dedicated review with its mechanism and the commit it reviewed;
   - what stayed unverified;
   - the assumptions the result relies on;
   - with a plan, each acceptance criterion `AC<n>` with its recorded evidence, any task the user accepted unverified, the decisions taken, and the business-rule record (the plan's `## Business rules` lines, or that there are none);
   - whether a revert fully undoes the merge or an effect would remain, such as migrated data, a published contract or a released version, and what a wrong change would affect.

   When the repository has a pull request template, fill it instead of a blank body. On GitHub it is a `pull_request_template` file, in any letter case and with an extension such as `.md` or `.txt`, in the root, `docs/` or `.github/`, or a file in a `PULL_REQUEST_TEMPLATE/` folder there; with none, the owner's `.github` repository may hold a default. On another forge, use the location its documentation gives. Keep the template's headings, checklists and required fields, put each item above under the heading that asks for it, and the rest under a heading of their own at the end. Tick a checklist item only when a check this work ran shows it, and list each unticked one under what stayed unverified. When several templates exist and the conventions do not name one, take the one whose file name names the change's kind, such as `bugfix.md` for a fix, else the first by name, and name the one taken in the body.

   When the verification produced captures, add them as [pull request captures](references/pr-captures.md) sets. When a review runs on the pull request after it opens, add its result and reviewed commit to the body.
7. **Wait for CI and answer reviewers.** After the push, follow [merge gate](../hive-core/git/merge-gate.md) before watching CI and [PR reviews](../hive-core/git/pr-reviews.md) once CI finishes or no checks apply.
8. **Merge.** Apply [merge gate](../hive-core/git/merge-gate.md) before merging or stopping in `ready`. Before a push, merge or branch on an environment branch after the base, read [promotion path](../hive-core/git/promotion-path.md).
9. **Verify each effect.** After each authorized action, check the resulting state instead of the command's intent: the commit and its diff, the remote branch after a push, the pull request, its checks and its merge state. When `gh` fails with a GraphQL rate-limit error, read the pull request and its checks through REST, as the state read does (`gh api repos/<owner>/<repo>/pulls/<n>` and `.../commits/<sha>/check-runs`), once per check and not in a loop, since REST has its own limit, and wait for CI as [merge gate](../hive-core/git/merge-gate.md) sets. After a merge or a push to the base, check the CI it triggered there as that leaf sets. Carry what you observed, the checks omitted and the steps left to the flow that owns the [delivery report](../hive-core/close/close-report.md#delivery). A commit or push before the agreed result, such as one before a validation stop, ends its message with the state verified.
10. **Deliver.** After verifying the agreed result, follow [delivery](../hive-core/close/close-report.md#delivery). When another flow called Git, hand it the evidence and let it write the single report.
