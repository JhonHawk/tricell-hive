import {
  FileText,
  History,
  Images,
  LocateFixed,
  Monitor,
  Smartphone,
} from "lucide-react";
import { useId, useState } from "react";
import { Badge } from "@/components/reui/badge";
import {
  Frame,
  FrameHeader,
  FramePanel,
  FrameTitle,
} from "@/components/reui/frame";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import type {
  TimelineEvent,
  TimelineSessionResponse,
  TimelineView,
} from "./timeline-contract";
import { isSafeTimelineArtifactURL } from "./timeline-contract";
import {
  type TimelineLanguage,
  timelineCopy,
  timelineDate,
} from "./timeline-copy";
import { documentChains } from "./timeline-document-chains";
import type { TimelineDocumentOpener } from "./timeline-documents";
import { CaptureThumbnail } from "./timeline-images";
import {
  type ViewChain,
  type ViewRevision,
  viewRevisionTitle,
} from "./timeline-view-revisions";

export const evidenceCopy = (lang: TimelineLanguage) =>
  lang === "es"
    ? {
        current: "Vigente",
        viewing: "Viendo",
        superseded: "Sustituida",
        first: "Primera versión",
        previous: "Anterior",
        next: "Siguiente",
        history: "Historial",
        changeVersion: "Cambiar versión",
        openGallery: "Abrir galería",
        showCurrent: "Mostrar vigente",
        lastStage: "Última etapa",
        currentStage: "Etapa actual",
        goStage: "Ir a la etapa",
        goTimeline: "Ir a la línea de tiempo",
        empty: "Sin capturas en esta etapa",
        evidence: "Evidencia de la etapa",
        report: "Informe de apoyo",
        openReport: "Abrir informe",
        count: (n: number) => (n === 1 ? "1 captura" : `${n} capturas`),
      }
    : {
        current: "Current",
        viewing: "Viewing",
        superseded: "Superseded",
        first: "First version",
        previous: "Previous",
        next: "Next",
        history: "History",
        changeVersion: "Change version",
        openGallery: "Open gallery",
        showCurrent: "Show current",
        lastStage: "Last stage",
        currentStage: "Current stage",
        goStage: "Go to stage",
        goTimeline: "Go to timeline",
        empty: "No captures in this stage",
        evidence: "Stage evidence",
        report: "Supporting report",
        openReport: "Open report",
        count: (n: number) => (n === 1 ? "1 capture" : `${n} captures`),
      };

export function viewCaptures(
  data: TimelineSessionResponse,
  view: TimelineView,
) {
  return view.image_refs.flatMap((ref) => {
    const artifact = data.session.artifacts.find(
      (a) => a.artifact_id === ref.artifact_id,
    );
    const url = data.artifact_urls?.[ref.artifact_id];
    return artifact &&
      isSafeTimelineArtifactURL(url, data.session.viewer_session_id)
      ? [{ ref, artifact, url }]
      : [];
  });
}

type OpenCapture = (
  revision: ViewRevision,
  index: number,
  trigger: HTMLElement,
) => void;
type ViewCapture = ReturnType<typeof viewCaptures>[number];

function EvidenceThumbnail({
  capture,
  label,
  onOpen,
  onRetry,
  lang,
}: {
  capture: ViewCapture;
  label: string;
  onOpen: (trigger: HTMLElement) => void;
  onRetry: () => void;
  lang: TimelineLanguage;
}) {
  const [dimensions, setDimensions] = useState<string>();
  const { ref, artifact, url } = capture;
  const t = timelineCopy(lang);
  const Icon = artifact.viewport === "mobile" ? Smartphone : Monitor;
  return (
    <figure className="flex min-w-0 flex-col gap-1">
      <CaptureThumbnail
        url={url}
        alt={ref.alt || ref.caption || t[artifact.viewport]}
        label={label}
        onOpen={onOpen}
        onRetry={onRetry}
        retryLabel={t.retry}
        failureLabel={t.imageFailed}
        fit="contain"
        onDimensions={setDimensions}
      />
      <figcaption className="flex min-w-0 flex-col gap-1 text-xs">
        <span className="flex min-w-0 items-center gap-1" title={ref.caption}>
          <Icon className="size-4 shrink-0" aria-hidden />
          <span className="truncate">
            {ref.caption || t[artifact.viewport]}
          </span>
        </span>
        {dimensions && (
          <span className="text-muted-foreground tabular-nums">
            {dimensions}
          </span>
        )}
      </figcaption>
    </figure>
  );
}

