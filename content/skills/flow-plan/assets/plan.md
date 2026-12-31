# <TICKET, or the work name without a ticket> — <one-line title>

<!-- Template from flow-plan. Write the text and the headings in the session language; keep code, identifiers, the field `Review scope`, the task labels `**Closes:**`, `**Depends on:**`, `**Risk:**` and `**Execution:**`, and the headings `## Prerequisites`, `## Route`, `## Effects`, `## Business rules`, `## Delivery units`, `## Checkpoint` and `## Review status and progress` as they are, since the rules and `scripts/tasks.py` look for them. Name the first field `Status` and start its value with the phase; keep the field name and its values `Draft`, `Ready for flow-build`, `In build` and `Completed` in English whatever the session language, since `scripts/tasks.py status-set` writes them and the ticket-status playbook reads `Completed`. This file lives at `<support>/workspace/<YYYY-MM-DD>-<work>/<YYYY-MM-DD>-<work>.plan.md` and is never committed. Delete these comments and any section that does not apply. -->

| Field | Value |
| --- | --- |
| Status | <Draft · Ready for flow-build · In build · Completed> |
| Review scope | standard: <distinct short ASCII repository IDs separated by commas, or one work ID outside Git. Replace standard: with swarm: only in swarm mode> |
| Tracker | <ticket link · state · priority · related tickets, or none> |
| Git | <repository, base branch and commit, proposed branch; the worktrees, the branch and the changes not of this work that `git worktree list` and `git status` showed, with the date> |
| Playbook | <the playbook `hive-mode` opened, such as bugfix or feature, or none> |

## Decisions

<!-- One line per decision the user took, under its date: the decision ID and letter in bold, a dash, the question in plain words, and the answer and what it changes, such as "- **D62 B** — Who links each event to its stage? The server; the agent no longer declares it.". No line here or in any other section relies on an ID alone. An assumption reportable under «Decide and list» of the `questions` leaf goes here too, marked with the session language's word for "assumption" in place of the ID, with the alternative discarded; a business rule taken that way also gets its `assumption` line under `## Business rules`. -->

<date>
- **<D<n> letter>** — <question?> <answer and what it changes>.

## Business rules

<!-- One line per business rule the work adopts that its ticket and documentation did not state, and per rule a decision cancels, in the format the business-rules leaf sets; never delete a line. The ticket's control lines and the `card stale:` and `frame stale:` lines go here too. When the work adopts none, keep only the `None:` line; otherwise delete it. -->

None: the work adopts no business rule beyond what its ticket and documentation state.

rule: <the rule> · screen <name, or none> · <status> · found by <drawer | reviewer | research | plan | build | verify>

## Request

<The user's request, quoted. The ticket's acceptance criteria, quoted, with the date they were read. What the ticket leaves out of scope.>

## Objective

<What happens today, and what happens when the change is done. Any objective the user stated, quoted, or the answer that approved the route, with its date, as the waits leaf sets.>

## Scope and acceptance

<What is in scope and what is out of it.>

<!-- Format reminder, rule in the plan-record leaf, «Revise a plan in progress»: a revision marks the new decision or criterion with `**Replaces:** <old IDs>` on its line, and a dropped criterion keeps its line with `**Retired:** <reason>`. Both markers stay in English, whatever the session language, and so does `Observed in:`. -->

- AC1 — <one observable behavior> · false today because <the observation that shows it> · Observed in: <where its real effect shows>
- AC2 — <…>

## Prerequisites

<!-- What the build needs from outside the repository, such as an API key, an account, an access grant or data. Never write a secret's value: name where it is stored. With a route, `accepted:` and the ID of the user's answer, such as `D4`, marks one they chose to start without. When there are none, keep only the next line. -->

None: the build needs nothing from outside the repository.

- [ ] <what is needed> · owner: <who provides it> · needed by: <T<n>>

## Route

<!-- Only when the route reference of flow-plan applies; delete the section otherwise. Keep this heading and the field names in English: `scripts/tasks.py status-set` reads them. -->

**End point:** <where the result is real, with the observation that shows it>

- [ ] S1 — <the state once it is done> · on: <target> · permission: <none, or delivery and each scope of ## Effects by name, separated by commas> · unknown: <none, settled <date>, or T<n>> · check: <the observation that shows it, with the limit it accepts>
- After: <environment after the end point> · needs: <key, quota, migration, or nothing>

## Verified context

<What was read and observed before planning, with paths, commits and dates.>

<!-- One line per consumer of a contract, stored field, symbol or rule text the change alters that was read and is unaffected, as the Sources section of flow-plan sets; an affected consumer goes in a task's `Locations:` instead. -->

- <consumer, as path:line> · <the search command that found it> · read, unaffected · <date>

<!-- Only when the approach reads or changes an external system: one line per external fact, as the external-facts leaf sets; a fact no read-only read could show is written as not measured, with the task that meets it first. -->

