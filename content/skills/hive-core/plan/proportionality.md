# Proportionality

Read when choosing a route, a delivery or a verification for a piece of work, and when a rule names a mechanical change, a small understood change or an operational task.

A mechanical change is a rename, a move, configuration that changes no permission, security setting or dependency, formatting, wiring existing checks exercise, or user-facing text, documentation or style that alters no rendered layout, state or flow; a documentation update that is part of a change to code or configuration stays mechanical even when it alters a layout; a change to logic, a contract, permissions, security, money, stored data, concurrency, a dependency, something read outside the code, or code serving behavior the request did not name is not. Unless the project requires them, skip delegation, Verify and dedicated review for mechanical work. Build checks its criteria with existing checks and handles global «Delivery», including its question, integration and, under `interactive` for a surface, showing the change for approval or corrections before push.

A small understood change is one whose how leaves no decision for the user and that someone could finish from the request and `git diff` alone.

An operational task is work that leaves no repository change to deliver, such as a database dump, a data export or an environment operation. A local plan or checkpoint does not change that classification. Skip branching, [delivery questions](../git/delivery-ask.md), repository CI and Verify. Apply the operational row of the [verification floor](../build/verification-floor.md). Ask scope permission for effects. Adding repository files for the task, such as a versioned script or image definition, needs separate authorization and the global «Delivery» questions before the first edit; a [local script](../local/local-script.md) is not such a file.

## When to plan

Answer inquiries without acting. Use `flow-plan` on request and respect its stopping point. For authorized work, use it when the [applicable procedure](../../hive-mode/SKILL.md#pick-the-playbook) requires it or any of these holds:

- the choice of approach changes what the user gets or pays, who has access or what can be reversed, or the work must decide how to control access or recover data;
- the order of steps can cause data loss or break compatibility;
- implementation involves another writer (check [delegation](../delegation/delegation.md)), multiple repositories or multiple deliveries;
- an operational task spans sessions;
- the work changes stored data, including direct corrections;
- the work needs a [route](../../flow-plan/references/route.md). For an [urgent fix](../../flow-deploy/references/urgent-fixes.md) with a known cause, promotion alone does not require Plan.

Check before resolving the design. Keep Plan if it applied before research settled the choice. Reassess a scope change before acting.

A single clarification does not require a plan. Check the ticket, code and decisions first. Ask once if a missing answer changes the result. With no condition, continue without Plan, keeping effect permissions, business rules, verification and delivery. Risk alone requires independent verification, even for a permission already specified.
