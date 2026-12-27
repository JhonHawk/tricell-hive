---
name: create-design
description: "Design work in Figma, through four entries: draw a screen as frames in the project's Figma file, reviewed and approved by the user, as the example the plan, build and verification compare against; correct frames a request names; review a design someone else drew, from a Figma link or an image, without drawing; create or refresh the app's DESIGN.md. Holds the UI criteria every screen build and review applies. Use for a new or recomposed screen when the host can write to Figma, a design as the deliverable, a design review, or DESIGN.md. Not for a change that keeps the layout, or text sketches, which the plan draws."
---

# Design in Figma: draw, correct, review, record

Pick the entry by what the request asks.

| Entry | When | What it does |
| --- | --- | --- |
| Draw | A new or recomposed screen before the plan, or a design as the deliverable | Steps 1 to 8 |
| Correct | A request that names existing frames as its target | Steps 1 to 8 with [special cases](references/special-cases.md#a-request-for-the-design-itself) |
| Review an existing design | A Figma link or an image of a design someone else drew | [review](references/review.md); draws nothing |
| Create or refresh `DESIGN.md` | The user asks, or a UI plan needs it | [UI criteria](references/ui-criteria.md) and [design record](references/design-record.md#writing) |

## Design a screen in Figma before the plan

An example is a drawing of one screen, a frame in the project's Figma file, that the user picks or corrects before the work is planned; the plan, the build and the verification compare against it. This stage is optional and publishes nothing to the viewer. It writes only in that Figma file, in the work's folder under `_support/workspace/` and, at step 7, the rules of the work's ticket; it edits nothing in the repository.

Enter by the user's typed command, their choice of this stage in the next-step block of [hive-mode](../hive-mode/SKILL.md), or continuation from research for a request whose deliverable is the design. That reply or request is the user's instruction for the writes this stage makes to the Figma file step 3 resolves, limited to what the work creates; a write that spends money or paid quota still gets its own question. Follow the steps in order.

### Check the connection

1. Check the connection as [design stage](../hive-core/ui/design-stage.md) sets. Without it, draw nothing and report the blocker with what is missing: for a screen that will be built, end with the next-step block toward [flow-plan](../flow-plan/SKILL.md), which draws its text sketches; for a request whose deliverable is the design, the only route is connecting Figma.
2. **Load before drawing.** Read the usage instructions the Figma connection ships, such as a skill it marks as required before writing to the canvas. Then load the project's design system as [UI criteria](references/ui-criteria.md) sets (the app's `DESIGN.md`, its library and customization layer, and the decisions recorded in its **Decisions**), and gather the sources that settle a business rule, as step 5 uses them: the request, the ticket with its criteria and comments, and research's decisions as the conversation, ticket or work record holds them. Draw nothing before all are read.

### Resolve the file

3. Resolve the file as «In the stage» of [design stage](../hive-core/ui/design-stage.md) sets, then read it: when the connection cannot write to it (view-only access), draw nothing and report it as step 1 sets. Read and measure the screen's siblings, the frames of the same module or navigation in that file and the screens of its code: they fix the app shell, header, toolbar, table, row actions, whether a form is a page or a dialog, and spacing. Then follow [design library](references/design-library.md): the siblings' records, the library to bind, the inventory, the pieces to reuse, and how steps 6 and 7 record the file and library.
4. **Say what the user will do by hand.** Before the first drawing, list each step in Figma only the user can take (publishing or adding the bound library) and when it comes, or say there is none.

### Draw and record

5. When this work's record already lists screens stopped by a `scope` rule, as after research settled it, write each such rule research settled as `approved <date>: <answer>` and draw only those screens; the others keep their status. Otherwise, draw the examples per screen that [design stage](../hive-core/ui/design-stage.md) sets, following its siblings and the recorded decisions. Read [draw](references/draw.md) before drawing: each frame's width, how states and variants are drawn, which validation frames a form gets, what you may change in the file, and how the main thread draws. Draw with the project's tokens and components, the real labels and data of realistic volume, on the page [draw](references/draw.md#what-the-stage-may-change-in-the-file) sets, grouped as [sections](references/sections.md) sets.

   - When the work has more than one screen, first draw, at its main width only, the one that uses the most inventory pieces. Record it, have it alone reviewed and that review reconciled as this step sets for the set, without annotations, cards or a follow-up, and give the user its location without asking or ending the turn. Then draw the others from its pieces; the 440 px frames wait for the mobile phase of [approval](references/approval.md#mobile-phase). The review below covers the whole set of the phase, that screen too.
   - As soon as the frames are drawn, before the review and before asking anything, read [example record](references/example-record.md) and follow it, in this order:
     - list the business rules, as [business rules](../hive-core/business/business-rules.md) defines them, that the frames show and step 2's sources leave unsettled, and record each as `proposed`, `assumption` or `scope` as [business record](../hive-core/business/business-record.md) sets (a `scope` rule stops the screens it shapes);
     - write the record in `examples.md`;
     - have one `hive-review-ux` child review the frames;
     - fix the findings that hold;
     - write the rules as annotations on the frames and draw the rule cards beside them, as [rule cards](references/rule-cards.md) sets;
     - have only the corrected frames, the annotations and the cards reviewed again once.

### Choose examples

6. Choose as [approval](references/approval.md) sets: finish drawing and reviewing every frame [draw](references/draw.md) sets, list screens stopped by a `scope` rule apart, and ask the approval of the completed set of the phase in course and, in the same round, each `proposed` rule as a decision of its own, once per convention whether to record it in `DESIGN.md`, and whether to record the file or the library.

### Record approval

7. Record the approval in the turn the user answers, as [approval](references/approval.md#record-the-approval) sets: each rule's and approved screen's line, the answers about conventions, the file and the library, and the work's rules in its ticket, as [business rules ticket](../hive-core/business/business-ticket.md) sets; the alternatives not chosen are removed. A web app served on mobile continues, once the web set's approval is recorded, with the [mobile phase](references/approval.md#mobile-phase).

### Close the stage

8. Close the stage as [approval](references/approval.md#close-the-stage) sets: with a `scope` rule in the record, end toward [hive-mode](../hive-mode/SKILL.md) naming it; otherwise, once every screen and, for a web app served on mobile, its mobile frames are approved, end toward `flow-plan`. A request whose deliverable is the design is the instruction for these steps, and its target, not-done state and close follow [special cases](references/special-cases.md#a-request-for-the-design-itself).

## Unattended delegation

While [unattended delegation](../unattended-delegation/SKILL.md) is active, ask none of the questions of steps 3 and 6, and follow [special cases](references/special-cases.md#unattended-delegation).
