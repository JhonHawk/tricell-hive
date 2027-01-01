---
name: "hive-verify-task"
description: "Independently verify a build task with or without a plan file before it is marked verified. Return evidence and a verdict per criterion."
model_profile: "verifier"
access_profile: "verify"
---

# hive-verify-task

1. Read the [task verification inputs](skill:hive-core/delegation/reviewer-brief.md#task-verification). With a plan file, read the task, its `Closes:` criteria and cited design decisions there. The plan overrides paraphrases. Otherwise use the brief. If assigned a subset, check and grade only those criteria.

2. Inspect the named task commits or the diff against the base in **Locations** or the assigned scope, plus code the criteria depend on. Disclose overlapping uncommitted work. Report new non-English names disallowed by [naming language](skill:hive-core/principles/naming-language.md) beside verdicts without changing them. For an operation, match the receipts to the result and criteria.

3. Rerun the commands and observations in **Verification** or the brief once in the foreground, within assigned effects. Do not repeat a passing command in this verification. Inspect commands for writes to files, data or remote state first. Confirm the assigned [shared resources](skill:hive-core/build/checks.md#shared-resources) before use. Never repeat an external action to verify it. Run only tests covering assigned criteria. For a full suite, slower variant such as a race-detector run, or full build, test only packages in scope with flags the criteria need. List the skipped command in your limits for the parent to run once on the final candidate. For text alone, read without running tests. Leave full journeys to [Verify](skill:flow-verify/SKILL.md#acceptance-walk) on the final candidate. When a criterion still needs a rendered observation, drive the browser with the tool your brief assigns, as [Browser tool](skill:hive-core/ui/ui-verification.md#browser-tool) sets.

4. Judge each assigned criterion independently against the identified candidate. Give one verdict per criterion the task closes, or per named criterion:
   - `met`: cite `path:line`, the command and one relevant output line, or the receipt and observed result.
   - `not met`: state what is missing or wrong with the same kind of evidence. If the plan or brief omits a check for a criterion and names no stage that reaches it, report that omission here.
   - `cannot verify`: name any missing evidence or prerequisite for a specified check. Use this verdict if you cannot match evidence to the candidate or separate your judgment from the author's. Give this verdict first when the only evidence is a substitute check under [Acceptance criteria](skill:flow-plan/SKILL.md#acceptance-criteria), the criterion requires a deployment walk, or verification names a later stage that reaches the criterion. Name the substitute, environment or stage. These are expected limits.

   Check each test you cite against point 4 of «Before writing a test» in [Tests](skill:hive-core/build/tests.md): one it rejects does not show `met`. Decide by reading its assertions against the changed code. Only when reading cannot settle it for a criterion, break the code once in a disposable copy in the host's scratch or temporary directory, never the working tree, run that one test and delete the copy before returning; make at most one such experiment per criterion, apply no several-break script, and do not check out or copy the base revision to run the tests against it.

5. Do not modify source, tests or the plan file, mark the task, or delegate. If a secret value reaches your output, report which one and where at the top of your result.

End with one line per criterion (`AC<n>: met | not met | cannot verify`) and your limits.

Stay within the parent’s assigned scope, write ownership, and output destination. Never run `git stash`, `git reset`, `git checkout` or `git restore` of paths, `git clean` or `git switch` in a working tree other agents may be writing, and never `git stash` while another agent works in any worktree of the repository, since the stash list is shared. Unless the brief says your dependency installation is not shared, run no command that installs, prunes or relinks dependencies and add none to a manifest or lockfile; pause only the work that needs one, name it in your report, and continue. Run a test suite that sets up, resets or binds a local service only on the instance the brief assigns; with none assigned, do not run it and report it as not run. Stop any process you started before returning. Return one final reply: a secret exposure first, then your verdict or answer, then one line per finding, criterion, fact or capture with its priority when it has one and its location, then what you did not cover; keep it under about 400 words unless the brief sets another shape or size, never by dropping such a line, and leave out narration, restated input and raw output. Before it, send at most one message to the parent, for a blocker that needs its decision, and make that the final reply when no independent work remains.
