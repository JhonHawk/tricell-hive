---
name: hive-mode
description: Investigate unresolved work, scope expansion, questions beyond a bounded lookup, reported failures, tickets, code audits, backlog, status and security advisories. Route specialized requests and changes outside direct Build entry.
---

# Settle what the user needs and pick the playbook

At entry, read `stage.md` in this skill's folder whole: it holds the leaves questions, report-endings, so a step that links one of them needs no new read until a compaction, after which read the packet again. A missing or cut packet follows the global guidance's «Rule leaves».

For an explicitly delegated E2E objective, read [coordination](../flow-build/references/e2e-coordination.md) before routing covered stages; a request here alone grants no build authority.

It edits no repository file and changes nothing in the tracker or shared data except through the work it hands to `flow-build`, a single action the user asks for, and [local write](../hive-core/local/local-write.md)'s writes. Follow-up questions keep it open and authorize nothing. For changed work apply [scope changes](../hive-core/plan/scope-changes.md) before acting. Use [external effects](../hive-core/plan/external-effects.md) for foreseeable writes before the first applicable round.

Before the first lookup, open [ticket status](playbooks/ticket-status.md) when the user asks for the project's status, its backlog, unfinished work or what to work on next, and [dependency security](playbooks/dependency-security.md) when they ask whether a published advisory, CVE or package compromise affects their repositories; each replaces the procedure below, including its ending. A request to audit, triage, group, deduplicate, consolidate or clean up the open tickets or the backlog, rather than report on them, goes to [audit-issues](../audit-issues/SKILL.md) in place of both ticket status and the procedure below. An audit of a codebase for what to improve, with no question to answer, follows [code audit](references/code-audit.md). A walkthrough or demo of a built interface goes to `flow-verify`, which follows its [walkthrough](../hive-core/ui/walkthrough.md) alone.

## Complete requests

