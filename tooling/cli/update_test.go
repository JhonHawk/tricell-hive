package main

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
	"tricell-hive/integrations/agents"
	"tricell-hive/integrations/target"
	"tricell-hive/tooling/distribution"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/viewer"
)

// requireGit skips the test when Git is not available, since these tests
// build real Git repositories and run real `git archive` output through the
// adapter and distribution.Extract.
func requireGit(t *testing.T) string {
	t.Helper()
	path, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found in PATH")
	}
	return path
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := testGitCommand(t, dir, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// gitInitLocal initializes dir as a Git repository. Its commits go through
// gitRun, whose testGitCommand fixes the identity and reads no global
// configuration.
func gitInitLocal(t *testing.T, dir string) {
	t.Helper()
	gitRun(t, dir, "init", "-q")
}

func gitCommitAll(t *testing.T, dir, message string) string {
	t.Helper()
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", message)
	return strings.TrimSpace(gitRun(t, dir, "rev-parse", "HEAD"))
}

func skillBody(text string) string {
	return "---\nname: workspace-conventions\ndescription: Organize records.\n---\n" + text
}

// writeUpdateCatalog writes the minimal catalog tasks.md's T3 test setup
// calls for: the global instruction, a skill, an agent role and the synthetic
// agent profiles (modelsProfileFixture) (management's own helpers, mirrored
// here per tasks.md, are unexported and not reusable across packages).
func writeUpdateCatalog(t *testing.T, dir, skill string) {
	t.Helper()
	putCharacterization(t, filepath.Join(dir, management.GlobalSource), "# Rules\nKeep user content.\n")
	putCharacterization(t, filepath.Join(dir, management.SkillSource), skill)
	profiles, err := os.ReadFile(filepath.FromSlash(modelsProfileFixture))
	if err != nil {
		t.Fatal(err)
	}
	putCharacterization(t, filepath.Join(dir, agents.ProfilesSource), string(profiles))
	putCharacterization(t, filepath.Join(dir, "content/agents/design/test-agent.md"), "---\nname: test-agent\ndescription: Test role\nmodel_profile: execution\naccess_profile: observe\n---\nUse evidence.\n")
}

type updateEnv struct {
	home, stateDir, repo string
}

func newUpdateEnv(t *testing.T) updateEnv {
	t.Helper()
	base, err := target.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e := updateEnv{home: filepath.Join(base, "home"), stateDir: filepath.Join(base, "state"), repo: filepath.Join(base, "repo")}
	if err := os.MkdirAll(e.home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(e.repo, 0700); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e updateEnv) sharedSkillPath() string {
	return filepath.Join(e.home, ".agents", "skills", "workspace-conventions", "SKILL.md")
}

func (e updateEnv) args(extra ...string) []string {
	return append([]string{"--home", e.home, "--state-dir", e.stateDir, "--source", e.repo}, extra...)
}

func installDirect(t *testing.T, home, stateDir, source string, hosts []string) management.Plan {
	t.Helper()
	o := management.Options{Scope: "user", Home: home, StateDir: stateDir, Source: source, Hosts: hosts}
	p, err := management.BuildPlan("install", o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (management.Engine{}).Apply(p); err != nil {
		t.Fatal(err)
	}
	return p
}

// installFromCommit installs commit's content directly (not through update,
// so no host needs to be registered yet), but through the same git
// archive/extract pipeline update.go uses, so file modes come out
// Git-normalized (644/755) exactly as a later `hive update` would produce
// them. Installing straight from putCharacterization's fixture files
// instead (mode 0640) would make an otherwise content-identical later
// commit look changed on file mode alone, which is a fixture artifact, not
// a real difference between two commits with identical catalogue content.
func installFromCommit(t *testing.T, home, stateDir, repo, commit string, hosts []string) {
	t.Helper()
	gitPath := requireGit(t)
	raw, err := archiveGitCommit(t.Context(), gitPath, os.Environ(), repo, commit, "hive-baseline")
	if err != nil {
		t.Fatal(err)
	}
	gz, err := adaptGitArchive(raw)
	if err != nil {
		t.Fatal(err)
	}
	dest, err := target.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, err := distribution.Extract(gz, dest)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(root))
	installDirect(t, home, stateDir, root, hosts)
}

func stateBytes(t *testing.T, stateDir string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(stateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// newUpdateFixtureWithPendingCommit builds the shared setup tasks.md
// describes for AC1-AC3: a Git repository whose first commit is already
// installed for two hosts, a second commit that changes the skill (the
// commit `hive update` must resolve to by default, since --rev defaults to
// HEAD), and an uncommitted change on top of it that `update` must never
// pick up.
func newUpdateFixtureWithPendingCommit(t *testing.T) (env updateEnv, commit2 string) {
	t.Helper()
	requireGit(t)
	env = newUpdateEnv(t)
	writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
	gitInitLocal(t, env.repo)
	gitCommitAll(t, env.repo, "init")
	installDirect(t, env.home, env.stateDir, env.repo, []string{"codex", "claude"})

	putCharacterization(t, filepath.Join(env.repo, management.SkillSource), skillBody("Preserve evidence, updated.\n"))
	commit2 = gitCommitAll(t, env.repo, "update skill")

	// Left uncommitted on purpose: update must resolve HEAD (commit2), not
	// this dirty working tree content.
	putCharacterization(t, filepath.Join(env.repo, management.SkillSource), skillBody("Preserve evidence, DIRTY UNCOMMITTED.\n"))

	return env, commit2
}

// TestUpdateInteractiveResolvesCommitAndApplies covers AC1: in an
// interactive terminal, `hive update` resolves the requested revision,
// shows the summary for the registered hosts, applies on "y", and installs
// the resolved commit's content rather than the dirty working tree.
func TestUpdateInteractiveResolvesCommitAndApplies(t *testing.T) {
	env, commit2 := newUpdateFixtureWithPendingCommit(t)
	var out bytes.Buffer
	if err := update(env.args(), strings.NewReader("y\n"), &out, true); err != nil {
		t.Fatalf("update: %v\noutput:\n%s", err, out.String())
	}
	body, err := os.ReadFile(env.sharedSkillPath())
	if err != nil {
		t.Fatal(err)
	}
	if want := skillBody("Preserve evidence, updated.\n"); string(body) != want {
		t.Fatalf("installed content mismatch:\ngot:  %q\nwant: %q", body, want)
	}
	got := out.String()
	for _, want := range []string{"codex", "claude", commit2[:12], "HEAD"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected update output to mention %q, got:\n%s", want, got)
		}
	}
}

// TestUpdateDryRunChangesNothing covers AC2: --dry-run shows the same
// summary and changes neither the manager's state nor the installed
// destinations, with and without an interactive terminal.
func TestUpdateDryRunChangesNothing(t *testing.T) {
	for _, interactive := range []bool{true, false} {
		t.Run(fmt.Sprintf("interactive=%v", interactive), func(t *testing.T) {
			env, commit2 := newUpdateFixtureWithPendingCommit(t)
			before := stateBytes(t, env.stateDir)
			var out bytes.Buffer
			if err := update(env.args("--dry-run"), strings.NewReader(""), &out, interactive); err != nil {
				t.Fatalf("update --dry-run: %v", err)
			}
			if after := stateBytes(t, env.stateDir); string(before) != string(after) {
				t.Fatal("--dry-run changed manager state")
			}
			body, err := os.ReadFile(env.sharedSkillPath())
			if err != nil {
				t.Fatal(err)
			}
			if want := skillBody("Preserve evidence.\n"); string(body) != want {
				t.Fatal("--dry-run changed the installed destination")
			}
			if !strings.Contains(out.String(), "Preview: installation was not changed.") {
				t.Fatalf("expected the dry-run notice, got:\n%s", out.String())
			}
			if !strings.Contains(out.String(), commit2[:12]) {
				t.Fatalf("expected the summary to name the resolved commit, got:\n%s", out.String())
			}
		})
	}
}

// TestUpdateNonInteractiveRequiresOutOrDryRun covers the first half of AC3:
// without a terminal, without --dry-run and without --out, update fails
// before changing anything and names --out.
func TestUpdateNonInteractiveRequiresOutOrDryRun(t *testing.T) {
	env, _ := newUpdateFixtureWithPendingCommit(t)
	before := stateBytes(t, env.stateDir)
	err := update(env.args(), strings.NewReader(""), io.Discard, false)
	if err == nil || !strings.Contains(err.Error(), "--out") {
		t.Fatalf("expected an error naming --out, got %v", err)
	}
	if after := stateBytes(t, env.stateDir); string(before) != string(after) {
		t.Fatal("the failed non-interactive update changed manager state")
	}
}

// TestUpdateNonInteractiveWithOutSavesApplicablePlan covers the second half
// of AC3: --out saves a plan carrying the full source commit, which `hive
// apply --plan FILE` applies successfully.
func TestUpdateNonInteractiveWithOutSavesApplicablePlan(t *testing.T) {
	env, commit2 := newUpdateFixtureWithPendingCommit(t)
	planFile := filepath.Join(filepath.Dir(env.stateDir), "update.plan.json")
	var out bytes.Buffer
	if err := update(env.args("--out", planFile), strings.NewReader(""), &out, false); err != nil {
		t.Fatalf("update --out: %v", err)
	}
	if !strings.Contains(out.String(), "hive apply --plan "+planFile) {
		t.Fatalf("expected the output to name hive apply --plan %s, got:\n%s", planFile, out.String())
	}
	saved, err := management.LoadPlan(planFile)
	if err != nil {
		t.Fatalf("saved plan does not load: %v", err)
	}
	if saved.SourceCommit != commit2 {
		t.Fatalf("expected the saved plan to carry the full source commit %s, got %q", commit2, saved.SourceCommit)
	}
	if err := run([]string{"apply", "--plan", planFile}); err != nil {
		t.Fatalf("hive apply --plan %s: %v", planFile, err)
	}
	body, err := os.ReadFile(env.sharedSkillPath())
	if err != nil {
		t.Fatal(err)
	}
	if want := skillBody("Preserve evidence, updated.\n"); string(body) != want {
		t.Fatal("applying the saved plan did not install the resolved commit's content")
	}
}

// TestUpdateRejectsBadRevSourceOrMissingGit covers AC4: a leading-dash rev,
// an unknown commit, a --source that is not a Git checkout, and a PATH
// without git each fail with a clear error before anything is written.
func TestUpdateRejectsBadRevSourceOrMissingGit(t *testing.T) {
	env, _ := newUpdateFixtureWithPendingCommit(t)
	before := stateBytes(t, env.stateDir)

	t.Run("rev starts with dash", func(t *testing.T) {
		if err := update(env.args("--rev", "-x"), strings.NewReader(""), io.Discard, false); err == nil {
			t.Fatal("expected an error for a leading-dash --rev")
		}
	})
	t.Run("unknown commit", func(t *testing.T) {
		if err := update(env.args("--rev", strings.Repeat("f", 40)), strings.NewReader(""), io.Discard, false); err == nil {
			t.Fatal("expected an error for an unknown commit")
		}
	})
	t.Run("source is not a Git checkout", func(t *testing.T) {
		notGit := t.TempDir()
		if err := update([]string{"--home", env.home, "--state-dir", env.stateDir, "--source", notGit}, strings.NewReader(""), io.Discard, false); err == nil {
			t.Fatal("expected an error for a non-Git --source")
		}
	})
	t.Run("git missing from PATH", func(t *testing.T) {
		t.Setenv("PATH", "")
		err := update(env.args(), strings.NewReader(""), io.Discard, false)
		if err == nil || !strings.Contains(err.Error(), "install.sh") {
			t.Fatalf("expected a Git-missing error naming install.sh, got %v", err)
		}
	})

	if after := stateBytes(t, env.stateDir); string(before) != string(after) {
		t.Fatal("a rejected update changed manager state")
	}
}

func extractDirs(t *testing.T, tmp string) []string {
	t.Helper()
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".hive-extract-") {
			names = append(names, e.Name())
		}
	}
	return names
}

// TestUpdateCleansUpExtractionDirOnSuccessAndFailure covers AC5: the
// `.hive-extract-*` directory Extract creates under TMPDIR is gone after
// update returns, whether it succeeds or fails after extraction.
func TestUpdateCleansUpExtractionDirOnSuccessAndFailure(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		env, _ := newUpdateFixtureWithPendingCommit(t)
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)
		var out bytes.Buffer
		if err := update(env.args(), strings.NewReader("y\n"), &out, true); err != nil {
			t.Fatalf("update: %v\noutput:\n%s", err, out.String())
		}
		if leftover := extractDirs(t, tmp); len(leftover) != 0 {
			t.Fatalf("leftover extraction directories after success: %v", leftover)
		}
	})
	t.Run("failure after extraction", func(t *testing.T) {
		env, _ := newUpdateFixtureWithPendingCommit(t)
		// Two agent files sharing one role name: validateRelease rejects
		// this catalogue only after BuildPlan reads it from the extracted
		// tree, i.e. after Extract has already run. No hook is used.
		putCharacterization(t, filepath.Join(env.repo, "content/agents/other/test-agent.md"), "---\nname: test-agent\ndescription: Duplicate role name\nmodel_profile: execution\naccess_profile: observe\n---\nDuplicate.\n")
		gitCommitAll(t, env.repo, "duplicate role")
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp)
		if err := update(env.args(), strings.NewReader(""), io.Discard, false); err == nil {
			t.Fatal("expected an error for a duplicate agent role name")
		}
		if leftover := extractDirs(t, tmp); len(leftover) != 0 {
			t.Fatalf("leftover extraction directories after a post-extraction failure: %v", leftover)
		}
	})
}

