# versioned-installation

## Purpose

Versioned, consented installation of Hive from an offline package, with recoverable transactions and optional capabilities offered as manual instructions until each passes a native gate.

## Requirements

### Requirement: Product version and content identity
The installer SHALL distinguish the Hive product version, package schema, artifact digest, and historical payload release ID. Product labels SHALL NOT change historical payload hashes. A published product version SHALL NOT be rebound to different artifact content in the installation's version index.

#### Scenario: Identical payload with a new product version
- **WHEN** a selected consumer installs a new product version with identical payload bytes
- **THEN** its requested-version receipt changes transactionally while physical payload identities remain unchanged.

#### Scenario: Legacy installation
- **WHEN** no trustworthy product-version receipt exists
- **THEN** status shows the historical content identity without inventing a product version.

### Requirement: Explicit destinations and shared resources
The installer SHALL require explicit confirmation of selected hosts and every additional registered consumer required by a changed shared resource. Deselection SHALL NOT uninstall a host. Shared native discovery SHALL NOT be presented as host isolation.

#### Scenario: Partial shared update
- **WHEN** a selected host requires changes to a resource also owned by an unselected consumer
- **THEN** the installer explains the required cohort and performs no update unless the user confirms all affected consumers.

### Requirement: Deleted managed content is reinstalled
The system SHALL treat managed content that the user deleted by hand as absent: `hive install` and `hive update` SHALL recreate it as a fresh installation would, and removal SHALL complete without writing when what it would delete is already gone. The system SHALL keep refusing content that was edited rather than deleted.

#### Scenario: Deleted managed file
- **WHEN** a skill, agent or link that Hive installed was deleted and the user runs `hive install` or `hive update`
- **THEN** the file is written again with its managed bytes and mode, and `hive status` no longer reports drift for it.

#### Scenario: Deleted managed block
- **WHEN** the Hive or voice block was removed from a user file, or the user file that held it was deleted
- **THEN** `hive install` adds the block again, creating the file when needed, and preserves the user's text outside the block.

#### Scenario: Removal of deleted content
- **WHEN** the user removes a host whose managed content was already deleted
- **THEN** removal completes without writing and drops the record; a shared resource still used by another host stays absent until the next install or update.

#### Scenario: Edited content still refused
- **WHEN** managed content was edited, its permissions changed, or its markers were damaged
- **THEN** install, update and remove refuse with a message naming the path, and preserve the edit.

### Requirement: Pi user-scope install declares pi-subagents
When a user-scope plan includes the Pi host, the manager SHALL leave `pi-subagents` selectable by Pi's native package mechanism without rewriting unrelated `settings.json` entries. If the user settings do not declare the package by npm name, apply SHALL run `pi install npm:pi-subagents` with `PI_CODING_AGENT_DIR` set to the plan's Pi home. If the package is already declared and the extensions filter is omitted, the plan SHALL omit install and SHALL NOT change the existing pin. A declaration with `extensions: []`, or a non-empty filter that does not demonstrably include the extension, SHALL be a conflict or an unverified-availability report, not success, and SHALL NOT change settings. Missing files or a pin/version mismatch on a pre-existing declaration SHALL be reported without reinstalling. Recover SHALL remove the package only when this operation added the exact source string and that string is still present. Tests SHALL use a fake `pi` and a synthetic home and SHALL NOT call npm or write the real user settings. For complete release updates, this requirement SHALL use a read-only preflight instead of scheduling Pi installation: when the existing declaration is absent or requires repair, preparation and application SHALL refuse before core writes and command activation, preserve settings, and identify separate repair through `hive install`. A saved release-update plan SHALL NOT introduce a Pi installation step. Install and committed-source update SHALL retain the behavior above.

#### Scenario: Package absent
- **WHEN** a user-scope install or committed-source update plan includes `pi` and the planned Pi settings do not declare `pi-subagents`
- **THEN** the plan shows install of `npm:pi-subagents`, apply adds that source, and other package entries remain.

#### Scenario: Package already declared
- **WHEN** the planned Pi settings already declare `pi-subagents` with a loadable extension
- **THEN** the plan omits install, apply does not invoke `pi install`, and recover does not remove the entry.

#### Scenario: Empty extensions filter
- **WHEN** the planned Pi settings declare `pi-subagents` with `extensions: []`
- **THEN** the plan reports a conflict and apply does not change settings.


#### Scenario: Pi declaration missing during release update
- **WHEN** a complete release update targets an already registered Pi host whose pi-subagents declaration is absent or requires repair
- **THEN** preparation or application refuses before core writes and command activation, leaves settings unchanged, does not invoke Pi, and explains separate repair through `hive install`.

### Requirement: Optional operation capabilities
The optional capability catalog SHALL be limited to Engram, Context7, pi-subagents, agent-browser, the Codex question card (`codex-question-card`), the Codex wait floor (`codex-wait-floor`), and CodeGraph. Engram and Context7 SHALL remain manual until each recipe passes a native gate for the host and platform. CodeGraph SHALL remain manual-only: Hive SHALL NOT run CodeGraph's installer or edit the host configuration it writes. A selected capability without a verified recipe SHALL be reported as manual, with its official source and reason, and SHALL NOT be presented as installed or verified. pi-subagents on a user-scope Pi host follows the Pi user-scope install declares pi-subagents requirement instead of that manual path. `agent-browser` does not depend on the host, so its native gate is per platform: it SHALL be offered as installable only on macOS arm64 with Homebrew (`brew install agent-browser`) and on Linux amd64 with Node 24 or later and a writable global npm prefix (`npm install -g agent-browser`), and otherwise SHALL be reported as manual with the reason and the official command. Its gate passed on Linux amd64 for both steps and on macOS arm64 for the Chrome step only; the Homebrew step is covered by tests with doubles, a risk the user accepted. It installs the latest version, with no version prompt, and runs `agent-browser install` to download Chrome only when no browser exists in the locations agent-browser checks. Each step SHALL run only after interactive consent, without a shell or `sudo`, with an empty standard input, in its own process group, with a time limit, and with its saved output truncated; the step validator SHALL accept for it only the command lines bound to each step ID. Before consent, the summary SHALL show each exact command and SHALL state that Homebrew installs Node and its dependencies, so that runtime is declared rather than implicit. The Codex question card SHALL run only its fixed recipe, after the operator's consent. The Codex wait floor SHALL run no external step: it SHALL be offered only in an interactive user-scope `hive install` or `hive update` that targets Codex, with a `codex` program on `PATH` whose version loads `[features.multi_agent_v2]`, and only when the floor is not already set. With the operator's consent, the installation plan SHALL insert the missing `min_wait_timeout_ms` and `default_wait_timeout_ms` keys into that table of Codex's `config.toml`, creating the table or the file when absent and leaving the file's other lines unchanged, after copying an existing file to `config.toml.hive-backup` when no such copy exists. It SHALL be offered only as a manual step, writing nothing, when the file holds a conflicting value or a form it does not edit, when the file or Codex's home cannot be written safely, or when Hive's record of the floor is for another Codex home. Hive's state and journal SHALL record only the file's fingerprints and what Hive inserted, never the file's other content. Removing Codex with `hive plan remove` SHALL delete only the recorded keys whose lines still hold the values Hive wrote; it SHALL delete the table or the file that Hive created only when nothing else is left in it, and the backup that Hive created only when that removal deleted every recorded key. Development-of-Hive requirements SHALL remain separate from installation and operation requirements. Hosts, runtimes and other tools SHALL NOT be installed implicitly.

