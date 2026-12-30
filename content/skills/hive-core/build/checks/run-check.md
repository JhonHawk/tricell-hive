# Run a check with its output saved

Read from [checks](../checks.md) before you run a check whose output you save to a file or filter other than through a plain pipe, such as a test suite, a typecheck or a local CI job.

For disposable ignored output in a linked worktree, follow [generated output](../../../flow-close/references/branch-cleanup.md#generated-output) before running the command. That mode returns one JSON receipt instead of the log preview below. It accepts `--max-bytes` and `--fresh`, without `--log`, `--tail`, `--grep` or `--observe`.

```sh
python3 -I <hive-core-dir>/scripts/checks/run_check.py [--tail N | --grep REGEX] [--max-bytes N] [--fresh] -- <command> [args…]
```

- The script runs the command after `--` without a shell; for one that needs a shell, such as `cd` or `&&`, pass `bash -c '<script>'`. One check per call; run independent checks as separate calls, side by side when the host allows it.
- Its first line is `log: <path>`, a new `hive-check-*.log` in the host's temporary location holding the whole output, stdout and stderr together. Read an unclear result from it. At the end it prints the last 40 lines (`--tail`) or up to 40 lines that match `--grep`, at most 16 KiB.
- Its exit status is the check's own, except 127 (the command could not start), 128+n (signal n ended it), 125 (the output passed `--max-bytes`, 64 MiB by default, and the script stopped the command's process group, naming the log and the cap on stderr) and 75 (the same command in the same folder is already running: stderr names its PID and log; wait for that PID to end and read its log, instead of starting the check another way; when that PID is no check, delete the `.lock` file the message implies under the state folder named below).
- In a git repository it remembers each passing run by a hash of the command, the folder, the commit, the index, the work tree (unstaged and untracked files that are not ignored, and files marked assume-unchanged or skip-worktree) and the environment apart from `OLDPWD`, `PWD`, `SHLVL` and `_`, in `<git common dir>/hive/checks/`; a repository with submodules or a nested repository is never reused. The same command on an unchanged fingerprint is not run again: the script prints `log: <the earlier log>`, a `reused:` line, and this call's `--tail` or `--grep` of that log, and exits 0. Ask for another filter of the same output this way, rather than running the check again. A failed run is never reused.
- The fingerprint does not see ignored files (such as `.env`, `node_modules` or build caches), databases, services or tool versions: after changing one of them, pass `--fresh`, which runs the check whatever the records hold. When its state cannot be written, such as in a sandbox with `.git` mounted read-only, it runs the check without reuse or lock and says so once on stderr.

For a long check without a reliable native return deadline, use [bounded observation](observe.md) before launch. It supplies the optional `--observe` arguments.

For repeated measurements use [measurement series](measurements.md).

## Never write your own wrapper

Never redirect a block's output to a file and read that file in the same command, in a `trap` or inside the block, as in `trap 'tail "$log"' EXIT; { checks; } >"$log" 2>&1`. When `set -e` stops the block, the trap still writes into the redirected file and copies the log into itself until the disk fills.

## Without python3

Run the check with its output to a new file in the host's temporary location in one command, read the file's end in a later command, and keep the check's status from the first.
