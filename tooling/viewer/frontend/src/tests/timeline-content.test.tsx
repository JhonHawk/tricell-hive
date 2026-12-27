import "./dom-setup.mjs";
import assert from "node:assert/strict";
import test, { type TestContext } from "node:test";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { completeFixture } from "../dev/timeline-complete-fixture";
import { loadPreviewDocument } from "../dev/timeline-documents-fixture";
import { timelineFixture } from "../dev/timeline-fixture";
import { TimelineContent } from "../timeline-content";
import type {
  TimelineEvent,
  TimelineSessionResponse,
} from "../timeline-contract";
import { timelineCopy } from "../timeline-copy";
import { TimelineHeader } from "../timeline-header";

const sid = "a".repeat(64);
const candidate = {
  branch: "fix/example",
  commit: "abc1234",
  base: "development",
};
const stamp = "2026-10-31T18:00:00-06:00";
const ticket = {
  ticket_id: "ticket-one",
  snapshot: { key: "PRJ-1", url: "https://example.com/tickets/PRJ-1" },
};
const secondTicket = { ticket_id: "ticket-two", snapshot: { key: "PRJ-2" } };
function fixture(): TimelineSessionResponse {
  const event: TimelineEvent = {
    actor: { kind: "native_producer", producer_id: "producer-original" },
    event_id: "event-first",
    sequence: 1,
    version: 1,
    kind: "validation",
    title: "Initial validation",
    summary: "Check the shared view.",
    created_at: stamp,
    updated_at: stamp,
    origin: "agent_reported",
    ticket_refs: [ticket, secondTicket],
    evidence_id: "evidence-first",
    candidate_id: "candidate-test",
    views: [
      {
        view_id: "view-chat",
        title: "Chat",
        ticket_refs: [ticket, secondTicket],
        steps: ["Open Chat.", "Choose a filter."],
        expected_result: "The icon stays beside search.",
        image_refs: [
          { artifact_id: "image-one", caption: "390 px · light" },
          { artifact_id: "image-two", caption: "320 px · dark" },
        ],
      },
    ],
  };
  return {
    schema_version: 3,
    mode: "timeline_api",
    session: {
      schema_version: 3,
      producers: [
        {
          producer_id: "producer-original",
          source: {
            project_root: "/fixture",
            host: "codex",
            native_session_id: "native-example",
          },
          joined_at: stamp,
        },
      ],
      foreground_producer_id: "producer-original",
      pending_join_requests: [],
      tasks: [],
      deliveries: [],
      candidates: [{ candidate_id: "candidate-test", ...candidate }],
      waits: [],
      documents: [],
      current_stage_event_id: null,
      viewer_session_id: sid,
      project_key: "example/project",
      project_name: "Example",
      source: {
        project_root: "/fixture",
        host: "codex",
        native_session_id: "native-example",
      },
      version: 1,
      title: "Profile and Chat",
      summary: "Improve profile and filters.",
      state: "awaiting_validation",
      archived: false,
      pinned: false,
      created_at: stamp,
      updated_at: stamp,
      last_activity_at: stamp,
      closed_at: null,
      autoarchive_at: null,
      archive_origin: null,
      validation_count: 1,
      work_key: null,
      tickets: [ticket, secondTicket].map((t) => ({
        ticket_id: t.ticket_id,
        external_scope: "https://example.com/tracker",
        external_id: t.snapshot.key,
        ...t.snapshot,
      })),
      events: [event],
      artifacts: ["image-one", "image-two"].map((artifact_id) => ({
        artifact_id,
        actor: { kind: "native_producer", producer_id: "producer-original" },
        session_id: sid,
        sha256: "b".repeat(64),
        size: 100,
        media_type: "image/png",
        received_at: stamp,
        captured_at: stamp,
        candidate_id: "candidate-test",
        viewport: "mobile",
        theme: "light",
      })),
    },
    artifact_urls: {
      "image-one": `/files/${sid}/${"b".repeat(64)}/one.png`,
      "image-two": `/files/${sid}/${"b".repeat(64)}/two.png`,
    },
  };
}
async function settle() {
  for (let i = 0; i < 20; i++) await Promise.resolve();
}
function button(label: string) {
  const found = [
    ...document.querySelectorAll<HTMLButtonElement>("button"),
  ].find(
    (b) =>
      b.getAttribute("aria-label") === label || b.textContent?.trim() === label,
  );
  assert.ok(found, `Missing button ${label}`);
  return found;
}
async function click(label: string) {
  await act(async () => {
    button(label).click();
    await settle();
  });
}