#### Scenario: Capability without a verified recipe
- **WHEN** the user selects Engram or Context7, whose recipes have not passed their native gate, or CodeGraph, which has no recipe
- **THEN** the core installs, no provider process runs, and the result lists the capability as manual with its official instructions and a non-zero exit status.

#### Scenario: Planned CodeGraph step rejected
- **WHEN** an onboarding record holds a planned step with a command for CodeGraph
- **THEN** step validation rejects it and nothing runs.

#### Scenario: agent-browser on a supported platform
- **WHEN** an interactive `hive install` runs on Linux amd64 with Node 24 and a writable npm prefix, `agent-browser` is not on `PATH`, no browser is found, and the user consents
- **THEN** the installer runs `npm install -g agent-browser` and then `agent-browser install`, and each step is recorded as verified by its own check.

#### Scenario: agent-browser step fails
- **WHEN** the agent-browser install step fails, times out, or is interrupted
- **THEN** the step is recorded as failed with its message shown in the result detail, the Chrome step is skipped, the core installation is kept, and the journal never records the outcome as unknown.

#### Scenario: Unsupported platform or missing prerequisite
- **WHEN** the platform is not macOS arm64 or Linux amd64, or Homebrew, Node 24, or a writable npm prefix is missing
- **THEN** `agent-browser` is listed as manual with the reason and the official command, and no program runs.

#### Scenario: Safe modes run nothing
- **WHEN** the session is not interactive, or the user runs `--dry-run` or uses a synthetic `--home`
- **THEN** detection runs no program and no installation step runs.

### Requirement: External operation recovery
The installer SHALL persist optional steps in a parent onboarding journal before the core transaction and distinguish core commit from optional step completion. Unknown outcomes SHALL block further changes until reconciliation. Recovery SHALL preserve pre-existing tools, memory and unrelated configuration.

#### Scenario: Crash between core commit and optional steps
- **WHEN** the installer stops after the core transaction commits but before optional steps are recorded
- **THEN** recovery keeps the committed core and does not run any optional step.

### Requirement: Verified release package installation
A complete package published as a GitHub Release asset SHALL be installable after the user verifies it against its published `.sha256` file and runs the package's `install.sh`. The installer SHALL validate and safely extract the package. The core installation SHALL work without Go, Git, GitHub CLI, or network downloads. Only two optional steps may download: the Pi host's pi-subagents step, from npm, and, after the user's consent, the `agent-browser` capability, from Homebrew or npm (whose postinstall downloads a native binary from GitHub without a checksum) and, when no browser is found, Chrome for Testing. Every package SHALL include `LICENSE` and `THIRD_PARTY_NOTICES.md`.

#### Scenario: Invalid archive
- **WHEN** the package checksum, archive paths, entry types, or limits fail validation
- **THEN** installation does not begin and no entry is written outside the task-owned extraction directory.

#### Scenario: Cancellation or unavailable terminal
- **WHEN** the user cancels before application or a controlling terminal is unavailable
- **THEN** no persistent installation changes occur.

#### Scenario: Pi host selected without pi-subagents
- **WHEN** a user-scope package installation includes the Pi host and Pi's settings do not declare pi-subagents
- **THEN** the plan runs `pi install npm:pi-subagents`, which downloads from npm; no other host step downloads, and capability steps download only as the next scenario sets.

#### Scenario: agent-browser capability consented
- **WHEN** the operator consents to the agent-browser capability in an interactive package installation
- **THEN** on a supported platform the plan runs only that capability's fixed recipe commands, which download from Homebrew or npm (whose postinstall downloads a native binary from GitHub) and, when no browser is found, Chrome for Testing; without that consent no agent-browser step runs.

### Requirement: Update from a committed revision
With explicit `--source DIR` or `--rev REV`, the manager SHALL build an install plan from the content of one resolved commit, excluding uncommitted changes, for every consumer already installed in user scope. `--rev` alone SHALL use the current directory; `--source` alone SHALL use HEAD. These flags SHALL conflict with `--version`. Source update SHALL neither download releases nor build or activate executables. A development binary invoked without an explicit source selector SHALL refuse release replacement before downloading and explain the source route. Source update SHALL apply a plan that changes files only after interactive confirmation, and without a terminal SHALL only preview or save that plan for a separate `apply`. A plan that changes no file MAY be applied without confirmation, since its only write is the source-commit record; when a plan file is requested, the plan SHALL still be saved. It SHALL remove temporary extraction on every return path. Source update SHALL NOT run any filter driver while archiving the commit, SHALL leave `export-subst` placeholders as committed, so archiving runs no signature program, and SHALL stop its Git calls once a deadline passes, naming the deadline in its error. The offline package SHALL NOT require Git.

#### Scenario: Uncommitted changes in the checkout
- **WHEN** the checkout has uncommitted changes under `content/` and the user runs `hive update --source .`
- **THEN** the applied release contains the committed content only and the executable remains unchanged.

#### Scenario: No terminal
- **WHEN** source update runs without a terminal and without `--dry-run` or `--out`
- **THEN** it changes nothing and names the options that preview or save the plan.

#### Scenario: Invalid revision
- **WHEN** the revision starts with `-`, names no commit, or the source is not a Git checkout
- **THEN** the command fails before extracting or writing anything.

#### Scenario: Filter driver in the checkout
- **WHEN** the checkout's `.gitattributes` and Git configuration assign files to a smudge or process filter driver
- **THEN** no driver runs while update archives the commit.

