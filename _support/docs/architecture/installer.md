# Installer, release installation and legacy migration

Users download the complete archive for their operating system and architecture,
extract it, close affected CLI sessions, and run `./install.sh` from a terminal.
The automatic GitHub **Source code** archives do not contain an executable.
Installation does not require Go, Git, GitHub CLI, authentication in the terminal,
sudo, or PATH changes, and it downloads nothing except in the Pi case described
below. Private release access remains controlled
by the repository. Publishing a package is separate from building it.

```sh
./install.sh
./install.sh --dry-run
./install.sh --hosts codex,claude,grok,pi,opencode,cursor,antigravity
```

The entrypoint verifies the package platform and binary checksum before invoking
the bundled manager. The manager verifies the complete package inventory before
planning. A source checkout installs through a built binary (`go build -o <path> ./tooling/cli`, then `<path> install`): every user-scope install registers session hooks that run that binary, so a temporary `go run` binary is refused.
The package installer never falls back to compiling or downloading missing files.
`hive --version` prints the product version of the running manager; a checkout
without `VERSION` or a release label is reported as a development build.

## One-line installation

```sh
curl -fsSL https://hive.tricell.tech/install.sh | sh
curl -fsSL https://hive.tricell.tech/install.sh | sh -s -- --dry-run
curl -fsSL https://hive.tricell.tech/install.sh | sh -s -- --version 0.1.0 --hosts claude,codex
```

`https://hive.tricell.tech/install.sh` redirects to `get-hive.sh` on `master`.
The script automates the manual steps below with the same checks and needs
`curl`, `tar`, `gzip` (GNU tar runs it to read the `.tar.gz` package), `shasum` or `sha256sum`, and basic POSIX utilities (`mktemp`,
`uname`, `find`, `wc`, `mv`, `rm`, `rmdir`, `mkdir`); it checks for them before
any download. `--help` prints its usage. It:

1. Resolves the latest release from the `releases/latest` redirect, or uses
   `--version`.
2. Downloads `hive-<version>-<os>-<arch>.tar.gz` and its `.sha256` file over
   HTTPS. `curl` follows no redirect itself: the script requests one hop at a
   time, at most 5 redirects, and checks each next URL before requesting it.
   It must use HTTPS and be on `github.com` or a subdomain of
   `githubusercontent.com`, and the hop's `Location` must carry no userinfo
   (`user@host`), read both from the header `curl --dump-header` records and
   from `%{redirect_url}`, since some `curl` builds drop userinfo from the URLs
   they report. A refused hop never receives a request, so neither a disallowed
   host nor userinfo sent as `Authorization: Basic` leaves the machine. The
   origin is fixed in the script and no environment variable or argument
   changes it.
3. Verifies the checksum and rejects archive entries outside the package's
   single root directory or of a type other than directory or regular file.
4. For a package with the update bootstrap, extracts to a private temporary
   directory and invokes its installer. On confirmation the manager verifies and
   retains the package by version, then registers `~/.local/bin/hive` without
   editing `PATH` or adopting an unowned destination. An offline package uses
   the same local import: its source kind is `directory`, with no invented
   archive digest. Existing retained packages are verified before reuse.
5. Passes every argument except `--version` to the installer. Without
   `--dry-run` it requires a controlling terminal before downloading. A preview
   of a bootstrap-enabled package removes its temporary inputs and changes no
   host or persistent package store. Older packages without the bootstrap use
   the legacy path, which keeps the downloaded package even for a preview.
   Flags may be written as `--flag`, `-flag`, or `--flag=value`.

Its whole body runs from a function called on its last line, so a truncated
download executes nothing. Existing installations need this updated installer once to
migrate; subsequent complete updates use `hive update` with compatible packages.
Release 0.9.0 introduces the protocol and compatible installer; 0.8.0 and
earlier installations must migrate once. The script is
not part of the package, and the package installation itself remains
network-free. The checksum has the limit described below.

## Installing from a GitHub Release

Packages are published as GitHub Releases assets, one archive per supported
platform with its `.sha256` checksum file beside it. The `bootstrap.sh` script
and `hive bootstrap` subcommand of earlier development builds were retired in
0.1.0; the one-line installation above replaces them with a shell-only script.
To install by hand, download the archive for your platform and its `.sha256`
file from the release page, verify the checksum, extract, and run the installer
from a terminal.

```sh
shasum -a 256 -c hive-<version>-<os>-<arch>.tar.gz.sha256
tar -xzf hive-<version>-<os>-<arch>.tar.gz
cd hive-<version>-<os>-<arch>
./install.sh
```

The checksum file names the archive, so run `shasum -a 256 -c` in the directory
that holds both files. The checksum detects a corrupted or truncated download; it
is not an independent signature, because it comes from the same release page.

An interrupted installation is finished with `./install.sh` or `hive recover`.

## Interaction

