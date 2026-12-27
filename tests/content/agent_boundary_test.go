package content

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The boundary block is the closing paragraph every role in content/agents
// carries. Its permission sentences are shared, so a role that drops or rewords
// one loses a scope, write, git, dependency, service or process rule without
// any other signal. The block a role needs depends on what its access profile
// lets it do. The sentences about how the role returns its result are not
// permissions and are not checked here, except two clauses inside them that
// protect data: the report file's mode and reporting a secret exposure first.
const (
	boundaryScope             = "Stay within the parent’s assigned scope, write ownership, and output destination. "
	boundaryWrites            = "Do not commit, push, open or merge pull requests, write to trackers or launch children. Modify or delete only the paths the brief names, list planned deletions first, and stop and report when the work needs a change outside them. "
	boundaryOwnerWrites       = "Only under an explicit E2E assignment, create local commits in the assigned repository, worktree, branch and allowed paths through the scoped-commit helper and its secret scan, preserving unrelated staging. Do not publish, push, open or merge pull requests, write to trackers, launch children, create or switch worktrees or branches, integrate other units, or use unassigned resources. Modify or delete only the paths the brief names, list planned deletions first, and stop and report when the work needs a change outside them. "
	boundaryTicketOwnerWrites = "Only in the swarm mode, write the plan file and checkpoint of your assigned tickets at the one plan-file path the brief assigns in the coordinator's checkout, and create local commits only in your assigned worktree, branch and allowed paths through the scoped-commit helper and its secret scan, preserving unrelated staging; never commit the plan file. Do not publish, push, open or merge pull requests, write to trackers or persistent memory, launch children, create or switch worktrees or branches, or use unassigned resources. Modify or delete only the paths the brief names, list planned deletions first, and stop and report when the work needs a change outside them. "
	boundaryGit               = "Never run `git stash`, `git reset`, `git checkout` or `git restore` of paths, `git clean` or `git switch` in a working tree other agents may be writing, and never `git stash` while another agent works in any worktree of the repository, since the stash list is shared. "
	boundaryDeps              = "Unless the brief says your dependency installation is not shared, run no command that installs, prunes or relinks dependencies and add none to a manifest or lockfile; pause only the work that needs one, name it in your report, and continue. "
	boundarySvc               = "Run a test suite that sets up, resets or binds a local service only on the instance the brief assigns; with none assigned, do not run it and report it as not run. "
	boundaryRun               = "Run install, build and test commands in the foreground with a timeout of at most 10 minutes; report a timeout as not completed. "
	boundaryStop              = "Stop any process you started before returning. "
	// Clauses of the return sentences that protect data, checked on their own.
	boundaryReportFileMode = "readable only by your user"
	boundarySecretFirst    = "a secret exposure first"
)

// returnAnchorExempt lists the roles whose return sentence is their own (they
// reply with evidence or a ledger path, not the profile's report), so they carry
// neither data clause.
var returnAnchorExempt = map[string]bool{"hive-build-owner": true, "hive-ticket-owner": true, "hive-write-ledger": true}

// Each block is the run of permission sentences, which a role carries
// contiguously, whatever it says before or after them. The scope sentence uses
// a typographic apostrophe, as every role does.
var boundaryByProfile = map[string]string{
	// implement: may write, so it also carries the write-scope rules.
	"implement": boundaryScope + boundaryWrites + boundaryGit + boundaryDeps + boundarySvc + boundaryRun + boundaryStop,
	// observe: does not install, run suites or write.
	"observe": boundaryScope + boundaryGit + boundaryStop,
	// verify: runs commands, does not write the work under check.
	"verify": boundaryScope + boundaryGit + boundaryDeps + boundarySvc + boundaryRun + boundaryStop,
}

