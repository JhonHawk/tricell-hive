# Open the browser

Read at a stop where the user reviews a served web app, such as a build's first rendered view, a walkthrough or a validation request with its Try it block, and at a stop on a native app. A stop on a native app, on a device or emulator, offers nothing, since the user already sees the app there. A stop where the host's native session ID cannot be read, as [host session identity](viewer/host-session-identity.md) names its variable, offers nothing either and gives the Try it start as a link, since the window's name needs it. At no stop is the viewer offered: it keeps the work's captures and opens only when the user asks for it, with `hive view open` once for the work (`--session-id ID` when several sessions are open, and the walkthrough's `--state-dir` when it uses an isolated viewer).

## Offer it

Never open the window on your own before the user picks it, and never ask about it on its own. Until the user picks it in this session, offer it inside what each such stop already asks:

- **In the card.** Add one option, `<letter> - Open the browser`, to the stop's own acceptance or validation question, as that decision's last option (never first, never with `(★)`, with no effect after its name and without a decision ID of its own) and, where [asking in text](../messages/questions.md) writes the round in the text, as its last option line. When the question already holds the most options the tool accepts, use the reply line below.
- **When the user picks it.** Open the window as [The window](#the-window) sets. Then ask the same question again through the question tool with the same ID, title, situation and options except this one, keeping the round's other answers. Precede it with one line reporting the check below. This changes four rules of [decision format](../messages/questions.md) and [asking a round](../messages/questions.md):
  - an ID is never reused;
  - the text before a round's first card holds the context line, the report and the waiting line;
  - nothing follows the round's last card but the reply to an unanswered card;
  - every option carries its effect.

  Ask the round's remaining cards first, unless one comes back unanswered, then open the window and ask the question again.
- **Without a card, or when the round was already asked,** add *open the browser* as one more reply, in the waiting line or as a lettered reply of the next-step block; when the user uses it, open the window while the stop keeps waiting.
- **Check the opened window.** Read its address with `get url`, sent with the window's flags as [The window](#the-window) sets, and confirm it is the stop's start, past the sign-in when [Sign in for the user](walkthrough.md#sign-in-for-the-user) saved the account's state; when it is another page, say which.

A host with its own browser pane still opens the stop's URLs there, as [Show it in the host's pane](walkthrough.md#show-it-in-the-hosts-pane) sets, and offers this window too, since the pane's width is set by the host app.

## After the user picks it

The choice holds for the rest of the session in that repository, later work items included, so the user validates each later stop in the same window:

- At each later such stop, a question asked again after a correction included, bring the window to that stop's start and reload it, so it shows the last change, before asking; say so in one line of the stop's report, such as "The browser now shows the corrected view", and do not offer the option again.
- When the window is gone, because the user closed it or a close closed it, that step opens it again with its flags; when its `--state <file>` no longer exists, because the close deleted the work's saved states, sign in again as [Sign in for the user](walkthrough.md#sign-in-for-the-user) sets first, or open it without the flag at the sign-in screen when no account covers it.

## The window

- Open it with `agent-browser --headed --session tryit-<repo>-<id> open <Try it start>`, adding `--state <file>` when [Sign in for the user](walkthrough.md#sign-in-for-the-user) saved the account's state; without it, the window opens at the sign-in screen and the user signs in there. `<repo>` is the folder name of the repository's main checkout, the first `worktree` line of `git worktree list --porcelain`, so every worktree of the repository names the same window, reduced to letters, digits, `-` and `_` and cut to 40 characters, and `<id>` is the first 16 characters of the SHA-256 of the host's native session ID (`printf %s "$ID" | shasum -a 256 | cut -c1-16`), so no other session's window shares the name and the name stays under the 103-byte socket path agent-browser allows.
- The page follows the window's size, so the user can resize the window to check other widths. Never run `set viewport` or `set device` in this session, since agent-browser keeps that setting when the session's browser relaunches, and never open the window with another tool, such as an MCP browser server or a Playwright script, which fixes the page's size. Captures at the widths [UI verification](ui-verification.md) sets run in the work's own sessions.
- The window is the user's and the only browser window the work shows besides the host's pane and a viewer the user asked for: drive it only to bring it to a stop's start and to set the routes that stop needs, never for checks, captures or children, which keep their own sessions. Send every command to it with `--headed`, and `--state <file>` when it has one: when its browser is gone, the next command opens it again with the flags it carries, so a command without them opens it hidden and signed out.
- A view the user reviews that needs requests blocked or answered with a fixed JSON body sets them in this session with `agent-browser network route` and `--abort` or `--body` before it navigates, and removes them with `network unroute` before the window goes to a later stop's start, so no later stop shows test data. A view that needs another status or a local stand-in, which routes cannot give, is shown through captures from an instance of its own, as [Keep the user's instance](walkthrough.md#keep-the-users-instance) sets, and the user's instance stays pointed at the real services; when the user asks to try that view, the stop gives its URL apart from the Try it start. Neither opens a browser from a script for the user, since each such launch opens one more window that waits for the user to close it. Where the stop has no such window, a view that needs routes is shown through its captures.
- [Close cleanup](../close/close-cleanup.md) closes it at the work's close; the next work's first such stop opens it again, as [After the user picks it](#after-the-user-picks-it) sets.
