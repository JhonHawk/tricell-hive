# First rendered view

Read at the start of a build whose change adds or rearranges a screen, as [first view](../SKILL.md#first-view) sets.

For the first render choose one representative state per new layout. Include realistic long values and the regions at risk of reflow. Compare it with the [approved example](../../hive-core/ui/ui-example.md#coverage) where it applies and the plan's sketches elsewhere. When the UI task comes last and Verify follows immediately, use the same walk in `flow-verify`. Otherwise compare and show the view in Build when the task finishes, including when the user stops after Build or skips Verify. Keep the full state, width and theme coverage for Verify. Correct visible deviations the reference settles and show the view via [walkthrough](../../hive-core/ui/walkthrough.md#where-captures-go).

When the example and the plan conflict, ask which behavior to implement. At an earlier render ask for acceptance or corrections only for the uncovered part. Continue when the example covers all the changed parts and agrees with the plan. A first-view decision settles only the parts shown. Keep [final validation](../../flow-verify/SKILL.md#final-validation) for the delivery mode in force. An answer that departs from an approved example goes in its record.

When a question remains, share the view as soon as it is ready. Before opening a waiting card or ending the turn with a written question, do what [waits](../../hive-core/build/background-wait.md) sets. Include the option of [open the browser](../../hive-core/ui/browser-open.md) at the stop. During [unattended delegation](../../unattended-delegation/SKILL.md), apply its first-view exception.
