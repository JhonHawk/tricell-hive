# Hive repository guidance

> **Audience:** this file governs agents that maintain Hive inside this repository. It is not guidance for using Hive in other projects and not a file to copy: Hive's distributable guidance lives in `content/`, and [README.md](README.md) and [llms.txt](llms.txt) describe the project for users and agents.

Hive currently targets Claude Code, Codex, Grok Build, Pi, OpenCode V2, Cursor CLI, and Antigravity. A target may be uninstalled or unverified on a given machine.

## Hive

- Project: tricell-hive
- Base branch: development
- Environments: development → master
- Tracker: GitHub Issues · JhonHawk/tricell-hive
- Specs: _support/openspec

## Evaluating Hive

Start with what the user needs to accomplish and protect. Hive's current design, including these instructions, is open to question. When a test requires a particular step or file, identify the outcome it protects and consider whether another design could preserve it.

For a design from scratch, describe the desired behavior before mapping it to existing flows, skills, roles or files. Distinguish user requirements and verified host limits from implementation choices. Judge keeping, changing or removing a mechanism by the same outcomes, failure cases and costs. Include evidence that challenges the preferred option.

Assess the merits of a design separately from the cost of migrating to it. The instructions in force still govern the work. A proposal grants no authority to change them or to implement the design.

## Guidance structure

These conventions apply when editing the current distribution. A replacement design can organize the work differently.

- Keep basic authorization and artifact placement available even when no activity skill loads. Put an activity's essential procedure in its `SKILL.md`. Link situational references where they apply and say when to read them. Discovery alone gives no evidence that a host loaded a skill or followed it.
- Keep the existing loading limits. `tests/content/skill_size_test.go` checks 16,000 bytes per `SKILL.md` and 24,000 bytes per other whole-read file. `tooling/management/stage_packet_margin_test.go` reserves 500 bytes below the 24,000-byte packet limit. `tests/content/leaf_skill_test.go` checks 4,000 bytes each for `hive-typescript` and `hive-core/principles/go.md`. Split by responsibility when needed. Preserve the rule's meaning and get the user's decision before raising a limit.
- Scripts in distributed content, `hive` commands and repository tools run by agents print only what the next decision needs, at most 8 KB on realistic inputs. Show what changes, what stays and why. Put full detail in a named file or behind `--full`. Test the cap for each command on a realistic fixture. See [the session review rubric](_support/docs/harness-engineering/session-review-rubric.md) «Timeline and parallelism».
- When authoring, moving, or removing distributed skills, agents, or their resources, read `_support/docs/architecture/instruction-resources.md` for canonical references, dependency checks, and runtime resolution.
- Describe shared behavior by capability and give a fallback when the host may lack it. Name a specific host or tool when the distinction affects what the agent must do. See `_support/docs/architecture/agent-delivery.md` for host differences.
- State when a rule applies and how to tell whether it worked. Distinguish a judgment call from a condition a test can check. Give a reason or an example when it clarifies the boundary. Reserve absolute language for invariants such as authorization, secrets, irreversible effects and preservation. Specify an order when it affects the result. Keep each user-visible format as a literal template in its canonical home.
- Use «Two sets» in `_support/docs/harness-engineering/model-floor.md` for the writing target of the current distribution. See «Measurement» for the scope of observations about particular models.
- Give each rule one canonical home with its steps and exceptions. Link to the relevant section at the point of use, stating when to read it. Keep an exception specific to one use there and identify what it changes. Correct stale copies when editing a rule or its restatements.
- New rules belong in the relevant skill or rule leaf. The global «Rule leaves» index points to `content/skills/hive-core/<domain>/<name>.md`. Register domains in `hive-core/assets/domains.json` and keep the hidden `hive-core/SKILL.md` free of that list. Keep only the minimal invariant in `content/guidance/global.md` when it must act without another read. Move procedure out to stay within the 30,000-byte cap in `tests/content/budget_test.go`. The Codex developer-context entry, `content/skills/hive-core/assets/codex-developer-context.md`, names each message format's elements and links its leaf for the reason in `_support/docs/architecture/agent-delivery.md` «Format channel per host».
- Before changing distributed guidance, trace the affected behavior through global guidance, skills and references, roles, `site/`, `_support/docs/architecture/` and the detectors in `tests/pilot/`. Resolve conflicts, duplicates and ordering. Account for any intent that moves or is retired. List the places checked and the size change of `content/guidance/global.md` in the pull request. A typo or formatting fix that preserves meaning needs only the search.
- In the current integrations, leave the model loop, authentication, tools, permissions and native history with the CLI. Check current official documentation and the installed CLI version before changing host-specific behavior. Add a host-specific mechanism only when the documentation and an observed failure justify it. Distinguish what the vendor documents, what was observed and what you infer.

