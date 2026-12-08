package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"tricell-hive/tooling/viewer"
)

// `work sync` applies one stage declaration: the stage state, the tasks that
// are missing (bound to the stage), the task states and, with --close, the end
// of the work. It is built from the lifecycle operations, which keep their own
// journaled intents, so every step stays resumable and the low-level commands
// do not change.

// viewWorkSyncTaskReceipt is the identity and state of one declared task in the
// declared stage, read back from the viewer.
type viewWorkSyncTaskReceipt struct {
	Key       string `json:"key"`
	TaskID    string `json:"task_id"`
	SegmentID string `json:"segment_id"`
	State     string `json:"state"`
}

type viewWorkSyncResult struct {
	WorkID         string                    `json:"work_id"`
	Result         string                    `json:"result"`
	SessionVersion int64                     `json:"session_version"`
	StageID        string                    `json:"stage_id,omitempty"`
	State          string                    `json:"state,omitempty"`
	Tasks          []viewWorkSyncTaskReceipt `json:"tasks,omitempty"`
	TasksOmitted   int                       `json:"tasks_omitted,omitempty"`
	Queue          *viewWorkQueueReport      `json:"queue,omitempty"`
}

var viewWorkSyncTaskStates = map[string]bool{"": true, "not_started": true, "in_progress": true, "in_review": true, "blocked": true, "completed": true}

// validateViewWorkSyncTasks checks a declared task list with the validators the
// viewer applies to a task creation and a task transition, so a rejected input
// names its field and rule, never a value. A task without a title names a task
// already registered by its key and state; whether it exists is known only
// against the work, where sync rejects one it would have to create.
func validateViewWorkSyncTasks(tasks []viewWorkSyncTask) error {
	if len(tasks) == 0 || len(tasks) > viewer.TimelineMaxTasks {
		return faultf("tasks", "invalid task count")
	}
	seen := map[string]bool{}
	for i, t := range tasks {
		path := fmt.Sprintf("tasks[%d]", i)
		if seen[t.Key] {
			return faultf(path+".key", "duplicate task key")
		}
		seen[t.Key] = true
		title, summary := t.Title, syncTaskSummary(t)
		if title == "" { // a registered task named by key: check the other fields
			title, summary = "Registered task", "Registered task"
		}
		r := viewer.TimelineTaskCreateRequest{TimelineNativeOperation: workValidationOperation("Declare tasks"), PlanOrder: int64(i + 1), TaskKey: t.Key, Title: title, Summary: summary, Segments: []viewer.TimelineTaskSegmentInput{{PlannedStage: "build", Order: int64(i + 1)}}}
		if err := viewer.ValidateTimelineV3Operation(&r); err != nil {
			return viewerFault(err, path, map[string]string{"task_key": "key", "plan_order": "order"})
		}
		if !viewWorkSyncTaskStates[t.State] {
			return faultf(path+".state", "unsupported state")
		}
		if t.State != "" && t.State != "not_started" {
			tr := viewer.TimelineTaskTransitionRequest{TimelineNativeOperation: workValidationOperation("Declare tasks"), ExpectedTaskVersion: 1, SegmentID: "validate", State: t.State, Block: t.Block, Resolution: t.Resolution}
			if err := viewer.ValidateTimelineV3Operation(&tr); err != nil {
				return viewerFault(err, path, map[string]string{"segment_id": "state"})
			}
		} else if t.Block != nil || t.Resolution != "" {
			return faultf(path+".state", "block and resolution need a state")
		}
	}
	return nil
}

// syncTaskSummary: a declared task needs no separate summary; its title says it.
func syncTaskSummary(t viewWorkSyncTask) string {
	if t.Summary != "" {
		return t.Summary
	}
	return t.Title
}

// syncStatePath returns the task states to pass through, in order, to go from
// one state to another along the viewer's allowed transitions.
func syncStatePath(from, to string) []string {
	allowed := map[string][]string{"not_started": {"in_progress", "blocked"}, "in_progress": {"in_review", "blocked", "completed"}, "in_review": {"in_progress", "blocked", "completed"}, "blocked": {"in_progress"}, "completed": {"in_progress"}}
	if from == to {
		return nil
	}
	previous := map[string]string{from: ""}
	queue := []string{from}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		for _, next := range allowed[at] {
			if _, ok := previous[next]; ok {
				continue
			}
			previous[next] = at
			if next == to {
				var path []string
				for n := to; n != from; n = previous[n] {
					path = append([]string{n}, path...)
				}
				return path
			}
			queue = append(queue, next)
		}
	}
	return []string{to} // the viewer states why this transition is not allowed
}

