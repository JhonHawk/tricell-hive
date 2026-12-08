package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/viewer"
)

// syncCLI runs one `hive view work` command the way an agent does: parsed from
// its arguments, with the identity and the current work resolved, against the
// fixture's viewer.
type syncCLI struct {
	t        *testing.T
	f        *viewFixture
	project  string
	commands int
}

func newSyncCLI(t *testing.T) *syncCLI {
	f, c := workEngineFixture(t)
	withIdentityDeps(t, map[string]string{"CLAUDE_CODE_SESSION_ID": "sync-session-one"})
	return &syncCLI{t: t, f: f, project: c.Project}
}

func (s *syncCLI) run(stdin string, args ...string) (string, error) {
	s.t.Helper()
	s.commands++
	var out bytes.Buffer
	err := runViewWork(append(args, "--state-dir", s.f.stateDir), &out, strings.NewReader(stdin))
	return out.String(), err
}

func (s *syncCLI) must(stdin string, args ...string) string {
	s.t.Helper()
	out, err := s.run(stdin, args...)
	if err != nil {
		s.t.Fatalf("hive view work %s: %v", strings.Join(args, " "), err)
	}
	if len(out) > 4096 {
		s.t.Fatalf("receipt of %d bytes exceeds the bounded output", len(out))
	}
	return out
}

func (s *syncCLI) session(id string) viewer.TimelineSession {
	s.t.Helper()
	r, err := viewer.DecodeTimelineSessionResponse([]byte(s.f.mustView("session", "get", id, "--full")))
	if err != nil {
		s.t.Fatal(err)
	}
	return r.Session
}

func decodeSync(t *testing.T, out string) viewWorkSyncResult {
	t.Helper()
	var r viewWorkSyncResult
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("receipt %q: %v", out, err)
	}
	return r
}

const syncThreeTasks = `[{"key":"T1","title":"Parse the input","state":"in_progress"},{"key":"T2","title":"Write the output"},{"key":"T3","title":"Cover with tests"}]`
const syncThreeDone = `[{"key":"T1","title":"Parse the input","state":"completed"},{"key":"T2","title":"Write the output","state":"completed"},{"key":"T3","title":"Cover with tests","state":"completed"}]`

