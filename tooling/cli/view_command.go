package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/version"
	"tricell-hive/tooling/viewer"
)

// The viewer server (`hive view`) is a long-lived local process owned by the
// user: start, stop and status manage it through <state>/viewer/server.lock
// (held by the one running server) and server.json (how to reach it). The
// state itself lives in tooling/viewer; this file is the command line around
// it and injects the readers that need cli helpers.

// viewStartTimeout bounds how long start waits for its own server to answer.
// Startup reads every stored work, so a viewer with dozens of works can take
// several seconds; a shorter bound killed a healthy server. It is a variable
// only so tests can shorten it.
var viewStartTimeout = 60 * time.Second

const (
	viewHealthLimit = 2 * time.Second
	viewPollStep    = 50 * time.Millisecond
	viewInfoLimit   = 64 << 10

	// viewTestServeEnv makes the test binary run as the server (see TestMain).
	// Only while it is set does `serve` read viewPollIntervalEnv, so the poll
	// interval is not a user-facing setting.
	viewTestServeEnv       = "HIVE_VIEW_TEST_SERVE"
	viewPollIntervalEnv    = "HIVE_VIEW_POLL_INTERVAL"
	viewShutdownTimeoutEnv = "HIVE_VIEW_SHUTDOWN_TIMEOUT"
)

const (
	viewStopGrace      = 3 * time.Second // stop waits this long beyond the server's shutdown
	viewLockRetryLimit = time.Second     // serve waits this long for a momentary probe of server.lock
)

// viewShutdownTimeout is how long serve lets active requests finish after a
// signal. It is a variable only so tests can shorten it.
var viewShutdownTimeout = 5 * time.Second

// viewStopWait is how long stop waits for the lock after the shutdown request
// or SIGTERM: the whole server shutdown plus a margin for the process to exit.
func viewStopWait() time.Duration { return viewShutdownTimeout + viewStopGrace }

// viewLauncher starts the detached server process with the given arguments
// (after the executable), stdin as its standard input when not nil and its
// output going to logPath, and returns its PID.
type viewLauncher func(args []string, logPath string, stdin []byte) (int, error)

// viewOpener opens a URL with the system opener.
type viewOpener func(url string) error

// viewDeps are the effects of `hive view` that tests replace.
type viewDeps struct {
	launch viewLauncher
	open   viewOpener
}

func realViewDeps() viewDeps {
	return viewDeps{launch: defaultViewLauncher, open: defaultViewOpener}
}

// serverInfo is <state>/viewer/server.json (mode 0600).
type serverInfo struct {
	PID      int    `json:"pid"`
	Port     int    `json:"port"`
	Version  string `json:"version"`
	Token    string `json:"token"`
	TTL      string `json:"ttl"`
	StateDir string `json:"state_dir"`
	Started  string `json:"started"`
	Revision string `json:"revision,omitempty"`
	Modified bool   `json:"modified,omitempty"`
}

func (i serverInfo) url() string { return fmt.Sprintf("http://127.0.0.1:%d", i.Port) }

// viewPaths are the files of one state directory that the commands share.
type viewPaths struct{ state, dir, lock, info, log string }

func newViewPaths(state string) viewPaths {
	dir := filepath.Join(state, "viewer")
	return viewPaths{
		state: state,
		dir:   dir,
		lock:  filepath.Join(dir, "server.lock"),
		info:  filepath.Join(dir, "server.json"),
		log:   filepath.Join(dir, "server.log"),
	}
}

// viewFlags are the flags beyond --home and --state-dir; each subcommand
// registers the ones it accepts.
type viewFlags struct {
	port       int
	portSet    bool // --port was given, so a busy port is an error
	tokenStdin bool
	dir        string
	sessionID  string
	eventID    string
}

func runView(args []string, w io.Writer, deps viewDeps) error {
	if len(args) > 0 && args[0] == "work" {
		return runViewWork(args[1:], w, os.Stdin)
	}
	if len(args) > 0 && isTimelineViewCommand(args[0]) {
		return runViewTimeline(args, w, os.Stdin)
	}
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help") {
		printViewHelp(w)
		fmt.Fprintln(w, "  work          On-demand publication and semantic work operations; use work contract")
		return nil
	}
	if len(args) == 0 {
		return errors.New("view requires start, stop, restart, status, open, register or serve")
	}
	sub, rest := args[0], args[1:]
	fs := flag.NewFlagSet("view "+sub, flag.ContinueOnError)
	var f viewFlags
	switch sub {
	case "start", "serve":
		fs.IntVar(&f.port, "port", viewDefaultPort, "TCP port on 127.0.0.1; 0 picks a free port")
		if sub == "serve" {
			fs.BoolVar(&f.tokenStdin, "token-stdin", false, "read the access token from standard input instead of issuing a new one (used by restart)")
		}
	case "register":
		fs.StringVar(&f.dir, "dir", "", "directory inside the repository to register (default: the current directory)")
	case "status":
	case "open":
		fs.StringVar(&f.sessionID, "session-id", "", "target an API viewer session")
		fs.StringVar(&f.eventID, "event-id", "", "target an event within --session-id")
	case "stop", "restart":
	default:
		return fmt.Errorf("unknown view subcommand %q", sub)
	}
	o, ok, err := readOnlyOptions(fs, rest)
	if !ok {
		return err
	}
	fs.Visit(func(fl *flag.Flag) {
		if fl.Name == "port" {
			f.portSet = true
		}
	})
	_, state, err := management.NormalizeOptions(o)
	if err != nil {
		return err
	}
	if state, err = filepath.Abs(state); err != nil {
		return err
	}
	p := newViewPaths(state)
	switch sub {
	case "start":
		return viewStart(p, f, w, deps)
	case "serve":
		return viewServe(p, f, w)
	case "stop":
		return viewStop(p, w)
	case "restart":
		return viewRestart(p, w, deps)
	case "status":
		return viewStatus(p, w)
	case "open":
		if f.sessionID != "" || f.eventID != "" {
			return viewOpenTimelineTarget(p, w, deps, f.sessionID, f.eventID)
		}
		return viewOpen(p, w, deps)
	default:
		return viewRegister(p, f, w)
	}
}

