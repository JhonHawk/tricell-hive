# Rule cards and annotations

Read when [drawing and recording](../SKILL.md#draw-and-record), once the first review is reconciled, to write the rules on the canvas; when [recording approval](../SKILL.md#record-approval) after the user answers a rule; in the [mobile phase](approval.md#mobile-phase), to add the rules that hold only on mobile; before a run of the stage changes a page that holds cards this work drew earlier; and from any later flow when a rule the canvas shows changes or a decision contradicts an approved frame. [Business rules](../../hive-core/business/business-rules.md) defines a business rule; [business record](../../hive-core/business/business-record.md) holds the line that records it and its statuses.

The canvas shows the business rules shaping each screen which the frame does not say by itself, so a reader of the design file finds them without the ticket, in two places: a rule already settled is a native annotation on the element it governs, and a rule someone still has to answer, or one cancelled, is a row of a rule card beside the frame. An annotation reaches an agent that reads the frame's design context, attached to that element, and hides with the tool's annotation toggle; a card stays visible to everyone who opens the file, including viewers whose seat may not show annotations, who find the decisions in the ticket and the specification in its source. Neither is part of the interface.

## Which rules go on the canvas

For each screen the work drew, take:

- each `rule:` line of the example's record whose screens include that one, with status `proposed`, `assumption`, `approved` or `stated`;
- each rule that is [stated](../../hive-core/business/business-rules.md#what-a-business-rule-is) and shapes that screen and that the record does not already hold.

Keep a rule only when its condition or its consequence is not written in the frame's visible text: leave out a rule that a label, a helper text or a message of the frame already says in full. Add each stated rule you keep to the record only when that screen has no line for it, as `rule: <the rule> · screen <name> · stated: <source> · found by drawer`.

Both sources above leave out one kind of rule: a field's limit, one of those [form validation](../../hive-core/build/form-validation.md) lists, that form validation reuses from the ticket, a spec, the storage's capacity or an existing field holding the same data. The plan sets such a limit from that same source, and one per field would bury the rules the user has to answer. Any other limit is kept with its record status (`proposed`, `assumption` or `approved`), as any rule is.

Then place each rule you keep by its status:

- `approved` and `stated`: an annotation, as «Write the annotations» sets, on the frame where the rule acts in each screen its line names, as [draw](draw.md#states-and-variants) sets its frames: a rule of a state goes on that state's frame or crop, such as the rule of Save on the edit mode, the rule of a message on the form in error and the rule of Delete on the open menu, not on the screen's frame that also shows the element, and the screen's frame holds only the rules of its default state and of its component states, which have no frame of their own, as «Write the annotations» sets. A rule goes on one frame of each screen its line names, so a reader of any one screen finds it. A rule of a frame this work did not create, other than one the request names as its target, is a row of the card instead, in a decisions or specification block, since this work changes no node it did not create.
- `proposed` and `assumption`, and a rule «After the design stage» cancels: a row of the screen's card.

A screen with no card row gets no card. A `scope` rule has stopped its screens, so it has no frame, no annotation and no card. A screen's states, its crops and its 440 px frames share the screen's card: draw no second one. A screen drawn with alternatives gets one card per alternative.

## Write the annotations

Write them after the first review's findings are fixed and its unsettled rules recorded, never before: the first reviewer must list the unsettled rules without seeing yours. Work on the [current selection](approval.md#before-repeating-a-pattern), including a representative on its own. Add the same rule to later frames as they are drawn.

- Use one annotation category for business rules, named in the session language, such as «Business rule»; create it in the file once, in orange, when it is missing.
- Write one annotation per rule, in that category, on the node of the element it governs, such as a column, an action, a field or a button, or on the frame when it governs no single element. A layer inside a component instance takes no annotation: use the instance.
- Add to a node's annotations, never replace them: a script sets them as a whole list, so read the node's list, add or remove only this work's entry and write the list back, keeping every other annotation on that node.
- A node drawn by cloning another, such as a mobile frame from its web frame, a crop cut from its screen or a shell from a sibling, copies its annotations: right after cloning, remove from the copy every annotation in the business-rule category, before any review, and write the copy's own rules as this section sets.
- Write its text in the session language: the element in bold and the origin, such as `**Save** · Decision · 9 Dec 2026` or `**Price** · Specification · R559`, then the rule in one or two sentences of plain words, never a decision ID alone.
- A settled rule of a component's state, such as a button disabled while the form shows errors, is an annotation on that component in the screen's frame: such a state gets no frame of its own.

## Draw the cards

Draw them in the same pass as the annotations.

- Use the annotation component of the library [design library](design-library.md) binds when it holds one; otherwise define one card component in the file, on the tool's automatic layout and bound to the file's variables, with a white fill and a dashed border so it reads as a note and not as interface, as a piece of this work with its `candidate:` line, and place one instance per screen with rows, and per alternative of a screen. Set each card to 400 px wide, whatever component it comes from, so the slot [canvas sections](sections.md) keeps for it fits.
- Place each card outside its frame's bounds, to the right, aligned to the frame's top and 40 px away, so an export of the frame leaves it out. [Canvas sections](sections.md) sets the section that holds it and the slot it keeps between two frames. Never move a frame this work did not create to make room: ask it as a decision first.
- Open the card with a heading that says it is a design annotation and not interface, then the screen's name, then one line that counts its rows by origin and the screen's annotations, such as `9 still to decide · 2 assumptions · 8 more as annotations`, followed by `Ticket: ABC-123` when the work names a ticket, all in the session language. Every later change to the card's rows or the screen's annotations, when recording approval, in the mobile phase or after the design stage, updates this line in the same edit.
- Group the rows in blocks by origin, each headed by its origin and its count, in this order, since the reader first needs what they must answer; leave out a block with no rows:
  1. still to decide, for a `proposed` rule, each row opening with its number in the accent color, from 1 in the order the rows are first drawn, so the user can point to one, such as «F-01 · 3». A number stays with its rule: when a rule is answered or cancelled the other rows keep theirs, and a rule added later takes the card's next unused number;
  2. assumptions;
  3. decisions and 4. specification, only for the rules that «Which rules go on the canvas» keeps off a frame, each row ending with its date or its source's own identifiers, such as `· R559, R610`, in a muted color;
  5. cancelled, for a rule «After the design stage» cancels, each row ending with the date, the source that cancelled it and the reason.
- Write each row as one paragraph that opens, in bold, with the element of the frame it governs, or the screen when it governs no single element, then the rule in one or two sentences of plain words, never a decision ID alone. A row of a state or a crop opens with that state's name before its element, such as `**Edit · Price:**`, and a rule that holds only on the 440 px frames with «on mobile», such as `**On mobile · Actions column:**`; each keeps its prefix when its row is rewritten or cancelled.
- Put on a card no rule of another screen. A `proposed` or `assumption` rule whose line names several screens is a row of the first named screen's card only, so its number stays one.
- Add one `card: <screen> · <node>` line per card and one `annotation: <screen> · <node> · <rule>` line per annotation to the example's record, where those lines stay: the category is shared by the file, so these lines are what tells this work's annotations from anyone else's. Remove an `annotation:` line with its annotation.

The one follow-up review of [the drawings](../SKILL.md#draw-and-record) covers the annotations and the cards together with the corrected frames, and runs for them alone when no frame was corrected; its brief gives each frame's annotations and each card's node, as [frame review brief](frame-review-brief.md) sets. Fix what holds. They get no further review.

## A card in an earlier format

When a run of the stage changes a page, to draw, correct or regroup, and a card the example's record lists in a `card:` line is not drawn as «Draw the cards» sets, such as rows in recording order, an origin line on each row, decisions or specification rows for a frame this work created, or no count line, rewrite it in the same run: the reader compares the page's rules against one format, and the earlier cards run longer. Keep each rule's text, status, date and source; write each decision and specification row of a frame this work created as an annotation with its `annotation:` line, as «Write the annotations» and «Draw the cards» set; a still-to-decide row without a number takes the card's next unused number. A second card of the same screen, or of the same alternative of a screen, such as one for its buttons' states or one beside its mobile frame, is handled the same way, its remaining rows joining that screen's or alternative's card in their origins' blocks; the cards of different alternatives stay apart. A rule that screen's frames already show is not written twice. A merged still-to-decide row takes the card's next unused number, since its earlier number belonged to the other card. A merged row whose rule holds only on the 440 px frames opens with «on mobile». Then remove the second card and its `card:` line, and a card left with no row and its line. Name each rewritten and merged card in the run's report, with each merged row's earlier and new number. A card no `card:` line lists is not this work's: leave it as it is.

## When the user answers a rule

In the same turn the record's line becomes `approved`, remove that rule's row from the card and write it as an annotation on each drawn screen its line names, with the answer as its text and the date, as «Write the annotations» sets; a rule that «Which rules go on the canvas» keeps off a frame moves to the card's decisions block instead. Remove a card this leaves with no row, and its `card:` line. When the answer replaces a rule the canvas shows as stated, correct it as «After the design stage» sets. When removing the unchosen alternatives as part of approval, remove their cards and `card:` lines with them.

## After the design stage

When a later flow records a change to a rule the canvas shows, as [business rules](../../hive-core/business/business-rules.md) sets, the main thread also does one of these in the same turn:

- With a connection that can write to that Figma file, correct the canvas: add the earlier rule to the card's cancelled block, ending with the date, the source that cancelled it and the reason; then write the rule that replaces it where «Which rules go on the canvas» places it, and remove the earlier rule's row and every annotation of it, one per `annotation:` line naming it, updating those lines. For each screen that has no card, add `card stale: <screen> · <rule>` for the cancelled rule instead of drawing one: the next run of the stage draws it. Change only the annotations the example's `annotation:` lines list, the annotations this correction adds to frames the record lists as this work's, and the card nodes its `card:` lines list, which the global guidance's «Scope and authorization» authorizes without a question. Never change any other property of a frame, or any other node, from outside the design stage.
- Without that connection, without those lines where the flow runs, or when the write fails, add `card stale: <screen> · <rule>` to the work's rule record.

When a decision contradicts what an approved frame itself shows (a region, an action, a state or a text), add `frame stale: <node> · <rule>` to the work's rule record and say so in that turn's message. The build follows the decision, and no flow redraws the frame outside the design stage. The close names each `card stale:` and `frame stale:` line in its final report, as left open.

When [create-design](../SKILL.md) runs again for that work, read those lines and the record's `cancelled` rules before drawing, correct the annotations, the cards and the frames they name, drawing a card a `card stale:` line asks for, and name each corrected line in the stage's report. The plan's revision then removes those lines, as the [rule record](../../hive-core/business/business-record.md) sets; for work without a plan file, remove them from the checkpoint file. A request for the design itself that names existing frames writes their rules beside them as «Which rules go on the canvas» sets and moves none without asking; under unattended delegation the canvas shows the rules as the record holds them, a `proposed` rule as still to decide.
