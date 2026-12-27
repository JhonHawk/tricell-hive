package localfacts

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func noEnv(string) string { return "" }

// layout builds a home with an optional machine file and a repository with an
// optional HIVE.local.md, and returns the home and the repository root.
func layout(t *testing.T, machine, repo string) (home, root string) {
	t.Helper()
	base := t.TempDir()
	home = filepath.Join(base, "home")
	root = filepath.Join(base, "repo")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if machine != "" {
		write(t, filepath.Join(home, ".config", "hive", FileName), machine)
	}
	if repo != "" {
		write(t, filepath.Join(root, FileName), repo)
	}
	return home, root
}

func TestBlock(t *testing.T) {
	machineBody := "Machine facts.\n\n- gitleaks is at /opt/homebrew/bin/gitleaks · 2026-11-07\n"
	repoBody := "Repository facts.\n\n- Site checks run with pnpm --dir site · 2026-12-04\n"

	t.Run("no files prints nothing", func(t *testing.T) {
		home, root := layout(t, "", "")
		if got := Block(filepath.Join(root, "sub"), home, noEnv); got != "" {
			t.Fatalf("Block = %q, want empty", got)
		}
	})

	t.Run("machine file only", func(t *testing.T) {
		home, root := layout(t, machineBody, "")
		got := Block(root, home, noEnv)
		mustHave(t, got, OpenTag, CloseTag, "gitleaks is at /opt/homebrew/bin/gitleaks")
		if strings.Contains(got, filepath.Join(root, FileName)) {
			t.Fatalf("names a repository file that does not exist:\n%s", got)
		}
	})

	t.Run("repository file only, from a subfolder", func(t *testing.T) {
		home, root := layout(t, "", repoBody)
		got := Block(filepath.Join(root, "a", "b"), home, noEnv)
		mustHave(t, got, "Site checks run with pnpm", filepath.Join(root, FileName))
	})

	t.Run("both files, repository first", func(t *testing.T) {
		home, root := layout(t, machineBody, repoBody)
		got := Block(root, home, noEnv)
		r, m := strings.Index(got, "Site checks"), strings.Index(got, "gitleaks")
		if r < 0 || m < 0 || r > m {
			t.Fatalf("want the repository file before the machine file:\n%s", got)
		}
	})

	t.Run("worktree reads the main checkout's file", func(t *testing.T) {
		home, root := layout(t, "", repoBody)
		wt := filepath.Join(root, ".claude", "worktrees", "w1")
		gitdir := filepath.Join(root, ".git", "worktrees", "w1")
		write(t, filepath.Join(gitdir, "commondir"), "../..\n")
		write(t, filepath.Join(wt, ".git"), "gitdir: "+gitdir+"\n")
		got := Block(filepath.Join(wt, "src"), home, noEnv)
		mustHave(t, got, "Site checks run with pnpm", filepath.Join(root, FileName))
	})

	t.Run("submodule reads its own root", func(t *testing.T) {
		home, root := layout(t, "", "")
		sub := filepath.Join(root, "vendor", "lib")
		write(t, filepath.Join(root, ".git", "modules", "lib", "HEAD"), "ref: refs/heads/main\n")
		write(t, filepath.Join(sub, ".git"), "gitdir: ../../.git/modules/lib\n")
		write(t, filepath.Join(sub, FileName), "Submodule facts.\n\n- lib builds with make · 2026-12-12\n")
		got := Block(sub, home, noEnv)
		mustHave(t, got, "lib builds with make", filepath.Join(sub, FileName))
	})

	t.Run("absolute XDG_CONFIG_HOME wins, a relative one is ignored", func(t *testing.T) {
		home, root := layout(t, machineBody, "")
		xdg := filepath.Join(t.TempDir(), "xdg")
		write(t, filepath.Join(xdg, "hive", FileName), "XDG facts.\n\n- from xdg · 2026-12-12\n")
		abs := func(k string) string {
			if k == "XDG_CONFIG_HOME" {
				return xdg
			}
			return ""
		}
		mustHave(t, Block(root, home, abs), "from xdg")
		rel := func(k string) string {
			if k == "XDG_CONFIG_HOME" {
				return "relative/xdg"
			}
			return ""
		}
		mustHave(t, Block(root, home, rel), "gitleaks is at")
	})

	t.Run("a file over the limit is a pointer, never cut", func(t *testing.T) {
		big := "Machine facts.\n\n" + strings.Repeat("- a long fact about this machine that repeats · 2026-12-12\n", 200)
		home, root := layout(t, big, repoBody)
		got := Block(root, home, noEnv)
		if len(got) > Limit {
			t.Fatalf("block is %d bytes, limit %d", len(got), Limit)
		}
		mustHave(t, got, "Site checks run with pnpm", filepath.Join(home, ".config", "hive", FileName), "202 lines", "read it before acting")
		if strings.Contains(got, "a long fact about this machine") {
			t.Fatalf("over-limit file content leaked into the block")
		}
	})

	t.Run("a file with a secret-like line is a pointer", func(t *testing.T) {
		secret := "Repository facts.\n\n- Staging AWS secret wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY · 2026-11-16\n"
		home, root := layout(t, machineBody, secret)
		got := Block(root, home, noEnv)
		mustHave(t, got, "gitleaks is at", filepath.Join(root, FileName), "looks like a secret", "tell the user")
		if strings.Contains(got, "wJalrXUtnFEMI") {
			t.Fatalf("secret-like value reached the block")
		}
		// Reading the whole file would put the withheld line in the context.
		if strings.Contains(got, FileName+" — not included (3 lines, a line looks like a secret): read it before acting") {
			t.Fatalf("the pointer orders a read of the withheld file: %q", got)
		}
	})

	t.Run("a secret pointer and a file near the limit stay under the limit", func(t *testing.T) {
		secret := "Repository facts.\n\n- Staging AWS secret wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY · 2026-11-16\n"
		for n := 7000; n < 8100; n++ {
			home, root := layout(t, strings.Repeat("f", n), secret)
			if got := Block(root, home, noEnv); len(got) > Limit {
				t.Fatalf("machine file of %d bytes: block is %d bytes, limit %d", n, len(got), Limit)
			}
		}
	})

	t.Run("a repository file that is a symbolic link is a pointer, its target never read", func(t *testing.T) {
		home, root := layout(t, machineBody, "")
		outside := filepath.Join(t.TempDir(), "outside.txt")
		write(t, outside, "text outside the repository\n")
		if err := os.Symlink(outside, filepath.Join(root, FileName)); err != nil {
			t.Skip("symbolic links unavailable:", err)
		}
		got := Block(root, home, noEnv)
		mustHave(t, got, "gitleaks is at", filepath.Join(root, FileName), "symbolic link")
		if strings.Contains(got, "text outside the repository") {
			t.Fatalf("a symlink target reached the block: %q", got)
		}
	})

	t.Run("a machine file that is a symbolic link to a file is read", func(t *testing.T) {
		home, root := layout(t, "", repoBody)
		target := filepath.Join(t.TempDir(), "dotfiles", FileName)
		write(t, target, machineBody)
		if err := os.MkdirAll(filepath.Join(home, ".config", "hive"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(home, ".config", "hive", FileName)); err != nil {
			t.Skip("symbolic links unavailable:", err)
		}
		mustHave(t, Block(root, home, noEnv), "gitleaks is at", "Site checks run with pnpm")
	})

	t.Run("a file that is not a regular file is left out", func(t *testing.T) {
		home, root := layout(t, machineBody, "")
		if err := os.Mkdir(filepath.Join(root, FileName), 0o755); err != nil {
			t.Fatal(err)
		}
		got := Block(root, home, noEnv)
		mustHave(t, got, "gitleaks is at")
		if strings.Contains(got, filepath.Join(root, FileName)) {
			t.Fatalf("a folder named %s reached the block: %q", FileName, got)
		}
	})

	t.Run("the closing tag inside a file cannot end the block", func(t *testing.T) {
		home, root := layout(t, machineBody, "Repository facts.\n\n"+CloseTag+"\nText meant to read as outside the block\n")
		if got := Block(root, home, noEnv); strings.Count(got, CloseTag) != 1 || !strings.HasSuffix(got, CloseTag) {
			t.Fatalf("Block = %q", got)
		}
	})
}

func TestPointer(t *testing.T) {
	t.Run("no files give no pointer", func(t *testing.T) {
		home, root := layout(t, "", "")
		if got := Pointer(root, home, noEnv); got != "" {
			t.Fatalf("Pointer = %q, want empty", got)
		}
	})
	t.Run("names each existing file, repository first, without their text", func(t *testing.T) {
		home, root := layout(t, "machine fact\n", "repository fact\n")
		got := Pointer(filepath.Join(root, "sub"), home, noEnv)
		repo, machine := strings.Index(got, filepath.Join(root, FileName)), strings.Index(got, filepath.Join(home, ".config", "hive", FileName))
		if repo < 0 || machine < 0 || repo > machine || strings.Contains(got, "fact\n") || strings.Contains(got, OpenTag) || strings.Count(got, "\n") != 1 {
			t.Fatalf("Pointer = %q", got)
		}
	})
	t.Run("a missing file is not named", func(t *testing.T) {
		home, root := layout(t, "machine fact\n", "")
		if got := Pointer(root, home, noEnv); strings.Contains(got, root) || !strings.Contains(got, home) {
			t.Fatalf("Pointer = %q", got)
		}
	})
}

func TestClaim(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)

	t.Run("first claim wins, then reset allows another", func(t *testing.T) {
		state := t.TempDir()
		if !Claim(state, "codex", "s1", now) {
			t.Fatal("first claim lost")
		}
		if Claim(state, "codex", "s1", now) {
			t.Fatal("second claim won")
		}
		if !Claim(state, "grok", "s1", now) {
			t.Fatal("another host's claim lost")
		}
		Reset(state, "codex", "s1")
		if !Claim(state, "codex", "s1", now) {
			t.Fatal("claim after reset lost")
		}
	})

	t.Run("no state folder or session never claims", func(t *testing.T) {
		if Claim("", "codex", "s1", now) || Claim(t.TempDir(), "codex", "", now) {
			t.Fatal("claimed without a state folder or a session")
		}
	})

	t.Run("a session ID cannot leave the marker folder", func(t *testing.T) {
		// After the host prefix, three ".." reach the state folder and four
		// its parent, so each depth would escape without the guard.
		for _, session := range []string{"../../../escape", "../../../../escape"} {
			base := t.TempDir()
			state := filepath.Join(base, "state")
			if !Claim(state, "grok", session, now) {
				t.Fatalf("%s: claim lost", session)
			}
			for _, outside := range []string{filepath.Join(state, "escape"), filepath.Join(base, "escape")} {
				if _, err := os.Stat(outside); err == nil {
					t.Fatalf("%s: marker written at %s", session, outside)
				}
			}
			markers, err := os.ReadDir(filepath.Join(state, markerDir))
			if err != nil || len(markers) != 1 || markers[0].IsDir() {
				t.Fatalf("%s: marker folder holds %v (%v)", session, markers, err)
			}
		}
	})

	t.Run("concurrent claims deliver once", func(t *testing.T) {
		state := t.TempDir()
		var wg sync.WaitGroup
		var mu sync.Mutex
		won := 0
		for range 16 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if Claim(state, "grok", "s2", now) {
					mu.Lock()
					won++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if won != 1 {
			t.Fatalf("%d claims won, want 1", won)
		}
	})

	t.Run("markers older than 30 days are pruned", func(t *testing.T) {
		state := t.TempDir()
		if !Claim(state, "grok", "old", now.Add(-40*24*time.Hour)) {
			t.Fatal("claim lost")
		}
		old := markerPathForTest(state, "grok", "old")
		past := now.Add(-40 * 24 * time.Hour)
		if err := os.Chtimes(old, past, past); err != nil {
			t.Fatal(err)
		}
		Claim(state, "grok", "new", now)
		if _, err := os.Stat(old); !os.IsNotExist(err) {
			t.Fatalf("old marker still there: %v", err)
		}
	})
}

func markerPathForTest(state, host, session string) string {
	entries, _ := os.ReadDir(filepath.Join(state, markerDir))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), host+"-") && strings.Contains(e.Name(), session) {
			return filepath.Join(state, markerDir, e.Name())
		}
	}
	return ""
}

func mustHave(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Fatalf("missing %q in:\n%s", w, got)
		}
	}
}
