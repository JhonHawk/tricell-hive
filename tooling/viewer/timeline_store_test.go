package viewer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func newTimelineFixture(t *testing.T) (*Store, TimelineCreateSessionRequest) {
	t.Helper()
	state := t.TempDir()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := RegisterRepository(state, repo); err != nil {
		t.Fatal(err)
	}
	s, err := Open(Options{StateDir: state})
	if err != nil {
		t.Fatal(err)
	}
	return s, TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "create", Source: TimelineSource{ProjectRoot: repo, Host: "codex", NativeSessionID: "native-1"}, Title: "A bounded session", Summary: "Test publication", Tickets: []TimelineTicketInput{}, WorkKey: timelineString("work-1")}
}
func createTimeline(t *testing.T, s *Store, r TimelineCreateSessionRequest) TimelineSession {
	t.Helper()
	v, err := s.TimelineCreate(r)
	if err != nil {
		t.Fatal(err)
	}
	return v.Session
}
func timelineString(v string) *string                        { return &v }
func timelineInt(v int64) *int64                             { return &v }
func timelineState(v TimelineStageState) *TimelineStageState { return &v }
func requireTimelineCode(t *testing.T, err error, code string) {
	t.Helper()
	var e *TimelineError
	var c *TimelineContractError
	if errors.As(err, &e) && e.Code == code {
		return
	}
	if errors.As(err, &c) && c.Code == code {
		return
	}
	t.Fatalf("wanted %s, got %v", code, err)
}
func TestTimelineRuntimeIdentityConcurrentRestartAndBindings(t *testing.T) {
	s, request := newTimelineFixture(t)
	s.remote = func(string) (string, error) { return "git@github.example:team/repository.git", nil }
	var wg sync.WaitGroup
	ids := make(chan string, 12)
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := s.TimelineCreate(request)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- r.Session.ViewerSessionID
		}()
	}
	wg.Wait()
	close(ids)
	id := ""
	for value := range ids {
		if id != "" && id != value {
			t.Fatal("duplicate tuple")
		}
		id = value
	}
	if len(s.timeline) != 1 {
		t.Fatal("duplicate records")
	}
	state := filepath.Dir(s.Dir())
	restarted, err := Open(Options{StateDir: state, GitRemote: func(string) (string, error) { return "", errors.New("temporarily unavailable") }})
	if err != nil {
		t.Fatal(err)
	}
	request.OperationID = "resume"
	response, err := restarted.TimelineCreate(request)
	if err != nil || response.Session.ViewerSessionID != id || *response.Created {
		t.Fatalf("resume %v %v", response, err)
	}
	restarted.remote = func(string) (string, error) { return "https://github.example/team/changed.git", nil }
	request.OperationID = "changed"
	_, err = restarted.TimelineCreate(request)
	requireTimelineCode(t, err, "project_identity_changed")
	alias := filepath.Join(t.TempDir(), "worktree")
	if err = os.MkdirAll(filepath.Join(alias, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err = RegisterRepository(state, alias); err != nil {
		t.Fatal(err)
	}
	restarted.remote = func(string) (string, error) { return "https://github.example/team/repository", nil }
	request.Source.ProjectRoot = alias
	request.OperationID = "alias"
	response, err = restarted.TimelineCreate(request)
	if err != nil || response.Session.ViewerSessionID != id {
		t.Fatalf("equivalent worktree split %v", err)
	}
	restarted.remote = func(string) (string, error) { return "", errors.New("offline") }
	request.OperationID = "alias-offline"
	if _, err = restarted.TimelineCreate(request); err != nil {
		t.Fatal(err)
	}
}
func TestTimelineRuntimeStageDocumentEvidenceAndReplay(t *testing.T) {
	s, request := newTimelineFixture(t)
	v := createTimeline(t, s, request)
	id := v.ViewerSessionID
	actor := timelineTestActor(s, id)
	stage, err := s.TimelineAppend(id, TimelineAppendEventRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "plan", Kind: "stage", Title: "Plan", Summary: "Prepare", TicketIDs: []string{}, Stage: "plan", StageState: "in_progress", ExpectedSessionVersion: timelineInt(v.Version)})
	if err != nil {
		t.Fatal(err)
	}
	metadata := TimelineDocumentMetadata{Actor: timelineTestActor(s, id), SchemaVersion: 3, OperationID: "doc", MediaType: "text/markdown"}
	content := []byte("\xef\xbb\xbf# Plan\n")
	doc, err := s.TimelineAddDocument(id, metadata, content)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.TimelineAddDocument(id, metadata, content)
	if err != nil || again.DocumentID != doc.DocumentID || again.SessionVersion != doc.SessionVersion {
		t.Fatal("replay changed receipt", err)
	}
	_, err = s.TimelineAddDocument(id, metadata, []byte("changed"))
	requireTimelineCode(t, err, "operation_conflict")
	snapshot, err := s.TimelineSnapshot(id, stage.EventID, TimelineDocumentSnapshotRequest{Actor: actor, DocumentKey: "plan", ExpectedSessionVersion: doc.SessionVersion, SchemaVersion: 3, OperationID: "snapshot", ExpectedVersion: 1, Status: "complete", Tabs: []TimelineDocumentTab{{Label: "Plan", DocumentID: doc.DocumentID}}})
	if err != nil {
		t.Fatal(err)
	}
	read, err := s.TimelineDocument(id, doc.DocumentID)
	if err != nil || read.Content != string(content) {
		t.Fatal("immutable document changed", err)
	}
	current, _ := s.TimelineGet(id)
	wait := TimelineAwaitingValidation
	result, err := s.TimelinePatch(id, TimelineSessionPatchRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "wait", ExpectedVersion: current.Version, State: &wait})
	if err != nil {
		t.Fatal(err)
	}
	if result.CurrentStageEventID == nil {
		t.Fatal("validation lost foreground")
	}
	// The browser decodes every index entry the server emits; a session
	// awaiting validation must not make the client reject the index.
	for _, entry := range s.TimelineIndex() {
		raw, _ := json.Marshal(entry)
		if _, err := DecodeTimelineIndexEntry(raw); err != nil {
			t.Fatal("emitted index entry rejected", entry.State, err)
		}
	}
	current, _ = s.TimelineGet(id)
	if current.Events[0].StageState != "awaiting_validation" {
		t.Fatal("stage not awaiting validation atomically")
	}
	resumed, err := s.TimelinePatchEvent(id, stage.EventID, TimelineEventPatchRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "resume-stage", ExpectedVersion: current.Events[0].Version, ExpectedSessionVersion: timelineInt(current.Version), StageState: timelineState("in_progress")})
	if err != nil || resumed.CurrentStageEventID == nil {
		t.Fatal("resume", err)
	}
	current, _ = s.TimelineGet(id)
	_, err = s.TimelinePatchEvent(id, stage.EventID, TimelineEventPatchRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "stale", ExpectedVersion: 1, Title: timelineString("stale")})
	requireTimelineCode(t, err, "version_conflict")
	done, err := s.TimelinePatchEvent(id, stage.EventID, TimelineEventPatchRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "done", ExpectedVersion: current.Events[0].Version, ExpectedSessionVersion: timelineInt(current.Version), StageState: timelineState("completed")})
	if err != nil {
		t.Fatal(err)
	}
	current, _ = s.TimelineGet(id)
	if current.Events[0].Sequence != stage.Sequence || current.Events[0].DocumentSnapshots[0].DocumentRevisionID != snapshot.DocumentRevisionID {
		t.Fatal("status changed evidence/order")
	}
	_, err = s.TimelinePatchEvent(id, stage.EventID, TimelineEventPatchRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "terminal", ExpectedVersion: done.EventVersion, ExpectedSessionVersion: timelineInt(done.SessionVersion), StageState: timelineState("in_progress")})
	requireTimelineCode(t, err, "stage_terminal")
	restarted, err := Open(Options{StateDir: filepath.Dir(s.Dir())})
	if err != nil {
		t.Fatal(err)
	}
	read, err = restarted.TimelineDocument(id, doc.DocumentID)
	if err != nil || read.Content != string(content) {
		t.Fatal("restart lost immutable data", err)
	}
	replay, err := restarted.TimelineSnapshot(id, stage.EventID, TimelineDocumentSnapshotRequest{Actor: actor, DocumentKey: "plan", ExpectedSessionVersion: doc.SessionVersion, SchemaVersion: 3, OperationID: "snapshot", ExpectedVersion: 1, Status: "complete", Tabs: []TimelineDocumentTab{{Label: "Plan", DocumentID: doc.DocumentID}}})
	if err != nil || replay.DocumentRevisionID != snapshot.DocumentRevisionID {
		t.Fatal("snapshot replay before stale validation", err)
	}
}
func TestTimelineRuntimeDurableWriteFailureRecovery(t *testing.T) {
	for _, phase := range []string{"before_file_sync", "after_file_sync", "before_rename", "after_rename", "before_directory_sync", "after_directory_sync"} {
		t.Run(phase, func(t *testing.T) {
			s, request := newTimelineFixture(t)
			v := createTimeline(t, s, request)
			id := v.ViewerSessionID
			renamed := false
			s.timelineFault = func(at, path string) error {
				if at == "after_rename" && strings.HasSuffix(path, id+".json") {
					renamed = true
				}
				if at == phase && (strings.HasSuffix(path, id+".json") || renamed) {
					return errors.New("injected")
				}
				return nil
			}
			patch := TimelineSessionPatchRequest{SchemaVersion: 3, OperationID: "patch", Actor: TimelineActor{Kind: "local_viewer"}, ExpectedVersion: 1, Title: timelineString("Changed")}
			_, err := s.TimelinePatch(id, patch)
			if err == nil {
				t.Fatal("failed durable write reported success")
			}
			s.timelineFault = nil
			current, err := s.TimelineGet(id)
			if err != nil {
				t.Fatal(err)
			}
			if renamed {
				if current.Title != "Changed" {
					t.Fatal("post-rename outcome not reconciled")
				}
			} else if current.Title != v.Title {
				t.Fatal("pre-rename failure mutated record")
			}
			result, err := s.TimelinePatch(id, patch)
			if err != nil || result.SessionVersion != 2 {
				t.Fatalf("retry: %v %v", result, err)
			}
		})
	}
}
func TestTimelineRuntimeImageAndDeleteTombstone(t *testing.T) {
	s, request := newTimelineFixture(t)
	v := createTimeline(t, s, request)
	id := v.ViewerSessionID
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	meta := TimelineArtifactMetadata{Actor: timelineTestActor(s, id), SchemaVersion: 3, OperationID: "image", CapturedAt: "2026-01-01T00:00:00Z", CandidateID: domainCandidate(t, s, id, "abc"), Viewport: "desktop", Theme: "dark", MediaType: "image/png"}
	imageResult, err := s.TimelineAddArtifact(id, meta, data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	originalCandidate := meta.CandidateID
	meta.CandidateID = domainCandidate(t, s, id, "later-head")
	meta.OperationID = "reuse"
	reused, err := s.TimelineAddArtifact(id, meta, data.Bytes())
	if err != nil || *reused.Created || reused.ArtifactID != imageResult.ArtifactID {
		t.Fatal("content not deduplicated", err)
	}
	raw, _, err := s.TimelineArtifact(id, "artifacts/"+imageResult.ArtifactID+".png")
	if err != nil || !bytes.Equal(raw, data.Bytes()) {
		t.Fatal(err)
	}
	current, _ := s.TimelineGet(id)
	if len(current.Artifacts) != 1 || current.Artifacts[0].CandidateID != originalCandidate {
		t.Fatal("same-byte reuse relabeled immutable provenance")
	}
	del := TimelineMutationRequest{Actor: TimelineActor{Kind: "local_viewer"}, SchemaVersion: 3, OperationID: "delete", ExpectedVersion: current.Version}
	s.timelineFault = func(phase, path string) error {
		if phase == "before_delete_blobs" {
			return errors.New("injected")
		}
		return nil
	}
	_, err = s.TimelineDelete(id, del)
	requireTimelineCode(t, err, "delete_pending")
	s.timelineFault = nil
	s, err = Open(Options{StateDir: filepath.Dir(s.Dir())})
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := s.TimelineDelete(id, del)
	if err != nil || deleted.Deleted == nil || !*deleted.Deleted {
		t.Fatal("delete retry", err)
	}
	replay, err := s.TimelineDelete(id, del)
	if err != nil || replay.SessionVersion != deleted.SessionVersion {
		t.Fatal("lost delete response replay", err)
	}
	del.ExpectedVersion++
	_, err = s.TimelineDelete(id, del)
	requireTimelineCode(t, err, "operation_conflict")
	request.OperationID = "resurrect"
	_, err = s.TimelineCreate(request)
	requireTimelineCode(t, err, "session_deleted")
	_, err = s.TimelinePatch(id, TimelineSessionPatchRequest{SchemaVersion: 3, OperationID: "unknown", Actor: TimelineActor{Kind: "local_viewer"}, ExpectedVersion: 1, Title: timelineString("new")})
	requireTimelineCode(t, err, "session_deleted")
}
func TestTimelineRuntimeCorruptionAndNamespaceLinks(t *testing.T) {
	s, request := newTimelineFixture(t)
	v := createTimeline(t, s, request)
	record := s.timelineRecordPath(v.ViewerSessionID)
	if err := os.WriteFile(record, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(Options{StateDir: filepath.Dir(s.Dir())}); err == nil {
		t.Fatal("corruption accepted")
	}
	if raw, _ := os.ReadFile(record); string(raw) != "{" {
		t.Fatal("corrupt evidence altered")
	}
}
func TestTimelineRuntimeHTTPAuthenticationAndStrictInput(t *testing.T) {
	s, request := newTimelineFixture(t)
	srv, err := NewServer(ServerOptions{Store: s, Token: strings.Repeat("x", 32), Port: 4483})
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(request)
	call := func(method, path string, body []byte, token, origin, scope bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:4483"+path, bytes.NewReader(body))
		r.Header.Set("X-Hive-Timeline-Revision", "3")
		if token {
			r.Header.Set(tokenHeader, strings.Repeat("x", 32))
		}
		if origin {
			r.Header.Set("Origin", "http://127.0.0.1:4483")
		}
		if scope {
			r.Header.Set("X-Hive-Action-Scope", "session")
			r.Header.Set("X-Hive-Timeline-Revision", "3")
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}
	for _, flags := range [][3]bool{{false, true, true}, {true, false, true}, {true, true, false}} {
		if w := call("POST", "/api/timeline/sessions", body, flags[0], flags[1], flags[2]); w.Code < 400 {
			t.Fatalf("unauthorized write %d", w.Code)
		}
	}
	if w := call("POST", "/api/timeline/sessions", append(body, []byte(` {}`)...), true, true, true); w.Code != 400 {
		t.Fatalf("trailing JSON %d", w.Code)
	}
	w := call("POST", "/api/timeline/sessions", body, true, true, true)
	if w.Code != 200 {
		t.Fatalf("create %d %s", w.Code, w.Body.String())
	}
	response, err := DecodeTimelineSessionResponse(w.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	w = call("GET", "/api/index", nil, true, false, false)
	var index struct {
		TimelineSessions []TimelineAPIIndexEntry `json:"timeline_sessions"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &index); err != nil || len(index.TimelineSessions) != 1 {
		t.Fatal("timeline index absent", err)
	}
	if w := call("GET", "/api/timeline/sessions/"+response.Session.ViewerSessionID, nil, false, false, false); w.Code != 403 {
		t.Fatal("unauthorized read")
	}
}
func TestTimelineRuntimeCapacityKeepsLifecycleAndDeletionAvailable(t *testing.T) {
	s, request := newTimelineFixture(t)
	v := createTimeline(t, s, request)
	id := v.ViewerSessionID
	actor := timelineTestActor(s, id)
	// Distinct valid receipts fill only content capacity, preserving terminal space.
	s.mu.Lock()
	r := timelineClone(s.timeline[id])
	sample := r.Receipts[0]
	for i := len(r.Receipts); i < TimelineContentReceipts; i++ {
		receipt := sample
		receipt.OperationID = fmt.Sprintf("fill-%d", i)
		receipt.Result.OperationID = receipt.OperationID
		r.Receipts = append(r.Receipts, receipt)
	}
	err := s.timelineSave(r)
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.TimelineAppend(id, TimelineAppendEventRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "content-full", Kind: "request", Title: "Too much", Summary: "Bounded", TicketIDs: []string{}})
	requireTimelineCode(t, err, "capacity")
	closure, err := s.TimelineAppend(id, TimelineAppendEventRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "close-full", Kind: "closure", Title: "Finished", Summary: "Done", TicketIDs: []string{}, Closure: &TimelineClosure{Reason: "completed", Result: "Complete"}})
	if err != nil {
		t.Fatal("reserved closure capacity", err)
	}
	deleted, err := s.TimelineDelete(id, TimelineMutationRequest{Actor: TimelineActor{Kind: "local_viewer"}, SchemaVersion: 3, OperationID: "delete-full", ExpectedVersion: closure.SessionVersion})
	if err != nil || deleted.Deleted == nil {
		t.Fatal("reserved delete", err)
	}
}
func TestTimelineRuntimeInterruptedBlobNeverPublishesReference(t *testing.T) {
	for _, phase := range []string{"before_file_sync", "after_file_sync", "before_rename", "after_rename", "before_directory_sync", "after_directory_sync"} {
		t.Run(phase, func(t *testing.T) {
			s, request := newTimelineFixture(t)
			v := createTimeline(t, s, request)
			id := v.ViewerSessionID
			if err := s.timelineEnsureDir(s.timelineBlobDir(id)); err != nil {
				t.Fatal(err)
			}
			if err := s.timelineEnsureDir(filepath.Join(s.timelineBlobDir(id), "documents")); err != nil {
				t.Fatal(err)
			}
			renamed := false
			s.timelineFault = func(at, path string) error {
				if at == "after_rename" && strings.HasSuffix(path, ".md") {
					renamed = true
				}
				if at == phase && (strings.HasSuffix(path, ".md") || renamed) {
					return errors.New("injected")
				}
				return nil
			}
			meta := TimelineDocumentMetadata{Actor: timelineTestActor(s, id), SchemaVersion: 3, OperationID: "interrupt-doc", MediaType: "text/markdown"}
			_, err := s.TimelineAddDocument(id, meta, []byte("# Safe"))
			if err == nil {
				t.Fatal("failed blob publication reported success")
			}
			s.timelineFault = nil
			current, err := s.TimelineGet(id)
			if err != nil || len(current.Documents) != 0 {
				t.Fatal("record referenced incomplete artifact", err)
			}
			if _, err = s.TimelineAddDocument(id, meta, []byte("# Safe")); err != nil {
				t.Fatal("retry failed", err)
			}
			if err = s.Startup(); err != nil {
				t.Fatal(err)
			}
			files, err := os.ReadDir(filepath.Join(s.timelineBlobDir(id), "documents"))
			if err != nil || len(files) != 1 {
				t.Fatal("uncommitted staging not reclaimed", err, len(files))
			}
		})
	}
}
func TestTimelineRuntimeReturnedValuesCannotMutateAuthority(t *testing.T) {
	s, request := newTimelineFixture(t)
	request.Tickets = []TimelineTicketInput{{ExternalScope: "https://example.test/tracker", ExternalID: "issue-one", Key: "A-1"}}
	response, err := s.TimelineCreate(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Session.Tickets[0].Key = "modified"
	request.Tickets[0].Key = "also-modified"
	current, err := s.TimelineGet(response.Session.ViewerSessionID)
	if err != nil || current.Tickets[0].Key != "A-1" {
		t.Fatal("caller mutated authority", err)
	}
}

func TestTimelineRuntimeRegisteredNonGitWorkspaceDoesNotBorrowRemote(t *testing.T) {
	state := t.TempDir()
	outer := filepath.Join(t.TempDir(), "outer")
	workspace := filepath.Join(outer, "workspace")
	work := filepath.Join(workspace, "_support", "workspace", "run")
	if err := os.MkdirAll(filepath.Join(outer, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	registration, err := RegisterRepository(state, work)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Open(Options{StateDir: state, GitRemote: func(root string) (string, error) {
		t.Fatalf("non-Git workspace borrowed remote reader: %s", root)
		return "", nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	response, err := s.TimelineCreate(TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "workspace", Source: TimelineSource{ProjectRoot: registration.Root, Host: "codex", NativeSessionID: "workspace-native"}, Title: "Workspace", Summary: "No borrowed identity", Tickets: []TimelineTicketInput{}})
	if err != nil || response.Session.ProjectKey != registration.Root {
		t.Fatal("remote-less workspace failed", err)
	}
}

// A workspace that already holds viewer works keeps its project key when it
// becomes a Git coordinator repository without a remote. Adding `origin` gives
// new works the remote key while the works bound to the path keep their key and
// ID: they reopen, replay, take joins and load as before.
func TestTimelineRuntimeWorkspaceBecomesCoordinatorRepository(t *testing.T) {
	state := t.TempDir()
	workspace := filepath.Join(t.TempDir(), "workspace")
	work := filepath.Join(workspace, "_support", "workspace", "run")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	registration, err := RegisterRepository(state, work)
	if err != nil {
		t.Fatal(err)
	}
	remote, remoteErr := "", error(nil)
	reader := func(string) (string, error) { return remote, remoteErr }
	s, err := Open(Options{StateDir: state, GitRemote: reader})
	if err != nil {
		t.Fatal(err)
	}
	request := TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "before", Source: TimelineSource{ProjectRoot: registration.Root, Host: "codex", NativeSessionID: "coordinator-native"}, Title: "Workspace", Summary: "Bound before git init", Tickets: []TimelineTicketInput{}, WorkKey: timelineString("coordinator")}
	response, err := s.TimelineCreate(request)
	if err != nil || response.Session.ProjectKey != registration.Root {
		t.Fatal("workspace session not bound to its root", err)
	}
	old := response.Session.ViewerSessionID
	if err = os.MkdirAll(filepath.Join(workspace, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	request.OperationID = "after-init"
	response, err = s.TimelineCreate(request)
	if err != nil || response.Session.ProjectKey != registration.Root || response.Session.ViewerSessionID != old {
		t.Fatal("git init without a remote changed the project key", err)
	}
	pathLink := filepath.Join(t.TempDir(), "path-link")
	if err = os.Symlink(registration.Root, pathLink); err != nil {
		t.Fatal(err)
	}
	viaPathLink := request
	viaPathLink.Source.ProjectRoot, viaPathLink.Source.NativeSessionID, viaPathLink.OperationID = pathLink, "path-link-native", "path-link"
	pathLinked, err := s.TimelineCreate(viaPathLink)
	if err != nil || pathLinked.Session.ProjectKey != registration.Root {
		t.Fatal("a path-bound work through an alias:", err)
	}
	remote = "https://github.example/team/workspace.git"
	const remoteKey = "github.example/team/workspace"
	if err = os.Remove(pathLink); err != nil {
		t.Fatal(err)
	}
	create := func(native, op string) TimelineSessionResponse {
		t.Helper()
		r := request
		r.Source.NativeSessionID, r.OperationID = native, op
		got, err := s.TimelineCreate(r)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return got
	}
	fresh := create("fresh-native", "fresh")
	if fresh.Session.ProjectKey != remoteKey || !*fresh.Created {
		t.Fatalf("a new work after origin: key %q created %v", fresh.Session.ProjectKey, *fresh.Created)
	}
	reopened := create("coordinator-native", "after-origin")
	if reopened.Session.ViewerSessionID != old || *reopened.Created || reopened.Session.ProjectKey != registration.Root {
		t.Fatalf("reopening the path-bound work: %s created %v key %q", reopened.Session.ViewerSessionID, *reopened.Created, reopened.Session.ProjectKey)
	}
	if replay := create("coordinator-native", "before"); replay.Session.ViewerSessionID != old || !*replay.Created {
		t.Fatalf("an operation sent before origin did not replay its receipt: %+v", replay)
	}
	remoteErr = errors.New("git unavailable")
	if offline := create("offline-native", "offline"); offline.Session.ProjectKey != remoteKey {
		t.Fatalf("a Git failure gave a new work the path key: %q", offline.Session.ProjectKey)
	}
	remoteErr = nil
	pending := domainJoin(t, s, old, "next-lead")
	before := domainCurrent(t, s, old)
	recover := TimelineRecoverLeadRequest{TimelineNativeOperation: TimelineNativeOperation{SchemaVersion: 3, OperationID: "recover", Actor: TimelineActor{Kind: "local_viewer"}, ExpectedSessionVersion: before.Version, Reason: "Explicit local recovery"}, RequestID: pending}
	if _, err = s.TimelineV3Operation(old, "recover_lead", "", &recover); err != nil {
		t.Fatal("recovering the path-bound work after origin:", err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err = os.Symlink(registration.Root, link); err != nil {
		t.Fatal(err)
	}
	viaLink := request
	viaLink.Source.ProjectRoot, viaLink.Source.NativeSessionID, viaLink.OperationID = link, "link-native", "link"
	linked, err := s.TimelineCreate(viaLink)
	if err != nil || linked.Session.ProjectKey != remoteKey {
		t.Fatal("a work through an alias after origin:", err)
	}
	if err = os.Remove(link); err != nil {
		t.Fatal(err)
	}
	restarted, err := Open(Options{StateDir: state, GitRemote: reader})
	if err != nil {
		t.Fatal("a root holding path-bound and remote-bound works failed to load:", err)
	}
	if conflicts := restarted.TimelineIdentityConflicts(); len(conflicts) != 0 {
		t.Fatalf("path-bound and remote-bound works reported as conflicts: %+v", conflicts)
	}
	for id, key := range map[string]string{old: registration.Root, pathLinked.Session.ViewerSessionID: registration.Root, fresh.Session.ViewerSessionID: remoteKey, linked.Session.ViewerSessionID: remoteKey} {
		if v, err := restarted.TimelineGet(id); err != nil || v.ProjectKey != key {
			t.Fatalf("work %s after restart: key %q, want %q: %v", id, v.ProjectKey, key, err)
		}
	}
	remote = "https://github.example/team/other.git"
	other := request
	other.Source.NativeSessionID, other.OperationID = "other-native", "other"
	_, err = restarted.TimelineCreate(other)
	requireTimelineCode(t, err, "project_identity_changed")
	remote = ""
	_, err = restarted.TimelineCreate(other)
	requireTimelineCode(t, err, "project_identity_changed")
}

// A work whose root now resolves another remote than the one it was bound to is
// loaded with its stored key and listed as a conflict, instead of stopping the
// load of every other work. New works from that root are still refused.
func TestTimelineRuntimeOpenIsolatesAWorkWhoseRemoteChanged(t *testing.T) {
	s, request := newTimelineFixture(t)
	remote := "https://github.example/team/a.git"
	s.remote = func(string) (string, error) { return remote, nil }
	moved := createTimeline(t, s, request)
	other := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(filepath.Join(other, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Dir(s.Dir())
	if _, err := RegisterRepository(state, other); err != nil {
		t.Fatal(err)
	}
	second := request
	second.Source.ProjectRoot, second.OperationID = other, "second"
	s.remote = func(root string) (string, error) {
		if root == other || strings.HasSuffix(root, "/other") {
			return "https://github.example/team/other.git", nil
		}
		return remote, nil
	}
	kept := createTimeline(t, s, second)
	remote = "https://github.example/team/b.git"
	before := stateManifest(t, state)
	reopened, err := Open(Options{StateDir: state, GitRemote: s.remote})
	if err != nil {
		t.Fatal("one work with a changed remote stopped the load:", err)
	}
	for id, key := range map[string]string{moved.ViewerSessionID: "github.example/team/a", kept.ViewerSessionID: "github.example/team/other"} {
		if v, err := reopened.TimelineGet(id); err != nil || v.ProjectKey != key {
			t.Fatalf("work %s: key %q, want %q: %v", id, v.ProjectKey, key, err)
		}
	}
	conflicts := reopened.TimelineIdentityConflicts()
	want := []TimelineIdentityConflict{{ViewerSessionID: moved.ViewerSessionID, Title: moved.Title, Root: request.Source.ProjectRoot, StoredKey: "github.example/team/a", CurrentKey: "github.example/team/b"}}
	if !reflect.DeepEqual(conflicts, want) {
		t.Fatalf("conflicts %+v, want %+v", conflicts, want)
	}
	if !reflect.DeepEqual(before, stateManifest(t, state)) {
		t.Fatal("isolating the conflict wrote state")
	}
	fresh := request
	fresh.Source.NativeSessionID, fresh.OperationID = "fresh-native", "fresh"
	_, err = reopened.TimelineCreate(fresh)
	requireTimelineCode(t, err, "project_identity_changed")
	sweep := func() {
		t.Helper()
		reopened.mu.Lock()
		err := reopened.timelineMaintainLocked()
		reopened.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	if conflicts := reopened.TimelineIdentityConflicts(); !reflect.DeepEqual(conflicts, want) {
		t.Fatalf("a sweep with origin still moved changed the list: %+v", conflicts)
	}
	gitDown := reopened.remote
	reopened.remote = func(string) (string, error) { return "", errors.New("git unavailable") }
	sweep()
	if conflicts := reopened.TimelineIdentityConflicts(); !reflect.DeepEqual(conflicts, want) {
		t.Fatalf("a Git failure during a sweep changed the list: %+v", conflicts)
	}
	reopened.remote = gitDown
	remote = "https://github.example/team/a.git"
	sweep()
	if conflicts := reopened.TimelineIdentityConflicts(); len(conflicts) != 0 {
		t.Fatalf("restoring the previous origin left the conflict listed: %+v", conflicts)
	}
	if _, err = reopened.TimelineCreate(fresh); err != nil {
		t.Fatal("creating after the previous origin was restored:", err)
	}
	actor := timelineTestActor(reopened, moved.ViewerSessionID)
	if _, err = reopened.TimelineAddDocument(moved.ViewerSessionID, TimelineDocumentMetadata{Actor: actor, SchemaVersion: 3, OperationID: "doc", MediaType: "text/markdown"}, []byte("# Evidence\n")); err != nil {
		t.Fatal(err)
	}
	blobs, err := filepath.Glob(filepath.Join(reopened.timelineDir(), moved.ViewerSessionID, "documents", "*"))
	if err != nil || len(blobs) != 1 {
		t.Fatal("document blob not found", blobs, err)
	}
	if err = os.WriteFile(blobs[0], []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Open(Options{StateDir: state, GitRemote: s.remote})
	requireTimelineCode(t, err, "corrupt_artifact")
}

func TestTimelineRuntimeDirectoryCreationSyncRetries(t *testing.T) {
	for _, phase := range []string{"before_directory_sync", "after_directory_sync"} {
		for _, kind := range []string{"namespace", "blob-session", "blob-document"} {
			t.Run(kind+"/"+phase, func(t *testing.T) {
				s, request := newTimelineFixture(t)
				id := timelineSessionKey(request.Source.ProjectRoot, request.Source, timelineEffectiveWorkKey(request))
				target := s.timelineDir()
				var operation func() error
				if kind == "namespace" {
					operation = func() error { _, err := s.TimelineCreate(request); return err }
				} else {
					id = createTimeline(t, s, request).ViewerSessionID
					target = s.timelineBlobDir(id)
					if kind == "blob-document" {
						target = filepath.Join(target, "documents")
					}
					operation = func() error {
						_, err := s.TimelineAddDocument(id, TimelineDocumentMetadata{Actor: timelineTestActor(s, id), SchemaVersion: 3, OperationID: "directory-retry", MediaType: "text/markdown"}, []byte("# Durable"))
						return err
					}
				}
				parent := filepath.Dir(target)
				attempts := 0
				s.timelineFault = func(at, path string) error {
					if at == phase && path == parent {
						attempts++
						return errors.New("injected parent sync failure")
					}
					return nil
				}
				if err := operation(); err == nil {
					t.Fatal("initial directory sync failure returned success")
				}
				if info, err := os.Lstat(target); err != nil || !info.IsDir() {
					t.Fatal("regression requires mkdir to have succeeded", err)
				}
				if err := operation(); err == nil {
					t.Fatal("existing directory bypassed failed parent sync on retry")
				}
				if attempts != 2 {
					t.Fatalf("parent sync attempts=%d, want2", attempts)
				}
				s.timelineFault = nil
				if err := operation(); err != nil {
					t.Fatal("successful parent sync did not permit retry", err)
				}
				if kind != "namespace" {
					current, err := s.TimelineGet(id)
					if err != nil || len(current.Documents) != 1 {
						t.Fatal("retry duplicated or lost document", err)
					}
				}
			})
		}
	}
}

func TestTimelineRuntimeViewerAncestorsSyncedBeforeFirstRecord(t *testing.T) {
	for _, phase := range []string{"before_directory_sync", "after_directory_sync"} {
		t.Run(phase, func(t *testing.T) {
			s, request := newTimelineFixture(t)
			viewer, err := filepath.EvalSymlinks(s.vdir)
			if err != nil {
				t.Fatal(err)
			}
			state := filepath.Dir(viewer)
			calls := 0
			s.timelineFault = func(at, path string) error {
				if at == phase && path == state {
					calls++
					return errors.New("injected viewer ancestor sync failure")
				}
				return nil
			}
			for range 2 {
				if _, err = s.TimelineCreate(request); err == nil {
					t.Fatal("unsynced viewer ancestor acknowledged")
				}
			}
			if calls != 2 {
				t.Fatalf("ancestor sync not retried: %d", calls)
			}
			synced := map[string]bool{}
			s.timelineFault = func(at, path string) error {
				if at == "after_directory_sync" {
					synced[path] = true
				}
				return nil
			}
			if _, err = s.TimelineCreate(request); err != nil {
				t.Fatal(err)
			}
			for ancestor := viewer; ; {
				parent := filepath.Dir(ancestor)
				if parent == ancestor {
					break
				}
				if !synced[parent] {
					t.Fatalf("Open-created ancestor not synchronized: %s", parent)
				}
				ancestor = parent
			}
		})
	}
}

func TestTimelineRuntimePrivateReceiptEnvelopeExceedsPublicBodyLimit(t *testing.T) {
	s, request := newTimelineFixture(t)
	v := createTimeline(t, s, request)
	id := v.ViewerSessionID
	metadata := TimelineDocumentMetadata{Actor: timelineTestActor(s, id), SchemaVersion: 3, OperationID: "large-record-document", MediaType: "text/markdown"}
	document, err := s.TimelineAddDocument(id, metadata, []byte("# Retained document\n"))
	if err != nil {
		t.Fatal(err)
	}
	r := timelineClone(s.timeline[id])
	now := s.timelineTime()
	for len(r.Session.Events) < TimelineMaxEvents {
		n := len(r.Session.Events) + 1
		r.Session.Events = append(r.Session.Events, TimelineEvent{Actor: timelineTestActor(s, id), EventID: fmt.Sprintf("large-event-%d", n), Sequence: int64(n), Version: 1, Kind: "request", Title: "A meaningful milestone", Summary: strings.Repeat("s", 4000), CreatedAt: now, UpdatedAt: now, Origin: "agent_reported", TicketRefs: []TimelineTicketRef{}})
		raw, _ := json.Marshal(r.Session)
		if len(raw) >= TimelineContentBudget-8192 {
			break
		}
	}
	public, err := json.Marshal(r.Session)
	if err != nil {
		t.Fatal(err)
	}
	if len(public) > TimelineContentBudget {
		t.Fatalf("fixture exceeds content budget: %d", len(public))
	}
	sample := r.Receipts[0]
	for len(r.Receipts) < TimelineMaxReceipts {
		i := len(r.Receipts)
		receipt := sample
		receipt.OperationID = fmt.Sprintf("near-capacity-receipt-%d", i)
		receipt.Result.OperationID = receipt.OperationID
		r.Receipts = append(r.Receipts, receipt)
	}
	private, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(private) <= TimelineMaxBody || len(private) > timelineMaxRecordBytes {
		t.Fatalf("fixture must exercise distinct limits: public=%d private=%d", len(public), len(private))
	}
	t.Logf("public session=%d bytes; private receipt envelope=%d bytes", len(public), len(private))
	s.mu.Lock()
	err = s.timelineSave(r)
	s.mu.Unlock()
	if err != nil {
		t.Fatal("valid private envelope could not save", err)
	}
	reopened, err := Open(Options{StateDir: filepath.Dir(s.Dir())})
	if err != nil {
		t.Fatalf("valid public%d/private%d could not reopen: %v", len(public), len(private), err)
	}
	current, err := reopened.TimelineGet(id)
	if err != nil || len(current.Events) != len(r.Session.Events) {
		t.Fatal("near-capacity session lost on restart", err)
	}
	read, err := reopened.TimelineDocument(id, document.DocumentID)
	if err != nil || read.Content != "# Retained document\n" {
		t.Fatal("document recovery failed", err)
	}
	replay, err := reopened.TimelineAddDocument(id, metadata, []byte("# Retained document\n"))
	if err != nil || replay.DocumentID != document.DocumentID || replay.SessionVersion != document.SessionVersion {
		t.Fatal("receipt recovery failed", err)
	}
	var decoded timelineRecord
	if err = DecodeTimelineJSON(private, &decoded); err == nil {
		t.Fatal("public HTTP decoder accepted a private envelope over2MiB")
	}
	if err = decodeTimelineStoredJSON(private, &decoded, timelineMaxRecordBytes); err != nil {
		t.Fatal("private bounded decoder rejected valid record", err)
	}
}

func TestTimelineRuntimePrivateRecordLimitAndStrictDecoder(t *testing.T) {
	s, request := newTimelineFixture(t)
	v := createTimeline(t, s, request)
	r := timelineClone(s.timeline[v.ViewerSessionID])
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutated := range [][]byte{
		bytes.Replace(raw, []byte(`"storage_version":3`), []byte(`"storage_version":3,"storage_version":3`), 1),
		bytes.Replace(raw, []byte(`"storage_version":3`), []byte(`"Storage_version":2`), 1),
		bytes.Replace(raw, []byte(`"storage_version":3`), []byte(`"storage_version":3,"unknown":true`), 1),
	} {
		var decoded timelineRecord
		if err = decodeTimelineJSONBounded(mutated, &decoded, timelineMaxRecordBytes); err == nil {
			t.Fatal("private decoder weakened exact/duplicate-field checks")
		}
	}
	// Legacy records omit all derived fields and policy metadata; load conservatively.
	if reopened, e := Open(Options{StateDir: filepath.Dir(s.Dir())}); e != nil {
		t.Fatal("legacy record rejected", e)
	} else if got, e := reopened.TimelineGet(v.ViewerSessionID); e != nil || got.LastActivityAt != got.CreatedAt {
		t.Fatal("legacy projection missing", e)
	}
	for name, metadata := range map[string]string{
		"unsupported policy": `{"policy_version":2}`, "null metadata": `null`, "unknown metadata": `{"unexpected":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			var fields map[string]json.RawMessage
			json.Unmarshal(raw, &fields)
			fields["maintenance"] = json.RawMessage(metadata)
			bad, _ := json.Marshal(fields)
			if e := os.WriteFile(s.timelineRecordPath(v.ViewerSessionID), bad, 0600); e != nil {
				t.Fatal(e)
			}
			if _, e := Open(Options{StateDir: filepath.Dir(s.Dir())}); e == nil {
				t.Fatal("corrupt maintenance accepted")
			}
			retained, _ := os.ReadFile(s.timelineRecordPath(v.ViewerSessionID))
			if !bytes.Equal(retained, bad) {
				t.Fatal("corrupt record changed")
			}
		})
	}
	contentOnly, err := timelineRecordContentBytes(r)
	if err != nil {
		t.Fatal(err)
	}
	oversized := append(append([]byte{}, raw...), bytes.Repeat([]byte(" "), timelineMaxRecordBytes-len(contentOnly)+1)...)
	var decoded timelineRecord
	if err = decodeTimelineJSONBounded(oversized, &decoded, timelineMaxRecordBytes); err == nil {
		t.Fatal("private decoder accepted more than4MiB")
	}
	if err = os.WriteFile(s.timelineRecordPath(v.ViewerSessionID), oversized, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = Open(Options{StateDir: filepath.Dir(s.Dir())}); err == nil {
		t.Fatal("startup accepted private record over4MiB")
	}
	info, err := os.Stat(s.timelineRecordPath(v.ViewerSessionID))
	if err != nil || info.Size() != int64(len(oversized)) {
		t.Fatal("failed startup altered oversized evidence", err)
	}
	publicRequest, _ := json.Marshal(TimelineMutationRequest{Actor: TimelineActor{Kind: "local_viewer"}, SchemaVersion: 3, OperationID: "public-bound", ExpectedVersion: 1})
	publicRequest = append(publicRequest, bytes.Repeat([]byte(" "), TimelineMaxBody-len(publicRequest)+1)...)
	if _, err = DecodeTimelineMutation(publicRequest); err == nil {
		t.Fatal("public decoder no longer enforces2MiB")
	}
}

func TestTimelineRuntimeExplicitConditionalReopenPreservesConversation(t *testing.T) {
	s, request := newTimelineFixture(t)
	initial := createTimeline(t, s, request)
	id := initial.ViewerSessionID
	actor := timelineTestActor(s, id)
	closure, err := s.TimelineAppend(id, TimelineAppendEventRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "finish-first-work", Kind: "closure", Title: "First work completed", Summary: "Delivered", TicketIDs: []string{}, Closure: &TimelineClosure{Reason: "completed", Result: "First delivery complete"}})
	if err != nil {
		t.Fatal(err)
	}
	closed, err := s.TimelineGet(id)
	if err != nil || closed.State != TimelineClosed {
		t.Fatal("closure did not close session", err)
	}
	history := closed.Events[0]
	request.OperationID = "discover-next-work"
	request.Title = "New request must not overwrite old metadata"
	resumed, err := s.TimelineCreate(request)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Session.ViewerSessionID != id || resumed.Session.State != TimelineClosed || *resumed.Created || resumed.Session.Title != initial.Title {
		t.Fatal("get/create silently reopened or replaced conversation")
	}
	next := TimelineAppendEventRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "new-work-before-reopen", Kind: "request", Title: "Next work", Summary: "Explicit new user request", TicketIDs: []string{}}
	if _, err = s.TimelineAppend(id, next); err == nil {
		t.Fatal("append silently reopened closed session")
	} else {
		requireTimelineCode(t, err, "session_closed")
	}
	active := TimelineActive
	if _, err = s.TimelinePatch(id, TimelineSessionPatchRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "stale-reopen", ExpectedVersion: initial.Version, State: &active}); err == nil {
		t.Fatal("stale reopen accepted")
	} else {
		requireTimelineCode(t, err, "version_conflict")
	}
	reopened, err := s.TimelinePatch(id, TimelineSessionPatchRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "explicit-reopen", ExpectedVersion: closure.SessionVersion, State: &active})
	if err != nil {
		t.Fatal("explicit versioned reopen rejected", err)
	}
	if reopened.ViewerSessionID != id || reopened.SessionVersion != closure.SessionVersion+1 {
		t.Fatal("reopen split or reset conversation identity")
	}
	s, err = Open(Options{StateDir: filepath.Dir(s.Dir())})
	if err != nil {
		t.Fatal("reopen did not survive restart", err)
	}
	current, err := s.TimelineGet(id)
	if err != nil || current.State != TimelineActive || len(current.Events) != 3 {
		t.Fatal("reopened conversation lost history", err)
	}
	if current.Events[0].EventID != history.EventID || current.Events[0].Sequence != history.Sequence || current.Events[0].CreatedAt != history.CreatedAt || current.Events[0].Closure.Result != history.Closure.Result {
		t.Fatal("reopen rewrote previous closure")
	}
	next.OperationID = "new-work-after-reopen"
	appended, err := s.TimelineAppend(id, next)
	if err != nil || appended.Sequence != int64(len(current.Events)+1) {
		t.Fatal("new work did not extend existing timeline", err)
	}
	_, err = s.TimelineDelete(id, TimelineMutationRequest{Actor: TimelineActor{Kind: "local_viewer"}, SchemaVersion: 3, OperationID: "delete-conversation", ExpectedVersion: appended.SessionVersion})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.TimelinePatch(id, TimelineSessionPatchRequest{Actor: actor, Reason: "Explicit test action", SchemaVersion: 3, OperationID: "reopen-deleted", ExpectedVersion: appended.SessionVersion, State: &active})
	requireTimelineCode(t, err, "session_deleted")
	request.OperationID = "recreate-deleted"
	_, err = s.TimelineCreate(request)
	requireTimelineCode(t, err, "session_deleted")
}

