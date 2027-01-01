# Proportional UI verification

Read before verifying, capturing or reviewing a UI change. Read its [Browser tool](#browser-tool) section also before driving a browser for any other check, such as the functional walk of a deployed environment. It covers a UI change, including its first view, final verification and corrections.

For a web interface, drive the browser as [Browser tool](#browser-tool) sets. For a native or cross-platform mobile app, drive the device or emulator as [Device tool](ui-verification/device-tool.md) sets and check the device's own screen in place of the widths below.

Open each changed screen as its users do. An unintended sign-in page, error or empty list is a setup failure to fix. Discard as evidence any capture predating the change it should show. Use this walk's captures and coverage for the walkthrough.

Exercise changed screens, each state the change adds or alters and each existing state of a changed screen, such as loading, empty, error, invalid input, permission, success or disabled, and regions displaced, resized or reflowed, with realistic data, and capture what a person needs to review. Check the widths and themes of a web interface as follows:

- A web app that runs only on mobile, as [draw](../../create-design/references/draw.md#width) sets: check the 440 px mobile viewport alone and compare it with the [approved example](ui-example.md#coverage) where it applies.
- Any other web app: capture desktop at the presentation width, 1440 CSS px unless the project's `DESIGN.md` or guidance names another, which shows the person the screen as most of its users see it. Capture it also at the shell floor, the narrowest desktop width the project's `DESIGN.md` or guidance names, else 1280 CSS px, with each collapsible sidebar or panel of the app shell expanded, when the change adds a screen, changes the app shell (sidebar, header, panels), adds or changes a horizontal arrangement (a row of actions, a toolbar, a grid or list of cards, a table's columns, a form row), an element inside one or its text included, or changes a shared spacing, size or typography token or a component's size or padding, since those break first where the shell leaves the least space. Take both in the same browser session and state by changing the viewport (such as `agent-browser set viewport <width> <height>`) rather than walking the flow again; when the screen sets its layout from the width at load, such as a sidebar collapsed on mount, reload the same URL at the new width before capturing and measuring.

  Check also the mobile viewport of 440 × 956 CSS pixels (iPhone 16 Pro Max) when the application has a responsive layout (a breakpoint or a viewport meta tag) and the diff changes a rendered component, style or layout, and each affected supported theme.
- The review measures one desktop width, the shell floor when it is captured and the presentation width otherwise, since a misalignment of a few pixels comes from a token or a component and shows at any width: its layout-integrity checks and its [automated audit](a11y-audit.md) run there and at the mobile width. A presentation width captured beside the shell floor is judged from its capture for the breaks that depend on the width: a changed column count, a label wrapped to a second line, an item left alone or stretched, an overflow.
- 440 is the only mobile width: check the reflow of [criteria](../../create-design/references/criteria.md#accessibility-floors) in it, and another narrow width only when the project or the ticket names it.

Drive each step a criterion judges with the input its users give, such as clicks, typing and navigation: a script in the page, such as an `eval` that writes a value or calls a handler, may prepare data or a server response, but a step it performs closes no criterion. Once each criterion a changed flow serves passes, walk that flow again with at least two actions off its intended path, such as cancelling, undoing or repeating an action, going back, reloading midway or entering a value the form does not expect, and report what breaks there as a finding. Take an off-path action only when every effect it can cause, such as a message or a charge, including one a reload or a step back resubmits, stays within those the walk may already take.

Record which widths and themes were checked, and claim no coverage for a width, theme, state or action that was not exercised. The request to validate a UI change and its delivery report carry what the walk exercised beyond the intended path, in this coverage block, headed in the session language; its `Not covered` line also takes each state [review findings](../review/review-findings.md) leaves not verified:

```markdown
**<Beyond the intended path, in the session language>**

- <flow or screen>: states <those exercised>; off its path <each action> → <what happened>
- Not covered: <state, action or field check>, <its reason>
```

At the same viewport, theme and state, compare the changed region and an adjacent control against the before capture when available. Check focus, scroll position and Back navigation where the change can affect them, within the walk's authorized effects. Record the revision for each capture. Run comparisons in parallel only on a stable revision with separate sessions, outputs and mutable test resources. Otherwise run them in sequence.

On correction recapture affected states, including neighbors, widths or themes whose layout can change. For an attached PR comparison also capture the primary variant on the final build. Keep other evidence. [Record each changed key](walkthrough.md#record-a-revision). Repeat a complete mobile journey only when navigation or the flow changed or the user asks.

## Review brief

Give UX the changed regions and the layouts and shared components that contain or reuse them. Include the [approved example](ui-example.md#coverage) and its coverage, agreed sketches and the walk's state access steps. Name the fixture, account or way to reach each state, or its blocker. Include loading, empty, error, invalid input and longest real values. For [measured checks](../../create-design/references/criteria.md) include no matches separately from an empty catalog, more than 1000 entries and returning from detail for lists, search or filters, and how to hold a submission pending for forms and other submits.

## Browser tool

- Use the `agent-browser` skill through the shell when it is installed (`command -v agent-browser`): its snapshots are smaller than an MCP browser's, and a stable flow chains in one command. An installed MCP browser server is not a reason to prefer it. A child uses the tool its brief assigns.
- A browser the work launches for a check, capture, diagnosis or child, through `agent-browser`, an MCP browser server or a script such as a Playwright one, runs without a visible window wherever the tool lets the work choose; the work shows the user only the host's pane, a viewer the user asked for and the window of [open the browser](browser-open.md).
- Use Chrome DevTools MCP only for Lighthouse audits, performance traces, CPU throttling and heap snapshots, or for an independent reproduction after `agent-browser` failed twice. Without `agent-browser`, use the host's browser tool. Report which tool drove each check.
- `agent-browser` has no timeout for `open`, `eval`, `snapshot`, `screenshot` or `close`, and one stuck command blocks its session. Run each command through a 45-second limit: `timeout 45 agent-browser …`, or `gtimeout 45`, or `perl -e 'alarm shift; exec @ARGV' 45 agent-browser …` when neither exists. When the limit expires, run `agent-browser doctor`, close that session and continue in a fresh one; do not resend the command into it.
- Sign in once per account and environment, then reuse it:
  - Load the account's saved state with `--state <file>` when it exists, where `<file>` is `browser-state-<account>-<environment>.json` in the secret location of the checkout the session works in, a worktree included, or, for work across repositories, of the declared workspace's support home. Sign in again only when a page shows the sign-in screen. One saved state serves one open browser at a time, since a rotating refresh token sent by two can sign both out: while one holds it, such as the user's window or another child, a check on that account signs in on a session of its own and saves nothing.
  - Sign in with the account [test accounts](../local/test-accounts.md) gives:
    - Send the password and the second factor's code to `agent-browser batch` on stdin from their files, never as a command argument such as the value of `fill` or `type`, with `--omit-command` (agent-browser 0.40.0 or later), which keeps the values out of its output when a configuration turns JSON output on.
    - Run no snapshot, capture, HAR, trace, recording or flow capture on that session from typing to submitting, since each can store what was typed.
    - Write the code to a temporary file first, so a failed `totp.py` stops the sign-in instead of submitting an empty code: `code=$(mktemp) && python3 -I <totp.py> <key file> > "$code" && jq -n --rawfile p <password file> --rawfile c "$code" '[["fill","<password field>",($p|rtrimstr("\n"))],["fill","<code field>",($c|rtrimstr("\n"))],["click","<submit>"]]' | agent-browser --session <name> batch --bail --omit-command; rm -f "$code"`.
    - For an account without a second factor, leave out the code file and its `fill`.
  - Once signed in, the main thread saves the state with `agent-browser --session <name> state save <file> && chmod 600 <file>`, since agent-browser's background process writes it readable by others whatever the calling shell's umask. A child only loads it, and a check that signs out or changes the account's password or second factor signs in on a session of its own and saves nothing, since either would end or overwrite the shared state.
  - Keep sign-in state only in that file: never `--restore`, `--profile`, `--session-name` or `auth save`, nor the environment variables or configuration keys that set them, which keep cookies or credentials in agent-browser's own store, outside the secret location.
  - When a project's sign-in needs more than an identifier, a password and a code, such as single sign-on or a link sent by email, `flow-build` writes a sign-in script for it, as [local script](../local/local-script.md) sets, that ends by saving the state as above.
- Give each flow its own `--session` and close every session you opened with `agent-browser close --session <name>` when the flow ends, except the window of [open the browser](browser-open.md#the-window), which stays open until [close cleanup](../close/close-cleanup.md) closes it.

The caller owns acceptance and review. Before sharing captures use [walkthrough](walkthrough.md#where-captures-go) and follow [layout and retention](../../project-layout/references/layout.md) for the evidence destination.
