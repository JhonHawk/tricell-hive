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

// homePhrase is a literal phrase of one rule and the one file that may state
// it. A rule stated in two places drifts: an agent follows the shorter copy
// and skips the rest.
type homePhrase struct {
	phrase string
	home   string
}

// homePhrases lists one literal phrase per rule and the file that must be
// its only home under content/.
var homePhrases = []homePhrase{
	{"five at most, the rest approved in one question", "content/skills/hive-core/messages/questions.md"},
	{"Before the validation, or before the push when the mode", "content/skills/hive-core/git/foreign-commits.md"},
	{"Never bypass branch protection, required reviews or required checks", "content/skills/hive-core/git/merge-gate.md"},
	{"A human reviewer holds the merge in every delivery mode", "content/skills/hive-core/git/merge-gate.md"},
	{"receive changes only through the declared promotion path", "content/skills/hive-core/git/promotion-path.md"},
	{"Wait for children with the host's wait tool", "content/skills/hive-core/delegation/child-brief.md"},
	{"writers, including the main thread, touch disjoint files", "content/skills/hive-core/delegation/delegation.md"},
	{"launch children or write trackers except [delegated tracker writes](skill:hive-core/delegation/delegated-tracker-writes.md)", "content/guidance/global.md"},
	{"has decided a batch of three or more tracker writes at one moment", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"It does not cover reads by listing", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"The child decides nothing", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"makes one write at a time, in the brief's order, never in parallel, and reads each item back", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"does not retry, with the same text or another, and returns the error with the ids already written", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"or a read-back differs, it stops", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"It returns only each write's id and link", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"a returned id is evidence only once that read shows it", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"nor the writes another rule gives the main thread by name", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"it says so before the first write and writes nothing", "content/skills/hive-core/delegation/delegated-tracker-writes.md"},
	{"Measure each one with a read-only read", "content/skills/hive-core/plan/external-facts.md"},
	{"run a project check only when its result would change an unresolved design choice", "content/skills/flow-plan/SKILL.md"},
	{"An approved scope is the user's instruction for each effect its table names", "content/skills/hive-core/plan/external-effects.md"},
	{"Never start or restart the viewer service", "content/skills/hive-core/ui/viewer.md"},
	{"Never open the window on your own before the user picks it, and never ask about it on its own", "content/skills/hive-core/ui/browser-open.md"},
	{"Never run `set viewport` or `set device` in this session", "content/skills/hive-core/ui/browser-open.md"},
	{"A reviewer's assertion alone does not confirm a finding", "content/skills/hive-core/review/review-evidence.md"},
	{"Keep data apart from executable syntax", "content/skills/hive-core/build/security-boundaries.md"},
	{"Only the user's explicit delegation activates this skill", "content/skills/unattended-delegation/SKILL.md"},
	{"An agent decision or log is not a grant", "content/skills/hive-core/delegation/unattended-effects.md"},
	{"A new decision holds only the work it affects and its dependents", "content/skills/hive-core/build/background-wait.md"},
	{"A recorded status alone proves neither entry nor authority", "content/skills/hive-core/plan/checkpoint/resume.md"},
	{"Keep a pending decision in plan progress while an E2E execution record is open", "content/skills/hive-core/plan/checkpoint/resume.md"},
	{"Keep control until you process the result or verify a return path", "content/skills/hive-core/build/background-wait.md"},
	{"is allowed when it is reversible or made reversible first and disrupts no other component", "content/skills/hive-core/delegation/unattended-effects.md"},
	{"Draw two or three examples only for a screen the user names", "content/skills/hive-core/ui/design-stage.md"},
	{"named it with its target, not whether or how to make one, and no [planning condition](../plan/proportionality.md#when-to-plan) applies", "content/skills/hive-core/messages/report-endings.md"},
	{"A single clarification does not require a plan", "content/skills/hive-core/plan/proportionality.md"},
	{"the order of steps can cause data loss or break compatibility", "content/skills/hive-core/plan/proportionality.md"},
	{"an operational task spans sessions", "content/skills/hive-core/plan/proportionality.md"},
	{"the work changes stored data, including direct corrections", "content/skills/hive-core/plan/proportionality.md"},
	{"with a known cause, promotion alone does not require Plan", "content/skills/hive-core/plan/proportionality.md"},
	{"the work must decide how to control access or recover data", "content/skills/hive-core/plan/proportionality.md"},
	{"a risky design needs review even for one person in one session", "content/skills/flow-plan/SKILL.md"},
	{"A `timeout` on one command inside the loop bounds one iteration, not the wait", "content/skills/hive-core/build/background-wait.md"},
	{"never from an unmeasured guess", "content/skills/hive-core/build/checks.md"},
	{"belongs to that work: fix it without asking or opening a ticket", "content/skills/hive-core/messages/reasons-and-blockers.md"},
	{"even as it edits a description the task did not create", "content/guidance/global.md"},
	{"in any flow when resuming or before an action unsafe to repeat: [checkpoint]", "content/guidance/global.md"},
	{"gets no second report", "content/skills/hive-core/plan/checkpoint.md"},
	{"is a failure on every host and in every mode", "content/skills/hive-core/messages/questions.md"},
	{"The round appears once per turn, in the card or in the text", "content/skills/hive-core/messages/questions.md"},
	{"name them with their count and the work they belong to, and ask whether they go in the same publication", "content/skills/hive-core/git/foreign-commits.md"},
	{"Only an explicitly assigned `hive-build-owner` may build, test, fix and create local commits", "content/skills/flow-build/references/e2e-coordination.md"},
	{"Only in the swarm mode, write the plan file and checkpoint of your assigned tickets", "content/agents/development/hive-ticket-owner.md"},
	{"allows creating or changing it only through this mode", "content/skills/audit-harness/references/engram-workspace.md"},
	{"copy into the brief of every child, builder or reviewer, each of its lines whose trigger applies", "content/skills/hive-core/delegation/child-brief.md"},
	{"is reported as not verified among the omitted checks, with that environment and the cause", "content/skills/hive-core/close/close-report.md"},
	{"The repository's linter and formatter configuration and its contributing docs win over this leaf, and so do the rules of its `CODING_STANDARDS.md` when it has one", "content/skills/hive-core/principles/go.md"},
	{"It does not restate what the compiler, `go vet`, `gofmt` or staticcheck report", "content/skills/hive-core/principles/go.md"},
}

func readHomeFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	contentDir := filepath.Join(root, "content")
	err := filepath.WalkDir(contentDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".md") {
			return err
		}
		data, readErr := os.ReadFile(path)
		if readErr == nil {
			rel, _ := filepath.Rel(root, path)
			files[filepath.ToSlash(rel)] = mdlinks.OutsideFences(string(data))
		}
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func homeProblem(files map[string]string, rule, home string, matches func(string) bool) string {
	var found []string
	for rel, text := range files {
		if matches(text) {
			found = append(found, rel)
		}
	}
	sort.Strings(found)
	if len(found) != 1 || found[0] != home {
		return fmt.Sprintf("%q must appear only in %s; found in %v", rule, home, found)
	}
	return ""
}

func homeProblems(files map[string]string, phrases []homePhrase) []string {
	flat := make(map[string]string, len(files))
	for name, text := range files {
		flat[name] = strings.Join(strings.Fields(text), " ")
	}
	var problems []string
	for _, p := range phrases {
		if problem := homeProblem(flat, p.phrase, p.home, func(text string) bool {
			return strings.Contains(text, p.phrase)
		}); problem != "" {
			problems = append(problems, problem)
		}
	}
	return problems
}

// Count the assignment for saved plans, excluding role descriptions and
// the separate review of a risky group in swarm mode.
var (
	planParagraph       = regexp.MustCompile(`(?m)^ {0,3}#{1,6}[ \t].*$|\n[ \t]*\n`)
	savedPlanAssignment = regexp.MustCompile(`(?i)(?:^|[.] |(?:^| )- )(?:for (?:a|every|each) (?:saved|written) plan|when the plan has a plan file|with a plan file), ` +
		"(?:assign|have|brief|launch) one (?:independent )?`hive-review-plan` child(?: review (?:it|the plan))?" +
		`(?:, or, when [^,.]* (?:two or more|multiple) repositories, one per repository(?: as \[[^]]+\]\(references/plan-review\.md\) sets)?)?(?:[.]|$)`)
)

