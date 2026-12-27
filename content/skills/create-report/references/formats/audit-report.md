# Audit reports

Read before writing the findings of a review of code, security, infrastructure or a process, after [printed documents](../print-documents.md), which holds the markup and what every format shares. Findings that someone asks for in the chat are answered there.

The reader decides whether something can go on, such as open, stay on or be turned off, and what to fix first. They read page 1. Whoever fixes a finding reads only that one, so each finding stands alone.

Start from [audit-report](../../assets/print/examples/audit-report.html), with `pages: 8`.

## Sources

- The request: what had to be checked, and against what, such as a contract, a list of rules or a standard, with its version.
- What was reviewed: the version, the branch or the environment, and the date.
- The evidence of each finding: file and line, command and result, or test and date.
- The previous audit, when there is one. A finding that is still open keeps its code.

## Ask when missing

Who receives it and what they decide with it; what it is measured against; whether the state and the effort of each finding are known; and whether it may name people, clients or suppliers.

## Blocks, in this order

1. **Cover.** The title is the conclusion, with its condition, such as “Room Booking can open once three findings are fixed”. The text says what holds and what does not.
2. **What to do first**, in the `callout`: up to 3 `steps`, each with the codes it closes. Steps of more than 20 words go one under another, without `data-cols`.
3. **What changed since the version you read**, from the second version on.
4. **Findings by severity**: a `severity` row per level, with its count, what that level means here, and each finding with its page. High and medium are `cards`, low an `index`. When the letters of the codes group the findings, a `note` under the map says what each one means.
5. **Where the risk is**: a drawing of the parts, each with the codes of its findings.
6. **The cause**, when the request asks for one: what was suspected, what changed and when, and the findings that come from it.
7. **The findings**, from high to low. High and medium are a `finding` each, with the problem, its effect, the fix and the evidence, always in that order. Low ones are rows of a table.
8. **In what order to fix them**: the step, what it includes, what it closes and its effort.
9. **Deliberate, and it stays**: what looks like a defect, why it is not one and when that changes.
10. **What holds**, with the code of each rule that was met.
11. **What was ruled out**: the first suspicion and what showed it false.
12. **What was reviewed, and what was not**: each part, with its version and how much of it was seen when the source says them.
13. **How it was done**: the request, the measure and the method.

A finding carries its state at the right of its title and its effort under its severity, each one only when the source has it for the findings. Without the state, write the title as an `h3` without its `heading-row`; without the effort, leave its column out of the tables too.

## Blocks only this format has

- `severity` holds a count, what the level means here and its list: `cards` for high and medium, always in four columns, and `index` for low, in two. Each `li` has a `key`, the title and its `page`.
- `finding` has two parts: its `key`, its severity and its effort at the left; at the right a `heading-row` with the title and the state, and a `terms` table whose last cell is `evidence`.
- `evidence` is small fixed-width type for paths, lines and commands: a whole cell, or a `span` that takes its own line in a cell or a paragraph.
- `bad` marks high on both, and `warn` medium.

## Choose the severity by its effect

A source that already rates its findings keeps its levels, and the map says what each one means. For the rest:

- **High**: it stops the decision, or loses data, money or privacy.
- **Medium**: someone notices it in normal use, and the work goes on.
- **Low**: documents, tidiness or a case that has not happened.

## Check before printing

- The count of each level is the same in the map, in the heading of the findings and in their rows, and no code is used twice.
- Every open finding, high or medium, is in a step, and the efforts of the steps add up. A line under the table names the low ones left out.
- Each finding has evidence someone else can open. One without it goes to what was ruled out, or stays out.
- When what was reviewed contradicts the source, the finding says what was seen, and the claim of the source goes to what was ruled out.
- “Fixed” says where it was seen working.

## Leave out

- The value of any password, key or personal datum that was found. Name what it is, where it is, and that it must be changed.
- Who wrote the code.
- The path of the review, step by step.