test("timeline is ascending, shared tickets do not duplicate a view, and steps stay behind Instructions", async () => {
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  const data = fixture();
  data.session.events.push({
    ...data.session.events[0],
    actor: { kind: "native_producer", producer_id: "producer-original" },
    event_id: "event-later",
    evidence_id: "evidence-later",
    sequence: 2,
    kind: "iteration",
    title: "Compact filter",
    views: [],
  });
  await act(async () => {
    root.render(<TimelineContent data={data} onRetry={() => {}} />);
  });
  assert.deepEqual(
    [...container.querySelectorAll("[data-event-id]")].map((e) => e.id),
    ["timeline-event-event-first", "timeline-event-event-later"],
  );
  assert.equal(
    container.querySelectorAll('section[aria-label="Chat"]').length,
    1,
  );
  assert.equal(
    container.querySelectorAll('[data-slot="timeline-item"][data-completed]')
      .length,
    0,
  );
  for (const item of container.querySelectorAll("[data-event-id]")) {
    assert.equal(item.querySelectorAll("time").length, 1);
    assert.ok(item.querySelector('[data-slot="timeline-event-footer"] time'));
  }
  assert.equal(container.textContent?.includes("Open Chat."), false);
  assert.equal(
    container.querySelectorAll('a[href="https://example.com/tickets/PRJ-1"]')
      .length,
    2,
  );
  await act(async () => root.unmount());
  container.remove();
});

test("instructions keep the opened evidence snapshot across live session updates", async () => {
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  const data = fixture();
  await act(async () =>
    root.render(<TimelineContent data={data} onRetry={() => {}} />),
  );
  await click("Instructions");
  assert.equal(
    (document.querySelector('[role="dialog"]') as HTMLElement)?.style.maxWidth,
    "40rem",
  );
  assert.ok(document.querySelector('[role="dialog"] [data-slot="separator"]'));
  assert.ok(
    document
      .querySelector('[role="dialog"]')
      ?.textContent?.includes("Open Chat."),
  );
  const newer = structuredClone(data);
  newer.session.version = 2;
  const changedView = newer.session.events[0].views?.[0];
  assert.ok(changedView);
  changedView.steps = ["New steps must not replace the open snapshot."];
  await act(async () => {
    root.render(<TimelineContent data={newer} onRetry={() => {}} />);
    await settle();
  });
  const dialog = document.querySelector('[role="dialog"]');
  assert.ok(dialog?.textContent?.includes("Open Chat."));
  assert.equal(
    dialog?.textContent?.includes("New steps must not replace"),
    false,
  );
  assert.ok(dialog?.textContent?.includes("An update is available"));
  await click("Close");
  await act(async () => root.unmount());
  container.remove();
});

test("capture carousel remains scoped to its view and ignores unsafe capability URLs", async () => {
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  const data = fixture();
  await act(async () =>
    root.render(<TimelineContent data={data} onRetry={() => {}} />),
  );
  await click("Captures: Chat · 390 px · light");
  const firstImage = document.querySelector('[role="dialog"] img');
  assert.ok(firstImage);
  assert.ok(firstImage.getAttribute("src")?.endsWith("/one.png"));
  const media = firstImage.parentElement;
  assert.ok(media);
  media.scrollTop = 190;
  await act(async () => {
    document
      .querySelector('[role="dialog"] img')
      ?.dispatchEvent(new Event("error"));
    await settle();
  });
  assert.equal(document.querySelector('[role="dialog"] img'), null);
  await click("Next capture");
  const secondImage = document.querySelector('[role="dialog"] img');
  assert.ok(secondImage);
  assert.ok(secondImage.getAttribute("src")?.endsWith("/two.png"));
  assert.equal(secondImage.parentElement?.scrollTop, 0);
  await click("Close");
  await click("Captures: Chat · 390 px · light");
  assert.ok(
    document
      .querySelector('[role="dialog"] img')
      ?.getAttribute("src")
      ?.endsWith("/one.png"),
  );
  await click("Close");
  const unsafe = fixture();
  assert.ok(unsafe.artifact_urls);
  unsafe.artifact_urls["image-one"] =
    "https://example.com/not-a-local-capture.png";
  await act(async () =>
    root.render(<TimelineContent data={unsafe} onRetry={() => {}} />),
  );
  assert.equal(container.querySelector('img[src^="https:"]'), null);
  assert.ok(container.textContent?.includes("Capture unavailable"));
  await act(async () => root.unmount());
  container.remove();
});

