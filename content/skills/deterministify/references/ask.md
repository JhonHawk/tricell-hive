# The one round

Step 4 of [`deterministify`](../SKILL.md). Ask it as one round, through the host's question tool or in the text, as [questions](../../hive-core/messages/questions.md) sets. Use plain words in place of the terms of this skill.

Before the questions, the report the round needs, in this order:

1. One line per kind of finding: how many it has.
2. What you already enforced without asking, as a plain list with no numbers, one line each, headed «What I decided» as [questions](../../hive-core/messages/questions.md) «Decide and list» sets: the alternative discarded is the old way, and reverting its commit undoes it. Say once that each line is one commit. For a clear job: `<old way> → <current way> (<n> files keep the old way)`. Past five lines, group the rest by area with their counts: they are already committed, so they inform and ask nothing, and the user undoes one by naming it.
3. The key part of each card's variants, as the next section shows, numbered like its question.
4. The jobs with no clear winner, by name.

Then each **card** is one decision of the round, with its options and the recommended one first: everything that leaves doubt, written or mined, with no limit. Dependencies and contradictions go first, then the mined jobs, strongest evidence first. A plain acceptance applies every recommended option, as [questions](../../hive-core/messages/questions.md) «Channel» sets.

## Cards

The user reads a card in ten seconds. Show only the key part of each variant: one to three lines of real code from the repository, with its arguments shortened until the difference stands out. Never show a secret value: put a fictitious value of the same shape in its place.

```markdown
### 1 · <the job, in plain words> (<where it applies>)

- **Use**: `<key part of the proposed variant>`
- **Stop using**: `<key part of the old variant>`

- **Why**: <the one strongest reason, in one sentence>
- **Existing code**: <n> files use the old way. They stay as they are: the rule skips them.
```

A conflict, between the variants of a job or between two written statements, still gets a recommended option, so a plain acceptance settles every card. Its title says it is a conflict, and it shows **Suggested** and one **Alternative** for each other option, each with what supports it in one line. Suggest the option that intent supports, then the one that direction supports. Between two written statements, suggest the one the existing code follows.

A dependency card shows **Install**, **Covers** (the conventions that need it), **Why** (the documentation you checked) and the result of the package check of step 3.
