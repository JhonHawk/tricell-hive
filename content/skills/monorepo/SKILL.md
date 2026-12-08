---
name: monorepo
description: Convert several Git repositories into one monorepo, from a read-only inventory and viability check through importing each repository with its Git history or as a copy with provenance, the package manager's workspace, CI by path, and the reversible retirement of the origins. Use when the user asks to merge, consolidate or convert repositories into a monorepo, or whether they should; not to make a workspace a coordinator repository, which workspace-repo does, nor to organize documentation, which project-layout does.
---

# Convert repositories into a monorepo

A conversion is planned work. Steps 1 and 2 are the research and the decisions of [flow-plan](../flow-plan/SKILL.md), whose plan also asks the [effects round](../hive-core/plan/external-effects.md) for the effects of steps 3, 4, 6 and 9 and the [delivery questions](../hive-core/git/delivery-ask.md); steps 3 to 9 are built with [flow-build](../flow-build/SKILL.md) in the monorepo's repository, one pull request at a time. When a repository to merge lies outside the current project, ask as [scope changes](../hive-core/plan/scope-changes.md#an-external-project) sets before planning any change to it. The name of a new repository follows [infrastructure naming](../hive-core/plan/infra-naming.md).

The plan script only reads: `python3 -I <monorepo-dir>/scripts/monorepo.py plan --repo <path>=<dest> … [--target <dir>] [--history keep|copy] [--scratch <dir>] [--out FILE]` ([monorepo](scripts/monorepo.py)). Each `--repo` names a local clone and its directory in the monorepo, such as `apps/web` or `packages/ui`; the last part of that directory names the repository and the prefix of its imported tags. The script never fetches: bring each clone's base branch up to date before running it, since it imports what the local base branch holds. `--out` writes the full detail as JSON, such as every tag and branch, when the summary's samples are not enough.

1. **Assess, changing nothing.** Run `plan` with every repository; the destinations can wait for step 2, since each defaults to the folder's name. It reports, for each repository, its ecosystems and packages, publication signals, tags, branches other than the base, uncommitted work, submodules, Git LFS, CI files and the names of the secrets its GitHub workflows use; across repositories, the package names and tags found in two or more and the dependencies whose version ranges differ. List each origin's open pull requests and issues with the tracker's CLI, such as `gh pr list` and `gh issue list`. Apply the viability test of [migrate](../project-layout/references/migrate.md#choose-the-layout): the script answers the publication condition from what its files show and leaves the other two as questions; a publication signal fails that condition unless the user retires that contract or keeps that repository out.
2. **Ask one round** with the assessment, as [questions](../hive-core/messages/questions.md) sets:
   - monorepo, or a workspace through [workspace-repo](../workspace-repo/SKILL.md), when the test fails or is undecided;
   - the history, for each repository: `keep` imports it with its Git history, so `git log --follow` and blame reach the origin's commits and its tags arrive with the prefix `<name>-`; `copy` brings the current state with its provenance, leaving the history in the archived origin. Recommend `keep` unless the user wants a clean start or the history holds what must not enter the monorepo, such as a committed secret;
   - each repository's directory, recommending `apps/` for what deploys and `packages/` for what other packages import;
   - the monorepo: a new repository, or one of the origins that grows into it and keeps its history at the root, the others merging in under their directories;
   - each package name found in two or more repositories: which one is renamed;
   - for each dependency whose ranges differ, its version policy, as [workspaces](references/workspaces.md#versions-that-differ) sets;
   - a task runner: none by default; Turborepo or Nx only when the build order or a cache across packages matters, checked with [check_package.py](../flow-build/scripts/check_package.py) before it is added.
3. **Freeze the origins.** Before importing, each origin's open pull requests are merged or closed, its base branch accepts no new commits, and its team knows the date: a commit an origin receives after its import is not in the monorepo. Each of these acts on the origin and is an effect of the effects round.
4. **Import** each repository as [import](references/import.md) sets: one pull request per repository whose merge keeps the merge commit, never squashed or rebased, followed by one adaptation pull request.
5. **Join the workspaces** as [workspaces](references/workspaces.md) sets: one workspace file and one lockfile per ecosystem at the root, internal dependencies pointing at the local package, and the version policy of step 2.
6. **Build CI by path** as [CI](references/ci.md) sets: each job runs for the paths it builds, one aggregate check is the only required one, the secrets the origins' CI used are entered in the monorepo by the user (the script lists their names, never values, as the global «Secrets» sets), and each published package's publishing is registered for the monorepo just before its first release from it, as [retire](references/retire.md#register-publishing) sets.
7. **Consolidate documentation and support material** at the monorepo's root as project-layout's [migrate](../project-layout/references/migrate.md) sets: one `AGENTS.md` with one `## Hive` section, one `_support/`, and each origin's documents moved with their provenance.
8. **Verify** from the root: install, build and test every package; CI passes on the monorepo's base branch with the aggregate check required; each package that publishes passes its publisher's dry run, such as `npm publish --dry-run`, `dart pub publish --dry-run` or `uv build`.
9. **Retire the origins** as [retire](references/retire.md) sets, only after step 8 passes on the base branch, each effect as the effects round sets.

## Limits

- The script lists GitHub Actions and GitLab CI files only, and reads secret names only from GitHub workflows: GitLab CI variables live in the project's settings, so list them with the user.
- An import takes each origin's base branch. Other branches stay in the archived origin unless they are imported as [import](references/import.md#other-branches) sets.
- The script decides nothing that takes judgment, such as a version policy or a CI rewrite: those are the steps above.
- Moving issues between repositories keeps their history only on the same host and owner; elsewhere they are recreated with a link, as [retire](references/retire.md) sets.