// boundaryOverrides lists the roles whose block is not the one of their
// access profile, each with the profile whose block it carries and why.
var boundaryOverrides = map[string]struct {
	block  string
	reason string
}{
	"hive-build-owner": {
		block:  boundaryScope + boundaryOwnerWrites + boundaryGit + boundaryDeps + boundarySvc + boundaryRun + boundaryStop,
		reason: "only this explicitly assigned E2E role may commit locally; ordinary implementers retain the no-commit boundary",
	},
	"hive-ticket-owner": {
		block:  boundaryScope + boundaryTicketOwnerWrites + boundaryGit + boundaryDeps + boundarySvc + boundaryRun + boundaryStop,
		reason: "only the swarm mode's ticket owner writes its plan and commits locally in its assigned worktree; ordinary implementers retain the no-commit boundary",
	},
	"hive-write-ledger": {
		block:  boundaryScope + boundaryWrites + boundaryGit + boundaryDeps + boundarySvc + boundaryRun + boundaryStop,
		reason: "its ledger is its one output file and its reply is already the ledger's path and counts, so it writes no second report file",
	},
	"hive-review-ux": {
		block:  boundaryByProfile["verify"],
		reason: "observes the source but drives a browser and a dev server, so it runs commands like a verifier",
	},
	"hive-verify-task": {
		// Its step 3 sets foreground runs, so the run sentence is absent.
		block:  boundaryScope + boundaryGit + boundaryDeps + boundarySvc + boundaryStop,
		reason: "its step 3 already sets foreground runs, so it carries no long-command sentence",
	},
}

// returnTail returns what follows a role's permission block, or "" when the
// role lacks it.
func returnTail(name, profile, text string) string {
	want, ok := boundaryByProfile[profile]
	if override, found := boundaryOverrides[name]; found {
		want, ok = override.block, true
	}
	i := strings.LastIndex(text, want)
	if !ok || i < 0 {
		return ""
	}
	return strings.TrimSpace(text[i+len(want):])
}

// returnTailProblems reports each role whose return sentence differs from the
// one most roles opening it the same way carry. The test does not pin that
// sentence, so a reworded return passes when every role takes it; a role that
// alone adds a sentence after it, such as a grant to commit, is reported.
func returnTailProblems(tails map[string]string) []string {
	byOpener := map[string]map[string][]string{}
	for role, tail := range tails {
		opener := tail
		if len(opener) > 30 {
			opener = opener[:30]
		}
		if byOpener[opener] == nil {
			byOpener[opener] = map[string][]string{}
		}
		byOpener[opener][tail] = append(byOpener[opener][tail], role)
	}
	var problems []string
	for _, variants := range byOpener {
		if len(variants) < 2 {
			continue
		}
		common, most := "", 0
		for tail, roles := range variants {
			if len(roles) > most || (len(roles) == most && tail < common) {
				common, most = tail, len(roles)
			}
		}
		for tail, roles := range variants {
			if tail == common {
				continue
			}
			sort.Strings(roles)
			for _, role := range roles {
				problems = append(problems, fmt.Sprintf("%s: its return sentence differs from the one %d other roles carry; change all of them together or none:\n%s", role, most, tail))
			}
		}
	}
	sort.Strings(problems)
	return problems
}

// boundaryProblem returns why a role's text lacks the permission block its
// access profile and name require, or "" when it carries it.
func boundaryProblem(name, profile, text string) string {
	want, known := boundaryByProfile[profile]
	if !known {
		return "access profile " + profile + " has no expected boundary block; add it to boundaryByProfile"
	}
	if override, ok := boundaryOverrides[name]; ok {
		if (name == "hive-build-owner" || name == "hive-ticket-owner") && profile != "implement" {
			return "local owner must use existing implement access profile, got " + profile
		}
		want = override.block
	}
	if !strings.Contains(text, want) {
		return "the role must carry this permission block, contiguous:\n" + want
	}
	tail := strings.TrimSpace(text[strings.LastIndex(text, want)+len(want):])
	if !strings.HasPrefix(tail, "Return ") && !strings.HasPrefix(tail, "Write your full report") {
		return "only the return sentence may follow the permission block, starting with \"Return \" or \"Write your full report\""
	}
	if strings.Contains(tail, "\n\n") {
		return "the return sentence must end the role, in the permission block's paragraph"
	}
	if !returnAnchorExempt[name] {
		if !strings.Contains(text, boundarySecretFirst) {
			return "the role's return sentence must report " + boundarySecretFirst
		}
		if profile == "implement" && !strings.Contains(text, boundaryReportFileMode) {
			return "the role's report file must be " + boundaryReportFileMode
		}
	}
	return ""
}

