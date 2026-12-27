package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/viewer"
)

// lead returns the identity of the work's lead, the producer sync runs as.
func (s *syncCLI) lead(w viewer.TimelineSession) (string, string) {
	s.t.Helper()
	for _, p := range w.Producers {
		if p.ProducerID == w.ForegroundProducerID {
			return string(p.Source.Host), p.Source.NativeSessionID
		}
	}
	s.t.Fatal("the work has no lead producer")
	return "", ""
}

// syncDigest is what the viewer shows of a work that sync's checks read: each
// stage occurrence and its state, the current one, the work's state, and each
// task's segments with their state and the occurrence they are bound to.
func syncDigest(w viewer.TimelineSession) string {
	occurrence := map[string]string{}
	var out []string
	for _, e := range w.Events {
		if e.Kind == "stage" && !e.Withdrawn {
			occurrence[e.EventID] = fmt.Sprintf("%s#%d", e.Stage, len(occurrence))
			out = append(out, occurrence[e.EventID]+"="+string(e.StageState))
		}
	}
	current := ""
	if w.CurrentStageEventID != nil {
		current = occurrence[*w.CurrentStageEventID]
	}
	out = append(out, "current="+current, "state="+string(w.State))
	for _, t := range w.Tasks {
		for _, seg := range t.Segments {
			out = append(out, fmt.Sprintf("%s/%s=%s@%s", t.TaskKey, seg.PlannedStage, seg.State, occurrence[seg.DisplayStageEventID]))
		}
	}
	return strings.Join(out, " ")
}

// The copy sync checks a declaration on ends as the viewer does after the
// declaration runs, so a valid declaration is never rejected by a copy that
// drifted from the viewer.
func TestWorkSyncSimulationMatchesTheViewer(t *testing.T) {
	s := newSyncCLI(t)
	// reentry names the stage's latest occurrence; previous names the one it
	// follows, as the retry of an interrupted re-entry does; completeFirst
	// completes the latest occurrence before the step, as an interrupted close
	// did.
	type step struct {
		stage, state, tasks, close       string
		reentry, previous, completeFirst bool
	}
	reopened := func(retry step) []step {
		return []step{
			{stage: "build", state: "completed", tasks: `[{"key":"T1","title":"First","state":"completed"}]`},
			{stage: "build", state: "in_review", tasks: `[{"key":"T1","state":"in_review"}]`, reentry: true},
			retry,
		}
	}
	for _, seq := range []struct {
		key   string
		steps []step
	}{
		{"simulated", []step{
			{stage: "build", state: "in_progress", tasks: `[{"key":"T1","title":"First","state":"blocked",` + syncBlock + `},{"key":"T2","title":"Second"}]`},
			{stage: "verify", state: "in_review", tasks: `[{"key":"T5","title":"Check","state":"in_progress"}]`},
			{stage: "build", state: "in_review", tasks: `[{"key":"T1","state":"completed","resolution":"Access granted"},{"key":"T3","title":"Third","state":"in_review"}]`},
			{stage: "build", state: "completed", tasks: `[{"key":"T2","state":"completed"},{"key":"T3","state":"completed"}]`},
			{stage: "build", state: "in_progress", tasks: `[{"key":"T2","state":"in_progress"},{"key":"T4","title":"Fourth"}]`, reentry: true},
			{stage: "verify", state: "completed", tasks: `[{"key":"T5","state":"completed"}]`},
			{stage: "build", state: "completed", tasks: `[{"key":"T2","state":"completed"},{"key":"T4","state":"completed"}]`},
			{stage: "build", state: "in_review", tasks: `[{"key":"T4","state":"in_review"}]`, reentry: true, close: "completed"},
		}},
		{"retried-active", reopened(step{stage: "build", state: "in_review", tasks: `[{"key":"T1","state":"in_review"}]`, previous: true, close: "completed"})},
		{"retried-completed", reopened(step{stage: "build", state: "in_review", tasks: `[{"key":"T1","state":"in_review"}]`, previous: true, completeFirst: true, close: "completed"})},
	} {
		open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", seq.key, "--title", "Simulated", "--summary", "The copy matches the viewer"))
		for _, st := range seq.steps {
			if st.completeFirst {
				s.must("", "stage", "--work-id", open.WorkID, "--stage", st.stage, "--state", "completed", "--reason", "Interrupted close")
			}
			w := s.session(open.WorkID)
			c := viewWorkCommand{Action: "sync", Options: management.Options{Scope: "user", StateDir: s.f.stateDir}, WorkID: open.WorkID, Stage: st.stage, State: st.state, Reason: "Declare", CloseOutcome: st.close}
			c.Host, c.NativeSessionID = s.lead(w)
			if err := json.Unmarshal([]byte(st.tasks), &c.SyncTasks); err != nil {
				t.Fatal(err)
			}
			args := []string{"sync", "--work-id", open.WorkID, "--stage", st.stage, "--state", st.state, "--reason", "Declare", "--tasks", "-"}
			switch {
			case st.reentry:
				c.PreviousStage = workLifecycleStage(w, st.stage).EventID
			case st.previous:
				c.PreviousStage = workLifecycleStage(w, st.stage).RelatedEventID
			}
			if c.PreviousStage != "" {
				args = append(args, "--previous-stage", c.PreviousStage)
			}
			if st.close != "" {
				args = append(args, "--close", st.close)
			}
			e, err := openViewWorkEngine(c)
			if err != nil {
				t.Fatal(err)
			}
			actor, err := e.lifecycleGate(w, c)
			if err != nil {
				e.Close()
				t.Fatal(err)
			}
			simulation := newViewWorkSimulation(e, w, actor)
			_, err = e.syncSteps(c, simulation.runner())
			e.Close()
			if err != nil {
				t.Fatalf("%s: %s %s: simulation rejected a valid declaration: %v", seq.key, st.stage, st.state, err)
			}
			s.must(st.tasks, args...)
			if got, want := syncDigest(simulation.s), syncDigest(s.session(open.WorkID)); got != want {
				t.Fatalf("%s: %s %s: simulated\n%s\nviewer\n%s", seq.key, st.stage, st.state, got, want)
			}
		}
	}
}

