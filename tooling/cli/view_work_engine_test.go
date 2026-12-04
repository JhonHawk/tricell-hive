package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/viewer"
)

func workEngineFixture(t *testing.T) (*viewFixture, viewWorkCommand) {
	t.Helper()
	f := newViewFixture(t)
	root, err := canonicalWorkDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = exec.Command("git", "-C", root, "init", "-q").Run(); err != nil {
		t.Fatal(err)
	}
	f.mustView("register", "--dir", root)
	f.mustView("start")
	dir := filepath.Join(root, "A")
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return f, viewWorkCommand{Action: "open", Options: management.Options{Scope: "user", StateDir: f.stateDir}, Project: root, Change: dir, Host: "codex", NativeSessionID: "work-engine-fixture", Key: "A", Title: "Work A", Summary: "Isolated work engine contract", Limit: 20}
}
func engineWorkOpen(t *testing.T, c viewWorkCommand) viewWorkResult {
	t.Helper()
	var out bytes.Buffer
	if err := executeViewWork(c, &out); err != nil {
		t.Fatal(err)
	}
	var r viewWorkResult
	if json.Unmarshal(out.Bytes(), &r) != nil {
		t.Fatal("invalid output")
	}
	return r
}
func TestWorkEngineBindingsAndReadOnlyListing(t *testing.T) {
	f, c := workEngineFixture(t)
	a := engineWorkOpen(t, c)
	b := c
	b.Change = filepath.Join(c.Project, "B")
	os.Mkdir(b.Change, 0700)
	b.Key, b.Title = "B", "Work B"
	other := engineWorkOpen(t, b)
	if a.WorkID == other.WorkID {
		t.Fatal("two keys collapsed")
	}
	c.Title = "Edited local title"
	if again := engineWorkOpen(t, c); again.WorkID != a.WorkID || again.SessionVersion != a.SessionVersion {
		t.Fatal("reopen mutated work")
	}
	mismatch := c
	mismatch.Key = "wrong"
	if err := executeViewWork(mismatch, &bytes.Buffer{}); err == nil {
		t.Fatal("directory silently selected different key")
	}
	before, _ := viewIndex(f.info())
	list := c
	list.Action = "list"
	var output bytes.Buffer
	if err := executeViewWork(list, &output); err != nil {
		t.Fatal(err)
	}
	after, _ := viewIndex(f.info())
	if len(before.TimelineSessions) != len(after.TimelineSessions) {
		t.Fatal("list mutated inventory")
	}
	if !strings.Contains(output.String(), a.WorkID) || !strings.Contains(output.String(), other.WorkID) {
		t.Fatal("list omitted independent works")
	}
	c.Action, c.WorkID = "open", a.WorkID
	c.Change = b.Change
	if err := executeViewWork(c, &bytes.Buffer{}); err == nil {
		t.Fatal("explicit mismatch accepted")
	}
	c.Change = filepath.Join(c.Project, "moved")
	os.Mkdir(c.Change, 0700)
	c.Action, c.Reason = "bind", "Explicit source migration"
	engineWorkOpen(t, c)
	c.Action = "open"
	engineWorkOpen(t, c)
	if err := viewer.PrepareState(f.stateDir); err != nil {
		t.Fatal("publisher corrupted server inventory", err)
	}
}
func TestWorkEngineOriginalCreateReplay(t *testing.T) {
	_, c := workEngineFixture(t)
	e, err := openViewWorkEngine(c)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	source := viewer.TimelineSource{ProjectRoot: c.Project, Host: "codex", NativeSessionID: c.NativeSessionID}
	req := viewer.TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "original-create", Source: source, Title: c.Title, Summary: c.Summary, Tickets: []viewer.TimelineTicketInput{}, WorkKey: &c.Key}
	raw, _ := json.Marshal(req)
	i, err := e.prepareIntent("open", "", source, viewWorkOpenContext{Binding: viewWorkBinding{Project: c.Project, Change: c.Change, Key: c.Key, Source: source}, Request: raw})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.appendStep(i, "POST", "/api/timeline/sessions", "application/json", raw); err != nil {
		t.Fatal(err)
	}
	// Commit remotely, then lose the acknowledgment as if the process exited.
	if _, _, err = viewWorkHTTP(e.info, "POST", "/api/timeline/sessions", "application/json", raw); err != nil {
		t.Fatal(err)
	}
	c.Title = "Edited after uncertain response"
	s, err := e.open(c)
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != req.Title || s.Version != 1 {
		t.Fatal("retry changed initial request")
	}
	if len(e.journal.Pending) != 0 || len(e.journal.History) != 1 {
		t.Fatal("recovery not durably classified")
	}
}
func TestWorkEngineRejectsForeignCreateReceipt(t *testing.T) {
	f, c := workEngineFixture(t)
	opened := engineWorkOpen(t, c)
	raw, err := viewTimelineHTTP(f.info(), "GET", "/api/timeline/sessions/"+opened.WorkID, "", nil, viewer.TimelineMaxBody)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(viewer.TimelineRevisionHeader, viewer.TimelineRevisionValue)
		w.Write(raw)
	}))
	defer server.Close()
	dir := t.TempDir()
	e := &viewWorkEngine{dir: dir, journal: newWorkJournal(), info: timelineCLIInfo(t, server)}
	source := viewer.TimelineSource{ProjectRoot: "/different", Host: "codex", NativeSessionID: "different"}
	i, err := e.prepareIntent("open", "", source, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := viewer.TimelineCreateSessionRequest{Source: source, OperationID: "different"}
	body, _ := json.Marshal(request)
	e.appendStep(i, "POST", "/api/timeline/sessions", "application/json", body)
	if _, err = e.executeStep(i, 0); err == nil || !strings.Contains(err.Error(), "outcome_unknown") {
		t.Fatalf("accepted unrelated successful response as original create: %v", err)
	}
	sameSession := viewer.TimelineSource{ProjectRoot: "/different", Host: "codex", NativeSessionID: c.NativeSessionID}
	other := "another-key"
	i, err = e.prepareIntent("open", "", sameSession, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(viewer.TimelineCreateSessionRequest{Source: sameSession, OperationID: "another-key", WorkKey: &other})
	e.appendStep(i, "POST", "/api/timeline/sessions", "application/json", body)
	if _, err = e.executeStep(i, 0); err == nil || !strings.Contains(err.Error(), "outcome_unknown") {
		t.Fatalf("accepted a response for another work key of the same session: %v", err)
	}
	if len(e.journal.Roots) != 0 {
		t.Fatalf("a rejected response confirmed roots: %+v", e.journal.Roots)
	}
	// Same session and key from a repository of another project: the response
	// cannot be this request's work, so nothing is confirmed and the intent
	// does not hold the journal.
	foreign, err := canonicalWorkDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	captureGit(t, foreign, "init", "-q")
	elsewhere := viewer.TimelineSource{ProjectRoot: foreign, Host: "codex", NativeSessionID: c.NativeSessionID}
	e = &viewWorkEngine{dir: t.TempDir(), journal: newWorkJournal(), info: e.info}
	i, err = e.prepareIntent("open", "", elsewhere, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(viewer.TimelineCreateSessionRequest{Source: elsewhere, OperationID: "elsewhere", WorkKey: &c.Key})
	e.appendStep(i, "POST", "/api/timeline/sessions", "application/json", body)
	if _, err = e.executeStep(i, 0); err == nil || !strings.Contains(err.Error(), "project_mismatch") {
		t.Fatalf("accepted another project's work as this create's: %v", err)
	}
	if len(e.journal.Roots) != 0 || len(e.journal.Pending) != 0 {
		t.Fatalf("another project's response left roots %+v and %d pending", e.journal.Roots, len(e.journal.Pending))
	}
	// A root whose identity cannot be read leaves the outcome unknown, so
	// the open stays pending instead of being archived as another project's.
	unreadable, err := canonicalWorkDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	captureGit(t, unreadable, "init", "-q")
	config := filepath.Join(unreadable, ".git", "config")
	if err := os.Chmod(config, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(config, 0600) })
	unknown := viewer.TimelineSource{ProjectRoot: unreadable, Host: "codex", NativeSessionID: c.NativeSessionID}
	e = &viewWorkEngine{dir: t.TempDir(), journal: newWorkJournal(), info: e.info}
	i, err = e.prepareIntent("open", "", unknown, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(viewer.TimelineCreateSessionRequest{Source: unknown, OperationID: "unknown", WorkKey: &c.Key})
	e.appendStep(i, "POST", "/api/timeline/sessions", "application/json", body)
	if _, err = e.executeStep(i, 0); err == nil || !strings.Contains(err.Error(), "outcome_unknown") {
		t.Fatalf("a root whose identity cannot be read: %v", err)
	}
	if len(e.journal.Roots) != 0 || len(e.journal.Pending) != 1 {
		t.Fatalf("an unreadable root left roots %+v and %d pending", e.journal.Roots, len(e.journal.Pending))
	}
}

// Only a work the viewer reports deleted is forgotten: an unknown ID, such as
// one a reset viewer never stored, keeps its roots.
func TestWorkEngineForgetsOnlyADeletedWork(t *testing.T) {
	work := strings.Repeat("a", 64)
	root := viewer.TimelineSource{ProjectRoot: "/fixture/worktree", Host: "codex", NativeSessionID: "fixture"}
	for code, status := range map[string]int{"not_found": 404, "session_deleted": 410} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set(viewer.TimelineRevisionHeader, viewer.TimelineRevisionValue)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			fmt.Fprintf(w, `{"code":%q}`, code)
		}))
		e := &viewWorkEngine{dir: t.TempDir(), journal: newWorkJournal(), info: timelineCLIInfo(t, server), scope: work}
		e.journal.confirmRoot(work, root)
		e.session(work)
		server.Close()
		if kept := e.journal.rootConfirmed(work, root); kept != (code == "not_found") {
			t.Fatalf("after %s the root is kept: %v", code, kept)
		}
	}
}

