# Requirement documents

Read before printing a requirement document in PRD format. Its text comes whole from the Markdown that [create-prd](../../../create-prd/SKILL.md) writes: a document that lives in another tool is exported to Markdown first, and a correction goes to the document, never to the print.

The owner reads it to decide what is still open. Design, architecture, development and testing read it to find their rules, so the print groups them by theme and keeps their codes.

```
python3 -I <skill-dir>/scripts/print_prd.py <prd.md> [--links <links.json>] [--brand <brand>] [--forbid <term>]
```

It writes two PDFs beside the Markdown and no rule stays out of them:

- `<name>.pdf`: a cover with what is left to decide, what changed since the previous version, contents, problem, goals, non-goals, stories and terms, the crossing between areas, the rules by theme, the acceptance criteria, the rules without a test and the open questions.
- `<name>-annexes.pdf`: with `--links`, the codes of the rules that wait for each area; the cancelled rules, where each rule comes from, the version history and any section the format does not name, such as a technical review.

Its exit codes are those of step 4 of [create-report](../../SKILL.md#printed-documents). The brand and what stops the print are those of [printed documents](../print-documents.md), except for what only the document's owner can correct: a long paragraph, a placeholder or a character the typefaces lack is reported and does not stop it.

## What it reads in the document

The sections and the entry of a rule are those of [PRD format](../../../create-prd/references/prd-format.md). The print also takes what follows; write it so when you write the document:

- Only an entry of the requirements section is a rule. One that stands in another section prints as text of the annexes, and the program names it.
- The first sentence of the problem goes on the cover, under the title: it must stand on its own.
- A list under a line that says only `Terms`, before the first section, prints as the terms.
- A goal, a story, a criterion or a question may open with a code of its own, such as `**G1.**`, `**S1.**`, `**C1.**` or `**Q1.**`.
- A story ends with `Rules: R1, R4.` and a criterion with its codes in parentheses, `(R5)`. A question says `Answers: Ana.` and `Holds back: R13, R14.`, and the cover lists it once with both.
- Nobody can follow a link on paper, so its address, or the path of its file, prints after its text: a sentence must read well without it.

## Themes

The themes live in `<prd>.themes.json`, beside the Markdown. Without that file, the rules print in the order of the document.

```json
{"themes": [{"name": "At the door", "sections": [{"name": "Check-in", "rules": "R11-R13, R20"}]}]}
```

The first time, read every rule and propose the themes to the owner, or to the user when the owner is not in the session: one per task of the people who use the product, never one per version or per area that builds it, with sections of 3 to 15 rules named as the owner would name them. Ask in one round whether the grouping stands, then write the file. When a version adds rules, put each one in its section. The program prints the rules that no section names in a last chapter and names them, and stops when a code is repeated or does not exist.

## Crossing between areas

With `--links`, a page says by theme how many rules are still to decide, without an approved screen, without a comparison with the code, without a ticket and without a test, and what each area receives and hands over. The first annex gives the codes behind each of those counts, by area and theme, so each area works from its own list.

```json
{
  "tickets": {"source": "Tracker", "read": "2026-10-02", "items": [
    {"id": "ABC-41", "done": true, "covers": "Covers: R1-R4"},
    {"id": "ABC-58", "done": false, "theme": "Notices and reports"}]},
  "designs": {"source": "Design file", "read": "2026-10-02", "items": [
    {"id": "Tablet", "approved": false, "rules": "R10, R11"}]}
}
```

Build it by reading, never from memory:

1. List the tickets of the project, closed ones included, and copy each `Covers:` line as it is written. A ticket of this product without that line takes the `theme` its title belongs to: the rules of that theme that no ticket cites print as “n/d”, because one of those tickets may hold them. Leave out a ticket that builds no rule, such as the setup of the repository.
2. List the frames of the design file and the rules each one shows, with `approved` only when the owner approved that frame. Leave out a frame that shows no rule, and name it when you hand the document over: a rule may be missing.
3. Write in `read` the day of the reading. The page prints it, since both go stale.

Leave out the section of a source you could not read: its column prints “n/d”. Never estimate a count. Keep the file in the temporary folder, unless the user asks for it.

## When to print

Each time the document goes to its owner, and at each freeze, whose copy takes its own copy of the themes. Add the crossing when someone will plan, design or test from it. Look at the cover, the contents, the crossing and two pages of each theme before handing it over, with what the program listed for the owner to correct and a message that names the decisions waiting for each person.
