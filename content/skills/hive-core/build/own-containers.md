# Own containers

Read before starting a container, and before stopping or removing one, in any flow. The global guidance's «Preservation» keeps a container the task did not start under the user's confirmation; this leaf sets what the work does with its own.

## Which containers are the work's own

A container is the work's own when either holds:

- the work created it: its `docker run`, `docker create` or `docker compose up` ran in this work, or the work's checkpoint records it;
- it carries the label of a worktree this work created: `com.docker.compose.project.working_dir`, which Compose sets, or `hive.worktree`.

Add `--label hive.worktree=<absolute path of the worktree or checkout>` to each `docker run` and `docker create`, so that a later session, or this one after a compaction, can tell the container's owner from the container itself.

A container that Compose recreated over one the work did not start, such as the project's development database brought up again from the main checkout, stays the user's, with its volumes. Read the labels with `docker ps -a --format '{{.Names}} {{.Label "hive.worktree"}} {{.Label "com.docker.compose.project.working_dir"}}'`.

## When to stop or remove them

- During the work, stop or remove an own container once no remaining task, check or validation stop uses it, such as a test database after its suite passed, without asking.
- At a close, remove every own container, with the images the work built, unless the user's words asked to keep it, such as "leave it running" or "I'll reuse it". A request to report what is running is not a request to keep it. Remove the containers before the branch cleanup.
- Remove a volume only when the work created it and its data come from the work's own commands, such as a seed, migrations or tests. List any other volume with its size and ask before removing it, such as one restored from a dump or holding data the user entered: it is unique evidence, as «Preservation» sets.

A worktree kept as `container mounts worktree: <names>` stays pending, since Docker recreates a deleted mount source when the container starts. Ask whether to recreate any container that is not the work's own from the main checkout in its compose project (`docker compose -p <project> up -d <service>`).

## Report

In the message of the turn that stopped or removed them, name each container and volume stopped, removed and kept, with the reason each was kept.
