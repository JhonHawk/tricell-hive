# CI by path

Read at [monorepo](../SKILL.md) step 6. It sets how the origins' pipelines become one pipeline whose jobs run for the paths they build, without blocking pull requests that change none of those paths. Each section names its official source and the date it was read.

## What every pipeline needs

- **A job per deployable or package**, running when its directory changes or when a package it depends on changes: list each job's paths from the workspace's dependency graph, not from its directory alone.
- **One aggregate check**, the only one the base branch requires, which passes when every job that ran passed or was skipped for its paths.
- **The origins' secrets**, entered by the user in the monorepo's settings under names that say which application uses each, such as `WEB_VERCEL_TOKEN`. `monorepo.py plan` lists the names each origin's workflows use, never their values; entering a secret is an effect of the effects round.
- **A `CODEOWNERS` file** with each directory's owners when the origins had different reviewers, so each pull request still reaches them.

## GitHub Actions

A workflow skipped by its `on.<event>.paths` filter reports nothing, and a required check from it stays pending, so the pull request cannot merge. Filter jobs, not workflows:

1. The workflow runs on every pull request and on `merge_group` when the repository uses a merge queue, since a required check must also run in the queue.
2. A first job checks out with `fetch-depth: 0`, so the base commit is present, and compares the changed paths against the base, `github.event.pull_request.base.sha` in a pull request or `github.event.merge_group.base_sha` in the queue. It sets one output per job, such as `web=true`.
3. Each build job declares `needs:` on that job and `if:` on its output. A job skipped by its `if:` reports success.
4. The aggregate job runs with `if: always()`, `needs:` every build job, and fails when any of them ended as `failure` or `cancelled`. Only this job is the required check.

A third-party action that computes the changed paths is a dependency: pin it to a commit SHA and check it before adding it.

Source: GitHub Docs, [Troubleshooting required status checks: handling skipped but required checks](https://docs.github.com/en/repositories/configuring-branches-and-merges-in-your-repository/managing-protected-branches/troubleshooting-required-status-checks#handling-skipped-but-required-checks), [Workflow syntax: jobs.<job_id>.if](https://docs.github.com/en/actions/writing-workflows/workflow-syntax-for-github-actions#jobsjob_idif) and [Events that trigger workflows: merge_group](https://docs.github.com/en/actions/writing-workflows/choosing-when-your-workflow-runs/events-that-trigger-workflows#merge_group), read 2026-12-08.

## GitLab CI

Each job lists its paths under `rules: - changes:`, with `paths:` and `compare_to:` naming the base branch, such as `refs/heads/main`, so a branch pipeline compares against the base instead of the previous push. A job its rules leave out is not added to the pipeline; keep at least one job without `changes:`, such as a lint, so every merge request has a pipeline for its merge check.

Source: GitLab Docs, [CI/CD YAML syntax reference: rules:changes and rules:changes:compare_to](https://docs.gitlab.com/ci/yaml/#ruleschanges), read 2026-12-08.

## Deployments and releases

- A deploy job runs for its application's paths and its dependencies' paths, on the base branch or the environment branch the project already uses, keeping each origin's environments and approvals.
- A package that publishes is published from the monorepo only after its publishing is registered for the monorepo's workflow, as [retire](retire.md) sets, since registries that trust a CI identity name the repository and the workflow file.
- A task runner chosen in step 2, such as Turborepo or Nx, can replace the changed-paths job with its own affected-package filter; the aggregate check stays.
