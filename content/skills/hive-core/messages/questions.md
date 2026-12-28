# Questions to the user

Read before you write a decision, finding, blocker or list for the user, before you ask a round, and when a card returns unanswered.

## What to ask

- Ask only a choice that is the user's and changes what happens next: find the facts yourself and reuse decisions given.
- **Decide and list.** An open decision of what or how is taken without asking when none of a–f holds. List it in the next message, headed such as «What I decided», one line each: the decision, the alternative discarded, how to reverse it; five at most, the rest approved in one question, or all on an approved route. A reply accepts each one it does not correct, which authorizes no effect and leaves a business rule `assumption`; say so in one line.
- **Ask** a decision when at least one holds:
  - **a.** It adds or removes behavior, touches another module or splits the work, against the ticket or the request.
  - **b.** The recommended option costs less now and another avoids rework or a migration later.
  - **c.** It sets a business rule or preference that no behavior the ticket, the specs or the user's words name requires.
  - **d.** It is hard to reverse: a public contract, stored data, permissions, security, money or production.
  - **e.** It rests on a fact that only access you lack, a person, production or spend can verify; verify any other fact first.
  - **f.** It contradicts the user, the ticket or the specs.
- On an approved route, [when to stop](../build/background-wait.md#when-to-stop) decides instead of a–f.
- Rounds other rules set stay asked: effects, the [gate questions](questions/gate.md) (a review mechanism the project names is stated instead, as [delivery questions](../git/delivery-ask.md) sets), validation, findings, Figma approval and `proposed` rules, a plan's approach, create-issue and create-prd, an unanswered card, an external project, test infrastructure.
- Ask in one round every decision whose prerequisites are settled. A decision is a prerequisite when one of its answers would change or void another's question or options; the dependent one waits for a later round unless its options hold under every answer. A one-decision round that follows another of the same stage names in `Situation:` the answer it waited on.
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
- A finding asked in a round carries its title line `❓ **H1** - **…**` and option lines, such as fix now, ticket and ignore, without `Situation:` or `➡️`.
- IDs: decisions and blocks of lettered replies `D<n>` ([report endings](report-endings.md)), [gate questions](questions/gate.md) `G<n>`, findings `H<n>`, tasks `T<n>`, criteria `AC<n>`, numbered on through the session and never reused. Cite an option as `D2 B` or `G1 A` and an ID with a short gloss, such as "D2 (autonomous CI)".
- In a list, report or close, each point carries one item and opens with its ID in bold and a dash, `- **D2** — Move the summary to the top`.

## Channel

Apply [waits](../build/background-wait.md) first, including [active deadlines](../build/background-wait.md#background-waits) before a blocking card. Ask a round through the host's question tool or written in the text as «Format» sets, as you choose; it goes in the text when no tool waits for the answer, when the card fails other than by the user's dismissal, and in a headless run, a child or unattended work. The round appears once per turn, in the card or in the text, since a repeated round makes the user read and answer it twice; the exceptions are a card that closed by itself, as [unanswered card](questions/unanswered.md) sets, and an asynchronous card still pending when the turn ends, whose round the last message writes in full.

- A choice asked as a prose question or reply offer, such as "interactive or hold?" or "reply «automatic» and I start", is a failure on every host and in every mode. So is one left only in a file or the host's plan panel: ask it in the conversation, even when the host says not to repeat the plan.
- Through the card, the text before it holds the context line, the report the round needs and the waiting line, never the decisions themselves. Each decision or finding is one question with its ID and `Situation:`. Each option's label opens with its letter and a dash, `A - (★) <two to five words>`, and a single choice marks its first option alone with `(★)`; an option's effect goes in its description, or in its label on a card without descriptions, and the starred one ends with `➡️` and its reason.
- One tool per pending question: never repeat it through an asynchronous and a waiting tool, nor send another card while one waits. A receipt is not an answer. A plain acceptance, such as "ok" or "dale", applies the starred options of the decisions the user was shown; free text still answers, a decision a reply leaves out or one not shown stays open, and a listed one follows «Decide and list».

## A card returns unanswered

Follow the host's required response, then read and follow [unanswered card](questions/unanswered.md).