func TestWorkEngineReconcileAuthenticatesBeforeReplay(t *testing.T) {
	f, c := workEngineFixture(t)
	opened := engineWorkOpen(t, c)
	raw, err := viewTimelineHTTP(f.info(), "GET", "/api/timeline/sessions/"+opened.WorkID, "", nil, viewer.TimelineMaxBody)
	if err != nil {
		t.Fatal(err)
	}
	mutations := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			w.Write(raw)
			return
		}
		mutations++
		w.WriteHeader(409)
		w.Write([]byte(`{"code":"version_conflict"}`))
	}))
	defer server.Close()
	e := &viewWorkEngine{dir: t.TempDir(), info: timelineCLIInfo(t, server), journal: newWorkJournal()}
	i := &viewWorkIntent{ID: "pending-reconcile", WorkID: opened.WorkID, Source: viewer.TimelineSource{ProjectRoot: c.Project, Host: "codex", NativeSessionID: c.NativeSessionID}, Action: "stage", State: "needs_reconciliation", Steps: []viewWorkStep{{Method: "POST", Path: "/api/timeline/sessions/" + opened.WorkID + "/events", ContentType: "application/json", Body: []byte(`{"operation_id":"uncertain-stage"}`), Attempted: true}}}
	e.journal.Pending = append(e.journal.Pending, i)
	c.Action, c.WorkID, c.Pending, c.Reason = "reconcile", opened.WorkID, i.ID, "Explicit conflict archive"
	c.NativeSessionID = "foreign-unaccepted"
	if err = e.recover(c, &bytes.Buffer{}); err == nil {
		t.Fatal("foreign source accepted")
	}
	if mutations != 0 {
		t.Fatalf("foreign source replayed %d mutations before membership check", mutations)
	}
}

