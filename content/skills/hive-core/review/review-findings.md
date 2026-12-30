# Review findings and the round of fixes

Read when a finding arrives, including after delivery. For a review or investigation alone report the result without making changes.

## Classify by impact

Apply the immediate alerts in global «Scope and authorization» and «Secrets» without waiting for a round. Give each finding an `H<n>` and [priority](../close/close-report.md#findings). Keep its ID and earlier answers across reviews, delivery and close.

- **Confirm first.** Apply [review evidence](review-evidence.md) to code findings. Report unconfirmed findings as such. Do not fix an unconfirmed cause.
- **Library defaults.** If a reviewer attributes a UI defect to a library default, apply [precedence](../../create-design/references/ui-criteria.md#precedence) to their evidence before sorting or fixing it, including an existing defect. Report each inapplicable item with the reason and keep the rest.
- Check the request, criteria, baseline and affected consumers. Cost and file proximity do not establish scope. Investigate gaps within authority. State the uncertainty and what would settle it.

## Blocking findings

Correct regressions this work introduced, unmet requirements and defects preventing the agreed result, even when the cause predates the change. Priority alone cannot exempt a regression. Keep required checks, human holds and [merge gates](../git/merge-gate.md) in force. A ticket, silence or a review limit cannot clear a blocker.

Apply [reasons and blockers](../messages/reasons-and-blockers.md) within scope. Hold affected steps until the fix is verified. If a decision or permission is missing, ask only for that gap under [questions](../messages/questions.md). Continue independent work. Report the responsible party and next check for a remaining blocker.

Hold acceptance, integration and the first production deployment carrying an unresolved risk to [security](../build/security-boundaries.md), stored data or a contract, or a possible P1 or higher, even with incomplete evidence. Resolve the risk or ask for the missing decision before proceeding. A deployment grant or unattended work cannot supply that decision. Required fixes and gates still apply.

## Independent follow-ups

Group independent pre-existing defects and optional improvements only by demonstrated common cause. Keep uncertain causes separate. Record each ID, evidence, impact and prior disposition in the [receipt](../close/close-report.md#delivery). Discard unsupported preferences and claims without a failure scenario or demonstrated impact once blocking risk is excluded. Give the reason.

A follow-up needs no decision and does not hold delivery. Do not fix it, propose a ticket round or write a ticket by default. Require an explicit choice of work and action for a correction via [scope changes](../plan/scope-changes.md) or a ticket via [create-issue](../../create-issue/SKILL.md), even during unattended work. Apply the choice only to selected IDs. Preserve refusals. If the evidence changes the impact, reclassify it.

## Corrections

- **One round of fixes.** Once the walk and required reviews return, fix confirmed blockers, defects the change introduced (including P2+ UI defects) and requested corrections within scope. Do not recommend accepting a known P2+ defect. Check [the cause and related instances](../build/defect-fix.md). [Recheck and recapture](../ui/ui-verification.md).
- Without a validation stop, list remaining differences from the approved example in the final report.
- **States the UX reviewer did not cover:** cover each in your own walk, or report it as not verified, in the validation round or, when the delivery does not stop for validation, in the final report.
- **The review of a fix.** For a contract change or any fix beyond Markdown, tests and comments, review only the fix diff and callers for regressions with concrete failure scenarios. A fix limited to Markdown, tests or comment lines with no contract change gets no review and carries `Unreviewed: <reason>` in its commit. Fix a confirmed regression locally with its test and that line, or escalate it when the fix is not local. Classify other results without another round. State in the report that this review does not cover what the first review missed.
- **Fixing findings after the round.** Use only the fix review above for later corrections of the original work. New scope gets its own checks and review. Recheck a `ready` PR through the merge gate after a fix.