// AC1: a build without a plan publishes its stage, three tasks with their
// states and the close, with the final read included, in three commands and
// with no binding error.
func TestWorkSyncBuildWithoutPlanInThreeCommands(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "no-plan-build", "--title", "Build without a plan", "--summary", "Three tasks, no change folder"))
	if open.Result != "opened" || open.WorkID == "" {
		t.Fatalf("open: %+v", open)
	}
	start := decodeSync(t, s.must(syncThreeTasks, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Start the build", "--tasks", "-"))
	if start.Result != "updated" || start.StageID == "" || len(start.Tasks) != 3 {
		t.Fatalf("first sync: %+v", start)
	}
	finish := decodeSync(t, s.must(syncThreeDone, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Finish the build", "--tasks", "-", "--close", "completed"))
	if finish.Result != "updated" || finish.State != "closed" || finish.WorkID != open.WorkID {
		t.Fatalf("closing sync: %+v", finish)
	}
	if s.commands != 3 {
		t.Fatalf("%d commands, want 3", s.commands)
	}
	if closure := workClosure(s.session(open.WorkID)); closure == nil || closure.Summary != "Finish the build" || closure.Closure == nil || closure.Closure.Result != "Finish the build" {
		t.Fatalf("closure %+v, want the declaration's reason as its result", closure)
	}

	// What the viewer shows: the closed work, the stage and three tasks bound to it.
	work := s.session(open.WorkID)
	if work.State != viewer.TimelineClosed || len(work.Tasks) != 3 || work.CurrentStageEventID != nil {
		t.Fatalf("work %s, %d tasks, current stage %v", work.State, len(work.Tasks), work.CurrentStageEventID)
	}
	stage := workLifecycleStage(work, "build")
	if stage == nil || stage.StageState != "completed" {
		t.Fatalf("stage %+v", stage)
	}
	for _, task := range work.Tasks {
		seg := task.Segments[0]
		if seg.State != "completed" || seg.DisplayStageEventID != stage.EventID {
			t.Fatalf("task %s: %s bound to %q", task.TaskKey, seg.State, seg.DisplayStageEventID)
		}
	}
	// The receipt names every task and segment.
	for _, task := range finish.Tasks {
		stored := workLifecycleTask(work, task.Key)
		if stored == nil || stored.TaskID != task.TaskID || stored.Segments[0].SegmentID != task.SegmentID || task.State != "completed" {
			t.Fatalf("receipt %+v does not match the viewer", task)
		}
	}
	// The work is no longer current: a command without --work-id has none to act on.
	if _, err := s.run("", "close", "--outcome", "completed", "--reason", "Again"); err == nil || !strings.Contains(err.Error(), "work-id required: this session has no open work") {
		t.Fatalf("a closed work stayed current: %v", err)
	}
}

func TestWorkSyncRepeatedDeclarationIsUnchanged(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "repeat", "--title", "Repeat", "--summary", "Idempotent sync"))
	args := []string{"sync", "--stage", "build", "--state", "in_progress", "--reason", "Start the build", "--tasks", "-"}
	first := decodeSync(t, s.must(syncThreeTasks, args...))
	again := decodeSync(t, s.must(syncThreeTasks, args...))
	if again.Result != "unchanged" || again.SessionVersion != first.SessionVersion || len(again.Tasks) != 3 || again.StageID != first.StageID {
		t.Fatalf("repeat: %+v after %+v", again, first)
	}
	// The viewer saw nothing new either.
	if got := s.session(open.WorkID).Version; got != first.SessionVersion {
		t.Fatalf("version moved from %d to %d", first.SessionVersion, got)
	}
}

func TestWorkSyncAddsTasksLaterAndWalksThroughStates(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "later", "--title", "Later", "--summary", "Tasks arrive in turns"))
	s.must(`[{"key":"T1","title":"First"}]`, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Start", "--tasks", "-")
	// T1 completes directly from not_started (the sync walks through in_progress); T2 arrives now.
	r := decodeSync(t, s.must(`[{"key":"T1","title":"First","state":"completed"},{"key":"T2","title":"Second","state":"in_review"}]`, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Progress", "--tasks", "-"))
	if r.Result != "updated" || len(r.Tasks) != 2 || r.Tasks[0].State != "completed" || r.Tasks[1].State != "in_review" {
		t.Fatalf("%+v", r)
	}
	work := s.session(open.WorkID)
	if len(work.Tasks) != 2 || work.Tasks[0].PlanOrder == work.Tasks[1].PlanOrder {
		t.Fatalf("tasks %+v", work.Tasks)
	}
	// A task blocked with its reason, and resumed with a resolution.
	blocked := `[{"key":"T2","title":"Second","state":"blocked","block":{"reason":"Waiting for access","steps":["Ask the owner"],"owner":"Maintainer","resume_when":"Access granted"}}]`
	if b := decodeSync(t, s.must(blocked, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Blocked", "--tasks", "-")); b.Tasks[0].State != "blocked" {
		t.Fatalf("%+v", b)
	}
	resumed := `[{"key":"T2","title":"Second","state":"completed","resolution":"Access granted by the owner"}]`
	if b := decodeSync(t, s.must(resumed, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Resumed", "--tasks", "-")); b.Tasks[0].State != "completed" {
		t.Fatalf("%+v", b)
	}
}

// A registered task moves with its key and state alone, as the publication
// reference tells agents; only a task sync has to create needs a title, and a
// declaration that would create one without it writes nothing.
func TestWorkSyncMovesARegisteredTaskByKeyAndState(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "by-key", "--title", "By key", "--summary", "State updates name the task by key"))
	s.must(syncThreeTasks, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Start", "--tasks", "-")
	r := decodeSync(t, s.must(`[{"key":"T1","state":"completed"},{"key":"T2","state":"in_progress"}]`, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Progress", "--tasks", "-"))
	if r.Result != "updated" || len(r.Tasks) != 2 || r.Tasks[0].State != "completed" || r.Tasks[1].State != "in_progress" {
		t.Fatalf("%+v", r)
	}
	work := s.session(open.WorkID)
	if got := workLifecycleTask(work, "T1"); got == nil || got.Title != "Parse the input" || got.Segments[0].State != "completed" {
		t.Fatalf("T1 %+v", got)
	}
	before := work.Version
	_, err := s.run(`[{"key":"T1","state":"completed"},{"key":"T4","state":"in_progress"}]`, "sync", "--stage", "build", "--state", "in_progress", "--reason", "New task", "--tasks", "-")
	if err == nil || !strings.Contains(err.Error(), "task_title_required") {
		t.Fatalf("a new task without a title: %v", err)
	}
	if after := s.session(open.WorkID); after.Version != before || len(after.Tasks) != 3 {
		t.Fatalf("the rejected declaration wrote: version %d -> %d, %d tasks", before, after.Version, len(after.Tasks))
	}
}

// A declaration that names a withdrawn task, or a task with no segment in the
// declared stage, is rejected before sync writes anything: the stage keeps its
// state and the work its version.
func TestWorkSyncRejectsAnUnusableTaskBeforeAnyWrite(t *testing.T) {
	for _, tc := range []struct{ name, stage, state, tasks, want string }{
		{"no segment in the stage", "verify", "in_review", `[{"key":"T1","state":"completed"}]`, "task_segment_not_found"},
		{"no segment, no state", "verify", "in_review", `[{"key":"T1"}]`, "task_segment_not_found"},
		{"withdrawn", "build", "in_review", `[{"key":"T2","state":"completed"}]`, "task_not_found"},
		{"withdrawn, no state", "build", "in_review", `[{"key":"T2"}]`, "task_not_found"},
		{"withdrawn, beside a new task", "build", "in_review", `[{"key":"T3","title":"Third"},{"key":"T2","state":"completed"}]`, "task_not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSyncCLI(t)
			open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "unusable-task", "--title", "Unusable task", "--summary", "All or nothing"))
			s.must(`[{"key":"T1","title":"First"},{"key":"T2","title":"Second"}]`, "sync", "--stage", "build", "--state", "in_progress", "--reason", "Start", "--tasks", "-")
			image := testPNG(t, t.TempDir(), "capture.png", color.RGBA{R: 200, A: 255})
			evidence := decodeEvidence(t, s.must("", "evidence", "--stage", "build", "--view-title", "Build", "--image", image, "--candidate", "abc123", "--branch", "feature", "--base", "development"))
			s.must(`{"withdrawn":true,"decision_reference":"`+evidence.EventID+`"}`, "task", "update", "--key", "T2", "--reason", "Out of scope", "--json", "-")
			before := s.session(open.WorkID)
			if task := workLifecycleTask(before, "T2"); task == nil || !task.Withdrawn {
				t.Fatalf("T2 not withdrawn: %+v", task)
			}
			_, err := s.run(tc.tasks, "sync", "--stage", tc.stage, "--state", tc.state, "--reason", "Declare", "--tasks", "-")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			if after := s.session(open.WorkID); after.Version != before.Version {
				t.Fatalf("the rejected declaration wrote: version %d -> %d", before.Version, after.Version)
			}
		})
	}
}

const syncBlock = `"block":{"reason":"Waiting for access","steps":["Ask the owner"],"owner":"Maintainer","resume_when":"Access granted"}`

// syncWorkState is what a rejected declaration must leave as it was: the work's
// version, the declared stage's latest occurrence and its summary, and the
// journal's bytes.
type syncWorkState struct {
	version int64
	stage   string
	summary string
	journal string
}

func (s *syncCLI) state(workID, stage string) syncWorkState {
	s.t.Helper()
	w := s.session(workID)
	got := syncWorkState{version: w.Version}
	if latest := workLifecycleStage(w, stage); latest != nil {
		got.stage = latest.EventID + " " + string(latest.StageState)
		got.summary = latest.Summary
	}
	raw, err := os.ReadFile(filepath.Join(s.f.stateDir, "publisher", "v1", "journal.json"))
	if err != nil {
		s.t.Fatal(err)
	}
	got.journal = string(raw)
	return got
}

// collaborator accepts a second producer into the work, the way a lead accepts
// an assignee, and returns its source.
func (s *syncCLI) collaborator(workID string) viewWorkSource {
	s.t.Helper()
	w := s.session(workID)
	scenario := &timelineScenario{t: s.t, f: s.f, input: filepath.Join(s.t.TempDir(), "request.json"), id: workID, actor: viewer.TimelineActor{Kind: "native_producer", ProducerID: w.ForegroundProducerID}}
	source := viewWorkSource{Host: "claude-code", NativeSessionID: "sync-collaborator"}
	joined := scenario.result([]string{"producer", "request", workID}, viewer.TimelineJoinRequestInput{SchemaVersion: 3, OperationID: "sync-join", Source: viewer.TimelineSource{Host: source.Host, NativeSessionID: source.NativeSessionID, ProjectRoot: s.project}, ExpectedSessionVersion: w.Version, Reason: "Accept collaborator"})
	scenario.result([]string{"producer", "accept", workID}, viewer.TimelineProducerAcceptRequest{TimelineNativeOperation: scenario.base("sync-accept"), RequestID: joined.RequestID})
	return source
}

func (s *syncCLI) syncAs(source viewWorkSource, workID, stage, state, tasks string, edits ...func(*viewWorkCommand)) error {
	s.t.Helper()
	c := viewWorkCommand{Action: "sync", Options: management.Options{Scope: "user", StateDir: s.f.stateDir}, Host: string(source.Host), NativeSessionID: source.NativeSessionID, WorkID: workID, Stage: stage, State: state, Reason: "Declare"}
	for _, edit := range edits {
		edit(&c)
	}
	if err := json.Unmarshal([]byte(tasks), &c.SyncTasks); err != nil {
		s.t.Fatal(err)
	}
	var out bytes.Buffer
	return executeViewWork(c, &out)
}

// A declaration that a later step would reject is rejected before sync writes
// anything, with the code that step gives: the work keeps its version, the
// stage its state and the journal its bytes. Each case writes something first
// without the validation sync runs before its first write.
func TestWorkSyncRejectsBeforeAnyWrite(t *testing.T) {
	type declare func(s *syncCLI, workID string) error
	sync := func(stage, state, tasks string, extra ...string) declare {
		return func(s *syncCLI, workID string) error {
			_, err := s.run(tasks, append([]string{"sync", "--work-id", workID, "--stage", stage, "--state", state, "--reason", "Declare", "--tasks", "-"}, extra...)...)
			return err
		}
	}
	started := func(s *syncCLI, workID string) {
		s.must(`[{"key":"T1","title":"First"},{"key":"T2","title":"Second"}]`, "sync", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Start", "--tasks", "-")
	}
	completed := func(s *syncCLI, workID string) {
		started(s, workID)
		s.must(`[{"key":"T1","state":"completed"},{"key":"T2","state":"completed"}]`, "sync", "--work-id", workID, "--stage", "build", "--state", "completed", "--reason", "Done", "--tasks", "-")
	}
	// reentered leaves a second occurrence of build, related to the first and
	// completed, and returns the first.
	reentered := func(s *syncCLI, workID string) string {
		completed(s, workID)
		first := workLifecycleStage(s.session(workID), "build").EventID
		s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Re-open", "--previous-stage", first)
		s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "completed", "--reason", "Done again")
		return first
	}
	// reentryEdited leaves a re-entry from the first occurrence of build that an
	// earlier run started with the summary "Reopened" and that was then edited to
	// "Edited", completed when ended is set, and returns the first occurrence.
	reentryEdited := func(s *syncCLI, workID string, ended bool) string {
		completed(s, workID)
		first := workLifecycleStage(s.session(workID), "build").EventID
		s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Re-open", "--previous-stage", first, "--summary", "Reopened")
		s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Edit", "--summary", "Edited")
		if ended {
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "completed", "--reason", "Done again")
		}
		return first
	}
	shared := func(s *syncCLI, workID string) viewWorkSource {
		started(s, workID)
		source := s.collaborator(workID)
		image := testPNG(s.t, s.t.TempDir(), "capture.png", color.RGBA{R: 200, A: 255})
		evidence := decodeEvidence(s.t, s.must("", "evidence", "--work-id", workID, "--stage", "build", "--view-title", "Build", "--image", image, "--candidate", "abc123", "--branch", "feature", "--base", "development"))
		assignee, _ := json.Marshal(source)
		s.must(`{"stage":"build","assignee":`+string(assignee)+`,"decision_reference":"`+evidence.EventID+`"}`, "task", "update", "--work-id", workID, "--key", "T1", "--reason", "Hand over", "--json", "-")
		return source
	}
	for _, tc := range []struct {
		name, want string
		change     bool
		setup      func(s *syncCLI, workID string) declare
	}{
		{"a blocked task moved without a resolution", "resolution", false, func(s *syncCLI, workID string) declare {
			s.must(`[{"key":"T1","title":"First","state":"blocked",`+syncBlock+`}]`, "sync", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Blocked", "--tasks", "-")
			return sync("build", "in_review", `[{"key":"T1","state":"completed"}]`)
		}},
		{"a segment assigned to another producer", "segment_assignee_required", false, func(s *syncCLI, workID string) declare {
			source := shared(s, workID)
			return func(s *syncCLI, workID string) error {
				return s.syncAs(source, workID, "build", "completed", `[{"key":"T1","state":"in_progress"},{"key":"T2","state":"in_progress"}]`)
			}
		}},
		{"a new task in a work with a plan", "confirmed_plan_revision_required", true, func(s *syncCLI, workID string) declare {
			return sync("build", "in_progress", `[{"key":"T1","title":"First"}]`)
		}},
		{"more tasks than the work holds", "limit", false, func(s *syncCLI, workID string) declare {
			var tasks []string
			for n := 1; n <= viewer.TimelineMaxTasks; n++ {
				tasks = append(tasks, fmt.Sprintf(`{"key":"T%d","title":"Task %d"}`, n, n))
			}
			if _, err := s.run("["+strings.Join(tasks, ",")+"]", "sync", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Start", "--tasks", "-"); err != nil {
				s.t.Fatal(err)
			}
			return sync("build", "in_review", `[{"key":"T101","title":"One too many"}]`)
		}},
		{"a stage ended by a producer that is not the lead", "lead_required", false, func(s *syncCLI, workID string) declare {
			source := shared(s, workID)
			return func(s *syncCLI, workID string) error {
				return s.syncAs(source, workID, "build", "completed", `[{"key":"T1","state":"in_progress"}]`)
			}
		}},
		{"a finished stage declared with the other end state", "stage_start_required", false, func(s *syncCLI, workID string) declare {
			completed(s, workID)
			return sync("build", "failed", `[{"key":"T3","title":"Third"}]`)
		}},
		{"an active stage declared as a re-entry", "previous_stage_only_for_reentry", false, func(s *syncCLI, workID string) declare {
			started(s, workID)
			stage := workLifecycleStage(s.session(workID), "build")
			return sync("build", "completed", `[{"key":"T1","state":"completed"}]`, "--previous-stage", stage.EventID)
		}},
		{"a re-entry naming an occurrence that ended in another state, without a close", "explicit_stage_predecessor_required", false, func(s *syncCLI, workID string) declare {
			return sync("build", "in_review", `[{"key":"T1","state":"in_review"}]`, "--previous-stage", reentered(s, workID))
		}},
		{"a re-entry naming an occurrence the active one does not follow", "previous_stage_only_for_reentry", false, func(s *syncCLI, workID string) declare {
			first := reentered(s, workID)
			second := workLifecycleStage(s.session(workID), "build").EventID
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Re-open again", "--previous-stage", second)
			return sync("build", "in_review", `[{"key":"T1","state":"in_review"}]`, "--previous-stage", first)
		}},
		{"a re-entry naming an occurrence whose follower moved past the declared state", "previous_stage_only_for_reentry", false, func(s *syncCLI, workID string) declare {
			completed(s, workID)
			first := workLifecycleStage(s.session(workID), "build").EventID
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Re-open", "--previous-stage", first)
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "awaiting_validation", "--reason", "Validate")
			return sync("build", "in_review", `[{"key":"T1","state":"in_review"}]`, "--previous-stage", first)
		}},
		{"a re-entry retry whose summary was edited after the run", "previous_stage_only_for_reentry", false, func(s *syncCLI, workID string) declare {
			completed(s, workID)
			first := workLifecycleStage(s.session(workID), "build").EventID
			retry := sync("build", "in_progress", `[{"key":"T1","state":"in_progress"}]`, "--previous-stage", first, "--summary", "Reopened")
			if err := retry(s, workID); err != nil {
				s.t.Fatal(err)
			}
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Edit", "--summary", "Edited")
			return retry
		}},
		{"a re-entry retry declared in another active state whose summary was edited after the run", "previous_stage_only_for_reentry", false, func(s *syncCLI, workID string) declare {
			completed(s, workID)
			first := workLifecycleStage(s.session(workID), "build").EventID
			retry := sync("build", "in_review", `[{"key":"T1","state":"in_review"}]`, "--previous-stage", first, "--summary", "Reopened")
			if err := retry(s, workID); err != nil {
				s.t.Fatal(err)
			}
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_review", "--reason", "Edit", "--summary", "Edited")
			return retry
		}},
		{"a re-entry retry declared in another active state while its occurrence is in progress with an edited summary", "previous_stage_only_for_reentry", false, func(s *syncCLI, workID string) declare {
			return sync("build", "in_review", `[{"key":"T1","state":"in_review"}]`, "--previous-stage", reentryEdited(s, workID, false), "--summary", "Reopened")
		}},
		{"a re-entry retry whose occurrence ended after its summary was edited", "previous_stage_only_for_reentry", false, func(s *syncCLI, workID string) declare {
			return sync("build", "completed", `[{"key":"T1","state":"completed"}]`, "--previous-stage", reentryEdited(s, workID, true), "--summary", "Reopened")
		}},
		// The lead's authority on the stage is checked before the summary.
		{"a re-entry retry by a producer that is not the lead, whose occurrence ended after its summary was edited", "lead_required", false, func(s *syncCLI, workID string) declare {
			first := reentryEdited(s, workID, true)
			source := s.collaborator(workID)
			return func(s *syncCLI, workID string) error {
				return s.syncAs(source, workID, "build", "completed", `[{"key":"T1","state":"completed"}]`, func(c *viewWorkCommand) {
					c.PreviousStage, c.Summary = first, "Reopened"
				})
			}
		}},
		{"a failed re-entry with a close naming an occurrence that ended completed", "explicit_stage_predecessor_required", false, func(s *syncCLI, workID string) declare {
			return sync("build", "failed", `[{"key":"T1","state":"completed"}]`, "--previous-stage", reentered(s, workID), "--close", "abandoned")
		}},
		{"a task moved in a finished stage", "active_stage_required", false, func(s *syncCLI, workID string) declare {
			completed(s, workID)
			return sync("build", "completed", `[{"key":"T3","title":"Third"},{"key":"T1","state":"in_progress"}]`)
		}},
		{"a new task in a finished stage", "active_stage_required", false, func(s *syncCLI, workID string) declare {
			completed(s, workID)
			return sync("build", "completed", `[{"key":"T3","title":"Third"}]`)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSyncCLI(t)
			args := []string{"open", "--project", s.project, "--key", "all-or-nothing", "--title", "All or nothing", "--summary", "A rejected declaration writes nothing"}
			if tc.change {
				args = append(args, "--change", filepath.Join(s.project, "A"))
			}
			open := decodeSync(t, s.must("", args...))
			declaration := tc.setup(s, open.WorkID)
			before := s.state(open.WorkID, "build")
			err := declaration(s, open.WorkID)
			after := s.state(open.WorkID, "build")
			wrote := fmt.Sprintf("version %d -> %d, stage %q -> %q, summary %q -> %q, journal changed %v", before.version, after.version, before.stage, after.stage, before.summary, after.summary, before.journal != after.journal)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s; %s", err, tc.want, wrote)
			}
			if after != before {
				t.Fatalf("the rejected declaration wrote: %s", wrote)
			}
		})
	}
}