#### Scenario: `export-subst` in the checkout
- **WHEN** the checkout's `.gitattributes` marks a file `export-subst` and the user's Git configuration names a signature program
- **THEN** the archived file holds its committed `$Format:…$` text, `export-ignore` paths stay out, and no signature program runs, with or without `--dry-run`.

#### Scenario: Filter driver name with `=`
- **WHEN** the checkout's Git configuration defines a filter driver whose name contains `=`
- **THEN** update fails before archiving, with an error that names the driver, and no driver runs.

#### Scenario: Development binary without explicit source
- **WHEN** a development binary receives bare `hive update`
- **THEN** it explains the explicit source command without downloading or replacing itself.

### Requirement: Retained release listing
The manager SHALL list every retained release snapshot with its identifier, recording time, the source commits recorded for it, and the consumers where it is installed, without modifying state. Applying a plan that carries a source commit SHALL record that commit beside the release, including when the plan changes no file, without changing the snapshot or its identifier.

#### Scenario: Release installed before commit recording
- **WHEN** a retained release has no commit record
- **THEN** it is listed with an empty commit list.

#### Scenario: Same content from two commits
- **WHEN** two commits produce the same release identifier and both are applied
- **THEN** the release lists both commits once each.

### Requirement: Optional voice layer
The manager SHALL offer an optional voice layer, off by default, as a managed span separate from the Hive guidance block in each registered user-scope instruction file. The voice SHALL NOT change release identifiers or the communication rules, and its text SHALL limit itself to the messages the user reads in the main conversation. Installing a new release SHALL keep the chosen voice and regenerate its span when the voice source changed. Removing Hive from the last consumer of a file SHALL remove that file's voice span.

#### Scenario: Voice set and removed
- **WHEN** the user sets a voice and later turns it off
- **THEN** each instruction file returns byte for byte to its content before the voice was set.

#### Scenario: Release update with a voice
- **WHEN** a new release is installed while a voice is active
- **THEN** the voice span remains, regenerated with the same choice if its source text changed.

#### Scenario: Edited voice span
- **WHEN** the user edited the voice span by hand
- **THEN** any operation on that file reports a conflict and preserves the edit.

### Requirement: Interactive terminal interface
Running the manager without arguments in a terminal, or `hive tui`, SHALL open a full-screen interface in the terminal's alternate screen for host status, installing and removing hosts, updating from a commit, returning to a retained release, the voice layer, the read-only diagnostics and integrations views, the models view with per-role and per-group model overrides and a model list taken from each host, and the project view with editing of a repository's `## Hive` section. Changing views SHALL redraw the whole screen, and leaving the interface SHALL restore the terminal's previous content. Every action that writes SHALL show a preview and ask for confirmation first, except an update whose plan changes nothing, which records the source commit without asking as the update command does, and SHALL produce the same files and state as the equivalent command. Declining, going back, or an error inside an action SHALL change nothing further and return to the originating view with the message shown inside it. Without a terminal, running the manager without arguments SHALL keep its usage error, and the text commands SHALL remain the interface for scripts and screen readers. The core management and distribution packages SHALL NOT depend on third-party modules.

#### Scenario: No terminal
- **WHEN** the manager runs without arguments and without a terminal
- **THEN** it prints the usage error and changes nothing.

#### Scenario: Going back
- **WHEN** the user presses Esc in any view, or Backspace while no text field has focus
- **THEN** the previous view returns, redrawn in place.

#### Scenario: Hosts changed in one pass
- **WHEN** the user checks some hosts and unchecks others in the hosts view and applies
- **THEN** the removal is previewed, confirmed and applied first, and the installation is then planned on the resulting state, previewed and confirmed separately.

#### Scenario: Declined or cancelled action
- **WHEN** the user declines or goes back from a confirmation
- **THEN** no file or state changes and the originating view shows that nothing was applied.

#### Scenario: Read-only views
- **WHEN** the user opens the Diagnostics, Models, Integrations, or Project view and leaves it without confirming an edit
- **THEN** no file, state, or project content changes.

### Requirement: Read-only diagnostics
The manager SHALL offer read-only diagnostics, both as the `hive doctor` and `hive models` text commands and as the Diagnostics, Models, Integrations, and Project views of the terminal interface, with the same content in both forms when the commands run with `--full`. Without it, each command SHALL print at most 8,192 bytes (`hive doctor` at most 4,096): `hive doctor` SHALL print the CLIs section whole, each section's count of healthy entries, the entries with a problem, and the Project section whole when `--project` is given; `hive models` SHALL print one line per host with how many roles inherit the release's model and effort, then each override, applied or not. Each producer of a section line SHALL mark the lines that report nothing to act on, and a line without the mark SHALL be shown; a row whose program is missing or not checked, a missing browser, or a failed, manual, pending or unreadable onboarding record, and each restart or reload notice, SHALL NOT be marked, and a guidance line SHALL be shown without being counted. When the default text would pass 4,096 bytes, `hive doctor` SHALL stop on a line boundary and print a line that names `--full`, with the same exit status. They SHALL report each supported host's detection, version, release, and installation state; every resource whose status is other than `installed`, `retained_shared`, and `not_installed`, and any pending operation; open sessions that probably predate the installed release; the effective model and effort per role and host, marking roles with a model override and listing overrides that are not applied; the local evidence and last onboarding status of Engram, Context7, pi-subagents, `agent-browser`, and CodeGraph, and, when Codex is a registered host or its registration cannot be read, the Codex question card, and then the Codex wait floor, which has no onboarding status; when Pi is a registered host, the Pi subagent activation, which has no onboarding status; when Pi is a registered host, how to keep Pi's `codemode` tool enabled, without checking whether it is; and the validity of a repository's `## Hive` section, where a retired key (`Review`, `UI verification`, or `Delivery` with `automatic` or `interactive`) is reported as retired, asked each session, with its old value only informing that question's Recommended option, without blocking. `hive doctor`, `hive models` without a subcommand, and the views while no edit is confirmed SHALL NOT write files or state and SHALL NOT read host or provider configuration, except Codex's `config.toml` for the Codex wait floor row, which SHALL report whether the floor is set, partly set, not set, refused, or not checked because the file could not be read, whether Hive's state records lines it wrote there, and whether `config.toml.hive-backup` exists, without showing any text from the file, and pi-subagents' `extensions/subagent/config.json` under the Pi home for the Pi subagent activation row, which SHALL report whether `toolActivation` is eager as written by Hive, set by the user with its value, not set, or not read because the file could not be read safely, and SHALL name `hive install` when the key is not set, without showing any other text from the file. They SHALL execute no program other than `--version` of a detected host and read-only `git` queries, except that opening an edit panel in the Models view MAY run that host's model-listing command under the Per-role model overrides requirement. CodeGraph's evidence SHALL come only from finding its program on the `PATH`, without running it. Diagnostics SHALL detect `agent-browser` and a browser for it by reading `PATH` and files only; when `agent-browser` is absent, or present without a browser, its next step SHALL name `hive install`, and its record SHALL show the worst status of its onboarding steps. A session marked as predating the installed release SHALL be presented as an estimate, registered hosts whose sessions cannot be observed SHALL show a restart notice instead, except a host whose documentation states that it reloads its instructions, which SHALL say so. Text read from outside the manager SHALL be stripped of control characters before it is shown. `hive doctor` SHALL exit with a non-zero status, naming the Project section on standard error, when the checked directory is inside a Git repository whose root `AGENTS.md` exists and either cannot be read as a regular file within the size limit or holds a `## Hive` section with a blocking finding: a missing or empty required value, a base branch name Git rejects, an invalid `Delivery` or `Hive guidance` value, or a duplicated section. A base branch that could not be checked SHALL be a warning. When the repository has no `AGENTS.md` or no section, or the checked path does not exist, is not inside a Git repository, or `git` cannot run, `hive doctor` SHALL exit with a non-zero status only when `--project` was given explicitly. It SHALL exit with status 0 otherwise.

