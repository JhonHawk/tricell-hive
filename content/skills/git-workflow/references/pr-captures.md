# Pull request captures

Read at [git-workflow](../SKILL.md) step 6 when the verification walk produced captures, on resume and at close for a PR with captures, and before editing its body. Decide PR uploads here, independently of inline display, viewer publication and ticket attachments. Never commit the captures. Keep the originals until [retention](../../project-layout/references/layout.md#retain-evidence) allows removal.

## Where they may go

Check before writing the body: `gh pr create --help` lists `--attach`; the remote's host (`gh repo view --json url`) is github.com, or another host `gh` is signed in to (`gh auth status`), which is a GitHub Enterprise Server; and the repository's visibility (`gh repo view --json visibility`).

- **A private or internal repository on github.com:** attach the selected comparison. Only people with access to the repository can view an uploaded image, so the delivery answer that opens the pull request covers it.
- **A public repository, or any repository on GitHub Enterprise Server:** an uploaded image is visible to anyone with its URL, and removing the reference does not delete it; only GitHub Support can. Attach only captures that show seeded data and test accounts, with no internal URL and no real email address, and only after the user authorized the public upload for this work. Ask that once per work, as a decision of the delivery round or of the plan's effects round, naming the repository, how many images and what they show; when no answer covers this work by the time the body is written, ask it then, before the push.
- **Otherwise,** when `--attach` is missing, the host is another forge, the authorization is missing, or you cannot tell that a capture shows only test data: keep the body in its text form, add one line that names the captures as kept locally, and upload nothing.

## The table

For authorized visual attachments show one comparison row per PR after the acceptance criteria, even across multiple screens, widths and themes. Take the recorded primary key of [this unit](../../hive-core/ui/walkthrough.md#record-a-revision), its [before capture](../../hive-core/ui/before-captures.md) and the final verified render of the same variant. With the register's prefix run `pair --key KEY --revision BUILD` against the exact reviewed build. Use the returned work-relative `before` and `after` paths for the cells and `before_id` and `after_id` for protection. Attach only those files when permitted. Keep the other variants local. Do not compare pictures to pick a row.

```markdown
| View · state · platform · width · theme | Before | After |
| --- | --- | --- |
| <primary variant> | ![Before](<before-path>) | ![After](<after-path>) |
```

For a new screen with a missing original, write `New screen` under `Before`. For a removed view use only its verified base receipt and write `Removed view` under `After`. Explain any other missing side. Note different test data under the row. If the base, variant or final revision cannot be confirmed, use text and report the gap. Do not substitute a prior iteration or another PR's image. On correction update the same row, keeping a confirmed URL for an unchanged side. Preserve published history outside this PR.

Before upload check the draft and attachment list against that row. Remove extra comparison rows from your draft and omit their uploads. Preserve unrelated user content. Before each authorized creation or edit, [protect the inputs](../../hive-core/ui/walkthrough.md#record-a-revision) and record the [attempt](../../hive-core/plan/checkpoint/resume.md#attempts-and-resumption) with the repository, branch pair or PR number and each capture's ID, file and position.

## Upload and edit

- Write the body file in the work's `workspace/YYYY-MM-DD-<work>/` folder and reference each image by its path relative to that folder, since `gh` resolves a body file's paths from its own directory. Pass each image to `--attach` by its absolute path, since `--attach` resolves from the working directory, using only the selected row: `gh pr create --body-file <file> --attach <absolute path> …`. `gh` uploads each one and rewrites its reference to the uploaded URL. Never stage an image.
- When some uploads fail, `gh` still creates the pull request, prints its URL and exits non-zero: take the number from that URL and never run `gh pr create` again. Save the published body with `gh pr view <n> --json body --jq .body` into a file in the same folder, keep the local references of the failed images in it, and run `gh pr edit <n> --body-file <file> --attach <absolute path> …` with only those images.
- Every later edit of the body, such as the review result step 6 adds or a corrected capture, starts from the published body saved the same way, never from the first body file, whose local references would replace the uploaded URLs. For a corrected cell use its new local path and pass it with `--attach`.

## Read back

After each create or edit, including a partial upload, read the body with `gh pr view <n> --json body`. Check that the comparison has only the intended row. Match each expected capture to its uploaded URL in the right cell on the repository's GitHub host. Confirm no local path remains. Save each verified URL, capture identity, PR and attempt ID as [evidence](../../hive-core/plan/checkpoint/resume.md#saving-evidence). A missing, wrong or unconfirmed reference stays pending with its original. If the command outcome is unclear, reconcile the existing PR and uploads before retrying.

On resume and again at close, check `gh pr view <n> --json state,mergedAt,body`. Compare the exact references in the published body. An open PR, an unmerged close or an uncertain state leaves the originals pending. Only the URL still present in the merged body, or the independently verified ticket attachment, can replace its original under [retention](../../project-layout/references/layout.md#retain-evidence).
