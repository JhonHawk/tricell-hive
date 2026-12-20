# Retire the origins

Read at [monorepo](../SKILL.md) step 9. It sets the order in which each origin stops being the source of truth, so that every step until the archive can be undone and nothing is lost on the way. Each effect belongs to the scope the effects round asks, one that cannot be undone under its own warning, as [effects round](../../hive-core/plan/external-effects.md) sets.

## Before the first step

Retire an origin only when all of these hold:

- the monorepo's CI passes on its base branch with the aggregate check required, as [CI](ci.md) sets;
- each application of the origin deployed once from the monorepo, through its usual environments;
- each package of the origin that publishes has released once from the monorepo, as [Register publishing](#register-publishing) sets, or the user chose to wait for its next release.

## Order

1. **Pointer.** A commit on the origin's base branch replaces the top of its `README.md` with the monorepo's URL and the directory that now holds it. In the same commit, a Go module adds `// Deprecated: moved to <new module path>` on the line above its `module` directive, and that commit is tagged as a new patch release: `go` reads the deprecation from the latest version's `go.mod`, so an untagged commit shows it to no one. Pushing the commit and the tag are effects on the origin.
2. **Packages.** Mark each package that will no longer publish from the origin's path or name, when its consumers must change: `npm deprecate <package> "<message>"` on npm, or marking it discontinued on pub.dev. Both can be undone (an empty message for npm, unmarking on pub.dev); ask each as an effect.
3. **Open issues.** Move them before the archive, since an archived repository is read-only. On GitHub, `gh issue transfer <number> <owner>/<monorepo>` moves an open issue to another repository of the same owner, with its comments and assignees; labels and milestones stay only when the monorepo has ones with the same name, and an issue of a private repository cannot move to a public one. Across owners or hosts, create the issue in the monorepo with a link to the original and close the original with a link to the new one.
4. **Publishing.** Remove each package's publishing entry for the origin once the monorepo has published it, so only the monorepo can publish. npm trusted publishing lists up to ten publishers per package, each naming the owner, the repository, the workflow file and, optionally, the environment; pub.dev's automated publishing names one repository and a tag pattern per package.
5. **Secrets.** The origin's secrets stay until the user decides: deleting one, or revoking a token only the origin used, cannot be undone, so each is its own question. Report each secret name the monorepo did not receive.
6. **Archive.** Archive the origin, which makes it read-only and keeps its history, tags, issues and releases; unarchiving restores it. On GitLab, archive the project. Deleting an origin is outside this skill: it cannot be undone and loses the history a `copy` import points to.

## Register publishing

A registry that trusts a CI identity names the repository that may publish, so each package's publishing is registered for the monorepo just before its first release from it, an effect of the effects round:

- **npm trusted publishing:** the owner, the repository, the workflow file in `.github/workflows/` and, optionally, the environment. npm drops a configuration whose first publish does not happen within 2 days, so register it right before that release.
- **pub.dev automated publishing:** the repository and a tag pattern that tells the monorepo's packages apart, such as `<package>-v{{version}}`, with a workflow file per package.
- **A package published with a token:** the user enters the token in the monorepo, as [CI](ci.md) sets.

Sources: npm Docs, [Trusted publishing](https://docs.npmjs.com/trusted-publishers); Dart, [Automated publishing](https://dart.dev/tools/pub/automated-publishing); Go, [Go Modules Reference: module deprecation](https://go.dev/ref/mod#go-mod-file-module); GitHub Docs, archiving repositories and transferring an issue, read 2026-12-08.

## Report

For each origin: the commit of its pointer, the issues moved with their new numbers, the packages marked, the publishing registered and removed, the secrets left for the user to decide, and whether it is archived. An origin not archived names the step that stopped and why.
