# Proportionality

Read when choosing a route, a delivery or a verification for a piece of work, and when a rule names a mechanical change, a small understood change or an operational task.

A mechanical change is a rename, a move, configuration that changes no permission, security setting or dependency, formatting, wiring existing checks exercise, or user-facing text, documentation or style that alters no rendered layout, state or flow; a documentation update that is part of a change to code or configuration stays mechanical even when it alters a layout; a change to logic, a contract, permissions, security, money, stored data, concurrency, a dependency, something read outside the code, or code serving behavior the request did not name is not. Unless the project requires them, skip delegation, Verify and dedicated review for mechanical work. Build checks its criteria with existing checks and handles global «Delivery», including its question, integration and, under `interactive` for a surface, showing the change for approval or corrections before push.

A small understood change is one whose how leaves no decision for the user and that someone could finish from the request and `git diff` alone.

An operational task is work that leaves no repository change to deliver, such as a database dump, a data export or an environment operation. A local plan or checkpoint does not change that classification. Skip branches, Git delivery, code review, repository CI and Verify. Apply the operational row of the [verification floor](../build/verification-floor.md). Use the [effects round](external-effects.md) before effects. For a reversible operation report the checked target, any unaffected control, how to undo it and what remains. Adding repository files for the task, such as a versioned script or image definition, needs separate authorization and the global «Delivery» questions before the first edit; a [local script](../local/local-script.md) is not such a file.

## When to plan

Answer inquiries without acting. Use `flow-plan` on request and respect its stopping point. For authorized work, use it when the [applicable procedure](#playbook) requires it or any of these holds:

- the choice of approach changes what the user gets or pays, who has access or what can be reversed, or the work must decide how to control access or recover data;
- the order of steps can cause data loss or break compatibility;
- implementation involves another writer (check [delegation](../delegation/delegation.md)), multiple repositories or multiple deliveries;
- screen composition is unresolved or design records are pending;
- an operational task spans sessions;
- the work changes stored data, including direct corrections;
- the work needs a [route](../../flow-plan/references/route.md). For an [urgent fix](../../flow-deploy/references/urgent-fixes.md) with a known cause, promotion alone does not require Plan.

Check before resolving the design. If research settles a choice that required Plan, keep its review. Reassess [scope changes](scope-changes.md) before the affected step.

Resolve missing facts from the request, code, ticket and decisions. Ask once when the remaining choice changes the outcome. A single clarification does not require a plan. Neither does a rename or a file count on its own. Risk still requires independent verification. A permission already specified also needs [security checks](../build/security-boundaries.md). Designing who gets access or how to recover data needs a [retained plan](../../flow-plan/SKILL.md#where-the-plan-lives).

## Entry

Respect the requested command, approved scope and stopping point. With no command or approved plan, identify the result, target and evidence needed. Route [specialized work](#playbook) first. A question authorizes only reads. For an authorized action check [when to plan](#when-to-plan) before selecting a direct path.

- For a specified local edit inspect callers, code, configuration, ticket comments and relevant decisions. With settled scope and no [design offer](../ui/design-stage.md) or Plan due, read [Build](../../flow-build/SKILL.md) whole and proceed directly. For [walkthrough](../ui/walkthrough.md), continue from local research when the user requests it. Build handles delivery and review questions.
- For other requests or uncertainty use [hive-mode](../../hive-mode/SKILL.md) once per investigation. If direct work reveals another area, decision or effect, investigate and give the [estimate and route](../../hive-mode/SKILL.md#scope-and-route) before expanding beyond the request.

## Playbook

Before routing, apply the matching row and any file it links. Use [specialized entries](../../hive-mode/SKILL.md#pick-the-playbook) for stored data, urgent production fixes, advisories, CVEs, package compromise, inquiries, status, ticket assessments, multiple tickets, deliverables, PR reviews and promotions. Choose the kind covering most changes, otherwise `none`. Report a switch as a [scope change](scope-changes.md) and update the record.

| Kind | Local work |
| --- | --- |
| `feature` | new behavior without a screen change, or a copy or field edit that leaves layout and interactions intact. Use `flow-deploy` for a requested promotion or when the route reaches an environment |
| `ui-change` | a new screen or a change to its layout, presentation or interaction beyond the `feature` case. Check the [design offer](../ui/design-stage.md) before Plan or Build. Apply the screen checks to older plans too. Classify defects under `bugfix` |
| `bugfix` | a defect to fix. If stored data changes or caused it, use `data-change`. A required restructuring is a separate `refactor` |
| `infra-ci` | infrastructure, CI or tooling: use `flow-deploy` for deployment. Name the run of the changed pipeline as the place a criterion is observed, and read [infrastructure naming](infra-naming.md) before choosing or creating a resource or repository name, or when infrastructure code generates it |
| `refactor` | restructuring that keeps behavior: [playbook](../../hive-mode/playbooks/refactor.md) |
| `perf` | a measured speed or size goal: [playbook](../../hive-mode/playbooks/perf.md) |