// A valid declaration writes what it wrote before sync validated it whole: the
// same stage, tasks, states and bindings, in the same number of writes.
func TestWorkSyncValidDeclarationWritesAsBefore(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "as-before", "--title", "As before", "--summary", "A valid declaration"))
	var versions []int64
	for _, step := range []struct {
		tasks string
		args  []string
	}{
		{`[{"key":"T1","title":"First","state":"blocked",` + syncBlock + `},{"key":"T2","title":"Second"}]`, []string{"--stage", "build", "--state", "in_progress"}},
		{`[{"key":"T1","state":"in_review","resolution":"Access granted"},{"key":"T2","state":"completed"},{"key":"T3","title":"Third","state":"in_progress"}]`, []string{"--stage", "build", "--state", "in_review"}},
		{`[{"key":"T1","state":"completed"},{"key":"T3","state":"completed"}]`, []string{"--stage", "build", "--state", "completed", "--close", "completed"}},
	} {
		r := decodeSync(t, s.must(step.tasks, append([]string{"sync", "--work-id", open.WorkID, "--reason", "Declare", "--tasks", "-"}, step.args...)...))
		versions = append(versions, r.SessionVersion)
	}
	work := s.session(open.WorkID)
	stage := workLifecycleStage(work, "build")
	if work.State != viewer.TimelineClosed || stage == nil || stage.StageState != "completed" {
		t.Fatalf("work %s, stage %+v", work.State, stage)
	}
	for _, key := range []string{"T1", "T2", "T3"} {
		task := workLifecycleTask(work, key)
		if task == nil {
			t.Fatalf("%s missing", key)
		}
		segment := workLifecycleSegment(task, "build")
		if segment == nil || segment.State != "completed" || segment.DisplayStageEventID != stage.EventID {
			t.Fatalf("%s segment %+v", key, segment)
		}
	}
	if want := []int64{7, 15, 19}; fmt.Sprint(versions) != fmt.Sprint(want) {
		t.Fatalf("versions after each declaration %v, want %v", versions, want)
	}
}

