package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// The «Checks by path» table of AGENTS.md names each group by its command;
// a group the table names must exist, and every group but full must be named
// by a row, so the table and this tool keep one list of checks.
func TestTheChecksByPathTableAndTheGroupsAgree(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(data, []byte("## Checks by path"))
	if start < 0 {
		t.Fatal("AGENTS.md has no «Checks by path» section")
	}
	section := string(data[start:])
	if next := strings.Index(section[3:], "\n## "); next >= 0 {
		section = section[:next+3]
	}
	named := map[string]bool{}
	for _, m := range regexp.MustCompile("`go run ./tooling/checks ([^`]+)`").FindAllStringSubmatch(section, -1) {
		for _, word := range strings.Fields(m[1]) {
			if !strings.HasPrefix(word, "-") && !strings.HasPrefix(word, "<") {
				named[word] = true
			}
		}
	}
	for name := range named {
		if _, ok := groups[name]; !ok {
			t.Errorf("AGENTS.md names group %q, which tooling/checks does not have", name)
		}
	}
	for name := range groups {
		if name != "full" && !named[name] {
			t.Errorf("group %q is named by no row of AGENTS.md «Checks by path»", name)
		}
	}
}

func TestDryRunPrintsEachCommandWithoutRunningIt(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"--dry-run", "text", "site", "full"}, repoRoot(t), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{
		"go test -count=1 ./tests/content/... ./integrations/...",
		"go test -count=1 -run TestVoiceListShowsRepositoryVoices ./tooling/cli/",
		"(in site) pnpm check",
		"full: HIVE_CHECKS_FULL=1 go test ./...",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("dry run lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "log: ") {
		t.Errorf("dry run ran a check:\n%s", got)
	}
}

// Opening a browser is asked for by hand, so a group that runs before each push
// must not ask for it.
func TestOnlyThePDFGroupOpensABrowser(t *testing.T) {
	for name, steps := range groups {
		for _, s := range steps {
			if opens := slices.Contains(s.env, "HIVE_CHECKS_PDF=1"); opens != (name == "pdf") {
				t.Errorf("group %q opens a browser: %t, with %s", name, opens, s)
			}
		}
	}
}

func TestAnUnknownGroupIsRefusedBeforeAnythingRuns(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"skills", "nope"}, repoRoot(t), &out, &errOut)
	if code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if out.Len() != 0 || !strings.Contains(errOut.String(), `unknown group "nope"`) {
		t.Fatalf("stdout %q, stderr %q", out.String(), errOut.String())
	}
}

func TestTheFirstFailureStopsTheGroupAndGivesItsStatus(t *testing.T) {
	root := t.TempDir()
	helper := filepath.Join(root, "content", "skills", "hive-core", "scripts", "checks", "run_check.py")
	if err := os.MkdirAll(filepath.Dir(helper), 0o755); err != nil {
		t.Fatal(err)
	}
	// A stand-in helper: fails on "false", passes otherwise, and records each call.
	stub := "import sys\nopen(sys.argv[0] + '.calls', 'a').write(' '.join(sys.argv[sys.argv.index('--') + 1:]) + '\\n')\nsys.exit(3 if sys.argv[-1] == 'false' else 0)\n"
	if err := os.WriteFile(helper, []byte(stub), 0o644); err != nil {
		t.Fatal(err)
	}
	groups["test-only"] = []step{{argv: []string{"sh", "-c", "true"}}, {argv: []string{"false"}}, {argv: []string{"never"}}}
	defer delete(groups, "test-only")
	var out, errOut bytes.Buffer
	code := run([]string{"test-only"}, root, &out, &errOut)
	if code != 3 {
		t.Fatalf("exit %d, want 3; stderr %s", code, errOut.String())
	}
	calls, err := os.ReadFile(helper + ".calls")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(calls), "\n"); got != 2 {
		t.Fatalf("helper ran %d commands, want 2:\n%s", got, calls)
	}
}

