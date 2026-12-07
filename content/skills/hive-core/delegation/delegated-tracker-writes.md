# Delegated tracker writes

Read before three or more tracker writes decided at one moment, in any flow, before [delegation](delegation.md), such as at [breakdown](../../create-issue/references/breakdown.md) «Writes» or [audit-issues](../../audit-issues/SKILL.md) step 7. It is the one exception to the global guidance's «Scope and authorization» rule that children do not write trackers. The child carries out writes the main thread already decided and decides none, so the authority stays with the main thread while the tracker's full responses, which reached about 780 tokens per created Linear ticket in the sessions issue #289 measured, stay out of its context.

## When it applies

- The main thread has decided a batch of three or more tracker writes at one moment, such as an approved set of tickets. One write is one call that creates, edits, relates, moves, comments on or closes an item. A batch of one or two writes stays in the main thread. A covered batch goes to a child even when no reason of [delegation](delegation.md) applies.
- It does not cover reads by listing, which [ticket status](../../hive-mode/playbooks/ticket-status.md) caps, nor the writes another rule gives the main thread by name: those the global guidance's «Scope and authorization» grants a work item, which [ticket state](../tracker/ticket-state.md) times (its tickets' moves, time, evidence comment and attachments, and the comment on what it leaves open), its business rules ([ticket write](../business/business-ticket.md)) and a comment on a neighbor ticket ([neighbor tickets](../tracker/neighbor-tickets.md)). A set's closes, moves and their comments, such as those of audit-issues step 7, are covered.

## The brief

The child is the host's generic child, since every Hive role excludes tracker writes. Its brief gives:

- each write whole, in the order to make them, as the main thread decided it: the tracker and project, the item's type, title, body and fields, and the target of an edit, relation, move, comment or close. A write may cite the id an earlier write of the same batch returns, by its position, such as "the parent created by write 1"; nothing else is left open;
- the file that sets how to write in that tracker: the calling skill's own, such as create-issue's [trackers](../../create-issue/references/trackers.md) or audit-issues' [tracker writes](../../audit-issues/references/tracker-writes.md), otherwise [trackers](../tracker/trackers.md), and the fields its read-back compares;
- the rules of «What the child does» below, word for word.

## What the child does

- The child decides nothing: it changes no text, adds or drops no field, picks no tracker, project, state or label, and makes no write the brief does not list.
- It makes one write at a time, in the brief's order, never in parallel, and reads each item back, comparing the fields the brief names for its read-back.
- When a write fails, or its result or read-back cannot be read, or a read-back differs, it stops: it writes nothing more, deletes nothing, does not retry, with the same text or another, and returns the error with the ids already written.
- When it cannot reach the tracker's tool or credentials, it says so before the first write and writes nothing.
- It returns only each write's id and link, in the brief's order, and the error that stopped it, if any; never the tracker's responses.

## What the main thread does

- It checks the returned ids with one read of the batch's items, in any state, that returns the fewest fields the route [trackers](../tracker/trackers.md) sets allows, ideally the id, title, state and link, and compares them with what it decided: a returned id is evidence only once that read shows it. The other fields rest on the child's read-back. A difference, in that read or in the child's read-back, is a failed write, handled as a stop below.
- It adds the links to its message. After a stop, it continues as the calling flow sets for a failed write, such as [breakdown](../../create-issue/references/breakdown.md) «Writes» steps 4 and 5. When the host has no generic child, or the child could not reach the tracker, the main thread makes the writes itself.