`install` detects CLI executables, registered consumers, and recognized legacy
resources. It displays selected hosts, destinations and recovery journal location,
then asks for one affirmative terminal confirmation. Cancellation, EOF and piped
input cannot apply changes. `--dry-run` is read-only and works without a terminal
when `--hosts` selects the hosts; choosing hosts interactively needs one. It lists the destinations grouped by host root and the files whose content changes (at most 40); `--dry-run --full` lists every destination path.
An already current installation exits without rewriting files or asking again.
Hive installs no CLI executable except `agent-browser`, and only with consent (below); with consent it runs a host's own command that writes a host configuration file (`pi install`, `codex features enable`), and with consent it writes two keys of Codex's `config.toml` itself (the Codex wait floor, below), as [optional tool dependencies](tool-dependencies.md#boundaries) states. `--hosts` selects configuration consumers;
shared legacy resources can require selecting additional consumers together.

After the hosts, the installer offers optional capabilities for the selected
hosts: Engram, Context7, `agent-browser`, CodeGraph for Claude, Codex, Cursor or
OpenCode (Antigravity gets Context7 and `agent-browser` only), only with the Pi host pi-subagents, and only with the Codex host the
Codex question card (`codex-question-card`) and the Codex wait floor (`codex-wait-floor`).
Their inventory and limits are in [optional tool dependencies](tool-dependencies.md).
Engram, Context7 and CodeGraph have no provider recipes: a selected one is shown with its
official source and the reason it is manual, and no provider process runs.
`agent-browser` has one of the two recipes: in an interactive install on macOS arm64
with Homebrew, or on Linux amd64 with Node 24 or later and a writable global npm
prefix, the summary shows the exact commands before consent (`brew install
agent-browser` or `npm install -g agent-browser`, then `agent-browser install`
only when no browser is found, which downloads Chrome for Testing), states that
the latest version is installed and that Homebrew also installs Node, and runs
them after consent without a shell, with empty standard input, in their own
process group and with a 15-minute limit. Each step is recorded as verified,
failed or skipped by its own check; a failed step shows its message in the
result detail, an interrupted one is recorded as failed, never unknown, and a
later install offers only the Chrome step when `agent-browser` is present
without a browser. Elsewhere, or when a prerequisite is missing, it is manual
with the reason. Non-interactive sessions, `--dry-run` and a synthetic `--home`
run no program. The Codex question card is the other recipe: when the Codex host
is selected, `codex` is on `PATH` and, in an interactive install, one probe of
`codex features list` (bounded, 30 s) reports `default_mode_request_user_input`,
the capability is offered selected by
default (the text installer says so on its line and accepts the default
selection with Enter, or `none` to skip; the capabilities view starts it
checked and it can be unchecked), the summary shows the command and its effect
before consent, and after consent Hive runs `codex features enable
default_mode_request_user_input` through the same bounded runner: Codex's own
writer adds `default_mode_request_user_input = true` to `[features]` in
`config.toml` under the Codex home (`CODEX_HOME`, by default `~/.codex`), which
makes Codex show its question card in Default mode. The step is recorded as
verified by reading that file (the `[features]` table, also quoted, or the
root `features.<key>` form), so an interruption after Codex wrote it is not a
failure; when Codex reports success but the file does not confirm the setting,
the step fails with a message naming the checked path; the step's captured
output is never stored, so a Codex parse error cannot copy a line of
`config.toml` into the journal; a Codex without the `features` subcommand fails
with a message that names the required version (0.163.0 or later); when the
probe does not report the feature, without `codex` on `PATH`, or under a
synthetic `--home`, the capability is manual with the reason and is not
selected by default (a dry run or a non-interactive session runs no probe and
lists the offer from the `PATH` lookup alone). `hive update` never offers it; `codex features disable
default_mode_request_user_input` turns it off, and Hive never reverts it.

The Codex wait floor (`codex-wait-floor`) is the one capability where Hive
writes a host configuration file itself, with no external command. It is offered
by `install` and by committed-source `hive update`, only in an interactive session and only while
Codex's `config.toml` does not already hold the setting (an applied file skips
the offer without a version probe, also in a dry run; a dry run with the setting not applied offers nothing, and neither does a project-scope install). Otherwise one probe of
`codex --version` must report 0.164.0 or later, the first release with the
`[features.multi_agent_v2]` table; with an older Codex, without `codex`, or under
a synthetic `--home`, the capability is not offered. It is selected by default.
After consent Hive inserts `min_wait_timeout_ms = 300000` and
`default_wait_timeout_ms = 600000` under `[features.multi_agent_v2]` in
`config.toml` under the Codex home, touching no other line (a missing file is created with mode 0600, and the `[features.multi_agent_v2]` header is added when Hive creates the table), so a parent agent
waiting on a delegated child no longer wakes every 60 seconds. The minimum
applies to Codex's v2 multi-agent runtime; v1 is not verified. When
`config.toml` exists, Hive copies it to `config.toml.hive-backup` (mode 0600) in
the same folder before the first write, keeps the oldest copy if one exists, and
rereads the result. Its journal
records only the file's fingerprints before and after and the lines it inserted,
never the file's bytes, because `config.toml` can hold secrets. When Hive cannot
edit the file safely (a conflicting value, an unreadable or oversized file, an
unsupported layout) it writes nothing and the offer becomes a manual step that
names the lines to add by hand. `hive plan remove` for the codex host removes
only the recorded lines that still have their values, then deletes the backup
Hive created after a clean revert. Lines that changed stay and are reported; a
backup Hive created is kept, with a note, when the revert is not clean; a backup
Hive did not create is kept without a note. An interrupted `plan remove` does not insert the
lines again. `hive doctor --full` shows a `Codex wait floor` row with the file's state
and whether the backup exists (`hive doctor` prints the row only when the floor is not applied or Hive cannot edit the file). Limitation: an older Hive binary that rewrites
Hive's state drops the record, and then `plan remove` leaves the lines in place.