function EvidenceRow({
  chain,
  data,
  primary,
  lang,
  onRetry,
  onOpen,
}: {
  chain: ViewChain;
  data: TimelineSessionResponse;
  primary: boolean;
  lang: TimelineLanguage;
  onRetry: () => void;
  onOpen: OpenCapture;
}) {
  const titleID = useId();
  const t = timelineCopy(lang);
  const copy = evidenceCopy(lang);
  const revision = chain.current;
  const title = viewRevisionTitle(revision);
  const captures = viewCaptures(data, revision.view);
  const history = chain.revisions.slice(0, -1).reverse();
  return (
    <Collapsible>
      <section aria-labelledby={titleID} className="flex flex-col gap-2">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div className="flex min-w-0 flex-col gap-0.5">
            <div className="flex flex-wrap items-center gap-2">
              <h3
                id={titleID}
                className="flex min-w-0 items-center gap-2 text-sm font-semibold"
              >
                <Images className="size-4 shrink-0" aria-hidden />
                <span className="break-words">{title}</span>
              </h3>
              <Badge variant="success-light">
                {copy.current} v{revision.number}
              </Badge>
            </div>
            <p className="text-xs text-muted-foreground">
              {revision.number === 1 && `${copy.first} · `}
              {copy.count(captures.length)} ·{" "}
              {timelineDate(revision.event.created_at, lang)}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {history.length > 0 && (
              <CollapsibleTrigger
                render={
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    aria-label={`${copy.history}: ${title}`}
                  />
                }
              >
                <History aria-hidden />
                {copy.history}
              </CollapsibleTrigger>
            )}
            <Button
              type="button"
              variant={primary ? "default" : "outline"}
              size="sm"
              aria-label={`${copy.openGallery}: ${title}`}
              onClick={(e) => onOpen(revision, 0, e.currentTarget)}
              disabled={!captures.length}
            >
              {copy.openGallery}
            </Button>
          </div>
        </div>
        <div className="grid w-full max-w-lg grid-cols-3 gap-3">
          {captures.slice(0, 3).map((capture, index) => (
            <EvidenceThumbnail
              key={`${capture.ref.artifact_id}:${capture.url}`}
              capture={capture}
              label={`${t.captures}: ${title} · ${capture.ref.caption || index + 1}`}
              onOpen={(trigger) => onOpen(revision, index, trigger)}
              onRetry={onRetry}
              lang={lang}
            />
          ))}
        </div>
        {captures.length < revision.view.image_refs.length && (
          <div
            role="status"
            className="flex items-center gap-2 text-xs text-muted-foreground"
          >
            {t.unavailable}
            <Button type="button" variant="outline" size="sm" onClick={onRetry}>
              {t.retry}
            </Button>
          </div>
        )}
        {history.length > 0 && (
          <CollapsibleContent className="flex flex-col gap-1">
            {history.map((previous) => (
              <div
                key={previous.key}
                className="flex flex-wrap items-center gap-2"
              >
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={(e) => onOpen(previous, 0, e.currentTarget)}
                >
                  {viewRevisionTitle(previous)} · v{previous.number}
                </Button>
                <Badge variant="outline">{copy.superseded}</Badge>
                <span className="text-xs text-muted-foreground">
                  {timelineDate(previous.event.created_at, lang)}
                </span>
              </div>
            ))}
          </CollapsibleContent>
        )}
      </section>
    </Collapsible>
  );
}

