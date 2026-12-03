# Time worked on a ticket

Read from [trackers](../trackers.md) when [ticket state](../ticket-state.md) says to write or update a ticket's time. Only a tracker with native time tracking gets it, such as Jira; Linear and GitHub Issues get nothing about time.

## Measure

1. **Window.** Each ticket's time runs from the first message of the session that works it, research and plan included, to its delivery point or the end of an uninterrupted work interval. Tickets worked together each get the whole window; a ticket started after another in the same session starts at its own first message.
2. **This session.** Run `hive time --since <that message's time>`, which prints `active_seconds`, `user_wait_seconds`, `ci_wait_seconds` and `converted_seconds`. With `"result":"partial"` at the delivery point and no marks, write nothing and report it.
3. **No transcript.** Run `hive time` once when work on a ticket starts; when it prints anything but `"result":"ok"`, keep marks for this session with [work_time.py](../../scripts/trackers/work_time.py) (`python3 -I`; `--help`) in a file named after the work in the host's temporary location: `start` at the first message on the ticket, `wait` before each message that waits for the user, `resume` at the reply, `ci-start` and `ci-end` around a remote CI or deployment wait; `sum <file>` prints the same fields.
4. **Earlier sessions.** The work state in persistent memory lists, for each session that worked the ticket, its host, session ID and the time of its first message on the ticket, or the result of `sum` for a session that kept marks; the plan-ready write adds the planning session, and a pause or a close adds its own. For intervals without a recorded total, measure each listed ID with `hive time --host <host> --session <id> --since <time>` and add every `converted_seconds`.

User waits are the only time subtracted; builds, tests, remote CI and children count. The factor is 2.0 for the agent's work and 1 for remote CI waits (`hive time` recognizes `gh pr checks --watch` and `gh run watch`; marks recognize each `ci-start` and `ci-end` pair); `--factor` changes it only after a recalibration the user approved, never above 3.

## Write

1. Read the worklogs your account already has on the ticket, as its tracker's reference sets.
2. At the delivery point, add one worklog with the total `converted_seconds` and nothing else: no comment, no description. Freeze the measured total and interval boundaries in the delivery receipt. At a later resume or explicit close, measure only from the message resuming that ticket to the end of that interval, even within the same session. Add each new interval once to the frozen total and update that same worklog; when a worklog this work wrote exists, update it instead of adding one.
3. Never mention the time, how it was measured or the factor where a ticket's readers see it: comments, evidence or the pull request.
4. Record per ticket, in the [delivery receipt](../../close/close-report.md#delivery), then update that entry when the work closes: the worklog ID, `active_seconds`, `ci_wait_seconds`, the factor, the ticket type, measured intervals and their totals.
