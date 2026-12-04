package main

import "tricell-hive/tooling/viewer"

// timelineSummaryEvents is how many of the newest events `session get` prints
// without --full.
const timelineSummaryEvents = 10

// timelineSummaryText bounds each free-text field a summary repeats.
const timelineSummaryText = 240

type timelineSessionHeader struct {
	ViewerSessionID     string                `json:"viewer_session_id"`
	ProjectKey          string                `json:"project_key"`
	ProjectName         string                `json:"project_name"`
	Source              viewer.TimelineSource `json:"source"`
	WorkKey             *string               `json:"work_key"`
	Title               string                `json:"title"`
	Summary             string                `json:"summary"`
	State               viewer.TimelineState  `json:"state"`
	Archived            bool                  `json:"archived"`
	Pinned              bool                  `json:"pinned"`
	Version             int64                 `json:"version"`
	CreatedAt           string                `json:"created_at"`
	UpdatedAt           string                `json:"updated_at"`
	ClosedAt            *string               `json:"closed_at"`
	CurrentStageEventID *string               `json:"current_stage_event_id"`
}

type timelineSessionCounts struct {
	Events       int            `json:"events"`
	EventsByKind map[string]int `json:"events_by_kind"`
	Tickets      int            `json:"tickets"`
	Artifacts    int            `json:"artifacts"`
	Documents    int            `json:"documents"`
	Tasks        int            `json:"tasks"`
	Waits        int            `json:"waits"`
	Deliveries   int            `json:"deliveries"`
	Candidates   int            `json:"candidates"`
	Producers    int            `json:"producers"`
	PendingJoin  int            `json:"pending_join_requests"`
}

type timelineEventLine struct {
	EventID    string                    `json:"event_id"`
	Sequence   int64                     `json:"sequence"`
	Kind       viewer.TimelineEventKind  `json:"kind"`
	Title      string                    `json:"title,omitempty"`
	Summary    string                    `json:"summary,omitempty"`
	Stage      viewer.TimelineStage      `json:"stage,omitempty"`
	StageState viewer.TimelineStageState `json:"stage_state,omitempty"`
	CreatedAt  string                    `json:"created_at"`
	Withdrawn  bool                      `json:"withdrawn,omitempty"`
}

// timelineSessionSummary is what `hive view session get` prints without
// --full: the header, the counts and the newest events, in the response's own
// order, so a producer decides its next step without the whole history.
type timelineSessionSummary struct {
	SchemaVersion int                   `json:"schema_version"`
	Mode          string                `json:"mode"`
	Session       timelineSessionHeader `json:"session"`
	Counts        timelineSessionCounts `json:"counts"`
	Events        []timelineEventLine   `json:"events"`
	Omitted       int                   `json:"events_omitted"`
	Full          string                `json:"full"`
}

func summarizeTimelineSession(r viewer.TimelineSessionResponse) timelineSessionSummary {
	s := r.Session
	counts := timelineSessionCounts{Events: len(s.Events), EventsByKind: map[string]int{}, Tickets: len(s.Tickets), Artifacts: len(s.Artifacts), Documents: len(s.Documents), Tasks: len(s.Tasks), Waits: len(s.Waits), Deliveries: len(s.Deliveries), Candidates: len(s.Candidates), Producers: len(s.Producers), PendingJoin: len(s.PendingJoinRequests)}
	for _, e := range s.Events {
		counts.EventsByKind[string(e.Kind)]++
	}
	recent := s.Events
	if len(recent) > timelineSummaryEvents {
		recent = recent[len(recent)-timelineSummaryEvents:]
	}
	lines := make([]timelineEventLine, 0, len(recent))
	for _, e := range recent {
		lines = append(lines, timelineEventLine{EventID: e.EventID, Sequence: e.Sequence, Kind: e.Kind, Title: truncateRunes(e.Title, timelineSummaryText), Summary: truncateRunes(e.Summary, timelineSummaryText), Stage: e.Stage, StageState: e.StageState, CreatedAt: e.CreatedAt, Withdrawn: e.Withdrawn})
	}
	header := timelineSessionHeader{ViewerSessionID: s.ViewerSessionID, ProjectKey: s.ProjectKey, ProjectName: s.ProjectName, Source: s.Source, WorkKey: s.WorkKey, Title: truncateRunes(s.Title, timelineSummaryText), Summary: truncateRunes(s.Summary, timelineSummaryText), State: s.State, Archived: s.Archived, Pinned: s.Pinned, Version: s.Version, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt, ClosedAt: s.ClosedAt, CurrentStageEventID: s.CurrentStageEventID}
	return timelineSessionSummary{SchemaVersion: r.SchemaVersion, Mode: r.Mode, Session: header, Counts: counts, Events: lines, Omitted: len(s.Events) - len(recent), Full: "hive view session get <session-id> --full prints the whole session"}
}
