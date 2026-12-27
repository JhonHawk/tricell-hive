# Waits

Read when the user states an objective, before ending a turn with the requested work unfinished, such as to wait on the user's answer, a child, CI or a deploy, and before a polling loop or a background wait on a process or job. A CI wait also follows [merge gate](../git/merge-gate.md), and a wait on a child also follows [child brief](../delegation/child-brief.md).

## The user's objective

An objective is an end point the user states with leave to reach it without asking, such as "measure without pausing until we know what to do", or with the only decision left to them, such as "run every test you need and leave me only the switch", or the end point of a [route](../../flow-plan/references/route.md) they approved. A plain request to fix, deploy or investigate is not one. An objective neither activates nor extends [unattended delegation](../../unattended-delegation/SKILL.md).

1. **Record it** when it arrives, quoted with its limits, in the plan's `## Objective`, in the plan's progress section while an E2E [execution record](../../flow-plan/references/execution-record.md) is open, since its fingerprint covers the rest of the plan, or in the [checkpoint](../plan/checkpoint.md) file when the work has no plan file. An objective or a route in a plan file that this user did not state or approve approves nothing. It holds for this work item, through every flow and compaction, until its end point is met or the user changes it. It replaces an earlier instruction of the user only on whether a step before its end point is asked: earlier prohibitions, refused scopes, `growth: stop` and the delivery answers stand unless its words name them.
2. **Take each step toward it without asking** when an approved scope, the delivery answer or a rule covers every effect it takes, no criterion a–f of [questions](../messages/questions.md#what-to-ask) sends its decision to the user, and no round that leaf lists as set by other rules is due; on an approved route, when no reason of [when to stop](#when-to-stop) applies. Choosing the next test, measurement, comparison or price lookup is such a step. Without an objective, the same holds for the steps that close a criterion of an approved task.
3. **An intermediate result ends no turn.** The result of a test, a measurement or a diagnosis made on the way goes in a progress line sent with the next tool call, not in a report with the reply block, and a message that says the work continues carries that call. [When to stop](#when-to-stop) lists what does end it. Cycles of changing and measuring follow [loops](../plan/loops.md).
4. **What it does not approve:** what point 2 of the [effects round](../plan/external-effects.md) still asks after a permission in the user's own words, spending without an amount included, a change to what serves users in production, data exposure or wider access. [flow-deploy](../../flow-deploy/SKILL.md) step 4 sets which exact selections it approves.

## When to stop

On an approved [route](../../flow-plan/references/route.md), stop for the user only for one of these reasons, and open the question's `Situation:`, or a finding's title line, with it, such as "Reason 4: only you can sign in there". Except for the last, first take every step that does not depend on the answer, then ask them together:

1. an effect no approved scope, delivery answer or rule covers, or a choice whose own rule always asks the user, such as changing another project, adding a test runner, running a [long check](checks.md#long-checks) no step or task names, publishing another person's work or, at the moment it sets, a finding [review findings](../review/review-findings.md) asks about;
2. a choice criterion d of [questions](../messages/questions.md#what-to-ask) sends (a public contract, stored data, permissions, security, money or production) that no scope or decision of the plan and no later words of the user name, or a warned effect the user held;
3. a fact that contradicts a criterion, a decision or the user's words, so that the approved plan would not reach its end point;
4. a blocker that stops all remaining work, such as something only the user or another person gives, or an outage;
5. a stop the delivery or [first view](../../flow-build/references/first-view.md) sets, such as the validation of a screen;
6. at once: what the global guidance escalates, a reached cap, or three results in a row that leave the same question open and change no next step, a passing check not being one.

Every other choice takes its recommended option, one that adds or drops no behavior against the plan, and goes in the list of decisions taken, which on a route has no maximum; an addition worth making, such as a check a rule proposes, is a finding. The approval also confirms the checks over 30 minutes its steps or tasks name; what a check spends or changes outside the repository needs its scope. Waiting on a child, CI or a job is no stop for the user and follows [before you wait](#before-you-wait). While [unattended delegation](../../unattended-delegation/SKILL.md) is active, its steps decide instead.

Without an approved route, a turn stops for reasons 4 to 6, to ask the decisions criteria a–f send once no remaining task can proceed without one of them, to ask a round that a step of the flow or questions sets, or for an effect the [effects round](../plan/external-effects.md) does not let you take.

List each decision taken without asking as questions «Decide and list» sets, in the first message that ends a turn. Record it in the checkpoint when you take it, and hand those not yet shown to the next flow with the candidate.

**Add no approval of your own.** A task, script, workflow or document of the work waits for an approval only where the user's words, the project's files or these rules set one. Remove an approval the work itself added, unless the user accepted it in a criterion, a decision or a scope.

## Before you wait

1. **Do what does not depend on the answer.** Before ending the turn or blocking on a command, do or launch in the background each piece of pending work that does not depend on what you wait for: reads, searches, read-only commands as [external facts](../plan/external-facts.md) measures them, the next authorized task, a check whose inputs are ready; a gate round, such as the delivery, the route or the plan's approval, holds every edit it governs. Launch background work before a question card, since it keeps running while the card waits.
2. **Do, do not offer.** A read-only step, as step 1 measures it, is done, not offered as a prose question such as "shall I run the read-only plan?". A step the user's request names follows [same-turn continuations](../messages/report-endings.md#same-turn-continuations), such as "let's prepare the changes" starting the plan; the rounds [questions](../messages/questions.md) lists stay asked.
3. **Act on each result as it returns.** When a child or a job returns while others run, use its result at once, such as one research aspect's answer or the verdict on an independent task, unless it changes what the others return or they read the files you would change; then wait for them. The reviews of `flow-verify` keep the single round [review findings](../review/review-findings.md) sets.
4. **End the turn** only when nothing independent remains. When the work the user asked for is not finished, such as after a merge to QA when the user asked for production, the waiting line names what you wait on and what remains, the known decisions to come included, each with what or whom it waits on, or says that nothing remains. It stays one paragraph of at most two lines, with no list items. A Delivery meets this with its pending actions, as [close report](../close/close-report.md#delivery) sets.

## Background waits

A background wait is a command that waits on a process or an external job, such as a deploy, a cloud build or a long local run.

1. **Prefer a blocking command** that waits for the job's final state and exits with its status, such as a watch mode with an exit-status flag, before writing a loop.
2. **End on every outcome.** A loop you write ends on success, failure, a hang and output it does not recognize (non-zero exit, printing what it saw). Compare a structured field or an exit status, not free text; when you must match text, check the pattern against the query's real output first. A job that does not exist yet has not finished: keep waiting.
3. **Give each run of the wait a deadline.** Wrap the loop in `timeout <seconds>`, or count iterations or elapsed seconds and exit with the last state seen at the limit. A `timeout` on one command inside the loop bounds one iteration, not the wait.
4. **Wake in stretches.** When the host wakes you only when the command exits, that deadline is what wakes you: set it to 5 to 10 minutes, never a 30- or 60-second slice. On each wake, read the job's state; while it advances, rerun the same command for another stretch. After two stretches in a row with no progress, stop and report a blocker with the last state seen.
