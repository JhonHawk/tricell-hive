package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"tricell-hive/integrations/target"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/providers"
)

// stagingFailureRunner deliberately fails Execute, so an onboarding built
// with it is left pending (status "unknown") without ever reaching
// Reconcile, exactly as production onboarding does when a real provider
// step is interrupted. It exists only to stage that pending state; the
// actual recover path under test always uses the real native adapter.
type stagingFailureRunner struct{}

func (stagingFailureRunner) Validate(management.ExternalStep) error { return nil }
func (stagingFailureRunner) Execute(management.ExternalStep) (json.RawMessage, error) {
	return nil, fmt.Errorf("fixture: simulate an interrupted provider step")
}
func (stagingFailureRunner) Reconcile(management.ExternalStep, json.RawMessage) (string, error) {
	return "", fmt.Errorf("staging runner must not be asked to reconcile")
}

// TestMainRecoverReconcilesPendingOnboardingFromAnotherTerminal covers H2:
// `hive recover` used to build its adapter from an Options value with an
// empty Scope, so NormalizeOptions always failed and no pending onboarding
// could ever be recovered from a second terminal. HOME is overridden so the
// command's real-home defaulting (no --home flag exists for recover) stays
// inside this test's sandbox.
func TestMainRecoverReconcilesPendingOnboardingFromAnotherTerminal(t *testing.T) {
	// Resolved once so every path this test compares (HOME, the state dir it
	// builds onboarding under, and the one it later queries) names the same
	// canonical directory that management itself resolves internally; on
	// macOS t.TempDir() sits under /var, a symlink to /private/var.
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	stateDir := filepath.Join(home, "state")
	source := minimalTestSource(t)
	o := management.Options{Scope: "user", Home: home, StateDir: stateDir, Source: source, Hosts: []string{"codex"}}
	p, err := management.BuildPlan("install", o)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(providers.Step{ID: "context7-manual", Provider: providers.Context7, Status: providers.Manual, ManualReason: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (management.Engine{}).Onboard(p, []management.ExternalStep{{ID: "context7-manual", Payload: payload}}, stagingFailureRunner{}); err == nil {
		t.Fatal("expected the staged provider step to fail, leaving onboarding pending")
	}
	if pending, err := management.OnboardingPending(stateDir); err != nil || !pending {
		t.Fatalf("expected a pending onboarding to recover: pending=%v err=%v", pending, err)
	}
	if err := run([]string{"recover", "--state-dir", stateDir}); err != nil {
		t.Fatalf("recover from another terminal failed: %v", err)
	}
	pendingAfter, err := management.OnboardingPending(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if pendingAfter {
		t.Fatal("onboarding still pending after recover")
	}
}

func TestRejectIgnoredDestinationOptionsOnApply(t *testing.T) {
	if err := run([]string{"apply", "--plan", "anything", "--home", "/temporary"}); err == nil {
		t.Fatal("apply silently ignored alternate home")
	}
}
func TestHelpAndRequiredScope(t *testing.T) {
	var err error
	help := captureStdout(t, func() { err = run([]string{"--help"}) })
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hive doctor [--home DIR] [--state-dir DIR] [--project DIR]", "hive models [--home DIR] [--state-dir DIR]", "hive view start [--port N]", "hive view register [--dir DIR]"} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not list %q", want)
		}
	}
	if err := run([]string{"plan", "install", "--hosts", "codex"}); err == nil {
		t.Fatal("missing scope accepted")
	}
}

// captureStdout redirects os.Stdout through an os.Pipe for the duration of fn
// and returns everything written to it. run writes directly to os.Stdout
// (it takes no io.Writer for plan/apply/status/help), so this is the only
// way to observe those subcommands' visible output from a test.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = w
	captured := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		captured <- buf.String()
	}()
	fn()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = original
	return <-captured
}

// putCharacterization writes a fixture file, creating parent directories as
// needed, mirroring the private helper tooling/management's own tests use
// (unexported, so not reusable across packages).
func putCharacterization(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0640); err != nil {
		t.Fatal(err)
	}
}

// characterizationFixture builds a minimal synthetic home, state directory
// and source checkout for exercising plan/apply/status through run, without
// touching the real user's home or state.
type characterizationFixture struct {
	home, stateDir, source string
}

