# Questions to the user

Read before you write a decision, finding, blocker or list for the user, before you ask a round, and when a card returns unanswered.

## What to ask

- Verify facts by authorized reads first. Anticipate dependencies, compatibility and human steps. Reuse applicable answers. Proceed with steps they cover. A later change reopens only the affected [scope](../plan/scope-changes.md).
- **Equivalent methods.** Choose among reversible methods within scope, project standards and permissions when they have the same effect on users, cost, compatibility and risk. Do this without ratification or an itemized list, regardless of count.
- **Decide and list.** Report assumptions the user needs to check or undo, including assumed business rules, under «What I decided». Give each choice, alternative and reversal. These notices need no ratification and grant no authority. An assumed rule stays an `assumption` until decided.
- **Ask** about an unresolved choice that changes the next step when any applies:
  - **a.** It changes the expected result, scope, module or division of work beyond what was agreed.
  - **b.** Lower cost now trades off against later rework or migration.
  - **c.** It sets a business rule or preference the agreed behavior does not require.
  - **d.** It changes risk, compatibility, a public contract, stored data, permissions, security, money, production or what can be reversed.
  - **e.** Only missing access, a person, production or spending can establish a necessary fact.
  - **f.** It contradicts the user, ticket or specs.
- For the timing of a stop on an approved route see [when to stop](../build/background-wait.md#when-to-stop).
- Keep other required rounds: effects, [gates](questions/gate.md) per [delivery questions](../git/delivery-ask.md), validation, [blocking decisions](../review/review-findings.md#blocking-findings), Figma approval and `proposed` rules, create-issue and create-prd, an unanswered card, external projects and test infrastructure.
- Ask all decisions whose prerequisites are settled in one round. Defer a dependent choice if an earlier answer or a pending check could change or void it. A single question following another round at the same stage names the answer it needed in `Situation:`.
- Ask [open questions](../../hive-mode/SKILL.md#clarify-requirements) about what the user wants in text, one per message. Say why and offer to start without the answer. Omit IDs, options and the "ok" line.

## Format

A round in the text, a blank line between its lines, labels in the session language:

```
**<Stage> · <ticket> · <progress>**

<the report the round needs>

❓ **D<n>** - **<the question?>**

Situation: <what happened or you found, what you verified, what to check>

A - (★) **<two to five words>**: <what the user gets, and its cost in time, money, risk or what stops working>

B - **<two to five words>**: <…>

➡️ A: <a consequence for the user>

---

❓ **D<n+1>** - …

<what you wait for · what remains, as waits sets>
```

- The context line opens every message that asks a decision or a validation, delivers a result or a blocker, or closes work; the waiting line ends it.
- `Situation:` uses the user's words and explains each ID or name it uses. The `➡️` line gives its reason as [reasons and blockers](reasons-and-blockers.md) sets, plus what stays uncertain for a choice of scope, a contract, stored data, cost or one hard to reverse.
- A finding asked in a round carries its title line `❓ **H1** - **…**` and option lines, for the unresolved decision, without `Situation:` or `➡️`.
- IDs: decisions and blocks of lettered replies `D<n>` ([report endings](report-endings.md)), [gate questions](questions/gate.md) `G<n>`, findings `H<n>`, tasks `T<n>`, criteria `AC<n>`, numbered on through the session and never reused. Cite an option as `D2 B` or `G1 A` and an ID with a short gloss, such as "D2 (autonomous CI)".
- In a list, report or close, each point carries one item and opens with its ID in bold and a dash, `- **D2** — Move the summary to the top`.

## Channel

Apply [waits](../build/background-wait.md) first, including [active deadlines](../build/background-wait.md#background-waits) before a blocking card. Ask a round through the host's question tool or written in the text as «Format» sets, as you choose; it goes in the text when no tool waits for the answer, when the card fails other than by the user's dismissal, and in a headless run, a child or unattended work. The round appears once per turn, in the card or in the text, since a repeated round makes the user read and answer it twice; the exceptions are a card that closed by itself, as [unanswered card](questions/unanswered.md) sets, and an asynchronous card still pending when the turn ends, whose round the last message writes in full.

- A choice asked as a prose question or reply offer, such as "interactive or hold?" or "reply «automatic» and I start", is a failure on every host and in every mode. So is one left only in a file or the host's plan panel: ask it in the conversation, even when the host says not to repeat the plan.
- Through the card, the text before it holds the context line, the report the round needs and the waiting line, never the decisions themselves. Each decision or finding is one question with its ID and `Situation:`. Each option's label opens with its letter and a dash, `A - (★) <two to five words>`, and a single choice marks its first option alone with `(★)`; an option's effect goes in its description, or in its label on a card without descriptions, and the starred one ends with `➡️` and its reason.
- One tool per pending question. Never send another card while one waits or repeat it through a second tool. A receipt is not an answer. An unqualified acceptance of the whole round, such as "ok", selects its shown starred options. Apply a partial or free-text reply only to the choices it clearly answers. Leave ambiguous, omitted and unseen choices open. One letter alone cannot identify which of several questions sharing that option it answers.

## A card returns unanswered

Follow the host's required response, then read and follow [unanswered card](questions/unanswered.md).
