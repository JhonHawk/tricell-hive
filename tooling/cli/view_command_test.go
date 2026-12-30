package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"tricell-hive/tooling/viewer"
)

// viewFixture is one isolated state directory plus recording dependencies.
// The server is the test binary itself (HIVE_VIEW_TEST_SERVE, see TestMain),
// started through the real launcher; every launched process group is killed
// when the test ends.
type viewFixture struct {
	t         *testing.T
	stateDir  string
	launchMu  sync.Mutex
	launchers sync.WaitGroup
	launched  []int
	opened    []string
	hivePort  bool // start and serve keep the default port instead of --port 0
}

func newViewFixture(t *testing.T) *viewFixture {
	t.Helper()
	t.Setenv("HIVE_VIEW_TEST_SERVE", "1")
	t.Setenv("HIVE_VIEW_POLL_INTERVAL", "1s")
	// The command canonicalizes the state directory (/var -> /private/var on
	// macOS), and server.json records that form.
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &viewFixture{t: t, stateDir: state}
	t.Cleanup(func() {
		f.launchers.Wait()
		for _, pid := range f.launched {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
		// A server started by a nested command that the fixture did not see.
		if info, err := readServerInfo(filepath.Join(f.stateDir, "viewer", "server.json")); err == nil {
			_ = syscall.Kill(-info.PID, syscall.SIGKILL)
		}
	})
	return f
}

func (f *viewFixture) recordLaunch(pid int) {
	if pid > 0 {
		f.launchMu.Lock()
		f.launched = append(f.launched, pid)
		f.launchMu.Unlock()
	}
}

func (f *viewFixture) deps() viewDeps {
	return viewDeps{
		launch: func(args []string, logPath string, stdin []byte) (int, error) {
			pid, err := defaultViewLauncher(args, logPath, stdin)
			f.recordLaunch(pid)
			return pid, err
		},
		open: func(url string) error {
			f.opened = append(f.opened, url)
			return nil
		},
	}
}

// args appends --state-dir and, so that tests never hold the user's viewer
// port, --port 0 to a start or serve that names no port.
func (f *viewFixture) args(args ...string) []string {
	args = append(args, "--state-dir", f.stateDir)
	if f.hivePort || len(args) == 0 || (args[0] != "start" && args[0] != "serve") {
		return args
	}
	for _, a := range args {
		if a == "--port" || strings.HasPrefix(a, "--port=") {
			return args
		}
	}
	return append(args, "--port", "0")
}

// view runs `hive view <args> --state-dir <dir>` and returns its output.
func (f *viewFixture) view(args ...string) (string, error) {
	f.t.Helper()
	var buf bytes.Buffer
	err := runView(f.args(args...), &buf, f.deps())
	return buf.String(), err
}

func (f *viewFixture) mustView(args ...string) string {
	f.t.Helper()
	out, err := f.view(args...)
	if err != nil {
		f.t.Fatalf("view %v: %v\n%s", args, err, out)
	}
	return out
}

func (f *viewFixture) serverJSON() string {
	return filepath.Join(f.stateDir, "viewer", "server.json")
}

func (f *viewFixture) info() serverInfo {
	f.t.Helper()
	info, err := readServerInfo(f.serverJSON())
	if err != nil {
		f.t.Fatal(err)
	}
	return info
}

// get fetches a path from the running server with the Host header the
// server requires.
func (f *viewFixture) get(path string, token bool) (int, []byte) {
	f.t.Helper()
	info := f.info()
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d%s", info.Port, path), nil)
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set(viewer.TimelineRevisionHeader, viewer.TimelineRevisionValue)
	if token {
		req.Header.Set("X-Hive-Token", info.Token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

// newViewRepo creates a Git working tree (a .git directory is enough for
// FindGitRoot) and returns its canonical path.
func newViewRepo(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestViewRequiresKnownSubcommand(t *testing.T) {
	var buf bytes.Buffer
	if err := runView(nil, &buf, viewDeps{}); err == nil {
		t.Fatal("view without a subcommand succeeded")
	}
	if err := run([]string{"view", "frobnicate"}); err == nil || !strings.Contains(err.Error(), "frobnicate") {
		t.Fatalf("unknown subcommand error = %v", err)
	}
}

func TestViewGroupHelpHasNoEffects(t *testing.T) {
	for _, alias := range []string{"--help", "-h", "help"} {
		t.Run(alias, func(t *testing.T) {
			var out bytes.Buffer
			deps := viewDeps{
				launch: func([]string, string, []byte) (int, error) {
					t.Fatal("help launched a server")
					return 0, nil
				},
				open: func(string) error {
					t.Fatal("help opened a browser")
					return nil
				},
			}
			if err := runView([]string{alias}, &out, deps); err != nil {
				t.Fatalf("help failed: %v", err)
			}
			for _, sub := range []string{"start", "stop", "restart", "status", "open", "register", "serve"} {
				if !strings.Contains(out.String(), sub) {
					t.Errorf("help does not list %s", sub)
				}
			}
		})
	}
}

func TestViewRegisterIsIdempotentAndRejectsNonGit(t *testing.T) {
	f := newViewFixture(t)
	repo := newViewRepo(t)
	out := f.mustView("register", "--dir", repo)
	if !strings.Contains(out, repo) {
		t.Fatalf("register output %q does not name the root", out)
	}
	reg := filepath.Join(f.stateDir, "viewer", "registry.json")
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(reg, old, old); err != nil {
		t.Fatal(err)
	}
	// A subdirectory resolves to the same root.
	sub := filepath.Join(repo, "pkg")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	out = f.mustView("register", "--dir", sub)
	if !strings.Contains(out, "Already registered") {
		t.Fatalf("second register output = %q", out)
	}
	info, err := os.Stat(reg)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Fatalf("second register rewrote registry.json (mtime %v)", info.ModTime())
	}
	r, err := viewer.ReadRegistry(f.stateDir)
	if err != nil || len(r.Repositories) != 1 || r.Repositories[0].Root != repo {
		t.Fatalf("registry = %+v, %v", r, err)
	}

	plain, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.view("register", "--dir", plain); err == nil || !strings.Contains(err.Error(), "Git") {
		t.Fatalf("register outside Git error = %v", err)
	}
	if err := os.Mkdir(filepath.Join(plain, ".engram"), 0700); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(plain, ".engram", "config.json")
	if err := os.WriteFile(config, []byte(`{"project_name":"Explicit workspace"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if out := f.mustView("register", "--dir", plain); !strings.Contains(out, plain) {
		t.Fatalf("explicit workspace output: %q", out)
	}
	before, err := os.ReadFile(reg)
	if err != nil {
		t.Fatal(err)
	}
	if out := f.mustView("register", "--dir", plain); !strings.Contains(out, "Already registered") {
		t.Fatalf("repeat explicit registration: %q", out)
	}
	after, err := os.ReadFile(reg)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("repeat explicit registration rewrote registry")
	}
	if err := os.WriteFile(config, []byte(`{"project_name":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.view("register", "--dir", plain); err == nil || !strings.Contains(err.Error(), ".engram/config.json") {
		t.Fatalf("invalid explicit registration: %v", err)
	}
	after, err = os.ReadFile(reg)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("invalid registration removed existing root")
	}
}

func TestViewStartStatusStopLifecycle(t *testing.T) {
	f := newViewFixture(t)
	launches := 0
	deps := f.deps()
	counting := deps.launch
	deps.launch = func(args []string, logPath string, stdin []byte) (int, error) {
		launches++
		return counting(args, logPath, stdin)
	}
	run := func(args ...string) (string, error) {
		var buf bytes.Buffer
		err := runView(f.args(args...), &buf, deps)
		return buf.String(), err
	}

	out, err := run("start")
	if err != nil {
		t.Fatalf("start: %v\n%s", err, out)
	}
	info := f.info()
	if info.PID <= 0 || info.Port <= 0 || info.Version == "" || info.Token == "" {
		t.Fatalf("server.json incomplete: %+v", info)
	}
	if info.StateDir != f.stateDir {
		t.Fatalf("server.json state_dir = %q, want %q", info.StateDir, f.stateDir)
	}
	st, err := os.Stat(f.serverJSON())
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("server.json mode = %v, %v", st.Mode(), err)
	}
	if strings.Contains(out, info.Token) {
		t.Fatal("start printed the token")
	}

	out, err = run("status")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, info.Token) {
		t.Fatal("status printed the token")
	}
	var status struct {
		Running      bool   `json:"running"`
		URL          string `json:"url"`
		PID          int    `json:"pid"`
		Repositories int    `json:"repositories"`
	}
	if err := json.Unmarshal([]byte(out), &status); err != nil {
		t.Fatalf("status is not JSON: %v\n%s", err, out)
	}
	if !status.Running || status.PID != info.PID || status.URL != fmt.Sprintf("http://127.0.0.1:%d", info.Port) {
		t.Fatalf("status = %+v, server.json = %+v", status, info)
	}

	out, err = run("start")
	if err != nil || !strings.Contains(out, "already running") {
		t.Fatalf("second start = %q, %v", out, err)
	}
	if launches != 1 || f.info().PID != info.PID {
		t.Fatalf("second start launched again: launches=%d pid %d -> %d", launches, info.PID, f.info().PID)
	}

	// A direct serve on the same state directory must refuse.
	if err := runView([]string{"serve", "--state-dir", f.stateDir}, io.Discard, deps); err == nil {
		t.Fatal("a second serve on the same state directory succeeded")
	}
	if f.info().PID != info.PID {
		t.Fatal("the refused serve disturbed server.json")
	}

	if out, err = run("stop"); err != nil {
		t.Fatalf("stop: %v\n%s", err, out)
	}
	if _, err := os.Stat(f.serverJSON()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("server.json after stop: %v", err)
	}
	out, err = run("status")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(out), &status); err != nil || status.Running {
		t.Fatalf("status after stop = %s (%v)", out, err)
	}
	// The lock is released a moment before the process is gone.
	gone := false
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if syscall.Kill(info.PID, 0) == syscall.ESRCH {
			gone = true
			break
		}
	}
	if !gone {
		t.Fatal("server process still alive after stop")
	}
	if out, err = run("stop"); err != nil || !strings.Contains(out, "not running") {
		t.Fatalf("stop when stopped = %q, %v", out, err)
	}

	// An orphan server.json with a free lock does not block a new start.
	if err := os.WriteFile(f.serverJSON(), []byte(`{"pid":1,"port":1,"token":"stale-stale-stale-stale"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err = run("start"); err != nil {
		t.Fatalf("start over an orphan server.json: %v\n%s", err, out)
	}
	if f.info().PID == 1 || f.info().PID == info.PID {
		t.Fatalf("orphan server.json was not replaced: %+v", f.info())
	}
	if _, err = run("stop"); err != nil {
		t.Fatal(err)
	}
}

func TestViewStartDefaultsToTheHivePort(t *testing.T) {
	probe, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", viewDefaultPort))
	if err != nil {
		t.Skipf("port %d is in use on this machine: %v", viewDefaultPort, err)
	}
	probe.Close()
	f := newViewFixture(t)
	f.hivePort = true
	out := f.mustView("start")
	if strings.Contains(out, "busy") && f.info().Port != viewDefaultPort {
		f.mustView("stop")
		t.Skipf("another process took port %d during the test", viewDefaultPort)
	}
	if got := f.info().Port; got != viewDefaultPort {
		t.Fatalf("default port = %d, want %d\n%s", got, viewDefaultPort, out)
	}
	if strings.Contains(out, "busy") {
		t.Fatalf("start reported a busy port: %s", out)
	}
	f.mustView("stop")

	// --port 0 still asks for a free port.
	out = f.mustView("start", "--port", "0")
	if got := f.info().Port; got == viewDefaultPort || got <= 0 {
		t.Fatalf("--port 0 took port %d\n%s", got, out)
	}
	f.mustView("stop")
}

func TestViewStartFallsBackWhenTheHivePortIsBusy(t *testing.T) {
	// Hold the default port on the wildcard address, which a 127.0.0.1 bind
	// would shadow on macOS; when another process holds it, it is busy anyway.
	if ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", viewDefaultPort)); err == nil {
		t.Cleanup(func() { ln.Close() })
	}
	f := newViewFixture(t)
	f.hivePort = true
	out := f.mustView("start")
	if got := f.info().Port; got == viewDefaultPort || got <= 0 {
		t.Fatalf("start with %d busy took port %d\n%s", viewDefaultPort, got, out)
	}
	if !strings.Contains(out, fmt.Sprintf("port %d is busy", viewDefaultPort)) {
		t.Fatalf("start did not say the default port was busy: %s", out)
	}
	f.mustView("stop")

	// An explicit port never falls back.
	if out, err := f.view("start", "--port", fmt.Sprint(viewDefaultPort)); err == nil {
		t.Fatalf("start --port %d succeeded on a busy port: %s", viewDefaultPort, out)
	}
}

func TestViewRetentionIsManualAndTTLIsAnUnknownFlag(t *testing.T) {
	f := newViewFixture(t)
	for _, sub := range []string{"start", "serve"} {
		for _, args := range [][]string{{sub, "--ttl", "1h"}, {sub, "--ttl", "soon"}} {
			if _, err := f.view(args...); err == nil || !strings.Contains(err.Error(), "-ttl") {
				t.Fatalf("view %v: want an unknown-flag error naming -ttl, got %v", args, err)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(f.stateDir, "viewer")); !os.IsNotExist(err) {
		t.Fatalf("a rejected flag created viewer state: %v", err)
	}
	f.mustView("start")
	code, body := f.get("/api/health", true)
	if code != http.StatusOK {
		t.Fatalf("health = %d", code)
	}
	var h map[string]any
	if err := json.Unmarshal(body, &h); err != nil {
		t.Fatal(err)
	}
	if h["ttl"] != "0s" {
		t.Fatalf("health ttl = %v", h["ttl"])
	}
	if f.info().TTL != "0s" {
		t.Fatalf("server.json ttl = %q", f.info().TTL)
	}
	_, body = f.get("/api/index", true)
	var v struct {
		TTLSeconds int64 `json:"ttl_seconds"`
	}
	if err := json.Unmarshal(body, &v); err != nil || v.TTLSeconds != 0 {
		t.Fatalf("index ttl_seconds = %d (%v)", v.TTLSeconds, err)
	}
	f.mustView("stop")
}

// A work whose repository's origin moved to another remote does not stop the
// viewer: start names it, the index carries it as an error and status lists it.
func TestViewStartReportsAWorkWhoseRemoteChanged(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	f := newViewFixture(t)
	repo := newViewRepo(t)
	if err := os.RemoveAll(filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		if out, err := testGitCommand(t, repo, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("remote", "add", "origin", "https://github.com/acme/a.git")
	f.mustView("register", "--dir", repo)
	store, err := viewer.Open(viewer.Options{StateDir: f.stateDir, GitRemote: viewGitRemote(newGitRunner())})
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.TimelineCreate(viewer.TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "create", Source: viewer.TimelineSource{ProjectRoot: repo, Host: "codex", NativeSessionID: "native"}, Title: "Moved work", Summary: "Bound to the first remote", Tickets: []viewer.TimelineTicketInput{}})
	if err != nil {
		t.Fatal(err)
	}
	id := created.Session.ViewerSessionID
	git("remote", "set-url", "origin", "https://github.com/acme/b.git")

	out := f.mustView("start")
	for _, want := range []string{id, "Moved work", "github.com/acme/a", "github.com/acme/b", "Restore the previous origin"} {
		if !strings.Contains(out, want) {
			t.Fatalf("start output lacks %q:\n%s", want, out)
		}
	}
	code, body := f.get("/api/index", true)
	var index struct {
		TimelineSessions []viewer.TimelineAPIIndexEntry `json:"timeline_sessions"`
		Errors           []viewer.IngestError           `json:"errors"`
	}
	if code != 200 || json.Unmarshal(body, &index) != nil || len(index.TimelineSessions) != 1 || len(index.Errors) != 1 {
		t.Fatalf("index %d %s", code, body)
	}
	if e := index.Errors[0]; e.Code != "project_identity_changed" || e.Path != repo || !strings.Contains(e.Reason, id) {
		t.Fatalf("index error %+v", e)
	}
	var status struct {
		Errors            int `json:"errors"`
		IdentityConflicts []struct {
			Root   string `json:"root"`
			Reason string `json:"reason"`
		} `json:"identity_conflicts"`
	}
	statusOut := f.mustView("status")
	if err := json.Unmarshal([]byte(statusOut), &status); err != nil || status.Errors != 1 || len(status.IdentityConflicts) != 1 {
		t.Fatalf("status %s: %v", statusOut, err)
	}
	if c := status.IdentityConflicts[0]; c.Root != repo || !strings.Contains(c.Reason, id) || !strings.Contains(c.Reason, "github.com/acme/a") || !strings.Contains(c.Reason, "github.com/acme/b") {
		t.Fatalf("status conflict %+v", c)
	}
	f.mustView("stop")
}

func TestViewServesRegisteredRepositoryEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	f := newViewFixture(t)
	repo := newViewRepo(t)
	if err := os.RemoveAll(filepath.Join(repo, ".git")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/acme/demo.git"}} {
		if out, err := testGitCommand(t, repo, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	agents := "# Repo\n\n## Hive\n\n- Project: Demo Project\n- Base branch: main\n"
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte(agents), 0o600); err != nil {
		t.Fatal(err)
	}
	f.mustView("register", "--dir", repo)
	f.mustView("start")

	// A registered repository starts with no work: only the API publishes.
	code, body := f.get("/api/index", true)
	var index struct {
		ProtocolVersion  int                            `json:"protocol_version"`
		TimelineSessions []viewer.TimelineAPIIndexEntry `json:"timeline_sessions"`
		Errors           []any                          `json:"errors"`
	}
	if code != 200 || json.Unmarshal(body, &index) != nil || index.ProtocolVersion != 3 || len(index.TimelineSessions) != 0 || len(index.Errors) != 0 {
		t.Fatal("a fresh viewer must start with an empty index")
	}
	raw, _ := json.Marshal(viewer.TimelineCreateSessionRequest{SchemaVersion: 3, OperationID: "cli-create", Source: viewer.TimelineSource{ProjectRoot: repo, Host: "codex", NativeSessionID: "cli-v2"}, Title: "Published v2 work", Summary: "Real API path", Tickets: []viewer.TimelineTicketInput{}})
	var out bytes.Buffer
	if err := runViewTimeline([]string{"session", "create", "--state-dir", f.stateDir, "--json", "-"}, &out, bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	var response viewer.TimelineSessionResponse
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.SchemaVersion != 3 || response.Session.ProjectKey != "github.com/acme/demo" || response.Session.ProjectName != "Demo Project" {
		t.Fatal("wrong v3 identity")
	}
	code, body = f.get("/api/index", true)
	if code != 200 || json.Unmarshal(body, &index) != nil || len(index.TimelineSessions) != 1 {
		t.Fatal("publication absent from index")
	}
	f.mustView("stop")
}

func TestViewOpenNeedsARunningServer(t *testing.T) {
	f := newViewFixture(t)
	out := f.mustView("open")
	if len(f.opened) != 0 || len(f.launched) != 0 {
		t.Fatalf("open without a server opened %v / launched %v", f.opened, f.launched)
	}
	if !strings.Contains(out, "not running") {
		t.Fatalf("open output = %q", out)
	}
	f.mustView("start")
	out = f.mustView("open")
	info := f.info()
	if len(f.opened) != 1 {
		t.Fatal("expected one opener call")
	}
	u, err := url.Parse(f.opened[0])
	if err != nil {
		t.Fatal("invalid opener URL")
	}
	code := strings.TrimPrefix(u.Fragment, "code=")
	if !strings.HasPrefix(u.Fragment, "code=") || len(code) != 64 || strings.Contains(f.opened[0], info.Token) {
		t.Fatal("opener must receive only a one-use code")
	}
	if strings.Contains(out, info.Token) || strings.Contains(out, code) {
		t.Fatal("output exposed credentials")
	}
	deps := f.deps()
	deps.open = func(raw string) error { return errors.New(raw) }
	var output bytes.Buffer
	if err := viewOpen(newViewPaths(f.stateDir), &output, deps); err == nil || strings.Contains(err.Error(), "#") || strings.Contains(err.Error(), info.Token) {
		t.Fatal("opener error must not expose credentials")
	}
	f.mustView("stop")
}

func TestViewStopNeverSignalsWithoutAMatchingHealth(t *testing.T) {
	f := newViewFixture(t)
	vdir := filepath.Join(f.stateDir, "viewer")
	if err := viewer.PrepareState(f.stateDir); err != nil {
		t.Fatal(err)
	}
	lock, err := viewer.AcquireLock(filepath.Join(vdir, "server.lock"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	bystander := exec.Command("sleep", "60")
	if err := bystander.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bystander.Process.Kill(); _ = bystander.Wait() })
	data, _ := json.Marshal(serverInfo{PID: bystander.Process.Pid, Port: 1, Token: "token-token-token-token", StateDir: f.stateDir})
	if err := os.WriteFile(f.serverJSON(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = f.view("stop")
	if err == nil || !strings.Contains(err.Error(), fmt.Sprint(bystander.Process.Pid)) {
		t.Fatalf("stop error = %v, want one naming the pid", err)
	}
	if syscall.Kill(bystander.Process.Pid, 0) != nil {
		t.Fatal("stop signalled a process whose health did not answer")
	}
	if _, err := os.Stat(f.serverJSON()); err != nil {
		t.Fatalf("stop removed server.json: %v", err)
	}
}

func TestViewHiveProjectReader(t *testing.T) {
	root := t.TempDir()
	if _, ok := viewHiveProject(root); ok {
		t.Fatal("a repository without AGENTS.md has a project")
	}
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("# x\n\n## Hive\n\n- Base branch: main\n")
	if _, ok := viewHiveProject(root); ok {
		t.Fatal("a section without Project has a project")
	}
	write("# x\n\n## Hive\n\n- Project: demo\n")
	if name, ok := viewHiveProject(root); !ok || name != "demo" {
		t.Fatalf("project = %q, %v", name, ok)
	}
}

func TestViewGitRemoteOnlyAnswersForAGitToplevel(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
	outer, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/acme/outer.git"}} {
		if out, err := testGitCommand(t, outer, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	workspace := filepath.Join(outer, "ws") // not a repository, inside one
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	elsewhere, _ := filepath.EvalSymlinks(t.TempDir()) // not inside any repository
	read := viewGitRemote(newGitRunner())
	if got, err := read(outer); err != nil || got != "https://github.com/acme/outer.git" {
		t.Fatalf("toplevel remote = %q, %v", got, err)
	}
	if got, err := read(workspace); err == nil {
		t.Fatalf("a root inside another repository borrowed its remote: %q", got)
	}
	if got, err := read(elsewhere); err == nil {
		t.Fatalf("a root outside Git has a remote: %q", got)
	}
}

func TestViewHiveProjectReadsAWorkspaceAgentsFileWithoutGit(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("## Hive\n\n- Project: project-g\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if name, ok := viewHiveProject(root); !ok || name != "project-g" {
		t.Fatalf("Project = %q, %v", name, ok)
	}
}

func TestViewRegisterAcceptsAWorkspaceRootWithoutGit(t *testing.T) {
	f := newViewFixture(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, "_support", "workspace", "2026-10-19-x")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	if out := f.mustView("register", "--dir", work); !strings.Contains(out, root) {
		t.Fatalf("register output %q does not name the workspace root %s", out, root)
	}
	if out := f.mustView("register", "--dir", work); !strings.Contains(out, "Already registered") {
		t.Fatalf("second register output = %q", out)
	}
	if _, err := f.view("register", "--dir", t.TempDir()); err == nil || !strings.Contains(err.Error(), "_support/workspace") {
		t.Fatalf("a folder outside both must fail naming both cases, got %v", err)
	}
}

func TestViewHiveProjectReaderRefusesOversizeAndLinks(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "AGENTS.md")
	big := "## Hive\n\n- Project: demo\n" + strings.Repeat("x", hiveFileLimit)
	if err := os.WriteFile(path, []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}
	if name, ok := viewHiveProject(root); ok {
		t.Fatalf("an oversize AGENTS.md was truncated and read: %q", name)
	}
	other := filepath.Join(root, "other.md")
	if err := os.WriteFile(other, []byte("## Hive\n\n- Project: demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, path); err != nil {
		t.Fatal(err)
	}
	if name, ok := viewHiveProject(root); ok {
		t.Fatalf("a symlinked AGENTS.md was read: %q", name)
	}
}

// serve must survive the momentary probe that start, stop and status take on
// server.lock: it retries for a short window instead of exiting.
func TestViewServeRetriesALockHeldMomentarily(t *testing.T) {
	f := newViewFixture(t)
	p := newViewPaths(f.stateDir)
	if err := viewer.PrepareState(f.stateDir); err != nil {
		t.Fatal(err)
	}
	probe, err := viewer.AcquireLock(p.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := defaultViewLauncher([]string{"view", "serve", "--state-dir", f.stateDir, "--port", "0"}, p.log, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.recordLaunch(pid)
	time.Sleep(300 * time.Millisecond) // serve is now retrying
	if err := probe.Release(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if info, err := readServerInfo(p.info); err == nil && viewHealth(info, p) == nil {
			return
		}
		if syscall.Kill(pid, 0) == syscall.ESRCH {
			log, _ := os.ReadFile(p.log)
			t.Fatalf("serve exited instead of waiting for the probe: %s", log)
		}
		if time.Now().After(deadline) {
			t.Fatal("serve never became healthy after the probe released the lock")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestViewStopWaitsLongerThanTheServerShutdown(t *testing.T) {
	if viewStopWait() <= viewShutdownTimeout {
		t.Fatalf("stop waits %s, not longer than the server shutdown %s", viewStopWait(), viewShutdownTimeout)
	}
	// A server whose shutdown runs to its limit (a request that never ends)
	// must still be reported as stopped.
	old := viewShutdownTimeout
	viewShutdownTimeout = 1500 * time.Millisecond
	t.Cleanup(func() { viewShutdownTimeout = old })
	f := newViewFixture(t)
	t.Setenv(viewShutdownTimeoutEnv, viewShutdownTimeout.String())
	f.mustView("start")
	info := f.info()
	conn, err := net.Dial("tcp4", fmt.Sprintf("127.0.0.1:%d", info.Port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// An unfinished request header keeps the connection active.
	fmt.Fprintf(conn, "GET /api/index HTTP/1.1\r\nHost: 127.0.0.1:%d\r\n", info.Port)
	time.Sleep(200 * time.Millisecond)
	start := time.Now()
	if out, err := f.view("stop"); err != nil {
		t.Fatalf("stop: %v\n%s", err, out)
	}
	if took := time.Since(start); took < time.Second {
		t.Fatalf("stop returned in %s; the server shutdown was not held up", took)
	}
}

func TestViewOpenOldServerNeedsRestart(t *testing.T) {
	p := newViewPaths(t.TempDir())
	if err := os.MkdirAll(p.dir, 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := viewer.AcquireLock(p.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			json.NewEncoder(w).Encode(map[string]any{"pid": os.Getpid(), "state_dir": p.state})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	if err := writeServerInfo(p, serverInfo{PID: os.Getpid(), Port: port, Token: "fixture-token-0123456789", StateDir: p.state}); err != nil {
		t.Fatal(err)
	}
	opened := false
	err = viewOpen(p, io.Discard, viewDeps{open: func(string) error { opened = true; return nil }})
	if err == nil || opened {
		t.Fatal("old server must fail without opening")
	}
	for _, command := range []string{"hive view stop", "hive view start", "hive view open"} {
		if !strings.Contains(err.Error(), command) {
			t.Fatalf("missing recovery command %s", command)
		}
	}
}

func TestViewAccessCodeValidatesResponsesWithoutExposingCredentials(t *testing.T) {
	code := strings.Repeat("a", 64)
	token := "fixture-token-0123456789"
	for _, tc := range []struct {
		name   string
		status int
		body   string
		valid  bool
	}{
		{"valid", 200, `{"code":"` + code + `"}`, true},
		{"non hex", 200, `{"code":"` + strings.Repeat("z", 64) + `"}`, false},
		{"short", 200, `{"code":"short"}`, false},
		{"extra field", 200, `{"code":"` + code + `","token":"` + token + `"}`, false},
		{"trailing json", 200, `{"code":"` + code + `"} {}`, false},
		{"oversized", 200, `{"code":"` + code + `"}` + strings.Repeat(" ", 1024), false},
		{"error body", 503, token + code, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.Path != "/api/access-codes" || r.Header.Get("X-Hive-Token") != token || r.Header.Get("Origin") != "http://"+r.Host {
					t.Error("issuance request did not meet access contract")
				}
				body, _ := io.ReadAll(r.Body)
				if len(body) != 0 {
					t.Error("issuance body must be empty")
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			got, err := viewAccessCode(serverInfo{Port: srv.Listener.Addr().(*net.TCPAddr).Port, Token: token})
			if tc.valid {
				if err != nil || got != code {
					t.Fatal("valid code response rejected")
				}
				return
			}
			if err == nil || got != "" {
				t.Fatal("invalid access response accepted")
			}
			if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), code) {
				t.Fatal("response error exposed credentials")
			}
		})
	}
}

func TestViewAccessCodeNeverFollowsRedirect(t *testing.T) {
	targetCalls := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetCalls++ }))
	defer target.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	_, err := viewAccessCode(serverInfo{Port: srv.Listener.Addr().(*net.TCPAddr).Port, Token: "fixture-token-0123456789"})
	if err == nil || targetCalls != 0 {
		t.Fatal("issuance must reject redirects without forwarding credentials")
	}
}

func TestViewIndexRequiresLeanV3Envelope(t *testing.T) {
	for _, body := range []string{`{"projects":[]}`, `{"protocol_version":1,"retention":"manual","ttl_seconds":0,"timeline_sessions":[],"repositories":[],"errors":[]}`, `{"protocol_version":3,"retention":"manual","ttl_seconds":0,"timeline_sessions":[],"repositories":[],"errors":[],"projects":[]}`, `{"protocol_version":3,"retention":"manual","ttl_seconds":0,"timeline_sessions":[],"repositories":[],"errors":[]} {}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Hive-Timeline-Revision", "3")
			w.Write([]byte(body))
		}))
		_, err := viewIndex(serverInfo{Port: server.Listener.Addr().(*net.TCPAddr).Port, Token: "fixture-token"})
		server.Close()
		if err == nil {
			t.Fatal("incompatible index accepted")
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Hive-Timeline-Revision", "3")
		w.Write([]byte(`{"protocol_version":3,"retention":"manual","ttl_seconds":0,"timeline_sessions":[],"repositories":[],"errors":[]}`))
	}))
	defer server.Close()
	index, err := viewIndex(serverInfo{Port: server.Listener.Addr().(*net.TCPAddr).Port, Token: "fixture-token"})
	if err != nil || index.ProtocolVersion != 3 || index.TimelineSessions == nil {
		t.Fatal("valid v2 index rejected", err)
	}
}

