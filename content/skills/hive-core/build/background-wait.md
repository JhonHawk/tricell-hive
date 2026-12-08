# Waits

Read before ending a turn to wait on the user's answer, a child, CI or a deploy, and before a polling loop or a background wait on a process or job. A CI wait also follows [merge gate](../git/merge-gate.md), and a wait on a child also follows [child brief](../delegation/child-brief.md).

## Before you wait

1. **Do what does not depend on the answer.** Before ending the turn or blocking on a command, do or launch in the background each piece of pending work that does not depend on what you wait for: reads, searches, read-only commands as [external facts](../plan/external-facts.md) measures them, the next authorized task, a check whose inputs are ready; a gate round, such as the delivery, the route or the plan's approval, holds every edit it governs. Launch background work before a question card, since it keeps running while the card waits. In two sessions of 2026-12-08 the agent stopped with such work pending for about 43 minutes each.
2. **Do, do not offer.** A read-only step, as step 1 measures it, is done, not offered as a prose question such as "shall I run the read-only plan?". A step the user's request names follows [same-turn continuations](../messages/report-endings.md#same-turn-continuations), such as "let's prepare the changes" starting the plan; the rounds [questions](../messages/questions.md) lists stay asked.
3. **Act on each result as it returns.** When a child or a job returns while others run, use its result at once, such as one research aspect's answer or the verdict on an independent task, unless it changes what the others return or they read the files you would change; then wait for them. The reviews of `flow-verify` keep the single round [review findings](../review/review-findings.md) sets.
4. **End the turn** only when nothing independent remains. When the work the user asked for is not finished, such as after a merge to QA when the user asked for production, the waiting line names what you wait on and what remains, the known decisions to come included, each with what or whom it waits on, or says that nothing remains. It stays one paragraph of at most two lines, with no list items. A Delivery meets this with its pending actions, as [close report](../close/close-report.md#delivery) sets.

## Background waits

A background wait is a command that waits on a process or an external job, such as a deploy, a cloud build or a long local run.

1. **Prefer a blocking command** that waits for the job's final state and exits with its status, such as a watch mode with an exit-status flag, before writing a loop.
2. **End on every outcome.** A loop you write ends on success, failure, a hang and output it does not recognize (non-zero exit, printing what it saw). Compare a structured field or an exit status, not free text; when you must match text, check the pattern against the query's real output first. A job that does not exist yet has not finished: keep waiting.
3. **Give each run of the wait a deadline.** Wrap the loop in `timeout <seconds>`, or count iterations or elapsed seconds and exit with the last state seen at the limit. A `timeout` on one command inside the loop bounds one iteration, not the wait.
4. **Wake in stretches.** When the host wakes you only when the command exits, that deadline is what wakes you: set it to 5 to 10 minutes, never a 30- or 60-second slice. On each wake, read the job's state; while it advances, rerun the same command for another stretch. After two stretches in a row with no progress, stop and report a blocker with the last state seen.