// workHasPlan: the work has a change folder bound in this state directory or has
// published a plan, so its tasks are registered against a confirmed plan
// revision.
func (e *viewWorkEngine) workHasPlan(s viewer.TimelineSession) bool {
	for _, b := range e.journal.Bindings {
		if b.WorkID == s.ViewerSessionID && b.Change != "" {
			return true
		}
	}
	for _, event := range s.Events {
		if event.Kind == "stage" && event.Stage == "plan" && !event.Withdrawn && len(event.DocumentSnapshots) > 0 {
			return true
		}
	}
	return false
}

func (e *viewWorkEngine) syncMissingTasks(s viewer.TimelineSession, c viewWorkCommand) []viewWorkTaskInput {
	var planOrder, segmentOrder int64
	for _, t := range s.Tasks {
		if strings.HasPrefix(t.TaskKey, viewer.TimelineHostTaskKeyPrefix) {
			continue // mirrored from the host: ordered apart, from 1,000,000
		}
		planOrder = max(planOrder, t.PlanOrder)
		for _, seg := range t.Segments {
			if string(seg.PlannedStage) == c.Stage {
				segmentOrder = max(segmentOrder, seg.Order)
			}
		}
	}
	var missing []viewWorkTaskInput
	for _, t := range c.SyncTasks {
		if workLifecycleTask(s, t.Key) != nil {
			continue
		}
		planOrder++
		segmentOrder++
		missing = append(missing, viewWorkTaskInput{Key: t.Key, Title: t.Title, Summary: syncTaskSummary(t), Order: planOrder, Segments: []viewWorkSegmentInput{{Stage: viewer.TimelineStage(c.Stage), Order: segmentOrder}}})
	}
	return missing
}

func (e *viewWorkEngine) sync(c viewWorkCommand) (viewWorkSyncResult, error) {
	s, err := e.session(c.WorkID)
	if err != nil {
		return viewWorkSyncResult{}, err
	}
	if s.State == viewer.TimelineClosed && c.CloseOutcome != "" {
		// The declaration already ended the work: repeating it changes nothing.
		return e.syncReceipt(c, s, false)
	}
	// The conditions every lifecycle operation checks come first, so a closed
	// work or a pending intent is reported as such and not as a missing title.
	actor, err := e.lifecycleGate(s, c)
	if err != nil {
		return viewWorkSyncResult{}, err
	}
	// A declared task sync cannot use (one without a title that sync would
	// create, a withdrawn one, one with no segment in the stage) rejects the
	// declaration before any write. Each depends on the work when the
	// declaration is sent, so each is a state rejection, which a queued
	// declaration reports and leaves the queue with.
	for i, t := range c.SyncTasks {
		task := workLifecycleTask(s, t.Key)
		switch {
		case task == nil && t.Title == "":
			return viewWorkSyncResult{}, viewWorkTaskTitleRequired(fmt.Sprintf("tasks[%d].title", i))
		case task == nil:
		case task.Withdrawn:
			return viewWorkSyncResult{}, workStateError("task_not_found")
		case workLifecycleSegment(task, c.Stage) == nil:
			return viewWorkSyncResult{}, workStateError("task_segment_not_found")
		}
	}
	// Every later step runs first on a copy of the work in memory, with the
	// checks of the real step, so a declaration that one of them rejects writes
	// nothing and gets that step's code.
	simulation := newViewWorkSimulation(e, s, actor)
	if _, err = e.syncSteps(c, simulation.runner()); err != nil {
		return viewWorkSyncResult{}, err
	}
	changed, err := e.syncSteps(c, viewWorkSyncRunner{
		read:      func() (viewer.TimelineSession, error) { return e.session(c.WorkID) },
		lifecycle: e.lifecycle,
		closeWork: e.closeWork,
	})
	if err != nil {
		return viewWorkSyncResult{}, err
	}
	if s, err = e.session(c.WorkID); err != nil {
		return viewWorkSyncResult{}, err
	}
	return e.syncReceipt(c, s, changed)
}

// viewWorkSyncRunner is where sync's steps run: on the viewer, or on the
// simulated copy that checks them before any write.
type viewWorkSyncRunner struct {
	simulated bool
	read      func() (viewer.TimelineSession, error)
	lifecycle func(viewWorkCommand) (viewWorkResult, error)
	closeWork func(viewWorkCommand) (viewWorkResult, error)
}

