package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tricell-hive/integrations/target"
	"tricell-hive/tooling/durable"
	"tricell-hive/tooling/management"
)

// testVoiceID names the voice content/voices/testvoice.md carries in
// testdata/minimal-source, distinct from any real voice (jarvis, ...) so a
// test never depends on that content's own wording.
const testVoiceID = "testvoice"

// minimalTestSource returns the absolute path of testdata/minimal-source, a
// fixed synthetic Hive source with just enough content to exercise
// Install/Remove: content/guidance/global.md (every install plan writes it
// unconditionally), one voice (preamble.md and testvoice.md), and a minimal
// integrations/agent-profiles.json (required by the package
// manifest). Install/Remove behavior does not depend on which skills or
// agents a source carries, and a full real-tree install under -race
// dominated this package's run time. A test that writes into its source
// copies the tree first (copyMinimalSource); it never writes into testdata.
func minimalTestSource(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", "minimal-source"))
	if err != nil {
		t.Fatal(err)
	}
	// Resolve symlinks, as a checkout reached through a symlinked path must
	// still pass target.Safe, which rejects any symlink ancestor.
	if dir, err = filepath.EvalSymlinks(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// copyMinimalSource copies the minimal source into a fresh t.TempDir() and
// returns its path, for tests that add files to their source.
func copyMinimalSource(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	copyTree(t, minimalTestSource(t), dir)
	return dir
}

// TestMain turns off fsync for the whole test binary; it must run before any
// test touches the management layer.
func TestMain(m *testing.M) {
	// `hive view start` launches this executable as the server; run the
	// command line instead of the suite (view_command_test.go).
	if os.Getenv("HIVE_VIEW_TEST_SERVE") == "1" {
		durable.DisableForTests()
		// A test that runs a command which writes hooks names the checked-in
		// executable, as the suite below does.
		if exe := os.Getenv("HIVE_TEST_EXECUTABLE"); exe != "" {
			management.HiveExecutable = func() (string, error) { return exe, nil }
		}
		if err := run(os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "hive:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	durable.DisableForTests()
	// The tests call target.Safe, which Lstats every ancestor of a path, some
	// 700k times in temp homes. cmd/go records each call in a test log and
	// re-verifies it line by line when it looks up a cached result, which cost
	// minutes and gigabytes (#91). With no log file there is nothing to verify,
	// so the package is simply run each time. A missing or renamed internal flag
	// is ignored.
	disableTestLog()
	// The test binary and every t.TempDir() live under the temporary directory,
	// which the Grok hook refuses, so the executable is a checked-in file.
	exe, err := filepath.Abs(filepath.Join("testdata", "hive-test-executable"))
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		panic(err)
	}
	management.HiveExecutable = func() (string, error) { return exe, nil }
	os.Exit(m.Run())
}

// newHostsTestHome builds a fresh synthetic home and state directory, never
// touching the real user's own state. stateDir is a sibling of home, not
// nested under it, so assertHomesMatch (which walks home) never has to
// reason about the state directory's own journal/transaction bookkeeping;
// assertStateJSONMatches covers state.json on its own terms.
func newHostsTestHome(t *testing.T) (home, stateDir string) {
	t.Helper()
	parent := t.TempDir()
	home = filepath.Join(parent, "home")
	stateDir = filepath.Join(parent, "state")
	if err := os.MkdirAll(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	return home, stateDir
}

// installViaText builds a home through the plain text installer with an
// explicit --hosts (install.go's own installWithDependencies) — the twin
// AC2 asks the interface's own result to match. dependencies lets a test
// share the exact same fake (never real) provider/RequiredHosts behavior
// with the view under test, so both sides differ only in how they are driven.
func installViaText(t *testing.T, home, stateDir, source, hosts, answers string, dependencies installDependencies) {
	t.Helper()
	var out bytes.Buffer
	args := []string{"--home", home, "--state-dir", stateDir, "--source", source, "--hosts", hosts}
	if err := installWithDependencies(args, strings.NewReader(answers), &out, true, dependencies); err != nil {
		t.Fatalf("twin text install: %v\noutput:\n%s", err, out.String())
	}
}

// collectFiles reads every regular file under root into a map keyed by its
// root-relative path, for comparing two homes byte for byte. A symlink
// (Hive installs skills as symlinks into a shared skills directory) is
// recorded as its own target, prefixed to distinguish it from an identical-
// looking regular file, since os.ReadFile on a symlink-to-directory fails
// with "is a directory".
func collectFiles(t *testing.T, root string) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	roots := []string{root}
	if real, err := filepath.EvalSymlinks(root); err == nil && real != root {
		roots = append([]string{real}, roots...)
	}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			// Normalize an absolute in-root target (Hive symlinks skills
			// into a shared directory under the same home) to be
			// root-relative, so two different homes' own absolute prefixes
			// never make an otherwise-identical symlink look different.
			if relTarget, err := filepath.Rel(root, target); err == nil && !strings.HasPrefix(relTarget, "..") {
				target = relTarget
			}
			files[rel] = []byte("symlink:" + target)
			return nil
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// The Grok hook names the home's skills directory, so a file's own
		// root is replaced as it is for symlink targets.
		for _, prefix := range roots {
			data = bytes.ReplaceAll(data, []byte(prefix), []byte("<root>"))
		}
		files[rel] = data
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// assertHomesMatch fails with every path difference between two homes
// instead of stopping at the first one, so a real mismatch is never hidden
// behind an incidental first difference (AC2/AC3, quoted in translation from the archived Spanish record: "the
// result in files ... is the same").
func assertHomesMatch(t *testing.T, gotRoot, wantRoot string) {
	t.Helper()
	got := collectFiles(t, gotRoot)
	want := collectFiles(t, wantRoot)
	var mismatches []string
	for rel, wantData := range want {
		gotData, ok := got[rel]
		if !ok {
			mismatches = append(mismatches, fmt.Sprintf("missing in %s: %s", gotRoot, rel))
			continue
		}
		if !bytes.Equal(gotData, wantData) {
			mismatches = append(mismatches, fmt.Sprintf("content differs: %s", rel))
		}
		delete(got, rel)
	}
	for rel := range got {
		mismatches = append(mismatches, fmt.Sprintf("unexpected in %s: %s", gotRoot, rel))
	}
	if len(mismatches) > 0 {
		sort.Strings(mismatches)
		t.Fatalf("home mismatch (%s vs %s):\n%s", gotRoot, wantRoot, strings.Join(mismatches, "\n"))
	}
}

// assertStateJSONMatches compares state.json (AC2/AC3, quoted in translation from the archived Spanish record: "...
// and the same state") between two independent synthetic homes, rather than byte for
// byte: state.json embeds each home's own absolute path throughout
// (Config.Home and every Records key), which necessarily differs between
// two different t.TempDir()s even for an otherwise identical result, so
// each home's own absolute prefix is normalized to a shared placeholder
// first (which also normalizes every path nested inside a migrations[]
// entry's own "config", the same way). Only migrations[*].transaction is
// dropped (T3 fix round item 3: the previous version dropped the whole
// migrations array): BuildPlan/Apply's own legacy-detection scan
// (management.scanMigration) always logs a receipt — with a fresh random
// transaction ID (apply.go's own crypto/rand.Read) — even when it finds
// nothing to migrate, so only that one field never matches between two
// separate runs regardless of correctness; hosts/result/detector/release
// stay comparable.
func assertStateJSONMatches(t *testing.T, gotStateDir, gotHome, wantStateDir, wantHome string) {
	t.Helper()
	got := normalizedStateJSON(t, gotStateDir, gotHome)
	want := normalizedStateJSON(t, wantStateDir, wantHome)
	if got != want {
		t.Fatalf("state.json differs (home paths normalized, migrations[*].transaction excluded):\ngot:  %s\nwant: %s", got, want)
	}
}

func normalizedStateJSON(t *testing.T, stateDir, home string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(stateDir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parsing %s: %v", filepath.Join(stateDir, "state.json"), err)
	}
	if migrations, ok := raw["migrations"].([]any); ok {
		for _, m := range migrations {
			if entry, ok := m.(map[string]any); ok {
				delete(entry, "transaction")
			}
		}
	}
	// The Grok hook holds the home's skills directory in a base64 payload and
	// in the receipt hash of that payload, which a text replacement cannot
	// reach: decode the payload, replace the home and drop the hash.
	homes := []string{home}
	if real, err := filepath.EvalSymlinks(home); err == nil && real != home {
		homes = append([]string{real}, homes...)
	}
	if records, ok := raw["records"].(map[string]any); ok {
		for _, r := range records {
			record, ok := r.(map[string]any)
			if !ok {
				continue
			}
			if target, _ := record["target"].(map[string]any); target == nil || target["Kind"] != "hook" {
				continue
			}
			encoded, _ := record["managed"].(string)
			payload, err := base64.StdEncoding.DecodeString(encoded)
			if err != nil {
				t.Fatalf("hook payload is not base64: %v", err)
			}
			for _, prefix := range homes {
				payload = bytes.ReplaceAll(payload, []byte(prefix), []byte("HOME"))
			}
			record["managed"] = string(payload)
		}
	}
	if installations, ok := raw["installations"].(map[string]any); ok {
		for _, i := range installations {
			installation, _ := i.(map[string]any)
			resources, _ := installation["resources"].([]any)
			for _, res := range resources {
				if resource, ok := res.(map[string]any); ok && strings.HasSuffix(fmt.Sprint(resource["path"]), "hive-read-whole-references.json") {
					delete(resource, "hash")
				}
			}
		}
	}
	normalized, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(normalized), home, "HOME")
}

// TestShowRemoveSummaryListsFilesToRemoveAndKept is T3 fix round item 2
// (mutation m5): pins that showRemoveSummary's own "Files to remove" and
// "Shared resources kept" sections list the *right* paths, not merely the
// right counts — a mutation swapping the removed/kept branches, or one that
// drops the loop body, would still satisfy a count-only assertion.
func TestShowRemoveSummaryListsFilesToRemoveAndKept(t *testing.T) {
	home := "/synthetic-home"
	cfg := target.Config{
		Home:       home,
		ClaudeHome: filepath.Join(home, ".claude"),
		CodexHome:  filepath.Join(home, ".codex"),
	}
	plan := management.Plan{
		Hosts:    []string{"claude"},
		StateDir: "/synthetic-state",
		Config:   cfg,
		Changes: []management.Change{
			{
				Target: target.Target{Path: filepath.Join(home, ".claude", "CLAUDE.md")},
				Before: &management.Record{},
				After:  nil, // the only consumer is gone: the file is removed
			},
			{
				Target: target.Target{Path: filepath.Join(home, ".agents", "skills", "shared", "SKILL.md")},
				Before: &management.Record{},
				After:  &management.Record{}, // another consumer remains: kept
			},
		},
	}
	var out bytes.Buffer
	showRemoveSummary(&out, plan)
	got := out.String()

	wantRemoved := fmt.Sprintf("Files to remove: 1\n  %s\n", filepath.Join(home, ".claude"))
	if !strings.Contains(got, wantRemoved) {
		t.Fatalf("missing the removed-file listing: want it to contain %q, got:\n%s", wantRemoved, got)
	}
	wantKept := fmt.Sprintf("Shared resources kept for other consumers: 1\n  %s\n", filepath.Join(home, ".agents"))
	if !strings.Contains(got, wantKept) {
		t.Fatalf("missing the kept-resource listing: want it to contain %q, got:\n%s", wantKept, got)
	}
}

// TestInstallCommandKeepsDryRunHint is TestInstallScreenOmitsDryRunHint's
// characterization counterpart: hive install itself has a real --dry-run
// flag, so its own output must keep mentioning it, unchanged.
func TestInstallCommandKeepsDryRunHint(t *testing.T) {
	source := minimalTestSource(t)
	dependencies := defaultInstallDependencies(coreOnlyAdapterFactory)
	home, stateDir := newHostsTestHome(t)
	var out bytes.Buffer
	args := []string{"--home", home, "--state-dir", stateDir, "--source", source, "--hosts", "claude"}
	if err := installWithDependencies(args, strings.NewReader("y\n"), &out, true, dependencies); err != nil {
		t.Fatalf("installWithDependencies: %v\noutput:\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "Use --dry-run to preview changed files; --dry-run --full lists every path.") {
		t.Fatalf("hive install lost its --dry-run hint: %s", out.String())
	}
}

// TestRecoveryPhraseForInterfaceAlwaysNamesHiveRecover pins
// recoveryPhraseFor's own contract directly: fromInterface always names
// hive recover, and names --state-dir too when explicitStateDir is true (T4
// leftover from T3 verification).
func TestRecoveryPhraseForInterfaceAlwaysNamesHiveRecover(t *testing.T) {
	got := recoveryPhraseFor(true, false, "/synthetic-state")
	if got != "run hive recover" {
		t.Fatalf("recoveryPhraseFor(fromInterface=true, explicitStateDir=false, ...) = %q, want %q", got, "run hive recover")
	}
	got = recoveryPhraseFor(true, true, "/synthetic-state")
	want := "run hive recover --state-dir /synthetic-state"
	if got != want {
		t.Fatalf("recoveryPhraseFor(fromInterface=true, explicitStateDir=true, ...) = %q, want %q", got, want)
	}
}

// TestRecoveryPhraseForNonInterfaceUnchanged pins that fromInterface=false
// defers to installRecoveryPhrase exactly, for install's own callers, regardless of
// explicitStateDir.
func TestRecoveryPhraseForNonInterfaceUnchanged(t *testing.T) {
	stateDir := t.TempDir()
	for _, explicitStateDir := range []bool{false, true} {
		got := recoveryPhraseFor(false, explicitStateDir, stateDir)
		want := installRecoveryPhrase
		if got != want {
			t.Fatalf("recoveryPhraseFor(fromInterface=false, explicitStateDir=%v, ...) = %q, want %q (installRecoveryPhrase)", explicitStateDir, got, want)
		}
	}
}

// TestShowRemoveSummaryReleasesAlreadyMissingWithoutCounting: a file or voice
// block the user already deleted is released without writing, so it is neither
// counted under "Files to remove" nor "Voice blocks to remove".
func TestShowRemoveSummaryReleasesAlreadyMissingWithoutCounting(t *testing.T) {
	home := "/synthetic-home"
	plan := management.Plan{
		Hosts:    []string{"claude"},
		StateDir: "/synthetic-state",
		Config:   target.Config{Home: home, ClaudeHome: filepath.Join(home, ".claude"), CodexHome: filepath.Join(home, ".codex")},
		Changes: []management.Change{
			{Target: target.Target{Path: filepath.Join(home, ".codex", "AGENTS.md")}, Before: &management.Record{}, After: nil, Gone: true},
		},
		Voice: []management.VoiceChange{
			{Path: filepath.Join(home, ".claude", "CLAUDE.md"), Before: &management.VoiceSpan{}, After: nil, Gone: true},
		},
	}
	var out bytes.Buffer
	showRemoveSummary(&out, plan)
	got := out.String()
	if !strings.Contains(got, "Files to remove: 0\n") || strings.Contains(got, "Voice blocks to remove") {
		t.Fatalf("counted already-missing entries as removals:\n%s", got)
	}
	want := "Already missing, released without writing: 2\n  " + filepath.Join(home, ".claude", "CLAUDE.md") + "\n  " + filepath.Join(home, ".codex", "AGENTS.md") + "\n"
	if !strings.Contains(got, want) {
		t.Fatalf("missing %q in:\n%s", want, got)
	}
}

// disableTestLog stops cmd/go from logging file-system calls of this test
// binary, which also keeps its result out of the test cache.
func disableTestLog() {
	flag.Parse()
	if f := flag.Lookup("test.testlogfile"); f != nil {
		_ = f.Value.Set("")
	}
}

// TestTestLogFlagStillExists guards the test-cache opt-out in TestMain: it
// relies on cmd/go's internal -test.testlogfile flag. If Go renames or removes
// it, this fails; revisit the opt-out (see deployment-manager.md, Verification)
// before the packages' cached runs slow down again.
func TestTestLogFlagStillExists(t *testing.T) {
	f := flag.Lookup("test.testlogfile")
	if f == nil {
		t.Fatal("flag test.testlogfile is gone: Go changed its internal flag, so the test-cache opt-out in TestMain no longer works and must be revisited")
	}
	if got := f.Value.String(); got != "" {
		t.Fatalf("test.testlogfile = %q after TestMain, want it cleared by the opt-out", got)
	}
}

func TestShowRemoveSummaryNamesThePiSubagentActivationRule(t *testing.T) {
	var out bytes.Buffer
	showRemoveSummary(&out, management.Plan{Hosts: []string{"pi"}, StateDir: "/synthetic-state"})
	if !strings.Contains(out.String(), "if Hive wrote toolActivation, it is removed only") {
		t.Fatalf("missing the Pi rule: %s", out.String())
	}
	out.Reset()
	showRemoveSummary(&out, management.Plan{Hosts: []string{"claude"}, StateDir: "/synthetic-state"})
	if strings.Contains(out.String(), "toolActivation") {
		t.Fatalf("Pi rule shown without Pi: %s", out.String())
	}
}
