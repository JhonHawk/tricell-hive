---
name: flow-verify
description: Verify a built candidate with a functional walk, applicable reviews and checked corrections before human validation and integration. Also use for walkthroughs or demos of a built interface. Excludes implementation, deployment and checks of a deployed environment.
---

# Verify a built candidate

For a requested demo or walkthrough follow only [walkthrough](../hive-core/ui/walkthrough.md) on what is built. Otherwise require commits or, under `hold`, a working tree. If missing, say what and return to `flow-build`.

Read `stage.md` here. Follow [checkpoint](../hive-core/plan/checkpoint.md) and the recorded [playbook](../hive-core/plan/proportionality.md#playbook), choosing the row by request and candidate if missing. Read its links. Compare candidate and prerequisites with the agreement. Apply [scope changes](../hive-core/plan/scope-changes.md) to differences. Check [external effects](../hive-core/plan/external-effects.md) before setup, [shared resources](../hive-core/build/checks.md#shared-resources) at use and [test accounts](../hive-core/local/test-accounts.md) before signing in or using records.

For E2E read [coordination](../flow-build/references/e2e-coordination.md) before accepting owner returns. Before walking E2E or a new or changed verification command read [project verification](../hive-core/build/project-verification.md).

For `ui-change` or a plan's `UI` section check [UI decisions](../hive-core/ui/ui-plan.md). For screen edits read [UI verification](../hive-core/ui/ui-verification.md) and, before assigning, taking or showing captures, [walkthrough](../hive-core/ui/walkthrough.md#where-captures-go).

## Acceptance walk

1. At entry:
   1. Apply the [verification floor](../hive-core/build/verification-floor.md).
   2. Before review apply [no comments](../hive-core/review/no-comments.md), [weakened checks](../hive-core/review/suppression-review.md), [blast radius](../hive-core/review/blast-radius.md) for risky changes or externally used symbols and [naming language](../hive-core/principles/naming-language.md) to new names without a `hive-review-code` child. Include fixes.
   3. Where the stack builds, serve its production-style build or preview. Use and update [local facts](../hive-core/local/local-record.md) and serve through the [host pane](../hive-core/ui/walkthrough.md#show-it-in-the-hosts-pane) when available for a validation stop. Start on a stable identified build even during cleanup if inputs are isolated or unchanged.
   4. When observable behavior changes, even without a screen change (API, job, CLI, navigation), or when asked for independent verification, assign the whole real-path walk to one independent `hive-verify-change` child. Give it the revision, environment, plan or quoted request and criteria, permitted effects and evidence destination per [reviewer brief](../hive-core/delegation/reviewer-brief.md). Otherwise walk applicable criteria yourself, including visual-only captures.
   5. Start the floor's code review and accepted or requested [security review](../hive-core/build/security-boundaries.md) alongside the walk. Apply [fix review](../hive-core/review/review-findings.md#corrections) and [waits](../hive-core/build/background-wait.md#before-you-wait).
   6. Match each [criterion](../flow-plan/SKILL.md#acceptance-criteria) to the returned evidence, revision and `Observed in:` without replaying the journey. Deployment criteria await Deploy. For UI check [approved coverage](../hive-core/ui/ui-example.md#coverage). Report coverage and gaps.

## Reviews and validation

2. For screen changes, UX depends on step 1.6. Only after the walk returns and its evidence is checked, prepare the [review brief](../hive-core/ui/ui-verification.md#review-brief) and launch one `hive-review-ux` child. An early preview grants no validation.
3. Match verdicts to the candidate before approval. Check names and [code evidence](../hive-core/review/review-evidence.md). Resolve [review findings](../hive-core/review/review-findings.md). Treat missing, stale or uncertain evidence as unverified. For gaps and fixes return only affected or unverified checks to their original owners in the same order. Require their verdicts on the revised scope. Apply [check reuse](../hive-core/build/checks.md#check-reuse). Missing required verdicts and [blockers](../hive-core/review/review-findings.md#blocking-findings) hold approval and delivery.

## Final validation

4. Use [questions](../hive-core/messages/questions.md) for rounds. Validate only under `interactive`:
   - Without a surface per global «Delivery», say so and proceed.
   - Otherwise show the reviewed result, including UI walkthrough, coverage and differences from the approved example where applicable. Use the Validation template in [gate questions](../hive-core/messages/questions/gate.md) and the [open browser option](../hive-core/ui/browser-open.md).
   - Verify corrections under step 3 before approval. After approval ask again only for changes to what users see or do. Show only those changes.

   In all modes record and tick `## Delivery units` per [plan record](../hive-core/plan/plan-record.md#plan-file).

5. Run [local CI](../hive-core/build/checks.md#local-ci) with [background waits](../hive-core/build/background-wait.md#background-waits). For later fixes repeat steps 3 and 4 on affected work only.
6. For repeated measurements run the [final check](../hive-core/build/checks/measurements.md#final-check). Follow the delivery answer, using [Git workflow](../git-workflow/SKILL.md) step 6 and [merge gate](../hive-core/git/merge-gate.md) for publication. At the endpoint, including a verified `hold` tree, give the [delivery report](../hive-core/close/close-report.md#delivery) with any applicable UI block.