func newCharacterizationFixture(t *testing.T) characterizationFixture {
	t.Helper()
	base, err := target.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := characterizationFixture{
		home:     filepath.Join(base, "home"),
		stateDir: filepath.Join(base, "state"),
		source:   filepath.Join(base, "source"),
	}
	if err := os.MkdirAll(f.home, 0700); err != nil {
		t.Fatal(err)
	}
	putCharacterization(t, filepath.Join(f.source, management.GlobalSource), "# Rules\nKeep user content.\n")
	putCharacterization(t, filepath.Join(f.source, management.SkillSource), "---\nname: workspace-conventions\ndescription: Organize records.\n---\nPreserve evidence.\n")
	return f
}

// expectedPlanInstallBody is the visible plan output shared by the preview
// and the --out cases: the first-setup hint and both managed changes, with
// no trailing "Plan <id>" line (that ID is content- and path-derived and is
// asserted separately, by shape, in each test).
func expectedPlanInstallBody(home string) string {
	return "First setup: Context7 is recommended but optional. Run hive setup for local discovery and official install/update guidance; this plan can proceed without it.\n" +
		fmt.Sprintf("install %s/.codex/AGENTS.md [block]\n", home) +
		"+++ managed after\n<!-- === TRICELL HIVE RULES:BEGIN === -->\n# Rules\nKeep user content.\n<!-- === TRICELL HIVE RULES:END === -->\n\n" +
		fmt.Sprintf("consumer: codex (user, %s)\n", home) +
		fmt.Sprintf("install %s/.agents/skills/workspace-conventions/SKILL.md [skill]\n", home) +
		"+++ managed after\n---\nname: workspace-conventions\ndescription: Organize records.\n---\nPreserve evidence.\n\n" +
		fmt.Sprintf("consumer: codex (user, %s)\n", home)
}

var planIDPreviewSuffix = regexp.MustCompile(`^Plan [0-9a-f]{64}\nPreview only; use --out FILE to save an applicable plan\.\n$`)
var planIDSavedSuffix = regexp.MustCompile(`^Plan [0-9a-f]{64}\n$`)

// TestRunPlanInstallPreviewOnlyPrintsChangesWithoutSaving characterizes
// `hive plan install` invoked without --out: a preview of every managed
// change plus the reminder that nothing was saved, and no plan file left on
// disk.
func TestRunPlanInstallPreviewOnlyPrintsChangesWithoutSaving(t *testing.T) {
	f := newCharacterizationFixture(t)
	out := captureStdout(t, func() {
		if err := run([]string{"plan", "install", "--scope", "user", "--home", f.home, "--source", f.source, "--hosts", "codex", "--state-dir", f.stateDir, "--full"}); err != nil {
			t.Fatal(err)
		}
	})
	body := expectedPlanInstallBody(f.home)
	if len(out) < len(body) || out[:len(body)] != body {
		t.Fatalf("unexpected plan preview body:\ngot:  %q\nwant prefix: %q", out, body)
	}
	if suffix := out[len(body):]; !planIDPreviewSuffix.MatchString(suffix) {
		t.Fatalf("unexpected plan preview tail: %q", suffix)
	}
}

// TestRunPlanWithOutThenApplySavesAndApplies characterizes `hive plan
// install --out FILE`, which prints the same changes without the preview
// reminder and saves an applicable plan, followed by `hive apply --plan
// FILE`, which reports its result as {"result": "<32-hex-id>"}.
func TestRunPlanWithOutThenApplySavesAndApplies(t *testing.T) {
	f := newCharacterizationFixture(t)
	planFile := filepath.Join(filepath.Dir(f.stateDir), "plan.json")
	planOut := captureStdout(t, func() {
		if err := run([]string{"plan", "install", "--scope", "user", "--home", f.home, "--source", f.source, "--hosts", "codex", "--state-dir", f.stateDir, "--out", planFile, "--full"}); err != nil {
			t.Fatal(err)
		}
	})
	body := expectedPlanInstallBody(f.home)
	if len(planOut) < len(body) || planOut[:len(body)] != body {
		t.Fatalf("unexpected plan --out body:\ngot:  %q\nwant prefix: %q", planOut, body)
	}
	if suffix := planOut[len(body):]; !planIDSavedSuffix.MatchString(suffix) {
		t.Fatalf("unexpected plan --out tail (should have no preview reminder): %q", suffix)
	}
	if _, err := os.Stat(planFile); err != nil {
		t.Fatalf("expected --out to save a plan file: %v", err)
	}

	applyOut := captureStdout(t, func() {
		if err := run([]string{"apply", "--plan", planFile}); err != nil {
			t.Fatal(err)
		}
	})
	var decoded map[string]string
	if err := json.Unmarshal([]byte(applyOut), &decoded); err != nil {
		t.Fatalf("apply output is not the expected JSON object: %v (%q)", err, applyOut)
	}
	result, ok := decoded["result"]
	if !ok || len(decoded) != 1 {
		t.Fatalf("expected exactly one %q field, got %v", "result", decoded)
	}
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(result) {
		t.Fatalf("expected a 32-character hex result id, got %q", result)
	}
}

