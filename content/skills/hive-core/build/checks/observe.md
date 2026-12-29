# Bounded observation

Use [observe.py](../../scripts/checks/observe.py) when the host lacks a verified deadline for returning control. It needs a foreground channel that returns on command exit. Confirm that channel first. A host that backgrounds the observer too and emits no wake cannot be fixed by a timer in a script. Report that limit before relying on it.

## Bind the attempts

Use one private group per coordinator on the same machine, up to 16 attempts. Use short, nonsecret IDs (ASCII letters or digits first, then those, dot, underscore or dash, up to 48 characters). From the installed core's `scripts/checks/` use absolute script paths. Keep the returned group path, owner and attempt bindings with the status source and last signal in the [checkpoint](../../plan/checkpoint.md).

```sh
python3 -I <dir>/observe.py init OWNER
python3 -I <dir>/run_check.py --observe GROUP OWNER JOB TARGET ATTEMPT [options] -- COMMAND [args…]
python3 -I <dir>/observe.py status GROUP OWNER
python3 -I <dir>/observe.py wait GROUP OWNER [--seen ATTEMPT …] [--defer ATTEMPT …] [--until UNIX_SECONDS]
```

Start the [check](run-check.md) once in a separate execution channel. Its optional flag reserves the attempt before work and records the check's exit code, including a reused result. Read the producer output for cache hits, signals and caps. A lock conflict records `busy` without a command result. Follow the existing check. A command that ran and returned 75 records `failure` with that code. Expiring or interrupting the foreground `wait` leaves the producer alone. A signal sent to the producer itself can stop the work.

For work outside this runner, register its verified identity when the attempt starts with `add GROUP OWNER JOB TARGET ATTEMPT`. Only a trusted reader of that attempt's status may record `finish GROUP OWNER JOB TARGET ATTEMPT success|failure|cancelled`. These are subcommands of `observe.py`. They run no remote commands. An external attempt requires an independent completion signal or reporter to wake early. For a provider's blocking watch, observe that read-only command separately with `--fresh` and confirm the underlying job at the provider even when the command fails. Keep any earlier deadline when attaching to an existing run. Do not give it a fresh window.

## Read and resume

Check `status` for all expected attempts before waiting and after an interruption. A missing registration is pending or unknown. Reconcile it at the original source. A lost group or result gives no permission to launch another job. The private temporary group does not replace the source or the receipt.

- `wait` returns JSON for every unseen attempt. Check **each** row even on exit 0. The event identifies one reason to wake. Exit 0 means a success, 1 a failure or cancellation, 2 a missing or unknown result, a busy runner or an early limit. Pass `--seen` only for completed or busy attempts already handled. For an acknowledged `report` or lost producer, use `--defer` to keep watching the others. It leaves the attempt open and yields to a later terminal result. A `status` exit of 0 means the read worked.
- Each window ends in five minutes. `deadline` is Unix time in nanoseconds. The earlier of elapsed and wall time wins. For an earlier limit, including one outside this group, record its absolute Unix timestamp in whole seconds in the checkpoint, rounding down. Pass it unchanged with `--until` on every wait, including after interruption or sibling completion. The group remembers the shortest wait observed for each cutoff, even after the first attempt ends or a clock changes. A group accepts up to 64 distinct cutoffs. An early return leaves the window intact.
- Check for a concurrent finish first. For either source, on verified advance alone record `progress GROUP OWNER JOB TARGET ATTEMPT COUNT` with the increasing milestone number. Reread the state. Until you supply this evidence an open job shows no advance.
- At expiry, apply [background waits](../background-wait.md#background-waits) to `progress` (3), `diagnose` (4) and `report` (5). After confirming advance or making the first inconclusive diagnosis, `renew GROUP OWNER JOB TARGET ATTEMPT WINDOW` accepts only that expired window number. A second stall blocks renewal. A repeated read, duplicate request or sibling finishing cannot extend the deadline.