// viewTab is a viewer page left open in the browser: it holds the token it
// got by exchanging the one-use code that `hive view open` hands to the
// browser, and reads the index as the page does.
type viewTab struct {
	t      *testing.T
	origin string
	access string // the token the page keeps in sessionStorage
}

func openViewTab(t *testing.T, info serverInfo) *viewTab {
	t.Helper()
	code, err := viewAccessCode(info)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, info.url()+"/api/access-codes/exchange", strings.NewReader(`{"code":"`+code+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", info.url())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var result struct {
		Token string `json:"token"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&result) != nil || result.Token == "" {
		t.Fatalf("the tab could not exchange its code: HTTP %d", resp.StatusCode)
	}
	return &viewTab{t: t, origin: info.url(), access: result.Token}
}

// read returns the status of the tab's next index read.
func (tab *viewTab) read() int {
	tab.t.Helper()
	req, err := http.NewRequest(http.MethodGet, tab.origin+"/api/index?navigation=grouped", nil)
	if err != nil {
		tab.t.Fatal(err)
	}
	req.Header.Set("X-Hive-Token", tab.access)
	req.Header.Set(viewer.TimelineRevisionHeader, viewer.TimelineRevisionValue)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		tab.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestViewRestartKeepsAnOpenTabAuthorized(t *testing.T) {
	f := newViewFixture(t)
	f.mustView("start")
	before := f.info()
	tab := openViewTab(t, before)
	if status := tab.read(); status != http.StatusOK {
		t.Fatalf("the open tab reads %d before the restart", status)
	}
	f.mustView("restart")
	if f.info().PID == before.PID {
		t.Fatal("restart did not start a new server")
	}
	if status := tab.read(); status != http.StatusOK {
		t.Fatalf("the open tab reads %d after the restart, want 200 without a new `hive view open`", status)
	}
	f.mustView("stop")
}

func TestViewRestartKeepsTokenPortAndStateDir(t *testing.T) {
	f := newViewFixture(t)
	var launched [][]string
	deps := f.deps()
	inner := deps.launch
	deps.launch = func(args []string, logPath string, stdin []byte) (int, error) {
		launched = append(launched, args)
		return inner(args, logPath, stdin)
	}
	run := func(args ...string) (string, error) {
		var buf bytes.Buffer
		err := runView(f.args(args...), &buf, deps)
		return buf.String(), err
	}
	if out, err := run("start"); err != nil {
		t.Fatalf("start: %v\n%s", err, out)
	}
	before := f.info()
	out, err := run("restart")
	if err != nil {
		t.Fatalf("restart: %v\n%s", err, out)
	}
	after := f.info()
	if after.PID == before.PID {
		t.Fatal("restart kept the old process")
	}
	if after.Token != before.Token || after.Port != before.Port || after.StateDir != before.StateDir || after.TTL != before.TTL {
		t.Fatalf("restart changed the server: port %d -> %d, state %q -> %q, ttl %q -> %q, same token %v",
			before.Port, after.Port, before.StateDir, after.StateDir, before.TTL, after.TTL, after.Token == before.Token)
	}
	st, err := os.Stat(f.serverJSON())
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("server.json mode after restart = %v, %v", st.Mode(), err)
	}
	if strings.Contains(out, before.Token) {
		t.Fatal("restart printed the token")
	}
	if len(out) > defaultOutputCap {
		t.Fatalf("restart printed %d bytes, over the %d-byte default output cap", len(out), defaultOutputCap)
	}
	if len(launched) != 2 || strings.Contains(strings.Join(launched[1], " "), before.Token) {
		t.Fatalf("restart must launch one server without the token in its arguments (launches: %d)", len(launched))
	}
	log, _ := os.ReadFile(filepath.Join(f.stateDir, "viewer", "server.log"))
	if strings.Contains(string(log), before.Token) {
		t.Fatal("server.log holds the token")
	}
	f.mustView("stop")
}

func TestViewStopThenStartRotatesTheToken(t *testing.T) {
	f := newViewFixture(t)
	f.mustView("start")
	before := f.info()
	tab := openViewTab(t, before)
	f.mustView("stop")
	f.mustView("start", "--port", fmt.Sprint(before.Port))
	if f.info().Token == before.Token {
		t.Fatal("stop and start kept the token")
	}
	if status := tab.read(); status != http.StatusForbidden {
		t.Fatalf("the old token reads %d after stop and start, want 403", status)
	}
	f.mustView("stop")
}

func TestViewRestartWithoutAServerStartsNothing(t *testing.T) {
	f := newViewFixture(t)
	deps := f.deps()
	deps.launch = func([]string, string, []byte) (int, error) {
		t.Fatal("restart launched a server while none was running")
		return 0, nil
	}
	var out bytes.Buffer
	if err := runView(f.args("restart"), &out, deps); err != nil {
		t.Fatalf("restart without a server: %v", err)
	}
	if !strings.Contains(out.String(), "not running") {
		t.Fatalf("restart output = %q", out.String())
	}
}

func TestViewRestartRefusesWithoutAMatchingServer(t *testing.T) {
	bystanderInfo := func(pid int, stateDir string) []byte {
		hexRun := strings.Repeat("a", 64)
		data, _ := json.Marshal(serverInfo{PID: pid, Port: 1, Token: hexRun, StateDir: stateDir})
		return data
	}
	for _, tc := range []struct {
		name string
		info func(pid int, stateDir string) []byte
	}{
		{"missing", nil},
		{"unreadable", func(int, string) []byte { return []byte("{not json") }},
		{"another process", bystanderInfo},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shortViewStopWait(t)
			shortViewStartWait(t)
			f := newViewFixture(t)
			if err := viewer.PrepareState(f.stateDir); err != nil {
				t.Fatal(err)
			}
			lock, err := viewer.AcquireLock(filepath.Join(f.stateDir, "viewer", "server.lock"), false)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Release()
			bystander := exec.Command("sleep", "60")
			if err := bystander.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = bystander.Process.Kill(); _ = bystander.Wait() })
			if tc.info != nil {
				if err := os.WriteFile(f.serverJSON(), tc.info(bystander.Process.Pid, f.stateDir), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			deps := f.deps()
			deps.launch = func([]string, string, []byte) (int, error) {
				t.Fatal("restart launched a server after refusing")
				return 0, nil
			}
			var out bytes.Buffer
			err = runView(f.args("restart"), &out, deps)
			if err == nil || !strings.Contains(err.Error(), "nothing was stopped") {
				t.Fatalf("restart error = %v", err)
			}
			if syscall.Kill(bystander.Process.Pid, 0) != nil {
				t.Fatal("restart signalled a process whose health did not answer")
			}
		})
	}
}

func TestViewRestartFailsWhenThePortIsTaken(t *testing.T) {
	f := newViewFixture(t)
	f.mustView("start")
	before := f.info()
	deps := f.deps()
	inner := deps.launch
	var taken net.Listener
	deps.launch = func(args []string, logPath string, stdin []byte) (int, error) {
		ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", before.Port))
		if err != nil {
			t.Fatalf("the test could not take port %d: %v", before.Port, err)
		}
		taken = ln
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				conn.Close()
			}
		}()
		return inner(args, logPath, stdin)
	}
	t.Cleanup(func() {
		if taken != nil {
			taken.Close()
		}
	})
	var out bytes.Buffer
	err := runView(f.args("restart"), &out, deps)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("port %d", before.Port)) || !strings.Contains(err.Error(), "lost access") {
		t.Fatalf("restart over a taken port: %v", err)
	}
	if strings.Contains(err.Error(), before.Token) || strings.Contains(out.String(), before.Token) {
		t.Fatal("the restart error or output holds the token")
	}
	log, _ := os.ReadFile(filepath.Join(f.stateDir, "viewer", "server.log"))
	if strings.Contains(string(log), before.Token) {
		t.Fatal("server.log holds the token")
	}
	if info, err := readServerInfo(f.serverJSON()); err == nil {
		t.Fatalf("a viewer runs after the failed restart, on port %d", info.Port)
	}
}

func TestViewRestartReportsSuccessWhenAnotherRestartWon(t *testing.T) {
	f := newViewFixture(t)
	f.mustView("start")
	before := f.info()
	deps := f.deps()
	inner := deps.launch
	first := true
	deps.launch = func(args []string, logPath string, stdin []byte) (int, error) {
		if first {
			// A concurrent restart launches its server first and wins the lock.
			first = false
			winner, err := inner(args, logPath, stdin)
			if err != nil {
				return winner, err
			}
			if _, err := waitViewReady(newViewPaths(f.stateDir), winner); err != nil {
				t.Fatalf("the concurrent restart did not come up: %v", err)
			}
		}
		return inner(args, logPath, stdin)
	}
	var out bytes.Buffer
	if err := runView(f.args("restart"), &out, deps); err != nil {
		t.Fatalf("restart that lost to a concurrent one: %v", err)
	}
	if !strings.Contains(out.String(), "keep their access") || strings.Contains(out.String(), "lost access") {
		t.Fatalf("restart output = %q", out.String())
	}
	after := f.info()
	if after.PID == before.PID || after.Token != before.Token || after.Port != before.Port {
		t.Fatal("the running viewer does not keep the port and token")
	}
	f.mustView("stop")
}

func TestViewServeRejectsAnInvalidStdinTokenWithoutRepeatingIt(t *testing.T) {
	for _, input := range []string{"", "not-a-token", strings.Repeat("A", 64), strings.Repeat("a", 65), strings.Repeat("a", 63) + "\n"} {
		_, err := readViewToken(strings.NewReader(input))
		if err == nil {
			t.Fatalf("token %q accepted", input)
		}
		if input != "" && strings.Contains(err.Error(), strings.TrimSpace(input)) {
			t.Fatal("the error repeats the input")
		}
	}
	wellFormed := strings.Repeat("0123456789abcdef", 4)
	if got, err := readViewToken(strings.NewReader(wellFormed + "\n")); err != nil || got != wellFormed {
		t.Fatalf("valid token read as %v", err)
	}
}

// The overlap this guards (the old server still in a store write while the
// next one starts) cannot be produced on demand: it needs SIGTERM to land in
// the Startup or maintenance pass. The test pins the order serve relies on:
// the wait ends only when the store loop has ended, or at the shutdown bound.
func TestAwaitViewStoreWaitsForTheStoreLoop(t *testing.T) {
	runDone := make(chan error, 1)
	go func() {
		time.Sleep(150 * time.Millisecond)
		runDone <- nil
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	began := time.Now()
	if err := awaitViewStore(ctx, runDone); err != nil {
		t.Fatalf("await: %v", err)
	}
	if waited := time.Since(began); waited < 150*time.Millisecond {
		t.Fatalf("returned after %s, before the store loop ended", waited)
	}

	stuck, cancelStuck := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelStuck()
	err := awaitViewStore(stuck, make(chan error))
	if err == nil || !strings.Contains(err.Error(), "shutdown timeout") {
		t.Fatalf("a loop that never ends must give up at the bound, got %v", err)
	}

	if err := awaitViewStore(ctx, nil); err != nil {
		t.Fatalf("a loop that already ended needs no wait, got %v", err)
	}
}

// exitedViewPID returns the PID of a process that has exited and been reaped.
func exitedViewPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

func TestViewStopServerReportsAReplacementOnceTheOldPidIsGone(t *testing.T) {
	f := newViewFixture(t)
	p := newViewPaths(f.stateDir)
	if err := viewer.PrepareState(p.state); err != nil {
		t.Fatal(err)
	}
	rival, err := viewer.AcquireLock(p.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	defer rival.Release()
	began := time.Now()
	err = stopViewServer(p, serverInfo{PID: exitedViewPID(t)})
	if !errors.Is(err, errViewServerReplaced) {
		t.Fatalf("stop with the old pid gone and the lock held by another process = %v", err)
	}
	if waited := time.Since(began); waited >= viewStopWait() {
		t.Fatalf("waited %s, the whole stop wait, before seeing the replacement", waited)
	}
}

func TestViewRestartWaitsForAReplacementStillStarting(t *testing.T) {
	slowViewLaunches(t)
	f := newViewFixture(t)
	f.mustView("start")
	before := f.info()
	f.mustView("stop")
	p := newViewPaths(f.stateDir)
	launched := make(chan error, 1)
	f.launchers.Go(func() {
		// The replacement comes up after the stop wait of a short restart.
		time.Sleep(500 * time.Millisecond)
		_, err := f.deps().launch([]string{"view", "serve", "--state-dir", f.stateDir, "--port", fmt.Sprint(before.Port), "--token-stdin"}, p.log, []byte(before.Token+"\n"))
		launched <- err
	})
	var out bytes.Buffer
	replaced := fmt.Errorf("pid %d exited, but %w", before.PID, errViewServerReplaced)
	if launch, err := viewRestartStopFailed(p, &out, before, replaced); launch || err != nil {
		t.Fatalf("restart replaced by a server still starting: launch %v, %v", launch, err)
	}
	if err := <-launched; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "keep their access") {
		t.Fatalf("output = %q", out.String())
	}
	if after := f.info(); after.Token != before.Token || after.Port != before.Port {
		t.Fatal("the replacement does not keep the port and token")
	}

	rotated := before
	otherHex := strings.Repeat("0", 64)
	rotated.Token = otherHex
	if _, err := viewRestartStopFailed(p, &out, rotated, replaced); err == nil || !strings.Contains(err.Error(), "lost access") {
		t.Fatalf("a replacement with another token must report lost access, got %v", err)
	}
	f.mustView("stop")
}

func TestViewStopServerToleratesAServerThatAlreadyExited(t *testing.T) {
	f := newViewFixture(t)
	p := newViewPaths(f.stateDir)
	if err := viewer.PrepareState(p.state); err != nil {
		t.Fatal(err)
	}
	// Its health matched, then a concurrent stop or restart ended it before
	// this SIGTERM: the free lock, not the signal, says it stopped.
	if err := stopViewServer(p, serverInfo{PID: exitedViewPID(t)}); err != nil {
		t.Fatalf("stop of a server that already exited = %v", err)
	}
}

func TestViewServeRefusesATerminalForTheStdinToken(t *testing.T) {
	// /dev/null is a character device, as a terminal is.
	device, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	if _, err := readViewTokenPipe(device); err == nil || !strings.Contains(err.Error(), "character device") {
		t.Fatalf("token read from a character device = %v", err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	wellFormed := strings.Repeat("0123456789abcdef", 4)
	if _, err := w.WriteString(wellFormed + "\n"); err != nil {
		t.Fatal(err)
	}
	w.Close()
	if got, err := readViewTokenPipe(r); err != nil || got != wellFormed {
		t.Fatalf("token read from a pipe: %v", err)
	}
}

func TestAwaitViewStorePrefersTheStoreResultOverTheBound(t *testing.T) {
	ended, cancel := context.WithCancel(context.Background())
	cancel()
	loopErr := errors.New("store loop error")
	for range 50 {
		runDone := make(chan error, 1)
		runDone <- loopErr
		if err := awaitViewStore(ended, runDone); !errors.Is(err, loopErr) {
			t.Fatalf("a store loop that already ended lost to the expired bound: %v", err)
		}
	}
}

func TestViewRestartLaunchesItsOwnServerWhenTheReplacementLeaves(t *testing.T) {
	f := newViewFixture(t)
	p := newViewPaths(f.stateDir)
	if err := viewer.PrepareState(p.state); err != nil {
		t.Fatal(err)
	}
	rival, err := viewer.AcquireLock(p.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		// The concurrent restart's server fails in Startup and frees the lock.
		time.Sleep(300 * time.Millisecond)
		rival.Release()
	}()
	zeroHex := strings.Repeat("0", 64)
	old := serverInfo{PID: exitedViewPID(t), Port: 1}
	old.Token = zeroHex
	began := time.Now()
	launch, err := viewRestartStopFailed(p, io.Discard, old, fmt.Errorf("pid %d exited, but %w", old.PID, errViewServerReplaced))
	if !launch || err != nil {
		t.Fatalf("a freed lock must send restart to its own launch: launch %v, %v", launch, err)
	}
	if waited := time.Since(began); waited > 5*time.Second {
		t.Fatalf("waited %s for a replacement that had left", waited)
	}
}

func TestViewRestartAdoptsAServerAfterAStopTimeout(t *testing.T) {
	f := newViewFixture(t)
	f.mustView("start")
	running := f.info()
	old := running
	old.PID = exitedViewPID(t)
	var out bytes.Buffer
	launch, err := viewRestartStopFailed(newViewPaths(f.stateDir), &out, old, errors.New("pid did not release the server lock"))
	if launch || err != nil || !strings.Contains(out.String(), "keep their access") {
		t.Fatalf("a matching server after a stop timeout: launch %v, %v, %q", launch, err, out.String())
	}
	f.mustView("stop")
}

func TestViewRestartLostWaitsForAServerStillStarting(t *testing.T) {
	slowViewLaunches(t)
	f := newViewFixture(t)
	f.mustView("start")
	before := f.info()
	f.mustView("stop")
	p := newViewPaths(f.stateDir)
	rival, err := viewer.AcquireLock(p.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	launched := make(chan error, 1)
	f.launchers.Go(func() {
		// A concurrent restart's server holds the lock through its Startup pass.
		time.Sleep(500 * time.Millisecond)
		rival.Release()
		_, err := f.deps().launch([]string{"view", "serve", "--state-dir", f.stateDir, "--port", fmt.Sprint(before.Port), "--token-stdin"}, p.log, []byte(before.Token+"\n"))
		launched <- err
	})
	var out bytes.Buffer
	if err := viewRestartLost(p, &out, before, 0, errors.New("own server lost the lock")); err != nil {
		t.Fatalf("restart whose rival was still starting: %v", err)
	}
	if err := <-launched; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "keep their access") {
		t.Fatalf("output = %q", out.String())
	}
	f.mustView("stop")
}

// slowViewLaunches lets a test launch a server some time after the lock is
// free without awaitViewReplacement reading that gap as a freed lock.
func slowViewLaunches(t *testing.T) {
	t.Helper()
	saved := viewReplacementFreeWindow
	viewReplacementFreeWindow = 30 * time.Second
	t.Cleanup(func() { viewReplacementFreeWindow = saved })
}

func TestViewRestartWaitsAfterAStopTimeoutOnceTheOldPidIsGone(t *testing.T) {
	f := newViewFixture(t)
	p := newViewPaths(f.stateDir)
	if err := viewer.PrepareState(p.state); err != nil {
		t.Fatal(err)
	}
	rival, err := viewer.AcquireLock(p.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		// The holder that outlasted the stop wait exits without serving.
		time.Sleep(300 * time.Millisecond)
		rival.Release()
	}()
	old := serverInfo{PID: exitedViewPID(t), Port: 1}
	launch, err := viewRestartStopFailed(p, io.Discard, old, errors.New("pid did not release the server lock"))
	if !launch || err != nil {
		t.Fatalf("a stop timeout after the old pid exited: launch %v, %v", launch, err)
	}

	stuck := serverInfo{PID: os.Getpid(), Port: 1}
	if _, err := viewRestartStopFailed(p, io.Discard, stuck, errors.New("pid did not release the server lock")); err == nil || !strings.Contains(err.Error(), "lose access once it exits") {
		t.Fatalf("a server still running past the stop wait must say tabs lose access when it exits, got %v", err)
	}
}

// shortViewStopWait shortens the stop wait, which restart also spends reading
// a server that does not answer before it refuses.
func shortViewStopWait(t *testing.T) {
	t.Helper()
	saved := viewShutdownTimeout
	viewShutdownTimeout = 100 * time.Millisecond
	t.Cleanup(func() { viewShutdownTimeout = saved })
}

// shortViewStartWait shortens start's wait for its server, which restart also
// spends while the lock is held and no server has written server.json.
func shortViewStartWait(t *testing.T) {
	t.Helper()
	saved := viewStartTimeout
	viewStartTimeout = time.Second
	t.Cleanup(func() { viewStartTimeout = saved })
}

func TestViewRestartWaitsForAServerInTransition(t *testing.T) {
	f := newViewFixture(t)
	f.mustView("start")
	running := f.info()
	// A concurrent restart is between servers: server.json does not yet name
	// the server that answers.
	transient := running
	transient.PID = exitedViewPID(t)
	data, err := json.Marshal(transient)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.serverJSON(), data, 0o600); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(400 * time.Millisecond)
		settled, _ := json.Marshal(running)
		_ = os.WriteFile(f.serverJSON(), settled, 0o600)
	}()
	var out bytes.Buffer
	if err := runView(f.args("restart"), &out, f.deps()); err != nil {
		t.Fatalf("restart during another restart's transition: %v", err)
	}
	if after := f.info(); after.PID == running.PID || after.Token != running.Token || after.Port != running.Port {
		t.Fatal("restart did not restart the server with its port and token")
	}
	f.mustView("stop")
}

// launchViewServer starts a server with info's port and token after delay,
// as a concurrent restart's launch does.
func launchViewServer(f *viewFixture, info serverInfo, delay time.Duration) <-chan error {
	launched := make(chan error, 1)
	f.launchers.Go(func() {
		time.Sleep(delay)
		_, err := f.deps().launch([]string{"view", "serve", "--state-dir", f.stateDir, "--port", fmt.Sprint(info.Port), "--token-stdin"}, newViewPaths(f.stateDir).log, []byte(info.Token+"\n"))
		launched <- err
	})
	return launched
}

func TestViewRestartWaitsOutTheGapBetweenAnotherRestartsServers(t *testing.T) {
	slowViewLaunches(t)
	f := newViewFixture(t)
	f.mustView("start")
	before := f.info()
	f.mustView("stop")
	// Another restart has stopped the server and its child has not yet taken
	// the lock.
	launched := launchViewServer(f, before, 300*time.Millisecond)
	var out bytes.Buffer
	if err := runView(f.args("restart"), &out, f.deps()); err != nil {
		t.Fatalf("restart in another restart's gap: %v", err)
	}
	if err := <-launched; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "keep their access") {
		t.Fatalf("restart in another restart's gap reported %q", out.String())
	}
	f.mustView("stop")
}

func TestViewRestartWaitsForAServerStillInStartup(t *testing.T) {
	slowViewLaunches(t)
	shortViewStopWait(t)
	f := newViewFixture(t)
	f.mustView("start")
	before := f.info()
	f.mustView("stop")
	p := newViewPaths(f.stateDir)
	rival, err := viewer.AcquireLock(p.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	// The new server holds the lock through a Startup pass longer than the
	// stop wait before it writes server.json.
	delay := viewStopWait() + 500*time.Millisecond
	f.launchers.Go(func() {
		time.Sleep(delay)
		rival.Release()
	})
	launched := launchViewServer(f, before, delay)
	var out bytes.Buffer
	if err := runView(f.args("restart"), &out, f.deps()); err != nil {
		t.Fatalf("restart while another server was in Startup: %v", err)
	}
	if err := <-launched; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "keep their access") {
		t.Fatalf("output = %q", out.String())
	}
	f.mustView("stop")
}

// fakeShutdown is how a fakeViewer answers POST /api/shutdown.
type fakeShutdown int

const (
	fakeAccepts         fakeShutdown = iota // 202, then frees server.lock
	fakeConflicts                           // 409: another server took the port
	fakeForbids                             // 403
	fakeDrops                               // closes the connection without an answer
	fakeRedirects                           // 307 to a path that would accept
	fakeLacksShutdown                       // an older viewer: no capability; frees server.lock once the bystander exits
	fakeHealthRedirects                     // health answers 307 to a path that would match; shutdown accepts
)

// fakeViewer answers on 127.0.0.1 as the viewer of a state directory would,
// with server.json naming a bystander process: its pid stands for the pid of
// a viewer that exited and was reused by another process of the same user.
type fakeViewer struct {
	t         *testing.T
	p         viewPaths
	mode      fakeShutdown
	info      serverInfo
	healthPID int
	exited    chan struct{} // closed when the bystander exits
	release   func()

	mu         sync.Mutex
	shutdowns  []fakeShutdownRequest
	redirected bool
}

type fakeShutdownRequest struct {
	pid        int
	origin     string
	authorized bool
}

func newFakeViewer(t *testing.T, state string, mode fakeShutdown) *fakeViewer {
	t.Helper()
	p := newViewPaths(state)
	if err := viewer.PrepareState(state); err != nil {
		t.Fatal(err)
	}
	lock, err := viewer.AcquireLock(p.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() { once.Do(func() { _ = lock.Release() }) }
	t.Cleanup(release)
	bystander := exec.Command("sleep", "60")
	if err := bystander.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() { _ = bystander.Wait(); close(exited) }()
	t.Cleanup(func() { _ = bystander.Process.Kill(); <-exited })
	fv := &fakeViewer{t: t, p: p, mode: mode, healthPID: bystander.Process.Pid, exited: exited, release: release}
	srv := httptest.NewServer(http.HandlerFunc(fv.serve))
	t.Cleanup(srv.Close)
	fakeToken := strings.Repeat("ab", 32)
	fv.info = serverInfo{PID: bystander.Process.Pid, Port: srv.Listener.Addr().(*net.TCPAddr).Port, Token: fakeToken, StateDir: state}
	if err := writeServerInfo(p, fv.info); err != nil {
		t.Fatal(err)
	}
	if mode == fakeLacksShutdown {
		go func() { <-exited; release() }()
	}
	return fv
}

func (fv *fakeViewer) serve(w http.ResponseWriter, r *http.Request) {
	withToken := r.Header.Get("X-Hive-Token") == fv.info.Token
	if !withToken && r.URL.Path != "/api/shutdown" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	switch r.URL.Path {
	case "/api/health":
		if fv.mode == fakeHealthRedirects {
			http.Redirect(w, r, "/api/health-elsewhere", http.StatusTemporaryRedirect)
			return
		}
		fallthrough
	case "/api/health-elsewhere":
		if r.URL.Path == "/api/health-elsewhere" {
			fv.mu.Lock()
			fv.redirected = true
			fv.mu.Unlock()
		}
		capabilities := []string{"local_actions_cli", "host_events", "shutdown"}
		if fv.mode == fakeLacksShutdown {
			capabilities = capabilities[:2]
		}
		fv.mu.Lock()
		pid := fv.healthPID
		fv.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"pid": pid, "state_dir": fv.p.state, "capabilities": capabilities})
	case "/api/shutdown":
		if fv.mode == fakeLacksShutdown {
			http.NotFound(w, r)
			return
		}
		var body struct {
			PID int `json:"pid"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		fv.mu.Lock()
		fv.shutdowns = append(fv.shutdowns, fakeShutdownRequest{pid: body.PID, origin: r.Header.Get("Origin"), authorized: withToken})
		fv.mu.Unlock()
		if !withToken {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		switch fv.mode {
		case fakeAccepts, fakeHealthRedirects:
			w.WriteHeader(http.StatusAccepted)
			fv.release()
		case fakeConflicts:
			http.Error(w, "this server has another pid", http.StatusConflict)
		case fakeForbids:
			http.Error(w, "forbidden", http.StatusForbidden)
		case fakeDrops:
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			}
		case fakeRedirects:
			http.Redirect(w, r, "/api/shutdown-elsewhere", http.StatusTemporaryRedirect)
		}
	case "/api/shutdown-elsewhere":
		fv.mu.Lock()
		fv.redirected = true
		fv.mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		fv.release()
	default:
		http.NotFound(w, r)
	}
}