// TestUpdateRecordsCommitWhenContentUnchanged covers the "mismo contenido"
// case: a second update whose commit only changes a file outside content/
// produces an identical release ("unchanged") and still records its own
// commit, alongside the first one.
func TestUpdateRecordsCommitWhenContentUnchanged(t *testing.T) {
	requireGit(t)
	env := newUpdateEnv(t)
	writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
	gitInitLocal(t, env.repo)
	commit1 := gitCommitAll(t, env.repo, "init")
	installFromCommit(t, env.home, env.stateDir, env.repo, commit1, []string{"codex", "claude"})

	var out1 bytes.Buffer
	if err := update(env.args(), strings.NewReader(""), &out1, false); err != nil {
		t.Fatalf("first update (same content as installed): %v\noutput:\n%s", err, out1.String())
	}
	if !strings.Contains(out1.String(), "already up to date") {
		t.Fatalf("expected the first update to report no change, got:\n%s", out1.String())
	}

	putCharacterization(t, filepath.Join(env.repo, "README.md"), "notes outside the catalogue\n")
	commit2 := gitCommitAll(t, env.repo, "unrelated change")

	var out2 bytes.Buffer
	if err := update(env.args(), strings.NewReader(""), &out2, false); err != nil {
		t.Fatalf("second update (unrelated file change): %v\noutput:\n%s", err, out2.String())
	}
	if !strings.Contains(out2.String(), "already up to date") {
		t.Fatalf("expected the second update to report no change, got:\n%s", out2.String())
	}

	entries, err := management.Releases(management.Options{Scope: "user", Home: env.home, StateDir: env.stateDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one release (identical content), got %d", len(entries))
	}
	if len(entries[0].Commits) != 2 || entries[0].Commits[0] != commit1 || entries[0].Commits[1] != commit2 {
		t.Fatalf("expected both commits recorded once each in order, got %+v", entries[0].Commits)
	}
}

// TestAdaptGitArchivePassesThroughDistributionExtract is the adapter test
// tasks.md asks for: real `git archive --format=tar --prefix=…/` output,
// with its pax global header and trailing-slash directory names, extracted
// successfully by distribution.Extract once normalized.
func TestAdaptGitArchivePassesThroughDistributionExtract(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	writeUpdateCatalog(t, dir, skillBody("Preserve evidence.\n"))
	gitInitLocal(t, dir)
	commit := gitCommitAll(t, dir, "init")

	// A commit, not the tree archiveGitCommit archives, so the output holds
	// the pax global header the adapter must drop.
	raw, err := testGitCommand(t, dir, "archive", "--format=tar", "--prefix=hive-test/", commit).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("pax_global_header")) {
		t.Fatal("test setup: expected git archive to emit a pax global header entry")
	}
	if !bytes.Contains(raw, []byte("hive-test/")) {
		t.Fatal("test setup: expected git archive to emit the prefix directory with a trailing slash")
	}

	gz, err := adaptGitArchive(raw)
	if err != nil {
		t.Fatalf("adaptGitArchive: %v", err)
	}
	root, err := distribution.Extract(gz, t.TempDir())
	if err != nil {
		t.Fatalf("distribution.Extract rejected the adapted archive: %v", err)
	}
	if filepath.Base(root) != "hive-test" {
		t.Fatalf("unexpected extraction root: %s", root)
	}
	if _, err := os.Stat(filepath.Join(root, management.GlobalSource)); err != nil {
		t.Fatalf("expected the global instruction file in the extracted tree: %v", err)
	}
}

