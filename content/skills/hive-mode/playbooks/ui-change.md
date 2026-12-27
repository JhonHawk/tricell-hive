# Playbook: ui-change

Read from [playbook selection](../../hive-core/plan/proportionality.md#playbook) when the work adds a screen or changes what one shows, how it is composed or how it behaves. A change that keeps the layout, such as a copy or a field, is a `feature`.

**Stages.** Apply [when to plan](../../hive-core/plan/proportionality.md#when-to-plan). Before Plan or Build, offer [create-design](../../create-design/SKILL.md) as [design stage](../../hive-core/ui/design-stage.md) sets. Use Plan for unresolved composition or pending design records. Follow `flow-build` and `flow-verify`.

**Specific to a screen change**
- The project's design system governs: the [UI criteria](../../create-design/references/ui-criteria.md) detect it, keep its `DESIGN.md` verified and give observable criteria that never override it.
- Settle the screen as [UI decisions](../../hive-core/ui/ui-plan.md) sets, keeping sketches in the checkpoint without a plan. An approved Figma example in the work folder is binding ([approved example](../../hive-core/ui/ui-example.md)), and a pending one settles nothing.
- Capture an existing screen unchanged before the first edit ([before captures](../../hive-core/ui/before-captures.md)), and follow [first view](../../flow-build/references/first-view.md) when the first render is ready.
- Verification captures and reviews the screen as [UI verification](../../hive-core/ui/ui-verification.md) sets, audits accessibility as [accessibility audit](../../hive-core/ui/a11y-audit.md) sets and shows the result with the [walkthrough](../../hive-core/ui/walkthrough.md); the user's validation stop is part of the delivery mode in force.

**Handoffs.** Behavior with no screen change is a `feature`; a broken screen fixed at its cause is a `bugfix`.
