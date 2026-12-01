# Proportional UI verification

Read before verifying, capturing or reviewing a UI change. Read its [Browser tool](#browser-tool) section also before driving a browser for any other check, such as the functional walk of a deployed environment. It covers a UI change, including its first view, final verification and corrections.

For a web interface, drive the browser as [Browser tool](#browser-tool) sets. For a native or cross-platform mobile app, drive the device or emulator as [Device tool](ui-verification/device-tool.md) sets and check the device's own screen in place of the widths below.

Exercise changed screens, each state the change adds or alters and each existing state of a changed screen, such as loading, empty, error, permission, success or disabled, and regions displaced, resized or reflowed, with realistic data, and capture what a person needs to review. Check the widths and themes of a web interface as follows:

- A web app that runs only on mobile, as [draw](../../create-design/references/draw.md#width) sets: check the 440 px mobile viewport alone and compare it against its approved example.
- Any other web app: capture desktop at two widths, in the same browser session and state, by changing the viewport (such as `agent-browser set viewport <width> <height>`) rather than walking the flow again, so both show the same state; when the screen sets its layout from the width at load, such as a sidebar collapsed on mount, reload the same URL at the new width before capturing and measuring:
  - the presentation width, 1440 CSS px unless the project's `DESIGN.md` or guidance names another, which shows the person the screen as most of its users see it;
  - the shell floor, the narrowest desktop width the project's `DESIGN.md` or guidance names, else 1280 CSS px, with each collapsible sidebar or panel of the app shell expanded, since alignment breaks first where the shell leaves the least space.

  Check also the mobile viewport of 440 × 956 CSS pixels (iPhone 16 Pro Max) when the application has a responsive layout (a breakpoint or a viewport meta tag) and the diff changes a rendered component, style or layout, and each affected supported theme.
- The review's layout-integrity checks run at both desktop widths and at the mobile width, since a breakpoint between the two desktop widths can break only one of them; its [automated audit](a11y-audit.md) runs at the shell floor and at the mobile width.
- 440 is the only mobile width: check the reflow of [criteria](../../create-design/references/criteria.md#accessibility-floors) in it, and another narrow width only when the project or the ticket names it.

Record which widths, themes and states were checked, and claim no coverage for one that was not exercised.

For a correction, check and recapture only the affected screens and states, including neighbors, widths or themes whose layout can change; keep earlier evidence for unaffected views and distinguish the new revision. Repeat a complete mobile journey only when navigation or the flow changed or the user asks.

## Browser tool

- Use the `agent-browser` skill through the shell when it is installed (`command -v agent-browser`): its snapshots are smaller than an MCP browser's, and a stable flow chains in one command. An installed MCP browser server is not a reason to prefer it. A child uses the tool its brief assigns.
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
- Give each flow its own `--session` and close every session you opened with `agent-browser close --session <name>` when the flow ends, except the window of [Sign in for the user](walkthrough.md#sign-in-for-the-user), which stays open until [close cleanup](../close/close-cleanup.md) closes it.

The caller owns acceptance and review. For publishing captures, use [walkthrough](walkthrough.md); follow [layout and retention](../../project-layout/references/layout.md) for the evidence destination.
