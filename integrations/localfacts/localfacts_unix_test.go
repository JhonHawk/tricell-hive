//go:build unix

package localfacts

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A named pipe never ends when read: the hook must not open it.
func TestBlockSkipsANamedPipe(t *testing.T) {
	home, root := layout(t, "Machine facts.\n\n- a machine fact · 2026-12-12\n", "")
	if err := syscall.Mkfifo(filepath.Join(root, FileName), 0o644); err != nil {
		t.Skip("named pipes unavailable:", err)
	}
	done := make(chan string, 1)
	go func() { done <- Block(root, home, noEnv) }()
	select {
	case got := <-done:
		if !strings.Contains(got, "a machine fact") || strings.Contains(got, filepath.Join(root, FileName)) {
			t.Fatalf("Block = %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Block blocked on a named pipe")
	}
}