// requireAlive fails when the bystander exited, which only a signal from the
// command under test can cause.
func (fv *fakeViewer) requireAlive() {
	fv.t.Helper()
	select {
	case <-fv.exited:
		fv.t.Fatalf("pid %d from server.json was signalled, though another process may hold it", fv.info.PID)
	case <-time.After(300 * time.Millisecond):
	}
}

func (fv *fakeViewer) requests() []fakeShutdownRequest {
	fv.mu.Lock()
	defer fv.mu.Unlock()
	return slices.Clone(fv.shutdowns)
}

func TestViewStopAsksTheServerToShutDownInsteadOfSignalling(t *testing.T) {
	f := newViewFixture(t)
	fv := newFakeViewer(t, f.stateDir, fakeAccepts)
	out, err := f.view("stop")
	if err != nil || !strings.Contains(out, "The viewer stopped.") {
		t.Fatalf("stop = %q, %v", out, err)
	}
	fv.requireAlive()
	if got := fv.requests(); len(got) != 1 || got[0].pid != fv.info.PID || got[0].origin != "" || !got[0].authorized {
		t.Fatalf("shutdown requests = %+v, want one with pid %d, the token and no Origin", got, fv.info.PID)
	}
	if _, err := os.Stat(f.serverJSON()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("server.json after stop: %v", err)
	}
}

