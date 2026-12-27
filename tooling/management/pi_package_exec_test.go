package management

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeHangingPi puts a `pi` on PATH that starts a long-lived descendant,
// records its PID and then blocks, so a test can check both the returned
// error and that the descendant does not outlive the run. The PID is written
// to a temporary file and renamed into place, so the file never appears empty.
func fakeHangingPi(t *testing.T) (pidFile string) {
	t.Helper()
	dir := t.TempDir()
	pidFile = filepath.Join(dir, "child.pid")
	script := "#!/bin/sh\nsleep 300 &\necho $! > \"$HIVE_TEST_PID_FILE.tmp\"\nmv \"$HIVE_TEST_PID_FILE.tmp\" \"$HIVE_TEST_PID_FILE\"\nwait\n"
	if err := os.WriteFile(filepath.Join(dir, "pi"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HIVE_TEST_PID_FILE", pidFile)
	old := piCommandTimeout
	piCommandTimeout = 300 * time.Millisecond
	t.Cleanup(func() { piCommandTimeout = old })
	return pidFile
}

// timeOutHungPi runs attempt, one run of the fake pi that must time out, and
// returns the PID of the descendant the fake pi recorded. The deadline starts
// before pi does, so under load it can expire before the fake pi records its
// descendant (#276); only that case runs again, with a longer deadline.
func timeOutHungPi(t *testing.T, pidFile string, attempt func() error) int {
	t.Helper()
	const budget = 10 * time.Second
	var spent time.Duration
	for n := 1; ; n++ {
		_ = os.Remove(pidFile)
		_ = os.Remove(pidFile + ".tmp")
		if err := attempt(); err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("want a timeout error, got %v", err)
		}
		spent += piCommandTimeout
		_, err := os.Stat(pidFile)
		if err == nil {
			t.Logf("fake pi recorded its descendant on attempt %d, with a %s deadline", n, piCommandTimeout)
			return readPID(t, pidFile)
		}
		if data, err := os.ReadFile(pidFile + ".tmp"); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
				waitGone(t, pid)
			}
		}
		next := 2 * piCommandTimeout
		if !errors.Is(err, fs.ErrNotExist) || spent+next > budget {
			t.Fatalf("fake pi did not start its descendant in %d attempts (%s of deadlines): %v", n, spent, err)
		}
		t.Logf("attempt %d: fake pi had not recorded its descendant within %s; retrying with %s", n, piCommandTimeout, next)
		piCommandTimeout = next
	}
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		// A killed child is reaped by init or lingers as a zombie; signal 0 on
		// a zombie still succeeds, so also accept a dead process state.
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) || isZombie(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = syscall.Kill(pid, syscall.SIGKILL)
	t.Fatalf("descendant %d of pi outlived the run", pid)
}

func isZombie(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	// A failed ps proves nothing, so only a reported Z state counts as dead.
	return err == nil && strings.HasPrefix(strings.TrimSpace(string(out)), "Z")
}

func readPID(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("fake pi did not start its descendant: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func TestExecApplyPiTimesOutAndKillsDescendants(t *testing.T) {
	pidFile := fakeHangingPi(t)
	waitGone(t, timeOutHungPi(t, pidFile, func() error {
		home := t.TempDir()
		done := make(chan error, 1)
		go func() { done <- execApplyPi(home, "install", "npm:pi-subagents") }()
		select {
		case err := <-done:
			return err
		case <-time.After(piCommandTimeout + 10*time.Second):
			t.Fatal("execApplyPi did not return after its timeout")
			return nil
		}
	}))
}

func TestExecApplyPiInterruptKillsDescendants(t *testing.T) {
	pidFile := fakeHangingPi(t)
	piCommandTimeout = time.Minute
	ctx, cancel := context.WithCancel(context.Background())
	old := piCommandContext
	piCommandContext = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	t.Cleanup(func() { piCommandContext = old })
	done := make(chan error, 1)
	go func() { done <- execApplyPi(t.TempDir(), "install", "npm:pi-subagents") }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(pidFile); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("fake pi did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel() // what SIGINT, SIGTERM or SIGHUP does to the production context
	var err error
	select {
	case err = <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("execApplyPi did not return after an interrupt")
	}
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("want an interrupted error, got %v", err)
	}
	waitGone(t, readPID(t, pidFile))
}

func TestHungPiInstallLeavesRecoverableJournal(t *testing.T) {
	pidFile := fakeHangingPi(t)
	var o Options
	waitGone(t, timeOutHungPi(t, pidFile, func() error {
		// A timed-out Apply leaves its journal behind, so each run starts afresh.
		o = setup(t)
		o.Hosts = []string{"pi"}
		applyPiCmd = execApplyPi
		_, err := (Engine{}).Apply(plan(t, "install", o))
		return err
	}))
	applyPiCmd = stubApplyPi
	piCalls = nil
	if _, err := (Engine{}).Recover(o.StateDir); err != nil {
		t.Fatalf("recover after a hung pi: %v", err)
	}
	if len(piCalls) != 0 {
		t.Fatalf("recover invoked pi for a package that was never declared: %#v", piCalls)
	}
}
