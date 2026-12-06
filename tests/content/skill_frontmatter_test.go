package content

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// skillDescriptionLimit is the longest skill description, in characters, that
// the Agent Skills format accepts; a host may reject or truncate a longer one,
// which would hide when to use the skill.
const skillDescriptionLimit = 1024

// frontmatterScalar returns the single-line scalar value of key in a document's
// frontmatter, with one level of YAML quoting removed.
func frontmatterScalar(text, key string) (string, bool, error) {
	if !strings.HasPrefix(text, "---\n") {
		return "", false, nil
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return "", false, nil
	}
	for _, line := range strings.Split(text[4:4+end], "\n") {
		value, found := strings.CutPrefix(line, key+":")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		switch {
		case strings.HasPrefix(value, `"`):
			unquoted, err := strconv.Unquote(value)
			return unquoted, true, err
		case strings.HasPrefix(value, "'"):
			if len(value) < 2 || !strings.HasSuffix(value, "'") {
				return "", true, strconv.ErrSyntax
			}
			return strings.ReplaceAll(value[1:len(value)-1], "''", "'"), true, nil
		case value == "|" || value == ">" || strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">"):
			return "", true, strconv.ErrSyntax
		}
		return value, true, nil
	}
	return "", false, nil
}

// TestSkillFrontmatterNameAndDescription checks that each skill's `name`
// equals its folder name (a host resolves the skill by that name) and that its
// `description` is present and within the limit.
func TestSkillFrontmatterNameAndDescription(t *testing.T) {
	for _, problem := range skillFrontmatterProblems(t, "../..") {
		t.Error(problem)
	}
}

// skillFrontmatterProblems returns one message per skill under
// root/content/skills whose name or description breaks that rule.
func skillFrontmatterProblems(t *testing.T, root string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "content/skills/*/SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no skills found under content/skills")
	}
	var problems []string
	for _, path := range paths {
		rel := filepath.ToSlash(path[len(root)+1:])
		folder := filepath.Base(filepath.Dir(path))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		name, ok, err := frontmatterScalar(text, "name")
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("%s: `name` is not a single-line scalar", rel))
		case !ok:
			problems = append(problems, fmt.Sprintf("%s: frontmatter has no `name`", rel))
		case name != folder:
			problems = append(problems, fmt.Sprintf("%s: `name` is %q, want the folder name %q", rel, name, folder))
		}
		description, ok, err := frontmatterScalar(text, "description")
		switch {
		case err != nil:
			problems = append(problems, fmt.Sprintf("%s: `description` is not a single-line scalar", rel))
		case !ok || strings.TrimSpace(description) == "":
			problems = append(problems, fmt.Sprintf("%s: frontmatter has no non-empty `description`", rel))
		case utf8.RuneCountInString(description) > skillDescriptionLimit:
			problems = append(problems, fmt.Sprintf("%s: `description` is %d characters, over the %d-character limit", rel, utf8.RuneCountInString(description), skillDescriptionLimit))
		}
	}
	return problems
}

func TestSkillFrontmatterCatchesViolations(t *testing.T) {
	root := t.TempDir()
	skill := func(folder, frontmatter string) {
		dir := filepath.Join(root, "content/skills", folder)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\n"+frontmatter+"\n---\nbody\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	skill("valid", "name: valid\ndescription: Does a thing.")
	skill("wrong-name", "name: other\ndescription: Does a thing.")
	skill("no-description", "name: no-description")
	skill("too-long", "name: too-long\ndescription: "+strings.Repeat("a", skillDescriptionLimit+1))
	skill("at-limit", "name: at-limit\ndescription: "+strings.Repeat("a", skillDescriptionLimit))

	problems := strings.Join(skillFrontmatterProblems(t, root), "\n")
	for _, want := range []string{
		"content/skills/wrong-name/SKILL.md: `name` is \"other\", want the folder name \"wrong-name\"",
		"content/skills/no-description/SKILL.md: frontmatter has no non-empty `description`",
		"content/skills/too-long/SKILL.md: `description` is 1025 characters",
	} {
		if !strings.Contains(problems, want) {
			t.Errorf("problems lack %q:\n%s", want, problems)
		}
	}
	for _, clean := range []string{"content/skills/valid/", "content/skills/at-limit/"} {
		if strings.Contains(problems, clean) {
			t.Errorf("a valid skill was reported (%s):\n%s", clean, problems)
		}
	}
}
