package durable

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// syncDefault records the production default before any test changes it:
// package-level initialization runs before the tests.
var syncDefault = !skipSync.Load()

func TestSyncSwitch(t *testing.T) {
	if !syncDefault {
		t.Fatal("disk sync must default to enabled")
	}
	f, err := os.CreateTemp(t.TempDir(), "sync-*")
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { skipSync.Store(false) })
	skipSync.Store(false)
	if err = Sync(f); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("enabled Sync on a closed file = %v, want os.ErrClosed", err)
	}
	skipSync.Store(true)
	if err = Sync(f); err != nil {
		t.Fatalf("disabled Sync = %v, want nil", err)
	}
}

// TestDisablePanicsOutsideTestBinary swaps the package predicate: the running
// binary is a test binary, so only the swap can reach the guard.
func TestDisablePanicsOutsideTestBinary(t *testing.T) {
	prevPredicate := isTestBinary
	prevSkip := skipSync.Load()
	t.Cleanup(func() {
		isTestBinary = prevPredicate
		skipSync.Store(prevSkip)
	})
	isTestBinary = func() bool { return false }
	skipSync.Store(false)
	const want = "DisableForTests called outside a test binary"
	var got any
	func() {
		defer func() { got = recover() }()
		DisableForTests()
	}()
	if got == nil {
		t.Fatal("DisableForTests did not panic outside a test binary")
	}
	if got != want {
		t.Fatalf("panic = %v, want %q", got, want)
	}
	if skipSync.Load() {
		t.Fatal("disk sync was disabled despite the panic")
	}
}

const durableImportPath = "tricell-hive/tooling/durable"

func durableAliases(f *ast.File) (aliases map[string]bool, dot bool) {
	aliases = map[string]bool{}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || p != durableImportPath {
			continue
		}
		if imp.Name == nil {
			aliases["durable"] = true
			continue
		}
		switch imp.Name.Name {
		case "_":
		case ".":
			dot = true
		default:
			aliases[imp.Name.Name] = true
		}
	}
	return aliases, dot
}

func checkNoDisableInSource(path string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	aliases, dot := durableAliases(f)
	if len(aliases) == 0 && !dot {
		return nil, nil
	}
	var violations []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		matched := false
		switch fn := call.Fun.(type) {
		case *ast.SelectorExpr:
			if id, ok := fn.X.(*ast.Ident); ok && aliases[id.Name] && fn.Sel.Name == "DisableForTests" {
				matched = true
			}
		case *ast.Ident:
			if dot && fn.Name == "DisableForTests" {
				matched = true
			}
		}
		if matched {
			pos := fset.Position(call.Pos())
			violations = append(violations, fmt.Sprintf("%s:%d: calls durable.DisableForTests outside a test file; move it into TestMain in a *_test.go file", path, pos.Line))
		}
		return true
	})
	return violations, nil
}

func checkSyncCallsInSource(path string, src []byte) (violations []string, usesDurableSync bool, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, false, err
	}
	aliases, dot := durableAliases(f)
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fn := call.Fun.(type) {
		case *ast.SelectorExpr:
			if fn.Sel.Name != "Sync" {
				return true
			}
			if id, ok := fn.X.(*ast.Ident); ok && aliases[id.Name] {
				usesDurableSync = true
				return true
			}
			if len(call.Args) == 0 {
				pos := fset.Position(call.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d: calls .Sync() directly; use durable.Sync(f) instead so tests can disable fsync through tooling/durable", path, pos.Line))
			}
		case *ast.Ident:
			if dot && fn.Name == "Sync" {
				usesDurableSync = true
			}
		}
		return true
	})
	return violations, usesDurableSync, nil
}

func testMainDisablesSync(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return false, err
		}
		aliases, dot := durableAliases(f)
		if len(aliases) == 0 && !dot {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != "TestMain" || fn.Body == nil {
				continue
			}
			found := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch target := call.Fun.(type) {
				case *ast.SelectorExpr:
					if id, ok := target.X.(*ast.Ident); ok && aliases[id.Name] && target.Sel.Name == "DisableForTests" {
						found = true
					}
				case *ast.Ident:
					if dot && target.Name == "DisableForTests" {
						found = true
					}
				}
				return !found
			})
			if found {
				return true, nil
			}
		}
	}
	return false, nil
}

