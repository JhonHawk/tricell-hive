# Choose, record and close

Read before [drawing](../SKILL.md#draw-and-record), when [choosing examples](../SKILL.md#choose-examples), when [recording approval](../SKILL.md#record-approval), during the mobile phase and at [stage close](../SKILL.md#close-the-stage).

## Before repeating a pattern

Start with the undrawn or changed parts. Reuse [covered parts](../../hive-core/ui/ui-example.md#coverage) without drawing or asking again. When several screens would share a composition the request, existing screens and [approved examples](../../hive-core/ui/ui-example.md#coverage) leave open, draw only the screen that uses the most pieces of that pattern. Include its required states and any requested alternatives. Keep the other screens of that family undrawn. For independent patterns select one representative each. A single screen or a composition already settled goes straight through the same review and choice, without a separate preview round.

Have each selection recorded, independently reviewed and corrected as [example record](example-record.md#the-review) sets. Before copying the pattern, require the user's explicit approval under «Choose» below for the reviewed revision of the part to reuse. Silence, delegation, a reviewer's verdict, a rejection or an unanswered correction leaves that part pending. After a change, repeat review and choice for the affected part before using it again. When an approved representative is on record, check the same evidence before continuing with the rest. Continue independent work. That approval permits drawing the remaining frames from that pattern. It approves none of those frames in advance.

## Choose

Show the reviewed frames with their locations, composition, covered parts and what would use the pattern. List screens stopped by a `scope` rule separately. In one [decision round](../../hive-core/messages/questions.md#format), ask to approve the shown selection or name corrections. Identify the recommended alternative for each screen with options and let the user choose a different one. A choice to approve all except named corrections covers only the other items shown. Keep anything declined, missing or ambiguous pending.

After drawing the rest of the phase, review any remaining frames and their fit together. Ask once for the parts [without approval](../../hive-core/ui/ui-example.md#coverage). Skip the visual question when none remain, even if the representative is the entire delivery. Do not repeat an answered decision.

In the same round, ask each `proposed` rule as a decision of its own, and word the set's approve option to hold under every answer, naming that decision, such as "approve the composition, with the rule you choose in D12; a different answer is redrawn and shown to you again"; list the assumptions in the message as [questions](../../hive-core/messages/questions.md) «Decide and list» sets. When a rule's answer differs from what is drawn, redraw that part and keep the screen pending, even when its approve option was chosen, until the user approves it as redrawn. For a correction, update the record, repeat [review](example-record.md#the-review) for changed parts and affected neighbors, and return only the affected scope for approval.

When the user's correction sets a convention for screens beyond this one, such as the row actions of every list, ask in the round that asks the approval, once per convention, whether to record it among the **Decisions** of the app's `DESIGN.md`; a yes is the user's instruction, kept in the record for the plan to act on. Ask in the same round whether to record the file or the library, as [design library](design-library.md)'s «Record it» sets.

## Record the approval

In the same turn the user answers a rule, write its line as `approved <date>: <answer>` and move it from its card's row to annotations, as [rule cards](rule-cards.md#when-the-user-answers-a-rule) sets. Record each answer as it arrives. For a visual choice:

- record the selection and date against the [exact parts shown](example-record.md#the-record), retaining prior revisions.
- update a whole screen to `approved <date>` only when all its required parts in this phase are approved. Keep other approvals intact.
- add the user's answer about each convention.
- keep the answer about the file and the library as «Record it» sets, a yes as `pending` with nothing written in the repository.
- once the choice is settled, remove only the unchosen alternatives this work created and the components, variables and `candidate:` lines only they used. Keep the evidence for approved revisions.

Write the work's rules at the [ticket write](../../hive-core/business/business-ticket.md) for the completed phase. A pattern choice alone changes no rule or ticket. Write the approved example in the report. A plan with a plan file copies the record into the `UI` part of its `## Design` and its `rule:` lines into its `## Business rules`; work without one copies both into its checkpoint file, so a stage in another checkout finds them.

## Mobile phase

Read when the work has a web app served on mobile, as [draw](draw.md#width) sets, once every web screen not stopped by a `scope` rule is approved; a screen kept pending by a correction or a rule's answer holds the phase until the user approves it. An app that runs only on mobile has one phase, so the stage skips this section for it. In the turn the last of those approvals is recorded, in this order:

1. Apply [the same selection and approval order](#before-repeating-a-pattern) within this phase. For the current selection draw the 440 px frames [draw](draw.md#width) sets, in the mobile twin section [sections](sections.md) sets, from the approved web frames and their pieces.
2. Record each mobile frame in `examples.md`, as [example record](example-record.md) sets.
3. Have the mobile frames reviewed by one `hive-review-ux` child, briefed as [frame review brief](frame-review-brief.md) sets, without the annotations and the cards, so it lists the unsettled mobile rules on its own; record and fix what holds as [example record](example-record.md#the-review) sets.
4. Add the rules that hold only on mobile, as annotations on the mobile frames and «on mobile» rows of the web cards, as [rule cards](rule-cards.md) sets, then have only the corrected frames, the new annotations and the changed cards reviewed again once.
5. Follow «Choose» and «Record the approval» for this selection. Continue from step 1 for the remaining mobile frames.

A correction to a web screen that the user asks for during the mobile phase also invalidates the mobile parts it affects. Review and return the affected parts for approval together, respecting the decision before repeating a changed pattern. When the stage runs again for screens a `scope` rule stopped, their mobile frames follow the same phase once their web frames are approved.

## Close the stage

When the record holds a `scope` rule, ask the approval of the other screens as the choice above sets and, for a web app served on mobile, run the [mobile phase](#mobile-phase) for them, then end with the next-step block toward [hive-mode](../../hive-mode/SKILL.md) naming those rules instead of the block toward the plan. When the stage runs again for this work, [drawing](../SKILL.md#draw-and-record) resumes from the record. A request whose deliverable is the design ends as [A request for the design itself](special-cases.md#a-request-for-the-design-itself) sets, not here.

Otherwise, once every screen and, for a web app served on mobile, its mobile frames are approved, end with the next-step block toward [flow-plan](../../flow-plan/SKILL.md), as [the next-step block](../../hive-core/messages/report-endings.md#the-next-step-block) sets, naming the approved example and its record. Recommend `flow-build` instead only when all of these hold:

- the block that offered this stage listed `flow-build` as a reply;
- the approved examples add no region the request did not name;
- the record holds no yes to recording a convention and no `pending` file or library;
- no rule in it is still `proposed`.

The plan takes the example as the screen's reference, as [UI decisions](../../hive-core/ui/ui-plan.md) sets, and adds the task that writes each convention, and a `pending` file or library, when the record holds that instruction; a build without a plan keeps the record in its checkpoint file, as [checkpoint](../../hive-core/plan/checkpoint.md) sets.
