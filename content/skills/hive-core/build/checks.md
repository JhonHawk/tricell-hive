# Checks

Read before using a resource another session could use, before running or repeating a check, after a build's last task, and before the push.

## Shared resources

Inspect only the resource the step needs. Check executor, path visibility, identity, owner, use and authorized scope for the listener, dependency directory or link, database and namespace, browser profile or [container](own-containers.md).

Reserve an isolated target in that environment and verify the binding at use before writing. For a singleton take its lock or confirm release and exclusive use. If ownership is unclear, isolation fails or the binding changes, stop that step. Do not displace another session, relink its dependencies or silently switch hosts.

Run checks together only with stable inputs and isolated effects. Record the observed revision, environment and target. Rerun affected checks when inputs changed during execution.

## Check reuse

Reuse a passing check from this work only when its command and output are available and its covered code, dependencies, tests, configuration and the environment it reads (variables, services, tool versions and data state) are unchanged since that run, comparing the candidate, uncommitted changes included, with the checked state; a stage change alone does not invalidate a result. At that moment, run checks with missing evidence, changed inputs or inputs whose equivalence you cannot establish: only the affected checks when their scope is known, otherwise the full check. The scope is known when the project guidance assigns a check to each changed path, such as a table of checks by path. Record reused and rerun checks in the existing checkpoint. Reuse never replaces the real-path acceptance walk or the reruns a required independent verifier performs.

Read each check's result from the exit status of the check command itself. When you filter its output, keep its own status: bash's `${PIPESTATUS[0]}` for a pipe, or [run_check](checks/run-check.md), which saves the whole output; never read a file in the command that writes it. Read an unclear result from the saved log, and run the check again only when neither the status nor the output was kept.

A round of fixes is every fix made for the failures, corrections and findings known when the round starts, such as the round of [review findings](../review/review-findings.md). In any flow, after each fix of a round, run the tests of the edited files' packages or folders and each failing test or check they do not include, such as a lint or a build. Once the round's last fix is in, run the checks the project guidance assigns to its changed paths, else their packages' tests; the full suite waits for [the push](#local-ci) unless the project guidance requires it for that kind of change: never the full suite after each fix.

## Long checks

Get confirmation before a check that spends money or third-party quota, changes shared or remote resources or exceeds 30 minutes. Estimate from a prior run, CI or a timed sample, never from an unmeasured guess. Without evidence, start an otherwise authorized check in the background and ask at 30 minutes whether to continue. A child asks its parent. Unattended work keeps its ceiling. Before waiting, follow [background waits](background-wait.md#background-waits).

## Local CI

Right before each push, a base merge's and review fixes' included, and under `hold` before the hand-over, run the full suite and, through [run_check](checks/run-check.md), every job of the repository's CI workflow files that needs no external service, secret or deployment, for the packages the change touches and those that depend on them; report the jobs that need one by name as CI-only. Record in the checkpoint the commands, the lines that show each result and each failure, checked commit, uncommitted changes and the environment the checks depend on; reuse and rerun them as Check reuse sets.