// TestDisableOnlyCalledFromTests keeps the hive binary durable: no non-test Go
// file in the repository may call the test-only switch.
func TestDisableOnlyCalledFromTests(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"integrations", "tests", "tooling"} {
		err = filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			violations, err := checkNoDisableInSource(path, data)
			if err != nil {
				return err
			}
			for _, v := range violations {
				t.Error(v)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// TestToolingSyncsThroughDurable prevents writers under tooling/ from bypassing
// durable.Sync with direct (*os.File).Sync() calls (commit 768c98de), and
// ensures every tooling package that calls durable.Sync disables fsync in TestMain.
func TestToolingSyncsThroughDurable(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	durableFile := filepath.Join(root, "tooling", "durable", "durable.go")
	durableDir := filepath.Dir(durableFile)
	syncPackages := map[string]bool{}
	err = filepath.WalkDir(filepath.Join(root, "tooling"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || path == durableFile {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		violations, usesDurableSync, err := checkSyncCallsInSource(path, data)
		if err != nil {
			return err
		}
		for _, v := range violations {
			t.Error(v)
		}
		if usesDurableSync {
			syncPackages[filepath.Dir(path)] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for dir := range syncPackages {
		if dir == durableDir {
			continue
		}
		ok, err := testMainDisablesSync(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			rel, _ := filepath.Rel(root, dir)
			t.Errorf("%s calls durable.Sync without calling durable.DisableForTests() in TestMain; add durable.DisableForTests() to TestMain so tests do not fsync", filepath.ToSlash(rel))
		}
	}
}

func TestSyncGuardsCatchPastMistakes(t *testing.T) {
	directSync := []byte("package viewer\nimport \"os\"\nfunc save(f *os.File) error { return f.Sync() }\n")
	violations, usesDurable, err := checkSyncCallsInSource("store.go", directSync)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || !strings.Contains(violations[0], "durable.Sync(f)") {
		t.Fatalf("direct f.Sync() violations = %v, want 1 citing durable.Sync(f)", violations)
	}
	if usesDurable {
		t.Fatal("direct f.Sync() should not count as using durable.Sync")
	}

	routedSync := []byte("package viewer\nimport (\n\t\"os\"\n\td \"tricell-hive/tooling/durable\"\n)\nfunc save(f *os.File) error { return d.Sync(f) }\n")
	violations, usesDurable, err = checkSyncCallsInSource("store.go", routedSync)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 0 || !usesDurable {
		t.Fatalf("routed d.Sync(f) = (%v, %v), want ([], true)", violations, usesDurable)
	}

	aliasedDisable := []byte("package main\nimport d \"tricell-hive/tooling/durable\"\nfunc init() { d.DisableForTests() }\n")
	violations, err = checkNoDisableInSource("main.go", aliasedDisable)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || !strings.Contains(violations[0], "TestMain") {
		t.Fatalf("aliased DisableForTests violations = %v, want 1 citing TestMain", violations)
	}

	commentOnly := []byte("package main\n// durable.DisableForTests() is only for TestMain.\nfunc f() {}\n")
	violations, err = checkNoDisableInSource("main.go", commentOnly)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 0 {
		t.Fatalf("comment mentioning DisableForTests produced violations: %v", violations)
	}

	withoutDisable := t.TempDir()
	if err := os.WriteFile(filepath.Join(withoutDisable, "a_test.go"), []byte("package a\nimport \"testing\"\nfunc TestMain(m *testing.M) { m.Run() }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := testMainDisablesSync(withoutDisable); err != nil || ok {
		t.Fatalf("testMainDisablesSync without call = (%v, %v), want (false, nil)", ok, err)
	}

	withDisable := t.TempDir()
	if err := os.WriteFile(filepath.Join(withDisable, "a_test.go"), []byte("package a\nimport (\n\t\"testing\"\n\td \"tricell-hive/tooling/durable\"\n)\nfunc TestMain(m *testing.M) { d.DisableForTests(); m.Run() }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, err := testMainDisablesSync(withDisable); err != nil || !ok {
		t.Fatalf("testMainDisablesSync with aliased call = (%v, %v), want (true, nil)", ok, err)
	}
}
