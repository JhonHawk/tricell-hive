# Route to the end point

Read when selecting [Plan](../../hive-core/plan/proportionality.md#when-to-plan) and before [comparing approaches](../SKILL.md#approaches), when the user asks to deploy or names a place after the merge to the base branch, such as QA or production, when a criterion's `Observed in:` is reached only after that merge, such as the first run of a changed pipeline, or when a task reads or changes an external system, as [external facts](../../hive-core/plan/external-facts.md) defines one.

A route is the list of steps from today's state to the end point. A work item has one plan and one route: its later steps are detailed in that plan as revisions, not in a new plan.

**Approval.** A request for a plan alone grants no execution. The user approves the route once: by starting the build after the summary that shows its end point and steps, with its command or a reply that accepts the block that offers it; by answering the delivery or effects round, or a group's rounds in the [swarm mode](../../swarm/SKILL.md), when their message shows them and says that the answer approves the route; or with an [E2E grant](../../flow-build/references/e2e-coordination.md#bind-the-grant) whose endpoint is that end point. Record that answer with its date as the user's [objective](../../hive-core/build/background-wait.md#the-users-objective). A refused scope, or a later change to the end point or to a step's target, leaves it unapproved until it is shown again and answered. A plan with a route starts its build only once approved; under [unattended delegation](../../unattended-delegation/SKILL.md), its own steps decide instead.

## End point

The end point is the place the user names, such as QA or production, or, when they name none, the last place a criterion's `Observed in:` names; when they ask to deploy without saying where and more than one environment fits, ask it with the approaches. Write it with the observation that shows it, such as "production sends through the new provider and the old one receives nothing". For a repository change to deliver, when that place is reached before the merge, such as the candidate served locally, the end point is the merge to the base branch. For an [operational task](../../hive-core/plan/proportionality.md), the end point is the checked result at its destination and its receipt. A ticket's text is not the user naming a place. A missing permission, access or budget is asked in the round and does not move the end point closer.

## Steps

`## Route` opens with the end point, then holds one line per step, in order:

`- [ ] S<n> — <the state once it is done> · on: <target> · permission: <none, or delivery and each scope of ## Effects by name, separated by commas> · unknown: <none, settled <date>, or T<n>> · check: <the observation that shows it, with the limit it accepts>`

It ends with one line per environment after the end point, `- After: <environment> · needs: <what the change needs there, such as its own key, quota or migration, or nothing>`, so that the grouped promotion finds it ready.

Before writing the tasks, follow each step on paper against its real target, reading what it uses with read-only commands, as external facts sets:

- who runs it there, with which account and permissions, and who approves it in that system;
- the way in: address, port, certificate, origin and network rules;
- the limits: what the account's plan offers, quotas, disk, memory and time;
- the state and configuration values it expects, against what is there today and what the last run of that mechanism recorded;
- the rule or earlier decision it would break, such as a module the user froze, a branch rule or an advisory on a package;
- what only a person gives, such as a key, a sign-in, a phone or a text, how long it takes and how long it stays valid;
- the result that passes, as a number, and what follows when it is not met.

What is missing becomes a line of `## Prerequisites`, a scope, a decision of the round or an unknown. Each step has at least one task. For each target environment, a deployment, even of an existing version, is a task run through [flow-deploy](../../flow-deploy/SKILL.md), with `**Execution:** flow-deploy`. A step checking a deployment through the product declares the [functional walk](../../flow-deploy/references/deployment-checks.md#functional-walk) there. Build checks an [operational result](../SKILL.md#acceptance-criteria) even when it reads the running product. Write in full the tasks up to the next result the user can use; a later task keeps its title, `Closes:`, `Depends on:`, target and check until the route reaches it.

## Unknowns first

An unknown is a fact no read shows, what a [local stand-in](../../hive-core/plan/external-facts.md#local-stand-in) leaves unproven included, that would change or void a later step if it turned out false. Settle first the one that would void the most steps:

1. **While planning, with the smallest trial on the real thing:** one request with the real key and a real case of the user, one start of the real package on the real image, one load run on the candidate machine, or the same measure taken twice on the unchanged system to learn how much it varies by itself. A trial that stays in scratch files or a container of its own and spends nothing runs without asking. Ask the others with the approaches, as the [effects round](../../hive-core/plan/external-effects.md) sets: one scope per target, all under one total ceiling, each naming what it touches. A trial changes no tracked file and removes what it creates.
2. **When only the build can show it,** the task that shows it comes first, and no task before it builds on a stand-in for it. When the route crosses a pipeline or an environment this project has not used, that first task takes the smallest real change through every step up to it.

## One round

Once the plan is written, ask together what the route needs up to its end point: delivery for each repository change to integrate, each scope of the effects round, each check over 30 minutes its tasks run, with its time, the total to get there and what the result costs each month against today, the limits the checks accept, and who approves in a system that asks for a person. Give what only a person does as one list, each item with its link, the exact values to enter, what to send back and the task that waits for it, so that they do it in one sitting while the work goes on, and say that answering the round accepts starting without the items still open. The user can hold a warned effect for its moment. Record each answer on its line. Name with its step each question a rule keeps for later, such as the exact versions of a production release, so that the user knows which stops remain.

## While it runs

- The approved end point is the user's [objective](../../hive-core/build/background-wait.md#the-users-objective), and [when to stop](../../hive-core/build/background-wait.md#when-to-stop) lists the only reasons to stop for them.
- Tick a step when its check passes, write in full the tasks of the next ones as a revision of the same plan, and continue without another reply.
- Write one delivery report, at the end point, with the findings it asks about; one that [review findings](../../hive-core/review/review-findings.md) asks on its own is asked before the first production deployment that carries it. A merge or a deployment before the end point gets a progress line.
- Before classifying a stalled run, follow [background waits](../../hive-core/build/background-wait.md#background-waits).
- When a step fails, follow the rest of the route on paper again with what the failure showed, and put every correction it finds in one change before the next run. When the same check fails twice outside production, treat its cause as an unknown before a third run.