func TestAgentBoundaryBlock(t *testing.T) {
	paths, err := filepath.Glob("../../content/agents/*/*.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no roles found under content/agents")
	}
	seenOverride := map[string]bool{}
	tails := map[string]string{}
	for _, path := range paths {
		rel := filepath.ToSlash(path[len("../../"):])
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		name, ok, err := frontmatterScalar(text, "name")
		if err != nil || !ok {
			t.Errorf("%s: frontmatter has no readable `name`", rel)
			continue
		}
		profile, ok, err := frontmatterScalar(text, "access_profile")
		if err != nil || !ok {
			t.Errorf("%s: frontmatter has no readable `access_profile`", rel)
			continue
		}
		seenOverride[name] = true
		if problem := boundaryProblem(name, profile, text); problem != "" {
			t.Errorf("%s (access profile %q): %s", rel, profile, problem)
			continue
		}
		tails[name] = returnTail(name, profile, text)
	}
	for _, problem := range returnTailProblems(tails) {
		t.Error(problem)
	}
	for name := range boundaryOverrides {
		if !seenOverride[name] {
			t.Errorf("boundaryOverrides names %q, but no role has that name", name)
		}
	}
}

func TestTaskVerifierInputs(t *testing.T) {
	data, err := os.ReadFile("../../content/agents/quality/hive-verify-task.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if profile, ok, err := frontmatterScalar(text, "access_profile"); err != nil || !ok || profile != "verify" {
		t.Errorf("hive-verify-task must retain verify access, got %q (error %v)", profile, err)
	}
	if !strings.Contains(text, "Do not modify source, tests or the plan file") {
		t.Error("hive-verify-task must forbid edits for both inputs")
	}
	const briefPath = "hive-core/delegation/reviewer-brief.md"
	if !strings.Contains(text, "skill:"+briefPath+"#task-verification") {
		t.Error("hive-verify-task must use the same inputs as the parent briefing it")
	}
	inputs, err := os.ReadFile("../../content/skills/" + briefPath)
	if err != nil {
		t.Fatal(err)
	}
	_, handoff, ok := strings.Cut(string(inputs), "## Task verification")
	if !ok {
		t.Fatal("the parent needs the task verification inputs in its own brief")
	}
	withPlan, withoutPlan, ok := strings.Cut(handoff, "Without a plan file")
	if !ok {
		t.Fatal("hive-verify-task lacks an input for tasks without a plan file")
	}
	if !strings.Contains(withPlan, "plan file's path") || !strings.Contains(withPlan, "task ID") || !strings.Contains(withPlan, "diff base") {
		t.Error("hive-verify-task must still accept the plan path, task ID and diff base")
	}
	brief, _, _ := strings.Cut(withoutPlan, "\n")
	if !strings.Contains(brief, "criteria") || !strings.Contains(brief, "candidate") || !strings.Contains(brief, "permitted checks") {
		t.Error("without a plan file, the brief must identify the criteria, candidate and permitted checks")
	}

	_, verdicts, _ := strings.Cut(text, "- `not met`:")
	omission, unavailable, _ := strings.Cut(verdicts, "- `cannot verify`:")
	if !strings.Contains(omission, "plan or brief") || !strings.Contains(omission, "omit") || !strings.Contains(omission, "no stage") {
		t.Error("an omitted check with no later stage must be not met for both the plan and the brief")
	}
	limits, _, _ := strings.Cut(unavailable, "\n")
	if !strings.Contains(limits, "deployment walk") || strings.Contains(limits, "`Observed in:` names a deployed environment") {
		t.Error("an operational receipt can prove a result in QA, only a deployment walk must wait for Deploy")
	}
	if !strings.Contains(limits, "missing evidence") {
		t.Error("missing evidence for a specified check must remain cannot verify")
	}
}

