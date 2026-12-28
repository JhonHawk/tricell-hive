# Review evidence

Read in code review and before confirming a finding from a child or review, including native review. UX, security and PR bots keep their own evidence rules.

Check the code and cited sources on the current candidate. A reviewer's assertion alone does not confirm a finding. The main thread confirms it only by one of these means:

- Run a focused reproduction yourself, rerunning a case the reviewer supplied when available. Stay within authorized effects and preserve other work. Report the command, expected result and actual output.
- For a contradiction between documents, instructions or project rules, or between code and a binding rule or standard, cite both sources, including `path:line` for code.

Otherwise report it as plausible and say what prevented reproduction, including missing permission. Record whether the input predates the review or the reviewer created it. Use this distinction for [priority](../close/close-report.md#findings).