// A sync on a closed work reports the closed work, not the title a task it
// names lacks, so the agent fixes the real condition first.
func TestWorkSyncOnAClosedWorkReportsItBeforeAMissingTitle(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "closed-first", "--title", "Closed first", "--summary", "Error order"))
	s.must("", "sync", "--stage", "build", "--state", "in_progress", "--reason", "Start", "--close", "completed")
	_, err := s.run(`[{"key":"T5","state":"in_progress"}]`, "sync", "--work-id", open.WorkID, "--stage", "build", "--state", "in_progress", "--reason", "Late", "--previous-stage", "build", "--tasks", "-")
	if err == nil || !strings.Contains(err.Error(), "session_closed") {
		t.Fatalf("got %v, want session_closed", err)
	}
}

// show acts on the session's current work when --work-id is omitted, as the
// publication reference says.
func TestWorkShowUsesTheCurrentWork(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "show-current", "--title", "Show current", "--summary", "No work ID"))
	out := s.must("", "show")
	if !strings.Contains(out, open.WorkID) {
		t.Fatalf("show without --work-id: %.200s", out)
	}
}

func TestWorkSyncRejectsInvalidDeclarationsOffline(t *testing.T) {
	id := strings.Repeat("a", 64)
	base := []string{"sync", "--work-id", id, "--host", "codex", "--native-session-id", "s1", "--stage", "build", "--state", "in_progress", "--reason", "Sync", "--tasks", "-"}
	for _, tc := range []struct{ name, raw, want string }{
		{"empty", `[]`, "tasks: invalid task count"},
		{"duplicate key", `[{"key":"T1","title":"A"},{"key":"T1","title":"B"}]`, "tasks[1].key: duplicate task key"},
		{"key zero", `[{"key":"T0","title":"A"}]`, "tasks[0].key"},
		{"state", `[{"key":"T1","title":"A","state":"done"}]`, "tasks[0].state: unsupported state"},
		{"blocked without block", `[{"key":"T1","title":"A","state":"blocked"}]`, "tasks[0]"},
		{"unknown field", `[{"key":"T1","title":"A","order":1}]`, "tasks[0].order: unknown field"},
		{"empty title", `[{"key":"T1","title":" "}]`, "tasks[0].title"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseViewWorkCommand(base, strings.NewReader(tc.raw))
			if err == nil || !strings.Contains(err.Error(), "invalid semantic JSON: "+tc.want) && !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %v, want %q", err, tc.want)
			}
		})
	}
	for _, args := range [][]string{
		{"sync", "--work-id", id, "--host", "codex", "--native-session-id", "s1", "--stage", "build", "--state", "in_progress"},
		{"sync", "--work-id", id, "--host", "codex", "--native-session-id", "s1", "--stage", "deploy", "--state", "in_progress", "--reason", "x"},
		{"sync", "--work-id", id, "--host", "codex", "--native-session-id", "s1", "--stage", "build", "--state", "in_progress", "--reason", "x", "--close", "done"},
	} {
		if _, err := parseViewWorkCommand(args, strings.NewReader("")); err == nil {
			t.Fatalf("%v accepted", args)
		}
	}
}