// filterDriver is one filter driver of a test repository: the file it is
// assigned to through .gitattributes, its command kind, whether it is defined
// in the repository's config or only in the global config file, and the
// marker its command leaves when it runs.
type filterDriver struct {
	name, file, kind string
	global           bool
}

// newFilteredRepo commits one file per driver holding "clean\n", assigns
// each file to its driver, then defines each driver as required, with a
// command that leaves a marker named after the driver and fails or rewrites
// its input. It returns the repository, the commit, the environment for Git
// (with the global config file) and the markers directory.
func newFilteredRepo(t *testing.T, drivers []filterDriver) (dir, commit string, env []string, markers string) {
	t.Helper()
	dir, markers = t.TempDir(), t.TempDir()
	gitInitLocal(t, dir)
	var attributes strings.Builder
	for _, d := range drivers {
		fmt.Fprintf(&attributes, "%s filter=%s\n", d.file, d.name)
		if err := os.WriteFile(filepath.Join(dir, d.file), []byte("clean\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte(attributes.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	commit = gitCommitAll(t, dir, "init")
	globalConfig := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(globalConfig, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, d := range drivers {
		marker := filepath.Join(markers, strings.NewReplacer("=", "_", ".", "_").Replace(d.name))
		command := "sh -c 'touch " + marker + "; sed s/^/SMUDGED-/'"
		if d.kind == "process" {
			command = "sh -c 'touch " + marker + "; exit 1'"
		}
		config := []string{"config"}
		if d.global {
			config = append(config, "--file", globalConfig)
		}
		gitRun(t, dir, append(config, "filter."+d.name+"."+d.kind, command)...)
		gitRun(t, dir, append(config, "filter."+d.name+".required", "true")...)
	}
	env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+globalConfig, "GIT_CONFIG_SYSTEM=/dev/null")
	return dir, commit, env, markers
}

// ranDrivers lists the markers the drivers' commands left.
func ranDrivers(t *testing.T, markers string) []string {
	t.Helper()
	entries, err := os.ReadDir(markers)
	if err != nil {
		t.Fatal(err)
	}
	var ran []string
	for _, entry := range entries {
		ran = append(ran, entry.Name())
	}
	return ran
}

// TestArchiveGitCommitRunsNoFilterDriver archives a commit whose
// .gitattributes assigns files to required smudge and process drivers, one
// with a dotted name and one defined only in the global config file: the
// archive must run none of them and hold the committed bytes.
func TestArchiveGitCommitRunsNoFilterDriver(t *testing.T) {
	gitPath := requireGit(t)
	drivers := []filterDriver{
		{name: "mark", file: "a.s", kind: "smudge"},
		{name: "proc", file: "b.p", kind: "process"},
		{name: "a.b", file: "c.d", kind: "smudge"},
		{name: "glob", file: "d.g", kind: "smudge", global: true},
	}
	dir, commit, env, markers := newFilteredRepo(t, drivers)

	raw, err := archiveGitCommit(t.Context(), gitPath, env, dir, commit, "hive-test")
	if ran := ranDrivers(t, markers); len(ran) > 0 {
		t.Errorf("filter drivers ran during git archive: %v", ran)
	}
	if err != nil {
		t.Fatalf("archiveGitCommit: %v", err)
	}
	reader := tar.NewReader(bytes.NewReader(raw))
	got := map[string]string{}
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		got[header.Name] = string(body)
	}
	for _, d := range drivers {
		if name := "hive-test/" + d.file; got[name] != "clean\n" {
			t.Errorf("%s = %q, want the committed %q", name, got[name], "clean\n")
		}
	}
}

// TestArchiveGitCommitRejectsDriverNameWithEquals covers a driver whose name
// holds "=", which a -c override cannot name: archiveGitCommit must fail
// before git archive runs, naming the driver.
func TestArchiveGitCommitRejectsDriverNameWithEquals(t *testing.T) {
	gitPath := requireGit(t)
	dir, commit, env, markers := newFilteredRepo(t, []filterDriver{
		{name: "mark", file: "a.s", kind: "smudge"},
		{name: "x=y", file: "b.e", kind: "smudge"},
	})

	_, err := archiveGitCommit(t.Context(), gitPath, env, dir, commit, "hive-test")
	if ran := ranDrivers(t, markers); len(ran) > 0 {
		t.Errorf("filter drivers ran: %v", ran)
	}
	if err == nil || !strings.Contains(err.Error(), `"x=y"`) {
		t.Fatalf("archiveGitCommit error = %v, want one naming the driver \"x=y\"", err)
	}
}

// TestArchiveGitCommitReadsFilterConfigStrictly covers the config listing
// archiveGitCommit reads before archiving: a key outside the filter section
// fails before git archive runs, and a filter key with no driver name lets
// the archive run.
func TestArchiveGitCommitReadsFilterConfigStrictly(t *testing.T) {
	for _, tc := range []struct {
		name, keys  string
		wantArchive bool
	}{
		{name: "foreign key fails closed", keys: `core.fsmonitor\0`, wantArchive: false},
		{name: "key without driver is skipped", keys: `filter.foo\0`, wantArchive: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			marker := filepath.Join(dir, "archive-ran")
			fake := filepath.Join(dir, "git")
			script := "#!/bin/sh\ncase \"$*\" in\n*' config '*) printf '" + tc.keys + "'; exit 0;;\n*' archive '*) touch " + marker + "; printf tar; exit 0;;\nesac\nexit 2\n"
			if err := os.WriteFile(fake, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			_, err := archiveGitCommit(t.Context(), fake, os.Environ(), t.TempDir(), strings.Repeat("a", 40), "hive-x")
			_, statErr := os.Stat(marker)
			if ran := statErr == nil; ran != tc.wantArchive {
				t.Fatalf("git archive ran = %v, want %v (err %v)", ran, tc.wantArchive, err)
			}
			if (err == nil) != tc.wantArchive {
				t.Fatalf("archiveGitCommit error = %v, want error %v", err, !tc.wantArchive)
			}
		})
	}
}

// signatureBlocks are fake signature blocks, one per format Git verifies
// with its own program setting; Git picks the program from the block's
// first line, whatever the block's content.
var signatureBlocks = map[string]string{
	"openpgp": "-----BEGIN PGP SIGNATURE-----\n\nAAAA\n-----END PGP SIGNATURE-----",
	"x509":    "-----BEGIN SIGNED MESSAGE-----\n\nAAAA\n-----END SIGNED MESSAGE-----",
	"ssh":     "-----BEGIN SSH SIGNATURE-----\nAAAA\n-----END SSH SIGNATURE-----",
}

// writeSignedCommit commits dir's index as a commit carrying the format's
// fake signature block, moves HEAD to it and returns its hash.
func writeSignedCommit(t *testing.T, dir, format string) string {
	t.Helper()
	tree := strings.TrimSpace(gitRun(t, dir, "write-tree"))
	signature := strings.ReplaceAll(signatureBlocks[format], "\n", "\n ")
	object := "tree " + tree + "\n"
	if parent, err := testGitCommand(t, dir, "rev-parse", "--verify", "--quiet", "HEAD").Output(); err == nil {
		object += "parent " + strings.TrimSpace(string(parent)) + "\n"
	}
	object += "author t <t@example.com> 1 +0000\ncommitter t <t@example.com> 1 +0000\ngpgsig " + signature + "\n\nsigned\n"
	cmd := testGitCommand(t, dir, "hash-object", "-t", "commit", "-w", "--stdin")
	cmd.Stdin = strings.NewReader(object)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git hash-object: %v", err)
	}
	commit := strings.TrimSpace(string(out))
	gitRun(t, dir, "update-ref", "HEAD", commit)
	return commit
}

// signatureProgramConfig writes a global Git config file naming, for every
// signature format, a program that leaves a marker named after the format,
// and returns the file and the markers directory.
func signatureProgramConfig(t *testing.T) (globalConfig, markers string) {
	t.Helper()
	bin, markers := t.TempDir(), t.TempDir()
	allowedSigners := filepath.Join(bin, "allowed-signers")
	if err := os.WriteFile(allowedSigners, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var config strings.Builder
	config.WriteString("[gpg \"ssh\"]\n\tallowedSignersFile = " + allowedSigners + "\n")
	for format, key := range map[string]string{"openpgp": "gpg.program", "x509": "gpg.x509.program", "ssh": "gpg.ssh.program"} {
		program := filepath.Join(bin, format)
		if err := os.WriteFile(program, []byte("#!/bin/sh\ntouch "+filepath.Join(markers, format)+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		section, name, _ := strings.Cut(strings.TrimSuffix(key, ".program"), ".")
		if name == "" {
			config.WriteString("[" + section + "]\n\tprogram = " + program + "\n")
		} else {
			config.WriteString("[" + section + " \"" + name + "\"]\n\tprogram = " + program + "\n")
		}
	}
	globalConfig = filepath.Join(bin, "gitconfig")
	if err := os.WriteFile(globalConfig, []byte(config.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	return globalConfig, markers
}

// gitAtLeast reports whether the Git at gitPath is at least major.minor.
func gitAtLeast(t *testing.T, gitPath string, major, minor int) bool {
	t.Helper()
	out, err := exec.Command(gitPath, "version").Output()
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(out))
	if len(fields) < 3 {
		t.Fatalf("unexpected git version output %q", out)
	}
	parts := strings.SplitN(fields[2], ".", 3)
	gotMajor, err1 := strconv.Atoi(parts[0])
	gotMinor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		t.Fatalf("unexpected git version %q", fields[2])
	}
	return gotMajor > major || gotMajor == major && gotMinor >= minor
}

// requireSignatureCheck runs `git log --format=%G?` on commit with env and
// fails the test unless the format's marker program ran, so a test that
// expects no marker cannot pass because Git never tried to verify; it then
// clears the markers.
func requireSignatureCheck(t *testing.T, gitPath string, env []string, dir, commit, markers, format string) {
	t.Helper()
	cmd := exec.Command(gitPath, "-C", dir, "log", "-1", "--format=%G?", commit)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git log --format=%%G?: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(markers, format)); err != nil {
		t.Fatalf("test setup: git log did not run the %s signature program: %v", format, err)
	}
	if err := os.RemoveAll(markers); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(markers, 0o700); err != nil {
		t.Fatal(err)
	}
}

// signatureFormats lists the formats the installed Git verifies: SSH
// signatures from Git 2.34.
func signatureFormats(t *testing.T, gitPath string) []string {
	t.Helper()
	formats := []string{"openpgp", "x509"}
	if gitAtLeast(t, gitPath, 2, 34) {
		formats = append(formats, "ssh")
	}
	return formats
}

// TestArchiveGitCommitRunsNoSignatureProgram archives a signed commit whose
// .gitattributes marks a file holding a signature placeholder export-subst,
// with a signature program configured for every format in the global config
// file: the archive must run none of them.
func TestArchiveGitCommitRunsNoSignatureProgram(t *testing.T) {
	gitPath := requireGit(t)
	if !gitAtLeast(t, gitPath, 2, 32) {
		t.Skip("GIT_CONFIG_GLOBAL needs Git 2.32")
	}
	for _, format := range signatureFormats(t, gitPath) {
		t.Run(format, func(t *testing.T) {
			dir := t.TempDir()
			gitInitLocal(t, dir)
			putCharacterization(t, filepath.Join(dir, ".gitattributes"), "f export-subst\n")
			putCharacterization(t, filepath.Join(dir, "f"), "$Format:%G?$\n")
			gitRun(t, dir, "add", "-A")
			commit := writeSignedCommit(t, dir, format)
			globalConfig, markers := signatureProgramConfig(t)
			env := append(os.Environ(), "GIT_CONFIG_GLOBAL="+globalConfig, "GIT_CONFIG_SYSTEM=/dev/null")
			requireSignatureCheck(t, gitPath, env, dir, commit, markers, format)

			if _, err := archiveGitCommit(t.Context(), gitPath, env, dir, commit, "hive-test"); err != nil {
				t.Fatalf("archiveGitCommit: %v", err)
			}
			if ran := ranDrivers(t, markers); len(ran) > 0 {
				t.Fatalf("signature programs ran during git archive: %v", ran)
			}
		})
	}
}

// TestUpdateSourceDryRunRunsNoSignatureProgram runs hive update --source
// --dry-run on a checkout whose HEAD is a signed commit with an export-subst
// signature placeholder, with a signature program configured for every format
// in the global config file: the preview must run none of them.
func TestUpdateSourceDryRunRunsNoSignatureProgram(t *testing.T) {
	gitPath := requireGit(t)
	if !gitAtLeast(t, gitPath, 2, 32) {
		t.Skip("GIT_CONFIG_GLOBAL needs Git 2.32")
	}
	env := newUpdateEnv(t)
	writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
	gitInitLocal(t, env.repo)
	gitCommitAll(t, env.repo, "init")
	installDirect(t, env.home, env.stateDir, env.repo, []string{"codex"})
	putCharacterization(t, filepath.Join(env.repo, ".gitattributes"), "f export-subst\n")
	putCharacterization(t, filepath.Join(env.repo, "f"), "$Format:%G?$\n")
	gitRun(t, env.repo, "add", "-A")
	commit := writeSignedCommit(t, env.repo, "openpgp")
	globalConfig, markers := signatureProgramConfig(t)
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	requireSignatureCheck(t, gitPath, os.Environ(), env.repo, commit, markers, "openpgp")

	var out bytes.Buffer
	if err := update(env.args("--dry-run"), strings.NewReader(""), &out, false); err != nil {
		t.Fatalf("update --dry-run: %v\noutput:\n%s", err, out.String())
	}
	if ran := ranDrivers(t, markers); len(ran) > 0 {
		t.Fatalf("signature programs ran during update --dry-run: %v", ran)
	}
}

// TestArchiveGitCommitKeepsExportIgnoreAndFormat archives a commit whose
// .gitattributes marks one path export-ignore and one file export-subst: the
// ignored path stays out and the placeholder stays as committed.
func TestArchiveGitCommitKeepsExportIgnoreAndFormat(t *testing.T) {
	gitPath := requireGit(t)
	dir := t.TempDir()
	gitInitLocal(t, dir)
	putCharacterization(t, filepath.Join(dir, ".gitattributes"), "hide export-ignore\nf export-subst\n")
	putCharacterization(t, filepath.Join(dir, "hide"), "hidden\n")
	putCharacterization(t, filepath.Join(dir, "f"), "$Format:%H$\n")
	commit := gitCommitAll(t, dir, "init")

	raw, err := archiveGitCommit(t.Context(), gitPath, os.Environ(), dir, commit, "hive-test")
	if err != nil {
		t.Fatalf("archiveGitCommit: %v", err)
	}
	got := map[string]string{}
	reader := tar.NewReader(bytes.NewReader(raw))
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		got[header.Name] = string(body)
	}
	if _, ok := got["hive-test/hide"]; ok {
		t.Error("hive-test/hide is in the archive, want it left out by export-ignore")
	}
	if got["hive-test/f"] != "$Format:%H$\n" {
		t.Errorf("hive-test/f = %q, want the committed %q", got["hive-test/f"], "$Format:%H$\n")
	}
}

// TestUpdateSourceReturnsWhenGitHangs runs hive update --source with a fake
// git that hangs, once in rev-parse and once in archive, each time through a
// child that keeps the command's stdout and stderr open: update must stop
// Git once the deadline passes and report it, and no process Git started may
// outlive it.
func TestUpdateSourceReturnsWhenGitHangs(t *testing.T) {
	env := newUpdateEnv(t)
	writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
	installDirect(t, env.home, env.stateDir, env.repo, []string{"claude"})
	hang := "sleep 30 & echo $! > \"$PIDFILE\"; wait"
	for _, tc := range []struct {
		name, script string
		wantArchive  bool
	}{
		{name: "rev-parse", script: "*' rev-parse '*) " + hang + ";;\n"},
		{name: "archive", wantArchive: true, script: "*' rev-parse '*) echo " + strings.Repeat("a", 40) + ";;\n*' config '*) exit 1;;\n*' archive '*) touch \"$ARCHIVE_MARKER\"; " + hang + ";;\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			pidFile := filepath.Join(bin, "sleep.pid")
			marker := filepath.Join(bin, "archive-reached")
			script := "#!/bin/sh\ncase \"$*\" in\n*--local-env-vars*) ;;\n" + tc.script + "*) exit 2;;\nesac\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if raw, err := os.ReadFile(pidFile); err == nil {
					if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && pid > 0 {
						_ = syscall.Kill(pid, syscall.SIGKILL)
					}
				}
			})
			t.Setenv("PATH", bin+string(os.PathListSeparator)+"/usr/bin:/bin")
			t.Setenv("PIDFILE", pidFile)
			t.Setenv("ARCHIVE_MARKER", marker)
			old := updateGitTimeout
			updateGitTimeout = time.Second
			t.Cleanup(func() { updateGitTimeout = old })

			done := make(chan error, 1)
			go func() {
				done <- update([]string{"--source", env.repo, "--rev", "HEAD", "--dry-run", "--home", env.home, "--state-dir", env.stateDir}, strings.NewReader(""), io.Discard, false)
			}()
			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), "git timed out after 1s") {
					t.Fatalf("update error = %v, want git timed out after 1s", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("hive update did not return after its Git deadline")
			}
			if _, err := os.Stat(marker); (err == nil) != tc.wantArchive {
				t.Fatalf("git archive reached = %v, want %v", err == nil, tc.wantArchive)
			}
			raw, err := os.ReadFile(pidFile)
			if err != nil {
				t.Fatalf("the fake git never started its child: %v", err)
			}
			pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
			if err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(2 * time.Second); processAlive(pid); time.Sleep(50 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("process %d that git started is still running after the deadline", pid)
				}
			}
		})
	}
}

