package content

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	auditCommentsTemplateDir = "../../content/skills/audit-comments/assets/ratchet"
	auditCommentsParsersDir  = "tests/content/testdata/audit-comments/node_modules"
	auditCommentsInstall     = "npm ci --ignore-scripts --prefix tests/content/testdata/audit-comments"
	fullCheckVariable        = "HIVE_CHECKS_FULL"
)

// auditCommentsParserVersions are the versions package.json pins; an install
// left from an older pin must not pass as the pinned one.
var auditCommentsParserVersions = map[string]string{"babel8": "8.1.2", "babel7": "7.29.14"}

// TestAuditCommentsTemplate runs the ratchet template's own node:test suite
// once per pinned @babel/parser major version, since projects copy the
// template and run it with whichever of the two their Node supports.
func TestAuditCommentsTemplate(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		skipOutsideTheFullCheck(t, "Node not found on PATH; install Node 24.11 or later, then run %s from the repository root", auditCommentsInstall)
	}
	parsers := auditCommentsParsers(t)
	for _, version := range []string{"babel8", "babel7"} {
		t.Run(version, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range []string{"check-comments.mjs", "check-comments.test.mjs"} {
				data, err := os.ReadFile(filepath.Join(auditCommentsTemplateDir, name))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			scope := filepath.Join(dir, "node_modules", "@babel")
			if err := os.MkdirAll(scope, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(parsers, version), filepath.Join(scope, "parser")); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("node", "--test", "check-comments.test.mjs")
			cmd.Dir = dir
			cmd.Env = withoutGitVariables(os.Environ())
			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out
			if err := cmd.Run(); err != nil {
				t.Fatalf("node --test with %s failed: %v\n%s", version, err, out.String())
			}
			t.Logf("%s:\n%s", version, summaryLines(out.String()))
		})
	}
}

func TestAuditCommentsTemplateFailsUnderTheFullCheckWithoutNode(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "PATH=") && !strings.HasPrefix(entry, fullCheckVariable+"=") {
			env = append(env, entry)
		}
	}
	cmd := exec.Command(goTool, "test", "-count=1", "-run", "^TestAuditCommentsTemplate$", ".")
	cmd.Env = append(env, "PATH="+t.TempDir(), fullCheckVariable+"=1", "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("the template test passed or skipped without Node under %s=1:\n%s", fullCheckVariable, out)
	}
	for _, want := range []string{"--- FAIL: TestAuditCommentsTemplate", "Node", auditCommentsInstall} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// auditCommentsParsers finds the installed pinned parsers in this checkout or,
// from a worktree that never installed them, in the main checkout.
func auditCommentsParsers(t *testing.T) string {
	t.Helper()
	candidates := []string{filepath.Join("..", "..", auditCommentsParsersDir)}
	if common, err := exec.Command("git", "rev-parse", "--path-format=absolute", "--git-common-dir").Output(); err == nil {
		main := filepath.Dir(strings.TrimSpace(string(common)))
		candidates = append(candidates, filepath.Join(main, auditCommentsParsersDir))
	}
	for _, candidate := range candidates {
		abs, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if installedVersionsMatch(abs) {
			return abs
		}
	}
	skipOutsideTheFullCheck(t, "pinned parsers %v not installed; run %s from the repository root", auditCommentsParserVersions, auditCommentsInstall)
	return ""
}

// `go run ./tooling/checks full` sets HIVE_CHECKS_FULL=1, so that check cannot
// pass without having run the test.
func skipOutsideTheFullCheck(t *testing.T, format string, args ...any) {
	t.Helper()
	if os.Getenv(fullCheckVariable) == "1" {
		t.Fatalf(format+" (%s=1)", append(args, fullCheckVariable)...)
	}
	t.Skipf(format, args...)
}

func installedVersionsMatch(dir string) bool {
	for alias, want := range auditCommentsParserVersions {
		data, err := os.ReadFile(filepath.Join(dir, alias, "package.json"))
		if err != nil {
			return false
		}
		var manifest struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(data, &manifest) != nil || manifest.Version != want {
			return false
		}
	}
	return true
}

func withoutGitVariables(environ []string) []string {
	var kept []string
	for _, entry := range environ {
		if !strings.HasPrefix(entry, "GIT_") {
			kept = append(kept, entry)
		}
	}
	return kept
}

func summaryLines(output string) string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "ℹ ") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
