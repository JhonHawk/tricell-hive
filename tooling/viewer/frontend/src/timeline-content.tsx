import {
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CircleAlert,
  CircleDot,
  CirclePlay,
  FileText,
  Flag,
  GitBranch,
  GitPullRequest,
  History,
  Images,
  MessageCircle,
  MessageSquare,
  Monitor,
  PauseCircle,
  RefreshCw,
  Smartphone,
  X,
} from "lucide-react";
import {
  type ComponentType,
  type ReactNode,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  Alert,
  AlertAction,
  AlertDescription,
  AlertTitle,
} from "@/components/reui/alert";
import { Badge } from "@/components/reui/badge";
import {
  TimelineContent as EventContent,
  Timeline,
  TimelineDate,
  TimelineHeader,
  TimelineIndicator,
  TimelineItem,
  TimelineSeparator,
  TimelineTitle,
} from "@/components/reui/timeline";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  Dialog,
  DialogCancel,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import type {
  TimelineEvent,
  TimelineEventKind,
  TimelineSessionResponse,
  TimelineView,
} from "./timeline-contract";
import {
  localViewerLabel,
  type TimelineLanguage,
  timelineCopy,
  timelineDate,
  timelineEventTitle,
} from "./timeline-copy";
import { useTimelinePanel } from "./timeline-detail-panel";
import {
  type TimelineDocumentLoader,
  TimelineDocuments,
} from "./timeline-documents";
import {
  EvidenceSummary,
  evidenceCopy,
  viewCaptures,
} from "./timeline-evidence";
import {
  distinctCaptions,
  eventBodyTexts,
  groupMustStayOpen,
  groupTimeline,
} from "./timeline-grouping";
import { CaptureImage, CaptureThumbnail } from "./timeline-images";
import {
  TimelineDeliveryLinks,
  TimelineTicketLinks,
} from "./timeline-references";
import { TimelineSummary } from "./timeline-summary";
import { TimelineTaskRegistry } from "./timeline-task-registry";
import {
  type TimelineDetailTarget,
  TimelineTaskRow,
  TimelineWaitRow,
  timelineStateColor,
} from "./timeline-tasks";

import {
  projectViewRevisions,
  type ViewRevision,
  viewRevisionKey,
  viewRevisionTitle,
} from "./timeline-view-revisions";

const desktopQuery = "(min-width: 64rem)";

function subscribeDesktop(change: () => void) {
  const query = window.matchMedia(desktopQuery);
  query.addEventListener("change", change);
  return () => query.removeEventListener("change", change);
}

function isDesktop() {
  return window.matchMedia(desktopQuery).matches;
}

const icons: Record<
  TimelineEventKind,
  ComponentType<{ className?: string }>
> = {
  review: CheckCircle2,
  state_transition: CheckCircle2,
  producer_joined: CheckCircle2,
  foreground_transferred: CheckCircle2,
  task_state_transition: CheckCircle2,
  local_action: CheckCircle2,
  request: MessageSquare,
  work_started: GitBranch,
  validation: Images,
  changes_reported: MessageCircle,
  iteration: RefreshCw,
  approval_reported: CheckCircle2,
  delivery: GitPullRequest,
  closure: Flag,
  stage: FileText,
};
type Snapshot = {
  sessionID: string;
  sessionVersion: number;
  candidates: TimelineSessionResponse["session"]["candidates"];
  event: TimelineEvent;
  view: TimelineView;
  images: ReturnType<typeof viewCaptures>;
  revision?: { key: string; number: number; title: string };
  mode: "instructions" | "images";
  index: number;
};
export type TimelineContentProps = {
  data: TimelineSessionResponse;
  onRetry: () => void;
  loading?: boolean;
  error?: boolean;
  lang?: TimelineLanguage;
  loadDocument?: TimelineDocumentLoader;
  onOpenDetail?: (target: TimelineDetailTarget, trigger: HTMLElement) => void;
  targetEventID?: string;
  defaultExpandedTaskIDs?: string[];
};

function keyedSteps(steps: string[]) {
  const occurrences = new Map<string, number>();
  return steps.map((text) => {
    const count = (occurrences.get(text) ?? 0) + 1;
    occurrences.set(text, count);
    return { key: `${count}:${text}`, text };
  });
}