// Each stand-in command waits until the other has started, so the group passes
// that point only when both run at once. "slow" ends after "fails" ended.
func TestStepsAlongsideRunTogetherAndAFailureLetsTheOtherEnd(t *testing.T) {
	root := t.TempDir()
	helper := filepath.Join(root, "content", "skills", "hive-core", "scripts", "checks", "run_check.py")
	if err := os.MkdirAll(filepath.Dir(helper), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := `import os, sys, time
here, name = os.path.dirname(sys.argv[0]), sys.argv[-1]
def mark(what): open(os.path.join(here, what), 'w').close()
def wait(what):
    end = time.monotonic() + 20
    while not os.path.exists(os.path.join(here, what)):
        if time.monotonic() > end: sys.exit(9)
        time.sleep(0.01)
mark(name + '.started')
if name == 'slow': wait('fails.ended')
if name == 'fails':
    wait('slow.started')
    print('output of fails', flush=True)
    mark('fails.ended')
    sys.exit(3)
print('output of ' + name)
`
	if err := os.WriteFile(helper, []byte(stub), 0o644); err != nil {
		t.Fatal(err)
	}
	groups["test-only"] = []step{{argv: []string{"slow"}}, {alongside: true, argv: []string{"fails"}}, {argv: []string{"never"}}}
	defer delete(groups, "test-only")
	var out, errOut bytes.Buffer
	if code := run([]string{"test-only"}, root, &out, &errOut); code != 3 {
		t.Fatalf("exit %d, want 3; stdout %s; stderr %s", code, out.String(), errOut.String())
	}
	for _, want := range []string{
		"== test-only: slow\noutput of slow\n== test-only: exit 0, ",
		"== test-only: fails\noutput of fails\n== test-only: exit 3, ",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout lacks the whole block %q:\n%s", want, out.String())
		}
	}
	files := regexp.MustCompile(`output until it ends: (\S+)`).FindAllStringSubmatch(out.String(), -1)
	if len(files) != 2 {
		t.Errorf("stdout names %d output files, want 2:\n%s", len(files), out.String())
	}
	for _, m := range files {
		if _, err := os.Stat(m[1]); err == nil {
			t.Errorf("output file %s was left behind", m[1])
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(helper), "never.started")); err == nil {
		t.Error("a command started after the failure")
	}
}

func TestAStepsEnvironmentReachesItsCommand(t *testing.T) {
	root := t.TempDir()
	helper := filepath.Join(root, "content", "skills", "hive-core", "scripts", "checks", "run_check.py")
	if err := os.MkdirAll(filepath.Dir(helper), 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "import os, sys\nopen(sys.argv[0] + '.env', 'a').write(os.environ.get('HIVE_CHECKS_FULL', 'unset') + '\\n')\n"
	if err := os.WriteFile(helper, []byte(stub), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HIVE_CHECKS_FULL", "")
	groups["test-only"] = []step{{env: []string{"HIVE_CHECKS_FULL=1"}, argv: []string{"true"}}, {argv: []string{"true"}}}
	defer delete(groups, "test-only")
	var out, errOut bytes.Buffer
	if code := run([]string{"test-only"}, root, &out, &errOut); code != 0 {
		t.Fatalf("exit %d; stderr %s", code, errOut.String())
	}
	seen, err := os.ReadFile(helper + ".env")
	if err != nil {
		t.Fatal(err)
	}
	if string(seen) != "1\n\n" {
		t.Fatalf("HIVE_CHECKS_FULL seen by each command: %q, want only the first to have 1", seen)
	}
}

func TestDryRunQuotesArgumentsSoTheyCanBePasted(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--dry-run", "pdf", "text"}, repoRoot(t), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, want := range []string{"-p 'print_*_test.py'", "-run 'TestRealStagePacketsKeepAMarginUnderTheCap|"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry run lacks %q:\n%s", want, out.String())
		}
	}
}

func TestPathsNarrowOnlyTheSkillsGroup(t *testing.T) {
	const script = "content/skills/a/scripts/b.py"
	var out, errOut bytes.Buffer
	if code := run([]string{"--dry-run", "skills", script, "full"}, repoRoot(t), &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if got, want := strings.HasSuffix(line, " "+script), strings.HasPrefix(line, "skills: "); got != want {
			t.Errorf("path in the command: %t, want %t: %s", got, want, line)
		}
	}
	out.Reset()
	if code := run([]string{"text", script}, repoRoot(t), &out, &errOut); code != 2 || out.Len() != 0 {
		t.Fatalf("paths without skills: exit %d, want 2; stdout %q", code, out.String())
	}
}

func TestAMissingHelperIsReportedBeforeAnythingRuns(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"content"}, t.TempDir(), &out, &errOut)
	if code != 127 || !strings.Contains(errOut.String(), "run_check.py") {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
}

func TestARunningDuplicateIsNamedApartFromAFailure(t *testing.T) {
	root := t.TempDir()
	helper := filepath.Join(root, "content", "skills", "hive-core", "scripts", "checks", "run_check.py")
	if err := os.MkdirAll(filepath.Dir(helper), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helper, []byte("import sys\nsys.exit(75)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"content"}, root, &out, &errOut); code != 75 {
		t.Fatalf("exit %d, want 75", code)
	}
	if !strings.Contains(out.String(), "exit 75, already running elsewhere") {
		t.Fatalf("stdout %q", out.String())
	}
}

func TestAnInterruptStopsTheGroupBeforeTheNextCommand(t *testing.T) {
	root := t.TempDir()
	helper := filepath.Join(root, "content", "skills", "hive-core", "scripts", "checks", "run_check.py")
	if err := os.MkdirAll(filepath.Dir(helper), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(helper, []byte("import sys\nopen(sys.argv[0] + '.calls', 'a').write('x\\n')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	interrupted <- os.Interrupt
	var out, errOut bytes.Buffer
	if code := run([]string{"text"}, root, &out, &errOut); code != 130 {
		t.Fatalf("exit %d, want 130", code)
	}
	if _, err := os.Stat(helper + ".calls"); err == nil {
		t.Fatal("a command ran after the interrupt")
	}
}
