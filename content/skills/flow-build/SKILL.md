---
name: flow-build
description: Implement or resume authorized work with or without a plan. Excludes research and planning alone.
---

# Implement authorized work

Read `stage.md` here at Build entry.

Apply the [verification floor](../hive-core/build/verification-floor.md) in every mode. Follow [checkpoint](../hive-core/plan/checkpoint.md) from entry. Use its [playbook](../hive-core/plan/proportionality.md#playbook) or select one if missing.

For explicit E2E work, read [coordination](references/e2e-coordination.md) before dispatch, and [execution record](../flow-plan/references/execution-record.md) for its multiunit checkpoint. When adding or changing project verification commands or feature coverage, read [project verification](../hive-core/build/project-verification.md).

For `ui-change` or a plan's `UI` section follow [UI decisions](../hive-core/ui/ui-plan.md). For `ui-change` without a plan, keep the decisions and sketches in the checkpoint.

For every screen edit check [example coverage](../hive-core/ui/ui-example.md#coverage) when an example applies. Read [UI verification](../hive-core/ui/ui-verification.md) for scope, [before captures](../hive-core/ui/before-captures.md) before the first edit and [walkthrough](../hive-core/ui/walkthrough.md#where-captures-go) before taking or showing captures.

At [direct entry](../hive-core/plan/proportionality.md#entry), even by command, check [when to plan](../hive-core/plan/proportionality.md#when-to-plan) unless a [plan](../flow-plan/SKILL.md#where-the-plan-lives) covers the scope. Check the [design offer](../hive-core/ui/design-stage.md) for an unplanned screen. Enter Plan when due before acting.

Before editing or operating, check dependencies and apply [what to ask](../hive-core/messages/questions.md#what-to-ask) to open choices. Reassess [scope changes](../hive-core/plan/scope-changes.md) before the affected step. For a change covered by a spec follow [plan record](../hive-core/plan/plan-record.md). Before using [shared resources](../hive-core/build/checks.md#shared-resources) check the actual assignment. For a boundary listed in global «Rule leaves» apply [security boundaries](../hive-core/build/security-boundaries.md) even without a commit. Hold the applicable [delivery and review round](../hive-core/git/delivery-ask.md) before editing. Identify any [external effects](../hive-core/plan/external-effects.md) before that round or, without one, before acting.

## Start the build

1. Start a plan file with `tasks.py <plan-file> status-set "In build"`. Resolve refusals first. For missing or stale review return to [Plan](../flow-plan/references/plan-review.md#evidence) with existing answers. Record entry and its authority in the checkpoint. On reentry or a new blocker follow [active Build](../hive-core/plan/checkpoint/resume.md#active-build). With a route, read [route](../flow-plan/references/route.md) and [waits](../hive-core/build/background-wait.md). Ask for each unmet prerequisite the user did not accept starting without, and start the tasks that do not need it; mark it done once confirmed, without writing a secret's value. Move the tracked ticket and write its business rules as [ticket state](../hive-core/tracker/ticket-state.md) and [business rules ticket](../hive-core/business/business-ticket.md) set. For a repository change, when delivery makes commits, work on a branch named by the repository's convention.

## Implementation

2. For each task:
   1. At the first task that depends on an unconfirmed verification prerequisite, check it before implementation, or as soon as it exists if the task supplies it. Implement the task, or delegate it as [delegation](../hive-core/delegation/delegation.md) sets.
   2. Run the task's [checks](../hive-core/build/checks.md). For work going to Verify, leave the [acceptance walk](../flow-verify/SKILL.md#acceptance-walk) and final captures to that stage, including on direct entry. Mark those observations pending. Before waiting follow [background waits](../hive-core/build/background-wait.md#background-waits).
   3. When delivery includes commits, enter [Git workflow](../git-workflow/SKILL.md) for pull requests and apply [git commit](../hive-core/git/git-commit.md) before staging or committing.
   4. Apply [task verification](#task-verification) before marking the task. When the work has a plan file, tick the task's boxes in it and add one line: done, its commit, and anything left unverified, including substitute-only checks and deployment criteria awaiting their walk, as [flow-plan](../flow-plan/SKILL.md#acceptance-criteria) sets.
      Use `python3 -I <flow-plan-dir>/scripts/tasks.py <plan-file> done T<n> --commit <sha> --unverified "<what>"` ([tasks](../flow-plan/scripts/tasks.py)), passing `none` as the commit when the delivery makes none and as the text when nothing stayed unverified, or write the line by hand when it cannot run; write one progress line in the message, such as `✓ T3 · 3/5 · export button`, which the script prints.

   Whenever one of these moments comes during a task, read its leaf:
   - before writing new code, apply [Reuse before writing](../hive-core/plan/reuse-before-writing.md) and [code principles](../hive-core/principles/index.md);
   - before the first edit of a defect fix, apply [defect fix](../hive-core/build/defect-fix.md);
   - before writing, changing or deleting a test and when a check fails, apply [Tests](../hive-core/build/tests.md);
   - before changing stored data, read [stored data](../hive-core/build/stored-data.md), and for a form or typed endpoint input apply [form validation](../hive-core/build/form-validation.md);
   - when a decision or an assumed rule changes a business rule, read [business rules](../hive-core/business/business-rules.md).

## Task verification

3. For each risky task (`Risk:` or, if absent, global «Proportionality»), with or without a plan file, brief one independent `hive-verify-task` child as [reviewer brief](../hive-core/delegation/reviewer-brief.md) sets. Check its evidence and address unmet criteria. Record any criterion lacking evidence or independent verification as unverified in the plan or message. If the candidate changes, have the verifier recheck affected criteria under [check reuse](../hive-core/build/checks.md#check-reuse).

## First view

4. For a new or rearranged screen, read [first view](references/first-view.md) at Build entry. Run tasks in dependency order. The reference sets when to show the render, ask or continue.

## Handoff

5. After all tasks, or on a route after all tasks preceding the next `flow-deploy` task, record each task's checks in the checkpoint; [local CI](../hive-core/build/checks.md#local-ci) waits for the push. Then:
   - for a repository candidate, continue into `flow-verify` as [same-turn continuations](../hive-core/messages/report-endings.md#same-turn-continuations) sets, with no next-step block: read its skill whole, then hand it the candidate and that evidence;
   - for a repository candidate, when the user asked to stop after build, end instead with the next-step block toward `flow-verify`; when they asked to skip verify, integrate as the delivery mode says and write the [delivery report](../hive-core/close/close-report.md#delivery);
   - for a mechanical change or [operation](../hive-core/plan/proportionality.md), complete the approved route if any, then give the [delivery report](../hive-core/close/close-report.md#delivery);
   - record principles that changed decisions or `none` in the current checkpoint and include them in the delivery report or handoff.

Repair the local environment the work needs within its assigned resources, such as regenerating a client or relinking isolated dependencies. For seeding read [test accounts](../hive-core/local/test-accounts.md) first. Report the repair and record verified machine facts as [local record](../hive-core/local/local-record.md) sets. Before naming, writing or running a local script, read [local script](../hive-core/local/local-script.md).

Between tasks continue with the next tool call. Follow [when to stop](../hive-core/build/background-wait.md#when-to-stop) without adding approvals.
