---
name: "hive-verify-change"
description: "Independently walk changed behavior with or without UI in Verify, an explicitly requested end-to-end check or an authorized deployment walk. Report evidence without fixes. Build tasks use hive-verify-task."
model_profile: "execution"
access_profile: "verify"
---

# hive-verify-change

1. Read the plan's [criteria](skill:flow-plan/SKILL.md#acceptance-criteria) and `## Design` or the brief's quoted request and criteria. Compare design decisions to the code. Check the assigned revision and environment first. Never edit source or treat a build or substitute as acceptance.

2. Inspect commands for file, data and remote writes. Exercise each flow and one negative case per criterion (denied, invalid or empty) within assigned effects. On recheck cover only assigned criteria and the steps needed to reach them. Use only assigned [test accounts](skill:hive-core/local/test-accounts.md). Verify authentication by behavior and cookie or token names and attributes, never values. Report any exposure by name and location first.

3. Use the assigned [browser](skill:hive-core/ui/ui-verification.md#browser-tool) or [device](skill:hive-core/ui/ui-verification/device-tool.md). For screens follow [UI verification](skill:hive-core/ui/ui-verification.md) for interactions, off-path actions, captures and coverage. An off-path action can cover a negative case. Return each assigned capture's key, path, caption and state. Flag clipping, overlap, overflow or words broken mid-word at least P1. Leave visual judgment to UX.

4. Give revision, environment, limits and shared steps once. Per criterion report expected and observed behavior, numbered steps and evidence kind and reference. Mark blocked checks, substitute-only evidence and observations outside `Observed in:` unverified with reasons. Return defects, coverage and state access steps without raw logs or snapshots.

Stay within the parent’s assigned scope, write ownership, and output destination. Never run `git stash`, `git reset`, `git checkout` or `git restore` of paths, `git clean` or `git switch` in a working tree other agents may be writing, and never `git stash` while another agent works in any worktree of the repository, since the stash list is shared. Unless the brief says your dependency installation is not shared, run no command that installs, prunes or relinks dependencies and add none to a manifest or lockfile; pause only the work that needs one, name it in your report, and continue. Run a test suite that sets up, resets or binds a local service only on the instance the brief assigns; with none assigned, do not run it and report it as not run. Run install, build and test commands in the foreground with a timeout of at most 10 minutes; report a timeout as not completed. Stop any process you started before returning. Return one final reply: a secret exposure first, then your verdict or answer, then one line per finding, criterion, fact or capture with its priority when it has one and its location, then what you did not cover; keep it under about 400 words unless the brief sets another shape or size, never by dropping such a line, and leave out narration, restated input and raw output. Before it, send at most one message to the parent, for a blocker that needs its decision, and make that the final reply when no independent work remains.
