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

	"tricell-hive/integrations/mdlinks"
)

// leafLink names a file that must link a leaf at the step where the leaf's
// rule applies, so the rule is loaded at that moment.
type leafLink struct {
	leaf string
	from string
}

var leafLinks = []leafLink{
	{"hive-core/principles/naming-language", "content/skills/flow-verify/SKILL.md"},
	{"hive-core/principles/naming-language", "content/skills/flow-plan/SKILL.md"},
	{"hive-core/principles/naming-language", "content/agents/review/hive-review-plan.md"},
	{"hive-core/principles/naming-language", "content/agents/review/hive-review-code.md"},
	{"hive-core/principles/naming-language", "content/agents/quality/hive-verify-task.md"},
	{"hive-core/build/form-validation", "content/skills/flow-plan/SKILL.md"},
	{"hive-core/build/form-validation", "content/skills/hive-core/ui/ui-plan.md"},
	{"hive-core/build/form-validation", "content/agents/development/hive-build-code.md"},
	{"flow-build/references/first-view", "content/skills/flow-build/SKILL.md"},
	{"hive-core/ui/ui-example", "content/skills/flow-verify/SKILL.md"},
	{"hive-core/ui/ui-example", "content/skills/hive-core/ui/design-stage.md"},
	{"create-design/references/ui-criteria", "content/skills/hive-core/ui/ui-plan.md"},
	{"hive-core/ui/a11y-audit", "content/skills/hive-core/build/verification-floor.md"},
	{"unslop/SKILL", "content/skills/hive-core/git/git-commit.md"},
	{"unslop/SKILL", "content/skills/hive-core/review/blast-radius.md"},
	{"hive-core/review/review-evidence", "content/skills/hive-core/review/review-findings.md"},
	{"hive-core/review/review-findings", "content/skills/create-issue/SKILL.md"},
	{"hive-core/close/close-cleanup", "content/skills/hive-core/close/close-hygiene.md"},
	{"hive-core/business/business-record", "content/skills/hive-core/business/business-rules.md"},
	{"hive-core/build/background-wait", "content/skills/hive-core/build/checks.md"},
	{"hive-core/build/background-wait", "content/skills/hive-core/delegation/child-brief.md"},
	{"hive-core/build/background-wait", "content/skills/hive-core/messages/questions.md"},
	{"hive-core/build/background-wait", "content/skills/hive-core/git/merge-gate.md"},
	{"hive-core/build/background-wait", "content/skills/flow-deploy/SKILL.md"},
	{"hive-core/build/background-wait", "content/skills/unattended-delegation/SKILL.md"},
	{"hive-core/messages/reasons-and-blockers", "content/skills/hive-core/plan/checkpoint/resume.md"},
	{"git-workflow/references/pr-captures", "content/skills/hive-core/plan/checkpoint/resume.md"},
	{"hive-core/plan/checkpoint/resume", "content/skills/hive-core/ui/before-captures.md"},
}

func linkProblems(root string, links []leafLink) []string {
	var problems []string
	for _, link := range links {
		from := filepath.Join(root, filepath.FromSlash(link.from))
		data, err := os.ReadFile(from)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", link.from, err))
			continue
		}
		want := filepath.Join(root, "content", "skills", filepath.FromSlash(link.leaf)+".md")
		if !linkedDestinations(root, from, string(data))[want] {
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
		{"hive-core/build/c", "content/skills/flow-build/SKILL.md"},
		{"principles/index", "content/skills/flow-build/SKILL.md"},
		{"d", "content/skills/flow-build/SKILL.md"},
	})
	if len(got) != 2 || !strings.Contains(got[0], "does not link principles/index") || !strings.Contains(got[1], "does not link d") {
		t.Errorf("unexpected problems: %v", got)
	}
}

const inlineLink = `\[([^\[\]]*)\]\(\s*(<[^>\n]+>|[^\s)]+)(?:\s+"[^"\n]*")?\s*\)`

