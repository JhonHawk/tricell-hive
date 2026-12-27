# Playbook: data-change

Read from [hive-mode](../SKILL.md#pick-the-playbook) when the work changes stored data: a schema, a migration, a backfill, a value the code stops reading, or a correction of records. A database dump or export that leaves no repository change is an operational task, which may keep a local plan file and asks a scope permission for its effects.

**Stages.** Stored-data changes require `flow-plan`, including direct corrections. For exports and dumps apply [when to plan](../../hive-core/plan/proportionality.md#when-to-plan). Use `flow-deploy` only for deployments.

**Specific to stored data**
- Before planning, read and follow [stored data](../../hive-core/build/stored-data.md); list and measure each external fact the plan rests on with read-only reads ([external facts](../../hive-core/plan/external-facts.md)).
- A write to shared or production data is an effect planned as the [effects round](../../hive-core/plan/external-effects.md) sets, which gives a write to data the task did not create in a non-local database its own warning in the scope.
- Checks that sign in or use records the environment holds read the account index first: [test accounts](../../hive-core/local/test-accounts.md).
- A dump or export the task made is kept as the global guidance's «Preservation» and [close modes](../../hive-core/close/close-modes.md) set.

**Handoffs.** A bug whose cause is bad data continues here from `bugfix`; a code restructuring the migration needs is a separate `refactor`.