func timelineTestActor(s *Store, id string) TimelineActor {
	v, _ := s.TimelineGet(id)
	return TimelineActor{Kind: "native_producer", ProducerID: v.ForegroundProducerID}
}

func TestTimelineCreateReplaysAnAppliedRequestAfterItsRootIsRemoved(t *testing.T) {
	s, request := newTimelineFixture(t)
	first, err := s.TimelineCreate(request)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(request.Source.ProjectRoot); err != nil {
		t.Fatal(err)
	}
	again, err := s.TimelineCreate(request)
	if err != nil {
		t.Fatal("replay of the applied create:", err)
	}
	if again.Session.ViewerSessionID != first.Session.ViewerSessionID || again.Created == nil || *again.Created != *first.Created {
		t.Fatalf("replay %s created=%v, want %s", again.Session.ViewerSessionID, again.Created, first.Session.ViewerSessionID)
	}
	changed := request
	changed.Title = "Another title"
	_, err = s.TimelineCreate(changed)
	requireTimelineCode(t, err, "project_unavailable")
	fresh := request
	fresh.OperationID = "create-2"
	_, err = s.TimelineCreate(fresh)
	requireTimelineCode(t, err, "project_unavailable")
}

// A create applied from a removed root whose work was deleted since is told so,
// as a resolvable root's replay is, instead of project_unavailable.
func TestTimelineCreateReplayFromARemovedRootReportsADeletedWork(t *testing.T) {
	s, request := newTimelineFixture(t)
	created, err := s.TimelineCreate(request)
	if err != nil {
		t.Fatal(err)
	}
	deletion := TimelineMutationRequest{SchemaVersion: 3, OperationID: "delete", ExpectedVersion: created.Session.Version, Actor: TimelineActor{Kind: "local_viewer"}}
	if _, err = s.TimelineDelete(created.Session.ViewerSessionID, deletion); err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(request.Source.ProjectRoot); err != nil {
		t.Fatal(err)
	}
	_, err = s.TimelineCreate(request)
	requireTimelineCode(t, err, "session_deleted")
	fresh := request
	fresh.OperationID = "create-2"
	_, err = s.TimelineCreate(fresh)
	requireTimelineCode(t, err, "project_unavailable")
}