#### Scenario: Stale session
- **WHEN** a Claude Code or Grok session whose process is alive started before the installed release was last written
- **THEN** diagnostics marks it as started before the installed release and suggests restarting it.

#### Scenario: Unreadable session record
- **WHEN** a host's session record is unreadable, larger than 1 MiB, or in an unrecognized format
- **THEN** that host's session check is reported as unavailable with its reason, and the other sections still show.

#### Scenario: Incomplete project section
- **WHEN** a repository's `AGENTS.md` lacks a required `## Hive` value (`Project`, `Base branch`, `Tracker`) or a `Specs` path it gives does not exist
- **THEN** the Project check names each missing or invalid value and changes nothing.

#### Scenario: Blocking project finding fails the command
- **WHEN** `hive doctor` runs inside a Git repository whose `## Hive` section lacks a required value or has an invalid `Delivery` value
- **THEN** it prints the finding and exits with a non-zero status.

#### Scenario: Duplicated or oversized section file fails the command
- **WHEN** `hive doctor` runs inside a Git repository whose `AGENTS.md` holds two `## Hive` sections, or is larger than 1 MiB
- **THEN** it reports the finding and exits with a non-zero status.

#### Scenario: Other findings do not fail the command
- **WHEN** `hive doctor` finds drift, stale sessions, a retired key, or only warnings in the project section, or runs without `--project` outside a Git repository or in a repository without `AGENTS.md`
- **THEN** it prints them and exits with status 0.

#### Scenario: Explicit project without a section fails the command
- **WHEN** `hive doctor --project <repo>` runs on a Git repository whose `AGENTS.md` is missing or has no `## Hive` section, or `<repo>` does not exist or is outside a Git repository
- **THEN** it reports the finding and exits with a non-zero status.

#### Scenario: Retired key warns
- **WHEN** a repository's `## Hive` section declares `Review: /code-review` and `Delivery: automatic`
- **THEN** the Project check reports each as retired and asked each session, with the old value only informing the Recommended option, without blocking.

#### Scenario: Pi codemode guidance without reading Pi
- **WHEN** `hive doctor --full` runs with Pi registered while Pi's settings already enable `codemode`
- **THEN** the Integrations section shows a `Pi codemode` row that stays `not checked` and whose next step names `"defaultTools": ["+codemode"]`

#### Scenario: No Pi codemode row without Pi
- **WHEN** `hive doctor --full` runs and Pi is not a registered host
- **THEN** the Integrations section shows no `Pi codemode` row

#### Scenario: Codex wait floor read without repeating the file
- **WHEN** `hive doctor --full` runs with Codex registered and Codex's `config.toml` holds the wait floor together with other settings
- **THEN** the Integrations section shows a `Codex wait floor` row as applied, says whether Hive wrote those lines and whether the backup exists, and shows no other text from the file, and no other host or provider configuration is read.

#### Scenario: CodeGraph detected without running it
- **WHEN** `hive doctor --full` runs and a `codegraph` program is on the `PATH`
- **THEN** the Integrations section shows a CodeGraph row as detected with the program's path, and the program is not executed.

#### Scenario: agent-browser present without a browser
- **WHEN** `hive doctor --full` runs with `agent-browser` on `PATH`, no browser in the locations the installer checks, and its last Chrome step failed
- **THEN** the Integrations row names `hive install` as the next step, its record shows the failed step, and no program runs.

#### Scenario: Pi subagent activation read without repeating the file
- **WHEN** `hive doctor --full` runs with Pi registered and pi-subagents' `config.json` holds `toolActivation` together with other settings
- **THEN** the Integrations section shows a `Pi subagent activation` row with the key's state and, when Hive wrote it, says so, and shows no other text from the file.

### Requirement: Deployed skill resource links resolve to installed paths
The installer SHALL rewrite every inline `skill:owner/path` Markdown link outside code fences, in deployed role files and in the deployed global guidance block, to the resource's path in the skills directory for the install scope: the absolute path under `<home>/.agents/skills` for user scope, and the path relative to the project root of the host's project skills directory for project scope. Source content SHALL keep the `skill:` locator. A file shared by several hosts SHALL receive identical bytes for each of them, or the plan SHALL fail before any write.

#### Scenario: Role link at user scope
- **WHEN** a role whose source links `[browser automation](skill:flow-build/references/browser-automation.md)` is installed or updated at user scope
- **THEN** the deployed role file, including a Codex TOML role, links `<home>/.agents/skills/flow-build/references/browser-automation.md` and contains no `skill:` link

#### Scenario: Project scope stays portable
- **WHEN** the same role is installed at project scope for Claude
- **THEN** the deployed role links `.claude/skills/flow-build/references/browser-automation.md` and contains no absolute home path

#### Scenario: Unchanged second update
- **WHEN** `hive update` runs twice from the same committed revision
- **THEN** the second plan proposes no writes for the rewritten roles or block

