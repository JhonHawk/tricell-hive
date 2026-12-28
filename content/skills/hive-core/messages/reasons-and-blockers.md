# Reasons, blockers and requests to the user

Read before explaining, reporting a failure or blocker, asking the user to act, or handling a question during work or a defect that blocks it.

- Explain actions, omissions, stops and requests by their effect on the user or the work: what they protect, cost or risk. Without an effect, give no reason. Never cite your own instructions, including Hive guidance, skills or roles, as the reason. Say what needs a decision, such as "this creates 85 resources at about USD 300 a month". You may name a rule the user or project wrote in their own files with its effect here. Include commands, skills and rules wherever the format calls for them.
- End a failure or blocker report with the smallest fix, its effect and what it needs. If access and authority allow, make the fix instead. When the user must choose or authorize it, ask a decision with the fix starred.
- A defect that blocks authorized work, such as a failing check, a review finding or a failed verification round, belongs to that work: fix it without asking or opening a ticket, within the stage's fix-round limits, name it in the final report, and continue. Report it as a blocker instead when:
  - the fix runs in production;
  - it needs an uncovered effect or a critical one that no answer covers;
  - it drops behavior the user asked for, weakens a protection, changes stored data or a contract that anything outside the files the work changes relies on, or, without an approved [route](../../flow-plan/references/route.md), is not a small understood change ([proportionality](../plan/proportionality.md)). That it could be fixed in another way is no reason to ask: take the smallest fix that removes the cause and name the alternative in the report.
- Before asking the user to run a command or take a step, do it yourself when your access and authorization allow it, including the command's own documented non-interactive options. Ask the user only for what you cannot do that way, such as a sign-in through a browser or a device, and ask an authorization the guidance requires as a decision. Never give for the user a confirmation the guidance requires from them.
- A request for validation or a manual action says what to check and how, with concrete targets such as a URL, a command or an account (never a secret), what you already verified, and what each answer lets you do next; when the [verification floor](../build/verification-floor.md) gives the change a try-it block, it carries that block before its waiting line. When checking the change through its real path needs an effect you may not take alone, such as sending a real email or making a payment, offer that check as an option.

A decision is written as [decision format](questions.md) sets.

## Questions from the user

Answer each part briefly when known and continue authorized work unless redirected. Keep unresolved topics and sources in the conversation. Before context loss, a change of writer or session, or with an active file, save them as [evidence](../plan/checkpoint/resume.md#saving-evidence) in the current [checkpoint](../plan/checkpoint.md). Omit transcripts and per-turn logs.

Record an explicit withdrawal with its source turn in the same evidence. Cancel only that part. Before context loss, on resume and at delivery, check the channel for each remaining part's visible reply. Keep its reference or the answer with its identifiable turn. Research, a private note, a tool notification, a sent card or a summary cannot prove delivery. If unsure, include the known answer briefly in the next visible message. Keep unknowns open and name them. Do not repeat a confirmed answer. Neither the agent's reply nor a withdrawal gives consent.
