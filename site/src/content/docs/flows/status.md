---
title: Status
description: See where the project stands, what is unfinished, and what to take next, without changing anything.
---

Status answers "where are we?" in one screen. The agent reads your tracker and Git, groups what it finds, and recommends what to take next.

## When it starts

Use Status when you ask for the project's status, its backlog, unfinished work, or what to work on next. It is the ticket-status playbook of [Hive mode](/flows/hive-mode/): ask for it in your own words, or type `/hive-mode status`; it has no command of its own.

```text wrap
What is the status of the project?
What should I take next?
```

To investigate one question or assess one ticket, use [Hive mode](/flows/hive-mode/) instead. To clean up the open tickets, closing the ones that no longer apply and grouping the related ones, ask for an audit of them, which the [audit-issues](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/audit-issues/SKILL.md) skill runs.

## What it asks you

Nothing. The report is never replaced by a question card, and the flow is read-only.

## What it reads

- The tickets in every non-terminal state, as short summaries.
- Unfinished local work: the current branch, uncommitted changes, branches not yet merged, worktrees, open pull requests, plan files under `workspace/` in any checkout or worktree whose `Status` is not `Completed`, and active short resume records in the main work folder. The agent checks conflicting records against their sources, receipts and live state. A newer note alone cannot settle a conflict.
- The work left open on purpose: the `Pending:` records [Close](/flows/close/) keeps in persistent memory, each marked ready to resume when everything that unblocks it is resolved. Status never deletes a record; a close does.
- The local Git history of each repository's base branch, without fetching, to measure its stability.

## What the report holds

One block, in this order:

1. A summary line: open tickets, how many wait for each promotion, how many are in progress. Under it, a stability line per repository for the last 90 days of its base branch:
   - **reverted after merge**: reverts of work that had already reached the base;
   - **rework**: fix integrations that change files another integration changed up to 7 days earlier, as a share of all integrations, beside the same share for the previous 90 days;
   - **in-branch** and **unresolved** reverts, counted apart: reverts of work that had not reached the base before its own integration, such as a revert inside the same branch or push, and reverts that name no commit Git can find.

   An integration is what reached the base in one go: a merge, a squashed pull request, or the direct commits one person pushed together, counted as a run of commits each within an hour of the one before, since Git keeps no record of pushes. For the same reason, a direct revert pushed within an hour of the commit it reverts counts as in-branch; `--full` lists each one. A rising rework share or any revert after merge says integrated work is being redone. When the history cannot be read, such as in a shallow clone, the line says it was not measured and why.
2. The tickets grouped by product module or by relation, never as a flat list.
3. The unfinished local work and the work left open on purpose, each item with the action it needs.
4. Numbered recommendations, ordered by priority: production bugs, then security or data integrity, then promotion blockers, then debt. A ticket another session has in progress is never recommended.

## How it ends

A plain status request ends with the recommendations. When you asked what to take next, the report ends with the recommended ticket and the command that assesses it, which starts [Hive mode](/flows/hive-mode/) for that ticket. Your reply is what starts it.

Source: [content/skills/hive-mode/SKILL.md](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-mode/SKILL.md)