### Requirement: Per-role model overrides
The manager SHALL let the user override the model and effort of one agent role on one registered user-scope host, through `hive models set` and `hive models reset` and through the Models view. Overrides SHALL be stored in Hive's state, SHALL NOT change release identifiers or release snapshots, and SHALL be applied by every later installation plan for that host, including updates and returns to a retained release. An override SHALL take precedence over the release's profile and the role's own effort. Applying or removing an override SHALL rewrite only that role's agent file on that host and SHALL keep the host's installation receipt consistent with the written files. Removing Hive from a host SHALL drop its overrides. An override SHALL be refused, without writing, when its host is not registered, its role is not in the host's installed release, its effort is set on a host that accepts none, is not one of `low`, `medium`, `high`, `xhigh`, `max`, and `ultra`, or is `ultra` on Pi, whose thinking levels end at `max`, its model is empty, longer than 200 characters, or contains a character outside letters, digits, and `._:/@+=[]-`, or applying it would change anything on the host other than agent files. The text commands SHALL accept any model the validation allows, whether or not the host lists it. Roles SHALL be grouped by the folder of their source (`content/agents/<group>/`); setting a group SHALL write an override with only the given parts to every role of the group, replacing each role's own override, and SHALL name before confirmation the roles that lose a part; resetting a group SHALL remove the overrides of its roles. On OpenCode, a new model without a chosen effort SHALL keep the profile's effort, including a variant embedded in the profile's model, without storing that effort in the override. The Models view SHALL offer, for the model, a filterable list made of `release default`, the effective model, the host's models, and a free-text entry. The host's models SHALL come from its listing command (`codex debug models`, `opencode models`, `pi --list-models`, `grok models`, `cursor-agent models`) or, for Claude Code, from the fixed aliases `fable`, `opus`, `sonnet`, and `haiku`, and for Antigravity, from the fixed agent model tiers `inherit`, `flash_lite`, `flash`, and `pro`; the command SHALL run only when an edit panel of that host is first opened in a session, as the binary found on `PATH`, without a shell, in a neutral working directory, detached from the terminal, with stdin from the null device, with a time limit after which its process group is terminated, and with a capped output whose excess is an error. With an explicit synthetic home no host command SHALL run. Internal host model caches SHALL NOT be read.

#### Scenario: Group set replaces own overrides
- **WHEN** a role has its own override and the user sets a model for its group
- **THEN** the confirmation names that role, and after applying every role of the group carries only the group's parts.

#### Scenario: Model list unavailable
- **WHEN** a host's listing command fails, times out, or exceeds the output cap
- **THEN** the list shows the reason and still offers the effective model and the free-text entry, and nothing is written.

#### Scenario: Override survives an update
- **WHEN** a role has a model override and a new release is installed with `hive update`
- **THEN** that role's agent file still carries the overridden model and effort, and the host's installation is reported as verified.

#### Scenario: Override removed
- **WHEN** the user resets a role's override
- **THEN** the role's agent file becomes byte for byte the file an installation without overrides writes.

#### Scenario: Unsupported effort
- **WHEN** the user sets an effort for a role on Grok, Cursor or Antigravity, or the effort `ultra` on Pi
- **THEN** the manager refuses it, names the reason, and changes nothing.

### Requirement: Project settings section editing
The manager SHALL let the user create or edit the `## Hive` section of the `AGENTS.md` at the root of a Git repository, through `hive project set` and through the Project view, after showing the section's lines before and after the change and asking for confirmation. The editable keys SHALL be `Project`, `Base branch`, `Tracker`, `Specs`, `Environments`, `Delivery` (only `direct-base`), `Completion`, and `Hive guidance`. It SHALL change only the given keys, preserve every other line of the file, its line endings and its permissions, append a missing section at the end of the file, and create `AGENTS.md` with only the section when the file does not exist. It SHALL refuse, without writing, a duplicate section, a symbolic link or non-regular file, a file larger than 1 MiB, a directory outside a Git repository, a missing or empty required value, a value with line breaks, control characters, or characters that would be stripped when shown, an unknown or retired key given by the user, a `Delivery` value other than `direct-base` given by the user, an invalid `Delivery` or `Hive guidance` value, a base branch name Git rejects, and a file that changed after the preview. A retired key already in the file SHALL be preserved unless the user unsets it. `Specs` SHALL be optional: it SHALL NOT be reported missing, `hive project set` SHALL NOT suggest it, and the manager SHALL NOT check change folders under it. A base branch or `Specs` path that is given and does not exist yet, and a `Completion` value without the `<state> on <ref> · <state> on <ref>` shape, SHALL be reported as a warning without blocking. Values suggested from the repository SHALL be labeled as suggestions until the user confirms them. When the repository root holds a `CLAUDE.md` that does not import `@AGENTS.md`, the preview SHALL warn about it and the manager SHALL NOT modify `CLAUDE.md`. This write SHALL NOT enter Hive's transaction journal.

#### Scenario: Section added to an existing file
- **WHEN** the user saves the section for a repository whose `AGENTS.md` has none
- **THEN** the section is appended at the end and every earlier byte of the file is unchanged.

#### Scenario: File changed after the preview
- **WHEN** `AGENTS.md` changes between the preview and the confirmation
- **THEN** nothing is written and the manager says the file changed since the preview.

#### Scenario: Declined edit
- **WHEN** the user cancels the confirmation
- **THEN** `AGENTS.md` and `CLAUDE.md` are unchanged.

#### Scenario: Retired key refused on set, removable on unset
- **WHEN** the user runs `hive project set --set "Review: /code-review"` on a section that already holds `UI verification: full`
- **THEN** the manager refuses the set naming `Review` as retired, and `hive project set --unset "UI verification"` removes the existing line.

#### Scenario: Retired Delivery mode refused on set
- **WHEN** the user runs `hive project set --set "Delivery: automatic"`
- **THEN** the manager refuses it naming `automatic` as a retired `Delivery` value and writes nothing.

### Requirement: One-line online installation
The repository SHALL provide `get-hive.sh`, a POSIX shell script that `https://hive.tricell.tech/install.sh` redirects to, which installs the latest published release, or the one named by `--version`, from GitHub Releases. Its origin SHALL be a fixed line that no environment variable or argument can change, and every request SHALL use HTTPS. The script SHALL follow at most 5 redirects, one at a time, and SHALL check each redirect's target before requesting it: the target SHALL use HTTPS, be on `github.com` or a subdomain of `githubusercontent.com`, and carry no userinfo. A download SHALL be refused and discarded when a target fails that check, and the refused target SHALL NOT receive a request. It SHALL verify the downloaded package against its `.sha256` file, reject archive entries outside the package's single root directory, keep the package in `${XDG_DATA_HOME:-$HOME/.local/share}/hive/packages/<label>/` without changing `PATH`, and then run that package's `install.sh` with the remaining arguments, reading from the controlling terminal. Without `--dry-run` it SHALL require a controlling terminal before any network request. Its whole body SHALL run from a function called on its last line, so a truncated download executes nothing. The script SHALL NOT be part of the package.

