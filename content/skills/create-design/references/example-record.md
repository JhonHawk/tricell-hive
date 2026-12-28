# Example record and review

Read when [drawing and recording](../SKILL.md#draw-and-record) as soon as the frames are drawn, before the review and before asking anything, and in the [mobile phase](approval.md#mobile-phase) when its frames are drawn: it sets the rules to list, the record to write and the review that follows.

## Rules the frames show

While drawing, list each business rule the frames show that the [sources read before drawing](../SKILL.md#load-before-drawing) do not settle and that the siblings or their code do not already implement. [Business rules](../../hive-core/business/business-rules.md) defines a rule; [business record](../../hive-core/business/business-record.md) holds the line that records it. Draw the behavior you recommend and record the rule as `proposed`, so approving the screen does not decide it unseen. A rule that passes that leaf's test of `assumption` is one: list it when [asking for approval](../SKILL.md#choose-examples), as [questions](../../hive-core/messages/questions.md) «Decide and list» sets, instead of asking it. A rule that adds a capability the request did not name, changes data or settings that other screens or modules use, or changes a permission is a `scope` rule: mark each screen it shapes `stopped by <the rule>`, delete any part of their frames you drew, and finish drawing and reviewing the other screens. Exclude stopped screens from review, omit the rule from the approval round and [end the stage](../SKILL.md#close-the-stage) toward research.

## The record

Write in `examples.md`, created with the inventory in the work's folder under `_support/workspace/`, placed as [layout](../../project-layout/references/layout.md) sets:

- the tool, the file's location, each frame's node, each prototype overlay as [draw](draw.md#prototype) sets, and the identifiers of the components and variables this work created;
- the path of each frame's local image in that folder's `images/`;
- one status line per screen of the work, `drawn, under review` or `stopped by <the rule>`;
- apart from those, one `rule:` line per rule, `proposed`, `assumption` or `scope`, found by the drawer or the reviewer;
- in the mobile phase, one status line per mobile frame, `mobile · <screen>` for the screen's own frame and `mobile · <screen> · <state>` for a state's, followed by the same statuses (`drawn, under review`, then `drawn, pending the user's approval`, then `approved <date>`); a rule the mobile frames show is recorded as the drawer's rules are;
- one `candidate: <piece> · <node>` line per piece defined outside the bound library, which the approval message lists.

The location and the nodes are the record: the image is a local copy, read again from them where it is missing.

## The review

Have one `hive-review-ux` child review the frames against the request, the siblings, the recorded decisions and their alignment, briefed as [frame review brief](frame-review-brief.md) sets. The reviewer lists apart the rules it found unsettled: check each one the record lacks against the sources read before drawing and the siblings and their code, drop those they settle, and record the rest, found by the reviewer, as the drawer's rules above, a `scope` one stopping its screen. Fix the findings that hold as [drawing and recording](../SKILL.md#draw-and-record) sets for a correction, then write the annotations and draw the rule cards as [rule cards](rule-cards.md) sets, have only the corrected frames, the annotations and the cards reviewed again once, and set each status line that reads `drawn, under review` to `drawn, pending the user's approval`. Name in the approval message the findings that remain, the checks the review reports as not run and a verdict still not passed.