// syncSteps applies one declaration as lifecycle operations, in order, and
// reports whether any of them changed the work.
func (e *viewWorkEngine) syncSteps(c viewWorkCommand, run viewWorkSyncRunner) (bool, error) {
	changed := false
	apply := func(r viewWorkResult, err error) error {
		if err == nil && r.Result != "unchanged" {
			changed = true
		}
		return err
	}
	s, err := run.read()
	if err != nil {
		return false, err
	}
	reentry := c.PreviousStage != ""
	latest := workLifecycleStage(s, c.Stage)
	terminal := latest != nil && (latest.StageState == "completed" || latest.StageState == "failed")
	// A re-entry whose occurrence an earlier run of this declaration already
	// started, before its process died, goes on from that occurrence while it is
	// in a state that run leaves: just started, in the declared state, or
	// completed by the close. In that last case the stage step is skipped. The
	// occurrence must also keep the declared summary, as stage requires: an
	// active one whose summary differs is rejected by the stage step, which would
	// otherwise write it over a later edit. For an ended one the lead gets that
	// rejection here, before any step, where the ending stage step would answer
	// stage_start_required; any other session goes on as before, so its own
	// rejection, such as lead_required, comes first.
	skipStage := false
	if workReentryFollower(latest, c.PreviousStage) {
		closedByThis := latest.StageState == "completed" && c.CloseOutcome != "" && c.State != "completed" && c.State != "failed"
		keepsSummary := c.Summary == "" || c.Summary == latest.Summary
		leftByThisRun := latest.StageState == "in_progress" || string(latest.StageState) == c.State
		switch {
		case closedByThis:
			c.PreviousStage, skipStage = "", true
		case leftByThisRun && (keepsSummary || terminal && !e.updatesStage(s, c)):
			c.PreviousStage = ""
		case leftByThisRun && terminal:
			return false, workStateError("previous_stage_only_for_reentry")
		}
	}
	stage := c
	stage.Action = "stage"
	// A stage starts in progress. Declaring it in another state starts it first,
	// when this declaration is the one that starts an occurrence.
	if c.State != "in_progress" && (latest == nil && c.PreviousStage == "" || terminal && c.PreviousStage != "") {
		start := stage
		start.State = "in_progress"
		if err = apply(run.lifecycle(start)); err != nil {
			return false, err
		}
		stage.PreviousStage = ""
	}
	// Ending the stage waits for the task states: a task moves only in an
	// active stage.
	ending := c.State == "completed" || c.State == "failed"
	if !ending && !skipStage {
		if err = apply(run.lifecycle(stage)); err != nil {
			return false, err
		}
	}
	// A task registered while its stage's latest occurrence is finished would
	// stay unbound from it, so the read-back could never confirm it.
	registeredInFinishedStage := false
	if len(c.SyncTasks) > 0 {
		if s, err = run.read(); err != nil {
			return false, err
		}
		if missing := e.syncMissingTasks(s, c); len(missing) > 0 {
			latest := workLifecycleStage(s, c.Stage)
			registeredInFinishedStage = latest != nil && (latest.StageState == "completed" || latest.StageState == "failed")
			// The simulation reports this after every other step's check; in the
			// real run, a stage that ended after the simulation stops here, before
			// the registration.
			if registeredInFinishedStage && !run.simulated {
				return false, workStateError("active_stage_required")
			}
			register := c
			register.Action, register.Tasks = "tasks register", missing
			if err = apply(run.lifecycle(register)); err != nil {
				return false, err
			}
		}
	}
	for _, t := range c.SyncTasks {
		if t.State == "" || t.State == "not_started" {
			continue
		}
		if s, err = run.read(); err != nil {
			return false, err
		}
		task := workLifecycleTask(s, t.Key)
		if task == nil || task.Withdrawn {
			return false, workStateError("task_not_found")
		}
		segment := workLifecycleSegment(task, c.Stage)
		if segment == nil {
			return false, workStateError("task_segment_not_found")
		}
		from := segment.State
		for _, next := range syncStatePath(from, t.State) {
			update := c
			update.Action, update.Key, update.State = "task update", t.Key, next
			update.Block, update.Resolution = nil, ""
			if next == "blocked" {
				update.Block = t.Block
			}
			if from == "blocked" {
				update.Resolution = t.Resolution
			}
			if err = apply(run.lifecycle(update)); err != nil {
				return false, err
			}
			from = next
		}
	}
	if ending {
		if err = apply(run.lifecycle(stage)); err != nil {
			return false, err
		}
	}
	if c.CloseOutcome != "" {
		closing := c
		closing.Action, closing.Outcome, closing.PreviousStage = "close", c.CloseOutcome, ""
		if reentry {
			closing.ClosureResult = "Work " + c.CloseOutcome
		}
		if err = apply(run.closeWork(closing)); err != nil {
			return false, err
		}
	}
	if registeredInFinishedStage {
		return false, workStateError("active_stage_required")
	}
	return changed, nil
}