export function TimelineContent({
  data,
  onRetry,
  loading = false,
  error = false,
  lang = "en",
  loadDocument,
  onOpenDetail,
  targetEventID,
  defaultExpandedTaskIDs = [],
}: TimelineContentProps) {
  const { session } = data;
  const timelineJump = useRef<HTMLButtonElement>(null);
  const panel = useTimelinePanel({
    data,
    lang,
    loadDocument,
    onRetry,
    fallbackFocus: timelineJump,
  });
  const openDetail: NonNullable<TimelineContentProps["onOpenDetail"]> = (
    target,
    trigger,
  ) => {
    onOpenDetail?.(target, trigger);
    panel.openDetail(target, trigger);
  };
  const t = timelineCopy(lang);
  const copy = evidenceCopy(lang);
  const desktop = useSyncExternalStore(subscribeDesktop, isDesktop);
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const returnFocus = useRef<HTMLElement | null>(null);
  const captureScroll = useRef<HTMLDivElement>(null);
  const galleryClose = useRef<HTMLButtonElement>(null);
  const timelineHeading = useRef<HTMLHeadingElement>(null);
  const [imageSize, setImageSize] = useState<{ url: string; label: string }>();
  const previousCapture = useRef<HTMLButtonElement>(null);
  const nextCapture = useRef<HTMLButtonElement>(null);
  const events = [...session.events].sort((a, b) => a.sequence - b.sequence);
  const groups = groupTimeline(session);
  const [expandedStages, setExpandedStages] = useState<Record<string, boolean>>(
    {},
  );
  const revisions = projectViewRevisions(events);
  const currentStage = groups.find(
    ({ stage }) =>
      stage &&
      !stage.withdrawn &&
      stage.event_id === session.current_stage_event_id,
  )?.stage;
  const evidenceStage =
    currentStage ??
    groups.filter(({ stage }) => stage && !stage.withdrawn).at(-1)?.stage;
  const open = (
    event: TimelineEvent,
    view: TimelineView,
    mode: Snapshot["mode"],
    index: number,
    trigger?: HTMLElement,
  ) => {
    const key = viewRevisionKey(event, view);
    const revision = key ? revisions.revisionByKey.get(key) : undefined;
    if (trigger) returnFocus.current = trigger;
    setImageSize(undefined);
    setSnapshot({
      sessionID: session.viewer_session_id,
      sessionVersion: session.version,
      candidates: structuredClone(session.candidates),
      event: { ...event },
      view: { ...view, steps: [...view.steps] },
      images: structuredClone(viewCaptures(data, view)),
      revision: revision
        ? {
            key: revision.key,
            number: revision.number,
            title: viewRevisionTitle(revision),
          }
        : undefined,
      mode,
      index,
    });
  };
  const desktopGallery = desktop && snapshot?.mode === "images";
  const legacyUpdate =
    !desktopGallery &&
    snapshot &&
    (snapshot.sessionID !== session.viewer_session_id ||
      snapshot.sessionVersion !== session.version);
  const galleryChain =
    snapshot?.revision && snapshot.sessionID === session.viewer_session_id
      ? revisions.chainByKey.get(snapshot.revision.key)
      : undefined;
  const currentRevision = galleryChain?.current;
  const successor =
    currentRevision &&
    snapshot?.revision &&
    currentRevision.number > snapshot.revision.number
      ? currentRevision
      : undefined;
  const selected = snapshot?.images[snapshot.index];
  const switchGalleryRevision = (revision: ViewRevision) => {
    const previousArtifact = selected?.artifact.artifact_id;
    const retainedIndex = previousArtifact
      ? viewCaptures(data, revision.view).findIndex(
          ({ artifact }) => artifact.artifact_id === previousArtifact,
        )
      : -1;
    open(revision.event, revision.view, "images", Math.max(retainedIndex, 0));
  };
  const goToTimeline = (id?: string) => {
    const node = id
      ? document.getElementById(`timeline-event-${id}`)
      : timelineHeading.current;
    if (!node) return;
    const canvas = node.closest<HTMLElement>('[data-slot="viewer-canvas"]');
    if (canvas)
      canvas.scrollTop +=
        node.getBoundingClientRect().top - canvas.getBoundingClientRect().top;
    node.tabIndex = -1;
    node.focus({ preventScroll: true });
  };
  const move = (direction: number) => {
    if (!snapshot || snapshot.images.length < 2) return;
    if (captureScroll.current?.contains(document.activeElement)) {
      const control = direction < 0 ? previousCapture : nextCapture;
      control.current?.focus({ preventScroll: true });
    }
    setSnapshot((current) =>
      current?.images.length
        ? {
            ...current,
            index:
              (current.index + direction + current.images.length) %
              current.images.length,
          }
        : current,
    );
  };
  const renderEvent = (
    event: TimelineEvent,
    index: number,
    children?: ReactNode,
    stageOpen = true,
    toggleStage?: () => void,
  ) => {
    const producer =
      event.actor.kind === "native_producer"
        ? session.producers.find(
            (p) =>
              p.producer_id ===
              (event.actor.kind === "native_producer"
                ? event.actor.producer_id
                : ""),
          )
        : undefined;
    const labels: Record<string, string> = {
      ...t.stageStates,
      ...t.states,
      ...t.taskStates,
    };
    const stageTasks =
      event.kind === "stage"
        ? (groups.find((g) => g.stage?.event_id === event.event_id)?.tasks ??
          [])
        : [];
    const nodeState =
      event.kind === "stage"
        ? event.stage_state
        : event.kind === "review"
          ? event.review_status === "completed"
            ? "completed"
            : event.review_status === "failed"
              ? "failed"
              : "in_review"
          : (event.audit?.next_state ??
            (event.kind === "closure"
              ? event.closure?.reason === "completed"
                ? "completed"
                : "paused"
              : undefined));
    const isTransition =
      event.kind === "state_transition" ||
      event.kind === "task_state_transition";
    const stateDriven =
      event.kind === "stage" || isTransition || event.kind === "review";
    // Only live work spins: a transition is a past change, and a stage left
    // in progress stops being live once the session is closed, failed or paused.
    const live =
      !isTransition && !["closed", "failed", "paused"].includes(session.state);
    const Icon = stateDriven
      ? nodeState === "blocked" || nodeState === "failed"
        ? CircleAlert
        : ["in_review", "awaiting_validation", "paused", "waiting"].includes(
              nodeState ?? "",
            )
          ? PauseCircle
          : nodeState === "in_progress" || nodeState === "active"
            ? live
              ? Spinner
              : CirclePlay
            : ["completed", "closed", "succeeded"].includes(nodeState ?? "")
              ? CheckCircle2
              : FileText
      : icons[event.kind];
    const shownTitle = event.withdrawn
      ? t.withdrawn
      : timelineEventTitle(event, lang);
    const body = eventBodyTexts(event, shownTitle);
    return (
      <TimelineItem
        key={event.event_id}
        step={index + 1}
        id={`timeline-event-${event.event_id}`}
        data-event-id={event.event_id}
        data-completed={event.stage_state === "completed" || undefined}
        className="scroll-mt-4 group-data-[orientation=vertical]/timeline:ms-9"
      >
        <TimelineSeparator className="bg-border group-data-[orientation=vertical]/timeline:top-1 group-data-[orientation=vertical]/timeline:-left-7 group-data-[orientation=vertical]/timeline:h-[calc(100%-2.25rem)] group-data-[orientation=vertical]/timeline:translate-y-6" />
        <TimelineIndicator
          className={`flex size-6 items-center justify-center border-0 bg-background group-data-[orientation=vertical]/timeline:-left-7 group-data-[orientation=vertical]/timeline:-top-0.5 ${timelineStateColor(nodeState)}`}
        >
          <Icon className="size-4 motion-reduce:animate-none" aria-hidden />
        </TimelineIndicator>
        <TimelineHeader className="flex min-w-0 items-start justify-between gap-2.5">
          <div className="flex min-w-0 flex-wrap items-center gap-2">
            <TimelineTitle
              className={
                event.kind === "stage"
                  ? "min-w-0 truncate"
                  : "min-w-0 break-words"
              }
              title={timelineEventTitle(event, lang)}
            >
              {shownTitle}
            </TimelineTitle>
            {stageTasks.length > 0 && (
              <span className="text-xs tabular-nums">
                {
                  stageTasks.filter((p) => p.segment.state === "completed")
                    .length
                }
                /{stageTasks.length} {t.completedTasks}
              </span>
            )}
            {toggleStage && (
              <CollapsibleTrigger
                render={
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`${stageOpen ? t.collapse : t.expand} ${timelineEventTitle(event, lang)}`}
                  />
                }
                onClick={toggleStage}
              >
                <ChevronDown
                  aria-hidden
                  className={stageOpen ? "size-4" : "size-4 -rotate-90"}
                />
              </CollapsibleTrigger>
            )}
            {!event.views?.length && (
              <TimelineTicketLinks
                session={session}
                refs={event.ticket_refs}
                lang={lang}
              />
            )}
          </div>
        </TimelineHeader>
        <EventContent
          hidden={!stageOpen}
          className="flex min-w-0 flex-col items-start gap-2 pb-1"
        >
          {!event.withdrawn && body.summary && (
            <TimelineSummary content={event.summary} lines={3} lang={lang} />
          )}
          {!event.withdrawn &&
            session.candidates.find(
              (c) => c.candidate_id === event.candidate_id,
            )?.branch &&
            event.kind === "work_started" && (
              <p className="break-words text-xs">
                <code>
                  {
                    session.candidates.find(
                      (c) => c.candidate_id === event.candidate_id,
                    )?.branch
                  }
                </code>
              </p>
            )}
          {!event.withdrawn &&
            event.views?.map((view) => {
              const key = viewRevisionKey(event, view);
              const chain = key ? revisions.chainByKey.get(key) : undefined;
              const later =
                chain?.revisions[
                  chain.revisions.findIndex(
                    (revision) => revision.key === key,
                  ) + 1
                ];
              const newer = later?.event;
              const captures = viewCaptures(data, view);
              const captionLabels = distinctCaptions(
                view.image_refs.map((ref) => ref.caption),
                t.captures,
              );
              return (
                <section
                  key={view.view_id}
                  aria-label={view.title}
                  className="flex w-full min-w-0 flex-col gap-3"
                >
                  <div className="flex min-w-0 flex-wrap items-center gap-2">
                    <h4
                      className="min-w-0 truncate text-sm font-medium text-foreground"
                      title={view.title}
                    >
                      {view.title}
                    </h4>
                    <TimelineTicketLinks
                      session={session}
                      refs={view.ticket_refs}
                      lang={lang}
                    />
                    {newer && (
                      <a
                        href={`#timeline-event-${newer.event_id}`}
                        className="text-xs underline underline-offset-4"
                      >
                        {t.superseded} {newer.title}
                      </a>
                    )}
                  </div>
                  <div className="grid min-w-0 grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-4">
                    {view.image_refs.map((ref, index) => {
                      const validIndex = captures.findIndex(
                        (capture) => capture.ref === ref,
                      );
                      const capture = captures[validIndex];
                      if (!capture)
                        return (
                          <p
                            key={ref.artifact_id}
                            className="text-xs text-muted-foreground"
                          >
                            {ref.caption} · {t.unavailable}
                          </p>
                        );
                      const { artifact, url } = capture;
                      return (
                        <figure
                          key={ref.artifact_id}
                          className="flex min-w-0 flex-col gap-1"
                        >
                          <CaptureThumbnail
                            url={url}
                            alt={
                              ref.alt ||
                              ref.caption ||
                              `${t.captures} ${index + 1}`
                            }
                            label={`${t.captures}: ${view.title} · ${ref.caption}`}
                            onOpen={(trigger) =>
                              open(event, view, "images", validIndex, trigger)
                            }
                            onRetry={onRetry}
                            retryLabel={t.retry}
                            failureLabel={t.imageFailed}
                          />
                          <figcaption className="flex min-w-0 items-center gap-1 text-xs">
                            <span aria-hidden>
                              {artifact.viewport === "mobile" ? (
                                <Smartphone className="size-3" />
                              ) : (
                                <Monitor className="size-3" />
                              )}
                            </span>
                            <span
                              className="truncate"
                              title={
                                ref.caption || `${t.captures} ${index + 1}`
                              }
                            >
                              {captionLabels[index]}
                            </span>
                          </figcaption>
                        </figure>
                      );
                    })}
                  </div>
                  <div>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={(e) =>
                        open(event, view, "instructions", 0, e.currentTarget)
                      }
                    >
                      <FileText aria-hidden />
                      {t.instructions}
                    </Button>
                  </div>
                </section>
              );
            })}
          {event.kind === "stage" && (
            <TimelineDocuments
              data={data}
              event={event}
              lang={lang}
              loadDocument={loadDocument}
              onOpen={panel.openDocument}
            />
          )}
          {body.reason && <p className="text-sm">{event.reason}</p>}
          {body.auditReason && <p className="text-sm">{event.audit?.reason}</p>}
          {children}
          {!event.withdrawn && event.closure && (
            <p className="text-sm">{event.closure.result}</p>
          )}
          <div
            data-slot="timeline-event-footer"
            className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground"
          >
            <TimelineDate className="mb-0" dateTime={event.created_at}>
              {timelineDate(event.created_at, lang)}
            </TimelineDate>
            {!event.withdrawn &&
              event.kind === "stage" &&
              event.stage_state && (
                <Badge
                  variant={
                    (
                      {
                        in_review: "info-light",
                        awaiting_validation: "warning-light",
                        in_progress: "warning-light",
                        completed: "success-light",
                        paused: "outline",
                        failed: "destructive-light",
                      } as const
                    )[event.stage_state]
                  }
                >
                  {t.stageStates[event.stage_state]}
                </Badge>
              )}
            <span title={producer?.source.native_session_id}>
              {event.actor.kind === "local_viewer"
                ? localViewerLabel(event.actor, t)
                : producer
                  ? `${producer.source.host} · ${producer.source.native_session_id.slice(0, 8)}`
                  : t.producerUnavailable}
            </span>
            {event.audit?.previous_state && event.audit.next_state && (
              <span>
                {labels[event.audit.previous_state] ??
                  event.audit.previous_state}{" "}
                → {labels[event.audit.next_state] ?? event.audit.next_state}
              </span>
            )}
            {(event.kind === "changes_reported" ||
              event.kind === "approval_reported") && <span>{t.reported}</span>}
            {!event.withdrawn && event.delivery_refs && (
              <TimelineDeliveryLinks
                session={session}
                refs={event.delivery_refs}
                lang={lang}
              />
            )}
          </div>
        </EventContent>
      </TimelineItem>
    );
  };
  return (
    <div className="mx-auto flex w-full min-w-0 max-w-2xl flex-col gap-6 pb-8 lg:max-w-5xl">
      {desktop && (!loading || events.length > 0) && (
        <EvidenceSummary
          stage={evidenceStage}
          chains={revisions.chains}
          data={data}
          lang={lang}
          onRetry={onRetry}
          goToStage={() => goToTimeline(evidenceStage?.event_id)}
          onOpen={(revision, index, trigger) =>
            open(revision.event, revision.view, "images", index, trigger)
          }
          onOpenDocument={panel.openSummaryDocument}
        />
      )}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2
          ref={timelineHeading}
          className="sr-only lg:not-sr-only lg:text-lg lg:font-semibold"
        >
          {t.timeline}
        </h2>
        <div
          role="toolbar"
          aria-label={t.timelineActions}
          className="flex flex-wrap items-center gap-2"
        >
          <TimelineTaskRegistry
            session={session}
            lang={lang}
            onRetry={onRetry}
            loading={loading}
            error={error}
          />
          <Button
            type="button"
            variant="outline"
            size="sm"
            className="self-start"
            ref={timelineJump}
            disabled={!events.length}
            onClick={() => {
              const visible = [
                ...document.querySelectorAll<HTMLElement>("[data-event-id]"),
              ].filter((node) => !node.closest("[hidden]"));
              const node = session.current_stage_event_id
                ? document.getElementById(
                    `timeline-event-${session.current_stage_event_id}`,
                  )
                : visible.at(-1);
              const canvas = node?.closest<HTMLElement>(
                '[data-slot="viewer-canvas"]',
              );
              if (node && canvas)
                canvas.scrollTop +=
                  node.getBoundingClientRect().top -
                  canvas.getBoundingClientRect().top;
              if (node) {
                node.tabIndex = -1;
                node.focus({ preventScroll: true });
              }
            }}
          >
            {t.goCurrent}
          </Button>
        </div>
      </div>
      {error && (
        <Alert variant="destructive">
          <AlertTitle>{t.loadFailed}</AlertTitle>
          <AlertAction>
            <Button type="button" variant="outline" size="sm" onClick={onRetry}>
              {t.retry}
            </Button>
          </AlertAction>
        </Alert>
      )}
      {loading && (
        <div
          role="status"
          aria-label={t.loading}
          className="flex flex-col gap-4"
        >
          <Skeleton className="h-4 w-2/3" />
          <Skeleton className="h-32 w-full" />
        </div>
      )}
      {!loading && events.length === 0 && (
        <div role="status" className="flex flex-col items-start gap-3">
          <p className="text-sm text-muted-foreground">{t.empty}</p>
          <Button type="button" variant="outline" size="sm" onClick={onRetry}>
            {t.reload}
          </Button>
        </div>
      )}
      <Timeline value={0} role="region" aria-label={t.timeline}>
        <TimelineItem
          step={1}
          id={`timeline-origin-${session.viewer_session_id}`}
          data-ui-origin="true"
          className="group-data-[orientation=vertical]/timeline:ms-9"
        >
          {events.length > 0 && (
            <TimelineSeparator className="bg-border group-data-[orientation=vertical]/timeline:top-1 group-data-[orientation=vertical]/timeline:-left-7 group-data-[orientation=vertical]/timeline:h-[calc(100%-2.25rem)] group-data-[orientation=vertical]/timeline:translate-y-6" />
          )}
          <TimelineIndicator className="flex size-6 items-center justify-center border-0 bg-background text-primary group-data-[orientation=vertical]/timeline:-left-7 group-data-[orientation=vertical]/timeline:-top-0.5">
            <CircleDot aria-hidden className="size-4" />
          </TimelineIndicator>
          <TimelineHeader>
            <TimelineTitle>{t.start}</TimelineTitle>
          </TimelineHeader>
          <EventContent className="flex flex-wrap items-center gap-2">
            <TimelineDate dateTime={session.created_at}>
              {timelineDate(session.created_at, lang)}
            </TimelineDate>
            <span
              className="text-xs text-muted-foreground"
              title={session.source.native_session_id}
            >
              {session.source.host} ·{" "}
              {session.source.native_session_id.slice(0, 8)}
            </span>
          </EventContent>
        </TimelineItem>
        {groups.map((group, index) => {
          if (!group.stage)
            return group.events.map((e) => renderEvent(e, index));
          const stage = group.stage;
          const targeted =
            stage.event_id === targetEventID ||
            group.events.some((e) => e.event_id === targetEventID) ||
            group.tasks.some((p) =>
              p.events.some((e) => e.event_id === targetEventID),
            );
          const forced =
            groupMustStayOpen(group, session.current_stage_event_id) ||
            targeted;
          const stageOpen = forced || (expandedStages[stage.event_id] ?? false);
          return (
            <Collapsible key={stage.event_id} open={stageOpen}>
              {renderEvent(
                stage,
                index,
                <CollapsibleContent keepMounted className="w-full min-w-0">
                  {!group.tasks.length &&
                    !group.events.length &&
                    !group.waits.length &&
                    ["build", "verify", "delivery"].includes(
                      stage.stage ?? "",
                    ) && (
                      <div
                        role="status"
                        className="flex flex-col items-start gap-2"
                      >
                        <p className="text-sm">{t.noTasks}</p>
                        <Button
                          type="button"
                          variant="outline"
                          size="sm"
                          onClick={onRetry}
                        >
                          {t.reload}
                        </Button>
                      </div>
                    )}
                  {group.tasks.length > 0 && (
                    <Timeline
                      value={0}
                      className="mt-4 w-full"
                      role="group"
                      aria-label={t.tasks}
                    >
                      {group.tasks.map((projection, i) => (
                        <TimelineTaskRow
                          key={projection.segment.segment_id}
                          projection={projection}
                          data={data}
                          initiallyExpanded={defaultExpandedTaskIDs.includes(
                            projection.task.task_id,
                          )}
                          targetEventID={targetEventID}
                          index={i}
                          last={i === group.tasks.length - 1}
                          lang={lang}
                          onOpen={openDetail}
                          renderActivity={(e) => renderEvent(e, i)}
                        />
                      ))}
                    </Timeline>
                  )}
                  {group.waits.length > 0 && (
                    <Timeline value={0} role="group" aria-label={t.checks}>
                      {group.waits.map((wait, i) => (
                        <TimelineWaitRow
                          key={wait.wait_id}
                          wait={wait}
                          index={i}
                          last={i === group.waits.length - 1}
                          lang={lang}
                          onOpen={openDetail}
                        />
                      ))}
                    </Timeline>
                  )}
                  {group.events.length > 0 && (
                    <Timeline value={0} role="group" aria-label={t.activity}>
                      {group.events.map((e, i) => renderEvent(e, i))}
                    </Timeline>
                  )}
                </CollapsibleContent>,
                stageOpen,
                forced
                  ? undefined
                  : () =>
                      setExpandedStages((old) => ({
                        ...old,
                        [stage.event_id]: !stageOpen,
                      })),
              )}
            </Collapsible>
          );
        })}
      </Timeline>
      {panel.sheet}
      <Dialog
        open={Boolean(snapshot)}
        onOpenChange={(open) => {
          if (!open) setSnapshot(null);
        }}
      >
        <DialogContent
          finalFocus={() =>
            returnFocus.current?.isConnected
              ? returnFocus.current
              : (timelineJump.current ?? true)
          }
          style={{
            width: "calc(100vw - 2rem)",
            maxWidth: snapshot?.mode === "images" ? "72rem" : "40rem",
          }}
          onKeyDown={(e) => {
            if (
              snapshot?.mode !== "images" ||
              (e.target instanceof Element &&
                e.target.closest(
                  '[role="menu"], [aria-expanded="true"][aria-haspopup="menu"]',
                ))
            )
              return;
            if (e.key === "ArrowRight") {
              e.preventDefault();
              move(1);
            }
            if (e.key === "ArrowLeft") {
              e.preventDefault();
              move(-1);
            }
          }}
        >
          <div
            className={
              desktopGallery
                ? "flex flex-wrap items-start justify-between gap-2"
                : undefined
            }
          >
            <DialogHeader>
              <DialogTitle
                className={
                  desktopGallery
                    ? "flex min-w-0 items-center gap-2 lg:text-xl lg:font-semibold"
                    : undefined
                }
              >
                {desktopGallery && (
                  <Images className="size-4 shrink-0" aria-hidden />
                )}
                {desktopGallery
                  ? (snapshot?.revision?.title ?? snapshot?.view.title)
                  : snapshot?.view.title}
              </DialogTitle>
              <DialogDescription
                render={<div />}
                aria-live={desktopGallery ? "polite" : undefined}
                className={
                  desktopGallery
                    ? "flex flex-wrap items-center gap-2 text-xs"
                    : "whitespace-pre-line"
                }
              >
                {desktopGallery && snapshot?.revision ? (
                  <>
                    {snapshot.event.title !== snapshot.revision.title &&
                      snapshot.event.title !== snapshot.view.title && (
                        <span>{snapshot.event.title}</span>
                      )}
                    {successor ? (
                      <>
                        <Badge variant="outline">
                          {copy.viewing} v{snapshot.revision.number} ·{" "}
                          {copy.superseded}
                        </Badge>
                        <Badge variant="success-light">
                          {copy.current} v{successor.number}
                        </Badge>
                      </>
                    ) : currentRevision ? (
                      <Badge variant="success-light">
                        {copy.current} v{snapshot.revision.number}
                      </Badge>
                    ) : (
                      <Badge variant="outline">
                        {copy.viewing} v{snapshot.revision.number}
                      </Badge>
                    )}
                    {snapshot.revision.number === 1 && !successor && (
                      <span>{copy.first}</span>
                    )}
                    <span>{timelineDate(snapshot.event.created_at, lang)}</span>
                  </>
                ) : (
                  snapshot && timelineEventTitle(snapshot.event, lang)
                )}
              </DialogDescription>
            </DialogHeader>
            {desktopGallery && (
              <div className="flex flex-wrap items-center gap-2">
                {successor && (
                  <Button
                    type="button"
                    size="sm"
                    onClick={() => {
                      galleryClose.current?.focus({ preventScroll: true });
                      switchGalleryRevision(successor);
                    }}
                  >
                    {copy.showCurrent}
                  </Button>
                )}
                {galleryChain && galleryChain.revisions.length > 1 && (
                  <DropdownMenu>
                    <DropdownMenuTrigger
                      render={
                        <Button type="button" variant="outline" size="sm" />
                      }
                    >
                      <History aria-hidden />
                      {copy.changeVersion}
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuRadioGroup
                        value={snapshot.revision?.key}
                        onValueChange={(key) => {
                          const revision = galleryChain.revisions.find(
                            (item) => item.key === key,
                          );
                          if (revision) switchGalleryRevision(revision);
                        }}
                      >
                        {[...galleryChain.revisions]
                          .reverse()
                          .map((revision) => (
                            <DropdownMenuRadioItem
                              key={revision.key}
                              value={revision.key}
                              closeOnClick
                            >
                              {revision.key === galleryChain.current.key
                                ? copy.current
                                : copy.superseded}{" "}
                              v{revision.number}
                            </DropdownMenuRadioItem>
                          ))}
                      </DropdownMenuRadioGroup>
                    </DropdownMenuContent>
                  </DropdownMenu>
                )}
                <DialogCancel ref={galleryClose} variant="outline" size="sm">
                  <X aria-hidden />
                  {t.close}
                </DialogCancel>
              </div>
            )}
          </div>
          {legacyUpdate && (
            <Alert variant="info">
              <AlertDescription>{t.updateAvailable}</AlertDescription>
            </Alert>
          )}
          {snapshot?.mode === "instructions" ? (
            <div className="flex min-h-0 flex-col gap-4 overflow-auto">
              {snapshot.view.steps.length ? (
                <ol className="flex list-decimal flex-col gap-3 pl-5 text-sm leading-relaxed">
                  {keyedSteps(snapshot.view.steps).map((step) => (
                    <li className="whitespace-pre-line" key={step.key}>
                      {step.text}
                    </li>
                  ))}
                </ol>
              ) : (
                <p className="text-sm text-muted-foreground">{t.noSteps}</p>
              )}
              <Separator />
              <div className="flex flex-col gap-1">
                <p className="text-xs font-medium text-muted-foreground">
                  {t.expected}
                </p>
                <p className="whitespace-pre-line text-sm leading-relaxed">
                  {snapshot.view.expected_result}
                </p>
              </div>
            </div>
          ) : selected ? (
            <div
              key={selected.url}
              ref={captureScroll}
              className="flex min-h-0 flex-col gap-3 overflow-auto"
            >
              <CaptureImage
                src={selected.url}
                alt={selected.ref.alt ?? selected.ref.caption}
                label={t.imageFailed}
                retryLabel={t.retry}
                onRetry={onRetry}
                className={
                  desktopGallery
                    ? "mx-auto max-h-[65dvh] max-w-full object-contain"
                    : "mx-auto min-h-[min(8rem,25dvh)] max-w-full object-contain"
                }
                onDimensions={
                  desktopGallery
                    ? (label) => setImageSize({ url: selected.url, label })
                    : undefined
                }
              />
              <p className="text-sm">{selected.ref.caption}</p>
              <p className="text-xs text-muted-foreground">
                {desktopGallery &&
                  imageSize?.url === selected.url &&
                  `${imageSize.label} · `}
                {t[selected.artifact.viewport]} · {t[selected.artifact.theme]} ·{" "}
                {t.captured}:{" "}
                {timelineDate(selected.artifact.captured_at, lang)} ·{" "}
                <code
                  className="inline-block max-w-full truncate align-bottom"
                  title={
                    snapshot?.candidates.find(
                      (c) => c.candidate_id === selected.artifact.candidate_id,
                    )?.commit
                  }
                >
                  {
                    snapshot?.candidates.find(
                      (c) => c.candidate_id === selected.artifact.candidate_id,
                    )?.commit
                  }
                </code>
              </p>
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">{t.unavailable}</p>
          )}
          <DialogFooter>
            {desktopGallery && snapshot.images.length === 1 ? (
              <span aria-live="polite" className="text-xs tabular-nums">
                {snapshot.index + 1} / {snapshot.images.length}
              </span>
            ) : snapshot?.mode === "images" && snapshot.images.length > 0 ? (
              <div className="flex items-center gap-2">
                <Button
                  ref={previousCapture}
                  type="button"
                  variant="outline"
                  size={desktopGallery ? "sm" : "icon-sm"}
                  aria-label={t.previous}
                  disabled={snapshot.images.length < 2}
                  onClick={() => move(-1)}
                >
                  <ChevronLeft aria-hidden />
                  {desktopGallery && copy.previous}
                </Button>
                <span aria-live="polite" className="text-xs tabular-nums">
                  {snapshot.index + 1} / {snapshot.images.length}
                </span>
                <Button
                  ref={nextCapture}
                  type="button"
                  variant="outline"
                  size={desktopGallery ? "sm" : "icon-sm"}
                  aria-label={t.next}
                  disabled={snapshot.images.length < 2}
                  onClick={() => move(1)}
                >
                  {desktopGallery && copy.next}
                  <ChevronRight aria-hidden />
                </Button>
              </div>
            ) : null}
            {!desktopGallery && (
              <DialogCancel variant="outline" size="sm">
                <X aria-hidden />
                {t.close}
              </DialogCancel>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