var (
	markdownLinkDestination = regexp.MustCompile(inlineLink)
	literalMarkup           = regexp.MustCompile("\\\\[\\\\\\[\\]]|``[^\\n]*?``|`[^`\\n]*`")
	maskBrackets            = strings.NewReplacer("[", " ", "]", " ")
	referenceDefinition     = regexp.MustCompile(`^ {0,3}\[([^\]\n]+)\]:\s*(<[^>\n]+>|[^\s]+)`)
	referenceUse            = regexp.MustCompile(`\[([^\]\n]*)\](?:\[([^\]\n]*)\]|\([^\n)]*\))?`)
)

// Keep source line numbers for diagnostics. A definition alone does not send
// a reader to the resource, so resolve only references the prose uses.
func instructionLinks(text string) string {
	fenced := mdlinks.MapOutsideFences(text, func(string) string { return "" })
	lines := strings.Split(text, "\n")
	definitions := map[string]string{}
	label := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	for i, code := range strings.Split(fenced, "\n") {
		if code != "" {
			lines[i] = ""
			continue
		}
		lines[i] = literalMarkup.ReplaceAllStringFunc(lines[i], maskBrackets.Replace)
		if d := referenceDefinition.FindStringSubmatch(lines[i]); d != nil {
			if key := label(d[1]); definitions[key] == "" {
				definitions[key] = d[2]
			}
			lines[i] = ""
		}
	}
	text = strings.Join(lines, "\n")
	if len(definitions) == 0 {
		return text
	}
	return referenceUse.ReplaceAllStringFunc(text, func(ref string) string {
		if strings.HasSuffix(ref, ")") {
			return ref
		}
		m := referenceUse.FindStringSubmatch(ref)
		key := m[2]
		if key == "" {
			key = m[1]
		}
		if dst, ok := definitions[label(key)]; ok {
			return "[" + m[1] + "](" + dst + ")"
		}
		return ref
	})
}

func resourcePath(link string) string {
	target, _, _ := strings.Cut(strings.Trim(link, "<>"), "#")
	return target
}

func linkedDestinations(root, from, text string) map[string]bool {
	links := map[string]bool{}
	for _, m := range markdownLinkDestination.FindAllStringSubmatch(instructionLinks(text), -1) {
		target := resourcePath(m[2])
		if target == "" || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
			continue
		}
		resolved := resolveCitedTarget(filepath.Join(root, "content"), from, target)
		if resolved != from {
			links[resolved] = true
			if _, section, ok := strings.Cut(strings.Trim(m[2], "<>"), "#"); ok && section != "" {
				links[resolved+"#"+section] = true
			}
		}
	}
	return links
}

