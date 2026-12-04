package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"tricell-hive/tooling/viewer"
)

func TestSessionGetSummaryKeepsHeaderCountsAndNewestEventsUnderTheCap(t *testing.T) {
	session := viewer.TimelineSession{ViewerSessionID: strings.Repeat("a", 64), ProjectKey: "project", ProjectName: "Project", Title: "Long work", Summary: strings.Repeat("scope ", 200), State: "active", Version: 301, Tickets: make([]viewer.TimelineTicket, 2), Artifacts: make([]viewer.TimelineArtifact, 4)}
	for i := 1; i <= 300; i++ {
		kind := viewer.TimelineEventKind("request")
		if i%3 == 0 {
			kind = "stage"
		}
		session.Events = append(session.Events, viewer.TimelineEvent{EventID: fmt.Sprintf("event-%03d", i), Sequence: int64(i), Kind: kind, Title: "Title", Summary: strings.Repeat("detail ", 80), CreatedAt: "2026-12-04T00:00:00Z", Origin: "native"})
	}
	var out bytes.Buffer
	if err := viewTimelineOutput(&out, summarizeTimelineSession(viewer.TimelineSessionResponse{SchemaVersion: 3, Mode: "timeline_api", Session: session})); err != nil {
		t.Fatal(err)
	}
	if out.Len() > defaultOutputCap {
		t.Fatalf("default session get prints %d bytes, cap %d", out.Len(), defaultOutputCap)
	}
	var got timelineSessionSummary
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Session.ViewerSessionID != session.ViewerSessionID || got.Session.Version != 301 || got.Session.State != "active" {
		t.Fatalf("header lost: %+v", got.Session)
	}
	if got.Counts.Events != 300 || got.Counts.EventsByKind["stage"] != 100 || got.Counts.Tickets != 2 || got.Counts.Artifacts != 4 {
		t.Fatalf("counts wrong: %+v", got.Counts)
	}
	if len(got.Events) != timelineSummaryEvents || got.Events[0].EventID != "event-291" || got.Events[len(got.Events)-1].EventID != "event-300" || got.Omitted != 290 {
		t.Fatalf("newest events wrong: %d omitted %d first %s", len(got.Events), got.Omitted, got.Events[0].EventID)
	}
	if !strings.Contains(got.Full, "--full") {
		t.Fatalf("summary does not name --full: %q", got.Full)
	}
}