// interruptingWriter runs interrupt at its first write: update writes the
// summary once planning is done, after its last Git call.
type interruptingWriter struct {
	bytes.Buffer
	interrupt func()
	once      sync.Once
}

func (w *interruptingWriter) Write(b []byte) (int, error) {
	w.once.Do(w.interrupt)
	return w.Buffer.Write(b)
}

// TestUpdateSourceStopsWhenInterruptedAfterGit covers a signal that arrives
// once the last Git call is done, while update extracts or plans: update must
// neither save the plan (--out) nor apply it, which on the no-change path
// would record the commit.
func TestUpdateSourceStopsWhenInterruptedAfterGit(t *testing.T) {
	requireGit(t)
	for _, tc := range []struct {
		name string
		out  bool
	}{{name: "out", out: true}, {name: "unchanged"}} {
		t.Run(tc.name, func(t *testing.T) {
			env := newUpdateEnv(t)
			writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
			gitInitLocal(t, env.repo)
			commit1 := gitCommitAll(t, env.repo, "init")
			installFromCommit(t, env.home, env.stateDir, env.repo, commit1, []string{"claude"})
			putCharacterization(t, filepath.Join(env.repo, "README.md"), "notes outside the catalogue\n")
			commit2 := gitCommitAll(t, env.repo, "unrelated change")

			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			old := updateSignalContext
			updateSignalContext = func() (context.Context, context.CancelFunc) { return ctx, func() {} }
			t.Cleanup(func() { updateSignalContext = old })
			planFile := filepath.Join(t.TempDir(), "update.plan")
			args := env.args()
			if tc.out {
				args = env.args("--out", planFile)
			}

			out := &interruptingWriter{interrupt: cancel}
			err := update(args, strings.NewReader(""), out, false)
			if !errors.Is(err, errUpdateInterrupted) {
				t.Errorf("update error = %v, want errUpdateInterrupted\noutput:\n%s", err, out.String())
			}
			if _, statErr := os.Stat(planFile); statErr == nil {
				t.Error("update saved the plan after the interrupt")
			}
			entries, err := management.Releases(management.Options{Scope: "user", Home: env.home, StateDir: env.stateDir})
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if slices.Contains(entry.Commits, commit2) {
					t.Errorf("update recorded commit %s after the interrupt", commit2)
				}
			}
		})
	}
}