function desktopViewport(t: TestContext) {
  const matchMedia = window.matchMedia;
  t.mock.method(window, "matchMedia", (query: string) => ({
    ...matchMedia(query),
    matches: query === "(min-width: 64rem)",
  }));
}
function mountDesktop(t: TestContext) {
  desktopViewport(t);
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  t.after(async () => {
    await act(async () => root.unmount());
    container.remove();
  });
  return { root, container };
}

test("desktop stage evidence opens the selected image and changes only through its own chain", async (t) => {
  const { root, container } = mountDesktop(t);
  const data = fixture();
  const initial = data.session.events[0];
  const view = initial.views?.[0];
  assert.ok(view);
  data.session.current_stage_event_id = "stage-verify";
  initial.stage_event_id = "stage-verify";
  data.session.events.push({
    ...initial,
    event_id: "stage-verify",
    stage_event_id: undefined,
    sequence: 0,
    kind: "stage",
    stage: "verify",
    stage_state: "in_progress",
    views: undefined,
    evidence_id: undefined,
  });
  const publication = (
    preceding: TimelineEvent,
    viewID: string,
    title: string,
    sequence: number,
    imageID: string,
  ) => ({
    ...initial,
    event_id: `event-${sequence}`,
    evidence_id: `evidence-${sequence}`,
    sequence,
    views: [
      {
        ...view,
        title,
        view_id: viewID,
        supersedes:
          preceding.evidence_id && preceding.views?.[0]
            ? {
                event_id: preceding.event_id,
                evidence_id: preceding.evidence_id,
                view_id: preceding.views[0].view_id,
              }
            : undefined,
        image_refs: view.image_refs.filter(
          (ref) => ref.artifact_id === imageID,
        ),
      },
    ],
  });
  const now = publication(initial, "view-chat-v2", "Chat", 2, "image-two");
  const separate = publication(
    data.session.events[1],
    "view-assign",
    "Assign",
    3,
    "image-one",
  );
  data.session.events.push(now, separate);
  const render = async (next: TimelineSessionResponse) => {
    await act(async () => {
      root.render(<TimelineContent data={next} onRetry={() => {}} />);
      await settle();
    });
  };
  await render(data);
  const summary = container.querySelector<HTMLElement>(
    '[data-slot="frame"][role="region"]',
  );
  assert.ok(summary);
  const chat = summary.querySelector<HTMLElement>("section:first-of-type");
  assert.ok(chat);
  assert.ok(chat.textContent?.includes("Current v2"));
  assert.ok(summary.textContent?.includes("Current v1"));
  assert.ok(!summary.textContent?.includes("Superseded"));
  const thumbnail = chat.querySelector<HTMLButtonElement>(
    'button[aria-label="Captures: Chat · 320 px · dark"]',
  );
  assert.ok(thumbnail);
  await act(async () => {
    thumbnail.focus();
    thumbnail.click();
    await settle();
  });
  const dialog = document.querySelector<HTMLElement>('[role="dialog"]');
  assert.ok(dialog);
  const openedImage = dialog.querySelector("img");
  assert.ok(openedImage);
  assert.ok(openedImage.getAttribute("src")?.endsWith("/two.png"));
  assert.ok(!dialog.textContent?.includes("390 × 760"));
  Object.defineProperties(openedImage, {
    naturalWidth: { value: 390 },
    naturalHeight: { value: 760 },
  });
  await act(async () => openedImage.dispatchEvent(new Event("load")));
  assert.ok(dialog.textContent?.includes("390 × 760"));
  const unrelatedUpdate = structuredClone(data);
  unrelatedUpdate.session.version++;
  unrelatedUpdate.session.events.push(
    publication(separate, "view-assign-v2", "Assign", 4, "image-one"),
  );
  await render(unrelatedUpdate);
  assert.equal(dialog.querySelector("img"), openedImage);
  assert.doesNotMatch(
    dialog.textContent ?? "",
    /Superseded|Show current|update is available/i,
  );
  const replacement = structuredClone(unrelatedUpdate);
  replacement.session.version++;
  const newerChat = publication(now, "view-chat-v3", "Chat", 5, "image-one");
  newerChat.views[0].image_refs = view.image_refs;
  replacement.session.events.push(newerChat);
  await render(replacement);
  assert.equal(dialog.querySelector("img"), openedImage);
  assert.match(dialog.textContent ?? "", /Viewing v2 · Superseded/);
  assert.match(dialog.textContent ?? "", /Current v3/);
  await click("Show current");
  assert.match(dialog.textContent ?? "", /Current v3/);
  assert.ok(
    dialog.querySelector("img")?.getAttribute("src")?.endsWith("/two.png"),
  );
  assert.equal(document.activeElement, button("Close"));
  await click("Close");

  await click("Open gallery: Chat");
  await click("Change version");
  const choices = [
    ...document.querySelectorAll<HTMLElement>('[role="menuitemradio"]'),
  ];
  assert.deepEqual(
    choices.map((choice) => choice.textContent?.trim()),
    ["Current v3", "Superseded v2", "Superseded v1"],
  );
  const older = choices.find(
    (choice) => choice.textContent?.trim() === "Superseded v2",
  );
  assert.ok(older);
  await act(async () => {
    older.click();
    await settle();
  });
  assert.match(
    document.querySelector('[role="dialog"]')?.textContent ?? "",
    /Viewing v2 · Superseded/,
  );
  await click("Close");

  await click("History: Chat");
  const historyRevision = button("Chat · v1");
  historyRevision.focus();
  await click("Chat · v1");
  assert.match(
    document.querySelector('[role="dialog"]')?.textContent ?? "",
    /Viewing v1 · Superseded/,
  );
  await click("Show current");
  assert.match(
    document.querySelector('[role="dialog"]')?.textContent ?? "",
    /Current v3/,
  );
  await click("Close");
  assert.equal(document.activeElement, historyRevision);
  const limited = structuredClone(replacement);
  delete limited.artifact_urls?.["image-one"];
  await render(limited);
  assert.match(chat.textContent ?? "", /1 capture ·/);
  assert.match(chat.textContent ?? "", /Capture unavailable/);
  await click("Open gallery: Chat");
  assert.match(
    document.querySelector('[role="dialog"]')?.textContent ?? "",
    /1 \/ 1/,
  );
  await click("Close");
});

