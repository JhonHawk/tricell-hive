---
name: flow-verify
description: "Verify a built candidate before it is accepted: current evidence for the full suite, the in-vivo walk of each acceptance criterion with its captures, the user's validation alongside the UX, code and requested security reviews, one round of fixes, and the integration. Use when a candidate exists and needs evidence, and when the user asks for a walkthrough or demo of a built interface; not for writing code, deploying, or checking a deployed environment."
---

# Verify a built candidate

For a repository candidate read `stage-entry.md` here before the acceptance walk and `stage-exit.md` here before launching reviews or asking for validation, including reviews launched at entry.

For explicit E2E work, read [coordination](../flow-build/references/e2e-coordination.md) before accepting owner returns. Before the real-path walk of E2E work, or of a change that adds or changes a project verification command, read [project verification](../hive-core/build/project-verification.md).

For `ui-change` or a plan's `UI` section check [UI decisions](../hive-core/ui/ui-plan.md). For every screen edit read [UI verification](../hive-core/ui/ui-verification.md) for scope and [walkthrough](../hive-core/ui/walkthrough.md#where-captures-go) before taking or showing captures.

Enter with a built candidate: commits, or the working tree under `hold`. Without one, say what is missing and return the work to `flow-build`. A walkthrough or demo the user asks for, with or without a candidate, follows only [walkthrough](../hive-core/ui/walkthrough.md), on what is already built, and none of the steps below.

At entry follow [checkpoint](../hive-core/plan/checkpoint.md). Use the recorded [playbook row](../hive-core/plan/proportionality.md#playbook) or select by request and candidate. Read any file the row links.

Compare the candidate and prerequisites with the agreed work before the walk or review. For any change follow [scope changes](../hive-core/plan/scope-changes.md). Identify [external effects](../hive-core/plan/external-effects.md) before setup and verify [shared resources](../hive-core/build/checks.md#shared-resources) at use. Read [test accounts](../hive-core/local/test-accounts.md) before signing in or using existing records.

## Acceptance walk

1. At entry:
   1. Read the [verification floor](../hive-core/build/verification-floor.md), which sets the checks this candidate's kind always gets and what its final report carries.
   2. Before review, apply [no comments](../hive-core/review/no-comments.md) and [weakened checks](../hive-core/review/suppression-review.md). Read [blast radius](../hive-core/review/blast-radius.md) for risky changes or edits to symbols used outside the diff. Include corrections in the candidate. Apply [naming language](../hive-core/principles/naming-language.md) to the candidate's new names when no `hive-review-code` child runs. Start independent walk steps during cleanup on a stable, identified build with isolated or unchanged inputs. On the corrected candidate repeat steps whose observed behavior or inputs changed or whose equivalence is uncertain.
   3. Serve the candidate with the project's production-style build or preview command where the stack has a build step, using and updating what `HIVE.local.md` records as [local record](../hive-core/local/local-record.md) sets, and, when the delivery stops for validation and the session has a browser pane, through the host's preview, as [Show it in the host's pane](../hive-core/ui/walkthrough.md#show-it-in-the-hosts-pane) sets. Exercise the changed behavior through its real path.
   4. Check each `AC<n>` by its observation, in the place its `Observed in:` names when it names one, as [flow-plan](../flow-plan/SKILL.md#acceptance-criteria) sets. Report deployment criteria as unverified until the deployment's functional walk.
   5. Open each changed screen as the user would. One that shows a sign-in page, an error or an empty list is a setup failure to fix, not evidence, and neither is a capture taken before the last change it should show.
   6. During this walk, capture the screens and states that [UI verification](../hive-core/ui/ui-verification.md) sets, filling its coverage block; those are the walkthrough's captures.
   7. Compare each changed variant's current render with the matching [approved example](../hive-core/ui/ui-example.md#coverage) in the plan or record, and uncovered parts with the agreed sketches. Recover a missing image only from its verified revision. Reuse a verified comparison while the render, reference and coverage remain unchanged. Report any missing comparison as not run. Check behavior independently.
      In that comparison, a region, component, action placement or order that differs is a UI defect the change introduced, at least P2. Rendering variance between the design tool and the built screen is not one, and neither is what the plan records as decided otherwise or a correction the user asked for after approving the example.

## Reviews and validation

2. Run reviews and show the result:
   - launch the reviews, the first two at Verify entry alongside the acceptance walk, since they need only the candidate:
     - the code review at the depth the floor sets or, for a fix of findings an earlier round left, only the review «Fixing findings after the round» of [review findings](../hive-core/review/review-findings.md) sets;
     - `hive-review-security`, when the user asked for it or accepted it as [security boundaries](../hive-core/build/security-boundaries.md) recommends;
     - only for a UI change, one `hive-review-ux` child, which waits for the walk's captures and is briefed with them so it measures and interacts instead of capturing again;
     - brief each review child as [reviewer brief](../hive-core/delegation/reviewer-brief.md) sets, which also sets the UX reviewer's scope;
     - `hive-verify-change` runs only when the user asks for it;
   - under `interactive`, when the work item has no surface, as the global guidance's «Delivery» defines it, say in one line that it has nothing for the user to validate and continue without asking;
   - when the delivery stops for validation, which is `interactive` with a work item that has a surface:
     - show the result while the reviews run, with the walkthrough and the coverage block for a UI change, naming each difference from the approved example found during the walk;
     - ask the user to approve or request corrections with the Validation template of [gate questions](../hive-core/messages/questions/gate.md), with the option that [open the browser](../hive-core/ui/browser-open.md) sets;
     - ask this and any other question of verify, such as an authorization the walk needs, as [asking a round](../hive-core/messages/questions.md) sets.
3. When the user's answer and the reviews are in, apply the naming rule to each reported name. Follow [review findings](../hive-core/review/review-findings.md). For code findings use [review evidence](../hive-core/review/review-evidence.md).
4. When that round changed something visible, show only those screens with the walkthrough and ask again; otherwise continue. In a plan with a `## Delivery units` section, tick and record its boxes as [plan record](../hive-core/plan/plan-record.md#plan-file) sets.
5. Run [local CI](../hive-core/build/checks.md#local-ci). Before waiting on a check follow [background waits](../hive-core/build/background-wait.md#background-waits). When a fix changes what the user validated, ask again as step 4 sets.
6. For repeated measurements run the [final check](../hive-core/build/checks/measurements.md#final-check) before delivery. Follow the delivery answer. For a push, follow [Git workflow](../git-workflow/SKILL.md) step 6 and the applicable [merge gate](../hive-core/git/merge-gate.md). At the agreed endpoint, including the verified tree in `hold`, write the [delivery report](../hive-core/close/close-report.md#delivery), including the UI block when applicable.
