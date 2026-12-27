# First rendered view

Read at the start of a build whose change adds or rearranges a screen, as [first view](../SKILL.md#first-view) sets.

When the UI task is the plan's last task, the walkthrough in `flow-verify` validates the screen once. Otherwise, as soon as the UI task is done, compare the first render with the [approved example](../../hive-core/ui/ui-example.md) for the regions and states it covers, and with the plan's sketch for the rest. Correct visible deviations the reference settles and share the rendered view through the walkthrough.

When the approved example covers the changed regions and states shown and agrees with their behavior in the plan, continue with the remaining work. When the example and the plan conflict, ask which behavior to implement. For a region or state without an approved example, ask for acceptance or corrections to that part of the rendered view. An answer that departs from an approved example goes in its record.

When a question remains, share the view as soon as it is ready. Before opening a waiting card or ending the turn with a written question, do what [waits](../../hive-core/build/background-wait.md) sets. Include the option of [open the browser](../../hive-core/ui/browser-open.md) at the stop. During [unattended delegation](../../unattended-delegation/SKILL.md), apply its first-view exception.
