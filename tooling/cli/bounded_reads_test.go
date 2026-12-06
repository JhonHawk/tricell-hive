package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// unboundedReadDirs are the trees, relative to the repository root, whose Go
// sources must bound each line they read.
var unboundedReadDirs = []string{"integrations", "tooling", filepath.Join("tests", "pilot")}

// unboundedReadMethods grow their result until the delimiter, with no limit.
var unboundedReadMethods = map[string]bool{"ReadBytes": true, "ReadString": true}

// unboundedReadExceptions are the only calls allowed to read a line with no
// limit. Each names one file, one function and one method, and why.
var unboundedReadExceptions = []struct {
	file, function, method, reason string
}{
	{"tooling/cli/install.go", "installTerminal.readLine", "ReadString", "the installer prompt reads interactive stdin, which a person types"},
}

func unboundedReadExempt(path, function, method string) bool {
	for _, e := range unboundedReadExceptions {
		if e.file == path && e.function == function && e.method == method {
			return true
		}
	}
	return false
}

// funcDeclName names a function as "name", or a method as "Type.name".
func funcDeclName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	recv := fn.Recv.List[0].Type
	if star, ok := recv.(*ast.StarExpr); ok {
		recv = star.X
	}
	switch r := recv.(type) {
	case *ast.IndexExpr:
		recv = r.X
	case *ast.IndexListExpr:
		recv = r.X
	}
	if id, ok := recv.(*ast.Ident); ok {
		return id.Name + "." + fn.Name.Name
	}
	return fn.Name.Name
}

// checkUnboundedReadsInSource reports each unbounded line read in src that no
// exception names; path is slash-separated and relative to the repository root.
func checkUnboundedReadsInSource(path string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	var violations []string
	for _, decl := range f.Decls {
		function := ""
		if fn, ok := decl.(*ast.FuncDecl); ok {
			function = funcDeclName(fn)
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !unboundedReadMethods[sel.Sel.Name] || unboundedReadExempt(path, function, sel.Sel.Name) {
				return true
			}
			pos := fset.Position(call.Pos())
			violations = append(violations, fmt.Sprintf("%s:%d: calls %s; use grok.ReadLine(br, limit) instead so a single huge line cannot exhaust memory", path, pos.Line, sel.Sel.Name))
			return true
		})
	}
	return violations, nil
}

// scanUnboundedReads checks every non-test Go file under unboundedReadDirs of
// root, leaving out node_modules and testdata.
func scanUnboundedReads(root string) ([]string, error) {
	var violations []string
	for _, dir := range unboundedReadDirs {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "node_modules" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			found, err := checkUnboundedReadsInSource(filepath.ToSlash(rel), data)
			if err != nil {
				return err
			}
			violations = append(violations, found...)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return violations, nil
}

// TestNoUnboundedLineReads rejects unbounded ReadBytes and ReadString calls
// across integrations/, tooling/ and tests/pilot/ (commits 2d759cb4 and
// view_reconcile), except the calls unboundedReadExceptions names.
func TestNoUnboundedLineReads(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	violations, err := scanUnboundedReads(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		t.Error(v)
	}
}

func TestReadBytesGuardCatchesPastMistakes(t *testing.T) {
	unbounded := []byte("package main\nimport \"bufio\"\nfunc f(br *bufio.Reader) ([]byte, error) { return br.ReadBytes('\\n') }\n")
	violations, err := checkUnboundedReadsInSource("time_read.go", unbounded)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || !strings.Contains(violations[0], "grok.ReadLine") {
		t.Fatalf("violations = %v, want 1 citing grok.ReadLine", violations)
	}

	commentOnly := []byte("package main\n// Unlike bufio.Reader.ReadBytes, grok.ReadLine bounds memory.\nfunc f() {}\n")
	violations, err = checkUnboundedReadsInSource("time_read.go", commentOnly)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 0 {
		t.Fatalf("comment mentioning ReadBytes produced violations: %v", violations)
	}
}

// TestUnboundedReadGuardScansIntegrationsAndExemptsOnlyTheInstallerPrompt
// plants unbounded reads in a temporary tree: only the installer prompt's
// ReadString is exempt, and the same call anywhere else is flagged.
func TestUnboundedReadGuardScansIntegrationsAndExemptsOnlyTheInstallerPrompt(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"tooling/cli/install.go": `package main

import "bufio"

type installTerminal struct{ reader *bufio.Reader }

func (terminal installTerminal) readLine() (string, error) {
	return terminal.reader.ReadString('\n')
}

func (terminal installTerminal) readRaw() (string, error) {
	return terminal.reader.ReadString('\n')
}

func (terminal installTerminal) readLineBytes() ([]byte, error) {
	return terminal.reader.ReadBytes('\n')
}

func readLine(br *bufio.Reader) (string, error) { return br.ReadString('\n') }
`,
		"tooling/cli/other.go": `package main

import "bufio"

type installTerminal struct{ reader *bufio.Reader }

func (terminal installTerminal) readLine() (string, error) {
	return terminal.reader.ReadString('\n')
}
`,
		"integrations/host/read.go": `package host

import "bufio"

func next(br *bufio.Reader) ([]byte, error) { return br.ReadBytes('\n') }

func nextString(br *bufio.Reader) (string, error) { return br.ReadString('\n') }
`,
		"integrations/host/read_test.go": `package host

import "bufio"

func testNext(br *bufio.Reader) ([]byte, error) { return br.ReadBytes('\n') }
`,
		"integrations/host/testdata/fixture.go": `package fixture

import "bufio"

func next(br *bufio.Reader) (string, error) { return br.ReadString('\n') }
`,
		"tests/pilot/read.go": `package pilot

import "bufio"

func next(br *bufio.Reader) (string, error) { return br.ReadString('\n') }
`,
	}
	for name, src := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	violations, err := scanUnboundedReads(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range violations {
		parts := strings.SplitN(v, ": calls ", 2)
		if len(parts) != 2 {
			t.Fatalf("violation without its method: %q", v)
		}
		got = append(got, parts[0]+" "+strings.SplitN(parts[1], ";", 2)[0])
	}
	sort.Strings(got)
	want := []string{
		"integrations/host/read.go:5 ReadBytes",
		"integrations/host/read.go:7 ReadString",
		"tests/pilot/read.go:5 ReadString",
		"tooling/cli/install.go:12 ReadString",
		"tooling/cli/install.go:16 ReadBytes",
		"tooling/cli/install.go:19 ReadString",
		"tooling/cli/other.go:8 ReadString",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("flagged:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