func TestWorkOpenWithoutChangeFolder(t *testing.T) {
	s := newSyncCLI(t)
	// The project defaults to the repository the command runs in.
	t.Chdir(filepath.Join(s.project))
	first := decodeSync(t, s.must("", "open", "--key", "default-project", "--title", "Default project", "--summary", "Runs where it is"))
	again := decodeSync(t, s.must("", "open", "--key", "default-project", "--title", "Edited title", "--summary", "Runs where it is"))
	if first.WorkID == "" || again.WorkID != first.WorkID || again.SessionVersion != first.SessionVersion {
		t.Fatalf("reopen: %+v then %+v", first, again)
	}
	other := decodeSync(t, s.must("", "open", "--key", "second", "--title", "Second", "--summary", "A second work in the same session"))
	if other.WorkID == first.WorkID {
		t.Fatal("two keys collapsed")
	}
	// The journal that was written is still readable, with no binding for either.
	e, err := openViewWorkEngine(viewWorkCommand{Options: management.Options{Scope: "user", StateDir: s.f.stateDir}})
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if len(e.journal.Bindings) != 0 {
		t.Fatalf("a work without a change folder was bound: %+v", e.journal.Bindings)
	}
	// With two current works a command must name one.
	if _, err := s.run("", "close", "--outcome", "completed", "--reason", "Done"); err == nil || !strings.Contains(err.Error(), "work-id required") {
		t.Fatalf("close with two current works: %v", err)
	}
}