#### Scenario: Integrity failure
- **WHEN** the checksum does not match, the `.sha256` file is malformed or names another file, the release tag is invalid, a redirect leaves the allowed hosts or carries userinfo, a chain has more than 5 redirects, a download exceeds its limit, or an archive entry falls outside the package root
- **THEN** the script exits non-zero without running `install.sh`, sends no request to a refused redirect target or to any hop after it, leaves no partial package directory, and keeps an existing directory for the same package unchanged.

#### Scenario: No terminal
- **WHEN** the script runs without a controlling terminal and without `--dry-run`
- **THEN** it exits non-zero before any network request.

#### Scenario: Preview
- **WHEN** the script runs with `--dry-run`
- **THEN** it downloads, verifies, and keeps the package, and runs `install.sh --dry-run`, reading from the controlling terminal when one opens and leaving its input unchanged otherwise.

### Requirement: Transaction journal retention
After an operation commits, the manager SHALL keep at most the 10 most recent transaction journals in the `committed` or `recovered` phase and delete older ones, both for a plain apply and for an installation with optional steps. It SHALL NOT delete the journal named by a pending operation, the core journal referenced by a pending onboarding journal, or a journal in any other phase. When the manager cannot determine which journals are protected, it SHALL delete none. A pruning failure SHALL be reported as a warning and SHALL NOT fail the committed operation. The manager SHALL describe the transactions directory as recovery journals, not as backups.

#### Scenario: Old committed journals are pruned
- **WHEN** a twelfth operation commits while eleven earlier journals are committed
- **THEN** the ten most recent committed journals remain, including the new one, and the others are deleted.

#### Scenario: A journal needed for recovery is kept
- **WHEN** an operation commits while `pending.json` or `onboarding-pending.json` references an older journal
- **THEN** that journal remains regardless of its age.

### Requirement: Additional trackers in project settings
The `## Hive` section SHALL accept an optional `Other trackers` key after `Tracker`, holding one or more trackers separated by `; `, each as `<tool> · <location> · keys <PREFIX>[, <PREFIX>]`, while `Tracker` remains the required primary tracker and is not parsed. `Completion` SHALL accept one or more values separated by `; `, where at most one value without a prefix applies to the primary tracker and a value `<PREFIX>[, <PREFIX>]: <state> on <ref> · <state> on <ref>` applies to tickets with those key prefixes; each value SHALL be checked on its own. `hive doctor`, `hive project set` and the Project view SHALL validate and write both keys, and every finding on them SHALL be a warning that does not change the exit status.

#### Scenario: Valid additional tracker
- **WHEN** `hive doctor --project` runs on a repository whose section holds `Other trackers: Jira · example.atlassian.net · keys XYZ` and `Completion: XYZ: QA on qa · Done on production`
- **THEN** it reports no finding on `Other trackers` or `Completion`.

#### Scenario: Tracker without key prefixes
- **WHEN** a tracker in `Other trackers` lacks `keys <PREFIX>`, or a prefix appears in two trackers
- **THEN** `hive doctor` warns naming the tracker or the prefix, and exits with the status it would have without that finding.

#### Scenario: Malformed or undeclared Completion value
- **WHEN** a `Completion` value after `; ` does not match `<state> on <ref> · <state> on <ref>`, or names a prefix that no tracker in `Other trackers` declares
- **THEN** `hive doctor` warns naming that value or prefix.

#### Scenario: Editing the key
- **WHEN** the user sets `Other trackers` with `hive project set` or the Project view
- **THEN** the line is written in key order when the section is new, or after the last item of an existing section like any new key, and every other line of the section is unchanged.

### Requirement: Complete update from a published release
For a migrated release installation, `hive update` without an explicit source SHALL resolve a stable published release from Hive's fixed origin and update the executable and all registered user-scope hosts without requiring Git, Go or a checkout. The result SHALL identify the previous and target product versions and SHALL report success only after both the core and command activation complete. It SHALL preserve the core's conflict and shared-resource protections and SHALL NOT execute optional provider installation steps implicitly.

#### Scenario: Complete release update
- **WHEN** a migrated installation runs update and the operator confirms a compatible newer stable release
- **THEN** the retained target package supplies the executable and content, registered hooks point to that package's real executable, and the stable user command selects that executable.

#### Scenario: Exact version and compatibility
- **WHEN** the operator supplies `--version X.Y.Z`
- **THEN** update selects exactly that version, shows an explicit downgrade when applicable, and refuses an absent or incompatible update protocol or state schema before applying changes; default selection never implicitly downgrades or installs a prerelease.

### Requirement: Verified update preparation and frozen plans
Release update SHALL verify HTTPS and permitted hosts on every redirect, bounded downloads, archive checksum, entry paths/types/limits, platform and bootstrap executable identity before executing a downloaded binary. The target executor SHALL validate the complete package and installed state before applying. The launcher SHALL invoke only a fixed internal protocol with bounded structured input/output, without a shell or executable commands supplied by package metadata. A preview or cancellation SHALL leave active installation, state, command and persistent package storage unchanged and remove its disposable inputs. Without a terminal, a non-preview update without `--out` SHALL fail before downloading. `--out` MAY retain a verified package and private parent plan; it SHALL NOT activate them.

#### Scenario: Invalid remote input
- **WHEN** a download, redirect, checksum, package identity, platform, bootstrap protocol or archive boundary is invalid
- **THEN** update rejects it before executing its binary or changing active installation files.

#### Scenario: Offline saved plan
- **WHEN** `hive apply --plan` receives a complete-update plan
- **THEN** it uses only the pinned package, executor, core plan and fingerprints, without resolving latest or downloading; changed bytes or stale state/destinations are refused before core writes.

### Requirement: Managed stable command and package migration
A managed release installation SHALL retain immutable versioned packages and register `~/.local/bin/hive` as its stable command without editing PATH. The online bootstrap and offline package installer SHALL support migration to that command using the same activation coordinator. Source-checkout installation SHALL NOT implicitly adopt or create the release command. A non-owned command destination SHALL be a conflict. Removal SHALL remove only an owned unchanged command and SHALL preserve retained packages and user modifications.

#### Scenario: Initial migration
- **WHEN** the operator runs the updated installer for an existing package installation and the command destination is absent or owned unchanged
- **THEN** one confirmed installation migrates hooks and command to the new package, and repeating it is idempotent.