// TestUpdateSourceStopsGitOnSIGHUP runs hive update as its own process with a
// fake git that hangs through a child, then sends hive SIGHUP, as closing its
// terminal does: neither git nor its child may outlive hive, although Git
// runs in its own session and the terminal's SIGHUP no longer reaches it.
func TestUpdateSourceStopsGitOnSIGHUP(t *testing.T) {
	env := newUpdateEnv(t)
	writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
	installDirect(t, env.home, env.stateDir, env.repo, []string{"claude"})
	bin := t.TempDir()
	gitPIDFile := filepath.Join(bin, "git.pid")
	childPIDFile := filepath.Join(bin, "child.pid")
	script := "#!/bin/sh\ncase \"$*\" in\n*--local-env-vars*) ;;\n*' rev-parse '*) echo $$ > \"$GIT_PIDFILE.tmp\"; mv \"$GIT_PIDFILE.tmp\" \"$GIT_PIDFILE\"; sleep 30 & echo $! > \"$CHILD_PIDFILE.tmp\"; mv \"$CHILD_PIDFILE.tmp\" \"$CHILD_PIDFILE\"; wait;;\n*) exit 2;;\nesac\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	readPID := func(path string) int {
		raw, err := os.ReadFile(path)
		if err != nil {
			return 0
		}
		pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
		return pid
	}
	t.Cleanup(func() {
		for _, path := range []string{gitPIDFile, childPIDFile} {
			if pid := readPID(path); pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})

	// Under nohup the test process inherits SIGHUP ignored. Catching it
	// here stops ignoring it, and exec resets a caught signal to default,
	// so the child still handles SIGHUP and covers H10.
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	defer signal.Stop(hup)

	cmd := exec.Command(os.Args[0], "update", "--source", env.repo, "--rev", "HEAD", "--dry-run", "--home", env.home, "--state-dir", env.stateDir)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "PATH=") && !strings.HasPrefix(kv, "HIVE_VIEW_TEST_SERVE=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "HIVE_VIEW_TEST_SERVE=1", "PATH="+bin+string(os.PathListSeparator)+"/usr/bin:/bin", "GIT_PIDFILE="+gitPIDFile, "CHILD_PIDFILE="+childPIDFile)
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	for deadline := time.Now().Add(10 * time.Second); readPID(childPIDFile) == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the fake git never started its child\noutput:\n%s", output.String())
		}
	}
	if err := cmd.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		t.Fatal("hive did not exit after SIGHUP")
	}
	for _, path := range []string{gitPIDFile, childPIDFile} {
		pid := readPID(path)
		for deadline := time.Now().Add(2 * time.Second); processAlive(pid); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("process %d (%s) is still running after hive exited on SIGHUP", pid, filepath.Base(path))
			}
		}
	}
}