For install and committed-source update, a further case is Pi: when the Pi host is selected in a user-scope install and Pi's
`settings.json` is missing or does not list pi-subagents, Hive itself runs
`pi install npm:pi-subagents` (the `pi` executable must be on `PATH`),
which downloads that package from npm. A settings file that already lists
pi-subagents makes Hive skip the step, and a conflicting entry stops the plan.
Release update instead blocks before core writes or command activation if that
declaration is missing or needs repair, preserves settings, and directs the user
to a separate `hive install`; it does not run Pi or other optional providers.
Package installation is therefore network-free except for this step and the consented `agent-browser` steps; the Codex question card step runs a local program only, and the Codex wait floor runs none. The core is
installed first; the installer then lists each selected capability with its
reason and next action and exits non-zero, so a manual capability is never
mistaken for an installed one, while the core remains installed.

If a transaction is pending, the installer offers recovery instead of installation.
After recovery, rerun the installer. Unknown or conflicting state is preserved.
Open new CLI sessions after success; filesystem verification does not demonstrate
model behavior or refresh existing sessions.

`--home` selects a synthetic home, ignoring environment path overrides and real
executables during discovery. `--state-dir` explicitly selects the private manager
state. These options support fixtures without touching the everyday installation.
Lower-level `plan`, `apply`, `status`, `remove` planning and `recover` remain available.
When migration edits include private legacy configuration, `plan --out` refuses to
save the plan outside protected state. Use `hive install` for that one-session
preview and apply flow; it keeps the plan in memory and journals private bytes
under the manager state directory.

## Legacy boundary

The embedded catalog recognizes Hive master revision
`16e7d3357a3c41530d5e31460c3024872566f3c7`. It checks known paths in effective and
historical default homes, the Claude path manifest, and shared/Pi hashed manifests.
Manifest claims never authorize arbitrary paths or content. Recognized bytes may
be migrated without a manifest. Unknown revisions, edited candidates or unsafe
links stop planning before installation writes.

Pi templates are compared after the historical `__HIVE_PI_ROOT__` substitution.
The known package patch is reversed only with exact pre/post hashes; the package
itself is preserved. Hook registrations are removed before their executables.
Shared resources require their affected consumers together. Extra user files,
credentials, histories, Engram, third-party configuration, backups and the legacy
source checkout are preserved. The old deployment script is never executed.

Migration uses the existing journal and recovery engine. State v5 records the
examined host/root coverage and detector version only after post-write verification.
Existing rebuild state without this receipt is still inspected. A recognized
reappearance of legacy files triggers another migration proposal. Old journal
hashes remain recoverable; older saved plans must be regenerated before applying.

macOS keeps `~/Library/Application Support/tricell-hive`. Linux defaults to
`$XDG_STATE_HOME/tricell-hive` or `~/.local/state/tricell-hive`; an existing state at
the historical macOS-style path is reused if it is the sole location. Two existing
locations require an explicit `--state-dir`; state is never silently moved.

## Building and verification

Maintainers need the Go version declared in `go.mod`. Build local packages with:

```sh
go run ./tooling/package --out ./dist
```

The builder freezes the source inputs, computes a source identity, and produces
macOS ARM64 and Linux ARM64/AMD64 archives with preserved executable modes and deterministic
archive metadata under `versions/<version>/<os>-<arch>/`, each with its `.sha256` checksum. A version already present in
the output directory is refused before anything is built, so a published label is
never rebuilt with different content; build all platforms of a version in one run.
`--platforms linux/arm64` can select a subset. Building publishes nothing; a
release uploads only the `.tar.gz` archives and their `.sha256` files.
macOS Intel is unsupported and is rejected even when requested explicitly.

Run `go vet ./...` and `go test ./...` locally, with the race detector as
[CONTRIBUTING.md](../../../CONTRIBUTING.md#run-the-full-local-test-suite) sets, followed by the actual
packaged installer in synthetic homes. Native execution coverage must be reported
separately from cross-compilation. Do not distribute an architecture merely because
its cross-build passed; validate installation and recovery in a compatible runtime.
Actual releases, signing/notarization arrangements if required by a recipient's
OS policy, and installation into real user homes remain separate delivery actions.
