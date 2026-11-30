---
name: hive-mode
description: Settle what the user needs before any work and pick the playbook for its kind, then send it to flow-build or flow-plan, or answer a question, a reported failure or a ticket assessment. Use for every request to do work with no ready plan, an investigation one bounded lookup cannot answer, a failure reported without a fix request, a question whether or how to do work, assessing a ticket, auditing a codebase for what to improve, the project's status, backlog or what to work on next, and whether a published security advisory affects your repositories; not for a simple lookup.
---

# Settle what the user needs and pick the playbook

At entry, read `stage.md` in this skill's folder whole: it holds the leaves questions, report-endings, so a step that links one of them needs no new read until a compaction, after which read the packet again. If it is missing, read the linked leaves instead; if its last line is not its packet end line, read the rest; if a `## ` heading the end line names is missing, read that leaf; if the output says it was cut, read the linked leaves.

For an explicitly delegated E2E objective, read [coordination](../flow-build/references/e2e-coordination.md) before routing covered stages; a request here alone grants no build authority.

This skill settles what the work is and which playbook it follows; `flow-plan` settles how. It edits no repository file and changes nothing in the tracker or shared data except through the work it hands to `flow-build`, a single action the user asks for, and [local write](../hive-core/local/local-write.md)'s writes. Follow-up questions keep it open and authorize nothing.

Before step 1, open [ticket status](playbooks/ticket-status.md) when the user asks for the project's status, its backlog, unfinished work or what to work on next, and [dependency security](playbooks/dependency-security.md) when they ask whether a published advisory, CVE or package compromise affects their repositories; both replace steps 0 to 5 and end as they set. A request to audit, triage, group, deduplicate, consolidate or clean up the open tickets or the backlog, rather than report on them, goes to [audit-issues](../audit-issues/SKILL.md) instead of ticket status, and it replaces steps 0 to 5 too. An audit of a codebase for what to improve, with no question to answer, follows [code audit](references/code-audit.md). A walkthrough or demo of a built interface goes to `flow-verify`, which follows its [walkthrough](../hive-core/ui/walkthrough.md) alone.

