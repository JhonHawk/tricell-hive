# Close and manage a viewer work

Read when delivering or closing a work with captures, or managing a viewer work. Closing starts on an explicit request for the work; managing a viewer work is when the user asks to rename, archive, restore, pin or delete one.

## Close and input hygiene

At explicit close, identify the work by the key in its receipt or checkpoint. For integrated or abandoned work run `hive view work close --outcome completed|abandoned --reason TEXT`. For work that waits, run `hive view work sync --stage STAGE --state in_review|paused|awaiting_validation --reason TEXT` with the stage of its last capture: `in_review` for an open PR awaiting merge or a human reviewer, `paused` for a pause or hold, and `awaiting_validation` only while validation is actually pending. Pass the recorded viewer work ID with `--work-id ID` to close, sync and show. If the ID is missing or the current session is not an accepted producer, keep the inputs and record the viewer operation as pending for an authorized producer. Never borrow the previous producer's identity. Read the work back and do not close an already closed work again or infer close from a document's status. Keep the readback and receipts. Remove disposable capture inputs only after readback confirms the work, no capture reply is `queued`, and [artifact retention](../../project-layout/references/layout.md#retain-evidence) permits it.

At delivery keep the viewer work active, or sync it to `in_review` for ready or `paused` for hold. Delivery does not close it or start its automatic archive retention. Associate every capture and sync with the identified work; closing one work must leave other works intact.

## Manage a work

Rename, archive, restore, pin, unpin and delete run in the authenticated viewer or through `hive view work <action>`, which acts as `local_viewer` and takes no identity flags. Run one only when the user asks for that action on a named work, once per request. `delete` removes the work and its evidence: ask it as a critical effect every time, even when the user named the work (the one exception to the global guidance's «unless the user asks for it on a named target»), and pass `--confirm` with the same work ID. Use `local_viewer` in no publication command, and expose no viewer credentials or access fragments in evidence.