## README and llms.txt

- `README.md` is the entry point for people: what Hive is, how to install it, the supported hosts, and how to update, recover, or uninstall it, plus a link to the documentation site once the site is published. Each flow's detail lives on the site, in `site/`, not in the README.
- Update `README.md` and `llms.txt` in the same pull request as any change that alters something they state, such as an installation command or flag, a supported host, a requirement, a user-facing manager command, or the repository's top-level folders.
- Update a page in `site/` in the same pull request as any change to the flow behavior that page describes. Pages describe behavior and link to the skill; they do not copy its rules.

## Language convention

- Write distributed CLI instructions and repository documentation intended to guide agents in English, including rules, skills, references, and implementation contracts.
- Write human-facing reports and deliverables in the language of the session, unless the user requests another language. Classify by intended purpose, not file extension or directory; an agent reading a human report does not change its audience.

## Complete research

For a "research completo", cover Hive on the base branch after checking its freshness, external evidence from official documentation, research, developer blogs and firsthand community discussions, and optional reference sources when available. Use the base branch to describe current behavior. Derive evaluation criteria from the user's needs so an alternative can meet them in a different way.

Research findings stay in the conversation unless the user explicitly requests saving them or accepts a concrete retention proposal.

Delegate the three fronts to independent subagents in parallel when capacity permits. The main thread acts as an adversarial reviewer: check source support, challenge assumptions, resolve contradictions, distinguish observations from recommendations, and synthesize the result. Do not accept a subagent's conclusion solely on its assertion; disclose unavailable sources or incomplete coverage. Keep the investigation proportional to the question and preserve the normal authorization boundary: research does not authorize implementation, deployment, or model pilots.

## Workspace locations

Sessions in this repository require the deployed Hive global guidance, whose support-folder rules govern artifact placement here for every task, even when no skill is active. When a session does not show that guidance (for example, a host where Hive is not installed), read `content/guidance/global.md` before writing any artifact.

- Repo-scoped work uses this repository's `_support/`; `_support/workspace/` is git-ignored.
- When a task involves external reference repositories, inspiration sources, attribution or private project decisions, read `_support/workspace/local-context/reference-sources.local.md` and `decisions.local.md` first. Both are local and untracked: never copy their contents, including the names of the reference repositories, into tracked files.
- Worktrees go in the host's native path (`.claude/worktrees/`, `.grok/worktrees/`), which `.git/info/exclude` ignores; never create a `../tricell-hive-worktrees` sibling folder, which the user removed.
- For a requested layout check, cleanup, pruning, reorganization, migration, evidence curation, promotion, or archiving of existing material, read `content/skills/project-layout/SKILL.md`.
- See `_support/docs/architecture/workspace-and-artifacts.md` for explanations and examples.

## Scope and preservation

