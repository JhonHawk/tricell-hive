---
name: flow-close
description: Close a work item and its session hygiene. Use when the user explicitly asks to close an identified work item, including an advance instruction scoped to that work, or asks for targeted hygiene. Cleans authorized resources and reports the outcome. For organizing existing docs or support material, use project-layout.
---

# Close a work item and the session

At entry, read `stage.md` in this skill's folder whole: it holds the leaves close-modes, ticket-state, close-hygiene, close-report, business-rules, support-material, so a step that links one of them needs no new read until a compaction, after which read the packet again. If it is missing, read the linked leaves instead; if its last line is not its packet end line, read the rest; if a `## ` heading the end line names is missing, read that leaf; if the output says it was cut, read the linked leaves.

[Close modes](../hive-core/close/close-modes.md) sets entry and scope. For explicit E2E work, read [coordination](../flow-build/references/e2e-coordination.md). For organizing existing material use [project-layout](../project-layout/SKILL.md).

1. Identify the work from its delivery receipt or checkpoint, including an older pending-close record. Verify its state and recorded effects. When it has captures, follow [close the viewer](../hive-core/ui/viewer-close.md) and read it back before cleanup. Do not start or stop the viewer service; if it is unavailable, preserve inputs and report the pending viewer action.
2. Apply any ticket, time, business rule or evidence effect still due under [ticket state](../hive-core/tracker/ticket-state.md), [trackers](../hive-core/tracker/trackers.md) and [business rules](../hive-core/business/business-rules.md). Keep paused and held evidence local as the tracker rule requires. Consult the receipt first and record each effect; do not repeat one already applied at delivery.
3. Inventory this work's support material as [support material](references/support-material.md) sets. Preserve the receipt, unique evidence and unintegrated work. Take the checkpoint's `Principles:` line before removing anything.
4. Clean this work's eligible resources and sweep earlier eligible merged branches in its repositories as [close hygiene](../hive-core/close/close-hygiene.md) and [close cleanup](../hive-core/close/close-cleanup.md) set. Keep items requiring the user with their questions.
5. Update the receipt with what ran and remains, and write the close record to persistent memory, including [test account index rows](../hive-core/local/test-accounts.md), pending-work and repetition records as [close hygiene](../hive-core/close/close-hygiene.md#pending-work) and [repetitions](../hive-core/close/close-report.md#repetitions) set.

Reply: report as [close report](../hive-core/close/close-report.md#close-report) and [report endings](../hive-core/messages/report-endings.md) set.
