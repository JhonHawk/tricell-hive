---
name: flow-close
description: Close a work item and its session hygiene. Use when the user explicitly asks to close an identified work item, including an advance instruction scoped to that work or a sign-off such as "es todo", or asks for targeted hygiene. Cleans authorized resources and reports the outcome. For organizing existing docs or support material, use project-layout.
---

# Close a work item and the session

For an explicit close read `stage.md` here at entry.

[Close modes](../hive-core/close/close-modes.md) sets entry and scope. For explicit E2E work, read [coordination](../flow-build/references/e2e-coordination.md).

1. Identify the work from its delivery receipt or checkpoint, including an older pending-close record. Check recorded effects against current state. When resuming, resolving discrepancies or before an action unsafe to repeat, follow [resume](../hive-core/plan/checkpoint/resume.md). For PR images [read back the state and body](../git-workflow/references/pr-captures.md#read-back). For captures check [viewer state and input retention](../hive-core/ui/viewer-close.md) before cleanup. Leave the service running or stopped as found.
2. Apply any ticket, time, business rule or evidence effect still due under [ticket state](../hive-core/tracker/ticket-state.md), [trackers](../hive-core/tracker/trackers.md) and [business rules](../hive-core/business/business-rules.md).

## Support material

3. Before removal, check the [inventory](references/support-material.md), the checkpoint’s `Principles:` and each linked worktree’s [output receipt](references/branch-cleanup.md#generated-output) and [exception decisions](references/branch-cleanup.md#reviewed-exceptions).

## Cleanup

4. Apply [close hygiene](../hive-core/close/close-hygiene.md) within [cleanup authority](../hive-core/close/close-cleanup.md). For a pending decision follow [close endings](../hive-core/messages/report-endings.md#the-close-footer). Reconcile [independent follow-ups](../hive-core/review/review-findings.md#independent-follow-ups) against the receipt.

## Receipt

5. Update the receipt with what ran and remains, and write the close record to persistent memory, including [test account index rows](../hive-core/local/test-accounts.md), pending-work and repetition records as [close hygiene](../hive-core/close/close-hygiene.md#pending-work) and [repetitions](../hive-core/close/close-report.md#repetitions) set.

Reply: report as [close report](../hive-core/close/close-report.md#close-report) and [report endings](../hive-core/messages/report-endings.md) set.
