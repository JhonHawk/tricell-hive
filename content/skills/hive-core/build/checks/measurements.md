# Measurement series

Read for a criterion that requires repeated independent runs, with or without a plan. Ordinary checks still use [check reuse](../checks.md#check-reuse). A single measurement requires its actual run, not a series.

## What counts

Before the first run, fix the count the criterion calls for, its unit, metric, statistic, workload, method, threshold and target. Keep the same series ID for that criterion and work. Use separate targets for each environment and for an unchanged baseline. Check [effects](../../plan/external-effects.md) and [limits](../checks.md#long-checks) before launching each permitted run. A short series does not authorize another run.

Count distinct, successful executions in sequence on the same inputs. A failed or interrupted execution breaks the streak. A replay or cache hit earns no credit, even for a run ID returned with a failed or discarded attempt. Check the actual producer, including any cache inside it. Neither a successful exit nor a fresh process alone shows it did the work.

## Local evidence

In the same Git working directory, use [measurements.py](../../scripts/checks/measurements.py) with a trusted measurement command that runs once and reports its own sample. Run one attempt at a time. Supply the command as arguments after `--` on both calls.

```sh
python3 -I <hive-core-dir>/scripts/checks/measurements.py run --series <id> --target <id> --required <count> --unit <unit> --input <file> --attempt <id> -- <command> [args…]
python3 -I <hive-core-dir>/scripts/checks/measurements.py status --series <id> --target <id> --required <count> --unit <unit> --input <file> -- <command> [args…]
```

- Use a new attempt ID for a new execution. Keep the ID with the receipt before starting. On interruption reconcile that attempt before deciding on another. Reusing its ID cannot run the command again.
- The command emits only one JSON object, at most 4096 bytes across both streams, for example `{"run":"sample-17","fresh":true,"value":24.3}`. Use a stable producer run ID, a boolean that says whether this is new work, and a finite number in the chosen unit. A failed check exits nonzero. Disable unreported caches. Keep secrets out of arguments and output.
- The script checks the [Git and environment fingerprint](run-check.md), working files (raw bytes, identity, permissions and change times), command and executable before and after execution. Git links cover the link text. Declare material targets separately. Keep inputs stable for the full attempt. Repeat `--input` for material files outside that coverage, including ignored workloads, fixtures, tools and dependency manifests that identify the installed versions. Use real paths to regular files. A lockfile alone cannot prove what is installed.
- For external inputs, repeat `--revision <id>` with verified current service, dataset or dependency versions. Recheck them at the source on each call. The producer must confirm they held throughout the run and include the same ordered IDs in `"revisions":["v7","v2"]`. Without those inputs, use `--self-contained` only if Git, the environment and the executable cover everything. Use short nonsecret identifiers.
- The private `series-<record>.json` under the Git common directory's `hive/checks/` holds hashes and numeric samples. Use the returned record and state IDs in the work's evidence. A busy series or command (75) belongs to another operation. A failure, changed inputs or unverifiable result returns nonzero. A zero exit from `run` can still mean pending, cached or duplicate.

## Final check

After fixes and immediately before delivery, including `hold`, use `status` on the final candidate with the same arguments and current inputs. It checks the series without launching the command. Only exit 0 with `complete` supplies the last required consecutive samples. The median and range describe those samples. Apply the agreed statistic and threshold separately. Report the run count, target, candidate, spread and [limits](../../principles/explain-the-number.md).

For measurements this command cannot collect, use equivalent producer receipts. Verify the distinct run IDs, order, outcomes, fresh execution and same inputs against the source, including failures between successes, and recheck them at the same points. A summary alone is insufficient. If evidence is incomplete, the inputs changed or freshness is uncertain, report the criterion pending with the valid count and missing evidence. Omit an acceptance statistic until the series is complete.
