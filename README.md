<div align="center">

<img src=".github/assets/banner.png" alt="Hive" width="720">

<p><strong>Portable guidance for deliberate work with coding agents.</strong></p>
<p>Clarify the request. Preserve the project. Verify the result.</p>

<p>
<a href="https://hive.tricell.tech/">Docs</a> ·
<a href="#get-started">Get started</a> ·
<a href="#a-workflow-with-room-for-judgment">Workflow</a> ·
<a href="#hosts">Hosts</a> ·
<a href="#for-ai-agents">For AI agents</a> ·
<a href="#documentation">Documentation</a>
</p>

</div>

Hive brings shared working practices to **Claude Code, Codex, Grok Build, Pi,
OpenCode V2, Cursor CLI, and Antigravity**. It supplies guidance, activity skills, specialist
role definitions, and a manager that installs them in the host's native locations.
Each CLI keeps its own model loop, authentication, tools, permissions, and history.

The global core keeps essential boundaries and points to canonical skill
references before the action that needs them. Reporting applies to findings,
explanations and messages with external links or IDs; greetings and short direct
answers need no reference read. Questions, delegation, artifact details and project
settings have explicit read conditions. Installing a reference makes it available, not necessarily read
or followed. This organization does not establish reliability for any model family.

**Entry, playbooks and rule leaves.** A fully specified local change can start in
[Build](content/skills/flow-build/SKILL.md) under the [entry criteria](content/skills/hive-core/plan/proportionality.md#entry).
[Hive mode](content/skills/hive-mode/SKILL.md) investigates unresolved requests.
Both use the [same selection criteria](content/skills/hive-core/plan/proportionality.md#playbook). The
rules that apply at one moment, such as staging a commit, moving a ticket or asking a
round of questions, live in small files called rule leaves, stored as `content/skills/hive-core/<domain>/<name>.md`, one folder per domain. The
[shared guidance](content/guidance/global.md) links rules that apply across activities.
Each flow and role links the other rules at the action that needs them. Read a leaf
as a file at that point. The leaves belong to
one hidden skill, `hive-core`, marked `disable-model-invocation: true`, which Claude
Code reads; for Codex the manager generates a hidden-skill policy file,
`agents/openai.yaml`, beside that skill; Antigravity lists the skill in its catalog
with a one-line description. For the other hosts no hiding mechanism is verified, so
they may list it. An update retires the earlier one-skill-per-leaf folders, the earlier `references/` folder of `hive-core` and the earlier principle skills. A leaf installed is not proof that a session
read it; `go run ./tests/pilot --audit-session` checks, for a real session, that the
leaf of a commit, a ticket move or a question card was read before that action.
Code principles follow the same pattern: the hidden
[principles index](content/skills/hive-core/principles/index.md) lists each
principle with the moment it applies, and the visible
[`hive-typescript`](content/skills/hive-typescript/SKILL.md) skill covers `.ts` and `.tsx` files, and the
[Go principle](content/skills/hive-core/principles/go.md) covers `.go` files; the agent reads each when a description or the index sends it there, not automatically.
The guidance is written for Claude Opus 5.6 and OpenAI gpt-6.2-sol, the writing target of the
[support floor](_support/docs/harness-engineering/model-floor.md); failures observed one tier above
(Fable 5.2, gpt-6.3-astra), one tier below (Sonnet 5.6, gpt-6.1-terra) and on Grok 4.7 also count toward corrections.

OpenCode V2 also receives an **optional, inactive context loader** at user scope in
`<OpenCodeHome>/hive/context-loader/{index.js,context-loader.json}`, outside
auto-discovered `plugins/`, with no `package.json`.
When explicitly activated, it supplies a generated snapshot of the fixed reference
for `hive-review-plan` and `hive-review-harness`, not other roles or main-thread
questions. It reads no reference files or metadata during requests. Updating the
snapshot requires manager regeneration and plugin reload; editing an installed
Markdown file alone does not refresh it. Activate only the installed `hive/context-loader` directory, not the repository's editorial template. It changes
neither permissions nor models and does not enforce behavior. Manual activation,
deactivation and removal prerequisites are in the
[loader contract](_support/docs/architecture/deployment-manager.md#optional-opencode-context-loader).
New offline packages use manifest version 2 and require the accompanying manager;
older managers that accept only version 1 cannot verify them.

Use it to investigate an uncertain request, plan a consequential change, or carry
an understood task through implementation and verification—with clear boundaries
between what was requested, what was authorized, and what was demonstrated.

> **Version 0.12.0 · Start well-defined edits directly, approve a layout before reuse, and see the latest capture of each view**
> Each release sets [VERSION](VERSION) to its product version; between releases,
> `development` carries `dev`. Packages for macOS Apple
> Silicon and Linux arm64/amd64 are published on
> [GitHub Releases](https://github.com/JhonHawk/tricell-hive/releases). See the
> [changelog](CHANGELOG.md) for what this release contains.

## Why Hive

- **Start at the right depth.** A question can end with an answer. A clarification
  can lead straight to implementation. Plan makes tradeoffs, dependencies and
  recovery steps explicit before work starts.
- **Make handoffs useful.** Specialist roles receive a bounded task, owned paths,
  relevant context, and evidence to return. Implementation, review, and
  verification have separate responsibilities.
- **Keep decisions connected to evidence.** Requirements and the pull request
  body preserve context; findings distinguish observed results from assumptions and
  unfinished work.
- **Manage guidance without replacing the host.** Installation previews affected
  destinations, checks ownership and drift, preserves user content outside managed
  resources, and supports diagnosis and recovery.

## Get started

Install your coding CLI separately first; Hive neither installs CLI executables
nor authenticates providers. Close affected CLI sessions before installing and
start new ones afterward. The one-line installation is the recommended route;
the release package and the source checkout are alternatives.

### One-line installation (recommended)

On **macOS Apple Silicon** or **Linux (arm64/amd64)**, in a terminal:

```sh
curl -fsSL https://hive.tricell.tech/install.sh | sh
```

It asks which hosts to install and confirms before it writes.

- **Preview first:** append `-s -- --dry-run`. No host changes; the package is
  still downloaded; behavior depends on the selected package version.
- **Pick a release or hosts:** append `-s -- --version 0.12.0 --hosts claude,codex`.
- **Afterwards:** packages with the new update protocol register
  `~/.local/bin/hive` as the stable command. The installer does not edit `PATH`
  or overwrite an unowned file there. Older packages print their versioned path.
- **Requirements:** `curl`, `tar`, `gzip`, and `shasum` or `sha256sum`. Some skills
  also run bundled scripts with `python3` (3.7 or later), such as the change
  folder checks and the Git-state and task-progress helpers; the last two fall
  back to the commands they replace when `python3` is missing. Printing a
  document as PDF also needs a Chromium-family browser already installed,
  version 131 or later.

The [installer contract](_support/docs/architecture/installer.md#one-line-installation)
lists what the script checks.

### From a release package

Packages are built for **macOS Apple Silicon (arm64)** and **Linux arm64 and
amd64**. macOS Intel is unsupported. To install by hand, download
`hive-<version>-<os>-<arch>.tar.gz` and its `.sha256` file from the
[GitHub Releases page](https://github.com/JhonHawk/tricell-hive/releases), then
verify, extract, preview, and install:

```sh
shasum -a 256 -c hive-<version>-<os>-<arch>.tar.gz.sha256   # or: sha256sum -c
tar -xzf hive-<version>-<os>-<arch>.tar.gz
cd hive-<version>-<os>-<arch>
./install.sh --dry-run
./install.sh
```

`install.sh` asks which hosts to install and confirms before it writes. It does
not edit `PATH`. A package with the new update protocol retains its verified
package and registers `~/.local/bin/hive`; an unowned destination is a conflict.
Older packages use the extracted `bin/hive`.

On macOS, Gatekeeper may block a binary downloaded through a browser (a
possibility, not verified here). Either download with `curl` or `gh release
download`, or clear the quarantine flag on the extracted files:

```sh
xattr -dr com.apple.quarantine hive-<version>-<os>-<arch>
```

The core installs offline and needs no Go, Git, or GitHub CLI. Two network
steps are optional: selecting the Pi host may run
`pi install npm:pi-subagents`, which downloads that package from npm, and
consenting to `agent-browser` downloads it and, when no browser is found,
Chrome for Testing.
GitHub's automatic **Source code** archives are not packages; use the
`hive-<version>-…` assets.

### From a source checkout

From the checkout root, with **Go 1.27.4 or later** as declared in [go.mod](go.mod):

```sh
# Build a binary at a stable path: a user-scope install writes that path into
# the host hooks, and a `go run` binary is deleted when the command ends, so the
# manager refuses it.
go build -o ~/bin/hive ./tooling/cli
# Preview the destinations, then install with terminal confirmation.
~/bin/hive install --hosts codex --dry-run   # destinations and files that change; add --full for every path
~/bin/hive install --hosts codex
```

Create `~/bin` first if needed, and choose a path that does not overwrite an
existing command. Replace `codex` with your host, or a comma-separated selection such as
`codex,claude`, and the output path with a directory on your `PATH`. The installer shows destinations and where it keeps recovery
journals before requiring affirmative confirmation. The first build needs access to the
Go modules unless they are already cached.

<details>
<summary><strong>Package building and optional capabilities</strong></summary>

Maintainers can build packages locally with `go run ./tooling/package --out ./dist`.
Building does not publish a release.

Engram, Context7 and CodeGraph are optional, separately managed capabilities with official
manual instructions and no automated provider recipes or credential requests;
CodeGraph's own `codegraph install` wires its MCP server into your hosts.
Four steps are automated: pi-subagents, which a user-scope Pi installation adds
with `pi install` when Pi does not already declare it; `agent-browser`, which
an interactive install offers on macOS arm64 (Homebrew) and Linux amd64 (Node
24+) and installs, at its latest version, only after you consent to the commands
it shows; and the Codex question card (`codex-question-card`), which an
interactive install with the Codex host offers selected by default when the
installed Codex supports it (0.163.0 or later) and, after you consent, enables with `codex features enable
default_mode_request_user_input`, Codex's own command, making the waiting card
available in Default mode, where Hive can ask a round of decisions through it (uncheck it,
or type `none`, to skip it; `codex features disable default_mode_request_user_input` turns it
off). The Codex wait floor (`codex-wait-floor`) is the fourth: an interactive
install or a committed-source `hive update` with the Codex host offers it, selected by default, while
the setting is not applied and Codex is 0.164 or later (a dry run offers
nothing, an applied setting is not offered again, and nothing is offered at project scope). After you consent, Hive
itself writes `min_wait_timeout_ms = 300000` and
`default_wait_timeout_ms = 600000` under `[features.multi_agent_v2]` in Codex's
`config.toml`, so a parent agent waiting for a delegated child does not wake
every 60 seconds. When `config.toml` exists it saves `config.toml.hive-backup`
(mode 0600) next to it before the first write, and a missing file is created
with mode 0600; its journal keeps only fingerprints and the
lines it added. `hive plan remove` for the codex host removes only the lines
Hive wrote that still have their values, then the backup after a clean revert;
if Codex's file is one Hive cannot edit safely, the offer becomes a manual step
instead. The minimum applies to Codex's v2 multi-agent runtime; v1 is not
verified. An older Hive binary that rewrites Hive's state loses the record of
the write, and then `plan remove` leaves the lines in place. Hive writes a host
configuration file itself in two steps: the wait floor, and, when you install
for Pi, `"toolActivation": "eager"` in pi-subagents'
`extensions/subagent/config.json` when that key is missing, so Pi can start
helper roles from a session's first request; it keeps a value you set and
`plan remove` takes back only its own. pi-subagents' package and the question
card run the host's own command, and `agent-browser` runs Homebrew or npm. Selecting a manual capability leaves the installed core intact but returns a non-zero exit status
to signal unfinished setup.
`hive setup` reports local discovery without installing tools; discovery does not
establish authentication, service access, or host loading.

See the [installer contract](_support/docs/architecture/installer.md) for package
checks, legacy migration, and interrupted-install recovery, and
[optional tool dependencies](_support/docs/architecture/tool-dependencies.md)
for capability requirements.

</details>

## Hosts

Seven host adapters are implemented. Their presence and installation on disk do
not prove that a particular session loaded the content or followed it.

| Host | Scope | Requirements and limits |
| --- | --- | --- |
| Claude Code | User and project | Native instructions, skills, and rendered roles. A project's `CLAUDE.md` must import `@AGENTS.md`. |
| Codex | User and project | Native instructions, shared skills, and rendered roles. |
| Grok Build | User | Claude instruction compatibility must be enabled, or the install reports a conflict. Role selection varies by version. Hive adds a `read_file|Read` hook (`Read` is the file tool of the Cursor preset in Grok 2.x), `~/.grok/hooks/hive-read-whole-references.json`, so skill references are read whole; it runs the `hive` binary that installed it, so restart Grok sessions after installing. A second file, `hive-session-events.json`, reports session events to the viewer and, with the first tool call of a session, adds your `HIVE.local.md` facts to the agent's context. The audit, `hive time` and the viewer read both session layouts: 1.0.x (stable channel, `~/.grok/sessions/`) and 2.x (unified channel, `~/.grok/agent-host/`); for 2.x the audit needs the `sqlite3` command and `hive time` reports `partial`. |
| Pi | User | Delegated roles need pi-subagents (installed through npm as described above). Roles run on the session's model by default; set others with `hive models set`. Honors `PI_CODING_AGENT_DIR`. |
| OpenCode V2 | User | Needs your own model providers. Roles run on the session's model and effort by default; set others with `hive models set`. |
| Cursor CLI | User | Loads no global instruction file; each repository needs a pointer line (below). Cursor CLI 2026.10.22 loads no user-level subagents, only those in the repository's `.cursor/agents`, `.claude/agents` and `.grok/agents`, so Hive's user-level roles run as generic agents that receive the role's instructions. `cursor-agent update --channel grok` makes `cursor-agent` run Grok Build's binary (back with `--channel cursor`); that binary reads `.md` rules in `.cursor/rules`, not `.mdc`, so `hive.mdc` does not reach it, and `hive doctor` and the CLIs view say Hive reaches it through the Grok install. |
| Antigravity | User | The `agy` CLI (1.5.2 observed) and the Antigravity App (2.29 observed), which share `~/.gemini/config`; the IDE extensions are not covered. `agy` truncates every rule file at 24,000 bytes, global ones included (observed 2026-11-06), so Hive writes the guidance as always-on parts `~/.gemini/config/rules/hive-NN.md` of at most 22,000 bytes each. Roles are `~/.gemini/config/agents/<role>.md` and run on the session's model; `agy` has no read-only field, so read-only roles rely on their instructions, and `hive models set` offers `inherit`, `flash_lite`, `flash` and `pro` with no effort. Hive does not write `~/.gemini/GEMINI.md`. Hive cannot read `agy`'s native history, and `agy` keeps its own memory ("Knowledge"). |

Only Claude Code and Codex support `--scope project`; the other five reject it.
Project scope writes inside one repository:

```sh
./bin/hive plan install --hosts codex,claude --scope project --root /absolute/project --out /absolute/plan.json
# prints the targets that change; add --full for the managed text before and after
./bin/hive apply --plan /absolute/plan.json
```

**Shared resources.** Hosts that share one file, such as the skills under
`~/.agents/skills`, are registered as consumers of it. Updating shared bytes
requires selecting every registered consumer, so installing one host may require
selecting others. Removing one host keeps a shared file until its last consumer
is removed.

**Cursor.** Cursor CLI never reads `~/.cursor/AGENTS.md`, so Hive installs its
guidance as the always-applied rule `~/.cursor/rules/hive.mdc`. Cursor loads rules
from every folder between the workspace and the filesystem root, so the rule
reaches every repository under your home folder. For a repository outside it, add
this line to its `AGENTS.md`, near the top and outside its `## Hive` section:

```markdown
Cursor sessions: unless your loaded instructions contain the line "# Tricell Hive guidance" as a heading of its own, read `~/.cursor/rules/hive.mdc` before any other action and follow it. If that file is missing, say so and continue.
```

Your own rules for every project, which the personal rules mode of
[audit-harness](content/skills/audit-harness/references/personal-rules.md) keeps in
`~/.config/hive/rules.md` and copies to each host, land in Cursor as
`~/.cursor/rules/personal-rules.mdc`. That pointer names only `hive.mdc`, so a
repository outside your home folder does not load them.

If you switch `cursor-agent` to Grok Build (`cursor-agent update --channel grok`), it runs Grok's
binary: it reads plain `.md` files in `.cursor/rules`, never `.mdc`, so the files above do
not reach it. Hive's Grok install covers that session instead. Documented at
[docs.grok.com](https://docs.grok.com/build/features/project-rules) (read 2026-12-04); Hive
detects the switch from `~/.cursor/grok-switch.json` or from the version line.

See [native destinations](_support/docs/architecture/deployment-manager.md#content-and-native-destinations)
and [agent delivery](_support/docs/architecture/agent-delivery.md) for documented
versions and observations. [Role profiles](integrations/agent-profiles.json)
configure model and effort defaults; account access, effective child models,
native permissions, and parent overrides still need to be checked in context.
Hive supplies no model runtime or universal permission sandbox.

## Update, verify, recover, and uninstall

Release 0.9.0 introduces complete release updates. Users of 0.8.0 and earlier
must run the 0.9.0-or-newer installer once; their old `hive update` cannot
replace its own binary. No uninstall is required.

**Update.** Run the new installer once to migrate an existing package installation.
It registers `~/.local/bin/hive` without editing `PATH` or overwriting an unowned
file. Use that path explicitly if it is not on your `PATH`, and remove or update
any shell alias that still selects an old versioned binary. If an unowned file
already occupies the stable path, the installer stops: preserve it and resolve
the collision before retrying. Thereafter:

```sh
hive update --dry-run          # destinations and files that change; add --full for every path
hive update
hive update --version X.Y.Z   # exact compatible version, including an explicit downgrade
hive update --out /absolute/update-plan.json
hive apply --plan /absolute/update-plan.json
```

The default selects a compatible stable release without an implicit downgrade;
`--version` selects an exact compatible version. The preview uses disposable
inputs and changes neither the installation nor persistent package storage. A
saved plan retains the verified target and applies offline without resolving the
release again; stale state, destinations or bytes are refused. Packages are
retained by version. A release update does not run optional providers; if Pi's
pi-subagents declaration needs repair, it stops and points to a separate
`hive install`. Start new CLI sessions after updating; a running viewer is not
restarted automatically.

For development, select a Git checkout explicitly. The update uses committed
content only and does not replace the manager; rebuild it separately when needed.
A `dev` binary refuses a bare `hive update`.

```sh
hive update --source . --dry-run   # add --full to list every path
hive update --source .
hive update --rev <commit>  # uses the current checkout
```

`--version` cannot be combined with `--source` or `--rev`. If an update is
interrupted, follow its `hive recover` instruction: before the core commits,
recovery restores incomplete core writes and keeps the previous command; after
commit, it completes activation using the retained target, without network.
It does not undo committed integrations.

**Verify.** `status` checks managed files, `doctor` reports CLI and installation
diagnostics, and `models` reports effective role configuration. Installed files,
discovered roles, and a successful model task are different kinds of evidence.

```sh
hive status --hosts codex --scope user   # per-host counts and problem rows; --full lists every row
hive doctor    # CLIs, then a count per section and its problems; --full prints every line
hive models    # per-host counts and overrides; --full prints every role
```

`hive time` prints, as JSON, the current agent session's active time, the time
it spent waiting for you and on remote CI, and that time converted for a
ticket's worklog; the agents use it to record the time worked on Jira tickets.

**Releases.** `hive releases` lists the newest 10 release snapshots Hive keeps plus every one still in use, and prints the total on stderr; `hive releases --full` lists them all.

**Recover.** An interrupted operation blocks further plans until recovery runs:

```sh
hive recover [--state-dir DIR]
```

**Uninstall.** Write a removal plan, review it, then apply it. Without `--out`,
`plan remove` only prints the plan:

```sh
hive plan remove --hosts <hosts> --scope user --out <plan.json>
hive apply --plan <plan.json>
```

Only the managed instruction block and files Hive created are removed; your
other content stays. In the full-screen interface (`hive`, or `hive tui`), `u` in
the CLIs view opens **Uninstall all**, which removes every registered host after a
confirmation that starts on Cancel. The
[manager contract](_support/docs/architecture/deployment-manager.md) documents
project scope, saved plans, removal, and recovery; the
[update reference](_support/docs/architecture/deployment-manager.md#update-from-a-commit-and-list-releases)
covers exact revision selection.

## A workflow with room for judgment

Start where the request belongs. These are available routes, not a mandatory
sequence for every task. Authorization and preservation apply throughout.

Start each flow by typing its command, such as `/hive-mode status` or `/flow-plan ABC-123`
(`$flow-plan` in Codex, `/skill:flow-plan` in Pi, `@flow-plan` in OpenCode). A typed
command loads the skill whole for that flow, which the host's automatic selection does
not guarantee. You can also describe the change and target directly. A new screen
may need a Create design offer first. Where a flow needs
your go-ahead for the next one, it ends by naming that command.

```mermaid
flowchart TD
    Entry{"What is needed?"}
    Entry -->|Status or what's next| Status["hive-mode (status)"]
    Entry -->|Unresolved scope, investigation or ticket assessment| HiveMode["hive-mode"]
    Entry -->|Specified local edit without a plan, design offer or specialized route| Build
    Entry -.->|You ask for a plan| Plan["flow-plan"]

    Status -->|User picks a ticket| HiveMode
    HiveMode -->|New or recomposed screen| Figma["create-design"]
    Figma -->|Example approved| Plan
    HiveMode -->|Planning required| Plan
    HiveMode -->|Authorized change without planning conditions| Build
    HiveMode -->|An analysis| Findings["Findings, no flow recommended"]
    Plan --> Build["flow-build<br/><small>tasks · first rendered view (walkthrough)</small>"]
    Build --> Verify["flow-verify<br/><small>functional walk · reviews · suite · validation (walkthrough)</small>"]
    Build -->|Mechanical change| Delivery["Delivery"]
    Verify --> Delivery
    Delivery -.->|User requests close| Close["flow-close"]
    Verify -->|Promotion requested or in the approved plan| Deploy["flow-deploy"]

    Build -.->|Scope expands beyond the direct request| HiveMode
    Build -.->|Scope now requires planning| Plan
    Deploy -.->|defect| Build

    Rules["Every flow: Language · Scope and authorization · Preservation<br/>Secrets · Evidence · Proportionality · Support folder"]

    classDef activity fill:#eaf0f6,stroke:#496580,color:#172b3a
    classDef rules fill:#f6f3e8,stroke:#8a7a45,color:#3a321a
    class Status,HiveMode,Figma,Plan,Build,Verify,Close,Deploy activity
    class Rules rules
```

Dotted arrows show changes of direction. A correction or an added task can
require planning before the affected step. A separate topic gets its own
destination. The [shared guidance](content/guidance/global.md)
classifies it, and the [flows overview](https://hive.tricell.tech/flows/overview/)
lists where each flow loops.

- Status, a playbook of Hive mode ([reference](content/skills/hive-mode/playbooks/ticket-status.md)), reports the backlog grouped by
  module and the unfinished local work, and recommends what to take next. It is read-only.
- [Hive mode](https://hive.tricell.tech/flows/hive-mode/) ([skill](content/skills/hive-mode/SKILL.md)) settles open questions, reading before it asks and asking one
  open question at a time. A date filter can proceed to Build once you clarify
  which date to use. Designing access controls requires a reviewed plan. See
  [when to plan](content/skills/hive-core/plan/proportionality.md#when-to-plan). Hive mode also turns uncertainty into
  a supported answer, assesses a ticket you pick, and audits the codebase for what to
  improve when you ask. It classifies work by kind. Follow the shared criteria or the specialized
  entry and open a [playbook](content/skills/hive-mode/playbooks/) only when linked.
  Earlier plans keep their `ui-change` kind. Screen decisions, captures and review
  now live in the stages that use them. Work that fits no kind follows the general route. An analysis ends at its findings
  with no flow recommended. It does not publish to the viewer.
- [Create design](https://hive.tricell.tech/flows/create-design/) ([skill](content/skills/create-design/SKILL.md)) is an optional
  stage between Hive mode and Plan for a new or recomposed screen: it draws one example
  as frames in the project's Figma file, following your existing screens, has a reviewer
  agent check it and waits for your approval before repeating a new layout.
  You decide only what remains open after that. Plan, Build and Verify use the
  approved region, state, platform and revision. Business rules have separate
  decisions and cards. Hive writes rules to the ticket after phase approval, at
  Build entry and at the ticket's completion point. You get alternatives only for
  screens you name. Hive mode recommends this stage only when the host can write
  to Figma. For web apps served on mobile, 440 px designs follow desktop approval.
  A mobile-only app is drawn once at 440 px. A yes to recording the
  Figma file or library in `DESIGN.md` stays pending and the plan writes it. The same skill
  also corrects frames you name, reviews a design someone else drew (a Figma link or an
  image; a reviewer agent returns findings and a verdict, and nothing is drawn), and creates
  or refreshes `DESIGN.md`. It does not publish to the viewer.
- [Plan](https://hive.tricell.tech/flows/plan/) ([skill](content/skills/flow-plan/SKILL.md)) compares approaches, chooses
  equivalent methods within scope and asks you about tradeoffs that affect the result,
  compatibility, cost or risk. It defines contracts, verifiable tasks and acceptance criteria. It plans as far as the
  place where the result is real, such as QA, and asks in one round for what it needs
  from you to get there.
- [Build](https://hive.tricell.tech/flows/build/) ([skill](content/skills/flow-build/SKILL.md)) reconciles current state and
  implements authorized work. It checks each task and hands the candidate to Verify.
- [Verify](https://hive.tricell.tech/flows/verify/) ([skill](content/skills/flow-verify/SKILL.md)) checks the candidate at a level
  your delivery, review and UI answers and your request set. It assigns changed behavior
  to one independent verifier. For screens, UX starts with the checked walk evidence.
  Verify also covers affected tests, the full suite, a code review scaled by the change's risk (two independent
  reviews for a risky change, none where you validate it yourself), a security review recommended when the change touches a security
  boundary, and your validation through a walkthrough, and then integrates it.
  The checks that always run for each kind of change hold in every delivery
  mode, and the final report ends with how to try the change yourself.
- [Close](https://hive.tricell.tech/flows/close/) ([skill](content/skills/flow-close/SKILL.md)) runs when you explicitly ask to close the work. Delivery reports the result and evidence first, including the ticket effects that apply. Close then checks the work's record, handles its viewer and support material, and cleans up its eligible resources. Your agreed sign-off, such as “es todo”, can request the same close for the current work. Simply exiting the host or starting other work leaves it open.
- [Deploy](https://hive.tricell.tech/flows/deploy/) ([skill](content/skills/flow-deploy/SKILL.md)) is a separate stage after
  integration: it promotes through the declared environments and checks what is
  served. It never holds a close open: when a project declares a later
  completion point in its `Completion` key, Deploy moves the ticket to its final
  state once the condition holds: when the functional walk runs, only a ticket
  whose criteria it observed there moves; without a walk, the ticket moves and the
  report names it as not walked.

The [shared guidance](content/guidance/global.md) keeps the authorization,
preservation, secrets, artifact-placement, delivery-mode and memory rules every
session needs, with one line for evidence and short invariants for questions and routes, and
indexes the rule leaves that hold the rest; each flow's procedure lives in its skill. Local edits, commits, publication,
merges, and deployments are distinct effects; a plan or skill selection does not
provide authorization for them.

## Work in your project

Keep project context and repository settings in `AGENTS.md`: project identity,
base branch, tracker, and the versioned requirements directory. Follow your CLI's
native instruction and skill discovery mechanism.
[Hive's repository guidance](AGENTS.md) is an example for this project, not a file
to copy unchanged into another one.

Two commands tune the setup from a terminal:

- `hive project set` edits the `## Hive` section of the repository's `AGENTS.md`
  after confirmation, with `--set 'Key: value'` and `--unset Key` (and
  `--dry-run` to preview). The section holds facts only; delivery and code-review
  decisions are asked once per work item when still open, and
  `hive doctor` warns about leftover `Review`, `UI verification` or
  `Delivery: automatic|interactive` lines. `hive doctor` exits non-zero when the
  `## Hive` section has a blocking finding, and `audit-harness` can create or
  update the section for you.
- `hive voice` lists the voices (`hive voice list`), selects one with `hive voice set ID`,
  and turns it off with `hive voice off`.

Give the agent an outcome and clear boundaries:

```text
Investigate why this endpoint times out. Read only; report evidence and options.
Plan the API change, including compatibility and acceptance checks.
Implement the agreed change locally and verify it. Do not commit or publish.
Close this work item and clean up only the temporary resources it created.
```

### Review UI walkthroughs in one place

Review captures inline in the host or follow the links to local files. To keep
an iteration history, ask for the viewer. Hive also uses it when the project
requires it or to continue the same active viewer work. A demo alone stays
local. PR and ticket attachments have separate permissions.

The local viewer groups published evidence by work. Several native sessions
can contribute under their own identities after the lead accepts them.
Start and stop the service explicitly:

```sh
hive view start      # 127.0.0.1:4483, or a free port if that port is busy
hive view open
hive view status     # service status without its access token
hive view restart    # same port and access token: open tabs keep working
hive view stop
```

For selected publications, Build and Verify send each batch with
`hive view work capture --candidate COMMIT --branch BRANCH --base BASE --stage build|verify --view-title SCREEN --image FILE[:caption]`.
Use a fresh `--key KEY --summary TEXT` to open a new work or `--work-id ID` to
continue one. A matching key in another session does not select that work.
Use the commit, branch and base of the captured build. Without `--candidate`,
the CLI uses `HEAD` when you run the command. Keep captures without a matching
commit local. A correction supersedes the earlier
view as `SCREEN · #N` and keeps its history. Before images stay out of the
viewer. Plan and Hive mode do not publish. `work list` lists works with each binding's project and state (`--full` prints the whole binding). The binary still offers stage, task,
evidence and Markdown publication (`work open|sync|evidence|tasks|publish`) as
advanced operations, described by `hive view work contract`.
Everything the browser manages also has a command: `hive view work rename`,
`archive`, `restore`, `pin`, `unpin`, `recover` (reassign the lead to a pending
join request, with a reason) and `delete` (with `--confirm` set to the work ID).
They act as the local viewer, not as a producer, and an agent runs them only
when you ask for that action on a named work.
The binary normally resolves the host and session. Explicit close uses
`work close` (or `work sync` for review, pause or validation). With the
viewer stopped, `capture` answers `queued`. The originating session's next
applicable command or hook sends it in order once the viewer is running.
Nothing watches your files. Editing a checklist does not change task status. Source
files stay in the repository.

#### Host hooks

A user-scope install also registers a `hive hook` command in each host (silent, except on Antigravity, which requires a JSON reply on every run, when a Codex session starts, is cleared or is compacted, where it prints Hive's message formats as developer context, and when a Claude Code question card's options leave Hive's card format, where it denies the card and tells the model how to fix it),
which reports the session's start, activity and end, and where the host has one
its native task list, to the viewer. The viewer shows them as *From host*, apart
from what the agent publishes, and they never start or complete a stage, approve
anything or close a work.

| Host | Registered in | Notes |
| --- | --- | --- |
| Claude Code | `~/.claude/settings.json` | Includes native task created/completed, and a `PreToolUse` entry for the question tool that denies a card out of format. Held back in a folder you have not trusted. |
| Codex | `~/.codex/hooks.json` | Includes a `PreToolUse` entry for `request_user_input` that denies a card out of format. Hive does not write Codex's trust: approve the hook in `/hooks`, and again after an update that changes it, which `hive update` and `hive apply` say. |
| Grok Build | `~/.grok/hooks/hive-session-events.json` | Restart open sessions. |
| Cursor CLI | `~/.cursor/hooks.json` | Verified only in the installed code. |
| OpenCode V2 | `~/.config/opencode/plugins/hive-events.js` | Event plugin; the context loader stays inactive. |
| Pi | `~/.pi/agent/extensions/hive-events.ts` | Extension, auto-loaded. |
| Antigravity | `~/.gemini/config/hooks.json`, named hook `hive` | Reports session start and activity; `agy` has no session-end event, so a turn end is activity. Observed with `agy` 1.5.2: the hook runs and identifies the session. Sessions in the Antigravity App are not identified, since its agent process is not named `agy`. |

Hive edits the shared JSON files entry by entry, keeps a backup of each, leaves
other tools' hooks byte-identical and removes only its own on uninstall. Hosts
read hooks at session start, so restart open sessions after installing.

The server keeps running until you stop it. The agent registers the project and
publishes through the versioned API. `hive view contract` prints an index of the
operations with how to ask for each part; `--full` prints the offline commands,
schemas, limits and examples as compact JSON (about 125 KB); `--for FLOW` prints one
flow's brief (research, plan, build, verify, delivery, close, collab or local), `--list`
names every operation with its flows (the default), `--section rules` prints the shared rules,
and `--operation NAME` narrows to one operation.
JSON inputs use `--json FILE` or `--json -`. The
[walkthrough reference](content/skills/hive-core/ui/walkthrough.md) owns the agent's
procedure; the [viewer manual](https://hive.tricell.tech/viewer/) explains how to
read and manage published work.

System labels follow the browser: English by default, Spanish for a Spanish primary language. Producer-authored content remains verbatim.

Stages contain their own activity. When tasks exist (published through the
advanced commands or reported by the host), the Tasks Popover lists the single
task registry; each stage projects its assigned segments, including tasks that
span verification and delivery. Status, pauses and CI waits are declared records,
not proof of host liveness or human approval. Documents, galleries and review
panels preserve the snapshot you opened until you choose an update. Tickets and
Git deliveries have canonical IDs: a metadata correction updates current links
while keeping the original publication context.

Browser rename, archive, pin and confirmed deletion manage the work; they do
not execute agent tasks or approve a plan. Finished, unpinned work is
automatically archived from the default list two hours after closure; restoring
it exempts that closure, and pinning prevents automatic archival. Archival
changes visibility only. Content retention is manual, without age-based deletion
or a TTL option. Deletion removes stored
viewer data, not project sources or native conversations. Deleted work identities
remain unavailable; a modified source does not recreate a deleted work.

Protocol3 requires a fresh state directory. Earlier state formats are not
imported or migrated, and a directory holding them fails to start. Preserve the
old state and coordinate writers before an explicitly authorized cutover. Within
protocol 3, timeline revision 3 requires a coordinated CLI, viewer and server
update and a viewer reload. Before upgrading, retain a private state backup;
stored works and publisher journals are preserved. Mismatched clients cannot
write until updated. Publication goes only through the running service: an incompatible or stopped
service, or a missing binary, leaves the work unpublished and reported.

`hive view open` exchanges a short-lived, one-use URL-fragment code before data
loads, then removes the fragment. Optional `--session-id ID --event-id ID` opens
an exact target; these IDs are not credentials. Publishing does not start or
restart the service. Updating a binary does not update a running process.
Installation, service restart and a state-directory cutover remain distinct
operations; do not overwrite the old directory or restore it over later edits.

The viewer uses React with public MIT shadcn/ui and ReUI components. It needs no
Node, ReUI license or third-party network connection at runtime. Frontend
contribution and bundle checks are in [Contributing](CONTRIBUTING.md#viewer-frontend).

## For AI agents

Hive is a guidance layer plus a manager: shared rules, activity skills, and
specialist role definitions that the manager installs into each coding CLI's
native locations. The files an agent should read first are in
[llms.txt](llms.txt).

- `content/` is distributable: shared guidance, activity skills, canonical roles,
  and voices.
- `integrations/` is distributable: per-host destinations and role profiles.
- `tooling/` is the Go manager, distribution logic, and package builder.
- `_support/` is internal maintainer material: architecture docs, research, and
  contract specs under `_support/openspec/`. It is not installed.
- `tests/` holds content checks, fixtures, and evaluation tooling. It is not
  installed.
- `site/` is the source of the documentation site for people. It is
  not installed.
- The root [AGENTS.md](AGENTS.md) is maintainer guidance for this repository, not
  guidance to copy into another project.

## Documentation

- [Documentation site](https://hive.tricell.tech/) — getting started, skills and
  flow guides, release history, and the projects that inspire Hive.
- [Changelog](CHANGELOG.md), [contributing](CONTRIBUTING.md), and
  [security policy](SECURITY.md).
- [Architecture](_support/docs/architecture/repository-and-distribution.md) —
  structure, ownership, managed instruction blocks, and preservation.
- [Contract specs](_support/openspec/) — versioned contracts.
- [Harness engineering research](_support/docs/harness-engineering/README.md) —
  research sources and the measurement standard.
- [content/](content/) — canonical guidance, skills, specialist roles, and voices.
- [integrations/](integrations/) — native host destinations and role profiles.
- [tooling/](tooling/) — Go manager, distribution logic, and package builder.
- [tests/](tests/) — content checks, fixtures, and evaluation tooling.

For manager development, run `go vet ./...` and `go test ./...`. A change to Go
code in which goroutines share memory also needs the race detector, as
[CONTRIBUTING.md](CONTRIBUTING.md#run-the-full-local-test-suite) sets. The
[verification contract](_support/docs/architecture/deployment-manager.md#verification)
explains additional checks and their limits. Model behavior pilots remain paused.
Ordinary source and installation tests do not establish model compliance or a
measured improvement in speed, quality, or reliability.

## History and provenance

The preserved history records delegation and separate verification in June 2026,
expanded external research in August, and dedicated research procedures, critical
synthesis, and specialist research roles in September. The
[history and technical provenance](_support/docs/history/history-and-provenance.md)
documents the five milestones, curated commit mappings, attribution, and the
limits of Git dates and external corroboration. These records describe Hive's
evolution; they do not establish invention, priority, or independence from other
projects. Historical implementations are context, not current installation instructions.
