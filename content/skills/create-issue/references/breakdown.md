# Breakdown

Read at [create-issue](../SKILL.md) step 3, when the work names more than one change that integrates separately, touches more than one repository, or needs more than 7 acceptance criteria. It sets the parent ticket and its children, their approval and their writes, in place of that skill's steps 7 and 8; steps 4 to 6 apply to each ticket of the set.

## The set

- A child is a change that is integrated and accepted on its own, with its own outcome and criteria, and someone could deliver it and stop there; a layer, step or file that only makes sense inside another change stays in its ticket, whose plan turns it into a task. Cut children as slices that each deliver behavior end to end, not one per layer ("the API", "the screen").
- The parent states the outcome the children share, what is out of scope for the whole set, and its children. A set has at least two children; with one, write one ticket. A set whose children hang from a tracker project has no parent ticket, as [project structure](project-structure.md) sets.
- Each child is drafted and checked as a ticket of its type, as [ticket types](ticket-types.md) sets, and names the repository it changes.
- When a child cannot start before another finishes, record that it is blocked by it; leave the others unordered.
- **Shared capabilities.** List each capability that the criteria of two or more children need, such as sending email or storing a file. A capability two or more children need goes in the first child that uses it: the one in the earliest phase and, among those, the one with the fewest blockers. That child's criteria observe the capability, and the other children are recorded as blocked by it. No child carries a capability that none of its own criteria observes: move it to the child that first needs it.
- **Requirement codes.** A child drafted from a requirement document whose rules carry codes names the codes it covers in one line that starts `Covers:`, or `Cubre:` in a ticket written in Spanish, such as `Covers: R4, R7–R9`, or as a list right under that line. A child that covers no rule writes `Covers: none`. A code anywhere else in the ticket, such as in its out-of-scope line, does not count.
  - Before the approval, write the children's drafts, and the document's Markdown when it is not a local file, to files in the host's temporary location and run `python3 -I <create-issue-dir>/scripts/check_coverage.py --prd <document> [--out-of-scope <codes>] <children's drafts…>` ([check coverage](../scripts/check_coverage.py)), without the parent's draft.
  - Give each uncovered rule to a child, or pass it in `--out-of-scope` when the set leaves it out, which no child then cites, and name it in the set's out-of-scope line.
  - Correct each invalid code, each line it reports as malformed, for the reason it gives, and each draft it reports without a `Covers:` line.
  - Place a rule that several children cite as the bullet above sets.
  - Where the document cannot be exported or `python3` cannot run the script, compare the codes by reading.
- **Phases.** When the user asks for phases or the set has more than 7 children, read [project structure](project-structure.md) and follow it.
- Several tickets for separate findings, each chosen by the user, are single tickets following the skill's steps 7 and 8; so is a group of findings a flow presents as one item (one ticket that lists its members).

## Approval

Show the whole set before any write: the parent, or the project that stands in for it; each milestone and label [project structure](project-structure.md) would create; each child with its type, title, outcome, criteria, repository, phase and what it is blocked by; which tickets would be created as blocked; each shared capability with the child that holds it; and the coverage result. Ask one approval for the whole set, as one decision whose options are to create it or to correct it; a correction changes the set, which is shown again. No ticket of the set is written before that approval, and an earlier answer asking for "a ticket" does not cover a set, also inside a flow.

While [unattended delegation](../../unattended-delegation/SKILL.md) is active, create no set: report the proposed set as unresolved. A single ticket for a finding is still created there without a confirmation.

## Writes

1. Create every ticket of the set in one tracker, the primary tracker of the repository the session works in or the one the user names for the set, also when its children change different repositories.
2. Write one ticket at a time, never in parallel, since trackers limit bursts of writes: the milestones and labels of the approved set first, then the parent when the set has one, then each child linked to it or to its project and milestone, then the blocked-by relations, as [trackers](trackers.md) sets.
3. After each write, add the ticket's link to the list of what was created, in the message, and read the ticket back as the skill's step 8 sets.
4. When a write fails, or the read-back differs, stop: write nothing more, delete nothing, and report the tickets created with their links and the ones still missing, then ask how to continue.
5. Never repeat a write whose result you could not read. Search the tracker for the ticket by its title first, since it may have been created.
6. When [delegated tracker writes](../../hive-core/delegation/delegated-tracker-writes.md) covers the set, a child makes steps 1 and 2's writes and step 3's read-back, with [trackers](trackers.md) and the skill's step 8 comparison in its brief; the main thread adds the links it returns to the message, and after a stop follows steps 4 and 5.
