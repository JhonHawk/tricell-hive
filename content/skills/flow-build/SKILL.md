---
name: flow-build
description: Implement or resume authorized work with or without a plan. Excludes research and planning alone.
---

# Implement authorized work

At entry, read `stage.md` in this skill's folder whole: it holds the leaves verification-floor, checkpoint, checks, tests, reuse-before-writing, delegation, git-commit, so a step that links one of them needs no new read until a compaction, after which read the packet again. A missing or cut packet follows the global guidance's «Rule leaves».

Read the [verification floor](../hive-core/build/verification-floor.md) at the start: it sets what always runs for the change's kind, in every delivery mode. Keep a checkpoint as [checkpoint](../hive-core/plan/checkpoint.md) sets, written at the start and after each task, and resume from it after a compaction. Apply the recorded [playbook](../hive-core/plan/proportionality.md#playbook), selecting it at entry if missing.

For explicit E2E work, read [coordination](references/e2e-coordination.md) before dispatch, and [execution record](../flow-plan/references/execution-record.md) for its multiunit checkpoint. When adding or changing project verification commands or feature coverage, read [project verification](../hive-core/build/project-verification.md).

When the build captures an interface, the primary producer publishes the captures as [walkthrough](../hive-core/ui/walkthrough.md) sets, except the before captures; for a changed interface read [UI verification](../hive-core/ui/ui-verification.md) for capture scope, and [before captures](../hive-core/ui/before-captures.md) before the first edit.

For [direct entry](../hive-core/plan/proportionality.md#entry) or any other start without a [plan](../flow-plan/SKILL.md#where-the-plan-lives) covering the scope, apply [when to plan](../hive-core/plan/proportionality.md#when-to-plan), even for a direct command. For an unplanned screen, check the [design offer](../hive-core/ui/design-stage.md) first. If planning applies, enter `flow-plan` before acting. Before editing, check dependencies that could invalidate the work. Reassess [scope changes](../hive-core/plan/scope-changes.md) before the affected step. When the change touches what a spec under `<Specs>/specs/` describes, read [plan record](../hive-core/plan/plan-record.md). Without a plan, ask the delivery and review questions as [delivery questions](../hive-core/git/delivery-ask.md) sets before the first edit.

## Start the build

1. With a plan file, run `tasks.py <plan-file> status-set "In build"`; a refusal names what to ask first. With a route, read [route](../flow-plan/references/route.md) and [waits](../hive-core/build/background-wait.md). Ask for each unmet prerequisite the user did not accept starting without, and start the tasks that do not need it; mark it done once confirmed, without writing a secret's value. Move the tracked ticket and write its business rules as [ticket state](../hive-core/tracker/ticket-state.md) and [business rules ticket](../hive-core/business/business-ticket.md) set. For a repository change, when delivery makes commits, work on a branch named by the repository's convention.

## Implementation

2. For each task:
   1. At the first task that depends on an unconfirmed verification prerequisite, check it before implementation, or as soon as it exists if the task supplies it. Implement the task, or delegate it as [delegation](../hive-core/delegation/delegation.md) sets.
   2. Run the checks that cover the task, reading their results and ordering the reruns of a round of fixes as [check reuse](../hive-core/build/checks.md#check-reuse) sets.
   3. Commit a repository change when the delivery makes commits, reading [git commit](../hive-core/git/git-commit.md) before its first `git add`.
   4. Apply [task verification](#task-verification) before marking the task. When the work has a plan file, tick the task's boxes in it and add one line: done, its commit, and anything left unverified, including substitute-only checks and deployment criteria awaiting their walk, as [flow-plan](../flow-plan/SKILL.md#acceptance-criteria) sets.
      Use `python3 -I <flow-plan-dir>/scripts/tasks.py <plan-file> done T<n> --commit <sha> --unverified "<what>"` ([tasks](../flow-plan/scripts/tasks.py)), passing `none` as the commit when the delivery makes none and as the text when nothing stayed unverified, or write the line by hand when it cannot run; write one progress line in the message, such as `✓ T3 · 3/5 · export button`, which the script prints.

   Whenever one of these moments comes during a task, read its leaf:
   - before writing new code, apply [Reuse before writing](../hive-core/plan/reuse-before-writing.md) and [code principles](../hive-core/principles/index.md);
   - before the first edit of a defect fix, apply [defect fix](../hive-core/build/defect-fix.md);
   - before writing, changing or deleting a test and when a check fails, apply [Tests](../hive-core/build/tests.md);
   - before a task takes an effect on an external system, read the [effects round](../hive-core/plan/external-effects.md);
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
   - when a principle read from the code principles changes a decision, record it in the checkpoint as [checkpoint](../hive-core/plan/checkpoint.md) sets, and at this step record `none` when no line holds one, so the line survives a compaction;
   - carry that line into the [delivery report](../hive-core/close/close-report.md#delivery) when this flow owns delivery, or hand it to `flow-verify` otherwise.

Repairing the local environment the work needs, such as reinstalling or relinking dependencies, regenerating a client or seeding local data (read [test accounts](../hive-core/local/test-accounts.md) first when the data includes accounts), is part of the authorized work and needs no question: do it, name it in the final report, and record what it showed about this machine in `HIVE.local.md` as [local record](../hive-core/local/local-record.md) sets. Before naming, writing or running a local script for this machine, read [local script](../hive-core/local/local-script.md).

Between tasks, continue with the next tool call instead of ending the turn with a progress report; [when to stop](../hive-core/build/background-wait.md#when-to-stop) lists the only reasons to stop for the user. Record in the checkpoint each decision you take without asking, when you take it, and add no approval step of your own to the work.

Before a change to stored data, read [stored data](../hive-core/build/stored-data.md); when the change touches a boundary that [security boundaries](../hive-core/build/security-boundaries.md) lists, read that.