// viewDefaultPort spells HIVE on a phone keypad.
const viewDefaultPort = 4483

// listenView binds the port. A port is busy when the bind fails with
// EADDRINUSE or when a connection to it answers: on macOS a 127.0.0.1 bind
// succeeds over another program listening on the wildcard address and would
// shadow it. A busy --port fails; a busy default falls back to a free port.
func listenView(f viewFlags, w io.Writer) (net.Listener, error) {
	if f.port != 0 {
		addr := net.JoinHostPort("127.0.0.1", fmt.Sprint(f.port))
		if conn, err := net.DialTimeout("tcp4", addr, viewHealthLimit); err == nil {
			conn.Close()
		} else if ln, err := viewer.Listen(f.port); !errors.Is(err, syscall.EADDRINUSE) {
			return ln, err
		}
		if f.portSet {
			return nil, fmt.Errorf("port %d is busy", f.port)
		}
		fmt.Fprintf(w, "port %d is busy; listening on a free port\n", f.port)
	}
	return viewer.Listen(0)
}

func checkViewPort(port int) error {
	if port < 0 || port > 65535 {
		return fmt.Errorf("invalid --port %d", port)
	}
	return nil
}

// viewLockHeld reports whether a server owns the state directory. It never
// creates the lock file: no file means no server.
func viewLockHeld(p viewPaths) (bool, error) {
	if _, err := os.Stat(p.lock); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	lock, err := viewer.AcquireLock(p.lock, false)
	switch {
	case errors.Is(err, viewer.ErrLocked):
		return true, nil
	case err != nil:
		return false, err
	}
	return false, lock.Release()
}

func readServerInfo(path string) (serverInfo, error) {
	var info serverInfo
	st, err := os.Lstat(path)
	if err != nil {
		return info, err
	}
	if !st.Mode().IsRegular() {
		return info, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return info, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, viewInfoLimit))
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("%s: %w", path, err)
	}
	return info, nil
}

var viewClient = &http.Client{
	Timeout:   viewHealthLimit,
	Transport: &http.Transport{Proxy: nil},
}

// viewHealth asks the server described by info for /api/health with its
// token. It succeeds only when the answer carries the same PID and state
// directory as info, so a stale server.json or an unrelated listener on the
// port never counts as the server.
func viewHealth(info serverInfo, p viewPaths) error {
	_, err := viewHealthCapabilities(info, p)
	return err
}

// viewShutdownCapability is what /api/health announces when the server takes
// POST /api/shutdown.
const viewShutdownCapability = "shutdown"