// TestRunStatusReportsNotInstalledOnFreshHome characterizes `hive status`
// against a home with nothing installed yet: every managed target is
// reported as not_installed with no release, version or consumers.
func TestRunStatusReportsNotInstalledOnFreshHome(t *testing.T) {
	f := newCharacterizationFixture(t)
	out := captureStdout(t, func() {
		if err := run([]string{"status", "--scope", "user", "--home", f.home, "--hosts", "codex", "--state-dir", f.stateDir, "--full"}); err != nil {
			t.Fatal(err)
		}
	})
	want := "[\n" +
		"  {\n" +
		fmt.Sprintf("    \"Path\": \"%s/.agents/skills/workspace-conventions/SKILL.md\",\n", f.home) +
		"    \"Host\": \"codex\",\n" +
		"    \"Kind\": \"skill\",\n" +
		"    \"Status\": \"not_installed\",\n" +
		"    \"Release\": \"\",\n" +
		"    \"ProductVersion\": \"\",\n" +
		"    \"VersionStatus\": \"\",\n" +
		"    \"Consumers\": null\n" +
		"  },\n" +
		"  {\n" +
		fmt.Sprintf("    \"Path\": \"%s/.codex/AGENTS.md\",\n", f.home) +
		"    \"Host\": \"codex\",\n" +
		"    \"Kind\": \"block\",\n" +
		"    \"Status\": \"not_installed\",\n" +
		"    \"Release\": \"\",\n" +
		"    \"ProductVersion\": \"\",\n" +
		"    \"VersionStatus\": \"\",\n" +
		"    \"Consumers\": null\n" +
		"  }\n" +
		"]\n"
	if out != want {
		t.Fatalf("unexpected status output:\ngot:  %q\nwant: %q", out, want)
	}
}

const defaultOutputCap = 8192

func addCatalogSkills(t *testing.T, source string, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("bulk-skill-%03d", i)
		putCharacterization(t, filepath.Join(source, "content/skills", name, "SKILL.md"), fmt.Sprintf("---\nname: %s\ndescription: Bulk fixture.\n---\n%s\n", name, strings.Repeat("Preserve evidence. ", 200)))
	}
}

// TestRunPlanInstallDefaultListsChangedTargetsUnderTheCap covers the
// default `hive plan install --out`: a realistic number of targets stays
// under the output cap, the changed targets keep their action line up to a
// limit and the rest is counted, the managed text
// stays behind --full, and the saved plan is the same either way.
func TestRunPlanInstallDefaultListsChangedTargetsUnderTheCap(t *testing.T) {
	f := newCharacterizationFixture(t)
	addCatalogSkills(t, f.source, 300)
	args := []string{"plan", "install", "--scope", "user", "--home", f.home, "--source", f.source, "--hosts", "codex", "--state-dir", f.stateDir}
	defaultPlan := filepath.Join(filepath.Dir(f.stateDir), "default.json")
	fullPlan := filepath.Join(filepath.Dir(f.stateDir), "full.json")
	out := captureStdout(t, func() {
		if err := run(append(args, "--out", defaultPlan)); err != nil {
			t.Fatal(err)
		}
	})
	full := captureStdout(t, func() {
		if err := run(append(args, "--out", fullPlan, "--full")); err != nil {
			t.Fatal(err)
		}
	})
	if len(full) <= defaultOutputCap {
		t.Fatalf("fixture too small to exercise the cap: --full printed %d bytes", len(full))
	}
	if len(out) > defaultOutputCap {
		t.Fatalf("default plan output is %d bytes, over the %d cap", len(out), defaultOutputCap)
	}
	if got := strings.Count(out, "install "); got != changedFilesShown {
		t.Fatalf("expected %d target lines, counted %d:\n%s", changedFilesShown, got, out[:min(len(out), 600)])
	}
	if !strings.Contains(out, "more changed targets; use --full") || !strings.Contains(out, "302 of 302 targets change") {
		t.Fatalf("default output lost its remainder lines:\n%s", out[len(out)-400:])
	}
	if strings.Contains(out, "managed after") || strings.Contains(out, "Preserve evidence.") {
		t.Fatalf("default output must not print managed text:\n%s", out[:min(len(out), 600)])
	}
	if !strings.Contains(out, "\nPlan ") {
		t.Fatalf("default output lost its Plan line:\n%s", out[len(out)-200:])
	}
	a, errA := os.ReadFile(defaultPlan)
	b, errB := os.ReadFile(fullPlan)
	if errA != nil || errB != nil || !bytes.Equal(a, b) {
		t.Fatalf("--full must not change the saved plan (%v, %v)", errA, errB)
	}
}

