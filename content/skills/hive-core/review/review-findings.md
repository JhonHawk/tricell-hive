# Review findings and the round of fixes

Read as Verify results arrive and for subsequent corrections.

- **Confirm first.** Apply [review evidence](review-evidence.md) to code findings. Report any finding with unconfirmed evidence without fixing it.
- **Library defaults.** If a reviewer attributes a UI defect to a library default, apply [precedence](../../create-design/references/ui-criteria.md#precedence) to their evidence before sorting or fixing it, including an existing defect. Report each inapplicable item with the reason and keep the rest.
- **One round of fixes.** Once the walk and required reviews return, include corrections already requested, P2+ UI defects the change introduced, confirmed [P1+](../close/close-report.md#findings) findings and other confirmed findings with a concrete failure scenario or a project standard violation whose fixes stay in changed files and add no task, dependency or effect. Do not recommend accepting a known P2+ defect. Limit fixes to the findings, including [causes and other instances](../build/defect-fix.md). [Recheck and recapture](../ui/ui-verification.md).
- **Each finding the round does not fix takes the first destination that matches it**, with no list of pending findings:
  1. Asked on its own, with fix now, ticket and ignore, its recommendation starred: a finding at a [security boundary](../build/security-boundaries.md), on stored data or on a contract, confirmed or not and whatever its priority; a P1 or higher not fixed, confirmed or not; and a P2 or higher UI defect that was already there in a region the change's layout affects, since fixing it widens the scope.
  2. One ticket proposal: every other confirmed finding with such a scenario or violation, grouped by shared area or cause, each member with its evidence, as the ticket rule of [scope changes](../plan/scope-changes.md) sets.
  3. Discarded: the rest, unconfirmed or with no failure scenario, named once in the report with that reason and not counted as open.

  Ask the ticket proposal and the findings asked on their own as one round ([asking a round](../messages/questions.md)), at the moment the delivery sets:

  - before the push when the delivery stops for validation;
  - at the `ready` stop with the pull request open, so a fix-now answer joins it, after which the pull request goes through [merge gate](../git/merge-gate.md) again before stopping;
  - otherwise, including a finding that arrives after the push and the `automatic`, `direct-base` and `hold` deliveries, in the delivery report, or the update for findings received after delivery; on an approved route, one asked on its own is asked before the first production deployment that carries it. Offer the findings decisions under [findings](../close/close-report.md#findings-at-the-close); the user may act on them independently of close.

  When the delivery does not stop for validation, the final report lists each difference from the approved example that remains.
- **States the UX reviewer did not cover:** cover each in your own walk, or report it as not verified, in the validation round or, when the delivery does not stop for validation, in the final report.
- **The review of a fix** follows the round when a hunk of the fixes' diff lies outside a `.md` or test file and changes more than comment lines, or the fixes change a contract; it covers the fixes' diff and the callers of what changed and reports only regressions, defects the fix introduced with a concrete failure scenario. A fix whose every hunk lies in a `.md` or test file or changes only comment lines, and that changes no contract, starts no review and carries an `Unreviewed: <reason>` line in its commit message. A confirmed regression gets a local fix with its test and that line, or goes to the user when the fix is not local. Anything else that review returns is asked when destination 1 covers it, escalated when the global guidance escalates it at once, and otherwise discarded, with no fix, ticket or further review; the report says it does not cover what the first review missed.
- **Fixing findings after the round.** For requested corrections, a fix-now answer and **Resolve findings now** of [report endings](../messages/report-endings.md#the-close-footer), apply only the review of a fix above, in `flow-verify` too, or none under its rule for `.md`, test and comment hunks.
- **Finished.** The findings are finished when each is fixed, asked, proposed or discarded, with no further review to say so.