func savedPlanReviewProblem(files map[string]string) string {
	return homeProblem(files, "assign one reviewer to a saved plan", "content/skills/flow-plan/SKILL.md", func(text string) bool {
		for _, paragraph := range planParagraph.Split(text, -1) {
			if savedPlanAssignment.MatchString(strings.Join(strings.Fields(paragraph), " ")) {
				return true
			}
		}
		return false
	})
}

func TestRulesHaveOneHome(t *testing.T) {
	files := readHomeFiles(t, "../..")
	if problem := savedPlanReviewProblem(files); problem != "" {
		t.Error(problem)
	}
	for _, problem := range homeProblems(files, homePhrases) {
		t.Error(problem)
	}
}

func TestRulesHaveOneHomeCatchesCopies(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "content", "skills", "hive-core", "references", "x.md"), "Keep one\nhome for a rule.\n")
	writeFile(t, filepath.Join(root, "content", "skills", "flow-build", "SKILL.md"), "Also: keep one home for a rule.\n")
	got := homeProblems(readHomeFiles(t, root), []homePhrase{
		{"keep one home for a rule", "content/skills/hive-core/references/x.md"},
		{"a rule nobody wrote", "content/skills/hive-core/references/x.md"},
	})
	if len(got) != 2 || !strings.Contains(got[0], "found in [content/skills/flow-build/SKILL.md]") || !strings.Contains(got[1], "found in []") {
		t.Errorf("unexpected problems: %v", got)
	}
}

func TestRulesHaveOneHomeForSavedPlanReview(t *testing.T) {
	for _, tc := range []struct {
		name, instruction, other string
		want                     bool
	}{
		{"rephrased", "For a saved plan, assign one independent `hive-review-plan` child.", "", true},
		{"reflowed", "When the plan has a plan file, have one\n`hive-review-plan` child review it.", "", true},
		{"several repositories", "When the plan has a plan file, have one `hive-review-plan` child review it, or, when its tasks change files in two or more repositories, one per repository as [plan review](references/plan-review.md) sets.", "", true},
		{"below heading", "## Review\nFor a saved plan, assign one `hive-review-plan` child.", "", true},
		{"copy after heading", "For a saved plan, assign one `hive-review-plan` child.", "## Review\nFor a saved plan, assign one `hive-review-plan` child.", false},
		{"optional", "For a saved plan, optionally assign one `hive-review-plan` child.", "", false},
		{"conditional", "For a saved plan, assign one independent `hive-review-plan` child only if requested.", "", false},
		{"example", "~~~\nFor a saved plan, assign one independent `hive-review-plan` child.\n~~~", "", false},
		{"missing", "Read about `hive-review-plan`.", "", false},
		{"copied", "For a saved plan, assign one `hive-review-plan` child.", "When the plan has a plan file, have one `hive-review-plan` child review it.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, filepath.Join(root, "content/skills/flow-plan/SKILL.md"), tc.instruction)
			writeFile(t, filepath.Join(root, "content/other.md"), tc.other)
			if got := savedPlanReviewProblem(readHomeFiles(t, root)); (got == "") != tc.want {
				t.Errorf("want single instruction = %v, got %v", tc.want, got)
			}
		})
	}
}
