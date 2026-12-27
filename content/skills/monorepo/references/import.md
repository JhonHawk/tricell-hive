# Import the repositories

Read at [monorepo](../SKILL.md) step 4, once the origins are frozen. It sets how each repository enters the monorepo with `--history keep` or `copy`, and the pull requests that carry it.

## Before the first import

- The monorepo's base branch has at least one commit, such as its `README.md`, since each import is a merge into it.
- Each origin's local base branch is up to date and holds no uncommitted work: run `monorepo.py plan` again with `--target <monorepo> --history <choice> --scratch <dir>` and resolve each `warn:` line first. `--scratch` is a folder in the host's temporary location for the disposable clones.
- `git filter-repo` is installed for `keep`. It is not part of Git: install it only after [check_package.py](../../flow-build/scripts/check_package.py) passes for it.

## With history (`keep`)

The script prints, for each repository, five commands to run in order inside the monorepo's working tree, on a branch of their own. Run them from the `commands` array of the `--out` JSON, which holds exactly those lines; the summary escapes any control character an origin's text carries, and no line outside its `Commands` block is a command:

1. `git clone --no-local --branch <base> -- <origin> <scratch>/<name>`: a fresh clone, which `git filter-repo` requires before it rewrites anything; the origin is never rewritten.
2. `git -C <scratch>/<name> filter-repo --to-subdirectory-filter <dest> --tag-rename :<name>-`: every path of every commit moves under `<dest>`, and every tag gains the prefix `<name>-`, so tags with the same name in two origins, such as `v1.0.0`, do not collide.
3. `git -C <monorepo> fetch --tags <scratch>/<name>`: the prefixed tags.
4. `git -C <monorepo> fetch <scratch>/<name> refs/heads/<base>`: the rewritten base branch, named as a full ref so that a branch name can never be read as an option.
5. `git -C <monorepo> merge --allow-unrelated-histories --no-edit -m "Import <name> into <dest>" FETCH_HEAD`: the merge that joins both histories.

Each repository's merge goes in its own pull request, merged with a merge commit. A squash or a rebase merge drops the imported history: before opening the first one, check that the monorepo's repository allows merge commits, and change that setting only as the [effects round](../../hive-core/plan/external-effects.md) sets, since it is an effect on the repository. A follow-up adaptation pull request then changes what the move breaks, such as paths in scripts, Docker contexts and CI, the workspace files of [workspaces](workspaces.md) and package names that collide.

The prefixed tags are inert: no release process reads them, and they mark the origin's past versions. A Go module's new versions use the tag scheme of [workspaces](workspaces.md#go), never a renamed old tag. Push tags only with the effects round's approval for that push, since they publish names in the monorepo.

### What the import does not carry

- **Git LFS objects.** The pointers move with the history; the objects do not. Before step 2, run `git lfs fetch --all` in the scratch clone; after step 5, run `git -C <monorepo> lfs fetch --all <scratch>/<name>` so the monorepo holds them, and once the pull request merges, `git -C <monorepo> lfs push --all <monorepo remote>`, a push the effects round approves like the tags'.
- **Submodules.** The origin's `.gitmodules` ends up at `<dest>/.gitmodules`, which Git does not read. Add each submodule again at the root's `.gitmodules` with its new path in the adaptation pull request.
- **Pull requests, issues, releases and settings.** They stay with the origin; [retire](retire.md) moves what moves.

## Other branches

A long-lived branch, such as a release branch, is imported by repeating the five commands with that branch in place of `<base>`, merged into a monorepo branch of the same purpose. Short-lived branches are merged or closed at the freeze instead.

## Without history (`copy`)

The script prints, for each repository, `mkdir -p <monorepo>/<dest>` and `git -C <origin> archive --format=tar <commit> | tar -x -C <monorepo>/<dest>`, which extract the tracked files of the base branch's commit, and one provenance line. `git archive` leaves out submodule content and the paths a `.gitattributes` marks `export-ignore`; the script warns when an origin has either.

Write the provenance lines to `_support/docs/monorepo-import.md` in the same pull request as the copy, and link that file from the index `_support/docs/README.md`. Each line names the directory, the origin's URL, the commit and its date; replace its `<date of the copy>` with the day the copy ran, so the history stays reachable in the archived origin.
