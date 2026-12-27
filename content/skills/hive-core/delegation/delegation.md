# Delegation

Read before deciding whether a child does a piece of work. Before briefing a child or waiting for one, read [child brief](child-brief.md); for a reviewer's brief, [reviewer brief](reviewer-brief.md). What a child may do is the delegation rule of the global guidance's «Scope and authorization».

## When a child does the work

Keep explicit assignments and the procedure of each special mode. Otherwise apply the first reason below that fits. With none, keep the work in the main thread.

1. **Independence: every review.** Every review or verification Hive launches, by a `hive-review-*` or `hive-verify-*` role, always runs in a child, never in the main thread, because the context that produced the work biases its review. The cost of that child does not decide. A code review by the host's native command, when the user chose it in the delivery round, runs as that command runs. The checks the main thread runs for each task are not a review.
2. **Specialty or separable work.** Give a child a defined result to return when it needs a specialist, can advance independently alongside other work or can condense a large collection into evidence the main thread can check. Weigh the text later calls would carry against the cost of briefing the child and checking its work. Read or file counts alone do not decide. Keep uniform edits together when splitting them only adds handoffs. Delegate writing only with a settled interface. Drawing the frames of [create-design](../../create-design/SKILL.md) stays in the main thread; their review goes to a child under reason 1.

## When children run at the same time

- Children that run side by side are all launched before the main thread waits on any of them. When the host's launch call returns only once its child finishes, put all the launches in one response with no other tool call between them: launching one per response makes them run one after another. While they run, work as [waits](../build/background-wait.md) sets.
- Read-only children run side by side: reviews, research aspects, and the collections or sweeps a flow sends to parallel children. A child whose only write is its own output file in the host's temporary location, which no other child writes, such as an audit lane's ledger, runs side by side as a read-only one does.
- Run a writing child alongside another writer only when all of these hold. Otherwise run the tasks in sequence:
  - the contract they share is written as a typed artifact, such as types, a schema or an API definition, and does not change while they run;
  - the writers, including the main thread, touch disjoint files;
  - the main thread does not need either result to continue;
  - an integration check across the seam, such as a contract test or a walk of the flow that crosses it, runs after both finish.
