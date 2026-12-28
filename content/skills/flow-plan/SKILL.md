---
name: flow-plan
description: Compare approaches, settle decisions and define verifiable tasks when the user requests a plan or the shared planning conditions apply.
---

# Prepare an executable plan

At entry, read `stage.md` in this skill's folder whole: it holds the leaves verification-floor, tests, questions, delivery-ask, plan-handoff, so a step that links one of them needs no new read until a compaction, after which read the packet again. A missing or cut packet follows the global guidance's «Rule leaves».

For explicit E2E work, read [coordination](../flow-build/references/e2e-coordination.md) before defining units and grants. When planning project checks or affected feature coverage, read [project verification](../hive-core/build/project-verification.md).

For changed work, reassess [scope](../hive-core/plan/scope-changes.md). Preserve a requested planning stop. Before choosing an approach identify [external effects](../hive-core/plan/external-effects.md) and [shared resources](../hive-core/build/checks.md#shared-resources) the proposed checks require.

## Sources

1. Read the relevant sources. For a repository, read its code, `## Hive` settings (as [project settings](../hive-core/plan/project-settings.md) sets) and any applicable contract specs. For a change a spec describes, read [plan record](../hive-core/plan/plan-record.md), in a plan kept in the conversation too. Treat a ticket's proposed solution as a hypothesis. Verify it against the code. Before writing the tasks, search the literal name and callers of each contract, stored field, symbol or rule text the change alters: each consumer goes in a task's `Locations:` or, read and unaffected, in `## Verified context` with its search command (a conversation plan: in its summary). Record `git worktree list` and `git status` in the `Git` field for each repository. [Git workflow](../git-workflow/SKILL.md) step 3 governs placement. Read relevant repository gates, each `Verification:` tool and the tracker's states as external facts, «Verification lines» and the trackers leaf set.

## Approaches

2. Before listing tasks, ask the user to choose between two or three viable approaches in a separate round. Ground each in the project and explain its tradeoff. Recommend the earliest [reuse option](../hive-core/plan/reuse-before-writing.md) that works. If only one approach fits, explain why without a round. An approach whose code would call a paid external service, or one reached only after a promotion, follows [local stand-in](../hive-core/plan/external-facts.md#local-stand-in). Record the approaches in the plan's `## Design`. Then resolve with the user the other decisions that are theirs, asked as [questions](../hive-core/messages/questions.md) sets. A change to what a consumer of a public interface sends or receives is a contract change: decide in the plan whether it stays compatible. Read:
   - [route](references/route.md), before the approaches, when the user asks to deploy or names a place after the merge to the base branch, a criterion's `Observed in:` is reached only after that merge, or a task reads or changes an external system;
   - [verification floor](../hive-core/build/verification-floor.md) and [tests](../hive-core/build/tests.md) when choosing task checks;
   - [no test runner](../hive-core/build/tests-no-runner.md) and follow it when the repository has none and the change fixes a defect or changes consequential logic;
   - [form validation](../hive-core/build/form-validation.md) for a change that adds or changes a form field, or an endpoint input that a user types, and settle each field's limits before the plan is approved;
   - [UI decisions](../hive-core/ui/ui-plan.md) for a change to a screen, and settle them before the plan is approved;
   - [naming language](../hive-core/principles/naming-language.md) when the plan fixes a name the build will implement as written, before writing it in a decision, a criterion, the design or a task;
   - [infrastructure naming](../hive-core/plan/infra-naming.md) when the plan chooses or creates the name of an infrastructure resource or a repository, or existing infrastructure code generates it.

## Draft

3. Write the plan:
   1. Put it where [Where the plan lives](#where-the-plan-lives) sets, with acceptance criteria as [Acceptance criteria](#acceptance-criteria) sets and, when it has a plan file, as [plan record](../hive-core/plan/plan-record.md) sets.
   2. Write each task's `Verification:` line as [Verification lines](#verification-lines) sets.
   3. With a route, write its `## Route` and a promotion task for each deployment, even of an existing version. When the work ends at the merge to the base branch, the summary says in one line that the change waits for the grouped promotion.
   4. When the plan has a plan file, run the check of [Revise a plan in progress](../hive-core/plan/plan-record.md#revise-a-plan-in-progress) step 3 on it and fix each line it prints before review.

## Delivery questions

4. Launch [plan review](#plan-review) when applicable. Without waiting for it, ask the applicable [delivery questions](../hive-core/git/delivery-ask.md) and, when a route or task foresees external effects, the [effects round](../hive-core/plan/external-effects.md), with the route in its message.

## Plan review

5. For a saved plan, assign one independent `hive-review-plan` child. For changes in multiple repositories, use [one per repository](references/plan-review.md) within its cap. Brief each as [reviewer brief](../hive-core/delegation/reviewer-brief.md) sets, launch several together as [delegation](../hive-core/delegation/delegation.md#when-children-run-at-the-same-time) sets, and apply supported findings before handoff. Record any failure the build could introduce or missed consumer in a criterion, a `Locations:` entry or a `Verification:` line and name it in progress. Resolve decisions and findings affecting protection before implementation.

## Handoff

6. With a plan file, first run `tasks.py <plan-file> status-set "Ready for flow-build"`; a refusal names what to ask. Read and follow [plan handoff](references/plan-handoff.md). The work state saved when the plan is ready names this session's host, ID and first message on the ticket, as [time](../hive-core/tracker/trackers/time.md) sets.

## Acceptance criteria

Number them `AC1`, `AC2`…, one observable behavior each. Name for each the observation that would show it false, and check the current base. If establishing the baseline needs a project check, apply [Verification lines](#verification-lines); when deferred, confirm it before the first dependent edit. Rewrite or drop a criterion already met or merely restating the request. An observation of data, such as a count, a total, records or a generated file, names the expected value and a source that does not run the code under test, such as the seed or a database query. Every criterion appears in the `Closes:` line of at least one task, whose verification covers it or names the stage that reaches its place.

End each criterion with `Observed in: <place>` where its effect shows. For a project screen or API, a real local build with realistic seeded data qualifies. Dry runs and stand-ins for services the project does not own (mocks, stubs or emulators) support a task but never close criteria. Until observed there, keep the criterion in `Closes:` and report it unverified. Build checks an operation at its destination, even in QA or production. `flow-verify` checks the repository candidate. A deployment criterion tests the deployed product or infrastructure and requires the functional walk of `flow-deploy`. Name a deployed environment only for effects seen there alone. Naming it authorizes no walk.

## Verification lines

Give each task's path-specific check as a command and expected result. Reserve the full suite for the candidate. A walk needs no command.

Inspect scripts, runner configuration and relevant tests or imports. Correct a command with a missing prerequisite unless a task supplies it. Record the source and date of an observed failure or a pass valid under [Check reuse](../hive-core/build/checks.md#check-reuse). With no applicable observation, write `not measured`. Name the first task that runs the check and any uncertain prerequisite.

During planning, run a project check only when its result would change an unresolved design choice. State the choice, the smallest trial that distinguishes the options and which result favors each. Obtain the user's approval for that trial before running it. Keep the base checkout in place and exclude trials that change tracked files, a non-local database or shared, remote or external resources. Record what the trial actually demonstrated. A trial of a route's unknown is not a project check: [unknowns first](references/route.md#unknowns-first) sets when it runs.

When a revision changes a command, runner, dependency or imported module, reassess its evidence before the next review. Use inspection in Plan. In Build, rerun the changed check on the working tree once its prerequisites exist.

## Where the plan lives

Write the plan file, at the path [plan record](../hive-core/plan/plan-record.md) sets, when any of these holds:

- work waits on an external dependency or delegates implementation, excluding verification alone;
- the user asks for the file;
- there are multiple deliveries or repositories, or a handoff cannot capture the required order and recovery steps;
- the work involves designing a risky change (global «Proportionality»), including decisions on access or data recovery. Retain the file after choosing the approach because a risky design needs review even for one person in one session.

Otherwise keep the plan in the conversation. Write the file if a condition later applies. For continuity alone or checkpoint transfer, proceed as [resume](../hive-core/plan/checkpoint/resume.md) sets.

Reply: the summary and the ending [plan handoff](references/plan-handoff.md) sets, the next-step block or the continuation into `flow-build`.
