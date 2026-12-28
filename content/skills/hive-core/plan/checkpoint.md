# Checkpoint

Read at the start of a build or verify, after a compaction, and when pausing.

Keep a checkpoint in the `## Checkpoint` section of the plan file with `tasks.py <plan-file> checkpoint` (flags in its `--help`), or by hand when it cannot run. On each update, including an attempt or receipt, pass one `--finding` per open finding. Omitting it clears the list. The checkpoint holds:

- the stage and step, the last commit, the open findings with their decision and the next action;
- each check recorded with its command, result and commit;
- the work's worktree when it has one (another session finds it with `git worktree list`).

When pausing, record with `--unwritten "<text>"` what no file holds yet, such as a decision or a next step known only to this session, and `--unwritten none` once it is written. Record each code principle that changed a decision with `--principles "<name>"`, or `--principles none`.

Record complete packet reads with `--rules "<flow>/<packet>.md"`, adding ` · extra: <leaf>` only for applicable extra leaves. Keep file paths read directly in `### Evidence` with `--check`, naming stage, task and revision. Never invent a packet for a partial or files-only read. Omit `--rules` to preserve a valid pointer for the same action. The writer accumulates packets and extras within a flow. To retire a stale pointer preserve its source in evidence, use `--rules none` and record any current complete packets on the next update.

Without a plan file, update the active short record alone until completion or transfer. If there is none, Build (including direct entry), a conversation plan, an [approved example](../../create-design/SKILL.md) or an [objective](../build/background-wait.md) uses a checkpoint named after the work in the host's temporary location. Write at entry and after each task. Include:

- the objective, decisions, criteria and pending task IDs;
- the viewer work key, the worktree's path and branch and the approved example's record, each if any;
- each resource the work created outside the repository with its location.

The plan writer records the [playbook](proportionality.md#playbook) in the header's `Playbook` field. Without a plan file, Build writes `- Playbook: <kind>` in the checkpoint at entry, including `none`.

A host's native task list mirrors the tasks and is relisted after a compaction when the host does not show it; the current checkpoint governs. Tasks are never declared in the viewer.

Keep a durable short record when the next session would otherwise lack the checkpoint. Follow [resume](checkpoint/resume.md) before a handoff without a plan file or an action unsafe to repeat, when resuming, after compaction or when temporary state is lost. A request the history shows already done gets no second report.
