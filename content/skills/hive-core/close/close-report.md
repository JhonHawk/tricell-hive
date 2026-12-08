# Final report, findings and repetitions

Read at the agreed delivery endpoint, before a close report or when classifying a finding.

## Delivery

The flow that reaches the agreed result writes one Delivery and ends its turn unless an explicit instruction already authorizes the next action. An inner flow hands its evidence to the outer flow; it does not emit another Delivery. A pause, block or expiry reports its actual state, not a completed result.

Before reporting, retain a delivery receipt in the repository's ignored support work folder, keyed by the ticket or work name, even when there is no plan. Reuse the same receipt on resume and close, including a previous pending-close record. Link it from the plan when one exists. Record the delivery mode, result and revision, evidence and captures, viewer work key, ID from the capture receipt and last capture stage, work-owned resources and their lifetimes, rules, time record ID, and each effect applied or pending. Record where to resume and the owner and blocker of each pending action. Preserve the receipt and evidence for explicit close.

For paused or held work, keep evidence local and honor publication restrictions. For an operational task, write to its tracker only as global scope permits. Apply the result's ticket state, integration-linked time and business rule writes and evidence attachments under their canonical rules, recording each effect in the receipt so a later close does not repeat it. Mark a retained plan Completed when the agreed result is reached, including `ready` and chosen `hold`: this records delivery, not completed hygiene. For work with captures follow [viewer delivery state](../ui/viewer-close.md#close-and-input-hygiene). Keep resources and support material for review. Do not run close or cleanup at delivery.

