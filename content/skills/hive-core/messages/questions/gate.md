# Gate questions

Read before asking the delivery mode, the code review, the security review, the validation stop or a scope permission.

The delivery mode, the code review, the security review and the validation stop repeat in every work item, so they take these templates, with a `G<n>` ID, numbered as [questions](../questions.md#format) sets, and the header in the session language. The recommended option goes first, as `A` with the `(★)`, and the others follow in the order shown here, since the user reads the first option as the recommendation; each template shows one possible recommendation. [Delivery questions](../../git/delivery-ask.md) sets when the first three are asked, which options appear and which one is recommended. `direct-base` is not offered, since a repository's `## Hive` key sets it, so the Delivery mode card stays within four options; [flow-verify](../../../flow-verify/SKILL.md) step 2 sets when validation is asked. In a card each becomes one question as [questions](../questions.md#channel) sets, such as `question: <Stage> · <ticket> · ❓ G1 · Delivery mode - How is this change delivered? Situation: <…>`.

```
❓ **G<n> · Delivery mode** - **How is this change delivered?**

Situation: <what the change touches and whether it changes a screen, interface text or the steps of a flow, or the project requires human validation>

A - (★) **interactive**: I stop before the push for you to validate work that changes a screen, interface text or a flow, or that the project requires you to validate; other work is not stopped. Then push, pull request and merge.

B - **automatic**: review, push, pull request and merge without stopping.

C - **ready**: review, push, a pull request with its CI and reviews answered, left open for you to merge.

D - **hold**: no commit and no publication; the verified working tree is the result.

➡️ <letter>: <the reason>
```

```
❓ **G<n> · Review** - **Which mechanism runs this change's code review?**

Situation: <what the change touches; how many reviews the [code review depth](../../build/verification-floor.md#code-review-depth) gives it, none included; a review the repository already runs on every pull request, by name>

A - (★) **Native: <host> <command>**: <host>'s own review of the diff.

B - **Agent: hive-review-code**: an independent child reviews the diff against the request and the criteria.

➡️ <letter>: <the reason, and whether the project's preferred one runs here>
```

```
❓ **G<n> · Security review** - **Does hive-review-security also run on this candidate?**

Situation: <the security boundary the change touches>

A - (★) **Yes**: a child reviews that boundary before your validation or the push.

B - **No**: only the code review runs.

➡️ A: <what the boundary exposes>
```

For an operation use this security question instead:

```
❓ **G<n> · Security review** - **Should hive-review-security review this operation?**

Situation: <the proposed action and the security boundary it touches>

A - (★) **Yes**: a child reviews the action, target and permissions before the operation.

B - **No**: skip this review. Independent verification of risky tasks still runs.

➡️ A: <what the boundary exposes>
```

```
❓ **G<n> · Validation** - **Do you approve the result?**

Situation: <what to try, the reviews still running, and that approval is subject to their findings>

A - (★) **Approve**: <what the delivery does next>.

B - **Request corrections**: tell me what to change; I fix it and ask again.

➡️ A: <what the walk and the checks showed>
```

[Effects round](../../plan/external-effects.md) sets when a scope permission is asked, one per scope, and what its rows hold. Its table goes in the message text, before the card when a card carries the question; a scope with no warned case has no `Warning` row. In Spanish its header is `Permiso de ámbito`.

```
❓ **G<n> · Scope permission** - **Do you approve this work's effects on <target>?**

Situation: <the target, whether it is a production one, and the tasks that act on it>

| Scope | <target> |
| --- | --- |
| Includes | <each kind of action the tasks take on it; a warned case counts only in its own row> |
| ⚠️ Warning | <one row per warned case: the effect, its exact target, and what is lost or who is interrupted> |
| Ceiling | <amount, or 0> |
| Revert | <how each change is reverted, with the action that recovers a production deployment> |

A - (★) **Approve and extend**: I take what the table names without asking again. An effect it does not name also proceeds, listed in the report, when it acts on <target>, can be reverted, exposes no data, widens no access, stays within the ceiling and is no warned case; <on a non-production target: so do interruptions I end myself, test accounts or records I create, and the settings your promotion procedure turns on and off;> any other stops and asks.

B - **Approve, stop on growth**: I take what the table names; every effect it does not name stops and asks.

C - **Refuse**: no effect on <target>; the tasks that need one are revised or skipped.

D - **Approve, hold each ⚠️**: <only with a `Warning` row> as A, and before each warned effect I stop with everything ready and ask for it alone.

➡️ <letter>: <the reason, and what a warned effect costs if it goes wrong>
```