- A question, research task, or recommendation does not authorize implementation or unrelated fixes. Keep incidental findings separate from the requested work.
- Do not deploy or copy configuration into global tool directories, change global tool settings, commit, push, merge, or delete branches without the user's explicit instruction for that action. Research and recommendations are not that instruction; the delivery and review answers given in the session, or a `Delivery: direct-base` value in a repository's `## Hive` section, count as the user's explicit instruction for the effects the «Delivery» section of [the global guidance](content/guidance/global.md) assigns to them.
- The maintainer's preferred code-review mechanism here is Claude Code's `/code-review`: on Claude Code it is stated in one line instead of asking the review question, elsewhere it informs the Recommended option, and it authorizes nothing by itself.
- Keep credentials out of tracked files, reports, and tool output; protect necessary local recovery copies and exclude them from Git.
- This repository is public. Tracked files, branch and tag names, commit messages, pull request and issue text, comments and release notes name no client project, no client ticket key and not the maintainer's local user name or path: write `org-a`, `project-a`, `ABC-123` for a new example and `/Users/me/` instead (earlier records use `PRJ-<n>` and `PRK-<n>` for replaced client keys), and cite a session by its host, model, session ID and date. Before mentioning a client the list does not hold yet, add it to `_support/workspace/local-context/private-identifiers.local`, a local file as «Workspace locations» sets. The content tests (the text check and the full suite) fail on a listed term and on a `/Users/<name>/` or `-Users-<name>-` path outside the example names; nothing checks names, messages or text outside the tree. Session IDs and this organization's own projects are allowed.
- Preserve user-owned authentication, preferences, native histories, third-party tools, backups, and Engram data. Keep `.engram/config.json` project identity unless the user explicitly asks to change it.
- Do not add dependencies, a runtime, universal adapter, hook system, or build framework for configuration alone. Before implementing a new mechanism, document the verified limitation it addresses.

## Checks by path

This table is the scope `content/skills/hive-core/build/checks.md` reads: list each changed path's command in the plan task's `Verification:` line and run it after the fix. During a round of fixes run only these narrow checks. The full suite, `go run ./tooling/checks full` (`CONTRIBUTING.md` «Run the full local test suite»), gives the candidate its passing evidence once, right before each push, as `checks.md` «Local CI» sets, and also runs after a fix that renames or removes a skill or resource, as `_support/docs/architecture/instruction-resources.md` sets. It skips the tests that print with a real browser, which load the computer: run them, with `pdf`, only for a change to the paths its row names.

| Changed paths | Check |
| --- | --- |
| `content/**` except `content/skills/**/scripts/**` and `content/skills/**/assets/**`, `_support/**`, `AGENTS.md`, `README.md`, `llms.txt`, `CHANGELOG.md`, `CONTRIBUTING.md` | the text check, `go run ./tooling/checks text` (about 100 s) |
| `site/**` | `go run ./tooling/checks site` |
| `tooling/viewer/frontend/**` | `go run ./tooling/checks viewer`, after its `pnpm install` in `CONTRIBUTING.md` |
| `content/skills/**/assets/**` | the text check and `go run ./tooling/checks skills` |
| `content/skills/**/scripts/**`, `tests/skills/**` | `go run ./tooling/checks skills <path>...` with the edited files, which runs only the tests that cover them, or every skill test when it cannot tell |
| `content/skills/create-report/scripts/**`, `content/skills/create-report/assets/print/**`, `content/skills/create-report/references/print-documents.md`, `content/skills/create-prd/scripts/**`, `tests/skills/print_*_test.py`, `tests/skills/shared_browser.py`, `tests/skills/net_log.py` | also `go run ./tooling/checks pdf`, once, on the final candidate |
| `tests/content/**` | If another path requires `text` for the same candidate, list and run `text` once. It includes `./tests/content/...`. Otherwise run `go run ./tooling/checks content`. |
| `tests/pilot/**` | `go run ./tooling/checks pilot` |
| Any other path | `go vet` and `go test -count=1` of the edited packages, with `-race` only as `CONTRIBUTING.md` sets |

