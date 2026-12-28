# Business-rule record

Read before editing a rule record. [Business rules](business-rules.md#when-a-rule-enters-the-record) sets when.

Each work item has one rule record, a list of lines in this format:

`rule: <the rule> · screen <names, or none> · <status> · found by <drawer | reviewer | research | plan | build | verify>`

Write the rule in plain words a reader outside the conversation understands. The status is one of:

- `proposed`: the user has not decided it yet.
- `assumption`: adopted without asking, as [questions](../messages/questions.md) «Decide and list» sets.
- `scope`: it changes the scope, as [draw and record](../../create-design/SKILL.md#draw-and-record) sets.
- `approved <date>: <answer>`: the user decided it.
- `stated: <source>`: a source already says it. Only an example's record holds this status, for the canvas, as [rule cards](../../create-design/references/rule-cards.md) sets; the plan does not copy these lines.
- `cancelled <date>: <reason> · replaced by <the rule that replaces it>`: a later decision replaced it.

Never delete or rewrite a rule. On replacement, mark its line `cancelled` and add a separate line for the new rule. If only a ticket or document states the old one, quote it with its source as `cancelled`. State why the old rule no longer holds in terms its author can understand.

The record lives in one place at a time:

- During the design stage, the `examples.md` that [create-design](../../create-design/SKILL.md) writes.
- Once the plan writes a plan file, its `## Business rules` section, which governs from then on. The plan copies there the `rule:` lines of `examples.md` except the `stated` ones, and the ticket's control lines; when a design stage runs again, its revision copies the changed lines and removes the `card stale:` and `frame stale:` lines that stage corrected.
- When Plan or Build starts without a plan file, use the [short record](../plan/checkpoint.md) for the same transfer and revisions. When a plan file succeeds it, transfer the current lines and sources.

The record also holds the ticket's control lines, `ticket section: <key> · <heading>` and `ticket write: <date> · <moment> · <key>`, and the `card stale:` and `frame stale:` lines of [rule cards](../../create-design/references/rule-cards.md); the `card:` lines stay in the example's record.