// updatesStage reports whether the session that sends c may update the work's
// stage, by the authority check the stage step runs.
func (e *viewWorkEngine) updatesStage(s viewer.TimelineSession, c viewWorkCommand) bool {
	actor, err := e.actor(s, c)
	return err == nil && viewer.ValidateTimelineAuthority(s, "stage_update", actor, "") == nil
}

// syncReceipt reads the declaration back from the viewer: the stage, and every
// declared task bound to that stage in the declared state. A mismatch is an
// error, never a success.
func (e *viewWorkEngine) syncReceipt(c viewWorkCommand, s viewer.TimelineSession, changed bool) (viewWorkSyncResult, error) {
	result := viewWorkSyncResult{WorkID: s.ViewerSessionID, Result: "unchanged", SessionVersion: s.Version}
	if changed {
		result.Result = "updated"
	}
	stage := workLifecycleStage(s, c.Stage)
	if stage == nil {
		return result, workStateError("readback_mismatch")
	}
	result.StageID = stage.EventID
	if s.State == viewer.TimelineClosed {
		result.State = "closed"
	}
	for _, t := range c.SyncTasks {
		task := workLifecycleTask(s, t.Key)
		if task == nil || task.Withdrawn {
			return result, &viewWorkError{Code: "readback_mismatch", Field: "task " + t.Key}
		}
		segment := workLifecycleSegment(task, c.Stage)
		if segment == nil || segment.DisplayStageEventID != stage.EventID || t.State != "" && segment.State != t.State {
			return result, &viewWorkError{Code: "readback_mismatch", Field: "task " + t.Key}
		}
		result.Tasks = append(result.Tasks, viewWorkSyncTaskReceipt{Key: t.Key, TaskID: task.TaskID, SegmentID: segment.SegmentID, State: segment.State})
	}
	// The receipt fits the bounded mutation output: past it, the last tasks are
	// counted, and `work show` lists them all.
	for len(result.Tasks) > 0 && !fitsViewWorkOutput(result) {
		result.Tasks = result.Tasks[:len(result.Tasks)-1]
		result.TasksOmitted++
	}
	return result, nil
}

func fitsViewWorkOutput(value any) bool {
	var out countingWriter
	return writeViewWorkBoundedJSON(&out, value) == nil
}

type countingWriter struct{ n int }

func (w *countingWriter) Write(p []byte) (int, error) { w.n += len(p); return len(p), nil }

// closeWork completes the active stage, closes the work and reads it back.
func (e *viewWorkEngine) closeWork(c viewWorkCommand) (viewWorkResult, error) {
	s, err := e.session(c.WorkID)
	if err != nil {
		return viewWorkResult{}, err
	}
	r, err := closeSteps(c, s, e.lifecycle)
	if err != nil {
		return viewWorkResult{}, err
	}
	if s, err = e.session(c.WorkID); err != nil {
		return viewWorkResult{}, err
	}
	if s.State != viewer.TimelineClosed {
		return viewWorkResult{}, &viewWorkError{Code: "readback_mismatch", Field: "state"}
	}
	r.State = "closed"
	r.SessionVersion = s.Version
	return r, nil
}

func closeSteps(c viewWorkCommand, s viewer.TimelineSession, lifecycle func(viewWorkCommand) (viewWorkResult, error)) (viewWorkResult, error) {
	changed := false
	if s.CurrentStageEventID != nil {
		for _, event := range s.Events {
			if event.EventID != *s.CurrentStageEventID || event.StageState == "completed" || event.StageState == "failed" {
				continue
			}
			stage := c
			stage.Action, stage.Stage, stage.State = "stage", string(event.Stage), "completed"
			if _, err := lifecycle(stage); err != nil {
				return viewWorkResult{}, err
			}
			changed = true
		}
	}
	r, err := lifecycle(c)
	if err != nil {
		return viewWorkResult{}, err
	}
	if changed && r.Result == "unchanged" {
		r.Result = "updated"
	}
	return r, nil
}

