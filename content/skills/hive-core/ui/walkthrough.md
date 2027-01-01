# Show captures and walk an interface

Read before taking or showing UI captures, including a first render, and for a walkthrough or demo of a built interface. For delivery or close with captures use [viewer state](viewer-close.md).

## Where captures go

For new captures of a running interface, the coordinator uses [the local register](#record-a-revision) in the [work folder](../../project-layout/references/layout.md). Show current images inline when the host supports it, otherwise link local files. Name the view, state and revision. A child returns paths and observations to the coordinator and never publishes. Keep [before captures](before-captures.md) out of the viewer.

For Build, Verify or a requested walkthrough, the primary producer selects viewer publication only when the user asks for that destination, the project requires it, or the record identifies an existing viewer work to continue for this same scope. Confirm that continuation under [viewer authority](viewer.md#authority) before writing. A demo, a matching key, an old history or an available viewer alone selects nothing. Research and Plan do not publish.

With no such reason, stay local through delivery and close. Run no viewer command and create no viewer work, queue, sync, cleanup or pending item. Keep native host hooks independent. If the user declines a destination, stop new submissions and retries there. This does not cancel a queued batch. Identify any pending captures that the originating session's hook or next applicable command may still send. Preserve earlier publications and pending inputs. Report a conflicting obligation or unresolved prior operation separately.

For a selected destination follow [viewer publication](viewer.md) before the first send, on resumption and after compaction. Keep the viewer closed unless the user asks to open it. A viewer choice grants no other publication. Apply [PR captures](../../git-workflow/references/pr-captures.md) and [ticket evidence](../tracker/trackers.md) separately when those actions are due.

## Record a revision

For new work the coordinator alone writes the [captures.py](../scripts/walkthrough/captures.py) register. Give each producer a separate scratch destination. Collect paths and observations into the same unit, without separate Build, walk and UX galleries. Keep existing folders and design exports untouched. The command prefix is:

```sh
python3 -I <hive-core-dir>/scripts/walkthrough/captures.py --work WORK --unit UNIT --base BASE
```

- `WORK` is the real absolute path of the work folder. Give each PR or local delivery a distinct lowercase slug `UNIT`. Bind it to the full original base commit `BASE` and record the repository, branch pair, unit and build identity in the [checkpoint](../plan/checkpoint.md). Start a new unit if the comparison base changes. Within it, use one stable key per screen, region, state, platform, width and theme, such as `orders-filters-empty-web-1440-light`. Record one primary key in the checkpoint before capturing, based on the requested change and its usual presentation.
- Before dispatch, get each key's predecessor from the last receipt or `status --key KEY` (`none` for its first capture). Give the producer the keys, predecessors, build and existing references. Match returned results to those inputs and the observed states. Reuse matching images for checks on that build. The checks still run.
- Use a new private PNG in scratch (non-interlaced gray or RGB, 8 or 16 bits, optional alpha, up to 128 MiB encoded and decoded). Pass its real absolute path without links. Keep it until verified. Use the fallback below for other formats, no base commit or a system without exclusive rename and atomic exchange (macOS or Linux). Append `record --key KEY --revision BUILD --source FILE --role current --previous ID` to the prefix for a verified render. Use the actual immutable build identity. For an original use `--role before`, the base commit as revision and `--previous none`. For a failed current render use `--role failure`, omitting `--source` when there is no picture. For each invalidated but unattempted variant still displayed when a batch stops, record `--role failure` without `--source` against its current predecessor. This hides the stale copy and keeps the original. Distinguish unattempted keys from failed shots in the checkpoint. Use the pending receipt as predecessor on retry. Track missing originals and never-captured variants as gaps. Keep unaffected keys. A correct render showing a defect is evidence of that state. For a detail needed to show a defect use the affected region's own key and retain it as a reference. Keep the main view.
- Give the user `images/UNIT/current/` for the latest variants, with `before/` beside it. Use the returned immutable path and ID for a particular revision. For an approval, external reference, retained result or planned upload add `--reason approved|reference|retained|pending` at registration. For a later use run `protect --id ID --reason REASON` first. The register's own history is not an external reference. Use protected paths for viewer batches and ticket attachments too. Store the receipt with the reference.
- On interruption or conflict, check `status --key KEY` and the receipt before retrying. Do not relabel an older capture or replay a late result with a new predecessor. If identity, storage or the tool is unavailable, keep separate originals, mark coverage pending and skip removal. Organize, select and retire by metadata and file integrity alone. Send no images to a model for those operations. [Visual verification](ui-verification.md) still checks the rendered changes.

## Walk the interface

For a walkthrough, serve the candidate locally, as [Show it in the host's pane](#show-it-in-the-hosts-pane) sets when the session has that pane, or install and launch a native app on the assigned device or emulator as [Device tool](ui-verification/device-tool.md) sets, with seeded data of realistic volume and text length (stub data only for a build's first view, as [UI decisions](ui-plan.md) defines) and an account that reaches the changed screens, chosen after reading [test accounts](../local/test-accounts.md). Take the capture scope from [UI verification](ui-verification.md) and reuse existing evidence. Use [the selected destination](#where-captures-go), then give the user the Try it block the [verification floor](../build/verification-floor.md#what-the-report-carries) sets, with the observations and evidence paths. The calling flow owns its existing acceptance question and handles corrections; this reference adds only the option that [open the browser](browser-open.md) sets. On a correction, recapture the affected parts under the same view titles and identify the new revision.

## Keep the user's instance

This section applies from the first stop where the user reviews a served web app until the work's close. The user's instance is the server whose URL that stop's Try it block gives.

- It keeps that URL, port included, through every correction and into verify, because the browser ties to that origin what the user set up there, such as a sign-in, stored state or an API key restricted to that origin, and a new port loses it.
- Apply each correction to that instance: let a server that reloads on edit pick it up, or rebuild into the same build directory and restart it on the same port once the process listening on that port, which the work started, has stopped. A command that replaces the server, such as verify's preview of the production build after a build's development server, takes that port through its port option.
- When the host's own preview serves it, set the port in the launch configuration that preview reads, where the host reads one.
- When the port cannot be kept, because a process the work did not start holds it or the host's preview picks another, the stop says the port changed and gives the new URL.
- It calls the real services the project's local configuration names, so what the user tries is what its users get, except the stub data a build's first view uses while its endpoint does not exist yet, as [UI decisions](ui-plan.md) sets. A call the agent itself makes to a paid service stays an effect the [effects round](../plan/external-effects.md) asks.
- A build against a [local stand-in](../plan/external-facts.md#local-stand-in), the base revision for comparison, or any other variant serves the agent's checks and captures on a port of its own, which the Try it start does not name. It stops when those checks end, unless the user asks to try that view, as [The window](browser-open.md#the-window) sets; then it stops at the work's close.

## Show it in the host's pane

This section applies at a stop where the user reviews a served app, such as a build's first view, a walkthrough or a validation request with its Try it block, when this session's tools include a browser pane the user sees inside the host app, such as a desktop app's built-in browser. A terminal session has no such pane: the stop gives its URLs as links and offers the window of [open the browser](browser-open.md), which a stop with the pane offers too.

- Serve the candidate through the host's own preview mechanism when it has one, such as a launch configuration its preview tool starts, instead of a shell command, keeping the build or preview command the calling flow sets. The Try it block gives the URL and port the served instance reports, not a port `HIVE.local.md` records, since the host may pick a free port when it starts the instance; a port the host's preview picks is not a fact to record there. Once served, the instance keeps that port as [Keep the user's instance](#keep-the-users-instance) sets.
- Open each URL the stop names in that pane, visible to the user when the host keeps it in the background by default, and signed in as [Sign in for the user](#sign-in-for-the-user) sets. When the host reaches the pane only through its own browser subagent, open it through that subagent: it is the host's access to the pane, not a Hive child, so it does not count toward [delegation](../delegation/delegation.md).
- When opening fails, give the URLs as links and say why.

Automated checks, captures and children keep the tool [Browser tool](ui-verification.md#browser-tool) sets. [Close cleanup](../close/close-cleanup.md) sets what happens to a server the host's preview started.

## Sign in for the user

This section applies at a stop where the user reviews a served web app, such as a build's first view, a walkthrough or a validation request with its Try it block, when the Try it start shows a sign-in screen and the account the block names has a source for each factor in its index row, as [test accounts](../local/test-accounts.md) sets. Without such an account, the block gives the row and the user signs in.

- Before asking, sign in with that account as [Browser tool](ui-verification.md#browser-tool) sets, so its saved state is current, then close that session, so the window of [open the browser](browser-open.md) is the one browser holding the state; that window opens with it, past the sign-in screen.
- With the host's pane: when the account's password is a public local value the project documents, such as a seed password its `README.md` gives, sign in inside the pane through the host's browser tool, typing the second factor's code that [test accounts](../local/test-accounts.md) reads, and leave the pane on the Try it start; a real password never goes into a tool's input. Otherwise open the pane at its sign-in screen; the stop offers the window as [open the browser](browser-open.md) sets.
