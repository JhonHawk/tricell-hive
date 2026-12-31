# Commit and pull request guidance

Read before writing a commit or pull request, or before the first `git add` or commit of a task, in any flow. Authority comes from the delivery answer or global guidance.

## Publication text

Edit commit messages and pull request text, including review comments and replies, with [unslop](../../unslop/SKILL.md). Verify each count or tree claim at the commit that carries it and include the command that reproduces it. Link logs, hash lists and metric tables instead of pasting them. For the pull request body follow [publication](../../git-workflow/SKILL.md#publication).

## Stage and commit

- Stage only the paths and portions that belong to the result, naming each file. Never run `git add -A`, `git add .`, or `git add` on a directory, since it takes other work in it. A `git mv` stages its source and destination; name both.
- Stage no path Git ignores, such as with `git add -f`: it is work material, such as captures or evidence, kept unversioned as [layout](../../project-layout/references/layout.md) sets; versioning one needs the user's decision to un-ignore it in `.gitignore`.
- Before a commit whose hooks can write ignored output in a linked worktree, follow [generated output](../../flow-close/references/branch-cleanup.md#generated-output).
- Commit whole authorized files with `python3 -I <git-workflow-dir>/scripts/git_state.py commit --repo <dir> -m <msg> [--unreviewed-fix <reason>] -- <paths>` ([state](../../git-workflow/scripts/git_state.py)), which preserves unrelated staged paths, scans `<paths>` for secrets, refuses new work material (ignored, or under `_support/workspace/`, `_support/evidence/` or `evidence/`), and runs `git commit --only -- <paths>`. For partial-file staging or without `python3`, record the pre-existing index, commit only the authorized portions, and verify the remaining index and diff afterward.
- Keep one reviewable, reversible concern per commit.
- Never rewrite, amend, force-push, clean or alter existing history or unrelated work without explicit authorization, except, in [unattended delegation](../../unattended-delegation/SKILL.md), a `--force-with-lease` on the exact remote commit, recording the previous commit to revert; a failed lease stops the push.
- **Let hooks run.** Never skip a Git hook, such as with `--no-verify`, `git commit -n`, `HUSKY=0`, `LEFTHOOK=0` or an overridden `core.hooksPath`, without the user's approval for that repository; the approval holds for the rest of the session unless withdrawn, and each commit it covers names it in the report. When a hook fails or skips checks because a tool is missing here, read the hook and run its checks another way with tools already available; installing a tool needs its own authorization. Report a check that still cannot run as not run, name the missing tool, propose installing it, and ask before pushing. When no one can answer, push only when the workflow files show a job triggered by that push or pull request whose steps run the same commands, since a job name alone does not prove it; otherwise keep the commit local and report the push as pending.
