# Retire the origins

Read at [monorepo](../SKILL.md) step 9. It sets the order in which each origin stops being the source of truth, so that every step until the archive can be undone and nothing is lost on the way. Each effect is one of the effects round's classes or, when it cannot be undone, its own question, as [effects round](../../hive-core/plan/external-effects.md) sets.

## Before the first step

Retire an origin only when all of these hold:

- the monorepo's CI passes on its base branch with the aggregate check required, as [CI](ci.md) sets;
- each application of the origin deployed once from the monorepo, through its usual environments;
- each package of the origin that publishes has its publishing registered for the monorepo, below, and released once from it or passed its publisher's dry run.

## Order

1. **Pointer.** A commit on the origin's base branch replaces the top of its `README.md` with the monorepo's URL and the directory that now holds it. In the same commit, a Go module adds `// Deprecated: moved to <new module path>` on the line above its `module` directive, which `go` shows to whoever upgrades it. Pushing it is an effect on the origin.
2. **Packages.** Mark each package that will no longer publish from the origin's path or name, when its consumers must change: `npm deprecate <package> "<message>"` on npm, or marking it discontinued on pub.dev. Both can be undone (an empty message for npm, unmarking on pub.dev); ask each as an effect.
3. **Open issues.** Move them before the archive, since an archived repository is read-only. On GitHub, `gh issue transfer <number> <owner>/<monorepo>` moves an issue to another repository of the same owner, with its comments. Across owners or hosts, create the issue in the monorepo with a link to the original and close the original with a link to the new one.
4. **Publishing.** A registry that trusts a CI identity names the repository and the workflow that may publish: register the monorepo's workflow for each package, and remove the origin's entry once the monorepo has published once. npm trusted publishing names the owner, the repository, the workflow file and, optionally, the environment; pub.dev's automated publishing names the repository and a tag pattern, which in a monorepo must tell packages apart, such as `<package>-v{{version}}`. A package published with a token instead needs that token entered in the monorepo by the user, as [CI](ci.md) sets.
5. **Secrets.** The origin's secrets stay until the user decides: deleting one, or revoking a token only the origin used, cannot be undone, so each is its own question. Report each secret name the monorepo did not receive.
6. **Archive.** Archive the origin, which makes it read-only and keeps its history, tags, issues and releases; unarchiving restores it. On GitLab, archive the project. Deleting an origin is outside this skill: it cannot be undone and loses the history a `copy` import points to.

## Report

For each origin: the commit of its pointer, the issues moved with their new numbers, the packages marked, the publishing registered and removed, the secrets left for the user to decide, and whether it is archived. An origin not archived names the step that stopped and why.
