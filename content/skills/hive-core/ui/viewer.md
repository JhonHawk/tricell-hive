# Viewer publication

Read when [the destination decision](walkthrough.md#where-captures-go) selects the viewer, before the first send, when the work or producer changes and after compaction. Publish only UI captures and their iterations. Do not declare tasks, documents, stages or reasons during the flow, run `hive view work contract` or replace host session hooks. Follow [resume](../plan/checkpoint/resume.md#attempts-and-resumption) for attempts and uncertain results.

## Authority

Never start or restart the viewer service. Use the manager's native identity. Omit `--host` and `--native-session-id` unless it reports missing or ambiguous identity, then follow [host session identity](viewer/host-session-identity.md). Never borrow or invent an identity.

For an existing work match the original `viewer_session_id`, source, work key, registered project and scope to the receipt and current work. Check live state on resumption, a change of producer or conflicting evidence, using the authenticated work and producer records. A queued handle is not a confirmed viewer ID. Confirm a nonterminal work and an accepted producer before continuing. Do not reopen a terminal work or create another to resolve missing access.

Another session needs its own real native identity, an explicit join request for that work in the same registered project and acceptance by its lead. A pending request grants no access. Only the lead can accept, transfer, change stage or close. This includes captures that would need to start, resume or reopen a stage. For reserved changes require a version-checked transfer to an accepted producer or [explicit local recovery](viewer-close.md#manage-a-work). Check the new authority before acting.

If the work, membership, destination or permission is unclear, the viewer is incompatible, or the needed action is unavailable, keep the files. Record what is pending and who can resolve it. Continue independent work. Send no substitute request. Do not disclose credentials, private data or access links.

## Publish captures

1. On the first publication of a new work use `--key KEY --summary TEXT`. Use the ticket key, otherwise the work folder name or a short descriptive key, and one paragraph describing the work. On an existing work use only `--work-id ID` for the destination. A new key-based open in another session can create a different work.
2. For each view or flow send one batch with that destination and `hive view work capture --stage build|verify --view-title SCREEN --image FILE[:caption] ...`. Use distinct titles for distinct views, the same title for a correction. A later iteration supersedes the earlier one. Keep the key, returned ID, source, last capture stage and receipt in the checkpoint and delivery receipt.
3. Check the command's receipt against the intended work and batch. A confirmed update is visible. `unchanged` confirms the same publication. Neither needs a separate read after each capture. A missing, uncertain or conflicting result proves no publication. Preserve the journal and follow the operation's recovery action within authority. A missing capture command requires a Hive upgrade.
4. A stopped or silent viewer can return `queued`. Record its operation ID and handle, keep inputs and report the pending send. Only the originating session's next applicable command or hook with a running viewer drains its queue. Preserve order and resolve the handle to the confirmed ID before handing off. Never resubmit a queued or uncertain batch, replay another producer's queue or treat a later success as its receipt. Report each `queue.rejected` with its reason and keep the files. Continue independent work.
