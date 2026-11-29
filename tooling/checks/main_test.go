package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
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
	for _, m := range regexp.MustCompile("`go run ./tooling/checks ([a-z-]+)`").FindAllStringSubmatch(section, -1) {
		named[m[1]] = true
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
	code := run([]string{"--dry-run", "text", "site"}, repoRoot(t), &out, &errOut)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{
		"go test -count=1 ./tests/content/... ./integrations/...",
		"go test -count=1 -run TestVoiceListShowsRepositoryVoices ./tooling/cli/",
		"(in site) pnpm check",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("dry run lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "log: ") {
		t.Errorf("dry run ran a check:\n%s", got)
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
