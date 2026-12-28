# Checkpoint

Choose one source at Build or Verify entry. Reassess after each task, on a scope change or pause, before foreseeable context loss and before an action unsafe to repeat.

- Use the existing or [required plan file](../../flow-plan/SKILL.md#where-the-plan-lives) first. Otherwise keep any active short record.
- Without either, use the conversation and live state alone while the request, restrictions, state and next action are verifiable without inferring decisions or replaying effects. Keep the [playbook](proportionality.md#playbook) (even `none`), decisions, pending tasks and criteria, results and reproducible evidence there. Skip the temporary file.
- If any part is missing, or before losing context, changing writer or session, or taking an action unsafe to repeat, keep a [short record](checkpoint/resume.md#one-current-record) unless a plan file applies. Also retain a file for measurement cycles, verification contract paths, business rules, approved examples, original captures, resource ownership, branches to protect or results that cannot be reconstructed.

A flow change alone keeps the same source. Update it at entry and after each task. Mirror tasks in the host's native task list when available. After compaction restore a missing list from the reconciled checkpoint. Never declare tasks in the viewer. Follow [resume](checkpoint/resume.md) on transfer, interruption, compaction, loss of state, resumption or before an action unsafe to repeat. A request with a confirmed visible report gets no second report.

## Plan file

Update `## Checkpoint` with `tasks.py <plan-file> checkpoint` (`--help` for flags), by hand if unavailable. Keep stage, step, commit, worktree, findings with decisions, next action and each check's command, result and revision. Pass `--finding` for every open item on every write, even a receipt. Omission clears it. Record the resolution in evidence before dropping it. At pause keep unsaved decisions or steps in `--unwritten`, then `--unwritten none` once saved. Record principles that changed decisions with `--principles` or `--principles none`.

Record complete packet reads with `--rules "<flow>/<packet>.md"`, adding ` · extra: <leaf>` only for applicable extra leaves. Keep file paths read directly in `### Evidence` with `--check`, naming stage, task and revision. Never invent a packet for a partial or files-only read. Omit `--rules` to preserve a valid pointer for the same action. The writer accumulates packets and extras within a flow. To retire a stale pointer preserve its source in evidence, use `--rules none` and record any current complete packets on the next update.
