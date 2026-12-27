# Prose pruning

Read when the user asks to prune, slim down or measure the agent prose of a project: its instruction files, skills and agent definitions. This mode adds to the procedure of [audit-harness](../SKILL.md), whose rules, outcomes, severity and Ask round stay in force. It is a cleanup audit: read [cleanup audit](../../hive-core/review/cleanup-audit.md) before step 1. Its steps 1–3 are the audit's Scope and Ledger, steps 4–5 its Plan, step 6 its Cutover and step 7 its Report.

Every claim the prose keeps costs each session that loads it. This mode measures which files agents open, moves what a mechanism can enforce out of prose, and stops the prose from growing back.

## Scope

1. **Inventory.** List the targets audit-harness «Scope» sets, with each file's bytes at the pinned baseline commit: the startup set per host and entry point, as [hierarchy](hierarchy.md) computes it, and each skill, reference and agent file.
2. **Measure reads.** For each project root, run `python3 -I <audit-harness-dir>/scripts/guidance_reads.py --root <root> --days 30`, adding `--guidance <folder>` for each guidance folder outside the root's `.agents/skills` and `.claude/skills` ([guidance reads](../scripts/guidance_reads.py)). When its output reports omitted rows, run it again with `--full` and read the file it names. It counts Claude Code and Codex sessions only: name the other hosts in use as not measured. With fewer than 10 sessions in the window, report the counts as too few to judge and list no file as never opened, since a file a rare task needs may not appear in a short window. Startup files and those the host loads without a read are not judged by reads: their cost is their bytes in every session that loads them.

## Ledger

3. **Classify every claim.** A claim is a sentence or list item that tells the agent to do or know something. Write one row per claim as `outcome · file:line · rule ID · evidence`, with the outcomes of audit-harness and the rules of [instruction files](instruction-files.md) and [skills and agents](skills-and-agents.md). The lane threshold is 200 claims in scope, a lane is one skill, one agent or the instruction files of one entry point, and the criterion is this step with those two references, as cleanup audit sets.
   - A claim that a deterministic mechanism already enforces is `delete` (HA-IF-05, HA-IF-13). A claim that one could enforce but none does keeps its outcome, and its row names the mechanism, such as a lint rule or a test; the report proposes [deterministify](../../deterministify/SKILL.md) for them, which only the user starts.
   - A file no session opened is a candidate for `delete` or `demote`, never a verdict: recover its rationale as HA-IF-10 sets before proposing either. A skill started only by its command counts as opened when a session typed that command. A file many sessions opened is classified claim by claim like any other.

## Plan

4. **Ablation, only on request.** Without the user's request, no run happens and the ledger's evidence decides. When the user asks to prove a pruning with runs, ask it in the [effects round](../../hive-core/plan/external-effects.md), since each run spends model quota, naming: the tasks; the arms, the current prose and each pruned variant; at least 2 runs per arm; the ceiling of runs and spend; and, before any run, the rule that decides from the results which arm is kept. Run each arm with the host's CLI in a worktree of its own and check each run's reads with `guidance_reads.py`, since a run that never opened the pruned file says nothing about it. A difference within the spread between runs of the same arm is inconclusive and keeps the current prose.
5. **Ask** as audit-harness «Ask» sets, adding the `budget` outcome: the budget file's path, the files it lists and the CI job whose step runs the check.

## Cutover

6. **Apply** as [apply](apply.md) sets. The `budget` outcome writes the budget file, one `<path> <max bytes>` line for each file the answer accepted, each at its size after the pruning, so raising a budget is a visible line in a pull request. It pastes the source of [prose-budget.sh](../assets/prose-budget.sh) inline into a step of that CI job, adding no script file to the project, with `PROSE_BUDGET` set when the budget file is not `prose-budget.txt` at the root. Run the pasted step once locally from the repository root and see it pass.

## Report

7. Add to the cleanup audit report:
   - each file's bytes and each startup set's bytes, before and after;
   - the claims by outcome, and the files never opened with what was decided for each;
   - the mechanisms proposed for deterministify;
   - the ablation's arms, runs, spend and result, when it ran;
   - the budget file and the CI job that runs it.
