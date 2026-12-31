---
title: Close
description: Close a named work item and handle its remaining resources when you request it.
---

Close handles the remaining hygiene of a work item when you explicitly ask for it. The agent first reports the result as a delivery, with its evidence, omissions and pending actions. Delivery and close are separate events: a sign-off you use to request closure, such as “es todo” or “es todo por el momento”, sent on its own while the agent is not waiting for an answer, closes the current work, and unfinished work keeps what it needs to resume, its stopped containers included. Exiting the host, starting another work item or closing a pull request leaves it open.

## When it starts

Ask to close the work, by command or in natural language. You can also authorize a named work's close in advance when delegating it. If the work is ambiguous, the agent asks which one you mean. A request to clean a particular resource applies to that resource.

```text wrap
/flow-close
Close the export guide work.
Deliver this work and close it when it is done.
```

## What it does

The agent resolves the work from its delivery record or checkpoint and checks its identity and state. It reads the recorded effects before acting, so a repeated close does not post evidence or record time twice. Local captures need no [viewer](/viewer/) action. When the work used the viewer, the agent checks its original ID, authority and publication receipts. Unique images and unresolved uploads stay available. The agent inventories its support material and cleans up eligible branches, clean worktrees, temporary files and processes belonging to that work, and removes the containers it created, with the images it built and the volumes whose data its own commands produced, unless you asked to keep them; asking what is still running is not asking to keep it. The agent can also stop or remove its own containers during the work, once nothing uses them. It counts a container as its own only when it started it under a Compose project name of its own, or with `docker run`, and recorded it; a container of your stack stays yours. It also checks earlier branches of your merged pull requests in the repositories the work touched, preserving protected or uncertain resources. Unique material and resources of uncertain ownership are preserved. A dump, export or resource outside the machine needs your answer before removal.

A work on hold or paused retains the material needed to resume it. If the viewer is unavailable, the agent retains the inputs needed to finish its record and reports the limit. Plans and short records stay local. Close protects branches in use by other work even if it has no plan. It checks the PR state and image references again. An open PR keeps the originals pending. When you close integrated work, Hive can discard an unused draft that a newer capture replaced in this delivery. It checks references first and keeps current views, originals from before the change, approvals, failures and pending uploads. This does not reorganize older folders. A verified upload in a merged PR or a ticket can still replace an original outside the register. The exact procedure and exceptions are in [flow-close](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/flow-close/SKILL.md), [close modes](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/close/close-modes.md) and [close cleanup](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/close/close-cleanup.md).

Research can leave a useful note without a new report. When a record is already needed, Hive can keep the reason for a decision, the source and date, and what to check before relying on it again. Closing work preserves unique notes. It does not discard a document because it is old.

In a linked worktree, Hive can [record generated files and links](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/flow-close/references/branch-cleanup.md#generated-output) during isolated installs, checks and commit hooks. It can follow those outputs through later runs. Reusing a passing result adds nothing to the record. A change made outside a recorded run stays protected. If Git creates a commit but recording fails, Hive reports the commit so the agent can reconcile it without repeating it.

Two checkouts can have independent links at the same path. If another checkout depends on the worktree or Hive cannot establish where a link leads, it keeps the worktree and its branches. For removal, Hive isolates the eligible tree in a private folder beside its original location and checks it again. If another writer takes the original path, Hive preserves both locations and reports where to recover the tree. The report gives a count and a private inventory of exceptions.

## How it ends

If cleanup needs your decision, the agent finishes independent steps and asks once in chat. The closing menu waits. A single letter answers one matching question. If your reply is ambiguous, the agent clarifies the same decision. Once you answer, cleanup continues without a separate confirmation to proceed.

Close reports what it did and what remains. It uses the delivery receipt to preserve decisions and groups independent findings by cause. You can review the details without reopening the work or deciding whether to create a ticket for each finding. Any blocker stays with its owner. See the [close report](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/hive-core/close/close-report.md).

If you can decide on a set of disposable files and links, Hive shows the counts and a private inventory. Approval applies only to that exact set. A changed file or link stops removal. Removing a link leaves its shared target intact. A choice to keep the worktree protects it and its branches on future passes until you change that choice. See [reviewed exceptions](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/flow-close/references/branch-cleanup.md#reviewed-exceptions).

If Git cleanup is partial, the close distinguishes files of unknown origin, changes to recorded outputs and links that may still be in use. It lists what remains or could not be verified. A local branch, its remote copy and its worktree are tracked separately, with a reason and what would unblock each one. You can authorize a retry for just the remote branch without reopening the ticket or touching either local resource. An occupied worktree and both branch copies stay pending. A later explicit close in the same repository retries eligible resources after the blocker clears. A local branch or worktree that still needs removal requires the safeguards of a full cleanup. See [branch cleanup](https://github.com/JhonHawk/tricell-hive/blob/master/content/skills/flow-close/references/branch-cleanup.md#verify-and-retry).

## Related flows

- [Build](/flows/build/) and [Verify](/flows/verify/) report delivery when they reach the agreed result.
- [Deploy](/flows/deploy/) reports the revision and environment it verified.
- [Changes and loops](/flows/overview/) shows where work returns when its scope changes.

For example, after an integration the agent can report **Delivery · PR #42 merged into development. The checks passed.** If you later ask “close the work for PR #42,” its separate report can say **Close · Removed the merged branch and its clean worktree.**