func TestViewStopNeverSignalsWhenTheShutdownRequestFails(t *testing.T) {
	shortViewStopWait(t)
	for _, c := range []struct {
		name     string
		mode     fakeShutdown
		replaced bool
	}{
		{"another server answers 409", fakeConflicts, true},
		{"the server refuses with 403", fakeForbids, false},
		{"the connection drops", fakeDrops, false},
		{"the server redirects", fakeRedirects, false},
		{"health redirects", fakeHealthRedirects, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newViewFixture(t)
			fv := newFakeViewer(t, f.stateDir, c.mode)
			_, err := f.view("stop")
			if err == nil {
				t.Fatal("stop succeeded though the server did not accept the shutdown")
			}
			if errors.Is(err, errViewServerReplaced) != c.replaced {
				t.Fatalf("stop error %v: replaced = %v, want %v", err, !c.replaced, c.replaced)
			}
			if strings.Contains(err.Error(), fv.info.Token) {
				t.Fatal("the error repeats the token")
			}
			fv.requireAlive()
			fv.mu.Lock()
			redirected := fv.redirected
			fv.mu.Unlock()
			if redirected {
				t.Fatal("stop followed a redirect with the token")
			}
		})
	}
}

func TestViewStopServerNeverSignalsAPidWhoseHealthNoLongerMatches(t *testing.T) {
	shortViewStopWait(t)
	f := newViewFixture(t)
	fv := newFakeViewer(t, f.stateDir, fakeAccepts)
	// The viewer that server.json names exited after the caller's health
	// matched, and a server for another pid answers on its port now.
	other := exitedViewPID(t)
	fv.mu.Lock()
	fv.healthPID = other
	fv.mu.Unlock()
	err := stopViewServer(fv.p, fv.info)
	if err == nil || !strings.Contains(err.Error(), "no shutdown request or signal was sent") {
		t.Fatalf("stop with a health that no longer matches = %v, want an error saying nothing was sent", err)
	}
	fv.requireAlive()
	if got := fv.requests(); len(got) != 0 {
		t.Fatalf("stop asked a server that did not match server.json to shut down: %+v", got)
	}
}