// TestRunStatusDefaultSummarizesHostsAndKeepsProblemRows covers the default
// `hive status`: per-host counts under the output cap, and every row whose
// status is not installed, retained_shared or not_installed kept whole.
func TestRunStatusDefaultSummarizesHostsAndKeepsProblemRows(t *testing.T) {
	f := newCharacterizationFixture(t)
	addCatalogSkills(t, f.source, 300)
	o := management.Options{Scope: "user", Home: f.home, StateDir: f.stateDir, Source: f.source, Hosts: []string{"codex"}}
	p, err := management.BuildPlan("install", o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (management.Engine{}).Apply(p); err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(f.home, ".agents/skills/bulk-skill-007/SKILL.md")
	if err := os.WriteFile(broken, []byte("edited by hand\n"), 0640); err != nil {
		t.Fatal(err)
	}
	args := []string{"status", "--scope", "user", "--home", f.home, "--hosts", "codex", "--state-dir", f.stateDir}
	out := captureStdout(t, func() {
		if err := run(args); err != nil {
			t.Fatal(err)
		}
	})
	full := captureStdout(t, func() {
		if err := run(append(args, "--full")); err != nil {
			t.Fatal(err)
		}
	})
	if len(full) <= defaultOutputCap {
		t.Fatalf("fixture too small to exercise the cap: --full printed %d bytes", len(full))
	}
	if len(out) > defaultOutputCap {
		t.Fatalf("default status output is %d bytes, over the %d cap", len(out), defaultOutputCap)
	}
	var summary statusSummary
	if err := json.Unmarshal([]byte(out), &summary); err != nil {
		t.Fatalf("default status is not the summary object: %v\n%s", err, out)
	}
	var rows []management.StatusEntry
	if err := json.Unmarshal([]byte(full), &rows); err != nil {
		t.Fatal(err)
	}
	if len(summary.Hosts) != 1 || summary.Hosts[0].Host != "codex" || summary.Hosts[0].Rows != len(rows) {
		t.Fatalf("expected one codex summary counting all %d rows, got %+v", len(rows), summary.Hosts)
	}
	if len(summary.Problems) != 1 || summary.Problems[0].Path != broken {
		t.Fatalf("expected only the edited file as a problem row, got %+v", summary.Problems)
	}
	if summary.Hosts[0].Status[summary.Problems[0].Status] != 1 {
		t.Fatalf("the problem status is not counted for its host: %+v", summary.Hosts[0])
	}
}

// TestRunUsageErrors characterizes the four documented usage-error messages:
// no subcommand at all, `plan` without install/remove, unexpected
// positional arguments after a subcommand's flags, and an unrecognized
// subcommand. The terminal check is stubbed to "no terminal" so "no
// subcommand" never depends on the terminal the tests run in: in a terminal,
// run([]) would open the interface instead of returning the usage error
// (D14-A, tui.go).
func TestRunUsageErrors(t *testing.T) {
	stubInterfaceEntry(t, false, "", "")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "no subcommand",
			args: []string{},
			want: "usage: hive --version | setup | install | plan install|remove | apply --plan FILE | status | recover --state-dir DIR | update | releases | voice list|set|off",
		},
		{
			name: "plan without action",
			args: []string{"plan"},
			want: "plan requires install or remove",
		},
		{
			name: "positional arguments",
			args: []string{"status", "--scope", "user", "extra"},
			want: "unexpected positional arguments",
		},
		{
			name: "unknown command",
			args: []string{"unknown"},
			want: `unknown command "unknown"`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := run(c.args)
			if err == nil {
				t.Fatalf("expected an error for args %v", c.args)
			}
			if err.Error() != c.want {
				t.Fatalf("got error %q, want %q", err.Error(), c.want)
			}
		})
	}
}