func TestWorkTasksRegisterNeedsAPlanOnlyWithAChangeFolder(t *testing.T) {
	f, c := workEngineFixture(t)
	register := func(workID string) error {
		var out bytes.Buffer
		args := []string{"tasks", "register", "--work-id", workID, "--host", c.Host, "--native-session-id", c.NativeSessionID, "--state-dir", f.stateDir, "--json", "-"}
		return runViewWork(args, &out, strings.NewReader(`[{"key":"T1","title":"Task","summary":"Task","order":1,"segments":[{"stage":"build","order":1}]}]`))
	}
	withFolder := engineWorkOpen(t, c)
	if err := register(withFolder.WorkID); err == nil || !strings.Contains(err.Error(), "confirmed_plan_revision_required") {
		t.Fatalf("with a change folder: %v", err)
	}
	c.Change, c.Key, c.Title = "", "no-folder", "No folder"
	without := engineWorkOpen(t, c)
	if err := register(without.WorkID); err != nil {
		t.Fatalf("without a change folder: %v", err)
	}
}

func TestWorkCloseCompletesTheActiveStageAndReadsBack(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "close", "--title", "Close", "--summary", "Close completes the stage"))
	s.must("", "sync", "--stage", "build", "--state", "in_review", "--reason", "Review the build")
	closed := decodeSync(t, s.must("", "close", "--outcome", "completed", "--reason", "Integrated and verified"))
	if closed.State != "closed" || closed.Result != "updated" {
		t.Fatalf("%+v", closed)
	}
	work := s.session(open.WorkID)
	if work.State != viewer.TimelineClosed || workLifecycleStage(work, "build").StageState != "completed" {
		t.Fatalf("work %s, stage %+v", work.State, workLifecycleStage(work, "build"))
	}
	// The same declaration with --close, repeated after the close, changes nothing.
	again, err := s.run("", "sync", "--work-id", open.WorkID, "--stage", "build", "--state", "completed", "--reason", "Review the build", "--close", "completed")
	if err != nil {
		t.Fatal(err)
	}
	if r := decodeSync(t, again); r.Result != "unchanged" || r.State != "closed" {
		t.Fatalf("%+v", r)
	}
}

