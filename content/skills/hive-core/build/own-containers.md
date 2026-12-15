# Own containers

Read before starting a container, and before stopping or removing one, in any flow. The global guidance's «Preservation» keeps a container the task did not start under the user's confirmation; this leaf sets what the work does with its own.

## Start them so they stay identifiable

- Run Compose with a project name of the work's own, such as `docker compose -p <worktree folder name> up -d`, never the project name the main checkout uses: a shared name makes Compose start, reuse or recreate the user's containers and overwrite the images they run.
- Add `--label hive.worktree=<absolute path of the worktree or checkout>` to each `docker run` and `docker create`.
- Record each container, with its Compose project when it has one, in the checkpoint's resources created outside the repository, or, without a checkpoint, in the message that reports starting it.

## Which containers are the work's own

A container is the work's own when the work created it and its record above names it: a container whose Compose project is the work's own, or a `docker run` container this work started. A label alone proves nothing, since the user or another session can start a container in the same worktree. Any other container, such as one Compose started, reused or recreated under the main checkout's project name, stays the user's, with its volumes and images: stopping or removing it needs the user's confirmation, as «Preservation» sets.

## When to stop or remove them

- During the work, stop or remove an own container once no remaining task, check or validation stop uses it, such as a test database after its suite passed, without asking. One whose published port a process the work did not start is connected to, which `lsof -nP -iTCP:<port>` shows, stays until that process ends, reported.
- At the close of delivered work, remove every own container and the images the work built under its own project name, unless the user's words asked to keep them, such as "leave it running" or "I'll reuse it". A request to report what is running is not a request to keep it. Remove the containers before the branch cleanup.
- At the close of unfinished work, such as on a sign-off before delivery, stop the own containers and keep them, their volumes and images, listed in the receipt, so the next session resumes with them.
- Remove a volume only when the work created it and its data come from the work's own commands, such as a seed, migrations or tests. List any other volume with its size and ask before removing it, such as one restored from a dump or holding data the user entered: it is unique evidence, as «Preservation» sets.

A worktree kept as `container mounts worktree: <names>` stays pending, since Docker recreates a deleted mount source when the container starts. Ask whether to recreate any container that is not the work's own from the main checkout in its compose project (`docker compose -p <project> up -d <service>`).

## Report

In the message of the turn that stopped or removed them, name each container and volume stopped, removed and kept, with the reason each was kept.
