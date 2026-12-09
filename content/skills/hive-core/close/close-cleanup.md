# Close cleanup

Read at a work item's close, before removing, stopping or deleting anything.

At a work item's close these are authorized:

- removing that task's reproducible temporary files and checkpoint file;
- stopping the processes it or its children started, as the global guidance's «Preservation» sets, except a server the host's own preview started ([Show it in the host's pane](../ui/walkthrough.md#show-it-in-the-hosts-pane)), which stays with the host that stops it;
- at every close that stops them, a pause and `hold` included:
  - closing the window of [Sign in for the user](../ui/walkthrough.md#sign-in-for-the-user) with `agent-browser close --session <its exact name>`, the one stop by name instead of by process ID that «Preservation» admits here, since that name carries this session's ID and matches no other session's window;
  - deleting the saved browser states the work wrote in its worktree, which a new sign-in rebuilds, before the branch cleanup would keep the worktree for them; a state saved in the main checkout or the declared workspace, as [Browser tool](../ui/ui-verification.md#browser-tool) places it, stays for later work;
- removing the local containers it started with their volumes and the images it built;
- updating the pending-work records in persistent memory that name it, soft-deleting one left with nothing open, or an abandoned work's own record ([close hygiene](close-hygiene.md#pending-work));
- deleting the work's verification material that its ticket or its merged pull request's body already holds ([support material](../../flow-close/references/support-material.md));
- deleting this work's merged branches and earlier eligible branches of the same user merged into the base in the repositories it touched, with their clean worktrees, and fast-forwarding their base ([branch cleanup](../../flow-close/references/branch-cleanup.md)).

A worktree kept as `container mounts worktree: <names>` stays pending, since Docker recreates a deleted mount source when the container starts. Remove the work's containers before the branch cleanup; ask whether to recreate any other from the main checkout in its compose project (`docker compose -p <project> up -d <service>`).
