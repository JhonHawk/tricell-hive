# Status reports

Read before writing a report of progress against a plan, after [printed documents](../print-documents.md), which holds the markup and what every format shares. Finished work the reader must accept is a [delivery report](delivery-report.md).

The reader decides whether the date still holds, what to unblock and what to give up. Many read only the cover and what stops progress, so both say it whole.

Start from [status-report](../../assets/print/examples/status-report.html), with `pages: 2`. From the second report on, allow one more page for what changed.

## Sources

- The project's board, read the day of the report: state, milestone, first start and last close of each task.
- The plan, with the dates that were promised, and the previous report, with what it said would come next.
- The open decisions: tasks that wait for an answer, and the messages that asked for it.

## Ask when missing

Who receives it, the period it covers, and which goal and date to measure against, when the plan has several or none and no previous report measured one.

## Count the same way everywhere

- Every figure comes from one reading of the board with one filter, so the groups add up to the plan’s total. A canceled task counts in neither side.
- “Done” is the board’s done state. Work in review or merged but not closed is still open.
- A finished bar goes from the first start to the last real close. An open one ends at the date the plan gives, and its `data-done` is the share of its tasks that are done.
- Work that is on no board is not counted. Name it as such when the reader needs it.

## When the plan has no dates

Ask for them once, as above. Without them, the title says so, such as “Two of six stages done, with no date for the rest”, and a table of the groups takes the place of the timeline: what each one gives, its count, its last close and its state, with “No date” where one is missing. The score counts the whole plan, and the dates to agree go in what stops progress.

## Blocks, in this order

1. **Cover.** Its first line names the project. The title answers whether the date holds: on time, at risk and what it depends on, late and until when, or done. The text says what already works and what is missing. The score counts the tasks of the next goal, with the days left, and one line gives the whole plan.
2. **What changed since the previous report**, from the second one on: what it promised and what happened.
3. **Plan against progress.** One row per group of work the reader knows by name, 8 at most, with its dates, its count and its state. A mark for the goal and another for today. Under each name, the reason when it is late or waiting.
4. **What stops progress**, with who answers and by when. The heading counts the decisions and how many have no date.
5. **A proposal**, only when a decision would change the date: what to do, and when the answer is needed.
6. **The open tasks of the goal**, split into those that can start and those that wait, each with its code and what it means for the user of the product.
7. **The other open tasks**, by group, one line each.
8. **Tasks closed per week**, with at least 3 weeks of data. The projection names the pace it uses and the tasks it counts.
9. **Sources**, with the date the board was read and how it was counted.

## Leave out

- The diary of what was done each day, and the list of closed tasks: their number is in their group’s row.
- Commits, branches and pull requests.
- A percentage without its count, and adjectives instead of the count.
