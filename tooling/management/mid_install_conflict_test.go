package management

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tricell-hive/tooling/distribution"
)

// applyWith runs p and calls meddle once, right after the first resource is
// written, as another process would.
func applyWith(t *testing.T, p Plan, meddle func()) error {
	t.Helper()
	met := false
	_, err := (Engine{failpoint: func(s string) error {
		if s == "write:0" {
			met = true
			meddle()
		}
		return nil
	}}).Apply(p)
	if !met {
		t.Fatalf("the install stopped before its first write: %v", err)
	}
	return err
}

func TestInstallStopsWhenTheDiskChangesUnderIt(t *testing.T) {
	const stranger = "somebody else wrote this\n"
	cases := map[string]struct {
		meddle func(t *testing.T, o Options)
		undo   func(t *testing.T, o Options)
		want   string
		// blocks is true when recover refuses until the conflict is gone;
		// otherwise it goes ahead and keeps the text of the kept file.
		blocks bool
		kept   string
	}{
		"an override appears": {
			meddle: func(t *testing.T, o Options) {
				put(t, filepath.Join(o.Home, ".codex", "AGENTS.override.md"), stranger)
			},
			undo: func(t *testing.T, o Options) {
				if err := os.Remove(filepath.Join(o.Home, ".codex", "AGENTS.override.md")); err != nil {
					t.Fatal(err)
				}
			},
			want: "changed target resolution",
			kept: "AGENTS.override.md",
		},
		"a pending file is edited": {
			meddle: func(t *testing.T, o Options) {
				put(t, filepath.Join(o.Home, ".codex", "AGENTS.md"), stranger)
			},
			undo: func(t *testing.T, o Options) {
				put(t, filepath.Join(o.Home, ".codex", "AGENTS.md"), "mine\n")
			},
			want: "concurrent change",
			kept: "AGENTS.md",
		},
		"a pending folder becomes a link": {
			meddle: func(t *testing.T, o Options) {
				moved := filepath.Join(o.Home, "moved")
				if err := os.Rename(filepath.Join(o.Home, ".codex"), moved); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(moved, filepath.Join(o.Home, ".codex")); err != nil {
					t.Fatal(err)
				}
			},
			undo: func(t *testing.T, o Options) {
				if err := os.Remove(filepath.Join(o.Home, ".codex")); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(filepath.Join(o.Home, "moved"), filepath.Join(o.Home, ".codex")); err != nil {
					t.Fatal(err)
				}
			},
			want:   "symlink",
			blocks: true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			o := setup(t)
			claude, codex := filepath.Join(o.Home, ".claude", "CLAUDE.md"), filepath.Join(o.Home, ".codex", "AGENTS.md")
			put(t, codex, "mine\n")
			p := plan(t, "install", o)
			if err := applyWith(t, p, func() { c.meddle(t, o) }); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("want %q, got %v", c.want, err)
			}
			if !strings.Contains(get(t, claude), Begin) {
				t.Fatal("the first write is missing: the conflict was not found mid-install")
			}
			if strings.Contains(get(t, codex), Begin) {
				t.Fatal("the file with the conflict was written")
			}
			if c.blocks {
				if _, err := (Engine{}).Recover(o.StateDir); err == nil {
					t.Fatal("recover went through the conflict")
				}
				if !strings.Contains(get(t, claude), Begin) {
					t.Fatal("a refused recover changed a file")
				}
			} else {
				if _, err := (Engine{}).Recover(o.StateDir); err != nil {
					t.Fatal(err)
				}
				absent(t, claude)
				if get(t, filepath.Join(o.Home, ".codex", c.kept)) != stranger {
					t.Fatal("recover changed what somebody else wrote")
				}
			}
			c.undo(t, o)
			if _, err := (Engine{}).Recover(o.StateDir); err != nil {
				t.Fatal(err)
			}
			absent(t, claude)
			if get(t, codex) != "mine\n" {
				t.Fatal("the user's file was not kept")
			}
			apply(t, plan(t, "install", o))
		})
	}
}

func TestInstallAndRecoverKeepAWholeFileSomebodyElseWrote(t *testing.T) {
	const stranger = "somebody else wrote this\n"
	o := setup(t)
	err := applyWith(t, plan(t, "install", o), func() { put(t, sharedPath(o), stranger) })
	if err == nil || !strings.Contains(err.Error(), "concurrent change") {
		t.Fatalf("want a concurrent change, got %v", err)
	}
	if get(t, sharedPath(o)) != stranger {
		t.Fatal("the install wrote over the file")
	}
	before := homeFiles(t, o.Home)
	if _, err := (Engine{}).Recover(o.StateDir); err == nil {
		t.Fatal("recover went through the conflict")
	}
	if !maps.Equal(homeFiles(t, o.Home), before) {
		t.Fatal("a refused recover changed a file")
	}
	if err := os.Remove(sharedPath(o)); err != nil {
		t.Fatal(err)
	}
	if _, err := (Engine{}).Recover(o.StateDir); err != nil {
		t.Fatal(err)
	}
	if left := homeFiles(t, o.Home); len(left) != 0 {
		t.Fatalf("recover left %v", left)
	}
}

func TestInstallStopsWhenTheHookExecutableChanges(t *testing.T) {
	o := setup(t)
	exe := copyExecutable(t, "hive-test-executable-replaced")
	withHiveExecutable(t, exe)
	p := plan(t, "install", o)
	err := applyWith(t, p, func() {
		if err := os.Chmod(exe, 0600); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "no execute permission") {
		t.Fatalf("want a refused executable, got %v", err)
	}
	absent(t, filepath.Join(o.Home, ".codex", "AGENTS.md"))
}

func TestReleaseUpdateStopsWhenItsPackageOrPiChanges(t *testing.T) {
	cases := map[string]struct {
		hosts  []string
		meddle func(t *testing.T, o Options, b distribution.UpdatePackageBinding)
		blocks bool
	}{
		"a file of the retained package": {[]string{"codex", "claude"}, func(t *testing.T, o Options, b distribution.UpdatePackageBinding) {
			put(t, filepath.Join(b.PackageDirectory, GlobalSource), "tampered\n")
		}, true},
		"the Pi declaration": {[]string{"codex", "claude", "pi"}, func(t *testing.T, o Options, b distribution.UpdatePackageBinding) {
			put(t, filepath.Join(o.Home, ".pi", "agent", "settings.json"), "{}\n")
		}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			o, p := releaseUpdateFixture(t, c.hosts)
			writes := 0
			_, err := (Engine{failpoint: func(s string) error {
				if strings.HasPrefix(s, "write:") {
					if writes++; writes == 1 {
						c.meddle(t, o, p.Package)
					}
				}
				return nil
			}}).ApplyReleaseUpdate(p)
			if err == nil || writes != 1 {
				t.Fatalf("want a stop before the second write, got %d writes and %v", writes, err)
			}
			if !c.blocks {
				return
			}
			before := homeFiles(t, o.Home)
			if _, err := (Engine{}).Recover(o.StateDir); err == nil {
				t.Fatal("recover used a damaged package")
			}
			if !maps.Equal(homeFiles(t, o.Home), before) {
				t.Fatal("a refused recover changed a file")
			}
		})
	}
}

func homeFiles(t *testing.T, home string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files[path] = get(t, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
