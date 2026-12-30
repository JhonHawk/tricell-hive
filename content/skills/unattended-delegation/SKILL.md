---
name: unattended-delegation
description: Coordinate unattended work only when the user explicitly delegates it for a bounded objective. Enforce its expiry and effect limits.
---

# Unattended delegation

When delegation activates, read `stage.md` here before acting.

For explicit E2E work, read [coordination](../flow-build/references/e2e-coordination.md); E2E alone does not activate this skill. This skill grants no broader tools or host permissions, and step 6's irreversible or destructive actions stay forbidden even when authorized.

1. **Check the grant.** Only the user's explicit delegation activates this skill. Record the instruction, its objective, delivery limit and deadline in the decision log. It expires at that deadline or sooner under step 3. Only an explicit instruction to deliver and close the named work extends it through that close. Silence, notice of absence, elapsed time and background or scheduled turns leave the existing [authorized work](../hive-core/build/background-wait.md#before-you-wait) and its open approvals unchanged.
2. **Say so in visible text**: the source and the message or answer it rests on, quoted, then the objective, root or repository, references, destination, evidence, an expiry or deadline and, for work that repeats cycles, its measure, cap and guards (step 8). The same message states the unforeseen-spend amount the user gave, one amount of money for spend no answer covers (step 6), or asks for it in one line; that question is not one of step 4's open answers, never puts the work under `hold`, and no answer means zero. While it runs, every message to the user carries `· unattended, active` as an added part of its context line, or in its first line when it has none; the message that ends the delegation says that it ended and why.
3. **Keep or end it.** The delegation expires when the objective completes or the user sends a message that changes the objective, the scope or an answer in force, asks for other work, or tells you to stop. These messages, in any language, keep it: one that tells you to continue, acknowledges progress, or asks how the work is going; an answer to a question this delegation asked; one that adds information, a resource, feedback or a correction within the objective and scope. A message that fits both lists, such as a correction that changes the delivery mode, ends it, and so does every other message. Apply what a kept message adds, answer a question in one line, and say it continues.
4. **Close the open answers at activation.** When the objective reaches a build or a delivery:
   - Find which answers the work still lacks: the delivery mode and review that [flow-build](../flow-build/SKILL.md) asks before the first edit, and each critical effect it foresees that no scope of the plan's effects round names, classified as «Scope and authorization» sets, with its exact target and ceiling.
   - State the answers already in force, which include each scope the user approved in the plan's effects round, as the [effects round](../hive-core/plan/external-effects.md) sets, its ceiling counting as spend authorized for that target. A scope the user refused stays refused, and so does each effect a scope's `held:` field names: skip those effects and report them. A scope left unanswered adds no authorization, is not an open answer of this step and puts no work under `hold`: step 6 decides each of its effects; write `answer: delegated` on its line of the plan, and `accepted: delegated` on an unmet prerequisite, or both in the plan's progress section while an E2E [execution record](../flow-plan/references/execution-record.md) is open, since its fingerprint covers the rest of the plan.
   - Ask the missing ones in one round, in the activation message, as [asking in text](../hive-core/messages/questions.md) formats a question when no waiting card carries it, and keep working. This is the named exception to the rule of [asking a round](../hive-core/messages/questions.md) that the turn ends with the written round, and to the rule of [delivery questions](../hive-core/git/delivery-ask.md) that its questions are asked before the first edit. Do not ask through a tool that blocks your turn, since the user may be gone.
   - Until the answers arrive, work under `hold` and decide nothing they cover: edit and verify the working tree as [flow-verify](../flow-verify/SKILL.md) does under `hold`, with the full suite when it runs, and no commit, publication, dedicated review or critical effect. The `hive-review-ux` child still runs for a UI change; it publishes nothing.
   - The work is then incomplete: the end report (step 9) names the review and any child that did not run as not run, lists the unanswered questions with their IDs or headers and ends with its pause line, not a second ask.
5. **Decide everything else yourself.** Take the recommended option for every other question, log each decision with its reason, and list them in the end report.
   - This step authorizes adding test infrastructure under [no test runner](../hive-core/build/tests-no-runner.md). Step 6 still applies. Skip and report a deletion with no verified way back.
   - Report a proposed [ticket set](../create-issue/references/breakdown.md) as unresolved without creating it.
   - The end report presents each with how to revert it; the work record identifies them as your decisions, not the user's, and not the test-infrastructure choice as a project decision.
   - The exceptions are:
     - a question whose own rule says what unattended work does with it, such as the external-project question of [scope changes](../hive-core/plan/scope-changes.md#an-external-project);
     - the open answers of step 4, which stay unauthorized;
     - accepting an unresolved [blocking risk](../hive-core/review/review-findings.md#blocking-findings), opening a ticket or fixing an [independent follow-up](../hive-core/review/review-findings.md#independent-follow-ups). Leave these choices to the user unless they already authorized that specific action;
     - a security review, which runs only when the user asked for it or accepted it;
     - skipping [flow-verify](../flow-verify/SKILL.md), which only the user's own message can do;
     - a pending choice or approval of a screen example. Follow [create-design](../create-design/references/special-cases.md#unattended-delegation) for dependent frames and unresolved decisions.
   - Research offers no proposals while active: the plan settles the UI.
   - While the delegation is active, capture and show the first rendered view through [walkthrough](../hive-core/ui/walkthrough.md#where-captures-go) without waiting for human validation; this replaces the visual acceptance question of [first view](../flow-build/references/first-view.md). If the design and plan conflict on behavior, record the question for the user, leave only the work that needs the answer pending and continue independent tasks. The evidence and review requirements still apply.
   - Follow [delegation](../hive-core/delegation/delegation.md) for children, [background waits](../hive-core/build/background-wait.md#background-waits) before watching jobs and [merge gate](../hive-core/git/merge-gate.md) for CI.
6. **Take effects within bounds.** Before each effect, read [unattended effects](../hive-core/delegation/unattended-effects.md): allowed effects, the unforeseen-spend test, what stays forbidden, what to report for a skipped one.
7. **Support artifacts.** Before writing or cleaning one, read [layout and retention](../project-layout/references/layout.md).
8. **Loops.** Before the first cycle of work that repeats acting and measuring until a condition holds, read [loops](../hive-core/plan/loops.md) and follow it.
9. **End.** At expiry, stop unattended effects, write `unanswered` again on each `delegated` scope with effects still to take and remove `accepted: delegated` from each prerequisite still unmet, in the place step 4 wrote them, preserve each open work item and its checkpoint, and report the unresolved work. At the agreed result, follow [delivery](../hive-core/close/close-report.md#delivery). A prior explicit instruction to close that work applies only if the result is reached while authorization remains active; then run [flow-close](../flow-close/SKILL.md). Report each effect applied with how to revert it and the decisions taken, and return control to the user. Preserve resource expiry and security obligations under their own authorization.

## Decision log

Unattended work and bounded E2E coordination keep one log at `<support home>/workspace/YYYY-MM-DD-<work>/decisions.tsv`, in the main checkout's support home (the declared workspace's `_support/` for work across repositories), never in a worktree the close removes, started from [the template](assets/decision-log.tsv): tab-separated, columns `ts`, `phase`, `decision`, `why`, `evidence`, `result`.

- One single-line row per decision and one per external effect. For an effect, evidence names the target and the change, and result says how to revert it.
- Evidence is a link or path (commit, PR, `file:line`, capture), never a paragraph.
- The task record keeps only progress. Never commit or publish the log unless the user asks; the end report cites it by path.
- In E2E only the coordinator writes it.