// TestUpdateSourceKeepsIgnoredSignalsIgnored runs hive update as its own
// process started with SIGHUP or SIGINT ignored, as nohup or a shell's
// background job does, and sends it that signal while Git runs: update must
// leave the signal ignored and complete, not stop as interrupted.
func TestUpdateSourceKeepsIgnoredSignalsIgnored(t *testing.T) {
	realGit := requireGit(t)
	env := newUpdateEnv(t)
	writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
	gitInitLocal(t, env.repo)
	commit := gitCommitAll(t, env.repo, "init")
	installFromCommit(t, env.home, env.stateDir, env.repo, commit, []string{"claude"})
	exe, err := management.HiveExecutable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, trap string
		sig        syscall.Signal
	}{{name: "SIGHUP", trap: "HUP", sig: syscall.SIGHUP}, {name: "SIGINT", trap: "INT", sig: syscall.SIGINT}} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			started, resume := filepath.Join(bin, "started"), filepath.Join(bin, "resume")
			script := "#!/bin/sh\ncase \"$*\" in\n*--verify*) touch \"$GIT_STARTED\"; while [ ! -e \"$GIT_RESUME\" ]; do sleep 0.05; done;;\nesac\nexec \"$REAL_GIT\" \"$@\"\n"
			if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("/bin/sh", "-c", "trap '' "+tc.trap+"; exec \"$0\" \"$@\"", os.Args[0], "update", "--source", env.repo, "--rev", "HEAD", "--dry-run", "--home", env.home, "--state-dir", env.stateDir)
			for _, kv := range os.Environ() {
				if !strings.HasPrefix(kv, "PATH=") && !strings.HasPrefix(kv, "HIVE_VIEW_TEST_SERVE=") {
					cmd.Env = append(cmd.Env, kv)
				}
			}
			cmd.Env = append(cmd.Env, "HIVE_VIEW_TEST_SERVE=1", "PATH="+bin+string(os.PathListSeparator)+"/usr/bin:/bin", "REAL_GIT="+realGit, "GIT_STARTED="+started, "GIT_RESUME="+resume, "HIVE_TEST_EXECUTABLE="+exe)
			var output bytes.Buffer
			cmd.Stdout, cmd.Stderr = &output, &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			exited := make(chan error, 1)
			go func() { exited <- cmd.Wait() }()
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				if _, err := os.Stat(started); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("hive never reached git rev-parse\noutput:\n%s", output.String())
				}
			}
			if err := cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			time.Sleep(300 * time.Millisecond)
			if err := os.WriteFile(resume, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-exited:
				if err != nil || !strings.Contains(output.String(), "Preview: installation was not changed.") {
					t.Fatalf("update with %s ignored did not complete: %v\noutput:\n%s", tc.name, err, output.String())
				}
			case <-time.After(20 * time.Second):
				t.Fatal("hive did not exit")
			}
		})
	}
}