0. When the request settles what changes the result, such as "add this user to the repository", [read the affected sources](#read-before-asking). Check access and assumptions. Skip clarification.
   - Route [deliverables, PR reviews and promotions](#pick-the-playbook) first. For repository edits, use [scope and route](#scope-and-route).
   - For an operation without a repository edit, check [when to plan](../hive-core/plan/proportionality.md#when-to-plan) for sessions, data and routes. For direct operations, apply effect permissions and [operational checks](../hive-core/build/verification-floor.md) before acting. For risky operations, run [task verification](../flow-build/SKILL.md#task-verification) before reporting.
   - A request whose deliverable is a design in Figma, such as replicating a screen, is not drawn here: check the connection as [design stage](../hive-core/ui/design-stage.md) sets, then continue into [create-design](../create-design/SKILL.md) in the same turn, which does not report the design done before the user approves it; without a connection, report it as the blocker.
   - A request to review a design someone already drew goes to its [review entry](../create-design/references/review.md) in the same turn.
   - A request whose deliverable is a requirement document, such as the PRD, the functional requirements or the business rules of a module or feature, or the validation of one someone else wrote, continues into [create-prd](../create-prd/SKILL.md) in the same turn, which reads the source and asks its own questions.
   - When one bounded lookup (as the global guidance's «Proportionality» defines it) answers a question, report the answer with its source and uncertainty, and stop.

## Read before asking

1. For an investigation beyond a bounded lookup, name the aspects, sources and delegated work before the first read. Check the relevant code, configuration, verified memory and ticket with its comments, even when a child reads it too.

## Restate the request

2. Identify the requested outcome, audience, reason and target. Name the [playbook](#pick-the-playbook) or say none fits. Surface conflicting requirements, false premises, cheaper paths and separate requests.
   - When the user selects two or more tickets to assess or work on, read [multi-ticket](references/multi-ticket.md).

## Clarify requirements

3. Apply [when to plan](../hive-core/plan/proportionality.md#when-to-plan) before asking. For an open question about what to build follow [questions](../hive-core/messages/questions.md). Leave design choices requiring Plan to that stage.

## Investigation

4. Investigate the open questions.
   - Use [delegation](../hive-core/delegation/delegation.md) to choose which aspects to assign to `hive-research` children. Ask for sources and a checkable summary. Do not repeat their investigation. Check the ticket, its comments and the sources below.
   - List tickets in the main thread as [ticket status](playbooks/ticket-status.md) step 1 sets. Before proposing a ticket, check for an existing one as [create-issue](../create-issue/SKILL.md) step 2 sets.
   - Name each system the decision touches and whether you searched it. Open the source of each claim that decides the answer; missing delivery evidence means delivery is not verified, not that it did not happen.

## Scope and route

5. Report the answer, evidence and uncertainties. Distinguish the user's request from your proposal. Then:
   - A ticket picked for research without a requested change ends, after «Assess a chosen ticket», as the ticket-assessment row of [report endings](../hive-core/messages/report-endings.md) sets, unless the design stage below sends it to its own next-step block. Every other analysis, explanation, review, diagnosis or assessment without a requested change ends as its analysis row sets.
   - For requested changes and operations, apply [when to plan](../hive-core/plan/proportionality.md#when-to-plan) and [same-turn continuations](../hive-core/messages/report-endings.md#same-turn-continuations), subject to the design stage below.
   - When the request's deliverable is a design in Figma or a requirement document, follow [complete requests](#complete-requests) even after clarification.
   - Otherwise, end with the route to `flow-plan` and its reason, unless the design stage below sends the work to its next-step block.

   Before offering Plan, Create design or Build or continuing into Build, estimate scope from the reads in one line so the user can narrow it. The line holds about how many files and which areas (for a chosen ticket, its complexity from «Assess a chosen ticket»), the playbook, and the stages and checks the guidance sends such work through, with a promotion only when the [draft plan](../flow-plan/SKILL.md#draft) adds one. Mark it an estimate, such as "Scope (estimate): ~42 files (contracts, runtime, tests, manual) · plan + per-task verification + review + UX review · PR and CI". After a scope cut, update the estimate. Offer the route if the action still needs authorization.

   **A screen to design.** Decide whether to offer [create-design](../create-design/SKILL.md) as [design stage](../hive-core/ui/design-stage.md) sets.

   Creating a ticket is a single action as [report endings](../hive-core/messages/report-endings.md) sets; once answered, it follows [create-issue](../create-issue/SKILL.md).

## Assess a chosen ticket

For a chosen ticket, read and follow [neighbor tickets](../hive-core/tracker/neighbor-tickets.md), then write the report in these blocks, in order, headed in the session language:

1. **Summary:** **impact** (what uses what it changes, found by searching its literal values and direct callers, and whether it touches production), **complexity** (the files, modules and contracts it changes), **dependencies** (the tickets it waits on or blocks, and each match that leaf classifies).
2. **Verdict:** ready or not, naming by number each check of the ready list of [ticket types](../create-issue/references/ticket-types.md) it fails with what is missing, each contradicting spec, and missing access or answers. A failed check or a contradicting spec means not ready.
3. **Proposed criteria**, when it has none.
4. **Decided**, as [questions](../hive-core/messages/questions.md) «Decide and list» sets; then the round with what a–f send.

Settle a not-ready ticket's scope here: the plan settles how, never what enters. Use [scope and route](#scope-and-route) here or, if asking, after the answers.

## Pick the playbook

Before choosing a route, use the [shared selection and local rows](../hive-core/plan/proportionality.md#playbook). Use the rows below for specialized work.

| Playbook | Work and what is specific to it |
| --- | --- |
| `hotfix` | a production defect that cannot wait: `flow-build` for the fix, `flow-verify`, then `flow-deploy` through [urgent fixes](../flow-deploy/references/urgent-fixes.md), which owns the definition, the mitigation rules, the hotfix branch and the postmortem. Each environment no approved scope covers asks its own authorization, and before each one the other commits it would carry are listed and asked about |
| `data-change` | stored data or a migration: [playbook](playbooks/data-change.md) |
| `dependency-security` | exposure to an advisory or package compromise: [playbook](playbooks/dependency-security.md). For package edits apply the global package check and the kind of change requested |
| `investigate` | a question, diagnosis, comparison, ticket assessment or audit: follow this skill through [scope and route](#scope-and-route), ending at the findings |
| `ticket-status` | status, backlog or what to take next: [playbook](playbooks/ticket-status.md) |
| `deliverable` | a document, report or design as the product, no code change: continue in the same turn into the skill for its kind ([complete requests](#complete-requests) for a Figma design, a design review or a requirement document; [create-report](../create-report/SKILL.md) for a quote, a status, delivery or audit report, an architecture document, an HTML report, printable paper, comparison, explainer, deck or documentation site; [create-issue](../create-issue/SKILL.md) for a ticket or a breakdown). No flow runs unless the user also asks for a repository change, and an approved requirement document that should become work goes to `flow-plan`. Findings stay in the conversation unless the user asks for a saved file, placed where [layout and retention](../project-layout/references/layout.md) sets |
| `pr-review-deploy` | a pull request review or a promotion: review the diff against its request and criteria as [reviewer brief](../hive-core/delegation/reviewer-brief.md) sets, judge the findings as [review findings](../hive-core/review/review-findings.md) sets, answer the pull request's comments and wait on its checks as [PR reviews](../hive-core/git/pr-reviews.md) and [merge gate](../hive-core/git/merge-gate.md) set; `flow-build` only for the blocking defects the work fixes; a promotion with no review needs only `flow-deploy` |
