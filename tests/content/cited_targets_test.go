package content

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tricell-hive/integrations/mdlinks"
)

// citedLink matches a Markdown link to a Markdown file, relative or through
// the skill: locator, followed by the section or step the text cites next to
// it: «Section» right after the link, or "step N" in the link text or right
// after it. stepBeforeLink also covers "steps 1, 3 and 5 of [link]".
var citedLink = regexp.MustCompile(`\[([^\]]*)\]\(((?:skill:)?[^)#\s]+\.md)(#[^)\s]*)?\)(\s*«([^»]+)»|\s+` + stepList + `)?`)

var citedBefore = regexp.MustCompile(`«([^»]+)»\s+of\s+(?:the\s+)?\[[^\]]*\]\(((?:skill:)?[^)#\s]+\.md)(?:#[^)\s]*)?\)`)

const stepList = `(?i)\bsteps?\s+(\d+(?:(?:,\s*(?:and\s+)?|\s+(?:and|to)\s+)\d+)*)\b`

var (
	stepInLinkText = regexp.MustCompile(stepList)
	stepBeforeLink = regexp.MustCompile(stepList + `\s+of\s+(?:the\s+)?$`)
	stepNumber     = regexp.MustCompile(`\d+`)
)

// A reused number can silently redirect a reader to a different procedure.
// These workflows expose named destinations for their cross-file callers.
func usesNamedSections(root, target string) bool {
	rel, err := filepath.Rel(filepath.Join(root, "skills"), target)
	if err != nil {
		return false
	}
	switch filepath.ToSlash(rel) {
	case "hive-mode/SKILL.md", "flow-plan/SKILL.md", "flow-build/SKILL.md",
		"flow-verify/SKILL.md", "flow-close/SKILL.md", "create-design/SKILL.md":
		return true
	}
	return false
}

// TestCitedSectionsAndStepsExist fails when guidance cites a section or a
// step of a file it links and that file has no such section or step. A
// section exists as a heading with that text, or as a bold label at the start
// of an item or paragraph followed by ".", ":" or "," (inside or outside the
// bold). A legacy step is a numbered item or a numbered heading in the
// linked file. A section is cited as «Section» right after the link or as
// «Section» of [link](file.md). It checks only that the target
// exists, not that it says what the citation attributes to it.
func TestCitedSectionsAndStepsExist(t *testing.T) {
	problems, found, err := citedProblems("../../content")
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
	if found.after == 0 || found.before == 0 || found.steps == 0 {
		t.Errorf("the scan found %+v citations; each form must occur, or its pattern no longer matches the guidance", found)
	}
}

// citationCounts counts the citations of each form whose target file exists.
type citationCounts struct {
	after  int // «Section» right after the link
	before int // «Section» of [link](file.md)
	steps  int // step N
}

// citedProblems scans every Markdown file under root (the content folder) and
// returns one problem per cited section or step the linked file lacks, with the
// number of citations of each form it checked.
func citedProblems(root string) ([]string, citationCounts, error) {
	var problems []string
	var found citationCounts
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		rel, _ := filepath.Rel(root, path)
		check := func(at int, targetLink, section, step string, counter *int) {
			target := resolveCitedTarget(root, path, targetLink)
			line := strings.Count(text[:at], "\n") + 1
			body, err := os.ReadFile(target)
			if err != nil {
				return // a missing file is the installer's finding (tooling/management/references.go)
			}
			if section != "" {
				*counter++
				if !hasCitedSection(string(body), section) {
					problems = append(problems, fmt.Sprintf("content/%s:%d cites «%s» of %s, which has no heading or bold label with that name: link the file that holds it, with its anchor, or rename the citation", rel, line, section, target))
				}
			}
			if step != "" {
				found.steps++
				if target != path && usesNamedSections(root, target) {
					problems = append(problems, fmt.Sprintf("content/%s:%d cites step %s of %s: link the named section so renumbering preserves the instruction", rel, line, step, target))
				} else if !hasCitedStep(string(body), step) {
					problems = append(problems, fmt.Sprintf("content/%s:%d cites step %s of %s, which has no numbered item or heading %s.: cite the step that exists, or link the file that holds the rule", rel, line, step, target, step))
				}
			}
		}
		for _, m := range citedLink.FindAllStringSubmatchIndex(text, -1) {
			linkText := text[m[2]:m[3]]
			var section, step string
			if m[10] >= 0 {
				section = strings.TrimSpace(text[m[10]:m[11]])
			}
			if m[12] >= 0 {
				step = text[m[12]:m[13]]
			} else if s := stepInLinkText.FindStringSubmatch(linkText); s != nil {
				step = s[1]
			} else if s := stepBeforeLink.FindStringSubmatch(text[:m[0]]); s != nil {
				step = s[1]
			}
			if section != "" {
				check(m[0], text[m[4]:m[5]], section, "", &found.after)
			}
			for _, n := range stepNumber.FindAllString(step, -1) {
				check(m[0], text[m[4]:m[5]], "", n, &found.after)
			}
		}
		for _, m := range citedBefore.FindAllStringSubmatchIndex(text, -1) {
			check(m[0], text[m[4]:m[5]], strings.TrimSpace(text[m[2]:m[3]]), "", &found.before)
		}
		return nil
	})
	return problems, found, err
}

