# Blast radius

Read before the review of a candidate that is risky, as the global guidance's «Proportionality» defines it, or that changes or deletes a symbol code outside the diff uses, and when the user asks what a change could break. Any other candidate skips it, as the code review checks the callers and contracts the diff affects. The list of dependents comes from a search you run and keep, not from memory; the job beyond it is the breakage a search does not show.

Prose that sounds right proves nothing: find the one or two facts the safety rests on and run code to test them.

1. Read the change: the symbols it adds, changes and deletes, and what behaves differently now, including what the diff does not spell out. For each symbol it changes or deletes, list what depends on it with a search of its name and of its import path, or with the compiler or a code graph when the project has one, and keep the command and its count of matches.
2. Name the one fact the change is safe because of, such as "this call only drops entries that are already dead". If it holds, most risky cases clear at once; spend the effort here.
3. Look where a search stops: the source of each library the change calls, at the pinned version and with any local patch; timing, such as teardown order or async scheduling; data another reader consumes, such as a payload, a column, a wire format, a file another language reads or a feature flag, each such reader joining the list of dependents; code several calls downstream.
4. Rate each risk by likelihood and cost, with a real `file:line`. A dependent that no run on the candidate reaches with the changed symbol in place is one; a test that replaces that symbol with a double is not such a run.
5. Prove the one fact with a script or test that runs the real code and fails loudly when the fact is false. Run it and keep its output.

Hand back what the change does (including the non-obvious part); the fact it is safe because of, with the run's output, or `unproven` when no run could test it; the dependents, with the search command and its count, naming each that no such run reached and counting the rest by the run that reached them; each risk with how it breaks, `file:line`, likelihood, cost and how to check it; what was cleared and why; and the cheapest check before merge, with its script written. A risk that needs a change joins the review's findings; a fix inside the candidate's scope follows [defect fix](../build/defect-fix.md). Edit the hand-back with [unslop](../../unslop/SKILL.md).
