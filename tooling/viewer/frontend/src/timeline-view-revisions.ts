import type {
  TimelineEvent,
  TimelineSupersedes,
  TimelineView,
} from "./timeline-contract";

type ViewPublication = { event: TimelineEvent; view: TimelineView };
export type ViewRevision = ViewPublication & { key: string; number: number };
export type ViewChain = { current: ViewRevision; revisions: ViewRevision[] };

function referenceKey({ event_id, evidence_id, view_id }: TimelineSupersedes) {
  return JSON.stringify([event_id, evidence_id, view_id]);
}

export function viewRevisionKey(event: TimelineEvent, view: TimelineView) {
  return event.evidence_id
    ? referenceKey({
        event_id: event.event_id,
        evidence_id: event.evidence_id,
        view_id: view.view_id,
      })
    : undefined;
}

export function viewRevisionTitle({ view, number }: ViewRevision) {
  const suffix = ` · #${number}`;
  return view.title.endsWith(suffix)
    ? view.title.slice(0, -suffix.length) || view.title
    : view.title;
}

export function projectViewRevisions(events: readonly TimelineEvent[]) {
  const publications = new Map<string, ViewPublication>();
  const successors = new Map<string, string[]>();
  const ambiguous = new Set<string>();
  for (const event of events) {
    for (const view of event.views ?? []) {
      const key = viewRevisionKey(event, view);
      if (!key) continue;
      if (publications.has(key)) ambiguous.add(key);
      publications.set(key, { event, view });
      if (view.supersedes) {
        const predecessor = referenceKey(view.supersedes);
        const next = successors.get(predecessor);
        if (next) next.push(key);
        else successors.set(predecessor, [key]);
      }
    }
  }
  const survivingPaths = new Set<string>();
  for (const [start, publication] of publications) {
    if (publication.event.withdrawn) continue;
    let key: string | undefined = start;
    while (key && !survivingPaths.has(key)) {
      survivingPaths.add(key);
      const predecessor: TimelineSupersedes | undefined =
        publications.get(key)?.view.supersedes;
      key = predecessor ? referenceKey(predecessor) : undefined;
    }
  }
  const chains: ViewChain[] = [];
  const chainByKey = new Map<string, ViewChain>();
  const revisionByKey = new Map<string, ViewRevision>();
  for (const [root, publication] of publications) {
    if (publication.view.supersedes) continue;
    const revisions: ViewRevision[] = [];
    const visited = new Set<string>();
    let key: string | undefined = root;
    let number = 0;
    let valid = true;
    while (key) {
      const item = publications.get(key);
      const next: string[] = (successors.get(key) ?? []).filter((child) =>
        survivingPaths.has(child),
      );
      if (!item || visited.has(key) || ambiguous.has(key) || next.length > 1) {
        valid = false;
        break;
      }
      visited.add(key);
      number += 1;
      if (!item.event.withdrawn) revisions.push({ ...item, key, number });
      key = next[0];
    }
    const current = revisions.at(-1);
    if (!valid || !current) continue;
    const chain = { current, revisions };
    chains.push(chain);
    for (const revision of revisions) {
      chainByKey.set(revision.key, chain);
      revisionByKey.set(revision.key, revision);
    }
  }
  return { chains, chainByKey, revisionByKey };
}