func viewHealthCapabilities(info serverInfo, p viewPaths) ([]string, error) {
	if info.Port <= 0 || info.PID <= 0 || info.Token == "" {
		return nil, errors.New("server.json is incomplete")
	}
	req, err := http.NewRequest(http.MethodGet, info.url()+"/api/health", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Hive-Token", info.Token)
	resp, err := viewClientNoRedirect().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("health answered %d", resp.StatusCode)
	}
	var h struct {
		PID          int      `json:"pid"`
		StateDir     string   `json:"state_dir"`
		Capabilities []string `json:"capabilities"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, viewInfoLimit)).Decode(&h); err != nil {
		return nil, err
	}
	if h.PID != info.PID || filepath.Clean(h.StateDir) != filepath.Clean(p.state) {
		return nil, errors.New("health does not match server.json")
	}
	return h.Capabilities, nil
}

// requestViewShutdown asks the server for POST /api/shutdown, naming the pid
// from server.json so that a server that replaced it refuses. It never
// follows a redirect, which would carry the token elsewhere. A nil error
// means the server accepted; a transport error is returned as sent, since the
// server may be exiting already.
func requestViewShutdown(info serverInfo) error {
	body := fmt.Sprintf(`{"pid":%d}`, info.PID)
	req, err := http.NewRequest(http.MethodPost, info.url()+"/api/shutdown", strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-Hive-Token", info.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := viewClientNoRedirect().Do(req)
	if err != nil {
		return &viewShutdownTransportError{err}
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusAccepted:
		return nil
	case http.StatusConflict:
		return fmt.Errorf("the viewer on port %d is no longer pid %d, so %w; no signal was sent: run `hive view status`", info.Port, info.PID, errViewServerReplaced)
	default:
		return fmt.Errorf("the viewer refused to shut down (status %d); %w", resp.StatusCode, errViewShutdownRefused)
	}
}

// errViewShutdownRefused reports a shutdown request the server answered
// without accepting it: the server keeps running.
var errViewShutdownRefused = errors.New("no signal was sent")

// viewClientNoRedirect is viewClient refusing redirects, which would carry
// the token to wherever a listener on the port points.
func viewClientNoRedirect() *http.Client {
	client := *viewClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

type viewShutdownTransportError struct{ err error }

func (e *viewShutdownTransportError) Error() string {
	return fmt.Sprintf("the shutdown request got no answer: %v", e.err)
}

func (e *viewShutdownTransportError) Unwrap() error { return e.err }

// viewRunning returns the server's info when the lock is held and its health
// matches server.json.
func viewRunning(p viewPaths) (serverInfo, bool, error) {
	held, err := viewLockHeld(p)
	if err != nil || !held {
		return serverInfo{}, false, err
	}
	info, err := readServerInfo(p.info)
	if err != nil || viewHealth(info, p) != nil {
		return serverInfo{}, false, nil
	}
	return info, true, nil
}

func viewStart(p viewPaths, f viewFlags, w io.Writer, deps viewDeps) error {
	if err := viewer.ValidateStateOptions(viewer.Options{StateDir: p.state, GitRemote: viewGitRemote(newGitRunner()), HiveProject: viewHiveProject}); err != nil {
		return err
	}
	if err := checkViewPort(f.port); err != nil {
		return err
	}
	held, err := viewLockHeld(p)
	if err != nil {
		return err
	}
	if held {
		if info, err := readServerInfo(p.info); err == nil {
			fmt.Fprintf(w, "The viewer is already running at %s (pid %d).\n", info.url(), info.PID)
		} else {
			fmt.Fprintln(w, "The viewer is already running (server.json is not readable yet).")
		}
		return nil
	}
	// The lock is free, so a server.json left here is an orphan.
	if err := os.Remove(p.info); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := viewer.PrepareState(p.state); err != nil {
		return err
	}
	args := []string{"view", "serve", "--state-dir", p.state}
	if f.portSet {
		args = append(args, "--port", fmt.Sprint(f.port))
	}
	pid, err := deps.launch(args, p.log, nil)
	if err != nil {
		return fmt.Errorf("cannot launch the viewer: %w", err)
	}
	info, err := waitViewReady(p, pid)
	if err != nil {
		return err
	}
	index, readErr := viewIndex(info)
	if readErr == nil && len(index.TimelineSessions) == 0 {
		fmt.Fprintln(w, "Viewer v3 starts empty; previous viewer data is not imported.")
	}
	for _, e := range viewIdentityConflicts(index) {
		fmt.Fprintf(w, "Identity conflict: %s\n", e.Reason)
	}
	if !f.portSet && info.Port != viewDefaultPort {
		fmt.Fprintf(w, "The default port %d is busy, so the viewer took a free port.\n", viewDefaultPort)
	}
	fmt.Fprintf(w, "The viewer is running at %s (pid %d). Run `hive view open` to open it.\n", info.url(), info.PID)
	return nil
}

func waitViewReady(p viewPaths, pid int) (serverInfo, error) {
	deadline := time.Now().Add(viewStartTimeout)
	for {
		if info, err := readServerInfo(p.info); err == nil && (pid <= 0 || info.PID == pid) && viewHealth(info, p) == nil {
			return info, nil
		}
		if pid > 0 && syscall.Kill(pid, 0) == syscall.ESRCH {
			return serverInfo{}, fmt.Errorf("the viewer exited during startup; see %s", p.log)
		}
		if time.Now().After(deadline) {
			if pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGTERM) // our own child, never answered
			}
			return serverInfo{}, fmt.Errorf("the viewer did not answer within %s; see %s", viewStartTimeout, p.log)
		}
		time.Sleep(viewPollStep)
	}
}

func viewServe(p viewPaths, f viewFlags, w io.Writer) error {
	if err := viewer.ValidateStateOptions(viewer.Options{StateDir: p.state, GitRemote: viewGitRemote(newGitRunner()), HiveProject: viewHiveProject}); err != nil {
		return err
	}
	if err := checkViewPort(f.port); err != nil {
		return err
	}
	token := ""
	if f.tokenStdin {
		var err error
		if token, err = readViewTokenPipe(os.Stdin); err != nil {
			return err
		}
	}
	if err := viewer.PrepareState(p.state); err != nil {
		return err
	}
	// start, stop and status probe server.lock by taking it for an instant, so
	// a lock that is busy for a moment is retried before it means "owned".
	var lock *viewer.FileLock
	var err error
	for deadline := time.Now().Add(viewLockRetryLimit); ; time.Sleep(20 * time.Millisecond) {
		lock, err = viewer.AcquireLock(p.lock, false)
		if !errors.Is(err, viewer.ErrLocked) {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("another viewer server already owns %s", p.state)
		}
	}
	if err != nil {
		return err
	}
	defer lock.Release()
	if err := viewer.ValidateStateOptions(viewer.Options{StateDir: p.state, GitRemote: viewGitRemote(newGitRunner()), HiveProject: viewHiveProject}); err != nil {
		return err
	}

	git := newGitRunner()
	store, err := viewer.Open(viewer.Options{
		StateDir:    p.state,
		HiveProject: viewHiveProject,
		GitRemote:   viewGitRemote(git),
	})
	if err != nil {
		return err
	}
	if err := store.Startup(); err != nil {
		return err
	}
	ln, err := listenView(f, w)
	if err != nil {
		return err
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if token == "" {
		if token, err = newViewToken(); err != nil {
			return err
		}
	}
	// requestShutdown never blocks, so the handler that calls it returns and
	// httpSrv.Shutdown below can finish.
	signals, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, requestShutdown := context.WithCancel(signals)
	defer requestShutdown()
	revision, modified := viewBuildIdentity()
	srv, err := viewer.NewServer(viewer.ServerOptions{Store: store, Token: token, Port: port, Version: version.Current, Revision: revision, Modified: modified, Shutdown: requestShutdown})
	if err != nil {
		return err
	}
	info := serverInfo{
		PID: os.Getpid(), Port: port, Version: version.Current, Token: token,
		TTL: store.TTL().String(), StateDir: p.state, Started: time.Now().UTC().Format(time.RFC3339),
		Revision: revision, Modified: modified,
	}
	if err := writeServerInfo(p, info); err != nil {
		return err
	}
	defer os.Remove(p.info)

	runOpts := viewer.RunOptions{OnError: func(err error) {
		fmt.Fprintf(os.Stderr, "%s viewer: %v\n", time.Now().UTC().Format(time.RFC3339), err)
	}}
	if os.Getenv(viewTestServeEnv) == "1" {
		if d, err := time.ParseDuration(os.Getenv(viewShutdownTimeoutEnv)); err == nil && d > 0 {
			viewShutdownTimeout = d
		}
		if d, err := time.ParseDuration(os.Getenv(viewPollIntervalEnv)); err == nil && d > 0 {
			runOpts.PollInterval = d
		}
	}
	// Run performs the one Startup pass itself. A failure of that pass ends
	// Run at once and the select below exits serve with its error, removing
	// server.json, so a broken state directory still fails fast.
	runDone := make(chan error, 1)
	go func() { runDone <- store.Run(ctx, runOpts) }()
	httpSrv := srv.HTTPServer()
	serveErr := make(chan error, 1)
	go func() { serveErr <- httpSrv.Serve(ln) }()
	fmt.Fprintf(w, "viewer listening on %s (pid %d)\n", info.url(), info.PID)

	var result error
	pending := runDone
	select {
	case <-ctx.Done():
	case result = <-serveErr:
	case result = <-runDone:
		pending = nil
		if result == nil {
			result = errors.New("the store loop stopped")
		}
	}
	stop()
	shutdown, cancel := context.WithTimeout(context.Background(), viewShutdownTimeout)
	defer cancel()
	_ = httpSrv.Shutdown(shutdown)
	if err := awaitViewStore(shutdown, pending); err != nil {
		runOpts.OnError(err)
	}
	return result
}

// awaitViewStore waits for the store loop to end before serve returns and
// releases server.lock, so a server that restart starts next never runs its
// Startup pass while this one still writes the state directory. ctx, the
// shutdown timeout that stop's wait for the lock already covers, bounds it.
func awaitViewStore(ctx context.Context, runDone <-chan error) error {
	if runDone == nil {
		return nil
	}
	select {
	case err := <-runDone:
		return err
	default:
	}
	select {
	case err := <-runDone:
		return err
	case <-ctx.Done():
		return errors.New("the store loop did not stop within the shutdown timeout; releasing the server lock anyway")
	}
}

// readViewToken reads at most a token, its newline and one byte more, to tell
// a longer input apart.
const (
	viewTokenLength = 64
	viewTokenLimit  = viewTokenLength + 2
)

// readViewTokenPipe reads the token restart writes to a pipe. A terminal, or
// any character device, would block until EOF with nothing on screen.
func readViewTokenPipe(f *os.File) (string, error) {
	if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
		return "", errors.New("standard input is a terminal or another character device: --token-stdin reads the access token from the pipe `hive view restart` writes")
	}
	return readViewToken(f)
}

func readViewToken(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, viewTokenLimit))
	if err != nil {
		return "", errors.New("cannot read the access token from standard input")
	}
	token := strings.TrimSuffix(string(data), "\n")
	if !validViewToken(token) {
		return "", errors.New("standard input does not hold a valid access token")
	}
	return token, nil
}

// validViewToken reports whether s has the form newViewToken issues.
func validViewToken(s string) bool {
	if len(s) != viewTokenLength {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func newViewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// writeServerInfo replaces server.json atomically with mode 0600.
func writeServerInfo(p viewPaths, info serverInfo) error {
	data, err := json.Marshal(info)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(p.dir, ".server-json-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p.info)
}

func viewStop(p viewPaths, w io.Writer) error {
	if err := viewer.ValidateStateOptions(viewer.Options{StateDir: p.state, GitRemote: viewGitRemote(newGitRunner()), HiveProject: viewHiveProject}); err != nil {
		return err
	}

	held, err := viewLockHeld(p)
	if err != nil {
		return err
	}
	if !held {
		if err := os.Remove(p.info); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		fmt.Fprintln(w, "The viewer is not running.")
		return nil
	}
	info, err := readServerInfo(p.info)
	if err != nil {
		return fmt.Errorf("the server lock is held but server.json is unreadable (%v); no signal was sent", err)
	}
	if err := viewHealth(info, p); err != nil {
		return fmt.Errorf("the server lock is held but pid %d from server.json did not confirm it is the viewer (%v); no signal was sent and nothing was removed", info.PID, err)
	}
	if err := stopViewServer(p, info); err != nil {
		return err
	}
	fmt.Fprintln(w, "The viewer stopped.")
	return nil
}

// errViewServerReplaced reports that the server stopViewServer stopped has
// exited while another process, such as the server of a concurrent restart,
// holds server.lock.
var errViewServerReplaced = errors.New("another viewer server now holds the state directory")

// stopViewServer stops the server info names, whose health the caller has
// already matched, and waits for it to release server.lock. A server that
// announces the shutdown capability is asked through POST /api/shutdown and
// never signalled, since info.PID may belong to another process by now; only
// an older server without it gets SIGTERM, right after its health matches
// again. When that health no longer matches, nothing is sent: the server
// exited, such as under a concurrent stop or restart, and waiting for the
// lock still decides.
func stopViewServer(p viewPaths, info serverInfo) error {
	var cause error
	capabilities, healthErr := viewHealthCapabilities(info, p)
	switch {
	case healthErr != nil:
		cause = fmt.Errorf("its health no longer matched server.json (%v), so no shutdown request or signal was sent", healthErr)
	case slices.Contains(capabilities, viewShutdownCapability):
		err := requestViewShutdown(info)
		var transport *viewShutdownTransportError
		if errors.As(err, &transport) {
			cause = err
		} else if err != nil {
			return err
		}
	default:
		// ESRCH: the server exited after its health matched.
		if err := syscall.Kill(info.PID, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("cannot signal pid %d: %w", info.PID, err)
		}
	}
	deadline := time.Now().Add(viewStopWait())
	var gone time.Time
	for {
		held, err := viewLockHeld(p)
		if err != nil {
			return err
		}
		if !held {
			_ = os.Remove(p.info)
			return nil
		}
		// A lock still held once info.PID is gone belongs to another process;
		// start, stop and status probe it for an instant, so only a hold that
		// lasts past their retry window means a replacement.
		if syscall.Kill(info.PID, 0) == syscall.ESRCH {
			if gone.IsZero() {
				gone = time.Now()
			} else if time.Since(gone) > viewLockRetryLimit {
				return fmt.Errorf("pid %d exited, but %w; run `hive view status`", info.PID, errViewServerReplaced)
			}
		}
		if time.Now().After(deadline) {
			if cause != nil {
				return fmt.Errorf("pid %d did not release the server lock within %s (%v)", info.PID, viewStopWait(), cause)
			}
			return fmt.Errorf("pid %d did not release the server lock within %s", info.PID, viewStopWait())
		}
		time.Sleep(viewPollStep)
	}
}

// viewRestart stops the running server and starts it again with the same
// port, state directory and access token, so tabs already open keep their
// access.
func viewRestart(p viewPaths, w io.Writer, deps viewDeps) error {
	if err := viewer.ValidateStateOptions(viewer.Options{StateDir: p.state, GitRemote: viewGitRemote(newGitRunner()), HiveProject: viewHiveProject}); err != nil {
		return err
	}
	old, running, err := viewRestartTarget(p)
	if err != nil {
		return err
	}
	if !running {
		if err := os.Remove(p.info); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		fmt.Fprintln(w, "The viewer is not running; nothing was restarted. Start it with `hive view start`.")
		return nil
	}
	if !validViewToken(old.Token) || checkViewPort(old.Port) != nil || old.Port == 0 {
		return errors.New("server.json holds no token and port that restart can reuse; nothing was stopped: run `hive view stop`, then `hive view start`")
	}
	if err := stopViewServer(p, old); err != nil {
		launch, err := viewRestartStopFailed(p, w, old, err)
		if !launch {
			return err
		}
	}
	args := []string{"view", "serve", "--state-dir", p.state, "--port", fmt.Sprint(old.Port), "--token-stdin"}
	pid, err := deps.launch(args, p.log, []byte(old.Token+"\n"))
	if err != nil {
		return viewRestartLost(p, w, old, pid, fmt.Errorf("cannot launch the viewer: %w", err))
	}
	info, err := waitViewReady(p, pid)
	if err == nil && (info.Token != old.Token || info.Port != old.Port || info.TTL != old.TTL) {
		if pid > 0 {
			_ = syscall.Kill(pid, syscall.SIGTERM) // our own child, not the server we stopped
		}
		err = errors.New("the new server does not match the one that stopped")
	}
	if err != nil {
		return viewRestartLost(p, w, old, pid, err)
	}
	fmt.Fprintf(w, "The viewer restarted at %s (pid %d); tabs already open keep their access.\n", info.url(), info.PID)
	return nil
}

// viewRestartTarget reads the server restart stops. A concurrent stop or
// restart can leave the lock free for a moment between servers, or held by a
// new server still in its Startup pass before it writes server.json, so it
// reads again, never signalling: while the lock is held and server.json is
// missing or names a pid that has exited, for as long as start waits for its
// own server; while server.json names a live process that does not answer,
// for the stop wait. running is false when server.lock stays free past the
// probe window.
func viewRestartTarget(p viewPaths) (info serverInfo, running bool, err error) {
	began := time.Now()
	var free time.Time
	for {
		held, err := viewLockHeld(p)
		if err != nil {
			return serverInfo{}, false, err
		}
		switch {
		case held:
			free = time.Time{}
		case free.IsZero():
			free = time.Now()
		case time.Since(free) > viewReplacementFreeWindow:
			return serverInfo{}, false, nil
		}
		info, readErr := readServerInfo(p.info)
		var healthErr error
		if readErr == nil {
			if healthErr = viewHealth(info, p); healthErr == nil {
				return info, true, nil
			}
		}
		starting := errors.Is(readErr, os.ErrNotExist) || (readErr == nil && syscall.Kill(info.PID, 0) == syscall.ESRCH)
		limit := viewStopWait()
		if starting {
			limit = viewStartTimeout
		}
		if held && time.Since(began) > limit {
			switch {
			case starting:
				return serverInfo{}, false, fmt.Errorf("the server lock is held but no viewer server answered within %s; nothing was stopped", limit)
			case readErr != nil:
				return serverInfo{}, false, fmt.Errorf("the server lock is held but server.json is unreadable (%v); nothing was stopped", readErr)
			default:
				return serverInfo{}, false, fmt.Errorf("the server lock is held but pid %d from server.json did not confirm it is the viewer (%v); nothing was stopped", info.PID, healthErr)
			}
		}
		time.Sleep(viewPollStep)
	}
}

// viewRestartStopFailed decides what a failed stop means for restart: another
// server, such as a concurrent restart's, may already serve or still be in its
// Startup pass. It reports nil when that server keeps the port and token, and
// launch when the server lock was freed without one answering.
func viewRestartStopFailed(p viewPaths, w io.Writer, old serverInfo, stopErr error) (launch bool, err error) {
	if errors.Is(stopErr, errViewShutdownRefused) {
		return false, fmt.Errorf("%w; the viewer keeps running and nothing was restarted", stopErr)
	}
	// A stop that timed out once the old pid had exited is a replacement
	// the stop wait did not see in time.
	if !errors.Is(stopErr, errViewServerReplaced) && syscall.Kill(old.PID, 0) != syscall.ESRCH {
		if info, running, runErr := viewRunning(p); runErr == nil && running && info.PID != old.PID {
			return false, viewRestartAdopt(w, old, info)
		}
		return false, fmt.Errorf("%w; tabs already open lose access once it exits: then run `hive view start`, then `hive view open`", stopErr)
	}
	info, freed, err := awaitViewReplacement(p, old, 0)
	if err != nil {
		return false, fmt.Errorf("pid %d stopped and another process took the state directory; restart could not confirm a viewer server answers: %w", old.PID, err)
	}
	if freed {
		return true, nil
	}
	return false, viewRestartAdopt(w, old, info)
}

// viewReplacementFreeWindow is how long server.lock must stay free, with no
// server answering, before awaitViewReplacement reports it freed: a server
// that start or restart launches takes the lock within it.
var viewReplacementFreeWindow = viewLockRetryLimit

// awaitViewReplacement waits, as start waits for its own server, for a server
// other than old and own to answer from the state directory. It reports freed
// when server.lock stays free past viewReplacementFreeWindow with no server
// answering.
func awaitViewReplacement(p viewPaths, old serverInfo, own int) (info serverInfo, freed bool, err error) {
	deadline := time.Now().Add(viewStartTimeout)
	var free time.Time
	for {
		if info, err := readServerInfo(p.info); err == nil && info.PID != old.PID && (own <= 0 || info.PID != own) && viewHealth(info, p) == nil {
			return info, false, nil
		}
		held, err := viewLockHeld(p)
		if err != nil {
			return serverInfo{}, false, err
		}
		switch {
		case held:
			free = time.Time{}
		case free.IsZero():
			free = time.Now()
		case time.Since(free) > viewReplacementFreeWindow:
			return serverInfo{}, true, nil
		}
		if time.Now().After(deadline) {
			return serverInfo{}, false, fmt.Errorf("no viewer server answered within %s; see %s", viewStartTimeout, p.log)
		}
		time.Sleep(viewPollStep)
	}
}

// viewRestartAdopt reports another server as the restarted viewer when it
// serves the port and token that tabs already open hold.
func viewRestartAdopt(w io.Writer, old serverInfo, info serverInfo) error {
	if info.Port != old.Port || info.Token != old.Token {
		return fmt.Errorf("pid %d stopped and another viewer server (pid %d) replaced it without its port and token; tabs already open lost access: run `hive view open`", old.PID, info.PID)
	}
	fmt.Fprintf(w, "The viewer restarted at %s (pid %d); tabs already open keep their access.\n", info.url(), info.PID)
	return nil
}

// viewRestartLost reports a restart whose own server, pid, did not come up or
// was stopped. When another server answers with the same port and token, such
// as one a concurrent restart started and that may still be in its Startup
// pass, tabs keep their access and that is success; its own child never
// counts, since it may be shutting down.
func viewRestartLost(p viewPaths, w io.Writer, old serverInfo, pid int, cause error) error {
	info, freed, err := awaitViewReplacement(p, old, pid)
	if err == nil && !freed && info.Port == old.Port && info.Token == old.Token {
		fmt.Fprintf(w, "The viewer restarted at %s (pid %d); tabs already open keep their access.\n", info.url(), info.PID)
		return nil
	}
	if err != nil {
		cause = fmt.Errorf("%v; then waiting for another viewer server: %v", cause, err)
	}
	return fmt.Errorf("the viewer stopped but did not start again on port %d (%v); tabs already open lost access: run `hive view start`, then `hive view open`", old.Port, cause)
}

func viewStatus(p viewPaths, w io.Writer) error {
	out := map[string]any{"running": false}
	info, running, err := viewRunning(p)
	if err != nil {
		return err
	}
	switch {
	case running:
		out["running"] = true
		out["url"] = info.url()
		out["pid"] = info.PID
		out["version"] = info.Version
		if info.Revision != "" {
			out["revision"], out["modified"] = info.Revision, info.Modified
		}
		out["ttl"] = info.TTL
		if idx, err := viewIndex(info); err == nil {
			out["protocol_version"] = idx.ProtocolVersion
			out["repositories"], out["timeline_sessions"], out["errors"], out["retention"] = len(idx.Repositories), len(idx.TimelineSessions), len(idx.Errors), idx.Retention
			if conflicts := viewIdentityConflicts(idx); len(conflicts) > 0 {
				out["identity_conflicts"] = conflicts
			}
		} else {
			out["problem"] = "viewer index is incompatible or unavailable; update client and viewer together for protocol v3"
		}
	default:
		if held, _ := viewLockHeld(p); held {
			out["problem"] = "the server lock is held but the server does not answer as the viewer"
			if stale, err := readServerInfo(p.info); err == nil {
				out["pid"] = stale.PID
			}
		}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}

// viewIdentityConflictEntry is one work the viewer loaded with a project key its
// root no longer resolves to.
type viewIdentityConflictEntry struct {
	Root   string `json:"root"`
	Reason string `json:"reason"`
}

func viewIdentityConflicts(index viewIndexSnapshot) []viewIdentityConflictEntry {
	var out []viewIdentityConflictEntry
	for _, e := range index.Errors {
		if e.Code == "project_identity_changed" {
			out = append(out, viewIdentityConflictEntry{Root: e.Path, Reason: e.Reason})
		}
	}
	return out
}

// viewIndex reads the existing authenticated index without opening a Store.
// Redirects must not forward the token to another listener.
type viewIndexSnapshot struct {
	ProtocolVersion  int                            `json:"protocol_version"`
	Retention        string                         `json:"retention"`
	TTLSeconds       *int64                         `json:"ttl_seconds"`
	TimelineSessions []viewer.TimelineAPIIndexEntry `json:"timeline_sessions"`
	Repositories     []viewer.RepositoryStatus      `json:"repositories"`
	Errors           []struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
		Code   string `json:"code,omitempty"`
	} `json:"errors"`
}

func viewIndex(info serverInfo) (viewIndexSnapshot, error) {
	var v viewIndexSnapshot
	req, err := http.NewRequest(http.MethodGet, info.url()+"/api/index", nil)
	if err != nil {
		return v, err
	}
	req.Header.Set("X-Hive-Token", info.Token)
	req.Header.Set(viewer.TimelineRevisionHeader, viewer.TimelineRevisionValue)
	resp, err := viewClientNoRedirect().Do(req)
	if err != nil {
		return v, errors.New("cannot read viewer index")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return v, fmt.Errorf("index answered %d", resp.StatusCode)
	}
	if resp.Header.Get(viewer.TimelineRevisionHeader) != viewer.TimelineRevisionValue {
		return v, fmt.Errorf("reload_required: update client and viewer together for protocol v3 revision %s; preserve inputs", viewer.TimelineRevisionValue)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (64<<20)+1))
	if err != nil || len(raw) > 64<<20 {
		return v, errors.New("invalid viewer index")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&v) != nil || decoder.Decode(new(any)) != io.EOF || v.ProtocolVersion != viewer.TimelineSchemaVersion || v.Retention != "manual" || v.TTLSeconds == nil || *v.TTLSeconds != 0 || v.TimelineSessions == nil || v.Repositories == nil || v.Errors == nil {
		return v, errors.New("unsupported viewer index; update client and viewer together for protocol v3")
	}
	for _, entry := range v.TimelineSessions {
		raw, _ := json.Marshal(entry)
		if _, err := viewer.DecodeTimelineIndexEntry(raw); err != nil {
			return v, errors.New("invalid v3 viewer work summary")
		}
	}
	return v, nil
}

func viewOpen(p viewPaths, w io.Writer, deps viewDeps) error {
	info, running, err := viewRunning(p)
	if err != nil {
		return err
	}
	if !running {
		fmt.Fprintln(w, "The viewer is not running. Start it with `hive view start`.")
		return nil
	}
	code, err := viewAccessCode(info)
	if err != nil {
		return err
	}
	if err := deps.open(info.url() + "/#code=" + code); err != nil {
		return errors.New("cannot open the viewer; run `hive view open` to try again")
	}
	fmt.Fprintf(w, "Opened %s\n", info.url())
	return nil
}

// viewAccessCode never forwards response bodies or transport errors, which may
// contain credentials. Redirects must not forward the token to another server.
func viewAccessCode(info serverInfo) (string, error) {
	req, err := http.NewRequest(http.MethodPost, info.url()+"/api/access-codes", nil)
	if err != nil {
		return "", errors.New("cannot request viewer access")
	}
	req.Header.Set("X-Hive-Token", info.Token)
	req.Header.Set("Origin", info.url())
	resp, err := viewClientNoRedirect().Do(req)
	if err != nil {
		return "", errors.New("cannot request viewer access; run `hive view open` to try again")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", errors.New("the running viewer needs an update; run `hive view stop`, `hive view start`, then `hive view open`")
	}
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("the viewer did not grant access; run `hive view open` to try again")
	}
	var result struct {
		Code string `json:"code"`
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1025))
	if err != nil || len(data) > 1024 {
		return "", errors.New("invalid viewer access response")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&result) != nil || dec.Decode(new(any)) != io.EOF || len(result.Code) != 64 {
		return "", errors.New("invalid viewer access response")
	}
	decoded, err := hex.DecodeString(result.Code)
	if err != nil || len(decoded) != 32 {
		return "", errors.New("invalid viewer access response")
	}
	return result.Code, nil
}

func viewRegister(p viewPaths, f viewFlags, w io.Writer) error {
	dir := f.dir
	if dir == "" {
		var err error
		if dir, err = os.Getwd(); err != nil {
			return err
		}
	}
	res, err := viewer.RegisterRepository(p.state, dir)
	if err != nil {
		return fmt.Errorf("register: %w", err)
	}
	if res.Added {
		fmt.Fprintf(w, "Registered %s\n", res.Root)
	} else {
		fmt.Fprintf(w, "Already registered %s\n", res.Root)
	}
	return nil
}

// viewGitRemote is the viewer's GitRemoteReader. Only a Git toplevel has a
// remote of its own: when `git rev-parse --show-toplevel` in root does not
// give root itself (not a repository, or a root that merely lives inside
// another one, such as a non-Git workspace in a versioned home), there is no
// remote and the error is the reader's "no remote" answer, never an ingest
// error.
func viewGitRemote(git gitRunner) viewer.GitRemoteReader {
	return func(root string) (string, error) {
		top, err := git(root, "rev-parse", "--show-toplevel")
		if err != nil {
			return "", err
		}
		if !sameDir(strings.TrimSpace(top), root) {
			return "", errors.New("not a Git toplevel")
		}
		out, err := git(root, "config", "--get", "remote.origin.url")
		if err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) && exit.ExitCode() == 1 && strings.TrimSpace(out) == "" {
				return "", nil // Verified missing key, not an unreadable Git configuration.
			}
			return "", err
		}
		if out = strings.TrimSpace(out); out == "" {
			return "", nil
		}
		return out, nil
	}
}

// sameDir reports whether a and b name the same directory after resolving
// links.
func sameDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

// viewHiveProject is the viewer's HiveProjectReader: the `Project:` value of
// the `## Hive` section of the repository's AGENTS.md.
func viewHiveProject(root string) (string, bool) {
	// readProjectFile refuses a link, a non-regular file and one over 1 MiB.
	data, existed, _, err := readProjectFile(filepath.Join(root, "AGENTS.md"))
	if err != nil || !existed {
		return "", false
	}
	items, _ := parseHiveSection(string(data))
	for _, it := range items {
		if it.Key == "Project" {
			return it.Value, it.Value != ""
		}
	}
	return "", false
}

// defaultViewLauncher starts this executable detached in its own session so
// the server outlives the terminal; its output goes to logPath.
func defaultViewLauncher(args []string, logPath string, stdin []byte) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	logFile, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return 0, err
	}
	defer logFile.Close()
	cmd := exec.Command(exe, args...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if stdin != nil {
		// The whole input goes into the pipe before the child starts, so the
		// child reads it even if this process exits first.
		r, pw, err := os.Pipe()
		if err != nil {
			return 0, err
		}
		defer r.Close()
		_, err = pw.Write(stdin)
		if closeErr := pw.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return 0, err
		}
		cmd.Stdin = r
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	go func() { _ = cmd.Wait() }() // reap it if it exits while this process lives
	return cmd.Process.Pid, nil
}

// defaultViewOpener hands the URL to the system opener.
func defaultViewOpener(url string) error {
	var name string
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "linux":
		name = "xdg-open"
	default:
		return fmt.Errorf("no system opener for %s", runtime.GOOS)
	}
	cmd := exec.Command(name, url)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
