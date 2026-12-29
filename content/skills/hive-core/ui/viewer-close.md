# Close local captures and manage a viewer work

Read at delivery or explicit close with captures, or to manage a named viewer work. Check [where captures go](walkthrough.md#where-captures-go) first. Local evidence follows [retention](../../project-layout/references/layout.md#retain-evidence), including the separate rule for registered units. The viewer operations apply only to a recorded viewer work or an explicit management request.

## Unused drafts

Only at the requested close of a confirmed integrated work, reconcile the exact [unit and originals](walkthrough.md#record-a-revision) with the checkpoint, approvals, user selections, failures, pending operations and references in reports, [merged PR](../../git-workflow/references/pr-captures.md#read-back), ticket and [viewer](#close-and-input-hygiene) if used. Protect referenced IDs before cleanup. Uncertain ownership, missing evidence, pending work or an incomplete reference check means keep the unit.

Use the register prefix with `prune` for a count and snapshot (`--full` lists eligible IDs). A failed head keeps the whole unit. Match the IDs and exclusions to the checked references. Apply only that preview with `prune --snapshot SNAPSHOT --requested-close --integrated --references-checked --apply`. If the inventory changes, recheck references and preview again. The flags record checks and grant no permission. Record the result. Preserve the rest of the unit, including current and before files. Do not use this path for older material or delete unrecognized files by hand.

## Close and input hygiene

Before a viewer action check [authority](viewer.md#authority) and the recorded operation. With no confirmed ID, a pending or uncertain upload, a terminal work, or missing authority, preserve inputs. Report only actual unresolved operations with their owner and blocker. Do not repeat a completed action.

At delivery keep the identified work active for review, or sync it to `in_review` for ready or `paused` for hold. Delivery starts no archive timer. Only at explicit close of integrated or abandoned work run `hive view work close --work-id ID --outcome completed|abandoned --reason TEXT`. A document's status cannot close a work.

For waiting work at explicit close or a delivery sync use `hive view work sync --work-id ID --stage STAGE --state in_review|paused|awaiting_validation --reason TEXT` at the last capture stage. Use `in_review` for an open PR awaiting merge or human review, `paused` for pause or hold and `awaiting_validation` only for pending validation.

Confirm changes from the receipt and read back the identified work with `hive view work show --work-id ID`. Keep the result. Before removing a disposable input at authorized cleanup verify the committed state and version, revision and artifact IDs, hashes and sizes through authenticated readback. Require confirmation of that exact upload and [retention](../../project-layout/references/layout.md#retain-evidence) allowing removal. Preserve originals without a confirmed replacement, unique evidence, history, other works and every failed or uncertain input.

## Manage a work

Only on the user's explicit instruction to recover a named pending request in the same project, use `hive view work recover --work-id ID --request-id REQUEST --reason TEXT`. This local action accepts that request and assigns the lead at the expected version. Verify its receipt, audit and resulting membership. Do not infer abandonment or grant publication rights to the local actor.

Rename, archive, restore, pin, unpin and delete run in the authenticated viewer or through `hive view work <action>`, which acts as `local_viewer` and takes no identity flags. Run one only when the user asks for that action on a named work, once per request. `delete` removes the work and its evidence: ask it as a critical effect every time, even when the user named the work (an exception to the global guidance's «unless the user asks for it on a named target»), and pass `--confirm` with the same work ID. Use `local_viewer` in no publication command, and expose no viewer credentials or access fragments in evidence.