func TestRiskyDirectActionVerification(t *testing.T) {
	data, err := os.ReadFile("../../content/skills/hive-mode/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	before, action, _ := strings.Cut(string(data), "changes no repository file")
	_, entry, _ := strings.Cut(before, "**Complete request.**")
	if !strings.Contains(entry, "deliverable") || !strings.Contains(entry, "promotion") {
		t.Error("a deliverable or promotion must keep its dedicated entry before routing no-file operations")
	}
	rule, _, _ := strings.Cut(action, "\n")
	if !strings.Contains(rule, "session") || !strings.Contains(rule, "route") || !strings.Contains(rule, "flow-plan") {
		t.Error("an action spanning sessions or requiring a route cannot bypass progress tracking through the no-file shortcut")
	}
	if !strings.Contains(rule, "risky") || !strings.Contains(rule, "../flow-build/SKILL.md") || !strings.Contains(rule, "step 3") {
		t.Error("a risky direct action without a repository edit must use Build's task verification step")
	}
	if !strings.Contains(rule, "build/verification-floor.md") {
		t.Error("direct operations must reach the operational checks before the action")
	}
	floor, err := os.ReadFile("../../content/skills/hive-core/build/verification-floor.md")
	if err != nil {
		t.Fatal(err)
	}
	_, operations, _ := strings.Cut(string(floor), "| [Operational]")
	row, _, _ := strings.Cut(operations, "\n")
	if !strings.Contains(row, "git/delivery-ask.md") || !strings.Contains(row, "security review") {
		t.Error("the operation must reach the security review question even when it skips Git delivery")
	}
}

func TestAgentBoundaryBlockCatchesMissingPermissions(t *testing.T) {
	withReturn := "Write your full report to a new file readable only by your user. Return one final reply: a secret exposure first, then your verdict.\n"
	full := boundaryByProfile["implement"] + withReturn
	if problem := boundaryProblem("some-role", "implement", full); problem != "" {
		t.Fatalf("a role with its whole block was reported: %s", problem)
	}
	noGit := strings.Replace(full, boundaryGit, "", 1)
	noWriteBan := strings.Replace(full, boundaryWrites, "", 1)
	noScope := strings.Replace(full, boundaryScope, "", 1)
	noFileMode := strings.Replace(full, boundaryReportFileMode, "readable by anyone", 1)
	noSecretFirst := strings.Replace(full, boundarySecretFirst, "a summary first", 1)
	for label, text := range map[string]string{"git prohibition": noGit, "write ban": noWriteBan, "scope": noScope, "report file mode": noFileMode, "secret exposure first": noSecretFirst} {
		if boundaryProblem("some-role", "implement", text) == "" {
			t.Errorf("a role missing its %s was not reported", label)
		}
	}
	inserted := boundaryByProfile["implement"] + "You may commit your work. " + withReturn
	extraParagraph := full + "\nYou may push your branch.\n"
	for label, text := range map[string]string{"a sentence between the block and its return": inserted, "a paragraph after the return": extraParagraph} {
		if boundaryProblem("some-role", "implement", text) == "" {
			t.Errorf("a role with %s was not reported", label)
		}
	}
	same := strings.TrimSpace(withReturn)
	tails := map[string]string{"r1": same, "r2": same, "r3": same + " You may commit your work."}
	if got := strings.Join(returnTailProblems(tails), "\n"); !strings.HasPrefix(got, "r3: its return sentence differs") || strings.Contains(got, "r1") {
		t.Errorf("a role that alone extends its return sentence is not the one reported: %q", got)
	}
	tails["r3"] = same
	if got := returnTailProblems(tails); len(got) != 0 {
		t.Errorf("roles that share their return sentence were reported: %q", got)
	}
	ownerFull := boundaryOverrides["hive-build-owner"].block + withReturn
	if problem := boundaryProblem("hive-build-owner", "implement", ownerFull); problem != "" {
		t.Errorf("a build owner with its whole block was reported: %s", problem)
	}
	if boundaryProblem("hive-build-owner", "implement", boundaryByProfile["implement"]+withReturn) == "" {
		t.Error("a build owner carrying the ordinary write ban was not reported")
	}
}