0. **Complete request.** When the request already says everything that changes the result, such as "add this user to the repository", read what it touches (step 1), check that nothing blocks it, such as missing access or a false premise, and skip step 3's questions.
   - An action that changes no repository file is then done and reported under the global guidance's effect rules; a change to repository files takes step 5's route.
   - A request whose deliverable is a design in Figma, such as replicating a screen, is not drawn here: check the connection as [design stage](../hive-core/ui/design-stage.md) sets, then continue into [create-design](../create-design/SKILL.md) in the same turn, which does not report the design done before the user approves it; without a connection, report it as the blocker.
   - A request to review a design someone already drew goes to its [review entry](../create-design/references/review.md) in the same turn.
   - A request whose deliverable is a requirement document, such as the PRD, the functional requirements or the business rules of a module or feature, or the validation of one someone else wrote, continues into [create-prd](../create-prd/SKILL.md) in the same turn, which reads the source and asks its own questions.
   - When one bounded lookup (as the global guidance's «Proportionality» defines it) answers a question, report the answer with its source and uncertainty, and stop.
1. **Read before asking.** Before the first read, unless the reads fit one bounded lookup, write in the message the aspects the answer needs, the sources each takes and which go to a child under step 4. Then read the code, the ticket with its comments (also when a child reads it for you), and the configuration and verified memory the request touches; these reads count toward step 4's limits.
2. **Play the request back.** State in your words what the user wants, for whom and why, with what you found: a conflict, a false premise, a cheaper path, or that the request is really several. Name the playbook you pick, or that none fits ([Pick the playbook](#pick-the-playbook)).
3. **Ask what is missing.** When something that changes what gets built is still open, such as why now, what success looks like, what must not happen or what they already tried, ask an open question as [asking a round](../hive-core/messages/questions.md) sets. When they say to just guess, propose something concrete.
4. **Investigate what is unknown.**
   - Delegate to a `hive-research` child each aspect of step 1's list that needs more than 5 large reads, as the global guidance's «Proportionality» defines them, before reading it, and do not read in the main thread what a child covers; filtered reads do not count. When the main thread reaches its sixth large read on one aspect without its answer, stop and delegate what remains. Launch independent children side by side, briefed and awaited as [delegation](../hive-core/delegation/delegation.md) sets.
   - List tickets in the main thread as [ticket status](playbooks/ticket-status.md) step 1 sets. Before proposing a ticket, check for an existing one as [create-issue](../create-issue/SKILL.md) step 2 sets.
   - For a failure whose cause is not yet shown, check each plausible cause, in parallel when independent, and report the ones ruled out with their evidence. Name each system the decision touches and whether you searched it. Open the source of each claim that decides the answer; missing delivery evidence means delivery is not verified, not that it did not happen.
5. **Close the what.** Report the answer, its evidence and what remains uncertain, and play back what you understood, marking what the user said apart from what you propose. Then:
   - When the user picked a ticket for research without asking for a change, and the findings confirm work it asks for, end, after «Assess a chosen ticket», as the ticket-assessment row of [report endings](../hive-core/messages/report-endings.md) sets, unless the design stage below sends it to its own next-step block, and never continue into build in the same turn. Every other analysis, explanation, review, diagnosis or assessment without a requested change ends as [report endings](../hive-core/messages/report-endings.md) sets.
   - Apply [same-turn continuations](../hive-core/messages/report-endings.md#same-turn-continuations) to requested actions and small understood changes, subject to the design stage below.
   - When the request's deliverable is a design in Figma or a requirement document, continue as step 0 sets, whether or not step 3 asked questions.
   - Otherwise, end with the route to `flow-plan` and its reason, unless the design stage below sends the work to its next-step block.

   When this step ends with a route to `flow-plan`, `create-design` or `flow-build`, or continues into `flow-build`, write one line with the scope estimated from the reads, before the next-step block when there is one, so the user can narrow it. The line holds about how many files and which areas (for a chosen ticket, its complexity from «Assess a chosen ticket»), the playbook, and the stages and checks the guidance sends such work through, with a promotion only when the request asks for one. Mark it an estimate, such as "Scope (estimate): ~42 files (contracts, runtime, tests, manual) · plan + per-task verification + review + UX review · PR and CI". After a scope cut, update the estimate. Offer the route if the action still needs authorization.

   **A screen to design.** Decide whether to offer [create-design](../create-design/SKILL.md) as [design stage](../hive-core/ui/design-stage.md) sets.

   Creating a ticket is a single action, offered as a reply or asked, never part of a route; once answered, it follows [create-issue](../create-issue/SKILL.md). The user's reply authorizes only the flow it names, or the single action it answers.

## Assess a chosen ticket

For a chosen ticket, read and follow [neighbor tickets](../hive-core/tracker/neighbor-tickets.md), then write the report in these blocks, in order, headed in the session language:

1. **Summary:** **impact** (what uses what it changes, found by searching its literal values and direct callers, and whether it touches production), **complexity** (the files, modules and contracts it changes), **dependencies** (the tickets it waits on or blocks, and each match that leaf classifies).
2. **Verdict:** ready or not, naming by number each check of the ready list of [ticket types](../create-issue/references/ticket-types.md) it fails with what is missing, each contradicting spec, and missing access or answers. A failed check or a contradicting spec means not ready.
3. **Proposed criteria**, when it has none.
4. **Decided**, as [questions](../hive-core/messages/questions.md) «Decide and list» sets; then the card with what a–f send.

Settle a not-ready ticket's scope here: the plan settles how, never what enters. Step 5's ending closes this message when nothing is asked, else the one after the answers.

## Pick the playbook

A playbook orders the stages of a kind of work and names what is specific to it. Pick at most one and read its file in `playbooks/`, when it has one, before step 5's route, since a playbook can change the route; when none fits, or the work crosses two or more kinds of the table and no single kind covers most of the changes the request names, follow steps 0 to 5 and pick none. The stages read it from the `Playbook` record. Read a kind with a file in `playbooks/` from that file and any other from its row; every kind ends in `flow-close`.

| Playbook | Work and what is specific to it |
| --- | --- |
| `feature` | new behavior, no screen (a screen is `ui-change`): `flow-plan`, or `flow-build` for a small understood change; `flow-deploy` only when the user asks to promote |
| `ui-change` | a screen added or changed: [playbook](playbooks/ui-change.md) |
| `bugfix` | a defect to fix: `flow-build` for a small understood change, `flow-plan` when the fix touches a contract or stored data; read [defect fix](../hive-core/build/defect-fix.md) before the first edit. A cause in stored data continues as `data-change`; a restructuring the fix needs is a separate `refactor` |
| `hotfix` | a production defect that cannot wait: `flow-build` for the fix, `flow-verify`, then `flow-deploy` through [urgent fixes](../flow-deploy/references/urgent-fixes.md), which owns the definition, the mitigation rules, the hotfix branch and the postmortem. The delivery answer never covers a promotion: each environment asks its own authorization, and before each one the other commits it would carry are listed and asked about |
| `data-change` | stored data or a migration: [playbook](playbooks/data-change.md) |
| `dependency-security` | a dependency or a published advisory: [playbook](playbooks/dependency-security.md) |
| `infra-ci` | infrastructure, CI or tooling: `flow-plan`, `flow-build`, `flow-verify`, `flow-deploy` when the change reaches an environment; a mechanical change skips the plan and the dedicated review. Measure each outside fact read-only ([external facts](../hive-core/plan/external-facts.md)), plan each effect as the [effects round](../hive-core/plan/external-effects.md) sets, name the run of the changed pipeline as the place a criterion is observed, read [infrastructure naming](../hive-core/plan/infra-naming.md) before choosing or creating a resource or repository name, or when infrastructure code generates it, and read [security boundaries](../hive-core/build/security-boundaries.md) when the change touches secrets, permissions or dependencies |
| `investigate` | a question, diagnosis, comparison, ticket assessment or audit: this skill alone, whose steps 1 to 5 are the procedure; it changes no repository file, tracker or shared data and ends at its findings. A ticket for a finding is a single action offered at the end; a confirmed defect the user asks to fix is a handoff to `bugfix` |
| `ticket-status` | status, backlog or what to take next: [playbook](playbooks/ticket-status.md) |
| `deliverable` | a document, report or design as the product, no code change: continue in the same turn into the skill for its kind (step 0 for a Figma design, a design review or a requirement document; [create-report](../create-report/SKILL.md) for an HTML report, printable paper, comparison, explainer, deck or documentation site; [create-issue](../create-issue/SKILL.md) for a ticket or a breakdown). No flow runs unless the user also asks for a repository change, and an approved requirement document that should become work goes to `flow-plan`. Findings stay in the conversation unless the user asks for a saved file, placed where [layout and retention](../project-layout/references/layout.md) sets; publishing it is the user's choice |
| `pr-review-deploy` | a pull request review or a promotion: review the diff against its request and criteria as [reviewer brief](../hive-core/delegation/reviewer-brief.md) sets, judge the findings as [review findings](../hive-core/review/review-findings.md) sets, answer the pull request's comments and wait on its checks as [PR reviews](../hive-core/git/pr-reviews.md) and [merge gate](../hive-core/git/merge-gate.md) set; `flow-build` only for the blocking defects the work fixes; a promotion with no review needs only `flow-deploy` |
| `refactor` | restructuring that keeps behavior: [playbook](playbooks/refactor.md) |
| `perf` | a measured speed or size goal: [playbook](playbooks/perf.md) |

- **Changing playbook.** A switch, such as `investigate` to `bugfix` once the user asks for the fix of a confirmed defect, is a scope change stated with its class and destination in one line, as [scope changes](../hive-core/plan/scope-changes.md) sets; record the new playbook.
- **Record.** With a plan file, the flow that writes it records the name in the `Playbook` field of its header table. Without one, `flow-build` writes a `- Playbook: <kind>` line by hand in the work's checkpoint file ([checkpoint](../hive-core/plan/checkpoint.md)). Each later stage reads it from there.

Reply: ends as the row of [report endings](../hive-core/messages/report-endings.md) that fits the request: the analysis row, the ticket-assessment row, or [the next-step block](../hive-core/messages/report-endings.md#the-next-step-block) toward `flow-plan`, `create-design` or `flow-build`, with step 5's scope line before it.
