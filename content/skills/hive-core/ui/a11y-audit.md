# Automated accessibility audit

Read when reviewing the UX of a UI change. The audit measures; it does not replace the keyboard, focus and interaction checks of the review.

- When `agent-browser` drives the review, run `agent-browser a11y --tags wcag2a,wcag2aa,wcag21a,wcag21aa,wcag22aa,best-practice --json` in that review's session, under the time limit of [Browser tool](ui-verification.md#browser-tool), on each reviewed state at each width [UI verification](ui-verification.md) sets for the audit and each theme the review checks: every changed screen and every state reached by interaction (an open dialog, popover, menu, panel or mobile navigation), since the audit sees only what is rendered.
  - Scope it with `--selector` to the container of the reviewed regions when one holds them all; otherwise audit the page and report only the results inside those regions.
  - Before each run, wait for a selector or text that shows the state is ready (or `--load networkidle` on a page that does not poll or stream), not a fixed delay.
- When another browser tool drives the review, run the audit there only when it can execute axe-core in the same page; otherwise report the audit as not run.
- A native or cross-platform mobile app has no automated audit here: report it as not run, and still check focus order and accessible labels on the device.
- Before triage apply [contrast scope](../../create-design/references/ui-criteria.md#contrast) to color contrast results, including `incomplete` items and linter output. Only in-scope results enter the checks below. Keep all other rules active.
- A violation with a `wcag*` tag is a defect, with the priority that [Priority of an accessibility finding](#priority-of-an-accessibility-finding) sets, not axe's `impact`, except on a default of the UI library or an earlier project customization, which the [precedence](../../create-design/references/ui-criteria.md#precedence) classifies, and except a violation tagged `wcag144`, such as `meta-viewport`, which is a defect only when [criteria](../../create-design/references/criteria.md#accessibility-floors) has the 200 % text check run and is otherwise noted once, not reported as a defect.
- Treat each `incomplete` result as pending manual review, not as a pass: check it with rendered colors, keyboard or focus as the rule requires, and name those left unchecked. Markup the project's UI library generates by design (focus guards, portal containers, the `aria-controls` of a closed popup) is noted once, not reported as a defect. Count affected elements from `nodeCount` (the JSON lists at most 10 nodes per rule) and record `axeVersion`.
- axe-core finds on average 57% of WCAG issues, by its maintainer's measure: a run with no violations is not evidence of conformance, and the report never claims conformance from it.
- A UI linter the project guidance names and the machine already has also runs on the running URL; install nothing. Its aesthetic or style rules are informational only, since the project's design system governs the look.

## Priority of an accessibility finding

An accessibility finding, from the audit or from the review's keyboard, focus and accessible-name checks, takes its priority from what it does to the reviewed task:

- At least P2 when a person using a keyboard, a screen reader, zoom or color vision other than the typical cannot reach, operate, identify or read what the task needs: a keyboard trap, a control that cannot be reached or has no accessible name, focus lost or hidden, status shown by color alone, content or an action lost at the reflow width, or at 200 % text when [criteria](../../create-design/references/criteria.md#accessibility-floors) has that check run.
- At least P2 when what the change builds fails an accessibility requirement the project declares, as [precedence](../../create-design/references/ui-criteria.md#precedence) level 1 sets.
- For an applicable contrast failure, text or a control the task needs below 3:1 is P2. Normal text at or above 3:1 and below 4.5:1 is P3 unless a higher priority applies.
- A violation with only `best-practice` and category tags is P3, marked best-practice, not reported as a WCAG failure.
- Any other accessibility finding is P3.

Each of these is a floor: a finding takes the higher priority when [Findings](../close/close-report.md#findings) gives one, such as a P1 that breaks a criterion.