test("the summary opens the stage document in the existing Sheet and keeps the opened revision", async (t) => {
  const { root, container } = mountDesktop(t);
  const data = structuredClone(timelineFixture);
  data.session.current_stage_event_id = "event_plan_r3";
  const render = async (next: TimelineSessionResponse) => {
    await act(async () => {
      root.render(
        <TimelineContent
          data={next}
          loadDocument={loadPreviewDocument}
          onRetry={() => {}}
        />,
      );
      await settle();
    });
  };
  await render(data);
  const summary = container.querySelector('[data-slot="frame"][role="region"]');
  assert.match(summary?.textContent ?? "", /Current stage.+Current v3/s);
  const reportTrigger = button("Open report");
  reportTrigger.focus();
  await click("Open report");
  await click("Diseño");
  const sheet = document.querySelector('[data-slot="sheet-content"]');
  assert.ok(sheet);
  assert.ok(sheet.textContent?.includes("Native composition and sketches"));
  const newer = structuredClone(data);
  newer.session.version++;
  const stage = newer.session.events.find(
    (event) => event.event_id === "event_plan_r3",
  );
  const previous = stage?.document_snapshots?.at(-1);
  assert.ok(previous && stage?.document_snapshots);
  stage.document_snapshots.push({
    ...previous,
    document_revision_id: "revision-summary-successor",
    predecessor_revision_id: previous.document_revision_id,
    tabs: previous.tabs.map((tab) =>
      tab.label === "Diseño"
        ? { ...tab, document_id: "document_earlier" }
        : tab,
    ),
  });
  await render(newer);
  assert.ok(sheet.textContent?.includes("A newer revision"));
  assert.ok(sheet.textContent?.includes("Native composition and sketches"));
  await click("Show latest");
  assert.ok(sheet.textContent?.includes("Plan · revisión R2"));
  const followingStage = structuredClone(newer);
  followingStage.session.version++;
  followingStage.session.current_stage_event_id = "event_following_stage";
  followingStage.session.events.push({
    ...followingStage.session.events[0],
    event_id: "event_following_stage",
    sequence:
      Math.max(
        ...followingStage.session.events.map((event) => event.sequence),
      ) + 1,
    kind: "stage",
    stage: "verify",
    stage_state: "in_progress",
  });
  await render(followingStage);
  assert.equal(reportTrigger.isConnected, false);
  assert.ok(sheet.textContent?.includes("Plan · revisión R2"));
  await click("Close");
  assert.ok(
    document.activeElement === button("Go to current"),
    "focus falls back to the timeline control",
  );
});