// testPNG writes a small PNG whose bytes depend on its color.
func testPNG(t *testing.T, dir, name string, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		for y := 0; y < 8; y++ {
			img.Set(x, y, c)
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, buffer.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func decodeEvidence(t *testing.T, out string) viewWorkEvidenceResult {
	t.Helper()
	var r viewWorkEvidenceResult
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("receipt %q: %v", out, err)
	}
	return r
}

// AC7: two captures, their candidate and a view that supersedes an earlier one,
// each in one command.
func TestWorkEvidencePublishesCapturesCandidateAndSupersedingView(t *testing.T) {
	s := newSyncCLI(t)
	dir := t.TempDir()
	profile := testPNG(t, dir, "profile.png", color.RGBA{R: 200, A: 255})
	chat := testPNG(t, dir, "chat.png", color.RGBA{G: 200, A: 255})
	fixed := testPNG(t, dir, "chat-fixed.png", color.RGBA{B: 200, A: 255})
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "evidence", "--title", "Evidence", "--summary", "Captures for validation"))
	s.must("", "sync", "--stage", "verify", "--state", "awaiting_validation", "--reason", "Ready for validation")
	// Evidence explicitly targets verify while build owns the foreground.
	s.must("", "sync", "--stage", "build", "--state", "in_progress", "--reason", "Parallel build")

	// Without a candidate there is nothing to attach the captures to.
	if _, err := s.run("", "evidence", "--stage", "verify", "--view-title", "Chat", "--image", chat); err == nil || !strings.Contains(err.Error(), "candidate_required") {
		t.Fatalf("no candidate: %v", err)
	}
	if _, err := s.run("", "evidence", "--stage", "verify", "--view-title", "Chat", "--image", filepath.Join(dir, "missing.png"), "--candidate", "abc123", "--branch", "feature", "--base", "development"); err == nil || !strings.Contains(err.Error(), "image_unreadable") {
		t.Fatalf("missing image: %v", err)
	}

	first := decodeEvidence(t, s.must("", "evidence", "--stage", "verify", "--view-title", "Chat", "--image", profile+":Profile", "--image", chat, "--candidate", "abc123", "--branch", "feature", "--base", "development", "--step", "Open the chat", "--expected", "The filter is compact", "--viewport", "mobile", "--theme", "dark"))
	if first.Result != "updated" || first.CandidateID == "" || first.EventID == "" || len(first.ViewIDs) != 1 || len(first.ArtifactIDs) != 2 {
		t.Fatalf("first evidence: %+v", first)
	}
	work := s.session(open.WorkID)
	if len(work.Candidates) != 1 || work.Candidates[0].Commit != "abc123" || work.Candidates[0].Branch != "feature" || len(work.Artifacts) != 2 {
		t.Fatalf("candidates %+v artifacts %d", work.Candidates, len(work.Artifacts))
	}
	for _, a := range work.Artifacts {
		if a.CandidateID != first.CandidateID || a.Viewport != "mobile" || a.Theme != "dark" {
			t.Fatalf("artifact %+v", a)
		}
	}
	var event viewer.TimelineEvent
	for _, e := range work.Events {
		if e.EventID == first.EventID {
			event = e
		}
	}
	if event.StageEventID != workLifecycleStage(work, "verify").EventID {
		t.Fatalf("evidence attached to wrong stage: %+v", event)
	}
	if event.Kind != "validation" || len(event.Views) != 1 || len(event.Views[0].ImageRefs) != 2 || event.Views[0].ImageRefs[0].Caption != "Profile" || event.Views[0].ImageRefs[1].Caption != "chat" {
		t.Fatalf("event %+v", event)
	}

	// The same command again uploads and appends nothing.
	again := decodeEvidence(t, s.must("", "evidence", "--stage", "verify", "--view-title", "Chat", "--image", profile+":Profile", "--image", chat, "--candidate", "abc123", "--viewport", "mobile", "--theme", "dark"))
	if again.Result != "unchanged" || again.EventID != first.EventID || s.session(open.WorkID).Version != work.Version {
		t.Fatalf("repeat: %+v", again)
	}

	// The store preserves the first capture metadata for identical bytes.
	beforeMetadata := s.session(open.WorkID).Version
	if _, err := s.run("", "evidence", "--stage", "verify", "--view-title", "Chat", "--image", profile+":Profile", "--image", chat, "--candidate", "abc123", "--viewport", "desktop", "--theme", "light"); err == nil || !strings.Contains(err.Error(), "capture_metadata_conflict") {
		t.Fatalf("contradictory metadata: %v", err)
	}
	if s.session(open.WorkID).Version != beforeMetadata {
		t.Fatal("metadata conflict changed the stored work")
	}

	// A corrected capture of the Chat view, on a new candidate, supersedes it.
	second := decodeEvidence(t, s.must("", "evidence", "--stage", "verify", "--view-title", "Chat corrected", "--image", fixed, "--candidate", "def456", "--branch", "feature", "--base", "development", "--supersedes", first.ViewIDs[0], "--viewport", "mobile", "--theme", "dark"))
	if second.Result != "updated" || second.CandidateID == first.CandidateID || second.EventID == first.EventID {
		t.Fatalf("second evidence: %+v", second)
	}
	work = s.session(open.WorkID)
	var iteration viewer.TimelineEvent
	for _, e := range work.Events {
		if e.EventID == second.EventID {
			iteration = e
		}
	}
	v := iteration.Views[0]
	if iteration.Kind != "iteration" || iteration.RelatedEventID != first.EventID || v.Supersedes == nil || v.Supersedes.ViewID != first.ViewIDs[0] || v.Supersedes.EventID != first.EventID || len(v.ImageRefs) != 1 {
		t.Fatalf("iteration %+v", iteration)
	}
	if _, err := s.run("", "evidence", "--stage", "verify", "--view-title", "Chat", "--image", fixed, "--supersedes", "no-such-view"); err == nil || !strings.Contains(err.Error(), "supersedes_view_not_found") {
		t.Fatalf("unknown view: %v", err)
	}
}

func TestWorkEvidenceRejectsBadInputOffline(t *testing.T) {
	id := strings.Repeat("a", 64)
	base := []string{"evidence", "--work-id", id, "--host", "codex", "--native-session-id", "s1", "--stage", "verify"}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no image", append(base, "--view-title", "Chat")},
		{"no title", append(base, "--image", "a.png")},
		{"bad stage", []string{"evidence", "--work-id", id, "--host", "codex", "--native-session-id", "s1", "--stage", "deploy", "--view-title", "Chat", "--image", "a.png"}},
		{"bad viewport", append(base, "--view-title", "Chat", "--image", "a.png", "--viewport", "tablet")},
		{"bad theme", append(base, "--view-title", "Chat", "--image", "a.png", "--theme", "sepia")},
		{"bad supersedes", append(base, "--view-title", "Chat", "--image", "a.png", "--supersedes", "a b")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseViewWorkCommand(tc.args, strings.NewReader("")); err == nil {
				t.Fatal("accepted")
			}
		})
	}
	if _, err := parseViewWorkCommand(append(base, "--view-title", "Chat", "--image", "a.png", "--image", "b.png"), strings.NewReader("")); err != nil {
		t.Fatalf("repeated --image rejected: %v", err)
	}
}

func TestViewWorkContractDocumentsTheSemanticCommands(t *testing.T) {
	for _, want := range []string{"open --key KEY", "sync --stage STAGE", "evidence --stage STAGE", "--supersedes VIEW", "tasks_omitted", "Advanced commands"} {
		if !strings.Contains(viewWorkContract, want) {
			t.Errorf("contract lacks %q", want)
		}
	}
	if len(viewWorkContract) > 9000 {
		t.Errorf("contract is %d bytes: shorten the advanced part, not the new commands", len(viewWorkContract))
	}
}

