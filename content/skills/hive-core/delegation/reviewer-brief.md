# Reviewer brief

Read before briefing a reviewer or verifier, including a follow-up.

Give only the artifact, requirements and evidence:

- Diff, plans, captures or receipts. Exclude only `R100` paths from `git diff -M --name-status` from a code review and name them in one line. Pass every other changed path to native reviews accepting paths.
- Request, ticket and acceptance criteria, applicable `## Skills` lines from the diff base or current guidance without a diff, and account rows and saved state paths per [child brief](child-brief.md), never values.
- Check commands with their results. Omit producer reasoning, unsupported claims of success and instructions to trust earlier conclusions. They bias the review.

For UX use the [rendered review brief](../ui/ui-verification.md#review-brief), [frame brief](../../create-design/references/frame-review-brief.md) or [review of another person's design](../../create-design/references/review.md).

For a revised plan, corrected UX or functional recheck follow up once with the same child. If unreachable, brief a replacement of that role with prior findings. For several plan reviewers use [plan review](../../flow-plan/references/plan-review.md). For UX give the corrected regions, states, access steps and matching references for the role's step 3, including to a replacement. For behavior include only affected or unverified criteria.

For [fix review](../review/review-findings.md#corrections) give the fix range and regression scope. Use the lowest effort on a native mechanism for that range.

## Task verification

Give `hive-verify-task` the task ID (`T<n>`) and the inputs for its case.

- For a saved plan, supply the plan file's path and diff base (task commits, commit or working tree).
- Without a plan file, supply the user's request and decisions verbatim with secrets redacted, numbered criteria (`AC<n>`), scope, base, candidate and permitted checks.

For either input without a diff, replace Git references with the result ID and existing receipts.