Start the report with **Delivery**, then give the result and evidence, omitted checks and reasons, findings, the [every-clone facts and scripts](#every-clone-facts-and-scripts) and each pending action with its owner and blocker, each step the user asked for that the delivery did not make included. Name each criterion with its evidence, any user corrections, local repairs and CI-only checks. A criterion whose `Observed in:` names a deployed environment where no functional walk of [flow-deploy](../../flow-deploy/references/deployment-checks.md#functional-walk) ran is reported as not verified among the omitted checks, with that environment and the cause, no deploy walk ran, and not among the criteria named with evidence. It is not a pending action or pending work: that walk runs only when the project declares it or the user asks, and a promotion the user did not ask for is not [pending work](close-hygiene.md#pending-work) either. The criterion stays not verified until that walk observes it, as [flow-plan](../../flow-plan/SKILL.md#acceptance-criteria) sets. List under «What I decided» the decisions the build took without asking and no earlier message showed, as [flow-build](../../flow-build/SKILL.md) sets. Include the [verification floor](../build/verification-floor.md#what-the-report-carries) check results and defect proof, Try it when applicable, and the principles handed over by Build. State the pull request and ticket state for an integration, and distinguish a pending base CI check. For `ready`, identify the open PR, head and checked base, CI and who must merge it. For `hold`, identify the verified working tree and publication restrictions. For deployment, give each environment's verified served revision, health and functional acceptance, and any unmet or unrun checks, rollback triggers, accepted pre-existing CI failures and ticket transitions. Name any work-owned process retained for testing and its lifetime. A later observation of a merge updates the ticket under [ticket state](../tracker/ticket-state.md), without polling solely for that purpose, cleanup or a second Delivery.

## Close report

After an explicit close, report only what the close did and what remains, including each retained resource and its reason. Reuse the receipt to avoid repeating delivery effects; update it with the close outcome and pending actions. A second close skips effects already recorded. Report support material as [support material](../../flow-close/references/support-material.md) sets. Include findings and repetitions when applicable, and each reply the [footer](../messages/report-endings.md#the-close-footer) leaves out, with how to ask for it.

Use the [Git read-back and receipt](../../flow-close/references/branch-cleanup.md#verify-and-retry). Report repositories checked, base updates, confirmed absences and stray clones. Under **Pending Git cleanup**, give each present or unverified resource its repository, kind, exact identifier, state, reason, owner and retry condition. For a retained branch write ``kept `<branch>``` and name the local or remote copy. Keep protected material private and hygiene pending independently of delivery or ticket state.

When the user asks to keep or share the report, or it exceeds one screen, offer a `create-report` page as a reply of the close footer in [report endings](../messages/report-endings.md#the-close-footer).

## Findings at the close

**See the findings** shows one table, after checking each finding for an existing ticket as [create-issue](../../create-issue/SKILL.md) step 2 sets:

| ID | Finding | Detail and impact | Decision |
| --- | --- | --- | --- |
| H1 | <what, with its severity> | <where, how it fails, who it affects, the evidence> | <listed, in the ticket proposal, or asked: fix now, ticket or ignore recommended, with its reason> |

Each decision is the one the sorting of [review findings](../review/review-findings.md) gives it. Then ask as a round ([asking a round](../messages/questions.md)) only what that sorting leaves to the user and has no answer yet:

- the ticket proposal;
- each finding asked on its own, with the options fix now, ticket and ignore and its recommendation starred: fixing now or a ticket as the ticket rule of [scope changes](../plan/scope-changes.md) sets, ignoring when the finding did not recur or has no impact.

A listed finding is acted on only when the user names it. The user may answer all at once or a few at a time, such as "H1 ticket, H2 ignore". A ticket answer creates it as create-issue sets; a fix-now answer runs **Resolve findings now** as [report-endings](../messages/report-endings.md#the-close-footer) sets; an ignore answer is noted in the report. When every finding has an answer, end again with the close's reply block, without the findings replies.

**Find the next ticket** runs research's [status report](../../hive-mode/playbooks/ticket-status.md#find-the-next-ticket) for that reply.

## Findings

A finding is a defect the work found but did not fix: a review finding below P1, a UI defect that was already there, a test that already failed or fails intermittently (keep its error output), or anything else noticed on the way. Each carries one priority by its observable impact, whatever scale its source used:

- P0 blocks the release, an operation or a core flow for every input.
- P1 is blocking, one that breaks a criterion, a contract, data, security or the build, and must be fixed before merge.
- P2 should be fixed but does not block.
- P3 is cosmetic or internal: it breaks no criterion, contract, data or flow.

A finding against code that classifies free text by patterns that fails only on text the reviewer wrote, not on a file or record that predates the review, is at most P2 unless it breaks a contract, data or the build, or sits at a [security boundary](../build/security-boundaries.md). Each finding takes the decision the sorting of [review findings](../review/review-findings.md) gives it, and one no review sorted, such as one noticed on the way, is sorted the same way at the close. The report gives each finding one line with its decision. Never open a ticket without the user's answer, which unattended delegation gives at its step 5.

## Repetitions

A repetition is something the work repeated and did not turn into a mechanism under [defect fix](../build/defect-fix.md) point 5: an inline script or command chain the work ran two or more times for the same purpose, or a correction the user gave twice in the work. List each on one line, with what repeated, how many times and the mechanism that point would choose, and ask nothing about it; a work with none has no such part. [Script lifecycle](../../project-layout/references/script-lifecycle.md) sets where a script goes.

At close, search the project's persistent memory for each repetition by the terms of its purpose, then create or update one record under the topic `repetition/<tool>-<target>` in kebab case, such as `repetition/link-check-docs`, with the sessions that saw it, their dates and its count. A record under the earlier prefix `candidate/` counts as a repetition record: update it under its own `candidate/` key. A repetition seen in two sessions or more is offered as the **Turn a repetition into a mechanism** reply of the close row of [report-endings](../messages/report-endings.md#the-close-footer); it is not a finding, since it is no defect.

## Every-clone facts and scripts

Name once, on one line, each fact or script the work verified or needed that [local record](../local/local-record.md) or [local script](../local/local-script.md) keeps out of the local files because every clone needs it, with the tracked file or code it belongs in, and ask nothing about it; a work with none has no such part.