#### Scenario: Foreign executable
- **WHEN** the stable command destination contains an unowned file or link
- **THEN** installation reports the conflict and a usable package path without overwriting or adopting the destination.

### Requirement: Package-bound preview executable destination
Release preparation SHALL distinguish its temporary preparation executable from the final executable destination bound to the verified package manifest. A preview MAY render hooks for that final destination before the package exists there, but SHALL NOT write or retain that destination, put a temporary executable path in hooks, or accept a generic unverified executable-path override. Before applying hooks, the target package SHALL exist at the pinned canonical destination and its executable SHALL satisfy the regular-file, path and digest validations. Source and ordinary install validation SHALL retain their current executable checks.

#### Scenario: Preview before first package retention
- **WHEN** a compatible target package is prepared temporarily and its final store directory does not exist
- **THEN** preview renders the final hook executable paths without persistent package writes, and application refuses until the exact package is materialized and verified there.

### Requirement: Update coordination and commit-boundary recovery
A versioned parent journal independent of the core state schema SHALL bind the target package, verified executor, frozen plan, command fingerprint and core transaction before mutation. Its association with durable child commit evidence SHALL survive a lost process response; required journals and packages SHALL remain retained while pending. Before core commit, recovery SHALL recover incomplete core writes and retain the previous command. After core commit, recovery SHALL preserve committed integrations and finish command activation using the retained target executor without network access. It SHALL NOT claim rollback of a committed core. Altered command or package bytes SHALL be conflicts rather than overwritten or accepted. A pending update SHALL block competing aware core mutators; lock acquisition SHALL have one documented order. Reads and recovery routing SHALL inspect the parent before decoding an unsupported core schema.

#### Scenario: Crash before child commit
- **WHEN** update stops with incomplete child writes and no durable commit
- **THEN** recovery uses the recorded executor and association to recover those writes and leaves the previous command selected.

#### Scenario: Crash after commit before activation
- **WHEN** the child commits and the process stops before recording its response or activating the command
- **THEN** recovery determines commit from the bound durable journal and completes activation with the target executor, including when the previous launcher cannot read the new core schema.

#### Scenario: Concurrent operation or changed link
- **WHEN** another aware mutator encounters the pending parent or activation sees a different command fingerprint
- **THEN** it does not overwrite the competing state and explains the pending recovery or path conflict.

### Requirement: Unified terminal update experience
The Update terminal view SHALL offer Release and Source modes using the same preparation, confirmation, frozen plans, activation and recovery contracts as the text commands. It SHALL show current/target versions for a release, preserve existing terminal component patterns and expose actionable no-host, network, conflict and pending-recovery states. Success SHALL explain session reload requirements and report a still-running viewer with a different revision without restarting it.

#### Scenario: Release view and retry
- **WHEN** release preparation fails and the operator retries or switches to Source
- **THEN** the view prepares through the shared backend without applying incomplete bytes or silently changing its source.

### Requirement: Pi subagent tool active from the start
When a user-scope install, package installation or committed-source update plan includes the Pi host, the manager SHALL plan setting `toolActivation` to `"eager"` in pi-subagents' `extensions/subagent/config.json` under the plan's Pi home when that key is missing, so that the `subagent` tool is active from a session's first request; the summary SHALL show the path, the key, the value and that open Pi sessions need a restart. When Hive's state records that it wrote the key for that same path and the file still holds `"eager"`, the plan SHALL report it as already applied and SHALL carry the record forward. When the key is present with any other value, or holds `"eager"` that Hive's state does not record, the plan SHALL write nothing, SHALL record nothing, and SHALL report the value as set by the user. When the file is not a JSON object with unique keys, is a symbolic link or not a regular file, exceeds 1 MiB, or its folder cannot be written safely, the plan SHALL write nothing and SHALL report the key and value as a manual step. When Hive's record is for another Pi home, the plan SHALL write nothing for the new home and SHALL report the record it keeps. A migration from the legacy installer that edits the same file SHALL be planned together with this step, so that apply does not report its own migration as a concurrent change. Apply SHALL revalidate the file's fingerprint, copy an existing file to `config.json.hive-backup` when no such copy exists, insert only that key while keeping the other keys, their values and their order, keep an existing file's mode and create a new file with mode 0600 and its folders with mode 0700, and record in Hive's state the path, the value written, whether Hive created the file, the folders it created and whether it created the backup, never the file's other content. A failed apply or an interrupted removal SHALL be recovered at the key level from the journal: recovery removes a key that apply inserted, or restores a key that removal deleted, and never rewrites the file's other content. Removing Pi with `hive plan remove` SHALL delete the key only when the state records that Hive wrote it and the value is still `"eager"`, SHALL delete the file and the folders only when Hive created them and nothing else is left in them, and SHALL delete the backup only when Hive created it and the key was removed; it SHALL report each thing it leaves. Complete release updates SHALL NOT plan this step and SHALL reject a plan that carries it. A committed-source update whose only difference is this step SHALL NOT be treated as unchanged. Tests SHALL use a synthetic Pi home.

#### Scenario: Key missing
- **WHEN** a user-scope install that includes `pi` finds `extensions/subagent/config.json` absent, or a JSON object without `toolActivation`
- **THEN** the plan shows the step, apply writes `"toolActivation": "eager"` and leaves every other key, value and their order unchanged, and the state records what Hive wrote.

#### Scenario: Key Hive wrote earlier
- **WHEN** a later committed-source update finds `"toolActivation": "eager"` and the state records that Hive wrote it for that path
- **THEN** the plan reports the step as already applied, writes nothing and keeps the record.

#### Scenario: Key set by the user
- **WHEN** the file holds `toolActivation` with a value Hive's state does not record
- **THEN** the plan writes nothing, records nothing, and reports the value as set by the user.

#### Scenario: Removal after the user changed the value
- **WHEN** `hive plan remove` targets Pi and the state records the key, but the file now holds another value
- **THEN** the key and the file are left as they are and the report says so.

### Requirement: Antigravity user-scope adapter
The manager SHALL support Antigravity (the `agy` CLI and the Antigravity App, which share `~/.gemini/config`) as a user-scope host only, resolving its home to `~/.gemini/config` under the selected home and refusing `--scope project` with the unsupported-scope error. It SHALL expose each Hive skill as a relative symbolic link `<AntigravityHome>/skills/<skill>` to the shared store `~/.agents/skills/<skill>`, registered as a consumer of that shared resource, and SHALL leave every link, rule, agent and hook it does not own unchanged. Hive SHALL NOT write `~/.gemini/GEMINI.md`.