func TestViewStopSignalsAnOlderServerWithoutTheShutdownCapability(t *testing.T) {
	f := newViewFixture(t)
	fv := newFakeViewer(t, f.stateDir, fakeLacksShutdown)
	if out, err := f.view("stop"); err != nil || !strings.Contains(out, "The viewer stopped.") {
		t.Fatalf("stop of an older server = %q, %v", out, err)
	}
	select {
	case <-fv.exited:
	case <-time.After(viewStopWait()):
		t.Fatal("an older server without the shutdown capability was not signalled")
	}
	if got := fv.requests(); len(got) != 0 {
		t.Fatalf("stop sent a shutdown request to a server that did not announce it: %+v", got)
	}
}

func TestViewServeShutsDownOnAnAuthorizedRequest(t *testing.T) {
	f := newViewFixture(t)
	f.mustView("start")
	info := f.info()
	code, body := f.get("/api/health", true)
	var h struct {
		Capabilities []string `json:"capabilities"`
	}
	if err := json.Unmarshal(body, &h); code != http.StatusOK || err != nil || !slices.Contains(h.Capabilities, "shutdown") {
		t.Fatalf("health = %d %s, want the shutdown capability", code, body)
	}
	req, err := http.NewRequest(http.MethodPost, info.url()+"/api/shutdown", strings.NewReader(fmt.Sprintf(`{"pid":%d}`, info.PID)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Hive-Token", info.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		t.Fatalf("shutdown = %d", resp.StatusCode)
	}
	p := newViewPaths(f.stateDir)
	for deadline := time.Now().Add(viewStopWait()); ; time.Sleep(viewPollStep) {
		held, err := viewLockHeld(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, statErr := os.Stat(p.info); !held && errors.Is(statErr, os.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the server did not stop after an authorized shutdown request")
		}
	}
}

func TestViewRestartRefusedByTheViewerSaysItKeepsRunning(t *testing.T) {
	f := newViewFixture(t)
	fv := newFakeViewer(t, f.stateDir, fakeForbids)
	_, err := f.view("restart")
	if err == nil || strings.Contains(err.Error(), "once it exits") || !strings.Contains(err.Error(), "keeps running") {
		t.Fatalf("restart refused by the viewer = %v, want an error saying it keeps running", err)
	}
	fv.requireAlive()
	if len(f.launched) != 0 {
		t.Fatal("restart launched a server though the viewer refused to stop")
	}
}
