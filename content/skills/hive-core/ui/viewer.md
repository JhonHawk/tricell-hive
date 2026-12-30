# Viewer publication

Read when [the destination decision](walkthrough.md#where-captures-go) selects the viewer, before the first send, when the work or producer changes and after compaction. Publish only UI captures and their iterations. Do not declare tasks, documents, stages or reasons during the flow, run `hive view work contract` or replace host session hooks. Follow [resume](../plan/checkpoint/resume.md#attempts-and-resumption) for attempts and uncertain results.

## Authority

Never start or restart the viewer service. Use the manager's native identity. Omit `--host` and `--native-session-id` unless it reports missing or ambiguous identity, then follow [host session identity](viewer/host-session-identity.md). Never borrow or invent an identity.

Before the first send, reconcile the scope with recorded work IDs, keys and pending attempts, including queued captures. Resolve any match by scope and ID. If the work might already exist, do not open another. A key reused in one native session can update the first work even with a different summary. The same key in another session can open a separate work.

For an existing work match the original `viewer_session_id`, source, work key, registered project and scope to the receipt and current work. Check live state on resumption, a change of producer or conflicting evidence, using the authenticated work and producer records. A queued handle is not a confirmed viewer ID. Confirm a nonterminal work and an accepted producer before continuing. Do not reopen a terminal work or create another to resolve missing access.

Another session needs its own real native identity, an explicit join request for that work in the same registered project and acceptance by its lead. A pending request grants no access. Only the lead can accept, transfer, change stage or close. This includes captures that would need to start, resume or reopen a stage. For reserved changes require a version-checked transfer to an accepted producer or [explicit local recovery](viewer-close.md#manage-a-work). Check the new authority before acting.

If the work, membership, destination or permission is unclear, the viewer is incompatible, or the needed action is unavailable, keep the files. Record what is pending and who can resolve it. Continue independent work. Send no substitute request. Do not disclose credentials, private data or access links.

## Publish captures

1. For a new work record a fresh key unique to that work before sending `--key KEY --summary TEXT`. Use a short scope name with a unique suffix and describe the work in one paragraph. Do not reuse a ticket key alone. For an existing work use only `--work-id ID` for the destination.
2. Match each batch to the build shown. Verify its commit, branch and base at capture time, including for a retained image. If no commit represents the rendered changes or the match is uncertain, keep the files local and report what is missing. Do not commit just to publish. Otherwise send one batch per view with that destination and `hive view work capture --candidate COMMIT --branch BRANCH --base BASE --stage build|verify --view-title SCREEN --image FILE[:caption] ...`. Use distinct titles for distinct views, the same title for a correction. A later iteration supersedes the earlier one. Keep the key, returned ID, source, candidate, last capture stage and receipt in the checkpoint and delivery receipt.
3. Check the command's receipt against the intended work and batch. A confirmed update is visible. `unchanged` confirms the same publication. Neither needs a separate read after each capture. If the receipt is missing, uncertain or conflicting, record an unknown outcome. The batch may already be visible. Preserve the inputs and journal and reconcile that attempt at its destination before any further action on it. A missing capture command requires a Hive upgrade.
4. A stopped or silent viewer can return `queued`. Record its operation ID and handle, keep inputs and report the pending send. Only the originating session's next applicable command or hook with a running viewer drains its queue. Preserve order and resolve the handle to the confirmed ID before handing off. Never resubmit a queued or uncertain batch, replay another producer's queue or treat a later success as its receipt. Report each `queue.rejected` with its reason and keep the files. Continue independent work.
