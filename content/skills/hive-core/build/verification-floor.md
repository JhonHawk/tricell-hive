# Verification floor

Read when a plan picks each task's checks, at a build's start and at verify's entry.

This floor applies even under `hold`. Delivery decides only whether code review runs and what follows the checks.

| Kind of change | Always runs |
| --- | --- |
| [Mechanical](../plan/proportionality.md) | The checks that already cover it; no verify and no code review |
| [Operational](../plan/proportionality.md) | Before acting, apply the [security review](../git/delivery-ask.md) gate if applicable. Build checks criteria at the destination and records a receipt. Keep the risky row when relevant |
| Every other repository change | The full suite and local CI, as [checks](checks.md) sets; [blast radius](../review/blast-radius.md) if it applies; the [code review](#code-review-depth); and the rows below that apply |
| Defect fix | Its regression test seen failing, then passing, as [tests](tests.md) and [defect fix](defect-fix.md) set; without a test runner, the direct check [no test runner](tests-no-runner.md) sets |
| New or changed repository behavior | The check [tests](tests.md) sets for each behavior, and the walk of each criterion in its place, as [flow-verify](../../flow-verify/SKILL.md) step 1 sets |
| Restructuring that keeps behavior | The existing tests, or a characterization test first, as [tests](tests.md) sets |
| A screen added or changed | [Before captures](../ui/before-captures.md), the captures [UI verification](../ui/ui-verification.md) sets, the `hive-review-ux` child with its [accessibility audit](../ui/a11y-audit.md) and the [walkthrough](../ui/walkthrough.md) |
| Risky, as the global guidance's «Proportionality» defines it | Independent task verification under [flow-build](../../flow-build/SKILL.md) step 3, plus the security review the user accepted for a [security boundary](security-boundaries.md) |
| A measured speed or size goal | Before and after measurements read as [explain the number](../principles/explain-the-number.md) sets, against the threshold of the [perf playbook](../../hive-mode/playbooks/perf.md) |

## Code review depth

- A risky change, or one that changes behavior while its diff adds or changes no test, gets the review mechanism in force plus an independent `hive-review-code` child, launched in one message.
- Any other change gets the mechanism in force, except one the user validates at the delivery's stop or under `hold`, outside unattended work: that check replaces the review, and each commit that delivers it, later ones included, carries an `Unreviewed: <reason>` line ([git commit](../git/git-commit.md)).

## What the report carries

Group passing checks on the same revision in one sentence. Name each failed or pending check and its effect on delivery. When revisions differ, identify which each result covers. Keep any required defect proof with its criterion.

- **Try it:** when the user can see or operate the change as its users do, a block headed in the session language, such as **Try it**, written as the steps those users take rather than the commands that run the app, in this form:

  ```markdown
  **<Try it, in the session language>**

  - **Start:** <the URL as a link while the candidate is served; otherwise one line with the start command, plus the seed command when the walk needs seeded data>
  - **Account:** <its account index row, never a secret>
  - **Steps:**

  **<ticket, if any> - <description>**
  - (<role>, <signed-in state>) <Screen> > <Screen>, <action>, <what the user should see>
  - <next action>, <what the user should see>
  ```

  - **Start:** the commands are those the project's `README.md` or a `HIVE.local.md` documents, else those the session ran, plus the URL served. Environment files, variables and flags stay out unless those documents have the reader type them. A native app names its device or emulator and build. For a CLI, the start is the command its users run, and its steps give the output to expect.
  - **Steps:** one block per flow, headed by the ticket, if any, and a short description, with the steps from a named starting point. The preconditions go in parentheses on the first step, and navigation uses the labels the interface shows, in its language. Consecutive actions on one screen share a bullet. When several tickets share one flow, cite the ticket in the step it concerns; separate flows get separate blocks.

  A command that reruns a check, such as a test run, is not this block, since the report already names the checks that passed; a change with nothing else to try has no block. It asks nothing and appears in every delivery mode, where [delivery](../close/close-report.md#delivery) places it in the report, and in a request to validate such a change.
- A check of this floor that did not run is named with its reason among the report's omitted checks.