func TestWorkEngineConfirmedHistoryReleasesFrozenBytes(t *testing.T) {
	e := &viewWorkEngine{dir: t.TempDir(), journal: newWorkJournal()}
	source := viewer.TimelineSource{ProjectRoot: "/fixture", Host: "codex", NativeSessionID: "fixture"}
	frozen := bytes.Repeat([]byte("x"), 8*256*1024)
	context, _ := json.Marshal(workPublicationIntent{Documents: []workDocument{{Bytes: frozen}}})
	for n := 0; n < 4; n++ {
		i, err := e.prepareIntent("publish", strings.Repeat("a", 64), source, json.RawMessage(context))
		if err != nil {
			t.Fatal("allowed next revision blocked by confirmed history", err)
		}
		if _, err = e.appendStep(i, "POST", "/api/timeline/sessions/"+i.WorkID+"/documents", "application/json", frozen); err != nil {
			t.Fatal("allowed revision exhausted journal", err)
		}
		if n == 0 {
			before, _ := os.ReadFile(filepath.Join(e.dir, "journal.json"))
			if _, err := e.prepareIntent("publish", strings.Repeat("b", 64), source, json.RawMessage(context)); err == nil {
				t.Fatal("admitted work without acknowledgment reserve")
			}
			after, _ := os.ReadFile(filepath.Join(e.dir, "journal.json"))
			if !bytes.Equal(before, after) || len(e.journal.Pending) != 1 {
				t.Fatal("capacity rejection changed pending evidence")
			}
		}
		if err = e.finishIntent(i); err != nil {
			t.Fatal("confirmed revision retained frozen bytes", err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(e.dir, "journal.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 64*1024 {
		t.Fatal("confirmed local history retained publication bodies")
	}
}

func TestWorkEnginePublishesThreeMaximumDocumentSets(t *testing.T) {
	f := newWorkPublishFixture(t)
	work := ""
	for revision := 0; revision < 3; revision++ {
		args := []string{"publish", "--change", f.change, "--stage", "plan", "--explicit-documents"}
		if work == "" {
			args = append(args, "--project", f.root, "--key", "large-work", "--title", "Large bounded publication", "--summary", "Three valid maximum document sets", "--reason", "Start explicit plan publication")
		} else {
			args = append(args, "--work-id", work)
		}
		for n := 0; n < 8; n++ {
			name := fmt.Sprintf("document-%d.md", n)
			data := bytes.Repeat([]byte{byte('a' + revision), byte('0' + n)}, 128*1024)
			if err := os.WriteFile(filepath.Join(f.change, name), data, 0600); err != nil {
				t.Fatal(err)
			}
			args = append(args, "--document", name)
		}
		result, err := f.run(t, args...)
		if err != nil {
			t.Fatalf("maximum publication %d: %v", revision+1, err)
		}
		work = result.WorkID
	}
	j, err := readWorkJournal(filepath.Join(f.state, "publisher", "v1"))
	if err != nil || len(j.Pending) != 0 {
		t.Fatal("maximum publication recovery state", err)
	}
	if len(f.observe(t, work).Documents) != 24 {
		t.Fatal("maximum revisions lost documents")
	}
}

// An open whose create the viewer refuses with a code that a later retry can
// pass names, as its next action, the open command that continues it, and that
// command, run exactly as printed once the cause is gone, completes the work
// with the frozen request instead of a second create.
func TestWorkEngineFailedOpenNamesTheCommandThatContinuesIt(t *testing.T) {
	f, c := workEngineFixture(t)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", c.Project}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("remote", "add", "origin", "https://example.com/team/a.git")
	engineWorkOpen(t, c)
	git("remote", "set-url", "origin", "https://example.com/team/b.git")
	moved := c
	moved.Change, moved.Key, moved.Title = filepath.Join(c.Project, "B"), "B", "Work B: it's `moved`"
	if err := os.Mkdir(moved.Change, 0o700); err != nil {
		t.Fatal(err)
	}
	err := executeViewWork(moved, &bytes.Buffer{})
	if err == nil || !strings.HasPrefix(err.Error(), "project_identity_changed") {
		t.Fatalf("open after origin moved: %v", err)
	}
	line := ""
	for _, l := range strings.Split(err.Error(), "\n") {
		if strings.HasPrefix(l, "  hive view work open ") {
			line = strings.TrimPrefix(l, "  ")
		}
	}
	if line == "" || strings.Contains(err.Error(), "another session's") || !strings.Contains(line, "--state-dir "+f.stateDir) || !strings.Contains(line, "--change "+moved.Change) {
		t.Fatalf("next action:\n%s", err)
	}
	// The change folder of the stuck open is gone, as after its worktree's close.
	if err = os.Remove(moved.Change); err != nil {
		t.Fatal(err)
	}
	git("remote", "set-url", "origin", "https://example.com/team/a.git")
	args := shellArgs(t, line)
	for n := range args {
		if args[n] == moved.Change {
			// Another spelling of the same stored path still finds the open.
			args[n] += "/"
		}
	}
	var out bytes.Buffer
	if err = runViewWork(args[3:], &out, strings.NewReader("")); err != nil {
		t.Fatalf("running %q: %v", line, err)
	}
	var r viewWorkResult
	if json.Unmarshal(out.Bytes(), &r) != nil || r.WorkID == "" {
		t.Fatalf("result %s", out.String())
	}
	j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
	if err != nil || len(j.Pending) != 0 {
		t.Fatalf("pending after continuing: %v", err)
	}
	opens := 0
	for _, i := range j.History {
		if i.Action == "open" && i.WorkID == r.WorkID {
			opens++
		}
	}
	s, err := viewTimelineHTTP(f.info(), "GET", "/api/timeline/sessions/"+r.WorkID, "", nil, viewer.TimelineMaxBody)
	if err != nil || opens != 1 || !strings.Contains(string(s), `"title":"Work B: it's `+"`moved`"+`"`) {
		t.Fatalf("one open for the work, with the frozen title: opens %d: %v", opens, err)
	}
}

// The note about queued declarations a run rejected sits on its own line, so
// the continuation command before it stays one runnable line.
func TestWorkFailedKeepsTheContinuationCommandOnItsOwnLine(t *testing.T) {
	e := &viewWorkEngine{dir: t.TempDir(), journal: newWorkJournal()}
	e.report.Rejected = []viewWorkQueueRejection{{ID: "q-1", Action: "sync", Reason: "stage_terminal"}}
	err := e.failed(viewWorkCommand{}, &viewWorkError{Code: "publisher_capacity", Next: "pending:\n  hive view work resume --work-id w"})
	lines := strings.Split(err.Error(), "\n")
	if len(lines) != 3 || lines[1] != "  hive view work resume --work-id w" || !strings.HasPrefix(lines[2], "queued declarations rejected: sync stage_terminal q-1") {
		t.Fatalf("message lines %q", lines)
	}
}

// workWorktreeFixture is a repository with a remote, opened as work "A" from
// its main checkout, and a linked worktree of it. The viewer resolves both
// roots to the same project, so the same native session reaches the same work
// from either.
func workWorktreeFixture(t *testing.T) (*viewFixture, viewWorkCommand, string, viewWorkResult) {
	t.Helper()
	f, c := workEngineFixture(t)
	captureGit(t, c.Project, "remote", "add", "origin", "https://example.com/org-a/project-a.git")
	captureGit(t, c.Project, "commit", "-q", "--allow-empty", "-m", "base")
	// Nested in the checkout, as a host's native worktree location is.
	worktree := filepath.Join(c.Project, ".claude", "worktrees", "feature")
	captureGit(t, c.Project, "worktree", "add", "-q", "-b", "feature", worktree)
	worktree, err := canonicalWorkDir(worktree)
	if err != nil {
		t.Fatal(err)
	}
	c.Change = ""
	return f, c, worktree, engineWorkOpen(t, c)
}

func TestWorkEngineOpenFromAnotherRootOfTheProjectReachesItsWork(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	c.Project = worktree
	again := engineWorkOpen(t, c)
	if again.WorkID != opened.WorkID {
		t.Fatalf("worktree open reached %s, want %s", again.WorkID, opened.WorkID)
	}
	j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(j.Pending) != 0 {
		t.Fatalf("worktree open left %d pending intents", len(j.Pending))
	}
}

func TestWorkEngineLostAcknowledgmentFromAnotherRootResumes(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	f.mustView("register", "--dir", worktree)
	e, err := openViewWorkEngine(c)
	if err != nil {
		t.Fatal(err)
	}
	source := viewer.TimelineSource{ProjectRoot: worktree, Host: "codex", NativeSessionID: c.NativeSessionID}
	req := viewer.TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "worktree-create", Source: source, Title: c.Title, Summary: c.Summary, Tickets: []viewer.TimelineTicketInput{}, WorkKey: &c.Key}
	raw, _ := json.Marshal(req)
	i, err := e.prepareIntent("open", "", source, viewWorkOpenContext{Binding: viewWorkBinding{Project: worktree, Key: c.Key, Source: source}, Request: raw})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.appendStep(i, "POST", "/api/timeline/sessions", "application/json", raw); err != nil {
		t.Fatal(err)
	}
	// The viewer applies the create, and the acknowledgment is lost as if the
	// process exited.
	if _, _, err = viewWorkHTTP(e.info, "POST", "/api/timeline/sessions", "application/json", raw); err != nil {
		t.Fatal(err)
	}
	e.Close()
	c.Project = worktree
	if resumed := engineWorkOpen(t, c); resumed.WorkID != opened.WorkID {
		t.Fatalf("resume reached %s, want %s", resumed.WorkID, opened.WorkID)
	}
	reloaded, err := openViewWorkEngine(c)
	if err != nil {
		t.Fatal("journal after a resumed open from another root:", err)
	}
	defer reloaded.Close()
	if len(reloaded.journal.Pending) != 0 {
		t.Fatalf("%d pending intents after resume", len(reloaded.journal.Pending))
	}
}

// The create from the worktree applied, its acknowledgment was lost and the
// worktree was then removed: resuming the open still reaches the work.
func TestWorkEngineLostAcknowledgmentFromARemovedRootResumes(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	f.mustView("register", "--dir", worktree)
	e, err := openViewWorkEngine(c)
	if err != nil {
		t.Fatal(err)
	}
	source := viewer.TimelineSource{ProjectRoot: worktree, Host: "codex", NativeSessionID: c.NativeSessionID}
	req := viewer.TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "removed-create", Source: source, Title: c.Title, Summary: c.Summary, Tickets: []viewer.TimelineTicketInput{}, WorkKey: &c.Key}
	raw, _ := json.Marshal(req)
	i, err := e.prepareIntent("open", "", source, viewWorkOpenContext{Binding: viewWorkBinding{Project: worktree, Key: c.Key, Source: source}, Request: raw})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.appendStep(i, "POST", "/api/timeline/sessions", "application/json", raw); err != nil {
		t.Fatal(err)
	}
	if _, _, err = viewWorkHTTP(e.info, "POST", "/api/timeline/sessions", "application/json", raw); err != nil {
		t.Fatal(err)
	}
	e.Close()
	captureGit(t, c.Project, "worktree", "remove", "--force", worktree)
	c.Project = worktree
	if resumed := engineWorkOpen(t, c); resumed.WorkID != opened.WorkID {
		t.Fatalf("resume reached %s, want %s", resumed.WorkID, opened.WorkID)
	}
	j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(j.Pending) != 0 {
		t.Fatalf("%d pending intents after resuming from a removed root", len(j.Pending))
	}
}

func TestWorkEngineConfirmedRootActsAsTheSameProducer(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		all := append(append([]string{}, args...), "--host", c.Host, "--native-session-id", c.NativeSessionID, "--state-dir", f.stateDir)
		err := runViewWork(all, &out, strings.NewReader(""))
		return out.String(), err
	}
	journal := func() *viewWorkJournal {
		j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	c.Project = worktree
	engineWorkOpen(t, c)
	opens := len(journal().History)
	if again := engineWorkOpen(t, c); again.WorkID != opened.WorkID || len(journal().History) != opens {
		t.Fatalf("a second open from the confirmed root sent another create: %d → %d intents", opens, len(journal().History))
	}
	if _, err := run("sync", "--work-id", opened.WorkID, "--stage", "build", "--state", "in_progress", "--reason", "Build from the worktree"); err != nil {
		t.Fatal(err)
	}
	// Evidence names no project: it runs inside the worktree, and the candidate
	// is read from there.
	t.Chdir(worktree)
	commit := captureGit(t, worktree, "rev-parse", "HEAD")
	image := testPNG(t, t.TempDir(), "screen.png", color.RGBA{R: 200, A: 255})
	if _, err := run("evidence", "--work-id", opened.WorkID, "--stage", "build", "--view-title", "Screen", "--image", image, "--candidate", commit, "--base", "development"); err != nil {
		t.Fatal("evidence from the confirmed root:", err)
	}
	s := (&queueCLI{t: t, f: f}).session(opened.WorkID)
	if len(s.Candidates) != 1 || s.Candidates[0].Branch != "feature" {
		t.Fatalf("candidate %+v, want the worktree's branch feature", s.Candidates)
	}
	if _, err := run("capture", "--work-id", opened.WorkID, "--project", worktree, "--stage", "build", "--view-title", "Screen", "--image", image, "--candidate", commit, "--base", "development"); err != nil {
		t.Fatal("capture naming the confirmed root:", err)
	}

}

func TestWorkEngineEachConfirmedRootBindsItsOwnChangeFolder(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	c.Change = filepath.Join(c.Project, "A")
	if again := engineWorkOpen(t, c); again.WorkID != opened.WorkID {
		t.Fatal("binding the checkout's folder reached another work")
	}
	c.Project, c.Change = worktree, filepath.Join(worktree, "A")
	if err := os.Mkdir(c.Change, 0700); err != nil {
		t.Fatal(err)
	}
	if fromWorktree := engineWorkOpen(t, c); fromWorktree.WorkID != opened.WorkID {
		t.Fatalf("worktree open reached %s, want %s", fromWorktree.WorkID, opened.WorkID)
	}
	j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
	if err != nil {
		t.Fatal(err)
	}
	changes := map[string]bool{}
	for _, b := range j.Bindings {
		if b.WorkID == opened.WorkID {
			changes[b.Change] = true
		}
	}
	if len(j.Pending) != 0 || len(changes) != 2 || !changes[filepath.Join(worktree, "A")] {
		t.Fatalf("pending %d, bindings %v: want both roots' folders bound", len(j.Pending), changes)
	}

	other, err := canonicalWorkDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	captureGit(t, other, "init", "-q")
	foreign := c
	foreign.Project, foreign.Change, foreign.WorkID = other, filepath.Join(other, "A"), opened.WorkID
	foreign.Key, foreign.Title, foreign.Summary = "", "", ""
	if err := os.Mkdir(foreign.Change, 0700); err != nil {
		t.Fatal(err)
	}
	if err := executeViewWork(foreign, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "accepted_producer_required") {
		t.Fatalf("an unconfirmed root bound a folder to the work: %v", err)
	}
}

func TestWorkEngineQueuedEvidenceKeepsTheRootItRanIn(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	checkout := c.Project
	c.Project = worktree
	engineWorkOpen(t, c)
	run := func(args ...string) {
		t.Helper()
		var out bytes.Buffer
		if err := runViewWork(append(args, "--work-id", opened.WorkID, "--host", c.Host, "--native-session-id", c.NativeSessionID, "--state-dir", f.stateDir), &out, strings.NewReader("")); err != nil {
			t.Fatal(err)
		}
	}
	run("sync", "--stage", "build", "--state", "in_progress", "--reason", "Build")
	commit := captureGit(t, worktree, "rev-parse", "HEAD")
	image := testPNG(t, t.TempDir(), "screen.png", color.RGBA{R: 200, A: 255})
	t.Chdir(worktree)
	f.mustView("stop")
	run("evidence", "--stage", "build", "--view-title", "Screen", "--image", image, "--candidate", "HEAD", "--base", "development")
	captureGit(t, worktree, "checkout", "-q", "-b", "later")
	captureGit(t, worktree, "commit", "-q", "--allow-empty", "-m", "later")
	// A later command from the checkout sends the queue.
	t.Chdir(checkout)
	f.mustView("start")
	run("sync", "--stage", "build", "--state", "in_progress", "--reason", "Build")
	s := (&queueCLI{t: t, f: f}).session(opened.WorkID)
	if len(s.Candidates) != 1 || s.Candidates[0].Branch != "feature" || s.Candidates[0].Commit != strings.TrimSpace(commit) {
		t.Fatalf("candidate %+v, want the worktree's branch feature at %s", s.Candidates, commit)
	}
}

// A declaration queued while the viewer is stopped keeps the root it ran in,
// whichever root of the work was bound last.
func TestWorkEngineQueuedDeclarationKeepsTheRootItRanIn(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	checkout := c.Project
	for _, root := range []string{checkout, worktree} {
		c.Project, c.Change = root, filepath.Join(root, "queued")
		if err := os.Mkdir(c.Change, 0700); err != nil {
			t.Fatal(err)
		}
		engineWorkOpen(t, c)
	}
	t.Chdir(checkout)
	f.mustView("stop")
	var out bytes.Buffer
	if err := runViewWork([]string{"sync", "--work-id", opened.WorkID, "--stage", "build", "--state", "in_progress", "--reason", "Build", "--host", c.Host, "--native-session-id", c.NativeSessionID, "--state-dir", f.stateDir}, &out, strings.NewReader("")); err != nil {
		t.Fatal(err)
	}
	j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(j.Queue) != 1 || j.Queue[0].Source.ProjectRoot != checkout {
		t.Fatalf("queued %d declarations, the first from %q; want one from %s", len(j.Queue), j.Queue[0].Source.ProjectRoot, checkout)
	}
}

func TestWorkEngineFolderBoundByAnotherRootKeepsOneBinding(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	nested := filepath.Join(worktree, "A")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	c.Change = nested
	engineWorkOpen(t, c)
	c.Project = worktree
	if again := engineWorkOpen(t, c); again.WorkID != opened.WorkID {
		t.Fatal("the worktree open reached another work")
	}
	j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
	if err != nil {
		t.Fatal("journal after binding one folder from two roots:", err)
	}
	n := 0
	for _, b := range j.Bindings {
		if b.Change == nested {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d bindings of %s, want 1", n, nested)
	}
}

func TestWorkEngineWorktreeListOpenAndShowUseTheirRoot(t *testing.T) {
	_, c, worktree, opened := workWorktreeFixture(t)
	checkout := c.Project
	c.Project = worktree
	engineWorkOpen(t, c)
	list := c
	list.Action = "list"
	var out bytes.Buffer
	if err := executeViewWork(list, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), opened.WorkID) {
		t.Fatal("list --project <worktree> omitted the work confirmed there")
	}
	nested := filepath.Join(worktree, "A")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	fromCheckout := c
	fromCheckout.Project, fromCheckout.Change = checkout, nested
	engineWorkOpen(t, fromCheckout)
	named := c
	named.WorkID, named.Key, named.Title, named.Summary, named.Change = opened.WorkID, "", "", "", nested
	var bound *viewWorkError
	if err := executeViewWork(named, &bytes.Buffer{}); !errors.As(err, &bound) || bound.Code != "directory_already_bound" || bound.Field != "change" || !strings.Contains(bound.Next, checkout) {
		t.Fatalf("open --work-id with a folder the checkout binds: %v", err)
	}
	own := filepath.Join(worktree, "B")
	if err := os.Mkdir(own, 0700); err != nil {
		t.Fatal(err)
	}
	c.Change = own
	engineWorkOpen(t, c)
	t.Chdir(worktree)
	show := c
	show.Action, show.WorkID, show.Project, show.Change = "show", opened.WorkID, "", ""
	out.Reset()
	if err := executeViewWork(show, &out); err != nil {
		t.Fatal(err)
	}
	var shown struct {
		Binding *viewWorkBinding `json:"binding"`
	}
	if json.Unmarshal(out.Bytes(), &shown) != nil || shown.Binding == nil || shown.Binding.Change != own {
		t.Fatalf("show inside the worktree: %s", out.String())
	}
}

func TestWorkEngineDeletedWorkLeavesNoRoots(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	c.Project = worktree
	engineWorkOpen(t, c)
	run := func(args ...string) error {
		return runViewWork(append(args, "--work-id", opened.WorkID, "--host", c.Host, "--native-session-id", c.NativeSessionID, "--state-dir", f.stateDir), &bytes.Buffer{}, strings.NewReader(""))
	}
	if err := runViewWork([]string{"delete", "--work-id", opened.WorkID, "--confirm", opened.WorkID, "--state-dir", f.stateDir}, &bytes.Buffer{}, strings.NewReader("")); err != nil {
		t.Fatal(err)
	}
	run("sync", "--stage", "build", "--state", "in_progress", "--reason", "Build")
	j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range j.Roots {
		if r.WorkID == opened.WorkID {
			t.Fatalf("the deleted work keeps the root %s", r.Source.ProjectRoot)
		}
	}
}

func TestWorkEngineOpenWithoutProjectBindsWithinTheWorktree(t *testing.T) {
	f, c, worktree, opened := workWorktreeFixture(t)
	checkout := c.Project
	c.Change = filepath.Join(checkout, "A")
	engineWorkOpen(t, c)
	// The worktree is confirmed without a folder of its own yet.
	c.Project, c.Change = worktree, ""
	engineWorkOpen(t, c)
	if err := os.Mkdir(filepath.Join(worktree, "A"), 0700); err != nil {
		t.Fatal(err)
	}
	open := viewWorkCommand{Action: "open", Options: c.Options, Host: c.Host, NativeSessionID: c.NativeSessionID, WorkID: opened.WorkID, Change: filepath.Join(worktree, "A")}
	if err := executeViewWork(open, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	j, err := readWorkJournal(filepath.Join(f.stateDir, "publisher", "v1"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, b := range j.Bindings {
		got[b.Project] = b.Change
	}
	if got[checkout] != filepath.Join(checkout, "A") || got[worktree] != filepath.Join(worktree, "A") {
		t.Fatalf("bindings %v: each root binds its own folder", got)
	}
}

// A repository moved with a link at its old path is still the project the
// producer created the work from; a clone of it at a path the work never
// used is not.
func TestWorkEngineMovedRootLinkedAtItsPathIsAccepted(t *testing.T) {
	_, c, worktree, opened := workWorktreeFixture(t)
	c.Project = worktree
	engineWorkOpen(t, c)
	if err := os.Rename(worktree, worktree+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(worktree+".moved", worktree); err != nil {
		t.Fatal(err)
	}
	moved := c
	moved.WorkID, moved.Key, moved.Title, moved.Summary, moved.Change = opened.WorkID, "", "", "", filepath.Join(worktree, "A")
	if err := os.Mkdir(moved.Change, 0700); err != nil {
		t.Fatal(err)
	}
	if err := executeViewWork(moved, &bytes.Buffer{}); err != nil {
		t.Fatal("moved repository linked at its old path:", err)
	}
	clone, err := canonicalWorkDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	captureGit(t, clone, "init", "-q")
	captureGit(t, clone, "remote", "add", "origin", "https://example.com/org-a/project-a.git")
	copied := moved
	copied.Project, copied.Change = clone, filepath.Join(clone, "A")
	if err := os.Mkdir(copied.Change, 0700); err != nil {
		t.Fatal(err)
	}
	if err := executeViewWork(copied, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "accepted_producer_required") {
		t.Fatalf("a clone at a path the work never used was accepted: %v", err)
	}
}

func TestWorkEngineConfirmedRootReplacedByALinkIsRejected(t *testing.T) {
	_, c, worktree, opened := workWorktreeFixture(t)
	c.Project = worktree
	engineWorkOpen(t, c)
	other, err := canonicalWorkDir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	captureGit(t, other, "init", "-q")
	if err := os.Rename(worktree, worktree+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, worktree); err != nil {
		t.Fatal(err)
	}
	foreign := c
	foreign.WorkID, foreign.Key, foreign.Title, foreign.Summary, foreign.Change = opened.WorkID, "", "", "", filepath.Join(worktree, "A")
	if err := os.Mkdir(foreign.Change, 0700); err != nil {
		t.Fatal(err)
	}
	if err := executeViewWork(foreign, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "accepted_producer_required") {
		t.Fatalf("a confirmed root's path now linked to another repository was accepted: %v", err)
	}
}

func TestWorkListDefaultKeepsBindingStateUnderTheCap(t *testing.T) {
	f, c := workEngineFixture(t)
	deep := filepath.Join(c.Project, strings.Repeat("long-directory-name-", 6))
	os.Mkdir(deep, 0700)
	for i := 0; i < 19; i++ {
		w := c
		w.Change = filepath.Join(deep, fmt.Sprintf("change-%02d-%s", i, strings.Repeat("x", 40)))
		os.Mkdir(w.Change, 0700)
		w.Key, w.Title = fmt.Sprintf("K-%02d", i), fmt.Sprintf("Work %02d %s", i, strings.Repeat("title ", 6))
		engineWorkOpen(t, w)
	}
	raw, _ := json.Marshal(viewer.TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "create-unbound", Source: viewer.TimelineSource{ProjectRoot: c.Project, Host: "codex", NativeSessionID: "unbound-native"}, Title: "Unbound work", Summary: "No binding", Tickets: []viewer.TimelineTicketInput{}})
	input := filepath.Join(t.TempDir(), "create.json")
	if err := os.WriteFile(input, raw, 0600); err != nil {
		t.Fatal(err)
	}
	f.mustView("session", "create", "--json", input)

	list := c
	list.Action, list.Host, list.NativeSessionID = "list", "", ""
	run := func(full bool) []map[string]any {
		list.Full = full
		var out bytes.Buffer
		if err := executeViewWork(list, &out); err != nil {
			t.Fatal(err)
		}
		if !full && out.Len() > defaultOutputCap {
			t.Fatalf("default work list prints %d bytes, cap %d", out.Len(), defaultOutputCap)
		}
		var page struct{ Items []map[string]any }
		if err := json.Unmarshal(out.Bytes(), &page); err != nil || len(page.Items) != 20 {
			t.Fatalf("page: %v, %d items", err, len(page.Items))
		}
		return page.Items
	}
	states := map[string]int{}
	for _, item := range run(false) {
		states[item["binding_state"].(string)]++
		if item["binding_state"] == "bound" && item["binding_project"] != c.Project {
			t.Fatalf("bound item lost its project: %v", item)
		}
		if _, ok := item["binding"]; ok {
			t.Fatalf("default item carries the whole binding: %v", item)
		}
	}
	if states["bound"] != 19 || states["missing"] != 1 {
		t.Fatalf("binding states = %v", states)
	}
	missing := 0
	for _, item := range run(true) {
		if item["binding"] == nil {
			missing++
		}
	}
	if missing != 1 {
		t.Fatalf("--full lost the missing binding: %d", missing)
	}
}