export function EvidenceSummary({
  stage,
  chains,
  data,
  lang,
  onRetry,
  goToStage,
  onOpen,
  onOpenDocument,
}: {
  stage?: TimelineEvent;
  chains: ViewChain[];
  data: TimelineSessionResponse;
  lang: TimelineLanguage;
  onRetry: () => void;
  goToStage: () => void;
  onOpen: OpenCapture;
  onOpenDocument: TimelineDocumentOpener;
}) {
  const titleID = useId();
  const t = timelineCopy(lang);
  const copy = evidenceCopy(lang);
  const reports = stage
    ? documentChains(data.session).flatMap((chain) => {
        const current = chain.revisions
          .filter(({ revision }) => !revision.task_id)
          .map((item, index) => ({ ...item, number: index + 1 }))
          .filter(
            ({ event }) =>
              !event.withdrawn &&
              (event.event_id === stage.event_id ||
                event.stage_event_id === stage.event_id),
          )
          .at(-1);
        return current ? [current] : [];
      })
    : [];
  const galleries = stage
    ? chains.filter(
        ({ current }) =>
          current.view.image_refs.length > 0 &&
          (current.event.event_id === stage.event_id ||
            current.event.stage_event_id === stage.event_id),
      )
    : [];
  return (
    <Frame
      role="region"
      aria-labelledby={titleID}
      spacing="sm"
      variant="inverse"
    >
      <FrameHeader className="flex-row flex-wrap items-center justify-between gap-2">
        <FrameTitle
          id={titleID}
          role="heading"
          aria-level={2}
          className="flex flex-wrap items-center gap-2"
        >
          {stage ? (
            <>
              <span className="text-xs font-normal text-muted-foreground">
                {stage.event_id === data.session.current_stage_event_id
                  ? copy.currentStage
                  : copy.lastStage}
              </span>
              {stage.stage ? t.stageNames[stage.stage] : stage.title}
            </>
          ) : (
            copy.evidence
          )}
        </FrameTitle>
        {stage && (
          <Button type="button" variant="outline" size="sm" onClick={goToStage}>
            <LocateFixed aria-hidden />
            {copy.goStage}
          </Button>
        )}
      </FrameHeader>
      <FramePanel fit className="flex flex-col divide-y divide-border">
        {galleries.length === 0 && (
          <div
            role="status"
            className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground"
          >
            {copy.empty}
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={goToStage}
            >
              {copy.goTimeline}
            </Button>
          </div>
        )}
        {galleries.map((chain, index) => (
          <div
            key={chain.revisions[0]?.key ?? chain.current.key}
            className="py-3 first:pt-0 last:pb-0"
          >
            <EvidenceRow
              chain={chain}
              data={data}
              primary={index === 0}
              lang={lang}
              onRetry={onRetry}
              onOpen={onOpen}
            />
          </div>
        ))}
        {reports.map(({ event, revision, number }) => (
          <div
            key={revision.document_key}
            className="flex flex-wrap items-start justify-between gap-2 pt-3 first:pt-0"
          >
            <div className="flex flex-col gap-0.5">
              <div className="flex flex-wrap items-center gap-2 text-sm font-medium">
                <FileText className="size-4" aria-hidden />
                {revision.tabs.length === 1
                  ? revision.tabs[0]?.label
                  : copy.report}
                <Badge variant="success-light">
                  {copy.current} v{number}
                </Badge>
              </div>
              <p className="text-xs text-muted-foreground">
                {timelineDate(revision.created_at, lang)}
              </p>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={(e) =>
                onOpenDocument(
                  event.event_id,
                  e.currentTarget,
                  revision.document_key,
                  revision.document_revision_id,
                )
              }
            >
              {copy.openReport}
            </Button>
          </div>
        ))}
      </FramePanel>
    </Frame>
  );
}