// Counting inbound links alone would let two unreachable files validate each other.
func linkedFiles(root string) (map[string]bool, error) {
	dir := filepath.Join(root, "content")
	edges := map[string]map[string]bool{}
	var queue []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Type()&os.ModeSymlink != 0 || filepath.Ext(path) != ".md" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		edges[path] = linkedDestinations(root, path, string(data))
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		entry := len(parts) == 3 && parts[0] == "skills" && parts[1] != coreSkillName && parts[2] == "SKILL.md"
		role := len(parts) == 3 && parts[0] == "agents"
		if entry || role || filepath.ToSlash(rel) == "guidance/global.md" {
			queue = append(queue, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	visited := map[string]bool{}
	linked := map[string]bool{}
	for i := 0; i < len(queue); i++ {
		from := queue[i]
		if visited[from] {
			continue
		}
		visited[from] = true
		for to := range edges[from] {
			linked[to] = true
			if _, ok := edges[to]; ok && !visited[to] {
				queue = append(queue, to)
			}
		}
	}
	return linked, nil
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
	writeFile(t, filepath.Join(skills, "flow", "references", "left.md"), "[right](right.md)")
	writeFile(t, filepath.Join(skills, "flow", "references", "right.md"), "[left](left.md)")
	writeFile(t, filepath.Join(skills, coreSkillName, "SKILL.md"), "[unreachable](../flow/references/left.md)")
	writeFile(t, filepath.Join(skills, "flow", "assets", "free.md"), "Not a reference, so not checked.\n")
	got, err := unlinkedGuides(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"content/skills/flow/references/deep/orphan2.md",
		"content/skills/flow/references/left.md",
		"content/skills/flow/references/orphan.md",
		"content/skills/flow/references/right.md",
		"content/skills/hive-mode/playbooks/q.md",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("orphans = %v, want %v", got, want)
	}
	writeFile(t, filepath.Join(skills, "flow", "SKILL.md"), "Read [a](references/a.md), [o](references/orphan.md), [enter](references/left.md), [d](references/deep/orphan2.md), [p](skill:hive-mode/playbooks/p.md), [q](skill:hive-mode/playbooks/q.md).\n")
	if got, err := unlinkedGuides(root); err != nil || len(got) != 0 {
		t.Errorf("after linking every guide: orphans = %v, err = %v", got, err)
	}
}

func TestLeavesAreLinkedByDestination(t *testing.T) {
	root := t.TempDir()
	const from = "content/skills/flow-plan/SKILL.md"
	for _, tc := range []struct {
		name, text string
		want       bool
	}{
		{"renamed", "[terminology](../hive-core/principles/naming-language.md#how-to-name)", true},
		{"locator", "[terms](skill:hive-core/principles/naming-language.md)", true},
		{"definition", "[naming][Terms]\n\n[terms]: ../hive-core/principles/naming-language.md", true},
		{"collapsed", "[terms][]\n\n[terms]: <../hive-core/principles/naming-language.md>", true},
		{"shortcut", "[terms]\n\n[terms]: ../hive-core/principles/naming-language.md", true},
		{"inline has priority", "[terms](other.md)\n\n[terms]: ../hive-core/principles/naming-language.md", false},
		{"code label", "Example: `[terms]`.\n\n[terms]: ../hive-core/principles/naming-language.md", false},
		{"escaped label", "\\[terms]\n\n[terms]: ../hive-core/principles/naming-language.md", false},
		{"code in link text", "Read [`terms`][terms].\n\n[terms]: ../hive-core/principles/naming-language.md", true},
		{"unused", "[terms]: ../hive-core/principles/naming-language.md", false},
		{"example reference", "~~~\n[naming][terms]\n~~~\n[terms]: ../hive-core/principles/naming-language.md", false},
		{"same suffix", "[terms](../other/principles/naming-language.md)", false},
		{"not a link", "See ../hive-core/principles/naming-language.md", false},
		{"example", "~~~\n[terms](../hive-core/principles/naming-language.md)\n~~~", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFile(t, filepath.Join(root, from), tc.text+"\n")
			got := linkProblems(root, []leafLink{{"hive-core/principles/naming-language", from}})
			if (len(got) == 0) != tc.want {
				t.Errorf("want linked = %v, problems = %v", tc.want, got)
			}
		})
	}
}

func entryProblems(root, guide, before string, required ...string) []string {
	from := filepath.Join(root, "content", "skills", guide)
	data, err := os.ReadFile(from)
	if err != nil {
		return []string{err.Error()}
	}
	prefix, _, found := strings.Cut(string(data), "\n## "+before+"\n")
	if !found {
		return []string{fmt.Sprintf("%s: missing action %q", guide, before)}
	}
	links := linkedDestinations(root, from, prefix)
	var problems []string
	for _, leaf := range required {
		name, section, _ := strings.Cut(leaf, "#")
		want := filepath.Join(root, "content", "skills", coreSkillName, name+".md")
		if section != "" {
			want += "#" + section
		}
		if !links[want] {
			problems = append(problems, fmt.Sprintf("%s: link %s before %s", guide, leaf, before))
		}
	}
	return problems
}

func TestContrastScopeAtReview(t *testing.T) {
	const root = "../.."
	criteria := filepath.Join(root, "content/skills/create-design/references/ui-criteria.md")
	data, err := os.ReadFile(criteria)
	if err != nil {
		t.Fatal(err)
	}
	contrast, _ := sectionText(string(data), "### Contrast")
	if !strings.Contains(contrast, "separately for each foreground and background pair") {
		t.Error("a stock button must not exempt custom warning text in the same dialog")
	}
	exceptions, standard, found := strings.Cut(contrast, "Skip routine contrast checks for stock components")
	if !found || !strings.Contains(exceptions, "user requests") || !strings.Contains(exceptions, "regression") || !strings.Contains(exceptions, "legibility") {
		t.Error("keep explicit requests, regressions and legibility checks ahead of the default exemption")
	}
	exemption, _, hasCustom := strings.Cut(standard, "Check custom colors")
	if !hasCustom || !strings.Contains(exemption, "existing tokens in their intended roles and pairings") ||
		!strings.Contains(exemption, "explicitly applying both tokens") || !strings.Contains(exemption, "opacity and effective surfaces") {
		t.Error("distinguish applying a standard pair from changing the colors or surface behind it")
	}
	scope := criteria + "#contrast"
	if !strings.Contains(exceptions, "reviewer brief supplies no such requirement") {
		t.Error("a generic reviewer brief cannot create an explicit contrast requirement")
	}
	for _, source := range []string{
		"agents/design/hive-design-ui.md",
		"agents/review/hive-review-ux.md",
		"skills/create-design/references/criteria.md",
		"skills/hive-core/ui/a11y-audit.md",
		"skills/hive-core/ui/ui-verification.md",
	} {
		t.Run(source, func(t *testing.T) {
			path := filepath.Join(root, "content", source)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(source, "/a11y-audit.md") && !strings.Contains(string(data), "Keep all other rules active.") {
				t.Error("filter only contrast findings and retain the other accessibility checks")
			}
			if !linkedDestinations(root, path, string(data))[scope] {
				t.Error("apply the shared contrast scope before requiring a measurement or reporting an audit result")
			}
		})
	}
}

func TestValidationGateFollowsReview(t *testing.T) {
	const root = "../.."
	guide := filepath.Join(root, "content/skills/flow-verify/SKILL.md")
	data, err := os.ReadFile(guide)
	if err != nil {
		t.Fatal(err)
	}
	before, after, found := strings.Cut(string(data), "\n## Final validation\n")
	gate := filepath.Join(root, "content/skills/hive-core/messages/questions/gate.md")
	if !found || linkedDestinations(root, guide, before)[gate] || !linkedDestinations(root, guide, after)[gate] {
		t.Fatal("link the approval round only in final validation, after review")
	}
}

func TestDirectEntryGuards(t *testing.T) {
	for _, scope := range []struct {
		guide, before string
		leaves        []string
	}{
		{"hive-mode/SKILL.md", "Investigation", []string{"messages/questions#what-to-ask"}},
		{"hive-core/messages/questions.md", "Format", []string{"plan/scope-changes"}},
		{"flow-build/SKILL.md", "Start the build", []string{"messages/questions#what-to-ask", "plan/scope-changes", "plan/external-effects", "build/checks", "build/security-boundaries", "plan/checkpoint"}},
		{"flow-verify/SKILL.md", "Acceptance walk", []string{"plan/scope-changes", "plan/external-effects", "build/checks", "plan/checkpoint"}},
		{"flow-verify/SKILL.md", "Reviews and validation", []string{"build/verification-floor", "review/no-comments", "review/suppression-review"}},
		{"flow-verify/SKILL.md", "Final validation", []string{"review/review-evidence", "review/review-findings", "review/review-findings#blocking-findings", "build/background-wait#before-you-wait", "delegation/reviewer-brief"}},
		{"hive-core/review/review-findings.md", "Independent follow-ups", []string{"review/review-evidence", "messages/reasons-and-blockers", "git/merge-gate", "close/close-report#findings"}},
		{"hive-core/close/close-report.md", "Close report", []string{"review/review-findings#independent-follow-ups"}},
		{"flow-close/SKILL.md", "Receipt", []string{"review/review-findings#independent-follow-ups"}},
		{"unattended-delegation/SKILL.md", "Decision log", []string{"review/review-findings#independent-follow-ups", "review/review-findings#blocking-findings"}},
		{"git-workflow/SKILL.md", "Publication", []string{"git/foreign-commits", "git/git-commit", "git/git-commit#publication-text"}},
		{"hive-core/git/git-commit.md", "Stage and commit", []string{"../git-workflow/SKILL#publication"}},
		{"git-workflow/references/pr-captures.md", "Upload and edit", []string{"plan/checkpoint/resume"}},
		{"flow-plan/SKILL.md", "Approaches", []string{"plan/scope-changes", "plan/external-effects", "ui/design-stage"}},
		{"flow-plan/SKILL.md", "Draft", []string{"messages/questions#what-to-ask", "ui/ui-plan"}},
		{"create-design/SKILL.md", "Repeat a pattern", []string{"../create-design/references/example-record", "../create-design/references/approval#choose", "../create-design/references/approval#record-the-approval"}},
		{"create-design/references/approval.md", "Record the approval", []string{"ui/ui-example#coverage", "messages/questions#format"}},
		{"flow-build/SKILL.md", "Start the build", []string{"ui/design-stage", "ui/ui-plan", "ui/ui-example#coverage", "ui/before-captures", "ui/ui-verification", "ui/walkthrough#where-captures-go"}},
		{"flow-verify/SKILL.md", "Acceptance walk", []string{"ui/ui-plan", "ui/ui-verification", "ui/walkthrough#where-captures-go"}},
		{"flow-verify/SKILL.md", "Reviews and validation", []string{"ui/ui-example#coverage"}},
		{"hive-core/ui/viewer.md", "Publish captures", []string{"ui/walkthrough#where-captures-go", "plan/checkpoint/resume"}},
		{"hive-core/ui/viewer-close.md", "Close and input hygiene", []string{"ui/walkthrough#where-captures-go"}},
		{"swarm/SKILL.md", "Caps and end", []string{"ui/walkthrough#where-captures-go", "../git-workflow/references/pr-captures"}},
		{"unattended-delegation/SKILL.md", "Decision log", []string{"ui/walkthrough#where-captures-go"}},
		{"create-report/SKILL.md", "Printed documents", []string{"close/close-report#delivery"}},
		{"hive-core/close/close-report.md", "Close report", []string{"ui/viewer-close#close-and-input-hygiene", "build/verification-floor#what-the-report-carries", "messages/reasons-and-blockers#questions-from-the-user"}},
	} {
		for _, problem := range entryProblems("../..", scope.guide, scope.before, scope.leaves...) {
			t.Error(problem)
		}
	}
	const publisher = "../../content/skills/hive-core/git/git-commit.md"
	data, err := os.ReadFile(publisher)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := sectionText(mdlinks.OutsideFences(string(data)), "## Publication text")
	if problem := publicationProblem(body); problem != "" {
		t.Errorf("%s: %s", publisher, problem)
	}
}

func publicationProblem(body string) string {
	text := strings.ToLower(strings.Join(strings.Fields(literalMarkup.ReplaceAllString(body, "")), " "))
	claim := regexp.MustCompile(`\b(?:check|verify|confirm|validate|make|substantiate|reproduce)\b`)
	counts := regexp.MustCompile(`\bcounts?\b`)
	trees := regexp.MustCompile(`\btrees?\b`)
	revision := regexp.MustCompile(`\b(?:commit|revision|sha)\b`)
	directive := regexp.MustCompile(`(?:^|[-,] | and )(?:include|provide|give|show|supply|cite|publish|record|state|share|with)\b`)
	const action = `(?:reproduc|regenerat|recreat)es?|rerun|repeat`
	const target = `it|them|(?:[a-z-]+ )*(?:result|claim|figure|count|tree|check|measurement|calculation)s?`
	reproduce := regexp.MustCompile(`\b(?:` + action + `) (?:` + target + `)\b`)
	outputContrast := regexp.MustCompile(`, not (?:its|their|the) (?:output|logs?)\b`)
	exception := regexp.MustCompile(`\b(?:omit|skip|optional(?:ly)?|never|may|not|only (?:for|in|on|when|if)|on request|if requested|can wait|after publication)\b`)
	var checked, reproducible bool
	for _, sentence := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(".!?;", r) }) {
		sentence = strings.TrimSpace(outputContrast.ReplaceAllString(sentence, ""))
		prefix, purpose, hasCommand := strings.Cut(sentence, "command")
		hasClaim := counts.MatchString(sentence) && trees.MatchString(sentence)
		if (hasCommand || hasClaim) && (strings.Contains(prefix, "without ") || exception.MatchString(sentence)) {
			return "remove the conflicting publication instruction"
		}
		checked = checked || hasClaim && claim.MatchString(sentence) && revision.MatchString(sentence)
		if hasCommand && directive.MatchString(prefix) {
			reproducible = reproducible || reproduce.MatchString(purpose) || strings.HasSuffix(prefix, "reproduction ")
		}
	}
	if !checked {
		return "verify each count or tree claim at the revision that carries it"
	}
	if !reproducible {
		return "require the command that reproduces the claim"
	}
	return ""
}