test("header saves title against its opened version and keeps input on failure", async () => {
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  const data = fixture();
  let expected = 0;
  let updates = 0;
  const update = async (_patch: { title?: string }, version: number) => {
    expected = version;
    updates++;
    throw new Error("conflict");
  };
  await act(async () =>
    root.render(
      <TimelineHeader
        data={data}
        onUpdate={update}
        onDelete={async () => {}}
        onRetry={() => {}}
      />,
    ),
  );
  await click("Edit title");
  const newer = structuredClone(data);
  newer.session.version = 4;
  await act(async () =>
    root.render(
      <TimelineHeader
        data={newer}
        onUpdate={update}
        onDelete={async () => {}}
        onRetry={() => {}}
      />,
    ),
  );
  await click("Save title");
  assert.equal(expected, 1);
  assert.equal(updates, 1);
  assert.ok(container.querySelector('input[aria-label="Session title"]'));
  assert.ok(container.textContent?.includes("Could not save"));
  await click("Cancel");
  await act(async () => root.unmount());
  container.remove();
});

test("empty, loading and error regions expose reload/retry instead of fabricated evidence", async () => {
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  const data = fixture();
  data.session.events = [];
  let retries = 0;
  await act(async () =>
    root.render(
      <TimelineContent
        data={data}
        onRetry={() => {
          retries++;
        }}
      />,
    ),
  );
  assert.ok(container.textContent?.includes("No milestones yet"));
  await click("Reload");
  assert.equal(retries, 1);
  await act(async () =>
    root.render(
      <TimelineContent
        data={data}
        onRetry={() => {
          retries++;
        }}
        loading
        error
      />,
    ),
  );
  assert.ok(container.querySelector('[aria-label="Loading evidence"]'));
  await click("Retry");
  assert.equal(retries, 2);
  await act(async () => root.unmount());
  container.remove();
});

test("state audit and validation icons follow their declared state without an extra node ring", async (t) => {
  const { completeFixture } = await import("../dev/timeline-complete-fixture");
  const data = completeFixture();
  const stage = data.session.events.find((e) => e.stage === "delivery");
  assert.ok(stage);
  stage.stage_state = "awaiting_validation";
  data.session.state = "awaiting_validation";
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  t.after(async () => {
    await act(async () => root.unmount());
    container.remove();
  });
  await act(async () =>
    root.render(
      <TimelineContent
        data={data}
        defaultExpandedTaskIDs={["task-2"]}
        onRetry={() => {}}
      />,
    ),
  );
  const blocked = container.querySelector(
    '#timeline-event-task-block-audit [data-slot="timeline-indicator"]',
  );
  assert.ok(blocked);
  assert.match(
    blocked.querySelector("svg")?.getAttribute("class") ?? "",
    /circle-alert/,
  );
  assert.ok(blocked.classList.contains("border-0"));
  const validation = container.querySelector(
    '#timeline-event-delivery-stage [data-slot="timeline-indicator"]',
  );
  assert.ok(validation);
  assert.match(
    validation.querySelector("svg")?.getAttribute("class") ?? "",
    /circle-pause/,
  );
});

test("an open gallery retains its captured candidate when another work reuses the opaque candidate ID", async (t) => {
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  t.after(async () => {
    await act(async () => root.unmount());
    container.remove();
  });
  const data = fixture();
  await act(async () =>
    root.render(<TimelineContent data={data} onRetry={() => {}} />),
  );
  await click("Captures: Chat · 390 px · light");
  const next = structuredClone(data);
  next.session.viewer_session_id = "c".repeat(64);
  next.session.candidates[0].commit = "other-work-commit";
  await act(async () =>
    root.render(<TimelineContent data={next} onRetry={() => {}} />),
  );
  const dialog = document.querySelector('[role="dialog"]');
  assert.ok(dialog?.textContent?.includes("abc1234"));
  assert.equal(dialog?.textContent?.includes("other-work-commit"), false);
  await click("Close");
});