func TestCitedTargetsCatchAMissingSection(t *testing.T) {
	root := t.TempDir()
	skills := filepath.Join(root, "skills")
	writeFile(t, filepath.Join(skills, "a", "target.md"), "# Title\n\n## Real section\n\n**Label.** text\n\n1. first step\n2. second step\n")
	writeFile(t, filepath.Join(skills, "a", "good.md"), "See [t](target.md) «Real section» and «Label» of [t](target.md), then [t](target.md) step 2 and [t step 1](target.md); also [t](skill:a/target.md) «Real section».\n")
	problems, found, err := citedProblems(root)
	if err != nil || len(problems) != 0 {
		t.Fatalf("valid citations: problems = %v, err = %v", problems, err)
	}
	if found.after < 2 || found.before != 1 || found.steps != 2 {
		t.Errorf("valid citations counted as %+v", found)
	}
	writeFile(t, filepath.Join(skills, "a", "bad.md"), "See [t](target.md) «Gone section», «Vanished» of [t](target.md), [t](target.md) step 9, [t step 7](target.md) and [t](skill:a/target.md) «Also gone».\n")
	problems, _, err = citedProblems(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 5 {
		t.Fatalf("got %d problems, want 5: %v", len(problems), problems)
	}
	for _, want := range []string{"«Gone section»", "«Vanished»", "step 9", "step 7", "«Also gone»"} {
		found := false
		for _, problem := range problems {
			found = found || strings.Contains(problem, want)
		}
		if !found {
			t.Errorf("no problem names %s: %v", want, problems)
		}
	}
}

func resolveCitedTarget(root, from, link string) string {
	if strings.HasPrefix(link, "skill:") {
		return filepath.Join(root, "skills", filepath.FromSlash(strings.TrimPrefix(link, "skill:")))
	}
	return filepath.Join(filepath.Dir(from), filepath.FromSlash(link))
}

func hasCitedSection(body, name string) bool {
	q := regexp.QuoteMeta(name)
	heading := regexp.MustCompile(`(?m)^#+\s+` + q + `\s*$`)
	label := regexp.MustCompile(`(?m)^\s*(?:[-*]\s+|\d+\.\s+)?\*\*` + q + `(?:[.:,]\*\*|\*\*[.:,])`)
	return heading.MatchString(body) || label.MatchString(body)
}

func hasCitedStep(body, n string) bool {
	return regexp.MustCompile(fmt.Sprintf(`(?m)^(?:#{1,6} +)?%s\.\s`, regexp.QuoteMeta(n))).MatchString(mdlinks.OutsideFences(body))
}

func TestWorkflowCitationsSurviveRenumbering(t *testing.T) {
	root := t.TempDir()
	skills := filepath.Join(root, "skills")
	owner := filepath.Join(skills, "flow-build", "SKILL.md")
	reader := filepath.Join(skills, "guide", "SKILL.md")
	writeFile(t, owner, "## Task verification\n\n9. Verify.\n\n3. Deliver.\n")
	writeFile(t, filepath.Join(skills, "guide", "other.md"), "1. Start.\n### 5. End.\n~~~\n3. Example.\n~~~\n")
	for _, tc := range []struct {
		name, text, problem string
	}{
		{"new label", "See [check the task](../flow-build/SKILL.md#task-verification).", ""},
		{"old number reused", "See [Build](../flow-build/SKILL.md) step 3.", "step 3"},
		{"before link", "Use step 3 of [Build](skill:flow-build/SKILL.md).", "step 3"},
		{"inside link", "Use [Build step 3](../flow-build/SKILL.md).", "step 3"},
		{"middle missing", "Use steps 1, 3 and 5 of [other](other.md).", "step 3"},
		{"legacy steps", "Use steps 1 and 5 of [other](other.md).", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFile(t, reader, tc.text+"\n")
			got, _, err := citedProblems(root)
			if err != nil || (tc.problem == "" && len(got) != 0) || (tc.problem != "" && (len(got) != 1 || !strings.Contains(got[0], tc.problem))) {
				t.Fatalf("want problem %q, got %v, error %v", tc.problem, got, err)
			}
		})
	}
}
