# Audit the time to a green CI check

Start with the first valid ordinary run of the event the user wants to speed up. Record the run link, event, commit, attempt, runner, cache state and representative change. Identify the check the merge or deployment waits for. Measure from workflow creation until that check finishes on the first attempt. Record retries separately, from their own start. Compare pull requests with pull requests and pushes with pushes that select comparable work.

## Find what holds up the check

Follow dependencies back from the required check. Use job and step timestamps to separate queueing, runner startup, checkout and coordination from suite execution. Parallel jobs overlap. Record elapsed time for the suite, its job and the event up to the required check. If a measured fixed cost alone exceeds the user's target, investigate that limit first.

When tests hold up the check, profile the responsible suite. When runner startup, workflow dependencies or a deployment requirement accounts for the wait, route the finding to the infra-ci playbook in [hive-mode](../../hive-mode/SKILL.md#pick-the-playbook). If the available timings cannot distinguish the two, report the missing measurement. Research uses existing evidence. Experiments and changes follow the authorization for the selected flow.

## Test the intervention

Use the [performance playbook](../../hive-mode/playbooks/perf.md) for experiments that preserve what CI verifies. Start with the first valid full local run as the local baseline. Alternate baseline and candidate on the same runner or equivalent local container, with the same CPU limits, tools, workload and cache conditions. Record cold and warm runs separately. Compare the difference with variation between repeats. Use ordinary delivery runs to observe the effect on the required CI check. A local reduction or one hosted run is evidence only for the workload and conditions measured.

- **Fixtures.** Time setup, execution and cleanup. Reduce expensive preparation to the smallest fixture that still establishes the behavior. For revocation, demonstrate that the account held the permission before it lost access. Preserve isolation between tests and cleanup on failure when changing fixture lifetime. A fixture improvement can finish with every original case retained. If the intervention removes or consolidates tests, use the [pruning procedure](../SKILL.md#scope) for the affected area.
- **Incremental selection.** Check support in the project's installed runner. Exercise an empty cache, then edit a dependency and observe which dependent tests run. Finish local iteration with the package's ordinary full suite. A shorter local edit cycle establishes a local gain.
- **Partitioning.** Compare uncached results against the unsplit suite on the same revision, by suite, full test and subtest name, and outcome. Account for each original case exactly once across the groups. In a controlled check, make each group fail in turn and verify that the job waits for all groups and reports failure.
- **Skipping a check.** A filter that omits a check changes CI behavior and follows the infra-ci playbook. Before proposing a path or event filter, trace consumers of the check by event and commit, including a deployment that requires a successful push check for the exact SHA. Check a change containing only excluded paths and a mixed change that includes code or workflow configuration. Record which checks still run and what happens to each consumer.

## Report and retain the result

Report the suite, job and time to the required check separately, with before and after values and the number of observations at each level. Identify the gain the controlled comparison supports and any layer still unmeasured. When the project adopts a convention, record when it applies, how to detect a regression and the measurement that supports it in the project's existing guide, with a pointer from its agent instructions. A research-only audit proposes that entry for the project's decision.