// viewWorkSimulation is a copy of one work in memory on which sync runs its
// steps before writing: each step is planned and checked as lifecycle plans
// and checks it, then its writes are applied to the copy as the viewer applies
// them, as far as the checks of later steps read them. It reads only the
// engine's journal in memory and calls no viewer.
type viewWorkSimulation struct {
	e     *viewWorkEngine
	s     viewer.TimelineSession
	actor viewer.TimelineActor
}

func newViewWorkSimulation(e *viewWorkEngine, s viewer.TimelineSession, actor viewer.TimelineActor) *viewWorkSimulation {
	s.Events = append([]viewer.TimelineEvent(nil), s.Events...)
	s.Tasks = append([]viewer.TimelineTask(nil), s.Tasks...)
	for n := range s.Tasks {
		s.Tasks[n].Segments = append([]viewer.TimelineTaskSegment(nil), s.Tasks[n].Segments...)
	}
	if s.CurrentStageEventID != nil {
		current := *s.CurrentStageEventID
		s.CurrentStageEventID = &current
	}
	return &viewWorkSimulation{e: e, s: s, actor: actor}
}

func (m *viewWorkSimulation) runner() viewWorkSyncRunner {
	return viewWorkSyncRunner{
		simulated: true,
		read:      func() (viewer.TimelineSession, error) { return m.s, nil },
		lifecycle: m.lifecycle,
		closeWork: func(c viewWorkCommand) (viewWorkResult, error) { return closeSteps(c, m.s, m.lifecycle) },
	}
}

// lifecycle runs one lifecycle operation on the copy, step by step in the
// order resumeLifecycle writes them.
func (m *viewWorkSimulation) lifecycle(c viewWorkCommand) (viewWorkResult, error) {
	if err := m.e.lifecycleOpen(m.s, c); err != nil {
		return viewWorkResult{}, err
	}
	p, err := m.e.planLifecycle(m.s, m.actor, c)
	if err != nil {
		return viewWorkResult{}, err
	}
	if p.method == "" {
		return viewWorkResult{WorkID: c.WorkID, Result: "unchanged", SessionVersion: m.s.Version}, nil
	}
	c, bindings := p.command, p.bindings
	method, path, body, first := p.method, p.path, p.body, true
	for method != "" {
		eventID, err := m.apply(method, path, body)
		if err != nil {
			return viewWorkResult{}, err
		}
		if first && p.primaryStage {
			for n := range bindings {
				if bindings[n].EventID == "" {
					bindings[n].EventID = eventID
				}
			}
		}
		first = false
		switch {
		case c.Action == "close", c.Action == "task update" && strings.HasSuffix(path, "/transitions"):
			method = ""
		case c.Action == "stage":
			method, path, body, err = m.e.nextLifecycleBinding(m.s, m.actor, c.Reason, bindings, 0)
		default:
			if method, path, body, _, err = m.e.nextLifecycleStep(m.s, m.actor, c); err == nil && method == "" && c.Action == "tasks register" {
				method, path, body, err = m.e.nextLifecycleBinding(m.s, m.actor, c.Reason, bindings, 0)
			}
		}
		if err != nil {
			return viewWorkResult{}, err
		}
	}
	return viewWorkResult{WorkID: c.WorkID, Result: "updated", SessionVersion: m.s.Version}, nil
}

