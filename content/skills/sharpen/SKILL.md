---
name: sharpen
description: "Make one task deeper instead of bigger before it is sent: say what a top practitioner of its field would do that the request leaves out, the raw sources they would start from, the methods and tools they would use and what evidence beyond the agent and the user would show the result right, then rewrite the request to ask for that. Use only when the user types this skill's command or names it; never on your own initiative. Not for doing or planning the task, nor for adding tasks to it."
disable-model-invocation: true
---

# Sharpen

A request that grows by "also do this" collects gaps, and each addition takes context from the work. One that goes deeper on a single task names what a practitioner would check before calling it done. This skill rewrites one task the way a top practitioner of its field would ask for it, then stops: the user sends the rewrite, edits it or discards it.

## Start

Run only when the user typed this skill's command or asked by name for it to run. A message that only mentions it, such as a question about what it does, is not a start: answer it and run nothing, since a host that cannot hide this skill may still offer it. Choosing the reply of this skill's own reply block that sharpens the rewrite again is a start too.

The command is a complete request, as [hive-mode](../hive-mode/SKILL.md) step 0 sets: it changes no file, takes no effect and starts none of the task's work, so it runs with no plan, no delivery round and no review question. When the arguments hold no task, ask for it in one line and stop.

## Steps

1. **What a top practitioner adds.** Name the field the task belongs to and what someone at the top of that field would do here that the request does not ask for, such as deciding which inputs and outputs prove a screen fixed instead of "fix the screen", or which operation must drop from X to Y seconds on a real measurement instead of "make it faster". Stay on the one task: go deeper on what was asked, and add no task beside it.
2. **The rawest material.** Name the primary sources that practitioner would read first, rather than a summary or report built on them, such as the data itself, logs, the source code, the specification or recordings of real use. When the task concerns the current project, find them with one bounded lookup, as the global guidance's «Proportionality» defines it, name each by its path, and read no further.
3. **Methods and tools.** List the techniques and instruments that practitioner would apply, each by its name, such as a profiler, a property-based test or a usability walk, and what each would decide.
4. **Evidence beyond the agent and the user.** Name what would show the result right without resting on the agent's or the user's word, in the form [flow-plan](../flow-plan/SKILL.md#acceptance-criteria) «Acceptance criteria» sets for a criterion. That section's check of the current base, its baseline check and its `Closes:` line do not apply here: they belong to the flow that later receives the rewrite, since this skill reads no further than step 2 and runs no check.
5. **Rewrite.** Write the request again, in the session language, asking for what steps 1 to 4 found. The rewrite asks the agent to settle each choice an experiment can decide with a trial, run with the user's approval as [flow-plan](../flow-plan/SKILL.md#verification-lines) «Verification lines» sets, and to recommend an option from what the trial showed. It leaves to the user, as open questions, the product and preference choices a trial cannot answer.

## Reply

Give steps 1 to 4 as short sections, then the rewrite in one fenced block the user can copy. End with [the reply block](../hive-core/messages/report-endings.md#the-reply-block): the recommended reply sends the rewrite as the user's request, which then enters [hive-mode](../hive-mode/SKILL.md) as a new request; another sharpens the rewrite again.
