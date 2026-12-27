package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func checkCLIGitExecInSource(path string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	var violations []string
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		if fn.Recv == nil && (fn.Name.Name == "newGitReadCommand" || fn.Name.Name == "filteredGitEnv") {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "exec" {
				return true
			}
			var progArg ast.Expr
			switch sel.Sel.Name {
			case "Command":
				if len(call.Args) > 0 {
					progArg = call.Args[0]
				}
			case "CommandContext":
				if len(call.Args) > 1 {
					progArg = call.Args[1]
				}
			default:
				return true
			}
			if isGitProgramExpr(progArg) {
				pos := fset.Position(call.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d: runs git directly; use newGitReadCommand so every git read passes -c core.fsmonitor=false, GIT_OPTIONAL_LOCKS=0, and GIT_NO_LAZY_FETCH=1", path, pos.Line))
			}
			return true
		})
	}
	return violations, nil
}

func isGitProgramExpr(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.BasicLit:
		s, err := strconv.Unquote(e.Value)
		return err == nil && s == "git"
	case *ast.Ident:
		return e.Name == "gitPath"
	default:
		return false
	}
}

// TestCLIGitReadsUseSafeHelper ensures no production file in tooling/cli
// invokes git outside newGitReadCommand and filteredGitEnv (commits 579df40f
// and 48c280d1).
func TestCLIGitReadsUseSafeHelper(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		data, err := os.ReadFile(entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		violations, err := checkCLIGitExecInSource(entry.Name(), data)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range violations {
			t.Error(v)
		}
	}
}

func TestCLIGitReadGuardCatchesPastMistakes(t *testing.T) {
	directGitPath := []byte("package main\nimport \"os/exec\"\nfunc resolveCommit(gitPath string) *exec.Cmd { return exec.Command(gitPath, \"-C\", \".\", \"rev-parse\", \"HEAD\") }\n")
	violations, err := checkCLIGitExecInSource("update.go", directGitPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || !strings.Contains(violations[0], "newGitReadCommand") {
		t.Fatalf("direct gitPath violations = %v, want 1 citing newGitReadCommand", violations)
	}

	directGitLit := []byte("package main\nimport (\n\t\"context\"\n\t\"os/exec\"\n)\nfunc f(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, \"git\", \"status\") }\n")
	violations, err = checkCLIGitExecInSource("doctor_project.go", directGitLit)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || !strings.Contains(violations[0], "newGitReadCommand") {
		t.Fatalf("direct git literal violations = %v, want 1 citing newGitReadCommand", violations)
	}
}

func TestGitReadCallersDisableFSMonitorLocksAndLazyFetch(t *testing.T) {
	dir := t.TempDir()
	fakeGit := filepath.Join(dir, "git")
	configLog := filepath.Join(dir, "config.log")
	report := "printf 'args=%s\\nlocks=%s\\nlazy=%s\\n' \"$*\" \"$GIT_OPTIONAL_LOCKS\" \"$GIT_NO_LAZY_FETCH\""
	script := "#!/bin/sh\ncase \"$*\" in *--local-env-vars*) exit 0;; *' config '*) " + report + " > " + configLog + "; exit 1;; esac\n" + report + "\n"
	if err := os.WriteFile(fakeGit, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("GIT_OPTIONAL_LOCKS", "1")
	t.Setenv("GIT_NO_LAZY_FETCH", "")
	repo := t.TempDir()

	check := func(name, out string) {
		t.Helper()
		for _, want := range []string{"-c core.fsmonitor=false -C " + repo, "locks=0", "lazy=1"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s missing %q in:\n%s", name, want, out)
			}
		}
	}

	out, err := newGitRunner()(repo, "rev-parse", "HEAD")
	if err != nil {
		t.Fatalf("newGitRunner: %v", err)
	}
	check("newGitRunner", out)

	out, err = resolveCommit(t.Context(), fakeGit, os.Environ(), repo, "HEAD")
	if err != nil {
		t.Fatalf("resolveCommit: %v", err)
	}
	check("resolveCommit", out)

	raw, err := archiveGitCommit(t.Context(), fakeGit, os.Environ(), repo, strings.Repeat("a", 40), "hive-test")
	if err != nil {
		t.Fatalf("archiveGitCommit: %v", err)
	}
	check("archiveGitCommit", string(raw))
	configOut, err := os.ReadFile(configLog)
	if err != nil {
		t.Fatalf("archiveGitCommit did not list the filter config: %v", err)
	}
	check("archiveGitCommit config", string(configOut))
}

// TestUpdatePathGitCallsTakeCallerContext keeps every function on the hive
// update --source Git path from starting its own context or a context-less
// command, so the caller's deadline reaches each Git call.
func TestUpdatePathGitCallsTakeCallerContext(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "update.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"planUpdate", "finishUpdateChoice", "planFromCommit", "filteredGitEnv", "resolveCommit", "filterOverrideArgs", "archiveGitCommit"}
	found := map[string]bool{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Recv != nil || !slices.Contains(want, fn.Name.Name) {
			continue
		}
		found[fn.Name.Name] = true
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			switch pkg.Name + "." + sel.Sel.Name {
			case "context.Background", "context.TODO", "exec.Command":
				t.Errorf("%s: %s calls %s.%s; take the caller's ctx so the update deadline reaches it", fset.Position(call.Pos()), fn.Name.Name, pkg.Name, sel.Sel.Name)
			}
			return true
		})
	}
	for _, name := range want {
		if !found[name] {
			t.Errorf("update.go no longer defines %s; update this guard's list", name)
		}
	}
}