Each group runs its commands through `run_check.py`, so a passing run on an unchanged tree and Go version is reused; name several groups in one call, add `--fresh` after changing ignored files, dependencies or a tool version, and `--dry-run` to print their commands. `go run` reports any failure as exit 1: read each command's status from its `== <group>: exit N` line, where 75 means the same check is running elsewhere. The groups and their commands are defined in `tooling/checks/main.go`; its test fails when this table names a group the tool lacks, or misses one.

## Refreshing a local installation

Refresh a local installation only when the user asks, as the rule above requires. **Maintainer checkout only:** when `_support/workspace/maintainer.local` exists in this checkout (an ignored marker the maintainer creates; contributors' clones lack it), each commit or merged pull request that lands on `development` is that request. Refresh right after it lands, following the steps below for what it changed, and report the deployed commit. Without the marker, refresh only on request.

The binary and the deployed content update separately. `go run ./tooling/refresh` brings both to the commit this checkout holds:

1. With the checkout fast-forwarded to `origin/development`, run it without arguments. It changes nothing and lists the commits that the installed binary (`tooling/`, `integrations/` and the Go module files) and the deployed content (`content/`, `integrations/`, `tooling/management/`) lack, other sessions' commits included, and past 25 names a file with all of them. Name them to the user, so a commit the user chose to hold back is not installed with another.
2. Run it with `--apply <commit>`, the commit that list printed. It refuses when the base moved since the list. It rebuilds the binary first, since an older one can reject newer content, then deploys the committed content, never uncommitted edits, to every registered host. When a run stops halfway, run it again, after `hive recover` when its message asks to recover.
3. Report the commits it prints, and tell the user that open sessions need a restart: they load the new guidance only then, except that OpenCode applies edits to its global and upward-discovered `AGENTS.md` files before the next model request, and Codex 0.166 reloaded the global `AGENTS.md` in an open session within seconds of an update (runtime observation, one session, 2026-10-31); start a new OpenCode session for changed roles or skills.

When it refuses, do what its message says; the manual route does not replace a refusal.

- **By hand:** only to install a commit other than the landed base that the user named, or when the installation has no commit record, after asking the user which commit was installed last instead of guessing. From a checkout of that commit with no uncommitted changes, first name the commits each half lacks: `git log --oneline <installed>..HEAD -- <paths>`, with the binary's commit from `go version -m "$(command -v hive)"` and the deployed one from `hive releases --full`. Then update the binary, `bin="$(command -v hive)" && go build -o "$bin.new" ./tooling/cli && mv -f "$bin.new" "$bin"`, and the content, `hive update --source <checkout> --out FILE` with `FILE` in the host's temporary location and `hive apply --plan FILE`. Never build straight onto the installed path: `go build -o` rewrites the file in place, and macOS kills a running process whose signed executable changes, such as the viewer service (`hive view serve`).
- **Release-package installations:** `hive update` updates them to a compatible published release; an installation of 0.8.0 or earlier first runs the 0.9.0-or-newer installer once, as `README.md` «Update, verify, recover, and uninstall» describes. This maintainer checkout uses the explicit source route above.

**Maintainer viewer restart:** when the maintainer marker exists and the integrated changes affect the viewer runtime or its embedded assets, refreshing the local installation also authorizes restarting an already running local viewer after rebuilding the binary. Restart it with `hive view restart` and the same `--home` or `--state-dir` it runs with: it keeps the viewer's port, state directory, TTL and access token, so tabs already open reconnect on their own and keep their access when reloaded to load changed assets. Preserve its registry and stored copies, and verify health, ingestion and the changed runtime or assets. Report the active revision and resulting service state. When `restart` stops the viewer but cannot start it again, such as when its port was taken, tabs already open lose access: say so in that report and add *open the viewer* as a reply, in its waiting line or as a lettered reply of its next-step block, never as a question of its own; when the user accepts, run `hive view start` and then `hive view open`, which opens a new authenticated tab. If the viewer was stopped, leave it stopped. Outside this case, restarting an existing viewer still requires an explicit user request.

`_support/docs/architecture/deployment-manager.md` holds the commands and their limits.

Refreshing a local installation is not a release. Cut a release only when the user asks; propose one in the closing report when the criterion in [CONTRIBUTING.md](CONTRIBUTING.md#releases-and-version-numbers) is met.

## Measurement

CLI behavior pilots are paused by user instruction. Do not resume them without explicit authorization. Recommend a pilot only when it is necessary to resolve a consequential behavior uncertainty that inspection or ordinary tests cannot answer; explain the expected evidence and keep the proposed scope minimal. This pause does not prohibit ordinary non-model tests.

Match the evidence to the claim. A single case can reveal a failure mode. To claim a pattern, report independent observations and the cases examined. To claim an improvement, compare equivalent work and report regressions and uncertainty. Explain what remains a hypothesis. A design recommendation can draw on reasoning, tests, experience, documentation or research without waiting for a failure count or a vendor endorsement.

### Applying changes to the current distribution

These checks apply at implementation. Research and design can explore and recommend alternatives before that evidence is available.

- The user decides whether to adopt a new requirement, cover a gap, add steps for the user, or relax or retire an obligation. Reuse decisions already given for the scope. Removing a duplicate, dangling pointer or circular reference leaves the obligation intact when its canonical rule still applies.
- Before relaxing or retiring an obligation, identify the outcome it protected and check the impact of the change. Use evidence that bears on that outcome, such as comparable real sessions (`go run ./tests/pilot --audit-session`), a test that directly exercises the protection, verified host behavior or current vendor guidance. An authorized pilot alone cannot establish that a protection is redundant.
- When a session failure prompts a new or stricter rule for a situation already covered, require the user's explicit adoption or two independent observations on the current rule version within the [support floor](_support/docs/harness-engineering/model-floor.md). Recurrence alone cannot authorize extra steps for the user. New requirements, uncovered cases and fixes to text that contradicts its own intent or source need no recurrence.
- For that count, require at least one real session. The other observation can come from an authorized qualification or pilot using the rule. Group resumptions and children with their parent and count a run batch once. Identify the served model or label it as configured when unknown. Report evidence from other models, versions or runs without the rule separately.
- For a change that adds a distributed rule, look for text it can replace in the same file and in the instructions loaded with it. List in the pull request the claims removed or considered and why others stay. Include that list when asking to raise the plan/build reading ceiling in `tests/content/reading_footprint_test.go`.

### Session reviews and follow-up

For a failure seen in a session review, keep one Engram watch item under `watch/<slug>`. Include the count, host, model, session ID or run directory, date, rule version and the event that would justify action or reopening. Use `Enforceable: <mechanism>` when a script, test, hook or audit criterion can decide every case from observable inputs and explain the fix. Otherwise use `Enforceable: judgment`. When implementing a correction with a named mechanism, add or fix that mechanism before adding prose. Link issues, change records and reports to the entry.

After integration, check affected issues and watch items against real sessions and authorized runs that exercised the changed rule on floor models. After at least three independent episodes without a recurrence, close the issue as a watch item and record the episodes and reopening condition. This threshold governs issue closure only.

When fixing a failure observed in a real session, cite the observation and failure in the commit message following «Scope and preservation». Keep existing synthetic cases in `tests/fixtures/regression/` unchanged unless the user decides otherwise. Do not add a synthetic case there for a real session.

The session auditor reads existing transcripts without running a model. Change an existing criterion only to correct a missed failure or false result in a real session. Cite the host and session ID and confirm that `go run ./tests/pilot --audit-compare --auditor-ref <base> <sessions…>` changes that status. Report hypothetical misclassifications separately. Test each status emitted by a `--audit-session` criterion with neutral inline transcripts, including a failing case when it can emit fail. Keep transcript files out of Git.

Before resuming a pilot or running any behavior test of a host, once the user authorizes it, read [the pilot procedure](_support/docs/harness-engineering/pilot-procedure.md): what to record, the delivery to use, memory isolation and the cleanup of test records.

Before analyzing a real session, read [the session review rubric](_support/docs/harness-engineering/session-review-rubric.md) and report against it. Add a row there when a review checks something new that the user wants checked again.

## Repository map

- `README.md` — purpose and working boundaries.
- `content/` — distributable Hive guidance, activity skills, and canonical agents; root `AGENTS.md` governs this repository only.
- `integrations/` — host-specific differences; `tooling/` — management interfaces and shared operations; `tests/` — verification.
- `site/` — the documentation site for people; it is not installed.
- `_support/docs/architecture/repository-and-distribution.md` — structure and managed global-instruction block design.
- `_support/docs/architecture/deployment-manager.md` — Go manager commands, ownership, recovery, and verification boundaries.
- `_support/docs/architecture/agent-delivery.md` — canonical roles, native profiles, and inline delivery limits.
- `_support/docs/architecture/workspace-and-artifacts.md` — workspace scope, artifact organization, retention, and hygiene.
- `_support/docs/harness-engineering/README.md` — durable research index and measurement standard.
- `_support/docs/harness-engineering/2026-09-20-portable-harness-research.md` — source-backed host comparison, limits, and evaluation approach.
- `_support/openspec/` — contract specs (installer, viewer, site, branch promotion, and the project-layout, workspace-repo, monorepo plan, personal-rules, skill-registry and qualification scripts), edited in the pull request that changes the contract; other scripts' contracts live in their tests; `_support/workspace/` — ignored working material whose versioning is undecided.

The ReUI rules below apply only to the viewer frontend in `tooling/viewer/frontend/`, whose `src/` holds the component paths they name; `site/` and the report templates of `create-report` keep their own conventions.

<!-- BEGIN:reui-agent-rules -->
## ReUI design rules (every UI edit, follow-ups included)

This project uses an existing design system: ReUI on shadcn/ui. Keep its look. Generic frontend advice (vary fonts or themes, gradients, page-load or staggered reveals, "2-3 intentional motions", Framer Motion) does not apply here, and other design skills lose where they disagree.

1. Use installed components first (`components/ui`, `components/reui`): tables `data-grid`, filtering `filters`, boards `kanban`, modals `Dialog` or `AlertDialog`, toasts `sonner`. Never set height, radius, padding, shadow or motion on them; use `size`, `variant`, `spacing`.
2. Color: semantic tokens. State: `<Badge variant="success-light">` from `@/components/reui/badge` at default size, or Alert variants. Raw palette only for categorical identity, with its `dark:` pair.
3. Spacing: `gap-*` on the parent: `gap-1` to `gap-2` in a row, `gap-3` to `gap-4` between groups, `gap-6` to `gap-8` between sections. Type: `text-sm` body, `text-xs` meta, nothing smaller; never resize FrameTitle or CardTitle.
4. Motion: installed parts already animate; never retime them. Yours: hover `transition-colors`; reveal `duration-200 ease-[cubic-bezier(0.22,1,0.36,1)]`; transform and opacity only; never `transition-all`, bounce, or a stagger on table rows or lists of 20+; at most 1 entrance per view; `MotionConfig reducedMotion="user"` plus `motion-reduce:`.
5. Every data region: empty state with an action, `Skeleton` loading, inline error with Retry.
6. Before UI code, write the plan from `.agents/skills/reui/SKILL.md` in your reply. Before you finish, run its self-check on the files you changed and fix every hit (2 rounds at most). Full rules: `.agents/skills/reui/SKILL.md`. If that folder is missing, call the `reui` MCP tool `get_agent_skill`.

Managed by the ReUI installer. Edits between the markers are replaced on the next run.
<!-- END:reui-agent-rules -->
