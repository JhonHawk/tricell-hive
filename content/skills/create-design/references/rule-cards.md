# Rule cards

Read at step 5 of [create-design](../SKILL.md), once the first review is reconciled, to draw the rule cards; at its step 7, when the user answers a rule; in the [mobile phase](approval.md#mobile-phase), to add the rows that hold only on mobile; and from any later flow when a rule a card shows changes or a decision contradicts an approved frame. [Business rules](../../hive-core/business/business-rules.md) defines a business rule; [business record](../../hive-core/business/business-record.md) holds the line that records it and its statuses.

A rule card is an annotation beside a frame that lists the business rules shaping that screen which the frame does not say by itself, apart from the reused field limits «Which rules go on a card» leaves out, so a reader of the design file finds them without the ticket; it is not part of the interface.

## Which rules go on a card

For each frame the work drew, take:

- each `rule:` line of the example's record whose screen is that frame's, with status `proposed`, `assumption`, `approved` or `stated`;
- each rule that is [stated](../../hive-core/business/business-rules.md#what-a-business-rule-is) and shapes that screen and that the record does not already hold.

Keep a rule only when its condition or its consequence is not written in the frame's visible text: leave out a rule that a label, a helper text or a message of the frame already says in full. Add each stated rule you keep to the record only when that screen has no line for it, as `rule: <the rule> · screen <name> · stated: <source> · found by drawer`.

Both sources above leave out one kind of rule: a field's limit, one of those [form validation](../../hive-core/build/form-validation.md) lists, that form validation reuses from the ticket, a spec, the storage's capacity or an existing field holding the same data. The plan sets such a limit from that same source, and a row per field would bury the rules the user has to answer. Any other limit keeps its row with its record status (`proposed`, `assumption` or `approved`), as any rule does.

A frame with no rule to keep gets no card. A `scope` rule has stopped its screens, so it has no frame and no card. The 440 px frames of a web screen served on mobile share their screen's card: draw no second one. A rule that holds only on mobile, or a difference of behavior only the mobile frames show, goes on that card in a row whose origin line starts with «on mobile», added when the [mobile phase](approval.md#mobile-phase) draws those frames; a frame with no card gets one then. A screen drawn with alternatives gets one card per alternative.

## Draw the cards

Draw them after the first review's findings are fixed and its unsettled rules recorded, never before: the first reviewer must list the unsettled rules without seeing yours. For several screens, that review is the one of the whole set, not the earlier review of the first screen alone (which gets no cards and no follow-up).

- Use the annotation component of the library [design library](design-library.md) binds when it holds one; otherwise define one card component in the file, on the tool's automatic layout and bound to the file's variables, as a piece of this work with its `candidate:` line, and place one instance per frame. Set each card to 400 px wide, whatever component it comes from, so the slot [canvas sections](sections.md) keeps for it fits.
- Place each card outside its frame's bounds, to the right, aligned to the frame's top and 40 px away, so an export of the frame leaves it out. [Canvas sections](sections.md) sets the section that holds it and the slot it keeps between two frames. Never move a frame this work did not create to make room: ask it as a decision first.
- Open the card with a heading that says it is a design annotation and not interface, in the session language.
- Write one row per rule: a line with its origin, then the rule below it in one or two sentences of plain words, never a decision ID alone, with a blank line between rows. The origin is one of these, named in the session language, such as `Specification · R559, R610` or `Decision · 28 Nov 2026`: the specification, for a `stated` rule, followed by the source's own identifiers when it has them; a decision, for an `approved` rule, followed by its date; an assumption; still to decide, for a `proposed` rule; or cancelled, followed by the date, the source that cancelled it and the reason, for a row «After the design stage» marks. A rule that holds only on the 440 px frames puts «on mobile» before its origin, such as `On mobile · Still to decide`, and keeps it when its row is rewritten or cancelled.
- Put on a card no row that repeats the frame's text and no rule of another screen.
- Add one `card: <screen> · <node>` line per card to the example's record, where those lines stay.

Then the one follow-up review of step 5 covers the cards together with the corrected frames, and runs for the cards alone when no frame was corrected; its brief gives each card's node, as [frame review brief](frame-review-brief.md) sets. Fix what holds. The cards get no further review.

## When the user answers a rule

At step 7, in the same turn the record's line becomes `approved`, rewrite that rule's row: its origin becomes a decision with the date, and its text the answer. When the answer replaces a rule a card shows as stated, correct that card as «After the design stage» sets: the stated row stays, marked as cancelled, beside the new one. When step 7 removes the alternatives not chosen, remove their cards and `card:` lines with them.

## After the design stage

When a later flow records a change to a rule a card shows, as [business rules](../../hive-core/business/business-rules.md) sets, the main thread also does one of these in the same turn:

- With a connection that can write to that Figma file, correct the card: mark the earlier row as cancelled, its origin line naming the date, the source that cancelled it and the reason, and add a row for the rule that replaces it; never delete the earlier row. Change only the card nodes the example's record lists in its `card:` lines, which the global guidance's «Scope and authorization» authorizes without a question. Never change a frame or any other node from outside the design stage.
- Without that connection, without those `card:` lines where the flow runs, or when the write fails, add `card stale: <screen> · <rule>` to the work's rule record.

When a decision contradicts what an approved frame itself shows (a region, an action, a state or a text), add `frame stale: <node> · <rule>` to the work's rule record and say so in that turn's message. The build follows the decision, and no flow redraws the frame outside the design stage. The close names each `card stale:` and `frame stale:` line in its final report, as left open.

When [create-design](../SKILL.md) runs again for that work, read those lines and the record's `cancelled` rules before drawing, correct the cards and the frames they name, and name each corrected line in the stage's report. The plan's revision then removes those lines, as the [rule record](../../hive-core/business/business-record.md) sets; for work without a plan file, remove them from the checkpoint file. A request for the design itself that names existing frames draws their cards beside them and moves none without asking; under unattended delegation the cards show the rules as the record holds them, a `proposed` rule as still to decide.
