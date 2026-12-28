# Proportionality

Read when choosing a route, a delivery or a verification for a piece of work, and when a rule names a mechanical change, a small understood change or an operational task.

A mechanical change is a rename, a move, configuration that changes no permission, security setting or dependency, formatting, wiring existing checks exercise, or user-facing text, documentation or style that alters no rendered layout, state or flow; a documentation update that is part of a change to code or configuration stays mechanical even when it alters a layout; a change to logic, a contract, permissions, security, money, stored data, concurrency, a dependency, something read outside the code, or code serving behavior the request did not name is not. Unless the project requires them, skip delegation, Verify and dedicated review for mechanical work. Build checks its criteria with existing checks and handles global «Delivery», including its question, integration and, under `interactive` for a surface, showing the change for approval or corrections before push.

A small understood change is one whose how leaves no decision for the user and that someone could finish from the request and `git diff` alone.

An operational task is work that leaves no repository change to deliver, such as a database dump, a data export or an environment operation. A local plan or checkpoint does not change that classification. Skip branches, Git delivery, code review, repository CI and Verify. Apply the operational row of the [verification floor](../build/verification-floor.md). Ask scope permission for effects. Adding repository files for the task, such as a versioned script or image definition, needs separate authorization and the global «Delivery» questions before the first edit; a [local script](../local/local-script.md) is not such a file.

## When to plan

Answer inquiries without acting. Use `flow-plan` on request and respect its stopping point. For authorized work, use it when the [applicable procedure](#playbook) requires it or any of these holds:

- the choice of approach changes what the user gets or pays, who has access or what can be reversed, or the work must decide how to control access or recover data;
- the order of steps can cause data loss or break compatibility;
- implementation involves another writer (check [delegation](../delegation/delegation.md)), multiple repositories or multiple deliveries;
- an operational task spans sessions;
- the work changes stored data, including direct corrections;
- the work needs a [route](../../flow-plan/references/route.md). For an [urgent fix](../../flow-deploy/references/urgent-fixes.md) with a known cause, promotion alone does not require Plan.

Check before resolving the design. Keep Plan if it applied before research settled the choice. Reassess a scope change before acting.

A single clarification does not require a plan. Check the ticket, code and decisions first. Ask once if a missing answer changes the result. With no condition, continue without Plan, keeping effect permissions, business rules, verification and delivery. Risk alone requires independent verification, even for a permission already specified.

## Entry

Honor the user's command or ready plan within its authority. For work without either, choose the entry as follows.

- For an authorized local repository edit with a specified target and result, research callers, code, configuration, ticket comments and decisions. Only when scope is settled and you can exclude [specialized entries](#playbook), [Plan](#when-to-plan) and a screen's [design offer](../ui/design-stage.md), read [Build](../../flow-build/SKILL.md) whole and start directly. For [walkthrough](../ui/walkthrough.md), this is a continuation from local research at the user's request. Leave delivery and review questions to Build.
- In every other case, including uncertainty, use [hive-mode](../../hive-mode/SKILL.md) once per investigation. If direct work uncovers another area, unresolved decision or effect, investigate and give the [estimate and route](../../hive-mode/SKILL.md#scope-and-route) before expanding beyond the request.

## Playbook

Apply the matching row and linked playbook before choosing a route. For stored data, urgent production fixes, exposure to an advisory, CVE or package compromise, inquiries, status, ticket assessments, multiple tickets, deliverables, PR reviews and promotions use [specialized entries](../../hive-mode/SKILL.md#pick-the-playbook). Pick one kind covering most changes or `none` if none does. State a switch as a [scope change](scope-changes.md) and update the record.

| Kind | Local work |
| --- | --- |
| `feature` | new behavior, no screen (a screen is `ui-change`). Use `flow-deploy` when the user asks to promote or the plan's route reaches an environment |
| `ui-change` | a screen added or changed: [playbook](../../hive-mode/playbooks/ui-change.md) |
| `bugfix` | a defect to fix. If stored data changes or caused it, use `data-change`. A required restructuring is a separate `refactor` |
| `infra-ci` | infrastructure, CI or tooling: use `flow-deploy` for deployment. Name the run of the changed pipeline as the place a criterion is observed, and read [infrastructure naming](infra-naming.md) before choosing or creating a resource or repository name, or when infrastructure code generates it |
| `refactor` | restructuring that keeps behavior: [playbook](../../hive-mode/playbooks/refactor.md) |
| `perf` | a measured speed or size goal: [playbook](../../hive-mode/playbooks/perf.md) |