func TestPublicationRequiresReproducibleClaims(t *testing.T) {
	const check = "For every count or tree claim, check the revision that publishes it. "
	const reproduce = "Provide a command to reproduce the result."
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"equivalent", check + reproduce, true},
		{"separated terms", check + "Include the command needed to reproduce it.", true},
		{"reordered claims", "Confirm the tree and file count claims against the exact commit and provide an executable command readers can use to reproduce the figures.", true},
		{"negated result", check + "Include a command that does not reproduce it.", false},
		{"same clause", "Make each count or tree claim true at the commit that lands it, with the command that regenerates it.", true},
		{"credentials unnecessary", check + "Include the command that reproduces the result without credentials.", true},
		{"omitted output", check + "Include the command that reproduces it, not its output.", true},
		{"named purpose", check + "Give readers the reproduction command.", true},
		{"only the command", check + "Provide only the command to reproduce the claim.", true},
		{"commit exception", check + "Provide a command to reproduce the result only for commits.", false},
		{"on request", check + "Include the command that reproduces it only on request.", false},
		{"conditional prefix", check + "Include, on request, the command that reproduces it.", false},
		{"conditional suffix", check + "Include the command that reproduces it if requested.", false},
		{"negated destination", check + "Include the command that reproduces it in commits but not in pull requests.", false},
		{"unnecessary command", check + reproduce + " The command is not necessary for a merge.", false},
		{"every claim", check + "Include the command that reproduces every claim.", true},
		{"descriptive modifier", check + "Include the command that reproduces the published count.", true},
		{"optional after command", check + reproduce + " For pull requests, the command is optional.", false},
		{"permission to omit", check + reproduce + " For commits, the command may be omitted.", false},
		{"waived requirement", check + reproduce + " The command is not required for a merge.", false},
		{"unrelated object", check + "Include the command that reproduces the bug.", false},
		{"one missing subject", "Verify each tree or tree claim at the commit. " + reproduce, false},
		{"unrelated subject", "Verify each account or tree claim at the commit. " + reproduce, false},
		{"unrelated repeat", check + "Include a command to repeat the login.", false},
		{"only a link", "[Publication](../../git-workflow/SKILL.md#publication)", false},
		{"omit", check + "Omit the command that reproduces it.", false},
		{"different command", check + "Include the command to start the app.", false},
		{"optional", check + "Optionally include the command that reproduces it.", false},
		{"contradiction", check + reproduce + " For pull requests, skip the reproduction command.", false},
		{"late", "Verify every count or tree claim after publication. " + reproduce, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if problem := publicationProblem(tc.body); (problem == "") != tc.want {
				t.Errorf("want reproducible claims = %v, problem = %q", tc.want, problem)
			}
		})
	}
}

func TestEntryChecksThePointOfUse(t *testing.T) {
	root := t.TempDir()
	const step = "Use the service"
	const leaf = "plan/external-effects"
	const link = "[write scope](../hive-core/plan/external-effects.md)"
	for _, tc := range []struct {
		name, before, after string
		want                bool
	}{
		{"before", link, "", true},
		{"after", "", link, false},
		{"no trigger", "", "", false},
		{"example", "`" + link + "`", "", false},
		{"different wording", "[side effects](skill:hive-core/plan/external-effects.md)", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFile(t, filepath.Join(root, "content", "skills", "flow", "SKILL.md"), tc.before+"\n## "+step+"\n"+tc.after)
			if got := entryProblems(root, "flow/SKILL.md", step, leaf); (len(got) == 0) != tc.want {
				t.Errorf("entry problems: %v, want reachable %v", got, tc.want)
			}
			if got := entryProblems(root, "flow/SKILL.md", step, leaf+"#another-section"); len(got) == 0 {
				t.Error("a link to the file alone satisfied a required section")
			}
		})
	}
}