// apply makes one write on the copy and returns the event it creates, if any.
func (m *viewWorkSimulation) apply(method, path string, body []byte) (string, error) {
	s := &m.s
	// sync writes no other step; one it does not know is reported, never guessed.
	unsupported := workStateError("unknown_lifecycle_action")
	parts := strings.Split(strings.TrimPrefix(path, "/api/timeline/sessions/"+s.ViewerSessionID+"/"), "/")
	created := ""
	switch {
	case method == "POST" && len(parts) == 1 && parts[0] == "events":
		var r viewer.TimelineAppendEventRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return "", err
		}
		created = workID("event-")
		switch r.Kind {
		case "stage":
			m.suspendOther("")
			s.Events = append(s.Events, viewer.TimelineEvent{EventID: created, Kind: "stage", Stage: r.Stage, StageState: r.StageState, Version: 1, Summary: r.Summary, RelatedEventID: r.RelatedEventID, Actor: r.Actor})
			s.CurrentStageEventID = &created
			s.State = viewer.TimelineActive
		case "closure":
			s.Events = append(s.Events, viewer.TimelineEvent{EventID: created, Kind: "closure", Version: 1, Actor: r.Actor})
			s.State = viewer.TimelineClosed
		default:
			return "", unsupported
		}
	case method == "PATCH" && len(parts) == 2 && parts[0] == "events":
		var r viewer.TimelineEventPatchRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return "", err
		}
		if r.StageState != nil && slices.Contains([]viewer.TimelineStageState{"in_progress", "in_review", "awaiting_validation"}, *r.StageState) {
			m.suspendOther(parts[1])
		}
		for n := range s.Events {
			if s.Events[n].EventID != parts[1] {
				continue
			}
			if r.Summary != nil {
				s.Events[n].Summary = *r.Summary
			}
			if r.StageState != nil {
				m.setStage(n, *r.StageState)
			}
		}
	case method == "POST" && len(parts) == 1 && parts[0] == "tasks":
		var r viewer.TimelineTaskCreateRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return "", err
		}
		task := viewer.TimelineTask{TaskID: workID("task-"), TaskKey: r.TaskKey, Title: r.Title, Summary: r.Summary, PlanOrder: r.PlanOrder, PlanRevisionID: r.PlanRevisionID, TaskVersion: 1}
		for _, seg := range r.Segments {
			task.Segments = append(task.Segments, viewer.TimelineTaskSegment{SegmentID: workID("segment-"), PlannedStage: seg.PlannedStage, Order: seg.Order, AssignedProducerID: seg.AssignedProducerID, State: "not_started"})
		}
		s.Tasks = append(s.Tasks, task)
	case method == "PATCH" && len(parts) == 2 && parts[0] == "tasks":
		var r viewer.TimelineTaskPatchRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return "", err
		}
		if r.DisplayStageEventID == "" {
			return "", unsupported
		}
		m.segment(parts[1], r.SegmentID, func(seg *viewer.TimelineTaskSegment) { seg.DisplayStageEventID = r.DisplayStageEventID })
	case method == "POST" && len(parts) == 3 && parts[0] == "tasks" && parts[2] == "transitions":
		var r viewer.TimelineTaskTransitionRequest
		if err := json.Unmarshal(body, &r); err != nil {
			return "", err
		}
		m.segment(parts[1], r.SegmentID, func(seg *viewer.TimelineTaskSegment) { seg.State = r.State })
	default:
		return "", unsupported
	}
	s.Version++
	return created, nil
}

func (m *viewWorkSimulation) segment(taskID, segmentID string, change func(*viewer.TimelineTaskSegment)) {
	for n := range m.s.Tasks {
		if m.s.Tasks[n].TaskID != taskID {
			continue
		}
		for k := range m.s.Tasks[n].Segments {
			if m.s.Tasks[n].Segments[k].SegmentID == segmentID {
				change(&m.s.Tasks[n].Segments[k])
			}
		}
		m.s.Tasks[n].TaskVersion++
	}
}

// setStage moves a stage event to a state and the work's current stage with
// it, as the viewer does.
func (m *viewWorkSimulation) setStage(n int, state viewer.TimelineStageState) {
	event := &m.s.Events[n]
	if event.StageState == state {
		return
	}
	event.StageState = state
	event.Version++
	switch state {
	case "in_progress", "in_review", "awaiting_validation":
		id := event.EventID
		m.s.CurrentStageEventID = &id
		m.s.State = viewer.TimelineActive
		if state != "in_progress" {
			m.s.State = viewer.TimelineState(state)
		}
	default:
		if m.s.CurrentStageEventID != nil && *m.s.CurrentStageEventID == event.EventID {
			m.s.CurrentStageEventID = nil
		}
		m.s.State = viewer.TimelinePaused
		if state == "completed" {
			m.s.State = viewer.TimelineActive
		}
	}
}

// suspendOther pauses the current stage when another one becomes current, as
// the viewer does.
func (m *viewWorkSimulation) suspendOther(except string) {
	if m.s.CurrentStageEventID == nil || *m.s.CurrentStageEventID == except {
		return
	}
	for n := range m.s.Events {
		if m.s.Events[n].EventID == *m.s.CurrentStageEventID {
			m.setStage(n, "paused")
			return
		}
	}
}
