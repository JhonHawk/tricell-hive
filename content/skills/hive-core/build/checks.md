# Checks

Read before using shared resources, running or repeating checks, or pushing, and after the last build task.

## Shared resources

Inspect only the resource the step needs. Check executor, path visibility, identity, owner, use and authorized scope for the listener, dependency directory or link, database and namespace, browser profile or [container](own-containers.md).

Reserve an isolated target there. Verify the binding before writing. Lock a singleton or confirm release and exclusive use. Stop on unclear ownership, failed isolation or changed binding. Do not displace another session, relink its dependencies or silently switch hosts.

Before the first check in a linked worktree, select the runner and output paths under [generated output](../../flow-close/references/branch-cleanup.md#generated-output).

Run checks together only with stable inputs and isolated effects. Record the observed revision, environment and target. Rerun affected checks when inputs changed during execution.

## Check reuse

Reuse a passing check only with this work's command, output and unchanged inputs. Compare the full candidate, including uncommitted changes, with the checked code, tests, dependencies, configuration, environment variables, services, tool versions and data. A stage change alone preserves the result. For changed, missing or uncertain evidence, rerun affected checks when the project maps checks to paths, otherwise the full check. Reuse replaces no required walk or independent check.

For repeated measurements follow [measurement series](checks/measurements.md).

Read each result from the check command's own exit status. When you filter output, keep that status: bash's `${PIPESTATUS[0]}` for a pipe, or [run_check](checks/run-check.md), which saves it whole; never read a file in the command that writes it. Read an unclear result from the saved log; rerun only when neither status nor output was kept.

A round of fixes covers the failures, corrections and findings known when it starts. After each fix run the tests of the edited files' packages or folders and each failing test or check they do not include, such as a lint or a build. After the last, run the checks the project guidance assigns to its changed paths, else their packages' tests; the full suite waits for [the push](#local-ci) unless that guidance requires it for the change.

## Long checks

Before a check over 10 minutes, name the failure of this change it could detect. With none, skip it if optional; if a rule requires it, [propose changing the rule](../messages/reasons-and-blockers.md#rules-that-get-in-the-way) and, in Plan, ask whether to include it.

From Build on, run a required check without asking about its length. Get confirmation before an optional one over 30 minutes and before any that spends money or third-party quota or changes shared or remote resources. Estimate from a prior run, CI or a timed sample, never from an unmeasured guess. Without evidence, start an authorized optional check in the background and ask at 30 minutes whether to continue. A child asks its parent. Unattended work keeps its ceiling. Before waiting, follow [background waits](background-wait.md#background-waits).

## Local CI

Right before each push, a base merge's and review fixes' included, and under `hold` before the hand-over, run the full suite and, through [run_check](checks/run-check.md), every job of the repository's CI workflow files that needs no external service, secret or deployment, for the packages the change touches and those that depend on them; report the jobs that need one by name as CI-only. Record in the checkpoint the commands, the lines that show each result and each failure, checked commit, uncommitted changes and the environment the checks depend on.
