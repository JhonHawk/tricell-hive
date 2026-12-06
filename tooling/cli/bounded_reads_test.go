package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkNoReadBytesInSource(path string, src []byte) ([]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	var violations []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "ReadBytes" {
			return true
		}
		pos := fset.Position(call.Pos())
		violations = append(violations, fmt.Sprintf("%s:%d: calls ReadBytes; use grok.ReadLine(br, limit) instead so a single huge line cannot exhaust memory", path, pos.Line))
		return true
	})
	return violations, nil
}

// TestNoUnboundedReadBytes rejects unbounded ReadBytes calls across tooling/
// and tests/pilot/ (commits 2d759cb4 and view_reconcile).
func TestNoUnboundedReadBytes(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"tooling", filepath.Join("tests", "pilot")} {
		err = filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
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
			violations, err := checkNoReadBytesInSource(path, data)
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

func TestReadBytesGuardCatchesPastMistakes(t *testing.T) {
	unbounded := []byte("package main\nimport \"bufio\"\nfunc f(br *bufio.Reader) ([]byte, error) { return br.ReadBytes('\\n') }\n")
	violations, err := checkNoReadBytesInSource("time_read.go", unbounded)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || !strings.Contains(violations[0], "grok.ReadLine") {
		t.Fatalf("violations = %v, want 1 citing grok.ReadLine", violations)
	}

	commentOnly := []byte("package main\n// Unlike bufio.Reader.ReadBytes, grok.ReadLine bounds memory.\nfunc f() {}\n")
	violations, err = checkNoReadBytesInSource("time_read.go", commentOnly)
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 0 {
		t.Fatalf("comment mentioning ReadBytes produced violations: %v", violations)
	}
}
