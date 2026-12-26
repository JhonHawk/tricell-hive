# Outside the repository

Read when an approach reads or changes an external system. Read «Technical contract» before a provider's terms, privacy policy or licence clause. In [flow-plan](../../flow-plan/SKILL.md) step 2, apply «Local stand-in» while presenting the approaches, and «External facts» after the approach is chosen. An external system is one provider account or service reached by its own credential or CLI, such as a cloud account, a GitHub organization or a third-party service. What the delivery already uses of this repository's remote, CI and tracker (the work branch, its pull request, its checks, the ticket's moves and the write of its business rules) does not count; anything else in them does, such as another branch's contents, a branch's protections or an environment's permissions. Reading this leaf authorizes no effect.

## External facts

Before writing the tasks:

1. List each external fact the approach depends on, such as a remote branch's contents, a permission, a published limit or an environment's configuration value. A licence clause follows «Technical contract». Measure each one with a read-only read. A read that spends money or paid quota follows the confirmation rule of [long checks](../build/checks.md#long-checks).
2. The main thread measures the facts and keeps, for each one, the exact read-only command and a verbatim excerpt of its output. When measuring them needs more than 5 large reads, delegate them for their cost, as [delegation](../delegation/delegation.md) sets: one read-only `hive-read-state` child per system, launched side by side, whose brief names the system, how it is reached, the facts and their targets, and asks as its reply, in place of the role's default, for each fact the command and the excerpt. Take a child's fact from its command and excerpt without running the command again: the repeated lookup doubles its cost and adds no evidence. A fact whose read the child cannot run is not measured.
3. Accept each fact only with its command and excerpt. Compare a fact about what an account allows, a limit or a permission with the provider's current documentation too, read as [verify current state](../principles/verify-current-state.md) sets. A fact on which the observed state and the documentation disagree, or that no read-only read can show, is written `not measured`, with the task that meets it first and what happens when it turns out false; when a later step rests on it, it is an [unknown](../../flow-plan/references/route.md#unknowns-first) of the route.
4. Record one line per fact in the plan's `## Verified context` section, or in the summary of a plan kept in the conversation: the fact, its command or source, its result and its date.

## Technical contract

The technical contract is the endpoint, its parameters, the response shape, the published price and the published limits.

Read terms of service, product terms, a privacy policy or a licence clause only when the user's message in that turn asks. Otherwise write a licence the plan depends on as `not measured`, with the task that meets it first and what happens when it turns out false, and continue. Do not ask a round and do not write to the provider. This replaces criterion e of [questions](../messages/questions.md) for that fact only.

## Local stand-in

When an approach makes the delivered code call an external service whose provider bills by use, free tier or not, or one the candidate reaches only after a promotion, name in that approach the service by its product name, its price from the provider's current pricing or `not measured`, and the local stand-in its checks would use, with the stand-in's price or licence and what it leaves unproven, so that the defects a stand-in can show surface before a promotion. Choose the stand-in on the first rung that exists for that service:

1. A container image of the service or of its emulator, published by its vendor or by the emulator's project, pinned by digest and started through the project's own mechanism, such as its compose file or test containers, or through one a task adds, so CI runs it too. The image is a registry package: check it as the global guidance's package check sets, reading its publish date, publisher and advisories from the registry, since `check_package.py` does not read container registries.
2. A binary or emulator the vendor publishes, when no image fits or this machine or CI cannot run containers, saying which.
3. A fake written in the project, saying why the first two do not fit.

A check against a stand-in supports a task and closes no criterion: each criterion keeps the place and the walk [flow-plan](../../flow-plan/SKILL.md#acceptance-criteria) «Acceptance criteria» sets, and a local run against the real service that spends money is an effect the [effects round](external-effects.md) asks.