- <external fact> · <read-only command or source> · <result, or not measured> · <date>

<!-- One line per command a task's `Verification:` line names, as flow-plan's Verification lines (`flow-plan/SKILL.md#verification-lines`) sets: the command, its result or not measured, and the date. -->

- <verification command> · <expected result> · <observed result and source, or not measured with the first task and any unresolved prerequisite> · <date>

## Effects

<!-- One line per scope asked in the plan's effects round. Keep this heading in English: flow-deploy looks for it. When the plan foresees no effect on an external system, keep only the `None:` line; otherwise delete it and keep one line per scope. Keep `warnings:`, `growth:` with `extend` or `stop`, `held:` with the warned effects the user keeps for their moment, and `answer:` with `approved`, `refused`, `delegated` (only under unattended delegation) or `unanswered`, in English: `scripts/tasks.py status-set` reads them. -->

None: the tasks take no effect on an external system.

- <scope> · target: <account, repository or environment> · includes: <kinds of action> · warnings: <each warned effect, or none> · held: <none, or each warned effect held> · ceiling: <amount, or 0> · growth: <extend or stop> · tasks: <T<n>> · answer: <approved, refused, delegated or unanswered, with the gate ID and letter when answered>

## Delivery

<The delivery mode, its validation stop when the work has a surface, and its endpoint. The code review mechanism. What this choice does not authorize. The public record the pull request body carries: objective, criteria with their evidence, decisions and the business-rule record.>

## Design

<!-- Only when there are design decisions to record; delete the section otherwise. -->

**Approaches.** <The approaches considered, their tradeoffs and the reason for the choice, including why only one fit when applicable. For an approach whose code calls a service the external-facts leaf's «Local stand-in» covers: the service, its price or not measured, the stand-in with its rung and price, and what it leaves unproven.>

**Decisions.** <Design choices affecting the result, their options and rationale. Contracts, data shapes, components and how they connect.>

**UI.** <Only for a change to a screen: the pattern, where each action goes and its weight, the states (loading, empty, error, permissions, invalid input), each field's limits and an ASCII sketch of the region, or the record of its approved example.>

**Copy.** <Only when the change adds or changes text people read: each text, in every language the product ships.>

**Impact.** <Whether the change touches production and who it reaches; what uses what changes is in `## Verified context` and the tasks' `Locations:`.>

**Recovery.** <How to undo the change, and what cannot be undone.>

## Tasks

<The base commit of each repository when the plan was written, and the branch. Which tasks run in the main thread or in children, and why.>

### T1 — <what it delivers>

- [ ] <the observable result of this task>

**Closes:** <AC<n>, …>

**Depends on:** <comma-separated task IDs such as T1, T2 or none, on one line without notes>

**Locations:** <files and packages it changes>

**Execution:** <main thread, or the role that runs it>

**Test approach:** <tdd · characterization · check, as the tests leaf `hive-core/build/tests.md` defines them; omit for a mechanical change>

**Risk:** <its risky-change categories from global «Proportionality», or none>

**Changes:** <what changes and what deliberately does not>

**Verification:** <the command or observation, and its expected result>

## Delivery units

<!-- Optional: keep this section only when the plan ships in two or more delivery units (PRs, commits to the base under direct-base, or candidates under hold); delete it otherwise. Boxes here belong to no task, so `scripts/tasks.py done` never ticks them; flow-verify ticks a box by hand when its check passes and records the result under `### Evidence`, not in the box. `n/a: <reason>` replaces the predicate of a box that does not apply. -->

### E1 — <PR, commit or candidate> · depends on: <E<m>, or none> · files: <paths>

- [ ] unit: <command>
- [ ] live: <scenario> · pass: <predicate>
- [ ] perf: <metric> · base: <measured value> · fail: <threshold>

## Verification and human review

| Check | When and where | Evidence | Authorization |
| --- | --- | --- | --- |
| Tests of each task | When the task closes, locally | The task's command passes | Covered by the implementation |
| Full suite | Right before each push, locally (at the end under `hold`) | <command> | Covered by the implementation |
| UI check | Final candidate, locally | <viewports, themes, reviewer> | Covered by the implementation |
| Code review | Final candidate, before the push or the validation stop | <mechanism, and its depth: none, one or two reviews> | The review answer |

<The human walk, when the delivery stops for validation: the stack to serve, the account, and the steps.>

## Checkpoint

<Written by `scripts/tasks.py checkpoint`: Updated, Stage, Last commit, Open findings, Next, Worktree when the work has one (`- Worktree: <path> · <branch>`), Unwritten at a pause (`--unwritten`), Rules with the stage packets read (`--rules`), Principles with the code principles that changed a decision (`--principles`), the `- Execution record:` link when an E2E execution exists, then `### Evidence` with checks, attempt IDs, results and question references as applicable.>

## Review status and progress

<Date — the plan review and what it changed. Then one line per task done: its commit and anything left unverified, and one line per progress event.>
