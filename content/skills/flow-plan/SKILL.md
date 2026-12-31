---
name: flow-plan
description: Compare approaches, settle decisions and define verifiable tasks when the user requests a plan or the shared planning conditions apply.
---

# Prepare an executable plan

For a plan read `stage.md` here before choosing the approach and checks.

For explicit E2E work, read [coordination](../flow-build/references/e2e-coordination.md) before defining units and grants. When planning project checks or affected feature coverage, read [project verification](../hive-core/build/project-verification.md).

For screens check the [design offer](../hive-core/ui/design-stage.md) before planning. For changed work, reassess [scope](../hive-core/plan/scope-changes.md). Preserve a requested planning stop. Before choosing an approach identify [external effects](../hive-core/plan/external-effects.md) and [shared resources](../hive-core/build/checks.md#shared-resources) the proposed checks require.

## Sources

1. Read the relevant sources. For a repository, read its code, `## Hive` settings (as [project settings](../hive-core/plan/project-settings.md) sets) and any applicable contract specs. For a change a spec describes, read [plan record](../hive-core/plan/plan-record.md), in a plan kept in the conversation too. Treat a ticket's proposed solution as a hypothesis. Verify it against the code. Before writing the tasks, search the literal name and callers of each contract, stored field, symbol or rule text the change alters: each consumer goes in a task's `Locations:` or, read and unaffected, in `## Verified context` with its search command (a conversation plan: in its summary). Record `git worktree list` and `git status` in the `Git` field for each repository. [Git workflow](../git-workflow/SKILL.md) step 3 governs placement. Read relevant repository gates, each `Verification:` tool and the tracker's states as external facts, «Verification lines» and the trackers leaf set.

## Approaches

2. Compare viable approaches against the project before listing tasks. Apply [what to ask](../hive-core/messages/questions.md#what-to-ask) to the differences. When the user must choose, group two or three options and their tradeoffs with other ready decisions. Explain a sole viable approach and ask any permission it still needs. Prefer the earliest [reuse option](../hive-core/plan/reuse-before-writing.md) that works. Record the approaches and rationale in `## Design`, even when only one fits. For a paid service or one reached only after promotion apply [local stand-in](../hive-core/plan/external-facts.md#local-stand-in). If a public interface changes what a consumer sends or receives, establish compatibility before committing to the approach. Read:
   - [route](references/route.md), before the approaches, when the user asks to deploy or names a place after the merge to the base branch, a criterion's `Observed in:` is reached only after that merge, or a task reads or changes an external system;
   - [verification floor](../hive-core/build/verification-floor.md) and [tests](../hive-core/build/tests.md) when choosing task checks;
   - [no test runner](../hive-core/build/tests-no-runner.md) and follow it when the repository has none and the change fixes a defect or changes consequential logic;
   - [form validation](../hive-core/build/form-validation.md) for a change that adds or changes a form field, or an endpoint input that a user types, and settle each field's limits before the plan is approved;
   - [UI decisions](../hive-core/ui/ui-plan.md) for a change to a screen, and settle them before the plan is approved;
   - [naming language](../hive-core/principles/naming-language.md) when the plan fixes a name the build will implement as written, before writing it in a decision, a criterion, the design or a task;
   - [infrastructure naming](../hive-core/plan/infra-naming.md) when the plan chooses or creates the name of an infrastructure resource or a repository, or existing infrastructure code generates it.

## Draft

3. Write the plan:
   1. Follow [location](#where-the-plan-lives), [acceptance criteria](#acceptance-criteria) and, for files, [plan record](../hive-core/plan/plan-record.md).
   2. Write each task's `Verification:` line as [Verification lines](#verification-lines) sets.
   3. Write `## Route` when applicable and one promotion task per deployment, even for existing versions. If work ends at base merge, summarize in one line that grouped promotion awaits.
   4. Before review, check the file and fix every error per [revision](../hive-core/plan/plan-record.md#revise-a-plan-in-progress) step 3.

## Delivery questions

4. Start [review](#plan-review) for saved plans. In parallel ask applicable [delivery questions](../hive-core/git/delivery-ask.md) and, for planned external effects, the [effects round](../hive-core/plan/external-effects.md) with the route.

## Plan review

5. For a saved plan, assign one independent `hive-review-plan` child. For multiple repositories, revisions or recovery follow [assignments and reuse](references/plan-review.md). Run `tasks.py <plan-file> review-id`, [brief](../hive-core/delegation/reviewer-brief.md) and [launch together](../hive-core/delegation/delegation.md#when-children-run-at-the-same-time). Hold edits as answers arrive. Sidebar approval cannot replace review. Inspect completed returns and settle findings. Before applying answers and fixes run `tasks.py <plan-file> review-record <id> --result repo=return-ref --resolution clean` (or `resolved:<ref>` to dispositions in progress). Apply supported findings before handoff. For delivery answers alone record the new ID with `--reuse repo=answers` instead of `--result`. Log missed consumers and possible failures in progress and a criterion, `Locations:` or `Verification:`. Resolve protection decisions and findings before implementation.

## Handoff

6. For a file require `tasks.py <plan-file> status-set "Ready for flow-build"` to succeed. Follow [plan handoff](references/plan-handoff.md). Save the host, session ID and first ticket message with the ready state per [time](../hive-core/tracker/trackers/time.md).

## Acceptance criteria

Number them `AC1`, `AC2`…, one observable behavior each. Name for each the observation that would show it false, and check the current base. If establishing the baseline needs a project check, apply [Verification lines](#verification-lines); when deferred, confirm it before the first dependent edit. Rewrite or drop a criterion already met or merely restating the request. An observation of data, such as a count, a total, records or a generated file, names the expected value and a source that does not run the code under test, such as the seed or a database query. Every criterion appears in the `Closes:` line of at least one task, whose verification covers it or names the stage that reaches its place.

End each criterion with `Observed in: <place>` where its effect shows. For a project screen or API, a real local build with realistic seeded data qualifies. Dry runs and stand-ins for services the project does not own (mocks, stubs or emulators) support a task but never close criteria. Until observed there, keep the criterion in `Closes:` and report it unverified. Build checks an operation at its destination, even in QA or production. `flow-verify` checks the repository candidate. A deployment criterion tests the deployed product or infrastructure and requires the functional walk of `flow-deploy`. Name a deployed environment only for effects seen there alone. Naming it authorizes no walk.

## Verification lines

Give each task's path-specific check as a command and expected result. Reserve the full suite for the candidate. For one over 10 minutes read [long checks](../hive-core/build/checks.md#long-checks). A walk needs no command.

Inspect scripts, runner configuration and relevant tests or imports. Correct a command with a missing prerequisite unless a task supplies it. Record the source and date of an observed failure or a pass valid under [Check reuse](../hive-core/build/checks.md#check-reuse). With no applicable observation, write `not measured`. Name the first task that runs the check and any uncertain prerequisite.

During planning, run a project check only when its result would change an unresolved design choice. State the choice, the smallest trial that distinguishes the options and which result favors each. Obtain the user's approval for that trial before running it. Keep the base checkout in place and exclude trials that change tracked files, a non-local database or shared, remote or external resources. Record what the trial actually demonstrated. A trial of a route's unknown is not a project check: [unknowns first](references/route.md#unknowns-first) sets when it runs.

When a revision changes a command, runner, dependency or imported module, reassess its evidence before the next review. Use inspection in Plan. In Build, rerun the changed check on the working tree once its prerequisites exist.

## Where the plan lives

Write the plan file, at the path [plan record](../hive-core/plan/plan-record.md) sets, when any of these holds:

- work waits on an external dependency or delegates implementation, excluding verification alone;
- the user asks for the file;
- there are multiple deliveries or repositories, or a handoff cannot capture the required order and recovery steps;
- the work involves designing a risky change (global «Proportionality»), including decisions on access or data recovery. Retain the file after choosing the approach because a risky design needs review even for one person in one session.

Otherwise keep the plan in the conversation. Write the file if a condition later applies. For continuity alone use [checkpoint](../hive-core/plan/checkpoint.md).

Reply: the summary and the ending [plan handoff](references/plan-handoff.md) sets, the next-step block or the continuation into `flow-build`.