// TestArchiveGitCommitFailsPastSizeLimit covers an archive larger than the
// limit: the reader stops at the limit, so Git must be stopped rather than
// left blocked on a full pipe while the command waits for it.
func TestArchiveGitCommitFailsPastSizeLimit(t *testing.T) {
	fake := filepath.Join(t.TempDir(), "git")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\ncase \"$*\" in *' config '*) exit 1;; esac\nexec yes\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	old := archiveSizeLimit
	archiveSizeLimit = 1 << 10
	t.Cleanup(func() { archiveSizeLimit = old })

	done := make(chan error, 1)
	go func() {
		_, err := archiveGitCommit(t.Context(), fake, os.Environ(), t.TempDir(), strings.Repeat("a", 40), "hive-x")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "exceeds the package size limit") {
			t.Fatalf("expected a size-limit error, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("archiveGitCommit did not return after exceeding the size limit")
	}
}

func TestFilteredGitEnvDropsRepositoryOverrides(t *testing.T) {
	gitPath := requireGit(t)
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_INDEX_FILE", "GIT_CONFIG_PARAMETERS"} {
		t.Setenv(key, "/elsewhere")
	}
	t.Setenv("GIT_AUTHOR_NAME", "kept")
	env, err := filteredGitEnv(t.Context(), gitPath)
	if err != nil {
		t.Fatal(err)
	}
	var kept bool
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		switch key {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_INDEX_FILE", "GIT_CONFIG_PARAMETERS":
			t.Fatalf("%s reached the Git environment", key)
		case "GIT_AUTHOR_NAME":
			kept = true
		}
	}
	if !kept {
		t.Fatal("unrelated Git variables must be preserved")
	}
}

// TestUpdateOutSavesPlanWhenContentUnchanged: a script running
// `hive update --out FILE && hive apply --plan FILE` must find the plan even
// when the installation is already up to date; applying it records the commit.
func TestUpdateOutSavesPlanWhenContentUnchanged(t *testing.T) {
	requireGit(t)
	env := newUpdateEnv(t)
	writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
	gitInitLocal(t, env.repo)
	commit := gitCommitAll(t, env.repo, "init")
	installFromCommit(t, env.home, env.stateDir, env.repo, commit, []string{"codex"})
	before := stateBytes(t, env.stateDir)

	planFile := filepath.Join(filepath.Dir(env.home), "plan.json")
	if err := update(env.args("--out", planFile), strings.NewReader(""), io.Discard, false); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, stateBytes(t, env.stateDir)) {
		t.Fatal("update --out changed state")
	}
	p, err := management.LoadPlan(planFile)
	if err != nil {
		t.Fatalf("no applicable plan saved: %v", err)
	}
	if _, err := (management.Engine{}).Apply(p); err != nil {
		t.Fatal(err)
	}
	entries, err := management.Releases(management.Options{Scope: "user", Home: env.home, StateDir: env.stateDir})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || len(entries[0].Commits) != 1 || entries[0].Commits[0] != commit {
		t.Fatalf("expected the commit recorded by apply, got %+v", entries)
	}
}

// promptProbe answers the confirmation prompt and records whether any
// extraction directory still existed when the prompt was read.
type promptProbe struct {
	t        *testing.T
	tmp      string
	leftover []string
	answered bool
}

func (p *promptProbe) Read(b []byte) (int, error) {
	if p.answered {
		return 0, io.EOF
	}
	p.answered = true
	p.leftover = extractDirs(p.t, p.tmp)
	return copy(b, "n\n"), nil
}

