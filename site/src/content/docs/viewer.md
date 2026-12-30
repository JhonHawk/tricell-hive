---
title: Viewer
description: Follow published work, inspect evidence, and manage the local viewer.
---

The local viewer shows the UI captures an agent publishes, with the iteration each one belongs to. A work can have several native producer sessions contributing to it; the viewer groups what they published. A producer's presence in the timeline does not prove that its host is still running. The viewer is separate from the host's native history and from Engram.

The [walkthrough](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/ui/walkthrough.md) shows images inline or links local files. Ask for the viewer to keep an iteration history. Build and Verify also publish when your project requires it or when continuing the same active viewer work. A screenshot or a demo alone stays local. Plan, research and before images stay out. Ticket and PR attachments have separate permissions. The agent opens the viewer only on request. To try the app itself choose [Open the browser](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/ui/browser-open.md). [Host activity](#host-observed-activity) is independent.

## Start and stop

Start the viewer explicitly with `hive view start`, then use `hive view open` to open it. Use `hive view status` to check the service and `hive view stop` to stop it. `hive view restart` stops it and starts it again on the same port with the same access token, so tabs already open keep working, for example after updating Hive; `hive view stop` followed by `hive view start` issues a new token, and open tabs then need `hive view open`. Retention is manual: stopping the service does not mean the stored timeline has been deleted.

Protocol 3 requires a fresh state directory when coming from an earlier storage format. For the timeline revision 3 update within protocol 3, update the CLI, viewer assets and server together, then reload the viewer. Keep a private backup of viewer state before the upgrade and retain it as evidence; the update preserves stored works and the publisher journal. A revision mismatch blocks timeline writes and asks for an update or reload. The [viewer publication procedure](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/ui/viewer.md) describes the producer's publication contract.

## Publish captures

When selected, the primary agent publishes each batch of captures of one screen with one command, `hive view work capture`. The agent supplies the commit, branch and base that produced the screen. An image without a matching commit stays local. The command opens the work and its stage when needed and numbers the iteration in the view's title: a later capture of the same screen supersedes the earlier view as `SCREEN · #2`, and the earlier one stays in the timeline. After a correction, only the screens it changed are captured again. By default the `hive` binary resolves the real native session from the host's session variable or from the map the session hook wrote, and rejects the command, writing nothing, when it cannot tell. At delivery, the agent keeps the work available for review, syncing its state when needed. When you explicitly request the close, the agent finishes the work with `hive view work close`, or leaves it in review, paused or awaiting validation with `hive view work sync` as its actual state requires. The exact options and the rules the agent follows are in the [viewer publication procedure](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/ui/viewer.md); `hive view work capture --help` lists the options.

Use `--key KEY --summary TEXT` with a fresh key for each new work. Reusing a key in the same session can update the original work even when the summary changes. To continue use `--work-id ID` with the original confirmed ID. The same key in another session can open a different work. A new producer in the registered project needs its own identity and an accepted join request. Only the lead may change stages or close the work. A terminal work stays closed. `hive view work list --project ROOT` finds works (each item gives its key, title, state and the binding project and state; `--full` adds the whole binding), and `hive view work show --work-id ID` shows their observed state.

The viewer still renders other published records, such as stages, tasks and Markdown documents, but agents no longer declare them. They remain available as advanced operations of the binary (`work open`, `sync`, `evidence`, `tasks`, `publish` and `contract`), for a person who wants them; `hive view work contract` is their reference.

### While the viewer is stopped

The agent never starts the viewer. When it is stopped, `capture` answers `queued`: the capture and its images are stored locally and sent, in order, by the originating session's next applicable command or hook once the viewer is running. The work, stage and iteration number are resolved when it is sent, so two captures of the same screen taken while the viewer was stopped still arrive as `#1` and `#2`. Keep the inputs until that batch is confirmed. A lost reply leaves the outcome unknown. Declining further uploads does not cancel an earlier queued capture, which a hook can still send. A queued handle is not a confirmed work ID. A capture that no longer applies is reported as rejected and does not overwrite what the viewer holds. Commands on different works do not block each other.

## Host-observed activity

When Hive is installed at user scope, each host reports its own session events to
the viewer through the `hive hook` command, silent except for host contracts, so the agent does not publish
them. The viewer stores them as **host-observed**, apart from what the agent
publishes, and shows **From host** (**Del host** in Spanish) on them.

- **Last host activity.** Every event moves the work's last host activity, which
  is separate from its last substantive activity. A session end only updates it:
  it does not close, pause or fail the work, and is not proof the process died.
- **Tasks.** On a host that reports its native task list (Claude Code, and
  OpenCode through its `todowrite` list), a work whose tasks the agent has not
  registered shows those tasks as host-observed, up to 50. Once the agent
  registers any task for the work, the host's list only updates last activity.
- **Limits.** Host events never start or complete a stage, give a reason, record
  an approval or validation, or close the work. Stages, reasons, documents,
  captures and validations stay with the agent.
- **Queue.** With the viewer stopped, hook events wait in a local queue and are
  sent, with a reconciliation from the host's session files, by the next hook run
  or semantic command once it is running. Hooks print nothing (Antigravity's print the small JSON reply `agy` requires, Codex's session start prints Hive's message formats, Claude Code's session start, Codex's first prompt and Grok's first tool call print your `HIVE.local.md` facts, and the question-tool hook of Claude Code and Codex denies a card out of format) and always exit
  successfully, so a failing viewer never disturbs the host.

What each host registers and its known limits:

| Host | What Hive installs | Limits |
| --- | --- | --- |
| Claude Code | Entries that call `hive hook` in `~/.claude/settings.json` (session start and end, prompts, subagents, native task created and completed; session start also adds your `HIVE.local.md` facts to the agent's context), plus one before the question tool that sends a card whose options lack the `A - (★)` labels back to the agent to fix. | Claude Code holds settings hooks in an untrusted folder until you accept its workspace trust. |
| Codex | Entries in `~/.codex/hooks.json` (session start and end, prompts, subagent start), plus one before `request_user_input` that sends a card whose options lack the `A - (★)` labels back to the agent to fix; session start also adds Hive's message formats as developer context, and the first prompt of a session adds your `HIVE.local.md` facts. | Hive never writes Codex's trust: approve the hook from `/hooks`, and again after a Hive update that changes it, which `hive update` and `hive apply` say; until then Codex skips it. The prompt hook's description changed when it began adding the facts, so expect that approval after updating. No native task events. |
| Grok Build | A second hook file, `~/.grok/hooks/hive-session-events.json`; it also adds your `HIVE.local.md` facts to the agent's context with the first tool call of a session. | Restart open sessions after installing. The facts arrive with the first tool call's results, so a session whose first batch of tools already edits gets them after it. No native task events. The reconciliation from session files reads both Grok layouts, 1.0.x and 2.x. |
| Cursor CLI | Entries in `~/.cursor/hooks.json`. | Verified only in the installed code; Cursor CLI's use of that file is not documented. No native task events. |
| Antigravity | A named hook `hive` in `~/.gemini/config/hooks.json` (session start, each prompt, and each turn end). | `agy` has no session-end event, so a turn end counts as activity and never closes the session. Observed with the `agy` CLI; sessions in the Antigravity App are not identified for the viewer. No native task events. |
| OpenCode | An event plugin, `hive-events.js`, in `~/.config/opencode/plugins/`. | It runs in a shared background service and passes the session explicitly. The optional context loader stays inactive. |
| Pi | An extension, `hive-events.ts`, in `~/.pi/agent/extensions/`. | No native task events. |

The hooks call the installed `hive` binary, so install from a built binary, not
`go run`. The facts above were read from documentation and installed code, not
from running agent sessions; the
[verification record](https://github.com/JhonHawk/tricell-hive/blob/master/_support/docs/architecture/host-session-events.md)
marks each one. If a hook is not installed, not approved or not yet running, the
agent can pass the host and session identity explicitly, as
[host session identity](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/ui/viewer/host-session-identity.md)
describes.

## Interface language

System labels use English by default and Spanish when the browser's primary language is Spanish (es or es-*). Other or unavailable languages fall back to English. The same rule applies to controls, accessible names, status labels and dates; the work does not store a language preference.

Stage names appear once in the browser's language. Task descriptions, custom activity titles, view titles, captions and published documents stay exactly as authored, so Spanish content can legitimately appear inside an English interface. The offline `hive view contract --full` catalog exposes the supported languages and reserved label keys.

## Follow a work

Within each project group, works are ordered by their last substantive work activity, with its local date and time shown alongside the state: In progress, In review, Awaiting validation, Paused, Finished or Failed. Renaming, pinning, archiving and restoring do not change that activity. Select a work to see its timeline in chronological order. Stages group their activity; **Go to current** takes you to the current stage. Open **Sessions** to see the participating producers and the lead. A producer can contribute without taking the lead; the browser can reassign the lead through the explicit **Reassign lead** dialog when recovery is needed, or `hive view work recover` can do it from the terminal.

Open **Tasks** in the horizontal toolbar for the global task list, which has entries when tasks were published with the advanced commands or reported by the host; each stage shows only its own task segments. The list shows published task states and their segments in each stage. A task can span stages: for example, seven tasks can have six segments completed in Build while the seventh has a completed Verification segment and a pending Delivery segment. Its overall state is not complete until its work is complete across its segments. Tasks with review content open a detail panel with **Summary**, **Evidence** and **History**. A task containing only a short description expands inline instead of opening an empty panel. Image, document, block and CI indicators are visible even while the task is collapsed. For a blocked task, **See how to unblock** opens its instructions, including the responsible person and the condition for resuming when published.

## Project groups and source

The sidebar groups registered roots that explicitly declare the same `project_name` in their root `.engram/config.json`. For example, a workspace and its API repository can both declare `example-project`: their works appear in one flat group, with the original workspace or repository shown beside each work's ticket and date. This reads the local configuration file; it does not require Engram to be installed or running. Names are compared exactly after trimming outer whitespace, including case.

When a registered worktree has been removed, its works can stay in the group of an available registered source with the same stored project identity and an unambiguous explicit name. Their original source remains visible. If no such source is available, or its names conflict, the viewer keeps the original group and notice.

Grouping is navigation only. Each work keeps its ID, links, original source, documents and collaboration permissions. The viewer does not infer membership from parent folders, matching `AGENTS.md` names or an Engram alias. A root without this configuration keeps its original project group. Adding `origin` to a repository that already has works gives its new works the remote as project identity, while earlier works keep the path: without a `project_name` they show in two groups. If a repository's `origin` later moves to another remote, its earlier works still load and `hive view status` names them, as `hive view start` does when it starts the viewer. Until the previous `origin` is restored, that repository can open no new work, reopen an earlier one, join one or send it host activity; within a minute of the restore, the notice clears. Changing or removing the name updates the grouping on the next refresh, including existing works; an invalid or unreadable configuration leaves works accessible in their original groups and shows a retryable notice.

Register a configured non-Git workspace directly with `hive view register --dir /path/to/workspace`. The directory itself must contain a valid `.engram/config.json` with a nonempty `project_name`; registration does not search its parents or register its children. Existing Git registration and registration from `_support/workspace` keep working. Repeating registration does not duplicate the root.

## Inspect evidence and documents

On desktop, the selected stage shows captures before its supporting report. Each view with a complete, unambiguous revision chain has its own row and current revision. A first capture of a different view does not replace it. Open a thumbnail to inspect that capture in its gallery, or open **History** to choose an earlier revision. **Show current** returns to the current revision of that same view. If no stage is in progress, the viewer shows the last available stage as context. If a stage has no captures, use the timeline to inspect its activity.

The gallery keeps the image you opened when a later revision arrives and signals an update for that view. A publication in a different view does not signal its replacement. Open the supporting report to inspect its own document chain; when an event has multiple document chains, select the chain before choosing a revision. An open document remains on its selected snapshot when a newer version arrives. Use **Show latest** where offered, or close and reopen it to see the latest revision.

References resolve to the current work's canonical records. **Published** preserves the context recorded at publication; **Current** shows the current record when it differs. The published context remains historical evidence rather than silently changing with the record.

## Read delivery checks

Open the CI detail for **Summary**, **Checks** and **Attempts**. The viewer displays published observations and the applicable attempt for each check; an unconfirmed required-check policy or observation remains unconfirmed. A later observation from an older attempt does not make the current attempt pass. Viewing this information does not rerun checks, and passing checks do not confirm integration or merge.

## Manage a work

On desktop, use **Archive** or **Restore** in the work header. **Actions** offers **Edit title**, pin or unpin, and **Delete from viewer**, which asks for separate confirmation. A finished, unpinned work is automatically archived two hours after its recorded closure; if that time cannot be established, it gets a full two-hour window from the first evaluation. Other states are not automatically archived. Archiving changes visibility only: use **Show archived** to find a work and **Restore** to bring it back. Pinning prevents automatic archival; unpinning uses the original deadline. A manual restore exempts that closure until the work is reopened and closed again. Reopening restores an automatically archived work, while a manually archived work stays archived. Manually archiving shows a temporary notification naming the archived work, with **Undo** to restore it. The notification hides after eight seconds or can be dismissed; navigating to another work does not make that work archived. Content retention is manual, with no age-based deletion or TTL setting. Deleting a session removes its stored timeline events and captures from the viewer; original project files are preserved. Each management action also has a command, `hive view work rename|archive|restore|pin|unpin|delete`; `delete` needs `--confirm` with the work ID. They act as the local viewer, distinct from the native producer's publication of work and evidence, and an agent runs them only when you ask for that action on a named work. For the agent's procedure, see [walkthrough](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/ui/walkthrough.md).
