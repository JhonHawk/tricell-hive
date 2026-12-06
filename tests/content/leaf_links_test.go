package content

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// leafLink names a file that must link a leaf at the step where the leaf's
// rule applies, so the rule is loaded at that moment.
type leafLink struct {
	leaf string
	from string
}

// leafLinks lists the leaf links a rule's incident justifies (naming-language,
// 0af323ce; form-validation, 7a6a7289; first-view, 84ea0449): the files that
// link the leaf at the step where its rule applies. A rule leaf is named by its
// file name without its domain folder; the principle index by its path under
// hive-core; a skill's reference by its path under that skill; the language
// leaf and a flow skill by their skill name. A reference or playbook that no
// file links at all is TestReferencesAndPlaybooksHaveAnInboundLink's.
var leafLinks = []leafLink{
	{"principles/naming-language", "content/skills/flow-verify/SKILL.md"},
	{"principles/naming-language", "content/skills/flow-plan/SKILL.md"},
	{"principles/naming-language", "content/agents/review/hive-review-plan.md"},
	{"principles/naming-language", "content/agents/review/hive-review-code.md"},
	{"principles/naming-language", "content/agents/quality/hive-verify-task.md"},
	{"form-validation", "content/skills/flow-plan/SKILL.md"},
	{"form-validation", "content/skills/hive-core/ui/ui-plan.md"},
	{"form-validation", "content/agents/development/hive-build-backend.md"},
	{"references/first-view", "content/skills/flow-build/SKILL.md"},
}

// leafLinkPatternFor returns the pattern a file must match to link the leaf: a
// rule leaf is a file of a hive-core domain folder, linked by its path or, from
// a sibling leaf, by its file name; a name with a folder, such as the principle
// index, is linked by that path; any other leaf is a skill, linked by its
// entrypoint.
func leafLinkPatternFor(leaf string) *regexp.Regexp {
	if leaf == languageLeafName || leaf == "unattended-delegation" {
		return regexp.MustCompile(regexp.QuoteMeta(leaf + "/SKILL.md"))
	}
	if strings.Contains(leaf, "/") {
		return regexp.MustCompile(`(^|[/(])` + regexp.QuoteMeta(leaf+".md"))
	}
	return regexp.MustCompile(`(^|[/(])` + regexp.QuoteMeta(leaf+".md"))
}

func linkProblems(root string, links []leafLink) []string {
	var problems []string
	for _, link := range links {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(link.from)))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", link.from, err))
			continue
		}
		if !leafLinkPatternFor(link.leaf).MatchString(string(data)) {
			problems = append(problems, fmt.Sprintf("%s does not link %s", link.from, link.leaf))
		}
	}
	return problems
}

func TestLeavesAreLinkedWhereTheyApply(t *testing.T) {
	for _, problem := range linkProblems("../..", leafLinks) {
		t.Error(problem)
	}
}

func TestLeavesAreLinkedCatchesMissingLink(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "content", "skills", "flow-build", "SKILL.md"), "Commit, reading [c](../hive-core/build/c.md).\n")
	got := linkProblems(root, []leafLink{
		{"c", "content/skills/flow-build/SKILL.md"},
		{"principles/index", "content/skills/flow-build/SKILL.md"},
		{"d", "content/skills/flow-build/SKILL.md"},
	})
	if len(got) != 2 || !strings.Contains(got[0], "does not link principles/index") || !strings.Contains(got[1], "does not link d") {
		t.Errorf("unexpected problems: %v", got)
	}
}

// markdownLinkDestination matches the destination of an inline Markdown link.
var markdownLinkDestination = regexp.MustCompile(`\]\(([^)\s]+)[^)]*\)`)