// TestUpdateRemovesExtractionBeforeConfirmation covers the design's step 5:
// the plan freezes the source bytes, so the extracted commit is removed
// before the prompt, and an interrupt there leaves nothing behind.
func TestUpdateRemovesExtractionBeforeConfirmation(t *testing.T) {
	env, _ := newUpdateFixtureWithPendingCommit(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	probe := &promptProbe{t: t, tmp: tmp}
	var out bytes.Buffer
	if err := update(env.args(), probe, &out, true); err != nil {
		t.Fatalf("update: %v\noutput:\n%s", err, out.String())
	}
	if !probe.answered {
		t.Fatal("update never asked for confirmation")
	}
	if len(probe.leftover) != 0 {
		t.Fatalf("extraction directories still present at the prompt: %v", probe.leftover)
	}
}

func TestUpdateModeSelectors(t *testing.T) {
	for _, tc := range []struct {
		args   []string
		source bool
		rev    string
	}{{nil, false, "HEAD"}, {[]string{"--source", "."}, true, "HEAD"}, {[]string{"--rev", "v1"}, true, "v1"}} {
		f, err := parseUpdateFlags(tc.args)
		if err != nil || f.SourceMode != tc.source || f.Source != "." || f.Rev != tc.rev {
			t.Fatalf("selector %v: %+v %v", tc.args, f, err)
		}
	}

	for _, args := range [][]string{{"--version", "1.2.3", "--source", "."}, {"--version", "1.2.3", "--rev", "HEAD"}, {"--version", ""}, {"--source", ""}} {
		if _, err := parseUpdateFlags(args); err == nil {
			t.Errorf("accepted incompatible or empty selectors: %v", args)
		}
	}
	var out bytes.Buffer
	if err := update(nil, strings.NewReader(""), &out, false); err == nil || !strings.Contains(err.Error(), "--source") {
		t.Fatalf("bare development update: %v", err)
	}
}

func TestUpdateViewerIdentityNotice(t *testing.T) {
	state, err := target.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	paths := newViewPaths(state)
	if err = os.MkdirAll(paths.dir, 0700); err != nil {
		t.Fatal(err)
	}
	lock, err := viewer.AcquireLock(paths.lock, false)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	previous := viewClient.Transport
	t.Cleanup(func() { viewClient.Transport = previous })
	viewClient.Transport = updateHTTPBoundary(func(r *http.Request) (*http.Response, error) {
		body, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "state_dir": state})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})
	for _, tc := range []struct {
		name, product, revision, target, want string
		modified                              bool
	}{
		{"already current release", "1.2.3", "unknown", "1.2.3", "", false},
		{"different release", "1.0.0", "unknown", "1.2.3", "restart it separately", false},
		{"development identity", "dev", "unknown", "1.2.3", "cannot compare", false},
		{"missing identity", "", "", "1.2.3", "cannot compare", false},
		{"current source commit", "dev", strings.Repeat("a", 40), strings.Repeat("a", 40), "", false},
		{"different source commit", "dev", strings.Repeat("b", 40), strings.Repeat("a", 40), "restart it separately", false},
		{"unknown source commit", "dev", "unknown", strings.Repeat("a", 40), "cannot compare", false},
		{"modified release runtime", "1.2.3", "unknown", "1.2.3", "cannot compare", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := serverInfo{PID: os.Getpid(), Port: 12345, Token: "synthetic-update-viewer-token", StateDir: state, Version: tc.product, Revision: tc.revision, Modified: tc.modified}
			if err := writeServerInfo(paths, info); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			reportUpdateViewer(&out, state, tc.target)
			if tc.want == "" {
				if out.Len() != 0 {
					t.Fatalf("current release incorrectly needs restart: %s", out.String())
				}
			} else if !strings.Contains(out.String(), tc.want) {
				t.Fatalf("identity notice: %s", out.String())
			}
		})
	}
}

func TestUpdatePendingRecoveryCommandQuotesPaths(t *testing.T) {
	e := pendingReleaseUpdateError{journal: management.UpdateJournal{Plan: management.UpdatePlan{StateDir: "/Users/test/Library/Application Support/owner's hive", Package: distribution.UpdatePackageBinding{TargetExecutable: distribution.ExecutorIdentity{Path: "/Users/test/owner's release/bin/hive"}}}}}
	want := `'/Users/test/owner'\''s release/bin/hive' recover --state-dir '/Users/test/Library/Application Support/owner'\''s hive'`
	if got := e.Error(); !strings.Contains(got, want) {
		t.Fatalf("recovery command is not runnable:\n%s\nwant %s", got, want)
	}
}

func TestReleaseUpdateHookNotesKeepFutureCoreOpaque(t *testing.T) {
	_, schema := management.UpdateStateVersions()
	for _, stateVersion := range []int{schema + 1, schema} {
		t.Run(fmt.Sprintf("state-%d", stateVersion), func(t *testing.T) {
			notes, err := releaseUpdateHookNotes(management.UpdatePlan{CoreStateVersion: stateVersion, CorePlan: json.RawMessage(`{"future_schema":{"unknown":"payload"}}`), Hosts: []string{"codex"}})
			if err != nil || !strings.Contains(strings.Join(notes, "\n"), "/hooks") || !strings.Contains(strings.Join(notes, "\n"), "if prompted") {
				t.Fatalf("future executor lost actionable approval reminder: %v %v", notes, err)
			}
		})
	}
}

func TestUpdateDryRunGroupsDestinationsAndListsOnlyChangedFiles(t *testing.T) {
	requireGit(t)
	env := newUpdateEnv(t)
	writeUpdateCatalog(t, env.repo, skillBody("Preserve evidence.\n"))
	addCatalogSkills(t, env.repo, 120)
	gitInitLocal(t, env.repo)
	commit1 := gitCommitAll(t, env.repo, "init")
	installFromCommit(t, env.home, env.stateDir, env.repo, commit1, []string{"codex"})
	putCharacterization(t, filepath.Join(env.repo, "content/skills/bulk-skill-042/SKILL.md"), "---\nname: bulk-skill-042\ndescription: Bulk fixture.\n---\nChanged.\n")
	gitCommitAll(t, env.repo, "change one skill")
	var short, full bytes.Buffer
	if err := update(env.args("--dry-run"), strings.NewReader(""), &short, false); err != nil {
		t.Fatalf("update --dry-run: %v\n%s", err, short.String())
	}
	if err := update(env.args("--dry-run", "--full"), strings.NewReader(""), &full, false); err != nil {
		t.Fatalf("update --dry-run --full: %v\n%s", err, full.String())
	}
	if full.Len() <= defaultOutputCap {
		t.Fatalf("fixture too small to exercise the cap: --full printed %d bytes", full.Len())
	}
	if short.Len() > defaultOutputCap {
		t.Fatalf("default dry-run summary is %d bytes, over the %d cap:\n%s", short.Len(), defaultOutputCap, short.String())
	}
	changed := filepath.Join(env.home, ".agents/skills/bulk-skill-042/SKILL.md")
	if !strings.Contains(short.String(), "Files that change (1):\n") || !strings.Contains(short.String(), "\n  "+changed+"\n") {
		t.Fatalf("expected the changed file listed, got:\n%s", short.String())
	}
	if strings.Contains(short.String(), "bulk-skill-043") || !strings.Contains(full.String(), "bulk-skill-043") {
		t.Fatalf("only --full lists unchanged destinations:\n%s", short.String())
	}
}
