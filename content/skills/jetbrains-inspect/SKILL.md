---
name: jetbrains-inspect
description: "Run the code inspections of the JetBrains IDEs installed on this Mac, such as WebStorm, GoLand, IntelliJ IDEA or DataGrip, with no IDE window open and without writing to the repository, and report what they find (errors, redundant code, suggestions) in a short summary. Use only when the user types this skill's command or names it; never on your own initiative. Not for fixing the findings, for CI, or for Qodana."
disable-model-invocation: true
---

# JetBrains inspect

The JetBrains IDEs run hundreds of inspections that no compiler or linter runs: values that may be null, promises nobody awaits, unused exports, deprecated APIs, redundant code. This skill runs them from the command line through each IDE's `inspect.sh`, with no IDE window, and returns a summary short enough to act on. The user needs a JetBrains licence that covers the IDE; the skill uses the one already set up on this machine.

## Start

Run only when the user typed this skill's command or asked by name for it to run. A message that only mentions it, such as a question about what it does, is not a start: answer it and run nothing, since a host that cannot hide this skill may still offer it.

The command is a complete request, as [hive-mode](../hive-mode/SKILL.md) step 0 sets: it changes no file of the repository, so it runs and reports with no plan, no delivery round and no review question. It fixes nothing. When the user then asks to fix some findings, that request takes the normal route.

## Arguments

`/jetbrains-inspect [path] [ide]`

- No path: the uncommitted changes, new untracked files included. JetBrains reports every problem in a changed file, including the ones that were already there. With no uncommitted changes, nothing runs and the script lists the folders to choose from, as step 4 sets.
- A path: that folder, relative to the repository root.
- An IDE, by name or product code, such as `GoLand` or `GO`: that IDE only. Without it, the script picks one installed IDE per technology of the scope, such as WebStorm for TypeScript and GoLand for Go, and runs each IDE once.

## Steps

1. Run `python3 -I <this skill's folder>/scripts/jetbrains_inspect.py ides` ([script](scripts/jetbrains_inspect.py)). It lists each installed JetBrains IDE that can inspect from the command line, with its version, product code and technologies. When it finds none, say so, name the IDE that would cover the repository's languages, which the user can install from JetBrains Toolbox, and stop.
2. When the scope holds Java or Kotlin, say in one line, before the run, that opening a Gradle or Maven project without the IDE window can run its build scripts and download its dependencies.
3. Run `python3 -I <this skill's folder>/scripts/jetbrains_inspect.py run --repo <repository root>`, adding `--path <folder>` and `--ide <code>` from the arguments. Give the command a 10-minute timeout, or run it in the background as [waits](../hive-core/build/background-wait.md) sets: one IDE takes about one or two minutes, and the script stops itself before 10 minutes.
4. Read the exit status:
   - `0` with a first line that starts `Nothing to inspect`: no IDE ran, so report no counts. When the script lists folders, which it does for the uncommitted changes of a clean tree, ask which one to inspect as [questions](../hive-core/messages/questions.md) sets, with one option per listed folder and one for the whole repository, the path `.`, and once answered run steps 2 and 3 again with `--path` set to it. When it lists none but suggests `--path .`, offer the whole repository as the one option. Otherwise pass on its line and stop.
   - `0` otherwise: the inspection ran. Report as step 5 sets.
   - `2`: the script refused and ran nothing, such as when no installed IDE covers a technology of the scope. Pass on its line with what the user can do, such as installing that IDE, and stop.
   - `1`: an IDE run failed or timed out. Report it as a blocker with the script's line, as [reasons and blockers](../hive-core/messages/reasons-and-blockers.md) sets.
5. Report the findings, ending as [report endings](../hive-core/messages/report-endings.md) sets for an analysis: the counts by severity, then the errors and warnings with `path:line` and what each says, then the weaker ones grouped by inspection, and the path of the full report the script names. Point out a finding that contradicts the code you can see, such as a variable the code keeps on purpose, instead of passing it on as a defect. One reply of the block can name the findings to fix.

## What the run leaves untouched

- **The repository.** WebStorm and DataGrip open a project the script generates in a new temporary folder, whose content root is the repository. That project leaves out the folders Git ignores except `node_modules`, which resolves imports, the repository's `.idea`, the `secrets` and `_support/secrets` folders, every linked folder, every `.env*` file or folder and file that usually holds credentials (such as `.npmrc`, `credentials.json`, `*.pem` or an SSH key), and each linked file that points outside the repository. It has no Git settings, so the IDE runs no Git command. The repository's inspection profile, scopes and SQL dialects are copied into it. IntelliJ IDEA, Android Studio, GoLand and PyCharm, which can import a Gradle or Maven build, sync Go modules or set up a Python interpreter that writes into the tree, inspect a copy-on-write clone instead, made only when one of them runs, without the `.env*` files and folders other than Python virtual environments, the credential files and the `secrets` folders. The script deletes both at the end and never writes to the repository or its Git index.
- **The IDE's own settings and caches.** Each run uses a temporary copy of the IDE's configuration, licence included, plus temporary cache and log folders, all deleted at the end, also when the run fails or is stopped by a signal it can catch; a forced kill (`kill -9`) leaves them in the temporary folder. The user's recent projects, indexes and logs stay as they were.
- **The project's inspection profile.** When the repository has `.idea/inspectionProfiles/`, the run uses that profile. Otherwise it uses the profile built into the script, which turns off grammar and spelling checks. The summary and the full report also leave out duplicated code in test files, and count and leave out the findings in files Git ignores, such as dependencies, which the IDE inspects along with a folder, and, for the uncommitted changes, the findings in other files.

## Limits

- macOS only.
- The IDE may stay open: the run uses its own copy of the settings, so it works beside the open IDE, at the cost of the memory and CPU of a second instance while it runs.
- The script reports; it applies no quick-fix and runs no IDE in CI.