// A re-entry declared in a state that does not end the stage, with --close,
// writes the new occurrence and then completes it as it closes the work.
func TestWorkSyncReentryClosedInTheSameDeclaration(t *testing.T) {
	s := newSyncCLI(t)
	open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "reentry-close", "--title", "Re-entry closed", "--summary", "Re-open, review and close"))
	s.must(`[{"key":"T1","title":"First","state":"completed"}]`, "sync", "--stage", "build", "--state", "completed", "--reason", "Done", "--tasks", "-")
	first := workLifecycleStage(s.session(open.WorkID), "build")
	if first == nil {
		t.Fatal("the first build occurrence is missing")
	}
	if _, err := s.run(`[{"key":"T1","state":"in_review"}]`, "sync", "--work-id", open.WorkID, "--stage", "build", "--state", "in_review", "--reason", "Re-open", "--previous-stage", first.EventID, "--close", "completed", "--tasks", "-"); err != nil {
		t.Fatalf("re-entry with --close: %v", err)
	}
	work := s.session(open.WorkID)
	stage := workLifecycleStage(work, "build")
	if work.State != viewer.TimelineClosed || stage == nil || stage.EventID == first.EventID || stage.RelatedEventID != first.EventID || stage.StageState != "completed" {
		t.Fatalf("work %s, latest build occurrence %+v, first %s", work.State, stage, first.EventID)
	}
	task := workLifecycleTask(work, "T1")
	if task == nil {
		t.Fatal("T1 missing")
	}
	if segment := workLifecycleSegment(task, "build"); segment == nil || segment.DisplayStageEventID != stage.EventID {
		t.Fatalf("T1 segment %+v, want it bound to %s", segment, stage.EventID)
	}
	// The re-entry's reason says why the stage reopened, not how the work ended:
	// the closure records the outcome.
	if closure := workClosure(work); closure == nil || closure.Summary != "Work completed" || closure.Closure == nil || closure.Closure.Result != "Work completed" {
		t.Fatalf("closure %+v", closure)
	}
}

func workClosure(w viewer.TimelineSession) *viewer.TimelineEvent {
	for n := range w.Events {
		if w.Events[n].Kind == "closure" {
			return &w.Events[n]
		}
	}
	return nil
}

// A re-entry whose process died after some of its writes, retried with the same
// declaration, goes on from the occurrence it started and closes the work. Each
// case stops at a point between two writes: the occurrence just started, the
// declaration applied but for the close, and the occurrence completed by the
// close.
func TestWorkSyncReentryRetryClosesTheWork(t *testing.T) {
	reopen := func(workID, first, state string, extra ...string) []string {
		return append([]string{"sync", "--work-id", workID, "--stage", "build", "--state", state, "--reason", "Re-open", "--previous-stage", first, "--tasks", "-"}, extra...)
	}
	for _, tc := range []struct {
		name    string
		state   string
		close   bool
		summary string
		partial func(s *syncCLI, workID, first string)
	}{
		{"after the occurrence started", "in_review", true, "", func(s *syncCLI, workID, first string) {
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Re-open", "--previous-stage", first)
		}},
		{"after the declaration but for the close", "in_review", true, "", func(s *syncCLI, workID, first string) {
			s.must(`[{"key":"T1","state":"in_review"}]`, reopen(workID, first, "in_review")...)
		}},
		{"after the close completed the occurrence", "in_review", true, "", func(s *syncCLI, workID, first string) {
			s.must(`[{"key":"T1","state":"in_review"}]`, reopen(workID, first, "in_review")...)
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "completed", "--reason", "Re-open")
		}},
		// A re-entry declared completed ends its own occurrence: a retry once it
		// ended goes on from it rather than starting a third one.
		{"declared completed, after the declaration but for the close", "completed", true, "", func(s *syncCLI, workID, first string) {
			s.must(`[{"key":"T1","state":"completed"}]`, reopen(workID, first, "completed")...)
		}},
		{"declared completed without a close, after the declaration", "completed", false, "", func(s *syncCLI, workID, first string) {
			s.must(`[{"key":"T1","state":"completed"}]`, reopen(workID, first, "completed")...)
		}},
		{"after the occurrence started with a summary", "in_review", true, "Reopened", func(s *syncCLI, workID, first string) {
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Re-open", "--previous-stage", first, "--summary", "Reopened")
		}},
		// A retry without --summary leaves a summary edited after the first run.
		{"after the occurrence started and its summary was edited", "in_review", true, "", func(s *syncCLI, workID, first string) {
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Re-open", "--previous-stage", first, "--summary", "Reopened")
			s.must("", "stage", "--work-id", workID, "--stage", "build", "--state", "in_progress", "--reason", "Edit", "--summary", "Edited")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSyncCLI(t)
			open := decodeSync(t, s.must("", "open", "--project", s.project, "--key", "reentry-retry", "--title", "Re-entry retried", "--summary", "Re-open, die, retry"))
			s.must(`[{"key":"T1","title":"First","state":"completed"}]`, "sync", "--stage", "build", "--state", "completed", "--reason", "Done", "--tasks", "-")
			first := workLifecycleStage(s.session(open.WorkID), "build").EventID
			tc.partial(s, open.WorkID, first)
			before := s.session(open.WorkID)
			tasks := `[{"key":"T1","state":"` + tc.state + `"}]`
			declaration := reopen(open.WorkID, first, tc.state)
			if tc.close {
				declaration = reopen(open.WorkID, first, tc.state, "--close", "completed")
			}
			if tc.summary != "" {
				declaration = append(declaration, "--summary", tc.summary)
			}
			out, err := s.run(tasks, declaration...)
			if err != nil {
				t.Fatalf("retry: %v", err)
			}
			r := decodeSync(t, out)
			if tc.close && r.State != "closed" || !tc.close && (r.Result != "unchanged" || r.SessionVersion != before.Version) {
				t.Fatalf("retry: %+v", r)
			}
			work := s.session(open.WorkID)
			stage := workLifecycleStage(work, "build")
			if (work.State == viewer.TimelineClosed) != tc.close || stageEvents(work, "build") != 2 || stage.RelatedEventID != first || stage.StageState != "completed" {
				t.Fatalf("work %s, %d build occurrences, latest %+v", work.State, stageEvents(work, "build"), stage)
			}
			if segment := workLifecycleSegment(workLifecycleTask(work, "T1"), "build"); segment.State != tc.state || segment.DisplayStageEventID != stage.EventID {
				t.Fatalf("T1 segment %+v, want it %s on %s", segment, tc.state, stage.EventID)
			}
			if kept := workLifecycleStage(before, "build").Summary; stage.Summary != kept {
				t.Fatalf("the retry changed the occurrence's summary %q to %q", kept, stage.Summary)
			}
			again := decodeSync(t, s.must(tasks, declaration...))
			if again.Result != "unchanged" || again.SessionVersion != work.Version {
				t.Fatalf("repeat: %+v", again)
			}
		})
	}
}
