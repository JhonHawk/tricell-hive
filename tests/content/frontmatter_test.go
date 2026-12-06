package content

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFrontmatterPlainScalars rejects a plain (unquoted) frontmatter value
// that strict YAML parsers refuse: one containing ": " or " #", or ending in
// ":". Some hosts drop a skill whose frontmatter fails to parse, so such a
// value must be quoted.
func TestFrontmatterPlainScalars(t *testing.T) {
	checked := 0
	err := filepath.WalkDir("../../content", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		if !strings.HasPrefix(text, "---\n") {
			return nil
		}
		end := strings.Index(text[4:], "\n---\n")
		if end < 0 {
			return nil
		}
		checked++
		rel := filepath.ToSlash(path[len("../../"):])
		for _, problem := range plainScalarProblems(rel, text) {
			t.Error(problem)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no frontmatter found under content")
	}
}

// plainScalarProblems returns one message per unquoted frontmatter value in
// text that strict YAML parsers refuse; rel names the document in the message.
func plainScalarProblems(rel, text string) []string {
	if !strings.HasPrefix(text, "---\n") {
		return nil
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return nil
	}
	var problems []string
	for i, line := range strings.Split(text[4:4+end], "\n") {
		key, value, found := strings.Cut(line, ": ")
		if !found || key == "" || strings.HasPrefix(key, " ") {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" || strings.ContainsAny(value[:1], "\"'|>[{") {
			continue
		}
		if strings.Contains(value, ": ") || strings.Contains(value, " #") || strings.HasSuffix(value, ":") {
			problems = append(problems, fmt.Sprintf("%s:%d: unquoted %q value is not valid YAML; quote it", rel, i+2, key))
		}
	}
	return problems
}

func TestFrontmatterPlainScalarsCatchViolations(t *testing.T) {
	frontmatter := func(line string) string { return "---\nname: x\n" + line + "\n---\nbody\n" }
	cases := []struct {
		name, line string
		wantLine   string
	}{
		{"colon and space inside", "description: use this: always", "unquoted \"description\""},
		{"space and hash inside", "description: use this # now", "unquoted \"description\""},
		{"trailing colon", "description: use this:", "unquoted \"description\""},
	}
	for _, c := range cases {
		problems := plainScalarProblems("doc.md", frontmatter(c.line))
		if len(problems) != 1 || !strings.Contains(problems[0], c.wantLine) || !strings.HasPrefix(problems[0], "doc.md:3:") {
			t.Errorf("%s: got %q, want one problem on doc.md:3 naming the key", c.name, problems)
		}
	}
	for _, line := range []string{
		`description: "use this: always"`,
		`description: 'use this # now'`,
		`description: "use this:"`,
		"description: plain value",
		"description: a#b",
	} {
		if problems := plainScalarProblems("doc.md", frontmatter(line)); len(problems) != 0 {
			t.Errorf("%q: a valid value was reported: %q", line, problems)
		}
	}
}
