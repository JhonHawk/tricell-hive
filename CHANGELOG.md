# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
Each release sets [VERSION](VERSION) to its version; between releases it reads `dev`.
[CONTRIBUTING.md](CONTRIBUTING.md#releases-and-version-numbers) says which changes
raise the minor or the patch version.

## [Unreleased]

### Changed

- Plan assigns shared checks once. Build keeps the original captures and a
  representative first view. One independent verifier tests changed behavior,
  including changes without a visible interface. For screen changes, UX
  starts with the checked walk evidence and adds only missing states or
  defects. Corrections go back to the reviewers whose checks they affect.
- Design and UX check contrast for custom colors and combinations,
  regressions, legibility problems and explicit requirements or requests.
  Routine reviews leave standard component colors and token pairings alone.

### Fixed

- A capture batch stops on an unexpected screen. Valid images stay available
  while the missing states are retried. The coordinator keeps one collection
  and checks the primary comparison before and after a pull request upload.
- Plan checks independent review results before handing a saved plan to Build. The session auditor now detects a missed review after a direct Plan command in Claude Code.

- Close distinguishes independent worktree links from incoming references.
  It tracks generated files and links across isolated checks and commit hooks,
  keeps changed or unverified material, and reports why cleanup is pending.
  If output recording fails, Hive reports whether Git created the commit.

## [0.12.0] - 2026-12-30

### Added

- For new work, open `images/<unit>/current/` in the work folder to see the
  latest verified capture of each view, state, platform, width and theme.
  Originals stay in `before/` alongside it. A visual pull request with
  authorized attachments shows one matching before-and-after pair.
- A short `*.resume.md` record in the work folder preserves decisions,
  attempts and receipts when a handoff or an action that is unsafe to repeat
  needs a record. An existing plan remains the source for its work.

### Changed

- A well-defined local edit can start in Build. A clarification can settle the
  scope without a separate planning step. Plan still covers consequential
  choices, order-sensitive changes, multiple writers and work across
  environments. Access and recovery designs get reviewed before implementation.
- Agents follow project conventions for equivalent methods and ask about
  outstanding tradeoffs and permissions together. A partial answer settles
  only the choices it addresses. A pending decision holds the affected work
  and its dependents while independent work continues. Unattended delegation
  requires an explicit instruction.
- Delegate for independent review, specialist knowledge or work worth splitting.
  File and read counts alone no longer require a handoff. An independent
  verifier checks risky actions even without a plan file, including operations
  that leave no code change.
- Resume straightforward edits from the conversation and live state. Before
  repeating an action, check the original permission, visible answers, active
  operations and receipts, including the images in a published pull request.
  Keeping a local record of an operation does not start a Git delivery.
- In Figma, review one example of a new layout and wait for your approval
  before repeating it. Reuse only the parts and revision you approved. Keep a
  preview available during review and show the affected parts again after
  corrections. Final approval follows the required reviews and fixes.
- Show captures inline or link local files. Use the viewer on request, when
  the project requires it or to continue the same active work. Keep older
  folders intact. At the requested close of integrated work, retire only
  unreferenced drafts after rechecking the inventory. Preserve approvals,
  failed captures and pending uploads.
- Track each background job until its result is handled. Investigate a stall
  at the first deadline. A different job finishing does not extend the wait.
  Repeated measurements need distinct runs with the same inputs. A cached
  result can satisfy an ordinary check but cannot count as another sample.
- Skip optional checks over ten minutes when they cannot detect a failure of
  the change. Required checks still run from Build onward. Agents report a
  rule's cost and suggest a change when the protection no longer justifies
  the cost, while continuing to follow the rule.
- Fix regressions and blockers within scope. Group unrelated findings by
  cause and report their impact without opening tickets or asking about each
  one. Delivery lists what was verified and what remains. A routine delivery
  no longer generates a PDF. After three or more compactions, the agent
  offers a fresh session for the next work.
- Ask once in chat about pending cleanup and reserve the close menu for the
  final report. Approval covers one verified inventory of disposable files
  and symbolic links. A decision to keep files also protects them on retries.
  Reusing a check does not claim ownership of the files it finds.
- The installer validates the plan's in-memory contents once under lock and
  rechecks mutable destinations before each write. After an interruption,
  `hive recover` can refuse to overwrite a destination that changed.
- For maintainers, the session audit flags CI watches without a visible
  deadline and Codex child results that arrived after the parent ended its
  turn. It points to the launch, result and next turn for investigation.
  Workflow references now name responsibilities instead of step numbers.

### Fixed

- If a file in a pending capture slot changes after an interruption, Hive
  reports the conflict and leaves the unrelated file out of the current view.
- The `monorepo` inventory and the local refresh tool handle commits when
  `log.showSignature` is on. Signature output no longer appears in a copied
  repository's date or distorts the number of commits to install.
- `audit-harness` treats quoted shell operators such as `'|'` and `'<<'` as
  text when identifying commands. A real here-document still ends the scan
  of the command line.
- Close can remove a merged branch and its clean worktree after a fast-forward
  to a commit already on the base. It keeps branches with unmerged commits
  and newer branches that reuse a name.

### Updating

For release installations since 0.9.0, run `hive update` and restart your
CLI sessions. On 0.8.0 or earlier, run the installer once first. Leave
existing plans and screenshots in place. If a script looks for new captures
in a flat folder, point it to the unit's `current/` directory.

## [0.11.0] - 2026-12-27

### Changed

- Hive's session hooks now put the text of `~/.config/hive/HIVE.local.md` and of
  the repository's `HIVE.local.md` in the model's context, early in a session
  and after a compaction, on Claude Code, Codex and Grok. Before, that depended
  on the agent reading them. The text takes at most 8,000 bytes: a file that
  does not fit, or that is a symbolic link, is named for the agent to read, and
  one with a line that looks like a secret is named so the agent tells you. Run
  `hive update` and restart open sessions; Codex may ask you to approve the
  changed hook again in `/hooks` (#590).
- Before sending an email or a chat message for you, the agent shows the
  account, every recipient, the subject, the attachments and the full text, and
  sends it only after your next message approves that preview.
- The code review now depends on the change's risk. A risky change, or one that
  changes behavior without adding or changing a test, gets a second,
  independent review. Any other gets one, except a change you validate yourself
  before it is published, since that check replaces the review. The review
  question asks only which mechanism runs it.
- The request to validate a screen, and its delivery report, list for each flow
  the states and the actions off its intended path that the walk exercised, and
  what it did not cover and why. The review of a risky change lists what depends
  on each symbol it alters and names each dependent that no run reached.
- A step of a screen counts as checked only with the input its users give, such
  as clicks and typing, not with a script that runs in the page. After the steps
  pass, the agent walks each changed flow again with at least two actions off
  its intended path, such as cancelling or reloading midway.
- A pull request fills the repository's template when it has one.
- The names a diagram or a design document introduces, such as services, topics
  and tables, are in English too, also in a document written for a customer. A
  name that already exists in the customer's systems keeps its language.
- When starting, serving or checking a project needs an environment variable, a
  flag or two or more steps, the agent keeps them in a local script that checks
  each precondition first and names what is missing. The line of
  `HIVE.local.md` names that script.
- A form may keep its submit control disabled until it is valid, as long as it
  shows what enables it. Before, the UX review asked for an enabled one.
- `create-design` lays out the crops of a screen's states in a grid below the
  row of screens. In the row, a view with many dialogs grew ten dialogs wide.
- A close takes less time and prints less. Its branch cleanup lists the remote's
  branches once instead of once per merged pull request, and prints a summary of
  about 20 lines instead of its whole result (`--json` prints it). The close no
  longer offers again what the delivery report already offered.
- The global guidance and the flow skills lost the claims that repeated the rule
  of another file or that no failure, source or reason supported.
- A plan now reaches the place where its result is real: the one you name, such
  as QA or production, or the last place where a criterion has to be observed.
  When that place comes after the merge, or a task touches a system outside the
  repository, the plan holds a `## Route` with one line per step: its target,
  the permission it uses, what is still unknown and its check. The agent
  follows each step on paper against its real target before writing the tasks,
  and asks everything the route needs from you in one round. A doubt that no
  read settles gets a small trial while planning, with your permission and one
  spending cap for all of them, or without asking when it spends nothing and
  stays in a scratch folder. A ticket's text does not count as you naming a
  place, and a plan that ends at the merge says that the change waits for the
  grouped promotion.
- On an approved route the agent stops for you only for one of six reasons,
  which the question names, and takes every other choice with its recommended
  option and lists it. An approved permission holds until the end point, for
  each run of a rehearsal it names and for corrected versions in the
  environments before production. A permission with warnings can be approved
  keeping each warned effect for its moment. The agent adds no approval step of
  its own to the scripts or workflows it writes.
- `tasks.py status-set` now also checks a plan before `In build`. It refuses,
  naming the line and what to write or ask, a permission without an answer, an
  approved one without a route, an incomplete step and, with a route, a
  prerequisite still open that you did not accept. A plan already in build
  stops there once, to complete its route.
- `--audit-gates` reports `after_build_start`: the questions asked while Build,
  Verify or Deploy ran, and how many of them name no reason.
- You can tell the agent how far to go without asking, such as "run every test
  you need and leave me only the switch". It keeps your words with the plan and
  holds them until that point, in every flow and after a compaction. A test, a
  measurement or a diagnosis on the way is a progress line and no longer ends
  the turn, also when it serves an approved task. Those words also approve the
  exact versions of the steps before that point and putting them in place; in
  production, only for a step checked to change nothing that serves users.
  Spending without an amount, irreversible effects, wider access and production
  changes still ask, a permission you refused stays refused, and a plain request
  to fix or deploy grants none of this.
- A question card that is still pending when the agent ends its turn is also
  written in full in the last message, instead of a line that only names its ID.
- When the agent leaves a plan in a file or in a side panel, such as the one
  Claude Code opens, it still asks you the open decisions in the conversation,
  in the question card or in the message.
- In an environment before production, approving a scope and extending it now
  also covers interruptions the work itself ends, test accounts and records it
  creates, and the settings the project's promotion procedure turns on and off,
  when they expose no data and do not affect production. A
  permission given in the user's own words, such as "the promotion to QA is
  approved", counts as that answer: the agent neither asks it again nor records
  it narrower, and `tasks.py status-set "Ready for flow-build"` refuses an
  approved scope without `growth: extend` or `growth: stop`. Production,
  spending over the ceiling, irreversible effects, changes to data the work did
  not create, data exposure and wider access still ask.
- A project that requires approving the exact versions gets one question per
  candidate, together with its activation. In any other, a later fix of the
  same work reaches the environments before production under the same answer.
- That a defect blocking authorized work could be fixed in another way is no
  longer a reason to ask. A fix is still asked when it drops requested
  behavior, weakens a protection, is not a small understood change, or changes
  stored data or an outside contract, besides the cases that already asked.
- Merging without `--admin` with an account that a ruleset allows to update
  the branch no longer counts as bypassing a protection, when every other rule
  of the branch is met.
- Codex subagents that used GPT-6.2 Sol now use GPT-6.3 Astra. Each role
  keeps its reasoning effort. Roles that use GPT-6.1 Terra or inherit the
  session model are unchanged.
- `go run ./tooling/checks full` runs the Go and the Python tests at the same
  time, after `go vet`, and shows the output of each when it ends. When one
  fails, the other still ends and shows its result.
- The full suite and the `skills` group of `go run ./tooling/checks` open no
  browser: they skip the tests of `create-report` that print with a real one.
  Run those by hand, with `go run ./tooling/checks pdf`, when you change what
  `create-report` prints. They open the browser once per test class, instead of
  once for each print and each measurement: 21 times instead of 423.
- Hive's guidance is now written for Claude Opus 5.6 and OpenAI gpt-6.2-sol,
  since Claude Code resolves `opus` to Opus 5.6 and `sonnet` to Sonnet 5.6.
  Failures observed on Opus 5.6 and Sonnet 5.6 now count toward corrections.
  Those already counted on the 5.5 versions keep counting, and later ones
  seen only on 5.5 do not.
- The merge gate reads a pull request with one command,
  `git_state.py merge-gate --pr N`, instead of a chain of `gh` and `git`
  calls. It prints what holds the merge (a base that moved, a draft, a
  conflict, a branch protection requirement, a requested reviewer, a person
  without a standing approval), what needs a decision (a check that failed or
  still runs, a workflow that waits for approval, an approval of an earlier
  commit) and exits 0 only when it finds neither. It never merges; the merge
  then names the commit the gate read.
- The merge gate no longer holds a pull request because its base has commits
  that change nothing, such as the merge commits earlier promotions left on an
  environment branch. It now compares the files of GitHub's test merge with
  those of the head, and holds only when they differ or GitHub requires the
  head to contain the base. A promotion whose target does add changes asks
  how to bring them back, instead of merging the target into the branch it
  comes from.
- A decision round goes through the host's question card or in the text, as
  the model chooses, instead of through the card whenever one waits for the
  answer. The card's template and the list of cases with no waiting card are
  gone; the round's format, asking it once, never asking in prose and the
  rule for a card that closes by itself stay. The hook that denies a card with
  malformed option labels now states the label format in its denial instead
  of citing a guidance section, and the session auditor no longer fails a
  session for the channel it chose.
- The effects round asks one scope permission per target instead of one
  decision per class of effect. Its table names what the work does on that
  target, the spending ceiling and how each change is reverted, with a warning
  row for each production deployment, interruption of a component serving
  users, irreversible effect, infrastructure replacement, change to data the
  task did not create and account created in a shared environment that the
  scope includes. The same answer says whether an effect the table does not
  name extends the scope, when it acts on the same target, can be reverted,
  exposes no data, widens no access and stays within the ceiling, or stops the
  work, which asks for it once, with the remaining tasks that take it; a warned
  case the table does not name always stops. An approved scope is not asked
  again during the build or at `flow-deploy` step 4. A round of one decision
  that follows another names the answer it waited on, `tasks.py status-set
  "Ready for flow-build"` refuses a plan whose `## Effects` holds a scope left
  unanswered, and `--audit-gates` reports `authorization_like` questions and
  `single_decision_runs`.

- The gate questions (delivery mode, code review, security review and
  validation) carry their own ID, `G1`, `G2`… numbered through the session,
  beside their header, such as `❓ **G1 · Delivery mode** - **How is this
  change delivered?**`, so the user can cite an answer as `G1 B`; `D<n>`
  stays for the work's decisions. The session auditor recognizes the new
  title and replies that cite it.
- A session stops or removes the containers it created once nothing uses
  them, without waiting for a close, and a close removes them unless the user
  asked to keep them; asking what is still running does not keep them. A
  container is the work's own when the work created it, under a Compose
  project name of its own or with `docker run`, and recorded it; the agent
  labels each `docker run` with `hive.worktree`. Unfinished work keeps its
  containers stopped. A volume goes only when its data came from the work's
  own commands; any other is asked about. The rule lives in the new leaf
  `hive-core/build/own-containers.md`.
- A message that only signs off the current work, such as "es todo" or "es
  todo por el momento", while no question awaits its answer, now starts its
  close: the global guidance and the close
  trigger said only an explicit request did, so the agent never reached the
  rule that already counted a sign-off. Unfinished work keeps what it needs to
  resume.
- A stop where the user reviews a served web app offers **Open the browser**
  in place of opening the viewer, in a terminal and with a host's browser
  pane alike: one window per agent session at the screen to try, signed in
  when the account allows it, whose page follows the window's size so the
  user can resize it to check other widths. Once picked, the choice holds for
  the session: each correction and each later stop reloads the window on the
  latest view and says so before asking again. **Open signed in** is folded
  into it, a native app's stop offers nothing, and the viewer opens only when
  the user asks for it. The leaf `hive-core/ui/viewer-open.md` is now
  `hive-core/ui/browser-open.md`.
- Codex question cards keep Hive's option labels too. Hive registers a
  `PreToolUse` hook for `request_user_input`: when an option lacks its `A - `
  letter, or a single choice does not mark its first option alone with `(★)`,
  the card goes back to the agent with how to fix it before you see it. Run
  `hive update`, then approve the changed hook in Codex's `/hooks`; until then
  Codex skips it.
- A plan's external facts are measured by the main thread, with the command
  and an excerpt of its output for each fact; they go to one read-only child
  per system only when they need more than 5 large reads, and the main thread
  takes a child's excerpt without running its command again. Two or more
  systems no longer require a child each.
- A rule annotation goes on the frame where the rule acts in each screen it
  governs, such as the edit mode for the rule of Save, not on the screen's
  default frame.
- `create-design` draws prototype interactions only when the user asks for a
  prototype, and only for the flows the user names, with dialogs and menus as
  overlays and no full copies of region states; a later run removes copies and
  overlays of flows the user did not name.
- A design's settled business rules are now native Figma annotations on the
  element they govern, which an agent reading the frame receives with it; the
  rule card beside a screen keeps only rules still to decide, assumptions and
  cancelled rules, with a white fill and a dashed border. States are drawn by
  what they change: a full frame when the screen is rearranged, a crop of the
  region when one region changes, and nothing but an annotation when only one
  element changes; a form's invalid input frame becomes a crop of the form.
- A design's rule cards group their rows by origin, rules still to decide
  first, each with a number it keeps, then assumptions, decisions, the specification and
  cancelled rules, under a line that counts them. Each row opens in bold with
  the part of the screen it governs, and the origin no longer takes a line of
  its own, so a card is shorter and shows first what the user must answer.
- When a design run draws on, corrects or regroups a page, it rewrites in the
  current format each rule card the work drew earlier in another one, and folds
  a second card of the same screen into that screen's card.
- A design's app section holds one child section per view of a module, or
  per flow when its screens follow one another on one task, instead of rows
  under a text label, so each view has a name in the layers panel. States and
  variants share their screen's rule card and keep no empty card slot.
  Sections take the fill the page's sections use, otherwise light gray with a
  lighter child section, instead of the tool's white default, which hid white
  frames.
- Four rule leaves (waits, delegated tracker writes, plan record and plan
  review) no longer carry the sessions, dates or issue number behind their
  rules. Each rule and its reason are unchanged.
- The close's branch cleanup no longer keeps a merged worktree only because
  it holds ignored files the main checkout lacks. Flutter (Android, iOS and desktop), Gradle and
  Storybook outputs join the build outputs that go with the worktree. Secrets
  and local configuration (`.env*`, `local.properties`, files under
  `_support/secrets/`), even inside a build folder, are copied first to the main checkout's
  `_support/secrets/<branch>-<name>`, mode 0600, never over a different file.
  Any other file still keeps the worktree, and the reason now names every
  such file instead of the first one, so the close asks once.

- Verify runs fewer passes before its reviews. The prose pass is gone, since
  the prose rule already applies when a commit message, pull request text or
  documentation is written. The blast-radius pass runs only for a risky
  candidate or one that changes or deletes a symbol code outside the diff
  uses. The naming-language pass runs before the reviews only when no
  `hive-review-code` review runs; that review checks the names a change
  introduces, and Verify acts on each one it reports.
- On Claude Code, the implementation roles (`hive-build-frontend`,
  `hive-build-mobile`, `hive-build-owner` and the new `hive-build-code`) run
  on Opus at medium effort instead of Sonnet at medium effort, since Anthropic measured Opus 5.5 at
  medium ahead of Sonnet 5.5 at high on CursorBench 4.0. Other hosts keep the same
  model and effort. Research, ledger and end-to-end verification roles stay
  on Sonnet at high effort.
- Before an agent stops to wait for you, a child, CI or a deploy, it now does
  or starts in the background the work that does not depend on that wait,
  uses each child's result as it returns, runs a read-only step instead of
  asking whether to, and says what remains of the work you asked for. A
  delivery report lists each step you asked for that the delivery did not
  make, such as a promotion to production. The session auditor gains
  `idle_turn_with_child_running`, which lists the turns that end while a
  background child runs.
- A child may now make a batch of three or more tracker writes that the
  main thread already decided, word for word: it decides nothing, writes
  one item at a time and reads each back, stops at the first failed write or
  read-back mismatch without retrying, and returns only each item's id and link, which the main thread
  checks with one short read. create-issue's breakdown and audit-issues'
  approved set use it, so the tracker's full responses (about 780 tokens
  per Linear ticket in the sessions of #289) no longer stay in the main
  thread. Reads by listing, and the writes another rule gives the main
  thread, such as the moves of the work item's own ticket, stay out of it
  (`hive-core/delegation/delegated-tracker-writes.md`).

- The build runs to delivery past technical doubts it can check. Criterion e
  of the questions leaf now sends a decision to the user only when it rests
  on a fact that needs an access the agent lacks, a person, production or
  spend; any other fact is verified first, and the other criteria still
  apply. A decision whose options no consequence separates is taken and
  listed instead of asked. The build ends its turn for the user's decisions
  only once no remaining task can go on without them, and shows the
  decisions it took without asking in the first message that ends a turn,
  the delivery report included, under «What I decided».

- The delivery report lists an acceptance criterion whose `Observed in:`
  names a deployed environment where no functional walk of `flow-deploy`
  ran as not verified among its omitted checks, with that environment and
  the cause, no deploy walk ran, not among the criteria shown with
  evidence. It is not pending work: that walk runs only when the project
  declares it or the user asks, and a promotion not yet made is not
  pending work either. Before, no rule placed such a criterion in the
  report (#437).

- `--audit-session`'s `review_rounds_per_candidate` counts the rounds of each
  named branch, pull request or worktree apart, and reports a third round
  that follows a user answer, a prompt or a question-card answer, as
  `review` instead of `fail`. Sessions with two candidates, or whose extra
  round the user asked for, had been reported as `fail`.

- A finding of the code review is confirmed only when the main thread
  reproduces it itself, or, for a contradiction between documents,
  instructions or project rules, or between the code and a project rule or
  standard, cites the conflicting sources; a
  reproduction the reviewer reports is rerun, not taken as confirmation.
  Only a confirmed code finding enters the round of fixes or the ticket
  proposal, and the others are listed. Findings at a security boundary, on
  stored data or on a contract, and unfixed blocking ones, are still asked
  confirmed or not. Reason: each host runs its own review, and their
  quality differs (#744).

- `hive update --source` no longer expands `export-subst`: it archives the
  source commit's tree, so `$Format:…$` placeholders stay as committed in what
  it installs, with or without `--dry-run`. A fork whose content relies on
  `export-subst` gets the placeholders literally. Reason: export-subst could
  invoke gpg.program. `export-ignore` still applies.

- `go run ./tooling/checks full` runs `go test ./...` with `HIVE_CHECKS_FULL=1`,
  under which `TestAuditCommentsTemplate` fails, naming Node or the pinned
  parsers and the `npm ci --ignore-scripts --prefix
  tests/content/testdata/audit-comments` command, instead of skipping, so the
  full check no longer passes without running it. A plain `go test ./...` still
  skips it; `CONTRIBUTING.md` lists Node 24.11 and the parsers for the full check.

- `TestLeavesAreLinkedWhereTheyApply` again fails when `flow-build`'s
  `SKILL.md` stops linking `references/first-view.md`, through a row of its
  link table instead of the phrase check removed for #588. The link is how a
  build of a new or rearranged screen loads the first-view rule at its start
  (84ea0449). The other files that link or name first-view are not pinned: the
  rule loads from `flow-build` in a build that adds or rearranges a screen.

- As a Hive term, «candidate» now names only the built change that verify and
  deploy work on; plain-English uses and existing flags and fields keep the
  word. The close report calls work repeated without becoming a mechanism a
  repetition: section «Repetitions», memory topic `repetition/<tool>-<target>`
  and the close reply «Turn a repetition into a mechanism». Records already
  saved under `candidate/` still count and keep their key, and the
  session-review rubric searches both prefixes; no record is migrated. A fact
  or script every clone needs is named in the report's new «Every-clone facts
  and scripts» part, which local-record and local-script point to, and
  audit-harness's local-instructions mode calls the entries it proposes rows.
- create-design draws one invalid input frame per form, plus a frame for each field whose value shows or hides other fields or changes the layout, and its rule cards leave off the field limits reused from the ticket, a spec, the storage or an existing field.
- Viewer guidance keeps independent views or flows in separate capture
  histories, even when they share a screen. When the browser can be inspected,
  the agent checks access to the requested work before reporting it open.
- `hive status`, `hive plan install|remove`, `hive releases` and the dry run of
  `hive update` and `hive install` print a summary by default instead of output
  that grows with the installation, so each stays under 8 KB (about 2,000
  tokens). `status` prints a JSON object with per-host counts (`shared` for rows without a host) and the rows with a
  problem; `plan` prints the targets whose content changes, at most 40, with the
  voice change when there is one and the `Plan <id>` line; `releases` prints the
  newest 10 and every release in use, with the total on stderr; the dry run groups destinations by host root
  and lists the files that change. Migration: pass `--full` for the previous
  output (`hive status --full` is still a JSON array and `hive releases --full`
  lists every release; the `AGENTS.md` command that reads the deployed commit now
  uses it). `plan --out` saves the same plan either way.
- `hive view contract`, `hive view session get`, `hive view work list`,
  `hive models` and `hive doctor` also print a summary by default, each under
  8 KB (`doctor` under 4 KB). `view contract` prints the `--list` index and how
  to ask for `--operation`, `--for`, `--section` and `--full`; `session get`
  prints the header, the counts and the newest 10 events; `work list` items
  keep `work_id`, `key`, `title`, `state`, `session_version`, the binding's
  project and its state (`bound` or `missing`); `models` prints a line per host
  with its inherited-role count and each override, applied or not; `doctor`
  prints the CLIs section whole, a count of healthy entries per section and the
  entries with a problem, and keeps the Project section whole with `--project`.
  Migration: pass `--full` for the previous output (`view contract --full`,
  `view session get <id> --full`, `view work list --full`, `models --full`,
  `doctor --full`). Exit codes are unchanged. `session create` is unchanged.
- Scripts the agent runs print a short default output and keep the full one
  behind `--full`: `git_state.py` lists up to 20 commits ahead without author
  emails and only failing checks and unanswered comment bodies, each cut at 1,200
  characters, and only the reviews and comments that keep its output under
  8 KB, the newest open ones first, with `<list>_omitted` counting the rest;
  `extract_candidates.py` prints compact JSON with 25 rows per list;
  `plan_layout.py plan --out` prints counts and review rows instead of the
  table; `business_rules.py splice-description --out` leaves the description
  in the file; `go run ./tests/pilot --audit-session` prints counts and only
  the `fail` and `review` criteria. Pass `--full` to read the previous output
  of `git_state.py`, `extract_candidates.py` and `--audit-session`; the full
  output of `plan_layout.py` and `business_rules.py` is `--json` or the
  `--out` file.
  `AGENTS.md` now caps every such default at about 8 KB.
- A defect fix now also looks for the same missing guard, limit or check in
  the sibling fields, handlers and calls of the files it changes, such as the
  other inputs of a form when one input lacked a length limit, and its report
  says what it searched and how many instances it fixed or reported. Before,
  it searched only the cause's literal values and callers.
- A bug fix goes straight to the build when it is a small understood change,
  even if it touches a contract; it goes to a plan only when something in how
  to fix it is still for you to decide. A fix that changes stored data still
  goes through the plan. During the fix, a contract change asks you to choose
  between the cause and a workaround only when something outside the files
  the work changes relies on that contract, such as other code or the
  clients of a public API.
- The session audit reports `route_scope_line`: whether the route from
  research into a plan, a build or a design said its estimated scope before
  you chose it. A next-step block you answered with a reply that started the
  flow counts as that route whatever its options say.
- A plan continues into the build in the same turn, with no command to type,
  when your request asked for the change and named it, the plan came by Hive
  mode, no round of the plan is waiting for your answer and no prerequisite is
  missing; the summary says the build starts on its criteria and that a
  correction stops it. A request for a plan, a plan command you typed with no
  offer, or a message asking to stop before the build keeps the stop and the
  command.
- The plan now searches the name and callers of each contract, stored field,
  symbol or rule text the change alters before writing its tasks, and records
  each consumer it finds in a task's `Locations:`, or as read and unaffected
  with its search command. It also records what `git worktree list` and
  `git status` show, and turns a reviewer finding that names a failure the build
  can introduce or a consumer the plan missed into a criterion, a `Locations:`
  entry or a `Verification:` line.
- The round of fixes now fixes every confirmed finding that names a concrete
  failure scenario, or the project standard it violates, when the fix stays in
  files the change already changed and adds no task, dependency or effect,
  whatever its priority; findings from a bot after the push follow the same
  rule. Each finding the round does not fix ends in one destination: asked on
  its own in the cases that always asked, the one ticket proposal, or discarded
  with its reason when it is unconfirmed or has no failure scenario. The
  report no longer lists pending findings and counts them by destination,
  saying that none is open when none is asked or proposed.
- The review of a fix reports only regressions: defects the fix introduced,
  with a failure scenario, in its diff and the callers of what changed. A
  confirmed regression gets a local fix with its test, and nothing else that
  review returns is fixed, proposed or reviewed again, so the findings are
  finished without a further review to say so. A security finding with a
  failure scenario, a P0 or an exposed secret is still escalated at once.
- The session audit's `plan_without_build_route` gives `review` instead of
  `fail` when another flow starts in the turn of the plan stage's last
  assistant message, with no question card between them and no message
  naming the build command: the continuation into the build that the rule
  allows when the request asked for the change. `flow_entered_without_route`
  is unchanged.
- `create-prd` prints a requirement document as two PDFs instead of one long
  copy of its Markdown. The first groups the rules by theme and opens with what
  is left to decide; it can add a page with what each area still owes, by theme.
  The second holds the annexes: the codes of the rules that wait for each area,
  when that page is there, the cancelled rules, the source of each rule and the
  version history. No rule is left out of the two, and the address of a link
  prints after its text. Pages are Letter, or A4 on request. The Markdown does
  not change; its themes live in a `<name>.themes.json` beside it.
- `create-report` limits its rule against HTML status updates and handoffs to
  the chat: asking how the work is going is still answered as text. A status or
  delivery report you ask for as a document, or to give to someone, is now a
  printed PDF.

### Added

- `go run ./tooling/refresh` brings a maintainer's local installation to the
  landed base of a checkout. Without arguments it lists the commits the
  installed binary and the deployed content lack; with `--apply <commit>` it
  rebuilds the binary, moves it into place and deploys the content, and refuses
  when the base moved since the list.
- The `sharpen` skill, which runs only when you type its command or name it.
  It makes one task deeper instead of bigger before you send it: what a top
  practitioner of the task's field would do that you did not ask for, the raw
  sources they would start from, the methods and tools they would use, and
  what evidence beyond you and the agent would show the result right. Then it
  rewrites your request to ask for that, with each choice an experiment can
  settle tried with your approval and each preference left to you. It changes
  no file and starts none of the work. The idea comes from pstack's skill of
  the same name.

- The `jetbrains-inspect` skill, which runs only when you type its command or
  name it. It runs the code inspections of the JetBrains IDEs installed on a
  Mac, such as WebStorm or GoLand, with no IDE window open and a temporary copy
  of the IDE's settings. IntelliJ IDEA, Android Studio, GoLand and PyCharm open
  a copy-on-write clone of the repository. WebStorm and DataGrip open a project
  generated in the temporary folder, which reads the repository and leaves out
  the folders Git ignores (except `node_modules`), the secrets folders and the
  `.env*` and credential files. Neither the repository nor the IDE keeps any
  trace. Its script picks one installed IDE per technology of the uncommitted
  changes or of a named folder; with neither, it lists the folders it can
  inspect and the skill asks which. It prints a summary of at most 8 KB, which
  counts and leaves out the findings in files Git ignores, with the full report
  in a folder it names. Its own profile turns off grammar and spelling checks
  unless the project has one.
- `git_state.py commit` refuses a new file that Git ignores, even one already
  forced into the index, or that lies in `_support/workspace/`,
  `_support/evidence/` or a top-level `evidence/` folder that no `.gitignore`
  negation un-ignores, and says where such work material stays. Edits and
  deletions of files the repository already holds still pass. The `git-commit`
  leaf adds that no ignored path is staged, such as with `git add -f`.
- The session auditor gains two criteria for the browser windows a session
  shows. `visible_browser_outside_user_window` fails an `agent-browser`
  window opened on a session other than the user's `tryit-` one, a
  Playwright launch with a window, and a child's brief that tells it to open
  one. `checks_in_visible_browser` fails a capture or a viewport or device
  setting sent to a visible window, the user's included.
- A `monorepo` skill converts several repositories into one monorepo. Its
  script, `monorepo.py plan`, reads each origin without changing it and
  reports its ecosystems, packages, publication signals, tags, branches,
  uncommitted work, submodules, LFS, CI files and the secret names its CI
  uses, plus the package names, tags and dependency ranges that collide
  between repositories, the viability conditions it can answer, and the
  import commands: with Git history (`git filter-repo`, every tag prefixed
  `<name>-`) or as a copy with provenance. Its references set the import,
  the workspaces of pnpm, npm, Yarn, Go, uv and Dart/Flutter, CI by path
  with one aggregate required check, and the retirement of the origins,
  each effect on them asked in the effects round. The viability test of
  `project-layout/references/migrate.md` drops its fourth condition, that
  consolidating need no merge of Git history, since importing the history
  is now a choice of each conversion.

- A Go rule, `hive-core/principles/go.md`, read before writing or reviewing
  `.go` code. It holds only judgment that the compiler, `go vet`, `gofmt`
  and staticcheck cannot check (error context and `%w`, sentinels or error
  types, interfaces declared by their consumer, context and goroutine
  ownership, zero values, generics after the second type). A repository's
  linter and formatter configuration and contributing docs win over it, and
  so do the rules of its `CODING_STANDARDS.md` when it has one.
  The principles index and `hive-typescript` link it, and it keeps the same
  4,000-byte budget as `hive-typescript` (#553).

- `hive view restart` restarts the local viewer on the same port and state
  directory with the same access token, so tabs already open keep working
  without `hive view open`; `hive view stop` followed by `hive view start`
  still issues a new token. The viewer page retries a read that cannot reach
  the server for about four seconds before reporting it unreachable, and drops
  its token only on a 403 (#356).

- The status report of `hive-mode` (its ticket-status playbook) shows a
  stability line from the new `stability.py`: over the last 90 days of the base
  branch, how many integrations were reverted after merge and how many fix
  integrations reworked files another integration changed up to 7 days earlier,
  beside the same share for the previous 90 days. A merge, a squashed pull
  request or a run of direct commits pushed together counts as one integration.
  It reads only local Git history. Reverts whose target had not reached the
  base before their own integration, or that name no commit Git can find, are
  counted apart. `--full` lists each pair.
- `go run ./tests/pilot --audit-session` reports `gate_answers`: per kind of
  stop (delivery, review, security review, validation, effects, findings,
  decision, route, other), how many questions were asked, answered with an
  option and answered with the recommended one, and how long the user waited,
  counting question cards and the rounds and next-step blocks written in text.
  A wait is null when the transcript has no time per line, and `all_stops`
  counts each stop once. Grok 2.x transcripts carry no time per line, so their
  waits are always null, and Grok card answers are not read: they show as
  `answers_unread`, not as zero answers. `--audit-gates --host <host> <sessions…>` sums the
  sessions into one table (`--full` adds a row per session). `card_answers`
  stays as it was.
- The `audit-harness` skill has a prose pruning mode. It counts which guidance files Claude Code and Codex
  sessions opened (`guidance_reads.py`, over the new shared
  `transcripts.py`), classifies each claim of the agent prose, offers a pruning
  run as a costed effect and, through the new `budget` outcome, writes a byte
  budget with a CI step (`prose-budget.sh`, pasted inline) so the prose does not
  grow back. The skeleton that `audit-comments`, `audit-tests` and this mode share
  now lives in the `cleanup-audit` rule leaf, and the `hive-write-ledger` role
  serves the prose lanes too.
- The desktop viewer puts capture previews first and marks the current
  revision for each view or flow. Reviewers can keep an older capture open
  during updates and manage archived work from labeled controls.
- Form validation: a plan now settles each form field's limits (required,
  type, maximum length of every text, range and order between related fields),
  the server enforces the same values and names the field in its validation
  error, and the UX review judges five new measured checks of a form, such as
  an error shown at its field and a connection message only when no response
  arrived.
- The `deterministify` skill, adapted from Codely's agent-harness (MIT):
  only when you type its command or name it, it turns a repository's written
  and mined conventions into lint rules and tests with a baseline that only
  shrinks. It works on a branch of its own and makes one local commit per
  convention without asking the delivery question, even under `hold`; it
  pushes nothing.
- Claude Code question cards keep Hive's option labels. A user-scope install
  registers a `PreToolUse` hook for the question tool: when an option lacks its
  `A - ` letter, or a single choice does not mark its first option alone with
  `(★)`, the card is sent back to the agent with how to fix it before you see it.
  Run `hive update` and restart open sessions. Grok runs the same entry for its
  `ask_user_question`; that it denies there is not measured yet.
- `create-report` prints a quote, a short commercial proposal, a status or
  delivery report, an architecture document or an audit report as a PDF laid out
  for its type. It asks in one round for what is missing, and writes no PDF while
  a check of the printed result fails.
  You get the PDF, its content file, a message to send with it, the figures and
  dates in it that no source says, with where they come from, and the figures,
  codes and dates of the sources that it leaves out. When it cites the rules of a
  requirement document, you also get the ones that do not exist or were
  cancelled. It uses a Chromium-family browser already installed (131 or later
  for the page footer) and installs nothing. Pages are Letter, or A4 on request.
- Brand profiles for those documents. A profile in `~/.config/hive/brands/`,
  saved only when you accept it, puts your logo and colors on them. Without
  one, a document prints in neutral colors with the issuer's name.

### Removed

- `hive-build-backend`, `hive-build-infra` and `hive-write-tests`, merged
  into the new role `hive-build-code`, which writes server code, tests, CI
  and infrastructure configuration with every step of the three. An update
  removes the three roles from every host. Migration: a brief or project
  file that names one of them names `hive-build-code` instead; a model
  override set with `hive models set` on one of them no longer applies, so
  set it again on `hive-build-code`; the `ops` group of `hive models` no
  longer exists, so `--group ops` is refused.
- `create-prd`'s `scripts/render_pdf.py`, replaced by
  `create-report`'s `scripts/print_prd.py`, which takes the same Markdown file
  and the same `--browser`. Migration: `--out` now names a folder, since it
  writes two PDFs, and the page is Letter unless `--paper a4` is given.

### Fixed

- `hive view work` follows one session through several folders of the same
  project, such as a checkout and its worktrees. Opening a work again from a
  second folder used to leave a step that nothing could settle, and two of them
  blocked every new publication on the machine. The journal it writes has a new
  version that `hive` 0.10.2 and earlier cannot read (#698).
- The viewer's page is built with vite 8.3.8 and Rolldown 1.2.19, past
  CVE-2026-140097. The defect is in vite's development server, which an
  installed Hive does not run (#798).
- `git_state.py commit` makes the first commit of a new repository: it
  scanned the paths against `HEAD`, which does not exist before that commit,
  so it failed instead of committing.
- `git_state.py commit` reads an added line that starts with `++` as content
  instead of a file header, and refuses the commit when gitleaks times out or
  exits with an error, which it used to count as a clean scan.
- `git_state.py commit` scans for secrets what it adds to a file without a text
  diff, such as an image, a PDF or a path marked `-diff` in `.gitattributes`. It
  used to commit such a file without scanning it.
- `git_state.py commit` commits a new file with an accent or a quote in its name,
  which used to fail with `pathspec … did not match any files`.
- `git_state.py` and the `project-layout` planner read the history right when
  `log.showSignature` is on. They used to take what gpg prints for part of a
  commit or for the date of a folder.
- The guidance no longer mentions sbx sandboxes: the plan copy for a sandbox
  is gone from the plan record, the child brief and git-workflow.
- The close's branch cleanup no longer keeps a worktree only because Docker
  Desktop's VM still holds files a container once mounted from it: that VM
  keeps them open until Docker Desktop restarts. A worktree that a container,
  running or stopped, mounts stays pending as `container mounts worktree:
  <names>`, since Docker recreates a deleted mount source when the container
  starts, and the close asks whether to recreate a container the work did not
  start from the main checkout. A worktree another process holds is kept as
  before, and the reason now names each process and its ID.
- `hive view stop` and `hive view restart` no longer signal the process ID in
  `server.json`, which another process could reuse between the health check
  and the signal. They ask the viewer to stop through `POST /api/shutdown`,
  authenticated by the viewer token without a browser origin and naming that
  process ID, so a server that replaced it refuses; when the request fails,
  nothing is signalled. A viewer started by an earlier binary, which does not
  announce the endpoint, still gets SIGTERM (#356).
- `hive update --source` archives the commit without running the filter
  drivers, such as Git LFS, that the checkout's `.gitattributes` and Git
  configuration name, so no smudge or process command from the checkout runs
  and a failing required filter no longer stops the update. Its Git calls now
  stop after 2 minutes with `git timed out after 2m0s` instead of blocking.
- Printing a requirement document no longer reports a complete PDF as a failure
  under load. Headless Chrome made its own requests to Google hosts
  during a render, and its shutdown then waited on the network until Chrome's
  10-second teardown watchdog killed it with exit 2. The browser now sends
  every request to a closed local port and runs with component updates off, so
  it reaches no remote host unless a managed browser policy sets its proxy; a
  test reads the browser's network log and fails on any remote contact.
- `hive view work reconcile` reports `session_file_unreadable` when reading the
  tail of a Claude Code transcript larger than the read limit fails while it
  skips the cut first line, instead of reporting the session reconciled with no
  tasks. A tail with no complete line still reads as no tasks. The test that
  rejects unbounded line reads now also scans `integrations/` and rejects
  `ReadString` as well as `ReadBytes`; the installer's interactive prompt,
  which reads what a person types, is its one named exception.
- `project-layout` undo no longer stops with a traceback, nor moves a row back
  over or into what was created at its old path after apply. A move it cannot
  reverse, a folder it cannot recreate and a rewritten file it cannot write are
  reported as conflicts, the undo record is kept, and the rest is undone. A
  folder holding a row that stays, and the references to its new path, stay
  with it. The record marks each step undone, so running undo again once the
  conflict is cleared finishes only what is left, and the summary counts only
  what was undone.
- The Pi timeout tests and the `get-hive.sh` signal tests no longer fail under
  the load of the full `go test ./...`. The Pi tests run again with a longer
  deadline, up to 9.3 s in all, only when `child.pid` is missing after the
  timeout; the fake `mv` of the signal tests waits for a release file instead of
  exiting after a fixed second (#276).
- The `hive doctor` project test that checks the repository's files are left
  unchanged no longer fails under load. The test repositories of `tooling/cli`
  and `tests/pilot` turn off Git's automatic maintenance, which a commit (and,
  in `tests/pilot`, a push to a fixture remote) started in the background and
  which kept writing under `.git` while a test compared or removed the files,
  and their git no longer reads the developer's global Git configuration.
- The `hive view work` tests that kill a command mid-send no longer fail under
  load. Their test child sends `SIGKILL` to itself, which on macOS can return
  before the process ends, and the child went on to record the viewer's
  response; the child now blocks until the signal ends it. A child stopped at
  its deadline no longer counts as killed. `hive view work` itself is
  unchanged: its publisher journal was already written before each request.
- `get-hive.sh` refuses a redirect whose URL carries userinfo (`user@host`) on
  any hop, also on Linux, where curl 8.5 drops it from the final URL the script
  checked, and in an intermediate hop, which no `curl` reported. It now follows
  redirects one at a time and checks each hop's `Location` (HTTPS, an allowed
  host, no userinfo) before requesting it, at most 5 redirects, so a refused
  hop, including a disallowed host in the middle of the chain, never receives
  a request, nor userinfo sent as `Authorization: Basic` (#543).
- `hive view work sync` rejects a declaration that names a withdrawn task
  (`task_not_found`) or a task with no segment in the declared stage
  (`task_segment_not_found`) before it writes anything; it used to write the
  stage first.
- `hive view work sync` runs every step of a declaration first on a copy of the
  work in memory, with the checks the real step runs, and writes nothing when
  one rejects it. A blocked task moved without a resolution, a segment assigned
  to another producer (`segment_assignee_required`), a new task in a work with a
  plan (`confirmed_plan_revision_required`), the 100-task limit, and a stage end
  rejected with `lead_required`, `stage_start_required`,
  `previous_stage_only_for_reentry` or `active_stage_required` used to arrive
  after the stage, new tasks or earlier task moves were written; each keeps its
  code. A new task declared in a stage whose latest occurrence is finished,
  without `--previous-stage`, is now rejected with `active_stage_required`
  instead of being registered and failing the read-back with
  `readback_mismatch`. Rules only the viewer server applies, such as
  `reentry_binding_required` and event capacity, are still checked when the step
  is sent.
- `hive view work sync` with `--previous-stage`, a state that does not end the
  stage and `--close` now writes the new occurrence and completes it as it closes
  the work. It used to write the new occurrence and the task moves and then fail
  at the close with `previous_stage_only_for_reentry`, leaving the occurrence
  open: such a work is finished with `hive view work close`.
- Retrying a `hive view work sync --previous-stage <id> --close` whose process
  died after it wrote the new occurrence now goes on from that occurrence and
  closes the work, from the command line and from the queue. The retry used to
  fail with `previous_stage_only_for_reentry`, or with
  `explicit_stage_predecessor_required` once the close had completed the
  occurrence, and the queue dropped it as rejected, so the work never closed.
- Retrying a `hive view work stage --previous-stage <id> --state in_progress`
  whose process died after it wrote the new occurrence now answers `unchanged`
  while the latest occurrence follows `<id>`, is in progress and keeps the
  declared summary, whichever session wrote that occurrence. It used to fail with `previous_stage_only_for_reentry`. The
  retry is still rejected when that occurrence is in another state or ended,
  when another occurrence followed it, or when its summary differs.
- Retrying a `hive view work sync --previous-stage <id>` whose new occurrence
  is still active is now rejected with `previous_stage_only_for_reentry`, and
  writes nothing, when its `--summary` differs from the summary that
  occurrence holds, such as one edited after the first run, as
  `hive view work stage` does. It used to answer `updated` and write the
  declared `--summary` over the occurrence's. A retry without `--summary`, or
  with the summary the occurrence holds, still goes on from that occurrence.
- Retrying a `hive view work sync --previous-stage <id>` whose new occurrence
  already ended in the declared state is also rejected with
  `previous_stage_only_for_reentry`, and writes nothing, when its `--summary`
  differs from the summary that occurrence holds. It used to fail with
  `stage_start_required`. A session that is not the lead gets the rejection it
  got before, such as `lead_required`. As before, a queued `sync` rejected when
  sent sends none of its steps, its tasks and `--close` included: declare again
  what still applies.
- The close of a `hive view work sync` with `--previous-stage` records
  `Work completed` or `Work abandoned` as the closure's summary and result,
  instead of the declaration's `--reason`, which says why the stage reopened.
  Every other `sync --close` still records its `--reason`.
- `project-layout` undo no longer leaves an empty folder behind when a plan moved
  a folder and another row into a new subfolder of its destination: the folder
  apply created is removed wherever undoing the outer move carried it.
- The scripts that read an audited project's Git state (`local_instructions.py`,
  `check_layout.py`, `plan_layout.py`) no longer run a command the project's
  `core.fsmonitor` setting names, and the prose budget check rejects a budget of
  16 or more digits instead of passing the file.
- The `project-layout` planner no longer rewrites a path written after a git
  ref (`archive/<tag>:<path>` or `<commit>:<path>`). Replanning after a
  citation was repointed to the archive tag turned it into a path the tag does
  not hold; `verify` still reads those paths to report a ref that holds nothing.
- Grok Build 2.x (the unified channel) keeps its sessions under
  `~/.grok/agent-host/`, which Hive did not read. The harness audit and
  `hive time` now read those sessions next to the 1.0.x ones; `hive time` reports
  `partial` for a 2.x session, since it records no time per tool call, and the
  audit needs the `sqlite3` command to read tool results. The viewer finds a 2.x
  session by its ID. Grok's read-whole hook now also matches `Read`, the file tool
  of the Cursor preset (run `hive update` and restart Grok sessions). When
  `cursor-agent` runs Grok Build (`cursor-agent update --channel grok`),
  `hive doctor` and the CLIs view say so and that Hive reaches it through the Grok
  install, and the Cursor model list shows Grok's models.

## [0.10.2] - 2026-12-03

### Changed

- Codex's `/hooks` screen names Hive's `SessionStart` hook "Hive: add message
  formats as developer context and report session start". Codex skips the
  changed hook until you approve it again in `/hooks`.
- Each task of a plan file now has a `Risk:` line naming the risky category it
  touches, or `none`, and the build launches a separate task verifier only when
  that line names one. A plan written before the line existed is judged as
  before.
- The agent no longer reads a rule leaf again when a later step names it, if
  it already read that leaf whole since the last compaction. Before, only the
  leaves inside a flow's stage packet were exempt.
- A plan gets one reviewer, which applies the questions of each domain
  its tasks touch and runs at high effort on the hosts that set one
  (Claude Code, Codex, Pi), instead of one reviewer per domain; several
  reviewers run only when the tasks change files in two or more
  repositories, one per repository. Before a reviewer rereads a revised
  plan, the agent checks what the revision wrote (each step, section, ID,
  file line and size it names) and brings you any decision it took as an
  assumption that relaxes a rule or overrides yours.

- The UX review enlarges text to 200 % only when your project or the ticket declares an accessibility requirement, or you ask for that check, which the reviewer's brief then carries; the automated audit treats a viewport that blocks zoom the same way. It requires truncation with an ellipsis and the full value on hover only in an interface the user operates; in an email or a printed document a long value wraps and shows whole.

- Plan prepares project checks by inspection. It asks before running a trial whose outcome would decide between designs. Build checks any unresolved prerequisite at the first task that needs it.

- A token of your design system, such as HeroUI's or ReUI's, that a change uses in the role and on the surface the app's `DESIGN.md` «Token roles» or the design system's documentation gives it, and that exists before the change, carries that system's decision instead of being charged to the change: without a declared accessibility requirement, a library token's contrast is recorded as not applicable, like a library default, and a project token's is listed among the defects already there, like an earlier customization; with a declared requirement, both are listed as failing it.

- The UX review fixes by impact. Only UI defects of priority P2 or higher that the change introduced enter the round of fixes and fail the verdict; a P3 is listed and fixed when you name it. An accessibility finding is P2 or higher when someone using a keyboard, a screen reader, zoom or atypical color vision cannot complete the task, when text or a control the task needs falls below 3:1, or when it fails an accessibility requirement the project declares; a text contrast between 3:1 and 4.5:1 is otherwise P3. A difference from an approved example is at least P2. Desktop is captured at 1440 px, and also at the shell floor (1280 px with the sidebar expanded unless the project names another) when the change adds a screen, changes the app shell or adds or changes a row, toolbar, grid or table; the review measures layout at one desktop width, the shell floor when captured and 1440 px otherwise, from the elements' boxes, and judges a 1440 px capture beside the floor by eye for breaks that depend on the width, such as a changed column count or a wrapped label. An icon more than 0.5 px off its text line, or cards of one grid with different widths, is at least P2, fixed in the shared token, layout primitive or component rule rather than on one instance.

- Child roles end with a return sentence set by their access profile. Roles that only read or verify return a verdict or answer and one line per finding, criterion or capture, under about 400 words but never by dropping such a line; roles that build write the full report, with its commands and outputs, to a new file and reply in 15 lines or fewer with its path. Both put a secret exposure first. A brief that sets another shape or size takes precedence, and the consumers that need more than the default now say so in their briefs. The two owners and `hive-write-ledger` keep their earlier return.

- A plan summary names each external service the code starts calling, with its price. An approach that calls a paid service, or one reached only after a promotion, also names how it is tested locally, preferring a container image pinned by digest or a vendor binary over a fake written in the project, and what that stand-in leaves unproven, so its defects show up before a promotion. The plan reviewer reports an approach that leaves any of this out, and the plan template's `## Design` has a slot for it.

- Test audits can trace a slow CI check to the work that delays it and measure the effect of speeding up a suite.

- Compatibility plans for retiring public or persisted contracts now specify the evidence required for removal and identify consumers it leaves unverified.

- The full suite and the local CI jobs run once, right before each push (at
  the end of verify under `hold`), instead of at the end of every round of
  fixes and of the build. After each fix, only the tests of the edited
  packages and the checks a project assigns to the changed paths run. In real
  sessions from 2026-11-23 to 2026-11-29, the full suites run before the push
  found no failure outside the packages their round edited and took about half
  of all suite time.
- `run_check.py` remembers each passing check. The same command on an
  unchanged tree and environment is not run again: it shows the earlier log,
  filtered by the new call's `--tail` or `--grep`, unless `--fresh` is given.
  A copy of a check that is still running is refused with exit 75, naming its
  process and log. Its records hold only hashes.
- Create-design draws its frames on the Figma page that already holds the
  screen's siblings or the app's other screens, continuing that page's section
  numbering and direction (below the existing sections when they stack in a
  column), instead of on a new page named after the work. A new page, named
  after the app, appears only when the file has none for that app.
- A writing audit of the skills and references fixes the text that contradicted
  itself or its source. One rule now says where saved browser sign-in states
  live, in the secret location of the checkout the session works in or, for
  work across repositories, of the declared workspace. Three citations point
  at a section or step that exists. The 4 px grid rule of the diagram
  references and its examples agree. Long sentences that hid a list become
  lists, and soft words that decided an action, such as "relevant", name what
  they cover: the environment a reused check reads, the states a UI check
  exercises, 1 to 100 records for a targeted data update, P3 as a cosmetic or
  internal defect, and when the work follows no playbook. The rule against
  offering another provider's review lives whole in delivery-ask. Saved browser
  states have one home that names the workspace for work across repositories; a
  close still deletes only the states a work saved in its worktree.

### Added

- `go run ./tooling/checks <group>` runs this repository's check groups (text,
  skills, content, pilot, site, viewer and full) through `run_check.py`, so a
  passing group on an unchanged tree is reused; the «Checks by path» table of
  `AGENTS.md` names the groups instead of copying their commands.
- Harness audit checks that a repository with CI workflows keeps a table of
  checks by path in its `AGENTS.md` (HA-IF-20), and proposes its rows from the
  workflows' jobs with `checks_table.py`, so a fix reruns only the checks of
  the paths it changed.
- The session audit reads Codex commands with interpolated text and suites
  run through `run_check.py`, and a new criterion, `suite_output_without_helper`,
  flags a suite whose output is saved to a file without the helper.
- At a stop that asks you to validate an app with sign-in, the agent signs in
  for you: the desktop pane opens signed in when the password is a documented
  public local value, and otherwise, as in a terminal, the question offers
  **Open signed in**, a browser window per agent session that opens only when
  you pick it. Browser checks sign in once per account and reuse the saved
  state; `totp.py` prints a second factor's code from its key file.
- Codex sessions receive Hive's message formats as developer context: the
  `SessionStart` hook prints a short entry that names each format's parts and
  links its rule, when a main session starts, is cleared or is compacted.
- Comment audits and reviews keep caller obligations and observable guarantees
  beside documented public API declarations. The JavaScript and TypeScript
  comment lint recognizes documentation on configured public symbols.
- Before assessing, planning or building a ticket whose project, milestone,
  parent or epic holds other open tickets, the agent lists those tickets with
  one short query and opens only the few that match a capability the ticket
  needs. It reports a later ticket that owns such a capability and asks you
  whether to pull the work forward or defer it, a neighbor in progress on the
  same resource, and a capability no ticket owns. When a decision or the
  delivered change moves work between tickets of the project, it comments on
  the other ticket when the build starts, in the same turn for a decision
  taken during the build, or at the delivery point, without asking. It edits
  another ticket's description only when the option you chose names that edit.
- A breakdown puts a capability that several children need, such as sending
  email, in the first child that uses it and blocks the others by it. When you
  ask for phases, or the set has more than seven children, the phases become
  milestones of the tracker, and in Linear a project you name takes the
  parent's place. Milestones and labels are created only when the approved set
  lists them, and no project, initiative or state is ever created.
- A breakdown drafted from a requirement document whose rules carry codes is
  checked before its approval with `check_coverage.py`. Each child names the
  codes it covers in a `Covers:` line, and the check reports each rule no
  child covers, each rule several children cite, each code a child cites that
  the document lacks or cancelled, each line it cannot read, with the reason,
  and each child without a `Covers:` line.

- Infrastructure naming is a rule again. Before choosing or creating the name
  of an infrastructure resource or a repository, or when infrastructure code
  generates it, the agent looks for the names your project recorded, compares
  the generated names with them and reports each mismatch. A project with no
  recorded names is compared with the shape its existing resources share, or
  with `<project>-<component>-<environment>` when it has none, as a
  recommendation, and the names are recorded only if you agree. An existing
  resource keeps its name unless you ask for the rename. The rule applies in
  a plan, in a build without a plan and in the infrastructure and
  architecture roles.
- A new skill, `unslop`, edits a draft for its reader in the draft's own
  language, keeping its facts, identifiers, evidence and required format.
  Hive applies it to tickets, pull requests and their comments, commit
  messages, documentation, chat replies and progress updates, and you can ask
  for it on any draft. The writing patterns that lived in the prose rule now
  live in this skill.

### Fixed

- The viewer opens portrait and landscape captures without cropping them and
  resets the scroll position when you move to another capture.
- `hive apply --plan` reports the host hook notes, such as Codex asking to
  approve a new or changed hook in `/hooks`, as `hive update` does.
- A default of your component library is no longer reported as a finding or
  asked to you when it misses a WCAG threshold. When a change uses a library
  component as the library publishes it, such as its error color, the UX
  review records the checks of that value as not applicable, also when the
  automated accessibility audit flags it, and Verify drops such a finding if
  a reviewer still returns one. With an accessibility requirement declared
  by your project or the ticket, it is still listed with its priority. This
  restores the rule of 2026-10-25, whose explicit wording a later rewrite
  lost.

## [0.10.1] - 2026-11-25

### Changed

- `interactive` delivery stops for your validation only when the work has a
  surface: a changed screen, the text an interface shows or the steps of a
  flow, or human validation the project requires. Other work, such as a
  backend fix, continues to the push with one line saying so, and `automatic`
  is the recommended delivery for it. The Try it block gives a way to see the
  change as its users do and no longer offers a command that reruns a test.
  The recommended option is the first one in the delivery, review and
  validation cards. Observed in a Grok session of 2026-11-24 that stopped a
  backend-only fix to offer a test command.
- A round of decisions is asked once, in either channel: through the host's
  question card when it waits for the answer and takes a description per
  option, or in the message in full, never in both in the same turn. A choice
  asked as loose prose or a reply offer, such as "interactive or hold?", fails
  on every host and in every mode, Codex Default mode included, which replaces
  the rule that required the card alone. Observed in a Codex 0.172 Default-mode
  session of 2026-11-24 that asked the delivery in loose prose.
- A decision now reads `❓ **D<n>** - **<question?>**`, with option lines
  `A - (★) **Name**: effect` and a `➡️ A: reason` line; a card description
  starts with `> effect`. The `If you choose it:` and `I recommend` lines are
  gone. The delivery, review, security review and validation questions have
  literal templates in a new `questions/gate` leaf, and are called gate
  questions instead of session questions.
- The session auditor retires `text_round_without_card` and adds
  `round_text_and_card`, which fails a decision round written in text followed
  by a question card in the same turn. `prose_choice_without_card` judges on
  every host, and `decision_round_format` accepts the `❓` title.
- The language rule for names covers what it had lost. i18n keys, API and
  database names and the names a spec or plan introduces are written in
  English, and a new leaf, `hive-core/principles/naming-language.md`, says how
  to name, which regulatory terms stay as written and who acts on a name in
  another language. Plan reads it when a plan names a route, a key, a table, a
  field or a file, and its reviewer reports a name in another language. Verify
  applies it to the candidate before any review, with every review mechanism,
  where before only `hive-review-code` and `hive-verify-task` checked it.
  Observed in two Claude sessions of 2026-11-24 and 2026-11-25 that wrote
  route segments and i18n keys in Spanish in a new project.

## [0.10.0] - 2026-11-24

### Added

- The swarm mode, a hidden skill the user starts with its command or by naming
  it, coordinates two to four tickets in one session: a round 0 gives each
  ticket a verdict, then one `hive-ticket-owner` child per group of tickets
  researches, plans and builds in its own worktree, stopping after the plan
  and after the build; the main thread asks the decisions, verifies each
  group independently and publishes it on its own pull request. The new role
  writes its group's plan and commits locally in its assigned paths, and the
  execution record accepts it and a record in the coordinator's checkout.

- The swarm mode groups related tickets: round 0 proposes groups with their
  reason, and each group gets one owner, worktree, branch, change folder,
  verifier and pull request naming its tickets, so tickets that touch the same
  files are no longer split across owners. The plan stop compares each group's
  paths with the other groups'.

- `AGENTS.md` «Checks by path» assigns a narrower check to each path of this
  repository, so a fix to guidance text runs about 80 s of tests instead of
  the whole suite, which still runs once on the final candidate. The refresh
  steps read the deployed commit with `hive releases` instead of searching
  for it.

- `--audit-session` reports two new criteria: `full_suite_after_text_fix`, a
  whole-suite run repeated after a passing one with only text changed between
  them, and `review_rounds_per_candidate`, more than two code review rounds
  before a push, a merge or a new work item.

### Changed

- The `no-comments` review removes a comment that restates a rule the code,
  its tests or its configuration already express, even when it states only
  part of the rule, once the evidence names what expresses it; the comment is
  cut down to the part the code does not express, which is sorted on its own. `audit-comments`
  also writes a `## Comments` section in the audited repository's
  `AGENTS.md`: the lint and the paths it checks, where each fact goes
  instead of a comment, and the only comments that stay.

- A fix round whose paths all have an assigned check runs only those checks
  and reuses the candidate's passing suite. A second code review runs only
  when the fixes change code or a contract, and a review leaves out files the
  diff only moves. A plan gets one reread round while it is planned, and what
  survives goes to the user. A review mechanism the project guidance names is
  stated in one line instead of asked, and `hold` asks the delivery again when
  an earlier work item left uncommitted changes. A question card's
  `Situation:` line does not replace the text before the card.

- The `hive-write-ledger` role writes the ledger of each lane that
  `audit-comments` and `audit-tests` delegate. Those skills briefed
  `hive-research`, which renders read-only on most hosts and could not write
  the ledger; it keeps that access. A child whose only write is its own file
  in the host's temporary location now runs side by side with the others, as
  a read-only child does.

- The `audit-issues` skill audits a tracker's open tickets against the current
  code. It counts them and suggests a pass, gives each ticket a verdict with
  its evidence, proposes closing the false positives, duplicates and tickets
  already fixed, and groups the rest under parent tickets by root cause,
  domain or module so they are fixed together. It writes to the tracker only
  after one approval of the whole set, and a ticket someone else wrote gets a
  comment instead of a close. `hive-mode` routes ticket audits to it, and
  `create-issue` leaves them to it.

- The `audit-comments` skill audits the comments of a codebase or an area and
  removes them in batches. It files a ticket for each comment that excuses a
  shortcut, moves each decision a comment records to the project's decision
  record, and wires a lint that rejects new comments while the rest wait. The
  lint compares each changed file with its version at the Git base. The skill
  also estimates the lines a full cleanup sheds, and generates the project's
  own skill in `.agents/skills` with links in `.claude/skills`. Its
  JavaScript and TypeScript template parses with `@babel/parser`, since
  TypeScript 7 no longer exports its classic parser, and its suite runs with
  parser 8.1.2 and 7.29.14 (`npm ci --ignore-scripts --prefix
  tests/content/testdata/audit-comments`). It leaves vendored third-party
  code out of the audit by its path from the repository root, and the
  ratchet's `--same-code` rejects a batch that changes any tracked file under
  an excluded path, so that code stays inside the proof that a batch removed
  only comments.

- A project can list the third-party skills an agent must read, and when, in
  a `## Skills` section of its `AGENTS.md` (`audit-harness` rule HA-IF-19).
  `audit-harness/scripts/skill_registry.py check` compares that section with
  the skills installed in `.agents/skills`, `.claude/skills`, `.grok/skills`
  and `skills-lock.json`, for a repository or a declared workspace, and
  `propose` prints the official skill sources of the stack a repository's
  files show. Onboarding installs only the sources the user approves, through
  the `skills` CLI pinned to a commit. The main thread copies the lines that
  apply into each child's brief. Each Hive skill now ships
  `assets/hive-managed.json` so the check skips the skills Hive installed.
- `hive-build-mobile` implements mobile changes in the repository's stack
  (Flutter, Expo or React Native, Kotlin Multiplatform, native Android or
  iOS), reads the project's `## Skills` lines, and verifies on the device or
  emulator its brief assigns.

- The rule leaf `hive-rule-background-wait` restores the rule the skills
  rebuild dropped: a polling loop or background wait ends on every outcome,
  including output it does not recognize, has a deadline for the whole wait,
  and wakes the agent in 5- to 10-minute stretches when the host signals only
  on exit. `--audit-session` gains `unbounded_background_wait`, which fails a
  Claude Code or Grok background loop with `sleep` and no deadline.
- `integrations/agents` tests now cover the error paths of agent parsing,
  CRLF frontmatter, and the escaping of control characters in Codex TOML,
  which no test caught before.

- `--audit-session` gains `analysis_reply_block`, which fails a turn that
  ends an analysis with replies listed under italic labels, or with lettered
  options and no question heading, and says whether the report-endings rule
  was read. It also fails a turn that loaded `hive-mode` and ends a report of
  six or more lines with no reply block at all, unless that turn wrote a file
  or delivered work.
- The close brings the local base up to date: `cleanup_branches.py --apply`
  fetches the base and fast-forwards the main checkout's copy when it is on
  the base and no incoming file is changed, untracked or ignored there, and
  reports why it left the base otherwise (`base_update`).
- `--audit-session` reports `main_thread_cost`: the main thread's model calls,
  input tokens, compactions and tool calls, with reads of installed Hive
  skills and runs of their scripts, for Claude, Codex and Grok, without the
  children's usage.

- `hive-rule-checks/scripts/run_check.py` runs a check whose output is saved:
  it writes the whole output to a log under a 64 MiB cap, closes the log and
  only then shows its last lines, and exits with the check's own status. The
  checks leaf requires it, and the session auditor gains `self_feeding_log`,
  which fails a shell command whose trap or block reads the file the block
  redirects into, the pattern that once grew a local CI log to 1.53 TB.
- Agents take an open decision without asking when its recommended option
  wins with a consequence the others lack and none of six criteria holds:
  scope, a cheaper now against rework later, a business rule nothing names,
  something hard to reverse, a recommendation on an unverified fact, or a
  contradiction. They list each one, at most five, with the alternative
  discarded and how to reverse it, and the reply accepts the ones it does not
  correct. A chosen ticket's assessment is written in blocks: summary, a
  verdict naming each failed readiness check, proposed criteria, the decisions
  taken, and a card with only what the criteria send to the user. The session
  auditor gains `ticket_assessment_ending` and an informational count of cards
  answered with the recommended option.
- Explicit E2E coordination gives the coordinator responsibility for independent
  deliverables through the authorized endpoint. Assigned local owners may commit
  in their own branches and worktrees; independent verification binds each head,
  and the coordinator integrates and checks the units together. This mode does
  not require the user to be away and does not itself grant unattended authority.
- A project verification contract indexes existing launch, readiness, journey,
  evidence and cleanup capabilities. Structural validation does not execute the
  commands or establish that a feature works. Repeatable defect fixes record the
  enforcement mechanism and a negative check; reviews inventory weakened checks
  and assess each candidate against evidence.

- `project-layout` is a skill that holds a project's layout convention and
  applies it to a repository, a workspace or a monorepo, with or without Hive.
  The convention says where each document, script and data set belongs: code
  that every clone needs lives in the repository that owns it, never in
  `_support/`; a script run once against shared data stays in its session with
  its output and its revert; an operation's data goes in `_support/data/`; and
  an index lists what the project has, with a `Layout:` line for the homes a
  project keeps on purpose. A script climbs from disposable to internal tool
  only on evidence. Its check reports, with the correction, what does not
  follow the convention, and its cleanup and migration list every support and
  documentation folder by content, write the plan as a manifest and act only
  after you confirm. It prunes a current document only when a newer source
  contradicts it, never touches secrets, current specs, change records,
  decision records, worktrees, backups, dumps or operation data, and tags each
  repository's state before removing anything, so any file can be restored. It
  replaces Close's support maintenance reference and Close's layout reference,
  and takes over audit-harness's layout checks.
- `workspace-repo` is a skill that turns a workspace of several repositories
  into a coordinator repository, on your request: it versions the workspace's
  guidance, its repository table and its knowledge, keeps each repository an
  independent clone inside it that a search from the root still finds, and
  clones what a coordinator lists. It never creates a remote or pushes.
- Verification evidence is no longer kept in Git: it stays in the work's
  unversioned folder, the merged pull request is the record, and only
  measurements, rehearsals and reviews that later work reuses move into the
  documentation, with their figures, method, date and provenance.
- `create-prd` is a skill for writing requirement documents: a PRD for a module
  or feature whose rules each have a code, a priority, a state and a source, a
  document someone else wrote restructured without editing the original, an
  update with its author's answers, or its review against the code. It checks
  each version against a ready list, has a separate reviewer read it, never
  decides a business rule nobody decided, and freezes each approved version.
  The document lives in Notion, Google Docs or Claude Docs when the session
  can write there, otherwise as a Markdown file with a PDF. Research now sends
  a request for a requirement document to it, and a page joins the
  documentation site.
- Figma design groups everything it draws in named, numbered sections instead
  of leaving frames loose on the page: by default one for the pieces the work
  defines, one for reference material and one per user flow, or the grouping
  you ask for. It names the sections before drawing, regroups them when you
  reply, and never moves a frame that already existed without asking.
- `create-issue` is a skill for writing tracker tickets: one ticket of four
  types (story, bug, task or spike) checked against a fixed ready list, a parent
  ticket with children approved once as a set, or the check of a ticket that
  already exists. It searches every declared tracker first, asks at most three
  questions per round, and reads each ticket back after writing it. Research,
  Close and unattended work now follow it when a finding or separate topic
  becomes a ticket, and Plan treats a ticket's solution hint as a claim to
  verify. A ticket page joins the documentation site.
- Build fixes a defect at its cause: it names the cause before editing and
  fixes it there, in any module of the repository, with the smallest change.
  A guard, retry or fallback where the symptom showed is not a fix unless the
  contract allows that state or it comes from untrusted input. It asks you
  before a workaround when the cause needs a repository outside the project, a
  contract, stored data or a larger change, and marks and reports each
  workaround or incident mitigation that changes code, with a ticket proposed
  for the cause. Reuse no longer copies an existing workaround, the
  verification round fixes a defect at its cause, and the code review checks
  both. Build's stored-data and security rules moved to references of their
  own.
  Its placement planner sends each script, Terraform file and legacy folder
  under `_support/` to the same destination on every run, from who calls it:
  a package's `scripts/`, `scripts/ci/`, `scripts/hooks/`, `scripts/ops/` or
  `infra/`, reusing the folders a project already has. It rewrites the
  references to what it moves, lists the ones it cannot rewrite safely, and
  undoes exactly what it applied. Its check ignores dependency and build
  folders of every language and fails on code kept under `_support/`.
  An item you choose to keep stays where it is with `--keep`, with the
  tests beside it, and a committed `vendor/` library is never taken for
  one of your packages. A move that changes what a Docker build or a
  published package takes, through `.dockerignore`, `.gcloudignore`,
  `.vercelignore`, `.npmignore` or `.helmignore`, is reported, and its
  verification fails until that file is settled; files Git ignores that a
  move leaves behind are listed; and a reference you keep on purpose stays
  as it is with `--keep-ref`.

- Research audits a codebase when you ask for it, or for what to improve in
  it. It reads the project's check commands and decision records first,
  audits nine categories from the most changed files, opens every cited
  location before showing a finding, puts first what unblocks other fixes,
  ranks the rest by impact, confidence, effort and fix risk, lists ideas for
  the project's direction apart, and says what it did not audit. It runs your
  tests or a dependency audit only when you ask. Findings you reject are remembered per repository and not raised
  again while their code stays the same. The method is inspired by
  shadcn/improve.

- Figma design stage: one decision approves or corrects the completed set of
  screens, with applicable mobile frames ready; corrections return only the
  affected screens for approval while the others retain theirs.

- Design record: a `**Design library:**` field names the app's published Figma
  library, written only at the user's instruction. The Figma design stage draws
  with instances of that library's components and variables, defines its own
  pieces only for what the library lacks, and lists each such piece in the
  example's record as a candidate for the library.
- Figma design stage: the library binds even when `DESIGN.md` does not declare
  it. The stage draws with the library you name or share in the conversation,
  otherwise the declared one, otherwise the one it detects in your existing
  screens, their records or the file's enabled libraries. Before drawing it
  writes an inventory of the components those screens use and of what it
  searched in the library, and a work of several screens gets one screen drawn
  and reviewed before the rest.
- Figma design stage: each business rule a frame decides that nothing settled,
  such as whether a rejection needs a comment, is recorded and asked as a
  decision of its own beside the set's approval; minor ones are listed as
  assumptions, and a rule that adds a capability, changes shared data or
  settings, or changes a permission sends the work back to research. The UX
  reviewer looks for these rules on its own, and the plan takes the approved
  ones as decisions.
- «Local instructions» in the global guidance: agents read an untracked
  `HIVE.local.md` at the repository or workspace root and the machine file
  `~/.config/hive/HIVE.local.md` at session start, and record there, dated and
  without secret values, the facts a later session would run or check again:
  start commands and ports in the project's file, missing tools and cloud
  profiles in the machine file; never diagnoses, counts or momentary states.
- The `local-instructions` skill creates or prunes both files from what
  already worked in recent Claude Code and Codex sessions, after asking which
  facts to keep; its extraction script masks every value before printing.
- Figma design stage: for a new or rearranged screen whose composition is open,
  `hive-mode` recommends the optional `flow-figma-design` stage in its
  next-step block, also after assessing a ticket, when the host can write to
  Figma. The stage draws proposals as frames in the design file the app's
  `DESIGN.md` declares (or one you name), loads the design system first, warns
  of the manual steps in Figma, and has you pick or correct one. The approved
  example becomes the reference of the plan, the build's first view, the
  verification walk and the UX review. A request for the design itself runs the
  stage directly and is not reported as done before you approve it.
- Plans that touch a system outside the repository measure each external fact
  before the tasks, with a read-only command and its output (one read-only
  helper per system when there are two or more), and ask one decision per
  class of effect, with a spending ceiling, in the delivery round; `flow-deploy`
  does not ask again for what an approved class covers, and a production deployment
  keeps its own question.
- Unattended work states an amount for unforeseen spend when it starts: within
  it, a reversible effect that no answer covers can go ahead and is listed in
  the final report; with no amount it is zero and the effect is skipped and
  reported, as before.
- Business rules: each rule a work item adopts that its ticket and
  documentation did not state, whether it appears in research, the design, the
  plan, the build or the verification, is recorded in one list for that work,
  and a rule that replaces another keeps the earlier one as cancelled, with the
  reason. Hive writes those rules to the work's ticket without asking, when you
  approve a design example, when the build starts and at the close: a section
  of its own in the description, which leaves the rest of the text untouched,
  and a comment that says what was added and what was cancelled and why.
  Research now reads a ticket's comments.
- Figma design stage: a rule card beside each frame lists the business rules
  the frame does not say by itself, each with its origin: the specification, a
  decision, an assumption or still to decide. When the plan or the build later
  changes a rule on a card, the card is corrected and keeps the earlier rule as
  cancelled; a frame that a later decision contradicts is recorded and named at
  the close, not redrawn.

- Hygiene is offered only once 10 or more change folders wait for their
  archive. Below that, the close footer, a close report's **Next** and the
  session's last message leave out the hygiene reply and the pending archives,
  so a first close no longer reads as work left half done. The status report
  still gives the count at any size and adds the hygiene reply from 10. The
  rule lives in `close-hygiene` «When to offer hygiene».

- Rule leaves, principle leaves, playbooks and skill references share one
  24,000-byte limit, the one stage packets already have. The 4,000, 7,000 and
  9,000-byte leaf limits, the leaf exception list and the 7,000-byte playbook
  limit are gone, and references move from 16,000 bytes. A leaf a stage
  packet holds still fits that packet's 24,000 bytes, and the language leaf
  `hive-typescript` keeps its 4,000-byte budget. A `SKILL.md` keeps
  16,000 bytes, since Claude Code keeps only the first 5,000 tokens of an
  invoked skill after compaction. `audit-harness` HA-SK-02 now allows a
  reference up to 24,000 bytes. A failing size test names what to move.

- Hive's guidance is now written for Claude Opus 5.5 and OpenAI gpt-6.2-sol.
  Failures observed one tier above (Fable 5.2, gpt-6.2-astra), one tier below
  (Sonnet 5.5, gpt-6.1-terra) and on Grok 4.7 count toward corrections; Haiku,
  Luna, flash-class models and superseded versions no longer do. The user's
  decision may now rest on a writing-target vendor's prompting guidance to
  relax or remove a rule.
- The distributed guidance was pruned for those models: restatements,
  tautologies, generic engineering advice, scaffolding and verbose wording
  left the rule leaves, the skills and the roles, while authorization,
  secrets, irreversible effects, preservation and the rules frontier models
  do not follow unprompted stay. The playbooks `investigate`, `bugfix`,
  `feature`, `hotfix`, `infra-ci`, `pr-review-deploy` and `deliverable` are now
  rows of the `hive-mode` table, and the remaining playbooks no longer repeat
  the report row `flow-close` picks. Role names and profiles are unchanged.

- In a project whose lint bans comments, the `no-comments` review moves a
  comment it would keep to the project's decision record, and an accepted
  workaround carries a one-line marker, `workaround:` and its ticket, that
  `no-comments` defines and `defect-fix` and `suppression-review` link.
- A cleanup of the rule leaves removes dangling and circular references and
  conflicting wordings, so each rule has one home and the other places link it.
  The merge of a pull request the work did not write is now set in `merge-gate`,
  the close record of `flow-close` lists the steps that wait for an answer, and
  `flow-close` updates the ticket's worklog through the time reference. `flow-build`
  and `flow-verify` read the checkpoint's `Playbook` record at entry, and the flows
  link `git-workflow`, `scope-changes`, `project-settings` and `reasons-and-blockers`
  at the step where each applies. The security-boundaries leaf lists eight topics
  (untrusted input, permissions, process execution, data exposure, authentication,
  secrets, cryptography, dependencies), and the security reviewer and the build link
  it instead of listing them. `flow-verify` no longer preloads the project
  verification leaf, and `flow-build` no longer preloads the stored-data and
  security leaves; each is read under its condition. The reviewer brief keeps
  what every verify needs, and the briefs for drawn frames and for another person's
  design moved to `create-design`. `host-session-identity` moved to
  `hive-core/ui/viewer/`.
- Repository guidance fixes the evidence for relaxing or removing a rule (a
  comparison of real sessions with `--audit-session`, or the rule's own reason
  verified as no longer holding) and limits "never" and "always" to invariants in
  text that is written or edited. Two content tests detect a citation of a
  section or step that does not exist and a stage-packet line that differs from
  its manifest.
- The global guidance keeps only invariants for three rules and moves their
  procedure to the leaf read at that moment. The list of what a close may clean up
  is the new `close-cleanup` leaf; the definitions of a mechanical change, a small
  understood change and an operational task are the new `proportionality` leaf;
  the external-project procedure is a section of `scope-changes`. `global.md` goes
  from 28,000 B to under 26,000 B.
- Outside its home, a rule is cited only by its moment and a link, anchored to
  the exact section when needed, never restated. About 50 partial restatements in
  the global guidance, skills, roles and rule leaves became such citations, and the
  copies that disagreed with their home now follow it. The global guidance keeps
  one invariant line for questions and routes and groups the «Rule leaves» index
  under one heading per domain, with the verify-current-state principle listed.
- A commit the work did not make that appears after its last push, such as a
  bot's autofix, is named and asked about before the merge or the `ready` stop.
- With a `Completion` key, a ticket moves after a deployment only when the
  functional walk observed its criteria; without a walk it moves and the report
  names it as not walked.
- The rule leaves of `hive-core` live in one folder per domain (`messages`,
  `git`, `plan`, `build`, `delegation`, `ui`, `review`, `business`, `close`,
  `local`, `tracker`), in place of the single `references/` folder, and the
  nine code principles and their index move into the same skill as the
  `principles/` domain. `hive-core/assets/domains.json` lists the domains: the
  manager installs, validates and links only the folders it lists, and rejects
  a release whose manifest is malformed or whose files sit in an unlisted
  folder. The `hive-principle-*` skills no longer exist, so the update retires
  them and the old `references/` files. `hive-typescript` stays a visible
  skill. The text of each leaf is unchanged except its links. This is a minor
  version change: it removes skills and moves every installed leaf path.
  Sessions opened before the update keep the old paths in their loaded
  guidance and must restart. Rebuild the manager binary before deploying the
  content, because an older binary cannot read the state it records.
- Nothing is written to a change folder after its merge. `tasks.py checkpoint`
  and `done` exit 1 without writing once the folder is on `origin/<base>` with
  every task done and nothing uncommitted beyond its checkpoint, from any
  checkout; the close keeps its checkpoint with `checkpoint --out <file>` in
  the host's temporary location, and `versioned` gives the `git -C <checkout>
  restore` for a `tasks.md` whose only change is its checkpoint and names, without
  restoring, the folder's edits left in other worktrees.
  The archive stays in the hygiene batch.
- At the merge, `flow-close` now cleans up before its report: the merged
  branch and its clean worktree, earlier merged branches, processes,
  temporaries, and the verification material the ticket's attachment list or
  the merged pull request body holds. Only what needs the user waits for the
  footer's Close reply. The support-material step asks nothing and never
  commits or archives; the hygiene batch archives change folders only. The end
  of the session after a close runs what is pending without a second report.
  `cleanup_branches.py` reports full clones left under worktree folders as
  `stray_clones`, and `--audit-session` fails `close_before_branch_cleanup` and
  `merged_branch_deleted` when a close reports first or a session ends with the
  work's merged branch left.

- The 60 rule leaves moved from one skill folder each, `content/skills/hive-rule-<name>/SKILL.md`,
  into one hidden skill, `hive-core`: a leaf is now
  `content/skills/hive-core/references/<name>.md` without frontmatter, its own
  references are in `references/<name>/` and its scripts in `scripts/<name>/`
  (`checks/run_check.py`, `trackers/jira_rest.py`, `trackers/work_time.py`). A host
  lists one rule skill instead of 60, and the «Rule leaves» index of the global
  guidance stays the only router. Updating retires the `hive-rule-*` folders.
  Pull-request links and local notes that name an old path need the new one.
- Eight flows read a stage packet at entry: `hive-mode`, `flow-plan`,
  `flow-build`, `flow-verify` (one at entry and one at its reviews), `flow-close`,
  `git-workflow`, `flow-deploy` and `unattended-delegation`. A flow's
  `assets/stage.json` lists the leaves of each packet, and the manager writes
  `<flow>/<key>.md` at install time with one heading per leaf and an end line.
  The plan/build route declares 24 file reads instead of 39. A missing packet
  falls back to the linked leaves, and a hand-written `stage*.md` in a skill is
  rejected. `--audit-session` counts a packet read as a read of its leaves only
  when the result holds every heading and the end line.
- The checkpoint records the stage packets a flow read and the code principles
  that changed a decision: `tasks.py checkpoint --rules` writes `- Rules:`,
  `--principles` adds names to `- Principles:`, and `check_change.py` rejects a
  malformed line. After a compaction the agent reads the checkpoint, the
  `HIVE.local.md` files, the packets that line names and its extra leaves, then
  memory. Close takes the principles line from the checkpoint before removing it.
- Seven flows name the reply that ends them in one `Reply:` line, which links the
  row of `report-endings` or `close-report` and adds only what the row lacks.
- Reporting has two homes. `hive-rule-close-report` holds the final report with
  one row per variant (close at the completion point, pull request left open,
  deployment, `hold`, pause) and the findings round of the close;
  `hive-rule-report-endings` holds how every message ends, the close footer and
  the same-turn continuations. `flow-close` step 6 writes the only final report
  of a work item: `git-workflow` and `flow-deploy` hand it what they observed,
  `flow-build` hands it the line of code principles that changed a decision,
  and `unattended-delegation` summarizes the session and links each close's
  report. A close ends as its `hive-rule-close-modes` row sets, not always with
  the footer. Each `hive-mode` playbook names its rows, and `hive-rule-close-hygiene`
  covers steps 4, 5 and 7 only. `hive-rule-report-endings` has a 9,000-byte limit
  and the plan/build reading-footprint test a second allowance of 9,230 bytes.

- A plan whose tasks touch two or more of server, client, guidance,
  infrastructure or a data-entry screen gets one `hive-review-plan` per
  domain, up to three, launched together (`flow-plan/references/plan-review.md`).
  A revision is reread by the same reviewer through a follow-up message, and
  with several reviewers only by those whose domain it touched. Other plans
  keep one reviewer.
- A plan runs each command a task's `Verification:` line names once on the
  base before its review, in parallel when the commands share no database,
  port, lock or output directory, and records the result in its verified
  context. A command over 5 minutes runs only in its shortest form, and one
  that would change tracked files or a shared resource is written as
  `not measured`. A revision reruns a command it changes, and the plan
  reviewer reports a command with no line (`flow-plan` step 3).
- The close no longer archives a change folder or commits the support items
  the user keeps in Git: it records them under `archive-pending/<change-id>`
  and discards checkpoint-only edits. A hygiene request archives every folder
  still under `changes/` on the base, in the order each reached it, and applies
  the recorded support actions in one delivery, asking only the delivery
  question when none is in force (`flow-close/references/batch-archive.md`).
  This replaces one archive pull request per work. Plans and the planless
  spec-delta path read the pending deltas, and the status report counts the
  pending archives. Specs in another repository keep archiving at the close.

- In `--audit-session`, `merged_branch_deleted` fails only when a close report
  follows the last merge with no branch deletion; a session still open, such
  as one in the middle of a promotion, now reads as review.
- `flow-figma-design` and `hive-ui-criteria` are now one skill, `create-design`,
  with four entries: draw a screen, correct frames, review an existing design
  (a Figma link or an image, drawing nothing) and create or refresh `DESIGN.md`.
  A mobile-only app is drawn once at 440 px, a yes to recording the Figma file
  or library stays pending for the plan to write, and the site page moves from
  `flows/figma-design/` to `flows/create-design/`, which redirects.

- The `integrations/agents` tests were audited: 17 tests that repeated a
  contract another test already proves were removed or folded into it, and 5
  that passed with the guarded code broken now check that code. Each change
  is proven by a mutation recorded in the change folder's `ledger.md`.

- Codex's execution, reasoning and verifier roles run `gpt-6.2-sol`, and the
  Grok verifier runs `grok-4.7`. The model floor keeps `gpt-6.1-sol` and
  `grok-4.6` outside the writing target.
- An acceptance criterion whose observation reads data, such as a count, a
  total, records or a generated file, names the expected value and a source
  that does not run the code under test, such as the seed or a database
  query, and the walk closes it only when the two match.
- A plan that changes a behavior an existing spec describes writes a change
  folder, whose spec delta the close merges, instead of editing the spec
  directly, which the spec-delta test rejects for any requirement that already
  has an archived delta. A change built without a plan does the same, writing
  its change folder from Plan's templates without a plan review.
- Build's first rendered view of a screen change lives in
  `flow-build/references/first-view.md`, read from step 4, which frees room
  in the plan and build reading for the failing-check and «Proportionality»
  pointers it had dropped.
- A user's grant to merge with `--admin` lasts the session for the work's pull
  requests whose required checks passed, or whose base requires none, and lifts a reviewer's hold whose
  approval is on an earlier commit; it never covers the production branch, a
  direct push, a promotion-path deviation, a requested reviewer or requested
  changes.

- `hive-mode` replaces `flow-research`, and `/flow-research` is gone. It
  settles what the work is, picks at most one of 13 playbooks for its kind,
  such as `bugfix`, `ui-change` or `deliverable`, and sends the work to
  `flow-build` or `flow-plan`. It edits no file. The plan records the
  playbook in its `Playbook` field.
- The rules that applied only at one moment moved out of the global guidance
  and the flow skills into 61 hidden rule leaves, `hive-rule-*`. The global
  guidance keeps the invariants and an index that names when to read each
  leaf. A host does not list the leaves as skills; Codex gets an
  `agents/openai.yaml` that turns off their implicit invocation.
- Eight hidden code principles, `hive-principle-*`, and the visible
  `hive-typescript` skill for `.ts` and `.tsx` files. Build and code review
  name the principles that changed a decision.
- Verify reads the no-comments, blast-radius and prose leaves before any
  review, and offers an adversarial review as its own yes or no decision per
  work item.
- Unattended and E2E work log each decision and external effect, with how to
  undo it, in `decisions.tsv` under the work's folder in `workspace/`.
- A plan can split its tasks into delivery units under `## Delivery units`
  in `tasks.md`, each with its unit, live and performance checks.
- A pause records what no file holds yet with `tasks.py checkpoint
  --unwritten` instead of a `wip:` commit.
- Close asks about a work's own support material with what it would delete
  first, each file with its size and reason and the total, and names old
  versioned material it finds, such as an `evidence/` folder, in one line
  with the `project-layout` command instead of acting on it. Cleaning up
  material earlier work left moved from Close to `project-layout`.
- Research offers the Figma design stage only when your project's Figma file is
  known: you named it in the conversation, your app's `DESIGN.md` declares it,
  or the project's memory records it. The offer names that file and passes its
  link in the command. Without a known file the work goes to the plan with text
  sketches, as it does without a Figma connection.

- `HIVE.local.md`: an entry is now one line of at most 200 characters that
  says what the machine or the project has, lacks, uses or needs, or a limitation of
  a tool with its workaround, with the date it was verified. Steps and commands
  that do not fit go to persistent memory under `local/<slug>`, in the file's
  project or in the project `hive-machine` for the machine file, and the line
  ends with its pointer; without Engram the line stands alone. Events, the
  state of a work item and facts the repository states are not recorded there,
  and a user's instruction is saved as a decision with one line for what it
  constrains. The cap drops from 100 to 50 lines per file, and the
  `local-instructions` skill, when it curates, proposes for each existing
  entry to keep, split, relocate or retire it.
- Figma design stage: when the Figma file or the library is not declared, or
  `DESIGN.md` declares another one, it asks once whether to record them and, on a yes, writes those two fields in
  the app's `DESIGN.md` itself, shows the change and delivers it at once,
  instead of leaving the write to a plan. It is the one repository file the
  stage edits; without a `DESIGN.md` the entry stays pending.
- `hive-review-ux` runs on the `reasoning` profile instead of `focused`: Opus
  at high effort on Claude and GPT-6.1 Sol at high effort on Codex, for design
  frames and built screens alike, so a UX review takes longer and uses more
  quota. For design frames it also reads each sibling screen's image, checks
  the pieces against the bound library and the inventory, and does not pass
  while a comparison it could run was not run.
- A round of decisions larger than the host's question card, such as more than
  three on Codex, is asked whole in consecutive cards with no message between
  them, instead of listing the rest in the text and asking them again later.

- `flow-figma-design` draws one example per screen that follows the app's
  existing screens and recorded decisions, and alternatives only for a screen
  the user names. The main thread draws by script from shared pieces on the
  tool's automatic layout instead of a child, records the frames as under
  review, and has `hive-review-ux`, which gains a design-file frames mode,
  review them before the user sees them. Research recommends the stage for
  every new screen when the host can write to Figma, and a convention the user
  sets while correcting an example can be recorded in `DESIGN.md`.
- Raise the minimum Go toolchain to 1.27.4, incorporating the upstream
  security and bug fixes, and align the source-build documentation and
  standard-library license notices.

- Verify checks mobile only at the iPhone width of 440 × 956 CSS px, plus any
  narrower width the project or the ticket names; it no longer loads changed
  regions at 320 px, even when the project declares an accessibility
  requirement, and its reflow floor no longer establishes WCAG 1.4.10.

- A decision the agent asks now carries a `Situation:` line, an
  `If you choose it:` line under each option and an `I recommend` line, and
  the round says how many decisions are still to come. Each acceptance criterion
  ends with `Observed in: <place>`, where its real effect shows: a check
  against a mock, a stub, an emulation or a dry run supports a task but does
  not close the criterion, and a criterion whose place a stage has not reached,
  such as a deployed environment, is reported as not verified. The plan
  coherence check reports a criterion without the marker.
- Reuse before writing now reuses existing code only when it is a sound
  base. Code that is a workaround, breaks the repository's standards, needs a
  flag only the new code turns on, or duplicates logic that diverges is not
  copied or extended: the build fixes it first when the fix is small, and
  otherwise the plan offers that fix as an approach or the build asks before
  building on it. The code reviewer flags new code that copies or extends such
  a base.

### Removed

- `hive-build-kmp`, replaced by `hive-build-mobile`. An update removes it
  from every host. A model override set with `hive models set` on
  `hive-build-kmp` no longer applies; set it again on `hive-build-mobile`.
- The rule leaves `hive-rule-next-step-block` and `hive-rule-close-footer`: their
  text moved to `hive-rule-report-endings` and `hive-rule-close-report`.
  Installed copies disappear on `hive update`; restart open sessions.

- The skill catalogue goes from 20 to 13 skills. Seven skills that sessions
  rarely loaded, or never invoked by name, become references or modes of the
  skill that already runs that work, so their descriptions no longer load in
  every session. Their procedures do not change. The next `hive update`
  removes the old skills from each host it installs; a project-scope install
  keeps them until that project is reinstalled.
  - `flow-walkthrough` → the walkthrough reference of `flow-verify`, which also
    answers a walkthrough or demo you ask for.
  - `flow-status` → the `ticket-status` playbook of `hive-mode`: ask for the
    status or what comes next; `/flow-status` is gone.
  - `security-advisory` → the `dependency-security` playbook of `hive-mode`.
  - `local-instructions` → the local instructions mode of `audit-harness`.
  - `engram-init-workspace` → the Engram workspace mode of `audit-harness`,
    still only on explicit request.
  - `workspace-conventions` → the support maintenance reference of
    `flow-close`, with `artifact-layout.md`, `archive.md` and the archive
    helper.
  - `starlight-docs-site` → the docs-site mode of `create-report`, with its
    assets under `assets/starlight/`.
- `flow-report` is renamed `create-report`, next to `create-issue` and
  `create-prd`: each skill that makes a deliverable starts with `create-`.
  Type `/create-report`; `/flow-report` is gone. Reports that opt in to
  external assets keep the `flow-report-assets` meta tag, so existing reports
  pass the checker unchanged.
- `harness-audit` is renamed `audit-harness` and `test-audit` is renamed
  `audit-tests`, next to the new `audit-comments`: each skill that audits
  starts with `audit-`, so the three sort together. Type `/audit-harness` and
  `/audit-tests`; `/harness-audit` and `/test-audit` are gone. The next
  `hive update` removes the old folders from each host.

### Migration

- Change folders in progress receive the new coherence-check finding the next
  time their plan is revised: add `Observed in:` to each active criterion. A
  criterion without the marker is still verified through its real path. Archived change
  folders are not checked and need no edit.

### Fixed

- `get-hive.sh` requires `gzip` before any request. GNU tar runs it to read
  the package, so on a Linux host without `gzip` the installer used to fail
  at the archive check with a message that did not name the missing tool.
- The viewer reads a state file again when an atomic replace lands between
  its open and its stat. Concurrent first registrations on Linux failed with
  `invalid_storage` (issue #545).
- Guidance now delegates supported mechanical checks to the existing validators
  instead of repeating their recipes, while retaining required inputs, permissions,
  preservation rules, semantic review and handling for unsupported cases.

- Agents no longer give a rule as the reason for what they did, skipped, ask
  or stop for, such as "the flow-build rule requires it": wherever a
  message gives a reason, it is the effect on you or your work. Until now this
  held only for a decision's recommendation line. An instruction you or your
  project wrote, such as your `AGENTS.md`, can still be named as the reason
  with what it changes in the work; commands and skill names are written as
  before.
- Seven rules that gave two readings of the same moment now give one. A human
  reviewer's pending approval holds the merge in every delivery mode: the
  agent stops with the pull request open and reports the merge as pending. Under unattended
  delegation, adding test infrastructure, opening a finding's ticket and the
  close's support-material decision take the recommended option, within that
  mode's limits, and the end report presents each one. A blocking finding and
  a P1 finding are the same thing. A close that defers no step still asks the
  support-material decision. Plan continues into build without a reply only
  when the user asked for it beforehand or unattended delegation is active. A
  mechanical change under `interactive` still stops before the push. A fix-now
  answer that is not a small understood change goes to `flow-plan`.

- Codex's generated `SessionEnd` hook uses its supported 3-second timeout,
  removing the startup clamping warning on new installs and updates.

- Viewer status labels render a single Badge without a second bordered container.

- Verify reads each check's result from its exit status, keeping it with
  the filtering command or a saved output file, and a round of fixes reruns the
  edited packages' tests, each failing test and each failing non-test check
  after each fix, and the affected checks once, after the round's last fix.
- After a merge or a push to the base, the wait for its CI runs in the
  background while the close proceeds, on hosts that report a background
  command's exit; the close leaves it running and its report names it.

- Removed worktrees retain their navigation group when an available registered
  source of the same stored project identity supplies one unambiguous explicit
  name. Historical sources and records remain unchanged; missing or conflicting
  witnesses keep the fallback and diagnostic.

## [0.9.0] - 2026-11-05

### Fixed

- Evidence publication respects its explicitly requested stage and preserves
  immutable capture metadata by rejecting contradictory viewport/theme labels
  when identical image bytes are reused.

### Migration

- Users of 0.8.0 and earlier must run the new installer once. It registers
  `~/.local/bin/hive` without editing PATH or overwriting an unowned command.
  Update old aliases or invoke that path directly. Afterwards `hive update`
  updates the binary and registered integrations together. Start new host
  sessions after updating; a running viewer is not restarted automatically.

### Added

- Release installations can migrate once with the updated installer
  and then use `hive update` to update the manager and registered integrations
  together. `--version` selects an exact compatible version, `--dry-run` leaves
  no persistent package, and `--out` saves a plan for offline application.
  Packages and a stable `~/.local/bin/hive` command support recovery across the
  core commit boundary; source updates remain explicit and do not replace the
  manager. Available in compatible 0.9.0-or-newer packages.

- Close now merges a change folder's deltas into the specs with a script,
  `flow-close/scripts/apply_deltas.py`, instead of by hand. It previews each
  operation and the archive target by default and writes only with `--apply`,
  which also marks the proposal completed and moves the folder to the archive.
  It refuses, writing nothing, a MODIFIED requirement the spec lacks, an ADDED
  one already present with other text, a requirement listed twice, and an
  existing archive target; a scenario a change drops is listed in the report,
  not blocked. Replaying two real archived changes reproduced their specs
  exactly.

- A change folder is now checked for coherence. `flow-plan` ships
  `scripts/check_change.py`, which reports acceptance criteria no task closes,
  `Closes:` lines naming criteria that do not exist, mentions of a decision or
  criterion that a `Replaces:` or `Retired:` marker superseded, and, with
  `--archive`, unchecked task boxes. The plan runs it before its review, a new
  «Revise a plan in progress» procedure updates every place a revision touches
  and has the plan reviewer look once more when a criterion or the delta
  changed, Build ticks each finished task's boxes, and Close runs the check
  before archiving, asking before it archives a folder with unchecked boxes
  (an unattended close leaves it pending). An audit of the archive found 5 of 14
  changes revised mid-work with a stale proposal, design or tasks, and 9 of 134
  archived changes with unchecked boxes.

- A `hive-ui-criteria` skill gives design, build and review work criteria for
  screens that never override the project's own design system. It detects the
  component library, its installed version (from the lockfile, not the manifest
  range) and its customization layer in any project, and keeps them in a
  `DESIGN.md` at the root of the app that owns the UI. The plan loads it in its
  UI decisions and, when the file is missing or out of date, adds a task that
  writes or refreshes it; outside a plan it is written only when you ask. The
  UX review reads the file and reports as defects, when the change introduced
  them, the checks the skill marks as measured: accessibility minimums, the
  states of searches and lists, button and error texts, and extreme cases. An
  unmodified library default that fails one of them goes to the defects that
  were already there, with its priority when the project declares an
  accessibility requirement; a decision recorded in the file is not a
  deviation, but never excuses an accessibility minimum in what the change
  builds. When the mobile viewport applies or the project declares an
  accessibility requirement, the review also loads the changed regions at a
  320 px width to check reflow. The methodology is inspired by Impeccable
  (Paul Bakaus, Apache-2.0) and the file follows the Google Labs DESIGN.md
  format.

- The viewer takes fewer publication commands per session. The agent declares
  each stage change once with `hive view work sync` (state, reason and task
  states in one call; a build without a plan takes `open`, `sync`, `evidence`,
  `close`), passes no host or session identity because the binary resolves it,
  and gets `queued` instead of a failure while the viewer is stopped; the next
  command or hook run sends the queue in order. A user-scope install registers a
  silent `hive hook` in each host (Claude Code `settings.json`, Codex
  `hooks.json`, Cursor `hooks.json`, a second Grok hook file, an OpenCode event
  plugin and a Pi extension) that reports session start, activity, end and, in
  Claude Code and OpenCode, the native task list to a new `POST /api/host-events`
  endpoint, shown as from the host, with the work's last host activity. Hive
  edits the shared JSON files entry by entry with a backup and writes no Codex
  trust: approve the hook in `/hooks`. Timeline revision 3 needs the CLI, viewer
  and server updated together and the viewer reloaded. Every user-scope install
  now needs a built `hive` binary, not `go run`. Cursor's hooks are verified
  only in the installed code.

- Every action the viewer's browser offers has a command: `hive view work
  rename`, `archive`, `restore`, `pin`, `unpin`, `recover` (reassign the lead to
  a pending join request, with a reason) and `delete` (with `--confirm` set to
  the work ID). They act as the local viewer with a declared `origin: cli`, kept
  in the action's audit, check the viewer's `local_actions_cli` capability before
  sending, and an agent runs them only when the user asks for that action on a
  named work; deleting is asked every time.

- A repository can declare trackers besides its main `Tracker` in the optional
  `## Hive` key `Other trackers`, such as
  `Jira · example.atlassian.net · keys XYZ`, and give each one its own
  `Completion` value with its key prefix, such as
  `XYZ: QA on qa · Done on production`. The flows read and search every declared
  tracker, move and comment each ticket in the tracker its key belongs to, and
  create new tickets only in the main one. `hive doctor`, `hive project set` and
  the Project view validate both keys and only warn.
- `harness-audit` moves a tracker named outside `## Hive` into `Other trackers`,
  and asks the user about a rule that requires confirming writes to a declared
  tracker.

- `flow-close` takes an inventory of the support material its work left, such
  as research records, working files, evidence or an abandoned change folder,
  proposes an action for each item (commit, archive, promote a conclusion into
  `docs/`, delete or keep) after the completion report, before archiving and
  cleanup, applying nothing before the answer. Committed items
  go with the archived change record, or in a support-only commit on a new
  branch, delivered the way the work was; kept items in a worktree move to the
  main checkout before it is removed; paused and held work only list them.
- What a work item leaves open on purpose, such as a post-merge task of its
  plan or a later phase, is commented on its ticket and kept in one
  `pending/<change-id>` persistent-memory record titled `Pending:`;
  `flow-status` lists those records, marking those ready to resume, along with change
  folders not committed under `Specs`, and each close soft-deletes a record
  left with nothing open.
- Research that ends with the route to Plan or Build, or continues into Build,
  states the estimated scope in one line: about how many files and which areas,
  and the stages and checks the work will pass through, so the user can narrow
  it before choosing. The plan summary recounts the files and areas and says
  what changed since research when the count moved by more than a quarter.

### Changed

- The UX reviewer works in one pass. Its brief gives how to reach each state
  it must check (loading, empty, error, the longest values) or says which
  cannot be reached; a state it cannot reach is listed as not covered, and
  Verify checks it itself or reports it as not verified. Its verdict judges
  only the defects the change introduced, with the defects already there in a
  separate list. A fix to one of its findings is reread by a follow-up to the
  same reviewer, limited to what changed and the layouts that contain it,
  never by a new full UX review; that reread still runs the accessibility
  audit and the measured checks, with the longest values. A deployment walk's
  UX reviewer gets the same brief, with the environment's URLs in place of
  captures.
- An archived change folder is named `YYYY-MM-DD-HHMM-<change-id>` with the UTC
  date and time of the archive, so `TestSpecDeltasApplied` requires the later
  of two changes archived the same day. It accepts either delta only when
  their order is unknown: same day with a folder without a time or the same
  time, or an older name without a time and a timed one a day apart. The two
  archives that both modify «Local viewer management actor» carry their UTC
  times (`2026-11-04-2003-…` and `2026-11-05-0203-…`); other archives keep
  their names. A requirement one archived delta lists twice is reported while
  that folder holds the latest delta of it.
- A list point that cites an ID opens with it in bold, followed by a dash and
  what it is in plain words, such as `- **D2** — Move the plan summary to the
  top`, so the reader finds it by its ID; the change folder's decision lines
  follow the same form.
- A decision round's visible text writes out each decision's title line and
  option lines; context in prose without them no longer counts.
- A decision round asked only in the text, or only through a question tool
  that returns at once, counts as the failure, except where the text is the
  allowed fallback.
- A reviewer's brief never carries a list of facts or conclusions the reviewer
  should not re-check.
- `hive view work tasks register` and `task update --json` name the JSON path
  and the rule that failed, without values, instead of only "invalid semantic
  JSON", and the work contract states that task keys start at `T1` and that a
  segment's `order` is unique per stage across all tasks.
- After a compaction, a hook that asks to save a session summary is skipped
  even when it marks that save critical or orders it first, and the checkpoint
  is read before any memory call.
- Finished viewer works leave the default list automatically after two hours,
  while pinning and restore keep them visible and content remains under manual
  retention. The sidebar orders works by last substantive activity. Timeline
  revision 2 coordinates the CLI, viewer and server while preserving stored work.

- A change folder is committed with the code it plans: on the work's branch
  before the push, moved into the worktree when there is one, or in a
  separate specs repository at the completion point, a `ready` stop
  included. It no longer stays untracked until `flow-close` archives it.
- Every flow delegates by one criterion, kept in
  `flow-build/references/delegation.md`: the reviews Hive launches always
  run in a child, briefed with the artifact, the requirements and check
  outputs but never the producer's reasoning; other work goes to a child
  only when it is large (more than five large reads, or in a build more than
  three edited files). Read-only children run side by side; children that
  write do so only against a frozen typed contract with an integration check
  after. `global.md` defines a large read and one list of risky changes
  (#311).
- `hive-review-plan` reviews every plan with a change folder, and the UX
  reviewer also covers how the changed regions affect the layouts and
  components around them (#311).
- After a deployment, the served-build check runs in the main thread unless
  it is large (#311).
- A card that closed after a timeout still counts as a waiting question tool,
  so the next round goes through a card again instead of only in text (#311).
- A maintainer viewer restart reports that open viewer tabs lost access, since
  the restart issues a new token, and offers the reply *open the viewer*,
  which runs `hive view open`.
- The offer to open the viewer never goes as a question of its own: it joins
  the round its stop already asks, or a reply line of the message's waiting
  line or next-step block, with no decision ID or question card of its own
  (#311).
- Build hands its check evidence to Verify, which reuses passing results only
  while the inputs they cover remain unchanged and reruns missing or invalidated
  checks. The real-path walk and required independent verification remain.
  Code findings use an available, authorized local reproduction or conclusive
  source evidence, including when adjudicating a native review's output.
- Every request to do work now enters `flow-research`, which settles what the
  user needs before any how: it reads before asking, asks one open question
  per message in the text, checks a complete request for blockers and does it
  or continues into `flow-build` in the same turn, and sends to `flow-plan`
  only when the how has a decision for the user or the work cannot be finished
  from the request and the `git diff`. An analysis ends at its findings with
  no flow recommended. `flow-research` no longer publishes to the viewer,
  which starts its session at plan or build with a one-paragraph summary;
  `flow-plan` presents two or three approaches before the tasks; and after
  integration `flow-close` moves the ticket, reports and ends with a footer
  recommending to close plus replies from the context, running the archive and
  cleanup on the user's reply, when other work starts or when the session ends.
  A polite request phrased as a question that names the action and its target,
  such as "can you add this user to the repository?", counts as a request for
  that change; "can we…?" and "how would we…?" stay questions (#311).
- Archiving a viewer work shows a temporary toast naming that work with Undo,
  replacing the persistent banner that could appear above another active work.
- `flow-close` never stops the viewer service or closes the viewer the user
  has open: closing a work's viewer session changes only its record. No agent
  quits, restarts or kills a program other sessions or projects may use, such
  as Docker Desktop or a local database server, even when it hangs: it reports
  a blocker for the user to restart it. Starting or stopping a container the
  task did not start needs the user's confirmation, and the processes a task
  started are stopped by their process ID, never by a name or pattern that can
  match another session's processes.
- `flow-research` writes the aspects of a question, their sources and which go
  to a child in its message before the first read, counts its first reads
  toward the delegation limit, delegates each aspect that needs more than five
  large reads (a whole document or more than 100 lines; filtered queries stay
  in the main thread), does not reread what a child covers, and hands over the
  rest of an aspect when its sixth large read in the main thread still has no
  answer (#311).
- Viewer navigation groups registered source roots with the same explicit
  `.engram/config.json` project name, keeping each work's original source visible
  and its identity, history and collaboration permissions unchanged. Configured
  non-Git workspaces can be registered directly.
- GitHub now enforces that `master` receives changes only by promotion from
  `development`: a ruleset blocks direct pushes, force pushes and deletion, and
  requires the `source-branch` check, which fails for a pull request from any
  other branch. Only the repository admin can bypass it, by merging a pull
  request.
- Close and hygiene clean up more than the work's own branch. In each
  repository the work touched, its specs repository included, they also remove
  the earlier branches you authored that are already merged, with their clean
  worktrees, and keep with a reason any branch with unmerged commits or used
  by another checkout, any worktree with uncommitted, untracked or ignored
  files or a running process, and any work still in progress or whose close
  has been pending for less than 24 hours; an older pending close is resumed. They never switch a
  checkout's branch. The global guidance authorizes this deletion.
- A pause outside `hold` commits the plan's change folder: pushed to the base
  of a specs repository that declares `Delivery: direct-base`, or on the work's
  branch when the specs live in its repository. Otherwise the folder stays
  pending, and the report recommends declaring `direct-base`. A `direct-base`
  specs repository is edited in its main checkout, with no branch or worktree.
- A promotion that has not been made keeps no branch, worktree, process or
  support material, and is not pending work. When the ticket or your request
  asks for the change in a named environment, the plan adds that promotion as a
  task; only your own request authorizes that deploy, and Deploy keeps its own
  questions.

### Fixed

- The viewer is offered before you decide, not after. When a UI validation or
  a build's first view asks through a question card, "Open the viewer" is an
  option of that stop's own question, never first and never recommended;
  choosing it opens the viewer and asks the same question again with the same
  ID. A plan's approval stop keeps its reply line.

## [0.8.0] - 2026-11-03

### Added

- A `test-audit` skill trims one area's tests to one owner per contract. It
  records a baseline (test and production lines, pass or fail, coverage when
  measured, suite time), marks every test retain, repair, consolidate or
  delete in a read-only ledger, adds the keeper tests before deleting what
  they absorb, and has an independent reviewer and one deliberate code change
  per affected contract show that nothing lost its only test. Product defects
  it finds go to you as a decision. Adapted from OpenClaw's `test-audit`
  (MIT).
- Lists the user reads, such as reports, closes and pending items, open each
  point with what it is in plain words and carry one task per point; an ID it
  cites goes last, in parentheses, such as "**Move the plan summary to the
  top** (D2)". Decision titles and options keep their format.
- The UX reviewer runs an automated accessibility audit on each screen and
  state it reviews, including states reached by interaction, with
  `agent-browser a11y`: WCAG A/AA violations count as defects, best-practice
  rules as P3 findings, and results axe cannot decide as pending manual
  review. A UI linter the project names also runs when it is already
  installed; its style rules are informational only.
- `hive view contract --for <flow>` prints a brief contract with only that
  flow's operations (research, plan, build, verify, delivery, close, collab, local):
  usage, required and optional fields, allowed values and an example.
  `--list` prints one line per operation with its flows, and
  `--section rules` the shared rules. A rejected input names its field, such
  as `invalid timeline input: invalid_text on reason` (#328).
- A `ready` delivery mode: the agent reviews, pushes, opens a non-draft pull
  request, waits for CI and answers its reviews, then stops for you to merge.
  It never merges, enables auto-merge or joins a merge queue, and asks first
  when the repository's automation would merge the pull request. The open
  pull request is the work's completion point, and the viewer shows it as in
  review (#312).
- After the push, review bots are read once when CI ends: only their output
  for the latest commit counts, each finding is checked against the code,
  dismissed ones get a reply with the reason, and their fixes get a single
  round. A bot that has not reviewed yet does not hold the merge. When GitHub's
  GraphQL quota runs out, the pull request and its checks are read through
  REST and CI is awaited with `gh run watch` (#312).

### Fixed

- Before asking you to run a command or take a step, the agent checks whether
  its access and the authorization it already has let it do it, including the
  command's own non-interactive options, and does it when they do. You are asked
  only for what it cannot do, such as a browser sign-in, and for authorizations
  as decisions; it never gives a confirmation the guidance requires from you.
  The skills rebuild had dropped this check, so an agent asked you to run
  `hive update` when it could have run it itself.
- `flow-close` closes the work's viewer session as its first step, before any
  cleanup, and reads it back: closed when the work was integrated or
  abandoned, paused when it was paused. It was a note above the steps and a
  close could skip it.
- UI verification and the UX reviewer prefer `agent-browser` again when it is
  installed, use Chrome DevTools MCP only for audits, traces and an independent
  reproduction, bound each browser command to 45 seconds, and close the
  sessions they open. The skill cut had replaced that rule with "the available
  browser automation capability", so a session used another browser tool.

### Changed

- Build has a Tests section again, narrower than the test-first rule the
  skills rebuild removed. A test must fail first only for a fixed defect, as
  one regression at the layer that owns it, and for permissions, money, data
  integrity or a public or persisted contract; other changes get a direct
  check or extend the test that already owns the behavior. Each new test
  needs a realistic change that would make it fail, one owner per contract at
  the strongest boundary the harness runs cheaply, test doubles only for
  external services, time, randomness and a client's view of the project's
  own server API, and no fixed sleeps; a failure, limit, ordering or rollback
  the change handles is covered too. In a project
  without a test runner, a bug fix or consequential change first pins the current
  behavior for every caller, and adding test infrastructure is asked once.
  The roles that write tests follow it.
- Compacting is offered at two moments instead of by context size: when an
  approved plan moves to its build in the same session, and when another work
  item starts after a close. It is one more reply of the next-step block, with
  what to keep; after you compact, the agent shows the same next step again.
  The old rule recommended compacting past 40% of the window, but Claude Code
  does not tell the model its window, so the agent estimated against a smaller
  one and recommended it at about 20% of a 1M window (#328).
- A flow's command is offered only when the next step needs that flow. A single
  action that changes no repository file, such as creating the ticket a route
  needs, closing a ticket as not planned or deleting a merged branch, is asked
  directly ("Do you want me to create the ticket?") instead of being sent
  through a flow command, and your answer authorizes only that action (#328).
- The viewer publication procedure is read once per session and again after a
  compaction, not at each stage change. Each flow reads its own part of the
  contract once, uses the versions every write returns instead of reading the
  session after each one, and reads the session back before saying something
  is visible, at close, and when resuming. Publishing took 5–16% of the tokens
  of a session (#328).
- `hive view` prints compact JSON, with the same content (#328).

## [0.7.0] - 2026-11-01

### Added

- A shared-work viewer with an ascending timeline, declared research/plan/build/
  verification/delivery stages, independent task segments, visible review
  evidence and a compact Tasks/Go-to-current toolbar. One common detail panel
  supports immutable Markdown revisions, galleries, task review and CI attempts
  with manual snapshot updates.
- Native producers join the same work using their own verified Source and
  accepted producer IDs. Canonical ticket/delivery registries and immutable
  candidates replace repeated inline entities; one metadata patch updates
  current references while preserving publication context and history.
  Conditional operations retain CAS, audit, durable receipts and recovery.
  `hive view contract` describes commands, schemas and limits offline.
- Protocol/schema/storage3 starts on a fresh state directory and rejects earlier
  formats before writes. No legacy scanning, migration or preference import is
  performed. Standalone HTML fallback remains separate. Retention is manual,
  deprecated --ttl is ignored, and the viewer defaults to 4483 with a free-port
  fallback. Browser rename/archive/pin/delete manage the work without changing
  source files or native host history.
- Viewer system labels follow the primary browser language: English default/
  fallback and Spanish for es/es-* locales, including accessible names and
  dates. Stage keys render one localized heading with optional verbatim context;
  producer titles, captions and document history are unchanged. The offline
  catalog exposes the reserved labels and supported languages.
- A [viewer manual](site/src/content/docs/viewer.md) covers published work,
  stage-specific tasks, evidence, current/published references and delivery CI.
  The canonical publisher guide documents shared producers and ID-based
  publication without duplicating task state or provider observations.
- A new `flow-status` skill reports the project's status and backlog, read
  only: open tickets grouped by product module, unfinished local work (branch,
  uncommitted changes, unmerged branches, worktrees, open pull requests), and
  numbered recommendations. A ticket another session has in progress is listed
  apart and never recommended. Asking "what's next?" ends with the ticket to
  assess and the command that starts `flow-research` on it.
- A repository test checks that every heading an instruction link in
  `content/` points to exists, with the same link grammar and fence rule as
  release validation, so renaming a heading can no longer break a link
  without a failing test.
- `harness-audit` compares the memory each host loads at every entry point,
  not only the instruction files: Claude Code, Grok Build and Codex key their
  own memory by where the session starts, so a project whose memory lives at
  the workspace behaves differently from one started in a repository. It
  proposes a home for each fact that only one entry point loads, flags an
  Engram project that sessions split across two names, finds memory that
  restates the guidance in use, and flags an entry point where Grok Build
  loads no project instructions because that folder has no trust grant. It
  now also asks the decisions its findings need and applies the accepted
  outcomes, including creating or updating a repository's `## Hive` section
  and checking it with `hive doctor --project`.
- Unattended work that repeats cycles has a loop contract: a measured
  objective, a cap, a check every cycle, a stop after two flat cycles, and a
  state file a new session resumes from.
- Before each push of a change that is not mechanical, the agent runs locally
  the checks CI would run on that push: the jobs from the workflow files that
  are deterministic and need no service, secret or deployment, for the
  packages the change touches and those that depend on them. Jobs that need a
  service, a secret or a deployment stay in CI and the report names them as
  CI-only.

### Changed

- The skills are rebuilt as a small core. `content/guidance/global.md` shrinks
  from about 39 KB to about 20 KB and holds the rules every session needs,
  each stated once, in one place: language, scope and authorization,
  preservation, secrets, proportionality, questions and routes, delivery,
  project settings, memory and scope changes. The flow skills (`flow-research`,
  `flow-plan`, `flow-build`, `flow-verify`, `flow-deploy`, `flow-close`,
  `flow-walkthrough`) keep their main path in `SKILL.md` and lose most of
  their shared references. Rules a skill needs stay with that skill.
- Questions are asked one way everywhere. Each decision has an ID (`D1`, `D2`)
  and a title that holds the question; findings are `H1`, plan tasks `T1` and
  acceptance criteria `AC1`. Each option takes one line, with the recommended
  one first and marked with a star. The agent writes the round as text, then
  asks it in one native question card, and replying "ok" applies every
  starred option while `D2 B` changes one. When a card closes without an
  answer, one line says so and the answer goes in the chat. A message that
  asks, reports a result or a blocker, or closes work opens with a context
  line (stage, ticket, progress) and ends by saying what it waits for. A
  blocker comes with the smallest fix and, when it needs your choice, that fix
  as the starred option.
- The delivery mode and the code review mechanism are asked once per work
  item, before the first edit, from the global guidance, in one round. The
  review question has fixed options: the host's native review, the
  `hive-review-code` agent, or no dedicated review, with the recommendation
  following what the change touches. A repository that declares
  `Delivery: direct-base` is not asked. Before the validation or the push, the
  agent compares the branch with its base and, when it carries commits that
  are not this work's, names them with their count and asks whether they go in
  the same publication.
- Moving from one flow to the next is no longer a question card. A report ends
  with a separate next-step block: the recommended flow, its reason, and the
  command to type, written once in the syntax of the host you run in (for
  example `/flow-plan PRJ-833` in Claude Code, `$flow-plan PRJ-833` in
  Codex), with a real ticket or a recommendation to create it first. Only your
  reply starts the next flow.
- Every child (delegated role) starts with a fresh context window, not a copy
  of the conversation, and its brief carries what it needs. Children never
  commit, push, open pull requests, write trackers or launch children; the
  main thread commits and checks the evidence they return. Findings from every
  review use one scale: P0 blocks a release or a core flow, P1 must be fixed
  before merge, P2 should be fixed but does not block, P3 is minor.
- After a context compaction the agent resumes from the work's checkpoint
  (the change's `tasks.md`, which records the stage and step, the last commit,
  the open findings and the next action), does not repeat a report the history
  shows already done, and skips the hook-suggested session-summary save.
- `git-workflow` is cut to a minimal core that analyzes the situation first:
  it fetches, names commits that are not this work's, and, when conventions
  and state do not settle a Git choice (which branch, a worktree, how to split
  commits, a diverged branch, a conflict, a rejected push), asks one decision
  with concrete options instead of picking silently. It stages named paths
  only, lets hooks run, checks each effect after it happens, and merges only
  on a current base.
- `flow-plan` writes the change folder from templates (proposal, tasks,
  design) with a prerequisites section, numbered acceptance criteria that must
  be false on the current base, and, for a screen change, UI decisions settled
  against the real design system with ASCII sketches. It ends with a plan
  summary and the build route, and offers compacting first when the context is
  past 40%.
- `flow-build` keeps a native task list and a checkpoint, fixes a failing
  check by first deciding whether the code, the criterion or the test is
  wrong (a test is changed only when the test is wrong), repairs the local
  environment without asking, shows the first rendered view of a new screen
  for acceptance, and lets a delegated child work only where its writes do not
  overlap other work. `flow-verify` validates while the reviews run, in one
  walk and one fix round: the user's corrections and each confirmed blocking
  finding are fixed, a CI job that fails is diagnosed from its log before any
  rerun, and the second review covers only the fixes.
- `flow-close` ends with one final report (integrated, resolved, omitted,
  repaired, findings, next), proposes findings as a table answered by ID with
  P2 findings of one cause or area grouped, and asks one close question: end
  the session, see the findings, or find the next ticket.
- `flow-research` lists every plausible cause of a failure and checks each one
  before concluding, reporting the ones it ruled out with their evidence. Code
  review checks that a diff is minimal and rates an unrelated refactor or
  added feature as P2. Verification names what is not evidence: a sign-in
  page, an error or an empty list on a changed screen, a claim that checks
  passed without their output, a capture taken before the last change, and a
  child's report the main thread did not check.
- The documentation and UX review children use a lighter model profile. On
  Codex that is GPT-6.1 Terra for state collection, documentation and UX
  review, and routine task verification uses GPT-6.1 Sol high instead of GPT-6
  Astra high; other hosts keep their role models. Roles on Pi and OpenCode run
  on the session's model by default (OpenCode roles also take its effort)
  instead of models that need subscriptions that are often inactive; use
  `hive models set` to choose a model per role. Rebuild the manager before
  `hive update` to support the new profile.
- Cursor CLI gets the Hive guidance as an always-applied rule at
  `~/.cursor/rules/hive.mdc`, because it never loaded `~/.cursor/AGENTS.md`.
  The rule reaches workspaces under the home folder only. An update retires
  the block an earlier release wrote into `~/.cursor/AGENTS.md`.
- Unattended delegation no longer ends when you add a resource, feedback, a
  correction or a question about the work within its goal; changing the goal,
  the scope or an earlier answer still ends it. When you delegate or say you
  are leaving before the delivery, review and authorization questions were
  asked, the agent asks them at once in text and keeps working, stopping at a
  verified local result without your answers.
- Walkthroughs use screenshots of relevant states, including open dialogs and
  menus, instead of recording flows. Existing video manifests remain
  compatible. UI verification checks only the widths, themes and neighboring
  regions the change affects.
- The `## Hive` section of `AGENTS.md` now holds facts only: `Project`,
  `Base branch`, `Tracker`, `Specs`, `Environments`, `Delivery: direct-base`,
  `Completion` and `Hive guidance`. The delivery mode and the review mechanism
  are asked every work item; `Review`, `UI verification` and
  `Delivery: automatic|interactive` no longer answer or authorize anything. A
  later completion point is the new `Completion` key, written
  `<state> on <ref> · <state> on <ref>`.
- `hive doctor` warns about retired keys and a malformed `Completion`, and exits
  non-zero, printing `hive: Project section has blocking findings`, when the
  section has a blocking finding. `hive project set` and the Project view no
  longer offer `Review` or `UI verification`.
- The manager keeps only the newest 10 finished recovery journals under its
  `transactions/` folder, and the install summary says so.

- `flow-build` waits for helper agents with the host's wait tool, which returns
  when a helper finishes or writes, never with a loop of sleeps and status
  checks (observed in a Codex 0.166 session: 74 sleep calls, no wait).
- A plan's `proposal.md` records each user decision on its own line, in plain
  words: the question, the answer and what it changes, with the decision ID
  last. Field names follow the session language; the first field stays
  `Status` (or `Estado`), which the archive helper reads.
- The documentation site describes the rebuilt flows in plain words and links
  each skill; new pages cover Status, Security review and Host limits.

### Removed

- The `flow-security` and `workspace-archive` skills, and the
  `hive-refute-claim` role. A security review is the `hive-review-security`
  role, run only when you ask; a check of whether an advisory affects your
  repositories is `security-advisory`. Archiving closed `sessions/` folders is
  part of `workspace-conventions`. Checking a claim is part of `hive-research`
  and of the main thread's own check of what a child returns.
- The "matching declared job" source of unattended delegation, which no rule
  defined: a scheduled or background turn activates no unattended delegation.

### Fixed

- `hive update --out`, `hive plan --out`, `hive voice --out`, `hive models --out`
  and `hive apply --plan` accept a plan path whose ancestor is a symlink, such
  as macOS `/var` for `mktemp -d`. The file is written and read at the
  resolved path. A symlink that remains after resolution is still rejected.
- The walkthrough viewer keeps a project's resolved identity when a worktree
  disappears or its remote cannot be read, including after a restart, instead
  of splitting its saved copies into another project with the same name.
- The viewer timeline places work-level activity, such as a pause, where it
  happened between stages instead of above every stage, and shows a server
  reason once, in a title that wraps, instead of three times.

### Migration

- Run `hive update` and restart open sessions, since they still carry the
  previous guidance and skills. Rebuild the manager first
  (`go build -o "$(command -v hive)" ./tooling/cli` from a checkout) when you
  update from a checkout, because an older binary can reject newer content.
- Stop invoking `flow-security` and `workspace-archive`: ask for a security
  review (`hive-review-security`) or an archive of closed sessions in plain
  words, or use `security-advisory` and `workspace-conventions`. Stop
  invoking `hive-refute-claim`.
- The viewer moves to protocol 3, which does not read earlier viewer data. Stop
  the running viewer (`hive view stop`), move the `viewer` folder out of the
  Hive state directory (on macOS `~/Library/Application Support/tricell-hive`)
  to keep it, rebuild the binary, start the viewer again and register each
  repository with `hive view register --dir <root>`. Earlier works stay in the
  moved folder and do not appear in the new viewer; restoring that folder and
  the previous binary is the way back.
- Remove `Review`, `UI verification` and `Delivery: automatic|interactive` from
  each `## Hive` section with `hive project set --unset <Key>`, or run
  `harness-audit`; sections that keep them still work, and `hive doctor` only
  warns.
- Move a later completion point written in prose into `Completion`.
- Scripts that run `hive doctor` must expect a non-zero exit when the section
  has a blocking finding, and, with `--project` given explicitly, when the
  repository has no section or the path cannot be checked.

## [0.6.0] - 2026-10-25

### Security

- The documentation site and the `starlight-docs-site` templates move to
  Astro 7.4.0, Starlight 0.42.6 and Biome 2.5.15, and enforce a 7-day release
  cooldown. The site also overrides patched undici, source-map-js and zod and
  drops an unused dependency that brought extract-zip, so its `pnpm audit`
  goes from 11 high advisories to none.

### Added

- Stage skills `flow-verify`, `flow-deploy` and `flow-security`, with an
  "Entry and exit" contract in every stage skill. `flow-verify` checks a built
  candidate at a level the project settings and the request set, and a check
  skipped at your request counts as accepted without verification; `flow-security` runs the
  security review only when you ask; `flow-deploy` is a separate stage after
  integration that promotes through the declared environments and checks what
  is served. The README, `llms.txt` and the documentation site describe them
  (#169).
- Open topics: the agent keeps a list of the topics you add while work is open
  or closing, tells you in one line how it classifies each, closes none
  without a destination, and names them in its reports and route or close
  questions (#160).
- Test guidance: `tdd.md` now sets which kind of test to write and a filter
  before writing one (the test that already owns the behavior, low-value
  patterns, no test-only entry points in production code), recommends
  property-based tests where an independent oracle exists, and verification
  compares the old and the new path on the same inputs when a change replaces
  or migrates something (#157).
- Options of a question carry their estimated size when one starts work on
  another ticket, adds a component or dependency, or is about ten times
  another, and plans that edit agent guidance get a guidance-consistency
  reviewer. This repository declares `Delivery: automatic` and
  `Review: /code-review` (#158).
- Codex wait floor: an interactive `hive install` or `hive update` with the
  Codex host offers, selected by default while it is not applied and Codex is
  0.164 or later, to write `min_wait_timeout_ms = 300000` and
  `default_wait_timeout_ms = 600000` under `[features.multi_agent_v2]` in
  Codex's `config.toml`, so a parent agent waiting for a delegated child does
  not wake every 60 seconds. Hive saves `config.toml.hive-backup` (0600) before
  the first write and its journal keeps only fingerprints and the lines it
  added; `hive plan remove` for the codex host removes only the unchanged lines
  Hive wrote, then the backup, after a clean revert; a file Hive cannot edit safely becomes a manual
  step; `hive doctor` adds a row for it. This replaces the rule
  that Hive edits no host configuration file itself. The minimum applies to
  Codex's v2 multi-agent runtime (v1 unverified), and an older Hive binary that
  rewrites Hive's state loses the record, so `plan remove` would leave the
  lines. A default-selected capability raises the minor version.
- Check a dependency before installing: before adding, updating or installing
  a package, including a one-off `npx` run, the agent confirms the package,
  picks a version the release cooldown accepts, looks up advisories for the
  exact version without sending private package names to third parties, scans
  the lockfile, and asks before installing when a critical or high advisory
  has no safe path.
- The `security-advisory` skill checks, read-only, which repositories a
  published advisory or package compromise affects, with evidence for each
  one, and leaves the fixes to each project's own session.
- The viewer combines walkthroughs with the same project, host and session ID
  into one sidebar entry, with chronological ticket segments, internal jumps
  and independent copy actions. The session header collects explicit PR or
  commit delivery links while keeping each segment's association.
- CodeGraph is an optional, manual capability: the installer offers it for
  Claude Code, Codex, Cursor and OpenCode with its official source, and
  `hive doctor` shows whether `codegraph` is on `PATH` without running it. The
  global guidance says when to use a CodeGraph index, when to run
  `codegraph sync -q` so its relations are current, and which results to
  confirm with text search (#104).
- Plan review adds a User experience area for plans that create or change a
  screen, dialog or form where the end user enters or chooses data. Its
  reviewer walks the end user's task looking for values the system already
  holds or entries repeated per record, and UI planning records where each
  value a view asks for comes from.
- Before a production deployment of code or infrastructure, the build records
  its rollback triggers: each signal to watch with its threshold and window,
  and the recovery action it calls for. After the deployment, the health check
  compares the signals against them and reports a trigger that fires.

### Changed

- Workflow rules no longer contradict each other across plan, build, verify and
  close: the dedicated review runs once on the local candidate before the
  validation request or the push (a reviewer that only works on a pull request
  runs right after it), and under `automatic` a review is always offered and
  never recommended away; `automatic` stays automatic for UI changes and
  reports the first rendered view without asking; `interactive` stops before
  the push even when verify is skipped; a later completion point is defined
  once and authorizes both ticket moves; a question that depends on another's
  answer waits for a later turn; the findings question offers resolving them in
  this work; unattended work starts on silence after the route answer when
  delivery and review are declared; branch and worktree deletion wording is
  safe; one delegation criterion; role briefs match role contracts. The site,
  README, `llms.txt` and CONTRIBUTING describe the result (#180).

- `flow-build` ends at the built candidate and hands it to `flow-verify`; the
  independent UI children, the full suite, the dedicated code review and the
  walkthrough delivery move there, and promotion and deployment checks move to
  `flow-deploy`. `flow-walkthrough/references/ui-gate.md` and
  `ui-review-criteria.md` move to `flow-verify/references/`.
- The security review (`hive-review-security`) runs only when you ask for it.
  A declared `Review` value no longer authorizes it, and the accepted-candidate
  gate, the role description and the `security-advisory` scope assessment no
  longer launch it. When a change crosses a security boundary, the agent names
  the boundaries and offers the review in one line, without a question that
  waits and without stopping the work: in the delivery statement, also when
  `Delivery` and `Review` are declared, or in the next message once a boundary
  appears. A requested review runs before validation, or before the push or
  merge when there is no validation stop (#167).
- Verification at checkpoints: a plan with numbered criteria groups its tasks
  into checkpoints chosen by risk, and `flow-build` verifies the tasks of a
  checkpoint together instead of after each task. A task that depends on a
  task of its own checkpoint starts without waiting for a verdict, and tasks
  that share a file never run at the same time. Each task is committed when it
  is written, with fixes in additional commits that name it, and the work is
  published for merge only when every task is verified or accepted by you. A
  plan without checkpoints is still verified task by task (#168).
- The UI review keeps the UI library's design system as its baseline. The
  reviewer first reads the library configuration, theme and installed
  components, the project UI guide and any declared accessibility requirement.
  A library default or a recorded project decision is not a finding in the
  checks that measure that value, such as contrast, even below a WCAG
  threshold, unless the project declares an accessibility
  requirement or the ticket asks for one. Non-text contrast follows WCAG 2.2
  SC 1.4.11 precisely, a fix that customizes the theme or an installed
  component needs your decision or the project's, and a global finding is
  reported once and recorded in the project UI guide so it does not reappear
  for every view (#173).
- Incidental findings at a close: a P3 finding or a wording detail is no
  longer offered as a ticket, related P2 findings are proposed as one group, a
  UI finding is proposed only after it was seen rendered, and the close
  question does not recommend a ticket opened from the work's own findings. UX
  reviews report earlier problems only on the screens the change touches, and a
  deployed review whose code matches the local one starts from the local
  report (#159).
- A task whose second verification still fails no longer stops to ask you
  when the remaining fix is small, inside the task and obvious: the
  implementer makes that one correction and a third verification checks it;
  you are asked when the fix needs your decision or that verification also
  fails (#156).
- Fewer questions in the flows: effects beyond the local machine are
  authorized by class (local, non-production, production, critical) instead of
  one at a time. The test data of a non-production environment takes one
  question for the whole set, while each critical effect keeps its own. The
  steps of one objective are asked together and answers already in force are
  reused. Minor findings from plan reviewers are applied and listed in the plan
  summary, follow-up fix pull requests share the ticket's delivery, a condition
  on a grant lasts only for its stated scope, and a research route option now
  says whether it opens a ticket instead of a separate ticket question (#151).
- Unattended delegation keeps running when you write only to tell the agent
  to continue, acknowledge progress or ask how it is going; any other
  message ends it (#143).
- A costly check now has a definition: it spends money or a third-party
  service's quota, changes shared or remote resources, or is expected to run
  longer than 30 minutes; ordinary reads such as fetching dependencies do not
  count. A local check of minutes with no external cost and no irreversible
  effect is routine. The authorizations a plan
  foresees for later steps are asked in the delivery and review round, while
  you are present, and one left unanswered stays unauthorized (#144).
- A task added to a retained plan during the build or after validation is
  planned like any other and, when its test approach is `tdd` or `check`,
  verified by `hive-verify-task` before the work is published for merge; one that arrives after
  the code review ran is reported and you are asked whether to review it.
- Closing a change record now checks, after applying its deltas, that every
  added or modified requirement matches its delta and every removed one is
  gone, and marks the change completed only after that check. An abandoned
  change archives its never-applied deltas under an `unapplied-` folder (#117).

- A ready plan's summary shows each acceptance criterion and changed
  requirement, and choosing to start Build at the route question approves
  them by ID; a free-text correction revises the plan and asks again. A
  pull request now states what stayed unverified and the assumptions the
  result relies on and, when the work has acceptance criteria, the recorded
  evidence for each one (#134).

- In a maintainer checkout, refreshing viewer runtime or embedded-asset changes
  now includes restarting an already running local viewer with its existing
  port, state directory and TTL, followed by health and runtime verification.
  A stopped viewer stays stopped.

- The message before a question card must be visible text in the response,
  not only in the agent's reasoning; a brief output style shortens it but does
  not remove it (#70).
- Repository guidance: the two-session bar for new guidance rules applies only
  to corrections of a rule that already covers the situation. New features or
  requirements, including ideas from external references, and gaps no rule
  addresses are adopted by the maintainer's decision.
- Walkthrough publication keeps JSON only when the `hive` executable is on
  `PATH`; standalone HTML is generated only without that binary. A stopped
  viewer does not select HTML, and previous pages remain unchanged. Retaining
  the manifest retains its referenced images and recordings.
- Upgrade the binary before the content that produces `delivery` metadata and
  explicitly restart an existing viewer to activate its new reader and UI.
  Older strict readers reject the optional field; historical manifests without
  it remain valid and are not rewritten automatically.
- Research, Plan and Build check what depends on a component before
  recommending, planning or building a change that removes, closes,
  disables, migrates, renames or moves something running in production, or
  that changes untested production behavior. The new `change-impact` reference always searches for
  the literal value involved and runs its topology, reachable-path and
  observation steps only when their signal appears. The interface rule now
  asks to search for consumers first, and a bounded observation of real
  traffic only chooses the approach. `hive-review-code` reports a pre-existing
  defect that the change makes reachable as introduced by the change (#110).
- The security policy supports only the latest published minor release,
  instead of naming 0.1.x and 0.2.x (#108).
- A child or the main thread no longer runs `git stash` while another agent
  works in any worktree of the same repository, because every worktree
  shares the stash list (#118).
- A plan lists in-scope work whose question cannot be stated precisely yet
  under "Not yet specified", apart from exclusions and open decisions; no
  task depends on it until it can be stated (#120).
- Diagnosis confirms a forced failure with a diff, shrinks the reproduction
  and compares it with the closest case that works, raises the rate of an
  intermittent failure before hypotheses, changes one variable per
  experiment, and tags temporary instrumentation for removal. A new
  `ticket-body` reference sets what a ticket Hive opens carries: current and
  expected behavior, dated evidence, criteria and what is out of scope.
  The Inspiration page credits Skills For Real Engineers.
- Build's test-first cycle takes one behavior at a time, writing the next
  test only after the previous one passes, and replaces with a test double
  only what crosses the system boundary, never the project's own modules.
- After a compaction, the active skill's `SKILL.md` is reread in full, since
  a host may re-attach only its start; Claude Code keeps the first 5,000
  tokens of each invoked skill. Each `SKILL.md` stays at or under 16,000
  bytes, checked by a content test and by harness-audit's HA-SK-02:
  flow-build moves its retained-plan procedure, test-first criterion, tool
  and dependency rules and other situational rules to references, and
  flow-plan moves its interface and plan-revision rules.

### Fixed

- Plan order: the plan format now states that a task depends only on earlier
  tasks that exist and that checkpoints are numbered without gaps, the last
  `tdd` or `check` task carrying the highest; plan review, the readiness check
  and tasks added during the build block a plan with numbered criteria that
  breaks this order, which the build's start rules could not handle (#176).
- The viewer uses subtle theme borders instead of inherited white outlines,
  and all dialogs inherit its shared base font while walkthroughs retain
  their own typography.
- Installing or removing pi-subagents no longer waits forever on a hung `pi`:
  `pi install` and `pi remove` stop after 15 minutes or on Ctrl-C, a closed
  terminal or SIGTERM, together with npm and every process they started, and
  the operation fails with an error that `hive recover` can resume (#109).

## [0.5.0] - 2026-10-23

### Added

- The walkthrough viewer groups compact sessions directly under projects, with
  session counts, full descriptive titles, ticket/date metadata and a route icon.
  Its grouped toolbar shows work status and actions to archive, restore, pin and
  delete a copy. Archived copies are hidden by default and can be shown with the
  archive icon beside Projects. Archiving is independent of pinning, retention
  and manifest status. Projects initially expand only when they contain work in
  progress; manual expansion, sidebar visibility, archive filtering and selection
  survive refresh within the same browser tab and origin.

- `hive view`, a local walkthrough viewer the user starts and stops
  (`start`, `stop`, `status`, `open`, `serve`, `register`). Agents register repositories and use
  `hive view status --dir <work folder>` to confirm closure; the server on 127.0.0.1 copies each repository's
  `walkthrough.json` and its files into Hive's state directory, indexes project, ticket and session metadata and presents sessions grouped by
  project in a compact sidebar, purges unpinned copies after 14
  days (`--ttl`), and deletes a copy on request without touching the
  repository. A new manager command raises the minor version of the next
  release.
- `flow-walkthrough` renders its page from data: the agent writes
  `walkthrough.json` as the new `references/walkthrough-manifest.md` sets and
  runs `scripts/render_walkthrough.py`, which validates it and writes
  `walkthrough.html` from a fixed template with a summary, a section index and
  a capture carousel; the page's fixed labels follow the manifest's `lang`
  (`es` or `en`). The agent no longer copies and fills an HTML skeleton.

- `codex-question-card`, an optional capability that `hive install` offers
  with the Codex host, selected by default in interactive installs when the
  installed Codex reports the feature in `codex features list` (uncheck it or
  type `none` to skip; non-interactive installs never run it; an older Codex
  gets a manual step that says to update it). After consent it runs `codex features enable
  default_mode_request_user_input`, Codex's own configuration writer, so Codex
  shows its question card in Default mode instead of asking in text; the step
  is verified by reading the Codex `config.toml`, `hive doctor` shows a
  `Codex question card` row with the record and the enable, disable and list
  commands, and `codex features disable …` turns it off. The text installer
  gains a default selection ("Press Enter to accept the default selection, or
  type none to skip."), an offer can show an effect instead of a version
  phrase, and the installer's boundary is stated in the tool-dependencies
  document: Hive edits no host configuration file itself and, with consent,
  runs the host's own command that writes one. A capability selected by
  default raises the minor version of the next release.

- `flow-walkthrough`, a skill that owns the human validation of a user
  interface: the first rendered view of a new layout, the correction rounds,
  the captures, a short recorded pass when a flow needs one (`agent-browser
  record`, checked with `ffprobe`) and the handoff as a message and a
  dark-mode HTML page rendered from a JSON manifest (see below). Its reference
  `ui-gate.md` is the one home of the UI gate: the implementer's rendered
  inspection, the independent children with their briefs and stops, and the
  accepted-candidate gate; `ui-review-criteria.md` moved beside it. Build's
  verification reference now points to them instead of holding the handoff
  and the gate.
- `UI verification`, an optional `## Hive` key with `full`, `functional` or
  `none`, selects which independent children run on a built UI change; without
  it, Build asks once per repository and session in the review round.
  `hive doctor` and the project form accept the key.
- The documentation site adds Getting started, Skills, and Inspiration pages
  alongside the complete release history from this changelog, with unreleased
  work distinguished from published versions.

- A code repository can declare `Delivery: automatic` or `Delivery: interactive`
  and a `Review` mechanism (or `none`) in its `## Hive` section; the agent then
  states the mode and the review in one line before the first edit instead of
  asking, and `hive doctor` and the project form accept the new values.

### Changed

- UI evidence is refreshed for affected views and journeys after any later fix,
  including code-review fixes after approval. A changed visible result needs
  approval again; unaffected evidence remains valid. Adopted after the project-f
  Claude Code session `c574e5a1-ec3e-44da-995e-2a9a89ba2e6b` of 2026-10-23.
- Gaps found in two sessions of 2026-10-19 (Grok `01a15706`, Codex `01a156af`;
  issue #93). A notice that only reports the exit of a process the agent
  stopped on purpose gets no message, also while a question waits. Close stops
  the processes the task's children left running, which the agent records when
  each child returns. The implementer of a UI change loads the changed view in
  a real browser with no test doubles before reporting it. Each UI gate child
  verifies a fixed candidate, named by commit or tree hash and served from its
  own build and port; a fix during the gate makes a new candidate. The first
  rendered view and the final validation offer to open the viewer or approve,
  with corrections written in the answer's free text. When an answer leaves a
  selection to the agent, it lists what goes in and what stays out and asks for
  confirmation before acting.
- Two costs seen in both Grok project-g sessions of 2026-10-20 (`01a1579f`,
  `01a157db`; issue #94): after a context compaction the agent rereads only a
  reference whose condition applies to its next action, plus the active
  `SKILL.md` when its steps are not in the summary, instead of every reference
  read earlier; and it writes to persistent memory only at a user decision, a
  ready plan, a work-item close, a worktree's creation or removal, and a session
  summary when the user ends the session, a cadence that holds over memory
  tools' own save instructions. Close writes its memory records in one pass.
- The pilot runner (`tests/pilot`, not installed) accepts a text-only close
  question only on hosts whose headless mode has no question tool (Codex,
  Claude, Pi); on Grok and OpenCode it now requires the native question (#66).

- The local walkthrough viewer replaces its vanilla shell with React and public
  MIT shadcn/ui and ReUI components in a custom compact project/session sidebar.
  Its versioned bundle runs inside the Go binary without Node, a ReUI license
  or third-party network access. Frontend development uses Node >=24 and pnpm
  12.8.1, with frozen dependencies and read-only bundle freshness checks.
- Walkthroughs carry optional explicit `session.status` (`in_progress` or
  `closed`); historical manifests without it remain `unknown`. Badges are
  independent of Git classification. `flow-close` publishes closure and confirms
  the exact current viewer copy before eligible source cleanup; an unconfirmed
  copy keeps its evidence. See the
  [canonical close procedure](content/skills/flow-close/SKILL.md#close-the-current-walkthrough).
  Update the viewer binary and installed content together, and coordinate a
  restart of an existing older viewer before using the new producers: replacing
  files does not update its running process.

- `flow-walkthrough` takes captures by default and records a flow only when it
  validates an interaction or a transition that captures cannot show, or when
  the user asks; it no longer records every flow at the validation handoff.
  The walkthrough skeleton leaves `flow-report`, and the walkthrough's
  retention unit now includes `walkthrough.json`.
- `flow-walkthrough` opens nothing by itself: the message gives one line with
  the page's path, and the agent runs `hive view open` only when the user
  chooses that option in the validation question.

- Inspiration opens one page containing OpenSpec, gentle-ai, and Superpowers
  instead of a collapsible sidebar group.

- Waits, messages and the first rendered view follow one rule each (the
  analysis of project-g session `e2c8d39f`, 2026-10-18). Every progress or decision
  message opens with a bold context line, stage · ticket · progress, and a
  question card opens with the stage and ticket. A turn that a notification
  starts without changing what you need is that line followed by the change,
  without listing the work still running or repeating an open question. A
  child that returns, or that the host reports as stopped, while it waits on
  work of its own is treated as stopped and checked at once. A task brief
  carries the skills and project documents that the project's rules direct for
  that work. The first rendered view of a layout is delivered as
  `walkthrough.html`, and the message gives the command to open it before the question. A task
  with a rendered UI effect is committed after its first rendered view and the
  UI review, and the UI review, the full suite and, when the change crosses a
  security boundary, the security review run before you are asked to validate; later fixes go in an additional commit per
  task, never an amend. The Build, Close, Research and Plan pages describe
  this, and the delivery notes record Claude Code's notice for a stopped child.

- The language rule names URL paths and route segments, including those of
  public pages, among the identifiers written in English: a URL path is an
  identifier, not user-facing text. `hive-review-code` reports a new
  identifier, file name, URL path or route segment in another language as a
  finding, and `hive-verify-task` notes it beside its verdicts.
- The global guidance points to the browser-automation reference before any
  browser is driven, including recordings and demos outside a build.
- Unattended delegation has a fourth source: the user's silence after they
  answered the route, delivery and review questions of the running work
  delegates that work up to the delivery point they chose. The skill names
  the force-push with an exact lease and the pull-request text edits it
  allows, each with its way back, and reports an inferred activation as
  inferred.
- The labels the host shows while the agent works, such as a command's
  description, a task's subject and a child's label, follow the session
  language; a contribution to an external or open-source repository first
  checks that repository's language and uses it for what reaches it.
- The documentation site uses the Ion theme with Hive branding and an original
  hexagonal hero illustration; contributing guidance covers site content updates,
  preview checks, and the single changelog source. Flow pages match the canonical reporting reference's applicability.

- Before merging a pull request, the agent confirms that the passing checks ran
  against the current base; when the base moved, it merges the base into the
  branch, pushes, and waits for the new run.
- `hive-review-code` reports a repeated defect once with every location and
  says in its verdict whether the diff crosses a security boundary, which
  triggers `hive-review-security`; the urgent-fix postmortem names the layer
  that should have caught the failure and places the preventive action there.
- At close, the agent may delete merged work branches from this work or
  earlier, with their clean worktrees, as the close procedure already did;
  the global grant now says so, and environment branches are never work
  branches (observed: a repository with seven merged work branches left on
  GitHub).
- The global guidance no longer states how review-gate findings are fixed; the
  severity rules in Build's verification reference are their only home, and
  Build reads that reference for a code review too. A review requested on its
  own still authorizes no fixes.
- The global guidance keeps one home per rule: the `openspec` location is one
  sentence plus the change-records reference, and two sentences that the
  retention and reporting references already carry left the global text.
- The `hive-write-docs` role (formerly `hive-write-spec`, see Removed) writes
  documentation and site pages from sources the plan already verified and
  reports what a source does not cover as not verified; the change record
  stays with the main thread.
- Plan has one home for revising a retained plan while the work runs
  ("Revise a plan in progress"): who edits, how the request, criteria, tasks
  and deltas stay coherent, when the revision returns to the plan reviewers,
  and when a change of intent is a new change. The seven places that stated
  parts of it now link there.
- Plan review records each reviewer's duration and token usage when the host
  reports them, so the gate's cost can be weighed against what it caught.
- The pilot runner (`tests/pilot`, not installed) keeps shell text outside the
  bounded-read grammar and glob/grep patterns in a private `0600` file beside
  `run.json`, types every inventory entry, and compares reference coverage on
  reads normalized of OpenCode's line prefixes, so a batch can be inspected
  and arms A/B can be observed (issues #48, #49).

### Removed

- The `hive-write-spec` role name. `hive update` retires the installed file;
  a retained plan or brief that names it should name `hive-write-docs`
  instead. Renaming a role raises the minor version of the next release.

### Fixed

- The local viewer and documentation site serve the Hive favicon without
  missing-resource requests. The viewer uses the correct image MIME type and
  also supports the default `/favicon.ico` request, without third-party requests.

- A pull request is merged with the method the repository declares or its base
  branch's recent merges show, a merge commit by default (Grok project-g session
  `01a1579f`, 2026-10-20: PR #239 was squashed while the base branch's earlier
  merges were merge commits, collapsing the per-task commits).

- Close deletes a branch merged by squash or rebase, with its clean worktree,
  once `gh` shows its pull request merged from the same head; `git branch -d`
  refused them, so both Grok project-g sessions of 2026-10-20 (`01a1579f`,
  `01a157db`) left orphan branches and worktrees. The retained checkout leaves
  the branch and eligible clean worktrees are removed before branch deletion.

- A process the agent waits on gets a bounded watch besides its exit signal, so
  a hung run still wakes the agent, and a turn that ends with work running says
  what will wake it and the duration or deadline of the current wait (Grok project-g
  session `01a1579f`, 2026-10-20: a hung backend
  integration suite left the session silent until the user asked; issue #95).

- A stalled local integration run is handed to the pull request's CI only after
  confirming that CI runs that suite on pull requests; otherwise it is rerun
  locally or reported as not run (Grok project-g session `01a157db`, 2026-10-20:
  a never-run test was committed on the assumption that PR CI would run it).

- The walkthrough viewer distinguishes local and unknown sources, skips new
  manifests confirmed as tracked in Git, and sets existing tracked copies apart
  without rendering their instructions or changing their pins and retention.
  Ingestion checks opened manifests and resources for hard links. Desktop capture
  previews use the full strip width on screen while preserving narrow-screen
  navigation and the print layout.
- A yes-or-no question, such as an authorization, lists its two options with
  IDs and effects like any other question, and a question tool that returns
  before the answer, such as Codex's asynchronous card, never replaces the
  options in the text. In a Codex Default-mode session on 2026-10-18 the
  Bugbot authorization went out as a bare "do you authorize it?" and a
  history-rewrite authorization put its options only in the asynchronous
  card, which closed at the end of the turn, so the user had to answer twice
  without options.
- The Codex `observe` profile no longer declares `sandbox_mode = "read-only"`
  in the installed role files: Codex restores the session's permissions after
  applying a role (verified on 0.163.0; the 0.155.1 note is consistent with
  this reading), so the key did not reach the child. Profiles frozen in
  earlier releases stay readable, and the renderer drops the key for Codex. A child whose browser is blocked by
  the host's sandbox, such as Codex's default `workspace-write` without network,
  reports the UI gate as not passed naming the block, and the user lifts it in
  the host's settings (issue #50).

## [0.4.0] - 2026-10-15

### Added

- When a human reviewer is assigned or requested on a pull request, the agent
  reads each of their comments against the code before changing anything, asks
  in the thread when one is ambiguous, applies them blocking-first and verifies
  each one, disagrees with evidence when the code already does what was asked
  or the request would break declared behavior, and replies in each thread.
- The completion report lists each implementation decision the agent took
  without asking, when the user could reasonably have chosen otherwise, with
  its reason and how to revert it, in attended and unattended work alike.
- Pi user-scope installs run `pi install npm:pi-subagents` without a version
  pin, so npm resolves the latest release; an existing pin is left unchanged.

- `hive install` offers `agent-browser` as an optional capability: in an
  interactive install on macOS arm64 (`brew install agent-browser`) or Linux
  amd64 with Node 24+ and a writable npm prefix (`npm install -g
  agent-browser`), it shows the exact commands, installs the latest version
  after your consent, and runs `agent-browser install` to download Chrome only
  when no browser is found. Commands run without a shell or `sudo`, with a time
  limit; a failed step is reported without touching the installed core.
  `hive doctor` now names `hive install` for a missing `agent-browser` or
  browser. Elsewhere the capability stays manual. This adds an installation
  route, so the next release raises the minor version.
- Grok user scope installs `~/.grok/hooks/hive-read-whole-references.json`, a
  `PreToolUse` hook on `read_file` that runs the hidden `hive grok-hook
  read-whole` subcommand to drop `offset` and `limit` when a session reads a
  Markdown file under the shared skills directory (at most 1000 lines and 64 KiB),
  so references are read whole. It fails open and never denies a call. State gains
  the `hook` record kind, which older managers reject; a plan built from a `go run`
  or temporary binary that would install it is refused.
- Optional OpenCode V2 context loader, delivered inactive at user scope as
  `hive/context-loader/{index.js,context-loader.json}`, outside auto-discovered
  `plugins/`, with no `package.json`. Explicit
  native activation supplies canonical references only for `hive-review-plan` and
  `hive-review-harness`; it does not classify prompts, change permissions or
  enforce compliance. The manager generates its script snapshots and metadata
  schema 2 from the validated release payload; requests read no reference files
  or metadata. Canonical references retain one editorial home. Refresh requires
  regeneration and plugin reload, not editing installed Markdown. The derived
  files use existing ownership, drift and recovery machinery; their SHA-256
  digests record provenance, not cryptographic authentication. Activate the
  installed `hive/context-loader` directory, not the source template. Remove the user-owned plugin entry
  before uninstalling or downgrading to content without it.
- Declared reading-footprint scenarios report unique source bytes and characters,
  including required procedures and selected activity entrypoints, separately
  from actual tokens. New offline packages use manifest v2 and include the loader
  source; the current manager still verifies v1 packages. Older v1-only managers
  cannot verify v2 packages. This optional integration meets the minor-version
  feature criterion; no release number is assigned here.

- The route question can offer an iterative route when the work alternates
  investigation and implementation toward one measurable objective. Its option
  states the objective, how it is measured, the number of rounds the agent
  proposes, and when it stops. Once you choose it, the agent reports each round
  in one line and keeps going within local editing and verification; it stops
  and asks when the objective is met, the rounds run out, a round brings no
  measurable improvement, a step needs an effect the route does not cover, a
  round needs a plan, the scope changes, or a decision is yours.

### Changed

- Children never receive the parent's conversation history: when the launch
  tool offers to pass it, the agent launches without it, since the brief
  carries what the child needs and inherited history never delivers the skills
  the parent read. Children never launch children of their own, and a child
  that cannot finish alone reports it; the ten implementer roles say so.
- Before calling a change mechanical, the agent checks whether the code it
  alters also serves behavior the request did not name, such as a shared
  helper, parser or option; if it does, the change alters a contract and is
  not mechanical.
- A failure you report, such as a bug, an error or a regression, with or
  without evidence, enters through Research unless the same message asks for
  the fix: the agent confirms the cause first, then asks in one round whether
  to track it and how to continue, and Build asks the delivery and review
  questions when it starts.
- `hive-verify-task` runs on its configured verifier model where the host sets
  one, as a preference rather than a condition: the agent no longer compares
  models before each launch, asks which model to use, or discounts a verdict on
  the child's own statement of its model. What makes the verdict independent is
  a fresh context and a brief without the implementer's report or claims; the
  verifier never runs on a smaller model or lower effort than the implementer,
  and when it cannot run it is retried once on the implementer's model before
  the agent asks.
- When an MCP server or other integration the task needs fails to connect or
  authenticate, the agent says so in its next message, names what it uses
  instead and what that source cannot show, and the action that restores it,
  instead of substituting another source silently.

- A research child cites a live observation by the exact read-only command that
  produced it, so the parent reruns it unchanged instead of rewriting the query, and
  children that share a question get disjoint scopes so none repeats another's reads.

- The browser tool follows the situation: `agent-browser` for journeys, UX review,
  screenshots and measurements, Chrome DevTools MCP for audits and performance traces
  or an independent reproduction, Playwright MCP only without `agent-browser`. A child
  never installs a missing browser tool; it reports the install commands and the user
  authorizes once. The frontend, UI design and task-verification roles now read the
  browser rules and use only the browser tool their brief assigns.

- `git-workflow` no longer prescribes a worktree location: agents use the host's own
  worktree feature or the repository's documented place, never a temporary directory,
  make sure an in-repository worktree path is ignored, and record each worktree they
  create in persistent memory so another session or host can resume it; `flow-close`
  updates that record when it removes the worktree. Agents create a worktree only when
  the current checkout holds others' changes or a non-base branch, another task writes
  in the repository at the same time, or the task needs two checkouts at once; otherwise
  they create the branch in the current checkout.

- OpenCode V2 role profiles now use OpenCode Go models instead of GitHub Copilot:
  `opencode-go/deepseek-v4.1-flash` for execution, `opencode-go/deepseek-v4-pro`
  for reasoning and `opencode-go/glm-5.3` for the verifier.

- The global core retains essential boundaries and explicit read conditions while
  canonical skill references hold reporting, questions, delegation, artifact
  details and project settings. Reporting remains required before every chat
  reply, including ordinary answers without citations. Smaller global text is
  not a claim of lower total context or better model reliability; the declared
  plan/build source union can grow.

- A research round about work you could start now ends with the route
  question directly: the routes with the flow each one runs, keep
  investigating, or stop at the findings. The agent no longer first offers to
  show recommendations. With a question card that waits for your answer, the
  message keeps the explanation and one summary line per question with the
  recommended option, and the options are in the card; without one, or after a
  dismissal or timeout, the options are written in the message, and a
  dismissed card is asked again in text. After each answer the agent says in
  one line whether it settles the question, opens the next round, or returns
  the work to an earlier flow, and what that invalidates. The size check on the
  global guidance now only reports its size and no longer fails.
- A ready plan is summarized in the conversation, not only saved to its file:
  the objective, the decisions in force, each task in one line, the checks,
  the delivery, what is still open, and the plan's path. The summary ends with
  the question whether to start Build now or stop with the plan ready.
- Findings from a review that runs inside work you already authorized are fixed
  as part of that work, without asking again; a review you request on its own
  still does not authorize fixes.
- Work that will not end in a Git delivery gets the review question once, if
  that choice is still open, before the first edit instead of a separate stop
  when the review is due.
- After the one follow-up review, a new finding whose fix is small, inside the
  change and touches no contract is fixed with a test, without another review
  round, and the report says it was fixed without review; anything larger comes
  to you as a decision.
- `hive-research` returns a bounded reply: the answer, a status with its stop
  reason, each deciding claim with a locator and excerpt, counterevidence and what
  it did not check. `flow-research` checks those claims by opening their locators,
  gives each research child a stop condition, routes long state collection to
  `hive-read-state`, and uses the global evidence labels; independent children
  launch together.

### Fixed

- OpenCode roles no longer fail to launch with `Variant unavailable`: the execution profile uses `high`, the profiles declare the variants each OpenCode model offers, and an effort a model lacks (a role's `medium`) maps to the nearest offered variant; a test renders every role and fails on an unoffered variant. Existing installations need the rebuilt binary and `hive update` with this content: an installed release keeps its frozen profiles, and an older manager rejects the new `variants` key.
- UI review captures go to the work's `_support/workspace/<date>-<work>/images/`
  folder again: `flow-build`'s verification reference still pointed to a global
  rule that had moved to `artifact-layout`, and asked for a temporary destination,
  so a session saved its captures where a restart erased them.
- A side finding becomes a proposed ticket only when its failure can start from an
  input or state the running system can produce; one traced only inside a component
  stays in the report as unconfirmed. The close question marks which findings it
  recommends opening.
- The `automatic` delivery mode never stops for human validation. When the project's
  guidance requires one for a change, such as a visual check of a changed screen, the
  delivery question marks `automatic` unavailable for that change and names the rule,
  instead of offering it and stopping before the merge anyway.
- UI review and in-vivo rounds are shorter: the agent seeds the walk's data and
  passes its records to the children instead of having each one create them through
  the interface, the UI reviewer no longer repeats the functional journeys the in-vivo
  check owns, and each child stops after one observation per area, viewport and theme,
  reporting a check that hangs or fails twice as not verified.
- A stuck browser command no longer stalls a UI walk for minutes: each `agent-browser`
  command runs under a wrapper that ends it after about 45 seconds, a command that
  hits that limit is treated as a wedged session (doctor, close, fresh session), and
  options in custom selects are chosen by click rather than keyboard.
- Read-only roles on Grok can no longer write files with Grok's `write` tool: the
  observe deny list named only `Write`, which Grok ignores, so a review child wrote
  its notes file. The list now names the tool ID `write`.

## [0.3.3] - 2026-10-10

### Added

- An urgent production fix has its own route: it enters the base branch and is
  promoted at once through each environment, in order. When a promotion would
  carry work you are holding back, the agent offers a hotfix branch from
  production as a separate decision, only where the project's branch policy
  accepts it, and merges that same branch back instead of cherry-picking. A
  short postmortem is offered at close.

### Changed

- When the work needs its own checkout, the agent creates the Git worktree
  where the repository's guidance places worktrees, otherwise in the sibling
  folder `../<repo>-worktrees/<work>`, never inside the repository or in a
  temporary directory. It names each worktree in its report and removes it
  with its branch at close. Worktrees made by a host's own feature keep the
  host's location.

### Fixed

- Environment branches after the base branch, such as `qa` and `production`,
  again receive changes only through the promotion path: no direct commit,
  push, cherry-pick, or hotfix, and every deviation is asked per push, even
  under unattended delegation.

## [0.3.2] - 2026-10-09

### Added

- The documentation site includes a new architectural Hive social preview image
  with Open Graph and X image metadata on every page, plus a branded homepage
  sharing title.

### Changed

- A message that waits on the user ends with one fixed pause line, such as
  "**Esperando tu decisión:**", instead of burying the choice in a report or the
  pending list. Research ends each round of findings by offering to show the
  recommendations, and a plan decision that changes the design is presented at
  once under a pause label.
- A work item is a ticket or the scope you authorized, not each task of a
  plan: between tasks the agent reports progress and continues. When work
  continues a plan in progress, the closing question's continue option covers
  all remaining tasks and asks once for the permissions they still need, and
  the agent no longer suggests a new session in the middle of that plan.
- While authorized work remains, the agent sends each progress line together
  with its next action, so the turn does not end on an announcement, and it
  answers a question or notification in one line and keeps working. Each build,
  deployment, or CI run it starts gets a completion signal before its turn ends,
  preferably the host's own monitor or watch tool.
- When work resumes or continues a plan, for example after a close, the agent
  lists the remaining tasks in the host's task list again.
- A plan's change record quotes the user's request verbatim, and the
  acceptance criteria of each ticket it names with the date they were read, so
  requirements are not lost to paraphrase on the way to the implementer.
- An implementer of a plan task reads the task, the quoted request, and the
  acceptance criteria it closes from the change folder; the delegation brief
  points to them instead of paraphrasing them.
- When the delivery mode makes commits, the agent commits each plan task once
  it is verified, so every commit holds one verified task and its fix rounds.

### Fixed

- Every choice the agent asks for, including decisions, routes, the close
  question, and yes-or-no offers, is written complete in the message: context,
  options with their effect, and the recommended one with its reason. The native
  question card of each host is used as a shortcut and written to stand alone,
  so the decision survives when the card or the message is hidden.

## [0.3.1] - 2026-10-08

### Changed

- When diagnosing a failure that can still occur, the agent first runs a command
  or observation that shows the exact symptom, and only then forms hypotheses or
  edits code. When it cannot build one, it says what it tried and asks for a
  reproducing environment, a captured artifact, or temporary instrumentation.
  Incident mitigation does not wait for it.

### Fixed

- Work folders under `_support/` carry the change id with words that identify
  the work, shortened when long, never the ticket key alone; without a change
  they use the ticket key followed by a short description.

## [0.3.0] - 2026-10-07

### Changed

- Unattended delegation also starts when you say you are leaving, such as going
  to sleep, while authorized work is running. It lasts until that work completes
  or you return, decides open questions itself and reports each decision with how
  to revert it. Irreversible or destructive actions stay forbidden.
- Before handing a pending item to you, the agent checks its premise and whether
  the session can do it itself. Closing a work item also restores local state the
  task changed.
- A restriction enters project guidance, a plan, or a question option only when a
  source states it or you decided it.
- Questions asked in text give each option one line; shared effects and
  unavailable routes are stated once after the options.
- The README and `llms.txt` link the documentation site, and the site header
  links the GitHub repository.

## [0.2.1] - 2026-10-06

### Added

- Documentation site in `site/`, with one page per flow (research, plan, build,
  close), published at https://hive.tricell.tech/ from this release on.

### Changed

- The `starlight-docs-site` template pins Astro 7.3.5, Starlight 0.42.4, and
  pnpm 12.8.1, denies the `esbuild` install script it does not need, and ships a
  `biome.json` so `pnpm lint` ignores build output.
- `README.md`, `llms.txt`, and pages of the documentation site are updated in
  the same pull request as any change to what they state.
- `CONTRIBUTING.md` defines what the version number tracks and when a release
  raises the minor or the patch version.

## [0.2.0] - 2026-10-05

### Added

- One-line installation: `curl -fsSL https://hive.tricell.tech/install.sh | sh`
  runs `get-hive.sh`, which downloads the latest release package, verifies its
  checksum, keeps it in `~/.local/share/hive/packages/`, and runs its
  `install.sh`. `--dry-run` previews the installation without changing any host
  (the package is still downloaded and kept; add `--hosts` when no terminal is
  available), and `--version` selects a release (#11).

### Changed

- `git-workflow` asks pull-request descriptions to state whether a revert fully
  undoes the merge and what the change would affect if it were wrong.

## [0.1.0] - 2026-10-05

First public release.

### Added

- Shared guidance layer for deliberate work with coding agents: authorization,
  preservation, evidence, and artifact-placement rules.
- Activity skills: `flow-research`, `flow-plan`, `flow-build`, and `flow-close`.
- Specialist role definitions with bounded tasks, owned paths, and evidence to
  return.
- Go manager with the commands `install`, `status`, `doctor`, `update`, `plan`,
  `apply`, and `recover`. It previews destinations, checks ownership and drift,
  preserves user content outside managed resources, and supports recovery.
- Six host adapters: Claude Code, Codex, Grok Build, Pi, OpenCode V2, and
  Cursor CLI.
- Downloadable packages on GitHub Releases for macOS Apple Silicon (arm64) and
  Linux arm64 and amd64. Each package includes the executable, content,
  verification inventory, `LICENSE`, and `THIRD_PARTY_NOTICES.md`, and installs
  offline with `./install.sh`. Installation refuses a package that lacks the
  license files, and a content test keeps the notices in sync with `go.mod` and
  the Go toolchain.

### Removed

- The `bootstrap.sh` online installer and the `hive bootstrap` subcommand.
  Install from a complete package or a source checkout instead. State written by
  the retired subcommand (an `installer` field) is still read and ignored.
