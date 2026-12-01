# Branch cleanup

Read by [flow-close](../SKILL.md) at its cleanup step, and by a hygiene request. [Close cleanup](../../hive-core/close/close-cleanup.md) authorizes removing merged branches and their clean worktrees, and the fast-forward of the base that the helper makes under the conditions below; this procedure grants no other effect.

## Scope and inputs

For a work item, cover each repository where it created a branch, worktree or commit. For a hygiene request, cover the current repository and those named in close records that list a waiting step ([flow-close](../SKILL.md) step 5).

Limit candidates to the identified work's branches. A separate explicit request for broad hygiene can authorize a sweep of earlier branches. Before a full cleanup, stop only processes this work started, move the material its inventory keeps as [support material](support-material.md) sets, return its checkout to the base through [git-workflow](../../git-workflow/SKILL.md), and run from the main checkout. The sweep never switches another checkout's branch. A scoped retry follows [Verify and retry](#verify-and-retry) instead.

For each pass, collect the inputs of [cleanup_branches.py](../scripts/cleanup_branches.py) (`--help` lists its flags); the helper queries neither the tracker nor persistent memory. Refresh Git refs for a full cleanup, not for the scoped retry below:

- **Merged PRs.** For the work's branch, read its PR state, target base and `headRefOid`; for an explicitly requested sweep, list the user's merged PRs into the base with `gh pr list --author @me --state merged --base <base> --json headRefName,headRefOid`. Pass only eligible branches as `--merged-pr <branch>=<headRefOid>`.
- **Non-PR candidates.** `--candidate <branch>` only for temporary or preview branches this work created, or, in a repository without PRs, local branches whose ownership the user's earlier plan, checkpoint or close record establishes. The helper checks ancestry; the flag never proves ownership or permits unmerged commits.
- **Protected inputs.** Each open PR's base as `--open-pr-base`, and each branch named by unfinished work in memory, plans or checkpoints as `--active-branch`: fresh branches with no commits beyond base, closes with a waiting step in their close record, and every active or ownership-uncertain assignment in the [E2E execution record](../../flow-plan/references/execution-record.md). Protect other work regardless of age. For an authorized retry, the pending row for this work alone is not an active-work protection. Keep any separate protection on the same branch. Pass environment branches not already read from `AGENTS.md` with `--env-branch`.

If an input cannot be established, keep the affected candidates and report why: an unavailable PR or memory query is not an empty result. A promotion not yet made is not a reason to keep a branch.

## Plan and apply

Run `python3 -I <flow-close-dir>/scripts/cleanup_branches.py --repo <absolute-repo> --base <base>` with those inputs, repeating each flag per value; read the returned `worktrees` and `branches`, including every `keep` reason, before repeating it with `--apply` and the same inputs.

With `--apply`, the helper first fetches the base from `origin` and fast-forwards the base of the repository's main checkout, even when `--repo` names a linked worktree, only when that checkout is on the base, its base has no commits missing from `origin`, and no incoming file is changed, untracked or ignored there; otherwise `base_update` keeps it and gives the reason and the files. Never update the base another way, such as `git pull`, which can rebase, or a merge over local changes.

The helper retains uncommitted or untracked work, unique ignored material, a busy worktree or one whose process check fails, protected or active branches, and branches still checked out outside a removable worktree. Only ignored build or dependency files, allowlisted generated caches or copies already preserved in the main checkout are disposable. Squash or rebase deletion requires the merged PR head to match each copy being removed; never force worktree removal or delete later or unmerged commits.

If the helper is unavailable, perform only the authorized cleanup whose inputs and preservation conditions you can establish manually; a missing check keeps the affected work, a helper refusal is not bypassed, and the remote branch is deleted before the local one, using safe local deletion except for a verified squash or rebase merge.

## Verify and retry

Use `hygiene.resources` from `--apply` to verify the result. After a manual or partial cleanup, run the helper with the same work and protection inputs and `--verify`, without `--apply`. Supply `--worktree <branch> <absolute-path>` for each worktree recorded for the branch, even when Git no longer lists it. A local missing ref or an empty tracking cache proves nothing about the remote. A failed read-back leaves the affected resources unverified, even when the legacy deletion lists or exit status indicate success.

Reuse the work's receipt. Keep its repository identity, destination fingerprint, `authorized_oid`, and `absence_seen` apart from current observations. Do not replace that evidence with the identity of a new destination, a newer commit or a reappeared ref. If the prior receipt lacks evidence and it cannot be corroborated from the original work or PR, keep the pending item until its identity is established. A missing origin does not establish that the work never used a remote. If a reachable server does not advertise a ref and verification cannot distinguish absence from restricted visibility, keep it unverified unless an authoritative read for that same ref confirms absence.

When retrying a pending resource within the authorized close or targeted request, pass `--resume --resource <kind> <branch>` and the same work and protection inputs. Set the selector from the authorized request, not from stdin. For a non-PR retry also pass `--authorized-oid <oid>` from original work evidence or explicit authorization of that exact commit, never just the current observation. For a worktree include its exact `--worktree <branch> <absolute-path>`. Pipe only that resource's matching JSON row from the receipt to stdin. Do not add `--apply`, fetch or switch checkouts. A scoped retry makes changes only to a remote ref that Git can remove conditionally at the recorded OID and destination. It does not delete a local branch or worktree because Git cannot atomically bind those deletions to both the verified tip and worktree ownership. For those, leave the item pending and use the separately authorized full cleanup only if its safeguards hold.

Update only the selected row. Clear the pending item only on verified absence. For a remote retry, an explicit acknowledgment of deletion of the selected ref with no ref advertised on the follow-up read establishes absence at that cleanup. If the read fails, keep the pending row and its earlier authorization and absence evidence. If the ref advanced, the destination cannot be bound, or the resource reappeared after a verified absence, resolve its ownership before any new cleanup. Git cannot distinguish an unobserved recreation at the same ref and commit.

For protected ignored material, retain the worktree until its owner verifies a regenerable copy or confirms preservation in an authorized protected location. Do not infer that from a directory name, ignore status or file count. A scoped retry preserves ignored material and does not bypass Git's safety checks. If it keeps a resource, record the condition that would let the next authorized pass proceed.

For the [close report](../../hive-core/close/close-report.md#close-report), use the safe categories in `hygiene.resources`, including the worktree's blocker on related rows when it explains their retention. Do not paste raw reasons, errors, command diagnostics or paths to material inside the worktree into the report or receipt. Share known repository, branch and worktree identifiers only within the authorized audience.
