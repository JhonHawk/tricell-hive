# Join the workspaces

Read at [monorepo](../SKILL.md) step 5, and at step 2 for the version policy. Each ecosystem gets one workspace at the monorepo's root: one file that lists its members, one lockfile, and internal dependencies that resolve to the local package. Ecosystems outside this file follow their own tool's workspace documentation with the same three outcomes. Each section names its official source and the date it was read; read it again when the installed tool's version is newer than the one it describes.

## pnpm

- **Workspace file:** `pnpm-workspace.yaml` at the root, with the members as globs under `packages:`, such as `apps/*` and `packages/*`.
- **Lockfile:** one `pnpm-lock.yaml` at the root; delete the members' own lockfiles.
- **Internal dependency:** `"@org/ui": "workspace:*"`, or `workspace:^` to publish with a caret range; pnpm replaces the protocol with the real version when it publishes.
- **Shared versions:** a catalog in `pnpm-workspace.yaml`, referenced as `"react": "catalog:"`, keeps one version for every member.
- Source: pnpm, [Workspace](https://pnpm.io/workspaces) and [Catalogs](https://pnpm.io/catalogs), read 2026-12-08.

## npm

- **Workspace file:** the root `package.json`, with the members as paths or globs in `"workspaces"`, and `"private": true` so npm refuses to publish the root.
- **Lockfile:** one `package-lock.json` at the root.
- **Internal dependency:** the package's name and a version range its local version satisfies; npm links the local package into `node_modules`. npm has no `workspace:` protocol.
- Source: npm Docs, [workspaces](https://docs.npmjs.com/cli/using-npm/workspaces), read 2026-12-08.

## Yarn

- **Workspace file:** the root `package.json`, with the members as globs in `"workspaces"`, and `"private": true` so the root is never published.
- **Lockfile:** one `yarn.lock` at the root.
- **Internal dependency:** `"@org/ui": "workspace:^"` or `"workspace:*"`; Yarn replaces the protocol with the real version when the package is published with `yarn npm publish`.
- Source: Yarn, [Workspaces](https://yarnpkg.com/features/workspaces), read 2026-12-08.

## Go

Choose with the user between two forms:

- **One module per directory, joined by `go.work`.** Each moved module keeps its own `go.mod`; `go work init ./apps/api ./packages/lib` at the root makes the local modules resolve to each other while building. Go's documentation advises against committing `go.work`, since it can override a developer's own `go.work` from a parent folder and make CI test the workspace instead of each module's own requirements; it allows it when the modules are developed only with each other. Ask the user whether the moved modules are consumed apart, and commit it only when they are not.
- **One module at the root.** One `go.mod` for the whole repository; each moved package's import path becomes `<root module>/<dest>/…`.

Either way a moved module's path changes, from `github.com/org/api` to a path under the monorepo, such as `github.com/org/mono/apps/api`: change its `module` line and every import of it in one adaptation pull request. Leave the origin's tags as they are, since Go expects a published version never to change. Tags follow two rules:

- **Imported tags** keep the inert prefix `<name>-` that [import](import.md) gives them. They point at commits whose `go.mod` declares the old path, so they are not versions of the new path.
- **New versions** of a module in a subdirectory are tagged with the subdirectory as prefix, `<dest>/vX.Y.Z`, such as `apps/api/v1.5.0`, only after the `module` line names the new path. Continue above the last version published from the origin, so its history reads as one sequence. A new major version is optional, since the new path is already a new module; a `v2` or later tag needs the `/v2` suffix in the module path.

Source: Go, [Go Modules Reference: VCS version, go.work files](https://go.dev/ref/mod) and [Tutorial: multi-module workspaces](https://go.dev/doc/tutorial/workspaces), read 2026-12-08.

## Python with uv

- **Workspace file:** the root `pyproject.toml`, with `[tool.uv.workspace]` and the members as globs in `members`.
- **Lockfile:** one `uv.lock` at the root, with one consistent resolution for every member; uv's documentation says a workspace does not suit members whose requirements conflict, and the whole workspace shares one `requires-python`.
- **Internal dependency:** the package's name in `dependencies` plus `[tool.uv.sources]` with `<name> = { workspace = true }`.
- Source: uv, [Using workspaces](https://docs.astral.sh/uv/concepts/projects/workspaces/), read 2026-12-08.

## Dart and Flutter

- **Workspace file:** the root `pubspec.yaml`, with `workspace:` listing each member's directory and an SDK constraint of `^3.6.0` or later; each member's `pubspec.yaml` adds `resolution: workspace` and the same SDK floor.
- **Lockfile:** one `pubspec.lock` and one `.dart_tool/` at the root; pub resolves every member together, so each dependency has one version across the workspace.
- **Internal dependency:** the package's name with a version constraint its local version satisfies; inside the workspace it resolves to the local package.
- **Melos:** version 7 and later run on pub workspaces, with its settings under `melos:` in the root `pubspec.yaml` and no `melos.yaml`, and need Dart SDK 3.9.0 or later; add it only when the task-runner answer of step 2 chose it.
- Source: Dart, [Pub workspaces](https://dart.dev/tools/pub/workspaces); Melos, [Getting started](https://melos.invertase.dev/getting-started) and its migration notes for version 7, read 2026-12-08.

## Versions that differ

`monorepo.py plan` lists each dependency whose ranges differ between repositories. Ask the user one policy for each, in the round of step 2:

- **One version for the workspace**, the newest the members' code supports, recommended, and required by pub, which allows one version of each package, by Go, which builds with one version of each module, and by uv, whose workspace does not suit members whose requirements conflict. Raise the older members in the adaptation pull request, which then runs their tests.
- **Each member keeps its range**, possible in pnpm, npm and Yarn, which can install several versions side by side. The lockfile then holds each version, and a pnpm catalog can align them later.

A dependency whose major versions differ, such as `react ^18` and `^19`, is a migration of its own, and the round names it. In pnpm, npm and Yarn the conversion keeps both ranges until a separate work item raises the older member; in uv, pub and a single Go module, which hold one version, that migration comes first, or the user keeps the older member out of the workspace until then.
