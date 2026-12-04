import assert from "node:assert/strict";
import test from "node:test";
import { timelineFixture } from "../dev/timeline-fixture";
import type { TimelineEvent, TimelineView } from "../timeline-contract";
import {
  projectViewRevisions,
  viewRevisionKey,
  viewRevisionTitle,
} from "../timeline-view-revisions";

const starter = timelineFixture.session.events[0];
function publication(
  eventID: string,
  viewID: string,
  title: string,
  stage: string,
  prior?: TimelineEvent,
): TimelineEvent {
  const view: TimelineView = {
    view_id: viewID,
    title,
    ticket_refs: [],
    steps: [],
    expected_result: "",
    image_refs: [],
  };
  if (prior?.evidence_id && prior.views?.[0]) {
    view.supersedes = {
      event_id: prior.event_id,
      evidence_id: prior.evidence_id,
      view_id: prior.views[0].view_id,
    };
  }
  return {
    ...starter,
    kind: prior ? "iteration" : "validation",
    event_id: eventID,
    stage_event_id: stage,
    evidence_id: `evidence-${eventID}`,
    views: [view],
  };
}

test("explicit references keep same-title views separate and carry a revision across stages", () => {
  const old = publication("old", "one", "Inbox · #1", "build");
  const next = publication("next", "one", "Inbox · #2", "verify", old);
  const unrelated = publication("other", "two", "Inbox · #1", "verify");
  const projected = projectViewRevisions([next, unrelated, old]);
  assert.deepEqual(
    projected.chains.map(({ current }) => [
      current.event.event_id,
      current.number,
      viewRevisionTitle(current),
    ]),
    [
      ["other", 1, "Inbox"],
      ["next", 2, "Inbox"],
    ],
  );
  const oldKey = viewRevisionKey(old, old.views?.[0] ?? assert.fail("view"));
  assert.ok(oldKey);
  assert.equal(
    projected.chainByKey.get(oldKey)?.current.event.stage_event_id,
    "verify",
  );
});

test("missing predecessors and diverging successors cannot establish a current revision", () => {
  const root = publication("root", "one", "Inbox", "verify");
  const first = publication("first", "one", "Inbox", "verify", root);
  const second = publication("second", "one", "Inbox", "verify", root);
  assert.deepEqual(projectViewRevisions([first]).chains, []);
  assert.deepEqual(projectViewRevisions([root, first, second]).chains, []);
});

test("withdrawal hides a publication without turning its linked successor into a new root", () => {
  const root = publication("root", "one", "Inbox", "verify");
  const removed = {
    ...publication("removed", "one", "Inbox", "verify", root),
    withdrawn: true,
  };
  const next = publication("next", "one", "Inbox · #3", "verify", removed);
  const [chain] = projectViewRevisions([root, removed, next]).chains;
  assert.ok(chain);
  assert.deepEqual(
    chain.revisions.map((r) => r.number),
    [1, 3],
  );
  assert.equal(chain.current.event.event_id, "next");
  const recaptured = publication(
    "recaptured",
    "one",
    "Inbox · #2",
    "verify",
    root,
  );
  const [replacement] = projectViewRevisions([
    root,
    removed,
    recaptured,
  ]).chains;
  assert.ok(replacement);
  assert.deepEqual(
    replacement.revisions.map((r) => [r.event.event_id, r.number]),
    [
      ["root", 1],
      ["recaptured", 2],
    ],
  );
  assert.deepEqual(
    projectViewRevisions([root, removed, next, recaptured]).chains,
    [],
  );
});