test("retired tasks retain accessible stage evidence without a false empty state", async () => {
  const data = completeFixture();
  for (const task of data.session.tasks) {
    if (task.task_key === "T2" || task.task_key === "T7") task.withdrawn = true;
  }
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  try {
    await act(async () => {
      root.render(<TimelineContent data={data} lang="en" onRetry={() => {}} />);
    });
    assert.ok(container.querySelector('[data-event-id="profile-evidence"]'));
    assert.equal(
      container.querySelectorAll('[data-wait-id="ci-wait"]').length,
      1,
    );
    assert.equal(container.querySelector('[data-task-id="task-2"]'), null);
    assert.equal(container.querySelector('[data-task-id="task-7"]'), null);
    const delivery = container.querySelector(
      '[data-event-id="delivery-stage"]',
    );
    assert.ok(delivery);
    assert.equal(
      delivery.textContent?.includes(timelineCopy("en").noTasks),
      false,
    );
    await click("CI — Pull request checks");
    assert.ok(
      document
        .querySelector('[role="dialog"]')
        ?.textContent?.includes("Required checks"),
    );
  } finally {
    await act(async () => root.unmount());
    container.remove();
  }
});

test("a server state transition shows its reason once, in a title that wraps", async () => {
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  const data = fixture();
  const reason =
    "Delivery paused at the user's request: local commits without push or pull request";
  data.session.events.push({
    actor: { kind: "native_producer", producer_id: "producer-original" },
    event_id: "event-paused",
    sequence: 2,
    version: 1,
    kind: "state_transition",
    title: reason,
    summary: reason,
    created_at: stamp,
    updated_at: stamp,
    origin: "server",
    ticket_refs: [],
    audit: {
      operation: "session_patch",
      reason,
      previous_state: "active",
      next_state: "paused",
    },
  } as TimelineEvent);
  await act(async () => {
    root.render(<TimelineContent data={data} onRetry={() => {}} />);
  });
  const item = container.querySelector("#timeline-event-event-paused");
  assert.ok(item);
  assert.equal(item.textContent?.split(reason).length, 2);
  const title = item.querySelector('[data-slot="timeline-title"]');
  assert.equal(title?.className.includes("truncate"), false);
  await act(async () => root.unmount());
  container.remove();
});

test("a past transition back to in progress does not show a live spinner", async () => {
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  const data = fixture();
  data.session.events.push({
    actor: { kind: "native_producer", producer_id: "producer-original" },
    event_id: "event-reopened",
    sequence: 2,
    version: 1,
    kind: "state_transition",
    title: "The user asked for the plan",
    summary: "The user asked for the plan",
    created_at: stamp,
    updated_at: stamp,
    origin: "server",
    ticket_refs: [],
    audit: {
      operation: "session_patch",
      reason: "The user asked for the plan",
      previous_state: "closed",
      next_state: "active",
    },
  } as TimelineEvent);
  await act(async () => {
    root.render(<TimelineContent data={data} onRetry={() => {}} />);
  });
  const item = container.querySelector("#timeline-event-event-reopened");
  assert.ok(item);
  assert.equal(item.querySelector('[data-slot="spinner"]'), null);
  assert.ok(item.querySelector("svg.lucide-circle-play"));
  await act(async () => root.unmount());
  container.remove();
});

test("a stage in progress spins only while the session is live, and task transitions never spin", async (t) => {
  const { completeFixture } = await import("../dev/timeline-complete-fixture");
  const container = document.createElement("div");
  document.body.append(container);
  const root = createRoot(container);
  t.after(async () => {
    await act(async () => root.unmount());
    container.remove();
  });
  const render = async (state: TimelineSessionResponse["session"]["state"]) => {
    const data = completeFixture();
    const stage = data.session.events.find((e) => e.kind === "stage");
    assert.ok(stage);
    stage.stage_state = "in_progress";
    data.session.state = state;
    data.session.events.push({
      actor: { kind: "native_producer", producer_id: "producer-original" },
      event_id: "event-task-started",
      sequence: 999,
      version: 1,
      kind: "task_state_transition",
      title: "Task started",
      summary: "Task started",
      created_at: stamp,
      updated_at: stamp,
      origin: "server",
      ticket_refs: [],
      audit: {
        operation: "task_transition",
        reason: "Task started",
        previous_state: "pending",
        next_state: "in_progress",
      },
    } as TimelineEvent);
    await act(async () => {
      root.render(<TimelineContent data={data} onRetry={() => {}} />);
    });
    return container.querySelector(`#timeline-event-${stage.event_id}`);
  };
  const closed = await render("closed");
  assert.ok(closed);
  assert.equal(closed.querySelector('[data-slot="spinner"]'), null);
  const active = await render("active");
  assert.ok(active?.querySelector('[data-slot="spinner"]'));
  const task = container.querySelector("#timeline-event-event-task-started");
  assert.ok(task);
  assert.equal(task.querySelector('[data-slot="spinner"]'), null);
});