// When the real run finds the declared stage finished, as after a stage that
// ended once the simulation passed, it stops before it registers the new task
// or closes the work. The test runs the real steps alone on a finished stage.
func TestWorkSyncRealRunStopsBeforeRegisteringInAFinishedStage(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "raced", "--title", "Raced", "--summary", "The stage ended meanwhile"))
	s.must(`[{"key":"T1","title":"First","state":"completed"}]`, "sync", "--stage", "build", "--state", "completed", "--reason", "Done", "--tasks", "-")
	w := s.session(open.WorkID)
	c := viewWorkCommand{Action: "sync", Options: management.Options{Scope: "user", StateDir: s.f.stateDir}, WorkID: open.WorkID, Stage: "build", State: "completed", Reason: "Declare", CloseOutcome: "completed", SyncTasks: []viewWorkSyncTask{{Key: "T2", Title: "Second"}}}
	c.Host, c.NativeSessionID = s.lead(w)
	e, err := openViewWorkEngine(c)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	var ran []string
	_, err = e.syncSteps(c, viewWorkSyncRunner{
		read:      func() (viewer.TimelineSession, error) { return e.session(c.WorkID) },
		lifecycle: func(c viewWorkCommand) (viewWorkResult, error) { ran = append(ran, c.Action); return e.lifecycle(c) },
		closeWork: func(c viewWorkCommand) (viewWorkResult, error) { ran = append(ran, c.Action); return e.closeWork(c) },
	})
	if err == nil || !strings.Contains(err.Error(), "active_stage_required") {
		t.Fatalf("got %v, want active_stage_required", err)
	}
	if after := s.session(open.WorkID); len(ran) != 0 || after.Version != w.Version {
		t.Fatalf("the real run wrote: steps %v, version %d -> %d", ran, w.Version, after.Version)
	}
}
