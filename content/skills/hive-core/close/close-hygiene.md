# Clean up and record pending work

Read for [cleanup](../../flow-close/SKILL.md#cleanup) and the [receipt](../../flow-close/SKILL.md#receipt).

## Clean up

For each resource, check [cleanup authority](close-cleanup.md) before stopping or removing it. Run [branch cleanup](../../flow-close/references/branch-cleanup.md) for Git resources, honoring earlier keep decisions. Retain the receipt and checkpoints for resumption. For each remote resource the work created, list its removal command and question. Removing that resource is a critical effect requiring the user's request.

## Pending work

A work item leaves something open on purpose when a task of its plan runs after the merge, such as a measurement over later CI runs, or a later phase of the same work waits. These are not:

- a promotion along the declared environments (the ticket's state records it), unless a plan task promotes the change;
- this close's own deferred steps, which [flow-close](../../flow-close/SKILL.md) records in the receipt;
- anything of an operational task;
- [independent follow-ups](../review/review-findings.md#independent-follow-ups), which stay in the receipt.

A promotion not yet made keeps no branch, worktree, process or support item.

At explicit close, in this order:

1. Search persistent memory, in the project «Persistent memory» names and with an explicit result limit, for `Pending:` records under `pending/` that name this work's ticket or `<work>`. Remove from each the items this work resolved, and soft-delete a record left with none with `engram delete <id>` using the ID the search returned, never `--hard`, which erases the record beyond recovery; this work's own record is the exception when item 2 rewrites it, and an abandoned work soft-deletes its own. Without Engram, use the host's memory, or say in the report that the entry could not be removed.
2. When this work leaves something open on purpose, write its own record under the topic `pending/<work>`, titled `Pending: <work>`, replacing any earlier content, with the `<work>` name of its plan file or, for a plan kept in the conversation, the ticket key or a short slug, as [plan record](../plan/plan-record.md#plan-file) names it. For each open item, state what remains, why, who owns it, and the tickets or conditions that unblock it. Comment the same items on the ticket, when there is one.