// linkedFiles returns the set of files under root/content that another
// Markdown file links, resolving a relative destination from the linking file
// and a skill:<skill>/<path> destination under content/skills. A file's link to
// itself does not count.
func linkedFiles(root string) (map[string]bool, error) {
	linked := map[string]bool{}
	skills := filepath.Join(root, "content", "skills")
	err := filepath.WalkDir(filepath.Join(root, "content"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range markdownLinkDestination.FindAllStringSubmatch(string(data), -1) {
			target, _, _ := strings.Cut(m[1], "#")
			var resolved string
			switch {
			case target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:"):
				continue
			case strings.HasPrefix(target, "skill:"):
				resolved = filepath.Join(skills, filepath.FromSlash(strings.TrimPrefix(target, "skill:")))
			default:
				resolved = filepath.Join(filepath.Dir(path), filepath.FromSlash(target))
			}
			if resolved != path {
				linked[resolved] = true
			}
		}
		return nil
	})
	return linked, err
}

// unlinkedGuides returns the files under root/content/skills/*/references/ and
// root/content/skills/hive-mode/playbooks/ that no other Markdown file links, as
// slash paths relative to root. Such a file is read by no flow step, so its
// rule never loads.
func unlinkedGuides(root string) ([]string, error) {
	linked, err := linkedFiles(root)
	if err != nil {
		return nil, err
	}
	skills := filepath.Join(root, "content", "skills")
	var orphans []string
	err = filepath.WalkDir(skills, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(skills, path)
		parts := strings.Split(filepath.ToSlash(rel), "/")
		guide := len(parts) > 2 && (parts[1] == "references" || (parts[0] == "hive-mode" && parts[1] == "playbooks"))
		if guide && !linked[path] {
			orphans = append(orphans, filepath.ToSlash(filepath.Join("content", "skills", rel)))
		}
		return nil
	})
	sort.Strings(orphans)
	return orphans, err
}

func TestReferencesAndPlaybooksHaveAnInboundLink(t *testing.T) {
	orphans, err := unlinkedGuides("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, orphan := range orphans {
		t.Errorf("%s is linked by no other file: link it at the step that needs it, or remove it", orphan)
	}
	linked, err := linkedFiles("../..")
	if err != nil {
		t.Fatal(err)
	}
	if len(linked) < 100 {
		t.Errorf("the scan found %d linked files; the link pattern or the content root is broken", len(linked))
	}
}

func TestInboundLinkCheckCatchesAnOrphan(t *testing.T) {
	root := t.TempDir()
	skills := filepath.Join(root, "content", "skills")
	writeFile(t, filepath.Join(skills, "flow", "SKILL.md"), "Read [a](references/a.md#top) and [p](skill:hive-mode/playbooks/p.md).\n")
	writeFile(t, filepath.Join(skills, "flow", "references", "a.md"), "Linked from the skill; its link to itself [a](a.md) counts for nothing.\n")
	writeFile(t, filepath.Join(skills, "flow", "references", "orphan.md"), "See [orphan](orphan.md).\n")
	writeFile(t, filepath.Join(skills, "flow", "references", "deep", "orphan2.md"), "Nothing links it.\n")
	writeFile(t, filepath.Join(skills, "hive-mode", "playbooks", "p.md"), "Linked through skill:.\n")
	writeFile(t, filepath.Join(skills, "hive-mode", "playbooks", "q.md"), "Nothing links it.\n")
	writeFile(t, filepath.Join(skills, "flow", "assets", "free.md"), "Not a reference, so not checked.\n")
	got, err := unlinkedGuides(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"content/skills/flow/references/deep/orphan2.md",
		"content/skills/flow/references/orphan.md",
		"content/skills/hive-mode/playbooks/q.md",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("orphans = %v, want %v", got, want)
	}
	writeFile(t, filepath.Join(skills, "flow", "SKILL.md"), "Read [a](references/a.md), [o](references/orphan.md), [d](references/deep/orphan2.md), [p](skill:hive-mode/playbooks/p.md), [q](skill:hive-mode/playbooks/q.md).\n")
	if got, err := unlinkedGuides(root); err != nil || len(got) != 0 {
		t.Errorf("after linking every guide: orphans = %v, err = %v", got, err)
	}
}