#### Scenario: Project scope requested
- **WHEN** a plan selects Antigravity with `--scope project`
- **THEN** it fails with the unsupported-scope error and proposes no writes.

#### Scenario: Foreign skill link present
- **WHEN** `<AntigravityHome>/skills/` already holds another tool's link and Hive installs, updates or removes Antigravity
- **THEN** that link keeps its target and Hive adds or removes only its own skill links.

### Requirement: Hidden skills per host
When a released skill's frontmatter sets `disable-model-invocation: true`, the manager SHALL generate `agents/openai.yaml` with `policy.allow_implicit_invocation: false` in that skill's installed directory, recorded as a generated managed target. A second update with unchanged content SHALL write nothing; the file SHALL be removed when the skill loses that frontmatter or leaves the release, and reinstalled when deleted, as any managed content. A hand-written `agents/openai.yaml` SHALL be rejected, from a stored release and from a source checkout alike. Skills without that frontmatter SHALL install unchanged, and `SKILL.md` SHALL be installed byte for byte. Every host's catalog link or path, Antigravity's included, SHALL be created as for any skill.

#### Scenario: A hidden leaf installed at user scope
- **WHEN** a release containing a skill with `disable-model-invocation: true` is applied at user scope
- **THEN** `~/.agents/skills/<skill>/agents/openai.yaml` holds the generated policy and every host's link or path for that skill exists.

#### Scenario: A hand-written host file
- **WHEN** a stored release or a source checkout includes `agents/openai.yaml` written by hand in a skill folder
- **THEN** validation rejects it before any managed write.

#### Scenario: A skill loses the flag
- **WHEN** an update ships a skill without `disable-model-invocation: true` that previously had it
- **THEN** the generated `agents/openai.yaml` is removed and nothing else in the skill changes.

### Requirement: Generated stage packets per flow
When a released skill holds `assets/stage.json`, a JSON object whose keys match `^stage(-[a-z]+)?$` and whose values are ordered arrays of paths relative to `content/skills/`, the manager SHALL generate in that skill's installed directory one packet `<key>.md` per key, for every host that installs the skill, recorded as a generated managed target. Each packet SHALL hold its members' text in array order, each without frontmatter and under a heading `## <member>`, where a member's name is its manifest path without `.md` (such as `hive-core/messages/questions`), and SHALL end with the line `<!-- hive packet end: <key> · <member>,<member>,… -->` naming every member in order. A link without an anchor to another member of the same packet SHALL point to that member's heading in the packet; a link with an anchor, to another member or within a member, SHALL point to the member's file in the installed store with its anchor; every other relative link, reference-style definitions included, SHALL be rewritten so it resolves from the packet's directory in the installed store; and the rendered packet SHALL be added to the files and anchors its links are validated against, as a release file's are. A release SHALL be rejected when the manifest is malformed, has an unknown key, names a missing member, or renders a packet over 24,000 bytes or 1,000 lines. A second update with unchanged content SHALL write nothing; a packet SHALL be removed when its key, its manifest or its skill leaves the release, rewritten when a member changes, and reinstalled when deleted, as any managed content. A hand-written `stage*.md` in a source skill directory SHALL be rejected, from a stored release and from a source checkout alike. When the manager retires a Hive skill directory, after the retirement is recorded, it SHALL also remove the regular `*.pyc` files of each `__pycache__` directory in it, checked without following links, and those directories once empty; it SHALL refuse a `__pycache__` that is a link, SHALL keep a directory that holds any other file, and SHALL report each kept directory in the apply output.

#### Scenario: A flow with one packet
- **WHEN** a release holds `content/skills/flow-build/assets/stage.json` as `{"stage": [three rule leaves]}`
- **THEN** each host's installed `flow-build` directory gets `stage.md` with the three leaves' text in that order, without frontmatter, and its links resolve in the installed store.

#### Scenario: A flow with two packets
- **WHEN** `flow-verify/assets/stage.json` holds the keys `stage-entry` and `stage-exit`
- **THEN** the installed `flow-verify` directory gets `stage-entry.md` and `stage-exit.md` with their own members.

#### Scenario: A member changes
- **WHEN** an update changes one rule leaf a manifest lists
- **THEN** that leaf and the packets that list it are rewritten and no other managed file changes.

#### Scenario: A packet over its limit or a bad manifest
- **WHEN** a packet would render to more than 24,000 bytes or 1,000 lines, or a manifest has an unknown key or a missing member
- **THEN** the plan fails before any write and names the manifest, the packet and the reason.

#### Scenario: A hand-written packet
- **WHEN** a source checkout holds `content/skills/flow-build/stage.md`
- **THEN** the release is rejected with a message that names the file.

#### Scenario: A retired skill with a Python cache
- **WHEN** an update retires a Hive skill directory whose `scripts/__pycache__/` holds only `.pyc` files
- **THEN** the directory is removed whole, a directory holding any other file is kept and named in the apply output, and a `__pycache__` that is a link is left untouched and reported.

### Requirement: Declared domain folders of a skill
A released skill MAY hold `assets/domains.json`, a JSON object whose one key `domains` is an array of unique kebab-case folder names, none of them `references`, `scripts`, `assets`, `playbooks` or `agents`, each an existing, non-empty folder at the top of that skill. The manager SHALL install, for every host that installs the skill, the resources below each listed folder as it installs those of `references/`, and SHALL validate the Markdown links in them as it validates those of `references/`. A first-level folder of a skill that is neither one of the four fixed folders nor listed SHALL NOT be installed. The manager SHALL check the manifest against the release's own files, whether the release comes from a source checkout or from a stored release, and SHALL reject the release before any write, naming the manifest and the reason, when the manifest is not that object, has another key, repeats a name, uses a reserved name, lists a folder that does not exist or holds no file, or when the release holds a file in a first-level folder of that skill that is neither fixed nor listed. Recorded state that names a resource under a listed folder SHALL be accepted as any recorded skill resource.

#### Scenario: A skill with two domains
- **WHEN** `content/skills/hive-core/assets/domains.json` is `{"domains": ["git", "review"]}` and the skill holds `git/git-commit.md`, `review/blast-radius.md` and `notes/draft.md`
- **THEN** each host's installed `hive-core` gets `git/git-commit.md` and `review/blast-radius.md`, their links are validated, and `notes/draft.md` is not installed.

#### Scenario: A bad domain manifest
- **WHEN** a domain manifest names a missing or empty folder, repeats a name, uses `references` or `agents`, or has a key other than `domains`, or a stored release holds a file in an unlisted first-level folder
- **THEN** the plan fails before any write and names the manifest and the reason.
