# Checkpoint

Read at the start of a build or verify, after a compaction, and when pausing.

Keep a checkpoint in the `## Checkpoint` section of the plan file with `tasks.py <plan-file> checkpoint` (flags in its `--help`), or by hand when it cannot run. On each update, including an attempt or receipt, pass one `--finding` per open finding. Omitting it clears the list. The checkpoint holds:

- the stage and step, the last commit, the open findings with their decision and the next action;
- each check recorded with its command, result and commit;
- the work's worktree when it has one (another session finds it with `git worktree list`).

When pausing, record with `--unwritten "<text>"` what no file holds yet, such as a decision or a next step known only to this session, and `--unwritten none` once it is written. Each time the flow reads a stage packet or a conditional leaf, record it with `--rules "<flow>/<packet>.md · extra: <leaf>"`, and each code principle that changed a decision with `--principles "<name>"`, or `--principles none`.

Without a plan file, update the active short record alone until completion or transfer. If there is none, a conversation plan, an [approved example](../../create-design/SKILL.md) or an [objective](../build/background-wait.md) uses a checkpoint named after the work in the host's temporary location. Write at entry and after each task. Include:

- the objective, decisions, criteria and pending task IDs;
- the viewer work key, the worktree's path and branch and the approved example's record, each if any;
- each resource the work created outside the repository with its location.

The checkpoint also names the work's `Playbook`, the `Playbook` field of the plan's header table or the `- Playbook: <kind>` line of a checkpoint file, which `flow-build` and `flow-verify` read at entry; [hive-mode](../../hive-mode/SKILL.md#pick-the-playbook) sets who writes it.

A host's native task list mirrors the tasks and is relisted after a compaction when the host does not show it; the current checkpoint governs. Tasks are never declared in the viewer.

Keep a durable short record when the next session would otherwise lack the checkpoint. Follow [resume](checkpoint/resume.md) before a handoff without a plan file or an action unsafe to repeat, when resuming, after compaction or when temporary state is lost. A request the history shows already done gets no second report.
