# Business rules

Read when a business rule is added, replaced or cancelled, or a work item closes its rules. A work item decides or assumes the rule, in any flow.

## What a business rule is

A business rule is a behavior of the product in a situation: what an action requires, who may take it, which state follows it, what it blocks or keeps, or where a setting that applies beyond one screen lives. A choice of layout, wording, component or code structure that changes none of those is not one.

A rule is **stated** when the request, the ticket (description, criteria or comments) or the documentation the work read says it. The section and comments the writes below add to a ticket are copies of the record, never a source: a rule found only there is not stated.

## When a rule enters the record

In any flow, use the [rule record](business-record.md) in the same turn a decision or assumption adds, replaces or cancels a rule:

- Record a new user decision absent from the sources or replacing a stated or recorded rule as `approved`. Follow the record's replacement procedure.
- Apply [what to ask](../messages/questions.md#what-to-ask). When the main thread may decide, record `assumption` and list it until the user decides. Otherwise ask a [decision](../messages/questions.md#format). On an approved route use [when to stop](../build/background-wait.md#when-to-stop).
- A child reports a rule it had to assume: check it against the sources, record it the same way and state it. A child never writes the record, the ticket or the design file; the brief of a child that builds or draws asks it to report each such rule.
- A flow starts after research: write as `approved` each rule the user decided in research that no source states. Research itself writes no record and no ticket.

When the rule that changes is on the design's canvas, or a decision contradicts an approved frame, also follow «After the design stage» of [rule cards](../../create-design/references/rule-cards.md).

[Plan record](../plan/plan-record.md#plan-file) sets the spec edit for a rule that changes an observable behavior; when a repository file states a rule the work cancels or replaces, the plan has a task that updates it. A document outside the repository is never edited: the ticket's section records the change.

## At completion

At the completion point, make write 3 of the [ticket write](business-ticket.md) when it applies; otherwise list the record's rules in the final report. Either way, name in that report each `card stale:` and `frame stale:` line of the record, as «After the design stage» of [rule cards](../../create-design/references/rule-cards.md) sets.
