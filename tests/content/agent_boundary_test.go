package content

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"tricell-hive/integrations/mdlinks"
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

func TestAcceptanceWalkAssignment(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("../../content", path))
		if err != nil {
			t.Fatal(err)
		}
		return mdlinks.OutsideFences(string(data))
	}
	lines, _ := sectionText(read("skills/flow-plan/SKILL.md"), "## Verification lines")
	if !strings.Contains(lines, "one owner per observation") || !strings.Contains(lines, "flow-verify/SKILL.md#acceptance-walk") {
		t.Error("assign each observation once, including walks shared by several tasks")
	}
	planReview := read("agents/review/hive-review-plan.md")
	if !strings.Contains(planReview, "duplicate assignments") || !strings.Contains(planReview, "skill:flow-plan/SKILL.md#verification-lines") {
		t.Error("review the assignment across tasks, even when each command is valid")
	}
	build := read("skills/flow-build/SKILL.md")
	implementation, _ := sectionText(build, "## Implementation")
	if !strings.Contains(implementation, "leave the [acceptance walk]") || !strings.Contains(implementation, "flow-verify/SKILL.md#acceptance-walk") {
		t.Error("direct Build and retained plans must reserve the final walk for Verify")
	}
	first := read("skills/flow-build/references/first-view.md")
	if !strings.Contains(first, "one representative state") || !strings.Contains(first, "same walk") ||
		!strings.Contains(first, "Verify follows immediately") || !strings.Contains(first, "in Build") {
		t.Error("limit an early comparison to a representative render and fold a last-task render into Verify")
	}
	frontend := read("agents/development/hive-build-frontend.md")
	if !strings.Contains(frontend, "representative render") || strings.Contains(frontend, "at each viewport and theme") {
		t.Error("a frontend task must check a real render without requiring the full review matrix")
	}
	guide := read("skills/flow-verify/SKILL.md")
	walk, _ := sectionText(guide, "## Acceptance walk")
	reviews, _ := sectionText(guide, "## Reviews and validation")
	owner := regexp.MustCompile("When observable behavior changes, even without a screen change[^.\\n]*, assign the whole real-path walk to one independent `hive-verify-change` child[.]")
	if !owner.MatchString(walk) {
		t.Error("assign one independent verifier on behavior changes, including those without a screen change")
	}
	if !strings.Contains(walk, "without replaying the journey") {
		t.Error("the coordinator must check evidence without another functional walk")
	}
	parallel := regexp.MustCompile(`Start [^\n.]*code review[^\n.]*security review[^\n]*alongside the walk`)
	if !parallel.MatchString(walk) {
		t.Error("start the independent code and applicable security reviews with the walk")
	}
	if !strings.Contains(reviews, "Only after the walk returns") || !strings.Contains(reviews, "launch one `hive-review-ux`") ||
		!strings.Contains(reviews, "ui-verification.md#review-brief") || strings.Contains(walk, "`hive-review-ux`") {
		t.Error("UX needs the returned candidate evidence before dispatch, even when Build has screenshots")
	}
	coverage := read("skills/hive-core/ui/ui-verification.md")
	brief, _ := sectionText(coverage, "## Review brief")
	if !strings.Contains(brief, "Build previews") || !strings.Contains(brief, "state access steps") || !strings.Contains(brief, "blocker") {
		t.Error("the handoff needs reachable states and actual walk evidence or explicit gaps")
	}
	if !strings.Contains(coverage, "first capture") || !strings.Contains(coverage, "stop that batch") || !strings.Contains(coverage, "only missing or invalid") {
		t.Error("a sign-in page in a capture batch must stop it before the remaining states run and preserve good evidence")
	}
	if !strings.Contains(coverage, "each affected capture to its original owner") || !strings.Contains(coverage, "UX-only") {
		t.Error("send UX-only recaptures back to UX without repeating the functional walk")
	}
	register, _ := sectionText(read("skills/hive-core/ui/walkthrough.md"), "## Record a revision")
	if !strings.Contains(register, "coordinator alone") || !strings.Contains(register, "one stable key") {
		t.Error("the walk and UX must return to the same register without competing to replace a variant")
	}
	if !strings.Contains(register, "invalidated but unattempted") || !strings.Contains(register, "record `--role failure` without `--source`") {
		t.Error("withdraw invalidated display copies even when a batch stops before reaching them")
	}
	table, _ := sectionText(read("skills/git-workflow/references/pr-captures.md"), "## The table")
	if !strings.Contains(table, "one comparison row per PR") || !strings.Contains(table, "pair --key KEY --revision BUILD") {
		t.Error("select one primary comparison on the reviewed build, even for multiple viewport checks")
	}
	ux := read("agents/review/hive-review-ux.md")
	if !strings.Contains(ux, "Do not rerun the acceptance journey or repeat its writes.") {
		t.Error("UX must use the walk's states without replaying its effects")
	}
	if !strings.Contains(ux, "new key only for an additional state or a defect") {
		t.Error("a UX measurement alone must not create a duplicate set of walk captures")
	}
	if !strings.Contains(ux, "recapture your affected keys, including details of resolved defects") {
		t.Error("a fixed defect must not leave its old detail visible as current evidence")
	}
	_, followUp, _ := strings.Cut(ux, "For a follow-up after a fix")
	if !strings.Contains(followUp, "repeat step 1's comparison for affected variants") {
		t.Error("a correction can change the approved layout even if it fixes the original finding")
	}
	route, _, ok := strings.Cut(ux, "\n1. ")
	visible := markdownLinkDestination.ReplaceAllString(route, "$1")
	if !ok || !strings.Contains(route, "#judging-frames)") || !strings.Contains(route, "#coverage)") || !strings.Contains(visible, "reference") {
		t.Error("distinguish an approved reference for a running screen from a design under review before selecting the frame-only checks")
	}
	text := read("agents/quality/hive-verify-change.md")
	if profile, ok, err := frontmatterScalar(text, "access_profile"); err != nil || !ok || profile != "verify" {
		t.Errorf("the functional verifier needs verify access, got %q (error %v)", profile, err)
	}
	description, ok, err := frontmatterScalar(text, "description")
	if err != nil || !ok || !strings.Contains(description, "behavior") || strings.Contains(description, "only when the user") {
		t.Errorf("the role must allow routine behavior checks without a separate request, got %q (error %v)", description, err)
	}
	if !strings.Contains(text, "negative case") || !strings.Contains(text, "Observed in:") {
		t.Error("the walk must cover negative cases and respect the required observation environment")
	}
	if !strings.Contains(text, "only assigned criteria") || !strings.Contains(reviews, "affected or unverified") ||
		!strings.Contains(read("skills/hive-core/delegation/reviewer-brief.md"), "same child") {
		t.Error("return affected scope to the independent owner without restarting unaffected journeys")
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

type operationGuidance struct {
	entry, floor, security, verification string
}

func operationSection(text, heading string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.EqualFold(line, heading) {
			body, _ := sectionText("\n"+text, line)
			return body
		}
	}
	return ""
}

func readOperationGuidance(t *testing.T) operationGuidance {
	t.Helper()
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("../../content/skills", path))
		if err != nil {
			t.Fatal(err)
		}
		return mdlinks.OutsideFences(string(data))
	}
	security := operationSection(read("hive-core/git/delivery-ask.md"), "## Security review")
	verification := operationSection(read("flow-build/SKILL.md"), "## Task verification")
	entry := operationSection(read("hive-mode/SKILL.md"), "## Complete requests")
	return operationGuidance{entry, read("hive-core/build/verification-floor.md"), security, verification}
}

// Match the command from its clause boundary. A verb inside a negation or
// a suggestion carries the same links but reverses or weakens the rule.
func (g operationGuidance) problem() string {
	words := func(text string) string { return strings.ToLower(strings.Join(strings.Fields(text), " ")) }
	entry := words(g.entry)
	scope := regexp.MustCompile(`(?:without a repository edit|changes no repository file)`).FindStringIndex(entry)
	if scope == nil {
		return "identify the route for operations without repository edits"
	}
	before, action := entry[:scope[0]], entry[scope[1]:]
	const start = `(?:^|[.] | - )`
	const stop = `(?:[.]|$)`
	route := regexp.MustCompile(start + `(?:route|handle|follow(?: the dedicated entry for a)?) \[([^]]+)\]\(#pick-the-playbook\) first` + stop).FindStringSubmatch(before)
	if route == nil || !strings.Contains(route[1], "deliverable") || !regexp.MustCompile(`\b(?:pr|pull request) reviews?\b`).MatchString(route[1]) || !strings.Contains(route[1], "promotion") {
		return "route deliverables, PR reviews and promotions before operations without repository edits"
	}
	plan := regexp.MustCompile(`^, (?:check|consult|apply) \[[^]]+\]\(\.\./hive-core/plan/proportionality\.md#when-to-plan\)[^.]*`).FindString(action)
	if !strings.Contains(plan, "session") || !strings.Contains(plan, "data") || !strings.Contains(plan, "route") {
		return "check planning requirements for operations spanning sessions, changing data or needing a route"
	}
	const checks = `(?:apply|check) effect (?:permissions|rules) and \[[^]]+\]\(\.\./hive-core/build/verification-floor\.md\)`
	const deadline = `before (?:acting(?: on the (?:request|operation))?|execution)`
	const timed = `(?:` + checks + ` ` + deadline + `|` + deadline + `, ` + checks + `)`
	const direct = `(?:for direct (?:operations|actions), )?` + timed
	const risky = `for risky (operations|actions), (run|perform) \[[^]]+\]\(\.\./flow-build/skill\.md#task-verification\) before reporting`
	continuation := regexp.MustCompile(`^(?:` + direct + `|` + risky + `)` + stop)
	parts := strings.Split(action, " - ")
	for i, item := range parts[1:] {
		if !continuation.MatchString(item) {
			action = strings.Join(parts[:i+1], " - ")
			break
		}
	}
	if !regexp.MustCompile(start + direct + stop).MatchString(action) {
		return "check permissions and apply the operational floor before acting"
	}
	if !regexp.MustCompile(start + risky + stop).MatchString(action) {
		return "require task verification before reporting a risky operation"
	}
	const operational = `(?im)^\| *\[(?:operations?|operational(?: tasks?| work| changes?)?)\]\(\.\./plan/proportionality\.md\) *\| *`
	if !regexp.MustCompile(operational + deadline + `, (ask about|offer) \[[^]]+\]\(\.\./git/delivery-ask\.md#security-review\)(?: (?:when|if) applicable)?[.]`).MatchString(g.floor) {
		return "ask the security review question in the operational row before acting"
	}
	if !regexp.MustCompile(`(?im)^\| *risky\b[^|\n]*\| *\[[^]]+\]\(\.\./\.\./flow-build/skill\.md#task-verification\)`).MatchString(g.floor) {
		return "link the risky row to independent task verification"
	}
	security := words(g.security)
	const boundary = `(?:at|for (?:each|every|a) work item (?:touching|affecting|that touches)) (?:a|the) \[[^]]+\]\(\.\./build/security-boundaries\.md\)`
	if !regexp.MustCompile(start+boundary+", recommend `hive-review-security`"+stop).MatchString(security) ||
		!regexp.MustCompile(start+`for (?:operations|an operation), (?:ask|offer review) `+deadline+`(?:, with effect permissions or separately)?`+stop).MatchString(security) ||
		!regexp.MustCompile(start+`if accepted for that operation, (?:have|let) the (?:child|reviewer) review the action, target and permissions `+deadline+stop).MatchString(security) {
		return "ask on a security boundary and complete an accepted operational review before execution"
	}
	verification := words(g.verification)
	const independent = "(?:brief|assign|use) one independent `hive-verify-task` child"
	if !regexp.MustCompile(start + `for (?:each|every|a) risky task(?: \([^)]*\))?, with or without a plan file, ` +
		independent + `(?: as \[[^]]+\]\(\.\./hive-core/delegation/reviewer-brief\.md\) sets)?` + stop).MatchString(verification) {
		return "verify risky tasks independently even without a plan file"
	}
	contradiction := regexp.MustCompile(`\b(?:` +
		`(?:skip|omit|bypass|defer|do not|without|optional(?:ly)?) (?:the |a |an )?(?:security review|review|verification|task verification|checks|ask|apply|check|brief|run)|` +
		`never (?:apply|check) effect (?:permissions|rules)|` +
		`effect (?:permissions|rules) (?:are optional|can wait)|` +
		`(?:implementer|author) (?:may|can) verify (?:their )?own work|` +
		`(?:security review|task verification) (?:is optional|can wait|after (?:acting|execution|reporting))` +
		`)\b`)
	for _, part := range []string{entry, words(g.floor), security, verification} {
		if conflict := contradiction.FindString(part); conflict != "" {
			return "conflicting instruction: " + conflict
		}
	}
	return ""
}

func TestRiskyDirectActionVerification(t *testing.T) {
	g := readOperationGuidance(t)
	if problem := g.problem(); problem != "" {
		t.Fatal(problem)
	}
}

// Exercise the contract with independent prose, so editing the shipped
// wording cannot disable a negative case by making a replacement a no-op.
func TestRiskyDirectActionAlternatives(t *testing.T) {
	const route = "7. Handle [deliverables, PR reviews and promotions](#pick-the-playbook) first. " +
		"If work changes no repository file, consult [Plan](../hive-core/plan/proportionality.md#when-to-plan) for session, data and route constraints. " +
		"Check effect rules and [the floor](../hive-core/build/verification-floor.md) before execution. " +
		"For risky actions, perform [an independent check](../flow-build/SKILL.md#task-verification) before reporting."
	const floor = "| [Operational task](../plan/proportionality.md) | Before execution, offer [a review](../git/delivery-ask.md#security-review) if applicable. |\n" +
		"| Risky | [Verify independently](../../flow-build/SKILL.md#task-verification) plus any accepted review of a [boundary](security-boundaries.md) |"
	const security = "At a [boundary](../build/security-boundaries.md), recommend `hive-review-security`. For an operation, ask before execution. If accepted for that operation, have the reviewer review the action, target and permissions before acting."
	const verify = "8. For every risky task, with or without a plan file, assign one independent `hive-verify-task` child."
	if body := operationSection("## Task Verification\n"+verify, "## Task verification"); body != verify {
		t.Errorf("heading case lost the section: %q", body)
	}
	for _, tc := range []struct{ name, route string }{
		{"equivalent", route},
		{"different order", strings.Replace(route, "deliverables, PR reviews and promotions", "promotions, PR reviews and deliverables", 1)},
		{"dedicated entry", strings.Replace(route, "Handle", "Follow the dedicated entry for a", 1)},
		{"full name", strings.Replace(route, "PR reviews", "pull request reviews", 1)},
		{"explicit target", strings.Replace(route, "before execution.", "before acting on the request.", 1)},
		{"timing first", strings.Replace(route, "Check effect rules and [the floor](../hive-core/build/verification-floor.md) before execution.", "Before acting, check effect rules and [the floor](../hive-core/build/verification-floor.md).", 1)},
		{"next bullet", strings.Replace(route, "Check effect rules", "\n- Check effect rules", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := operationGuidance{tc.route, floor, security, verify}
			if problem := g.problem(); problem != "" {
				t.Fatal(problem)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		change func(*operationGuidance)
	}{
		{"different route", func(g *operationGuidance) {
			g.entry = strings.Replace(route, "Check effect", "\n- Only for repository edits:\n  - Check effect", 1)
		}},
		{"unrelated clause", func(g *operationGuidance) {
			g.entry = strings.Replace(route, "Check effect", "\n- Draw a design. Check effect", 1)
		}},
		{"no deliverable", func(g *operationGuidance) { g.entry = strings.Replace(route, "deliverables, ", "", 1) }},
		{"no PR review", func(g *operationGuidance) { g.entry = strings.Replace(route, "PR reviews ", "", 1) }},
		{"no promotion", func(g *operationGuidance) { g.entry = strings.Replace(route, " and promotions", "", 1) }},
		{"conditional checks", func(g *operationGuidance) {
			g.entry = strings.Replace(route, "before execution", "before execution unless a prior plan approved it", 1)
		}},
		{"conditional verification", func(g *operationGuidance) {
			g.entry = strings.Replace(route, "before reporting", "before reporting only for remote work", 1)
		}},
		{"inverted boundary", func(g *operationGuidance) {
			g.security = strings.Replace(security, "At a", "For work not touching a", 1)
		}},
		{"prior session", func(g *operationGuidance) {
			g.security = strings.Replace(security, "ask before execution", "ask before execution only if the previous session recorded no approval", 1)
		}},
		{"old approval", func(g *operationGuidance) {
			g.security = strings.Replace(security, "before acting", "before acting unless an earlier plan recorded approval", 1)
		}},
		{"optional verifier", func(g *operationGuidance) {
			g.verification = strings.Replace(verify, "child.", "child if available.", 1)
		}},
		{"wrong risk link", func(g *operationGuidance) { g.floor = strings.Replace(floor, "#task-verification", "#handoff", 1) }},
		{"late condition", func(g *operationGuidance) {
			g.floor = strings.Replace(floor, "if applicable", "only after publication", 1)
		}},
		{"waiver", func(g *operationGuidance) { g.entry += " For local operations, effect permissions are optional." }},
		{"self verification", func(g *operationGuidance) {
			g.entry += " For local operations, the implementer may verify their own work instead."
		}},
		{"ignored routing", func(g *operationGuidance) { g.entry = strings.Replace(route, "Handle", "Ignore", 1) }},
		{"negated planning", func(g *operationGuidance) { g.entry = strings.Replace(route, "consult", "never consult", 1) }},
		{"negated permissions", func(g *operationGuidance) {
			g.entry = strings.Replace(route, "Check effect", "For direct operations, never apply effect", 1)
		}},
		{"optional permissions", func(g *operationGuidance) {
			g.entry = strings.Replace(route, "Check effect", "You may check effect", 1)
		}},
		{"no recommendation", func(g *operationGuidance) { g.security = strings.Replace(security, "recommend", "never recommend", 1) }},
		{"no verifier", func(g *operationGuidance) { g.verification = strings.Replace(verify, "assign", "never assign", 1) }},
		{"no planning", func(g *operationGuidance) { g.entry = strings.Replace(route, "consult", "skip", 1) }},
		{"late checks", func(g *operationGuidance) { g.entry = strings.Replace(route, "before execution", "after execution", 1) }},
		{"wrong section", func(g *operationGuidance) { g.entry = strings.Replace(route, "#task-verification", "#handoff", 1) }},
		{"link alone", func(g *operationGuidance) { g.entry = strings.Replace(route, "perform", "see", 1) }},
		{"late verification", func(g *operationGuidance) { g.entry = strings.Replace(route, "before reporting", "after reporting", 1) }},
		{"wrong row", func(g *operationGuidance) { g.floor = strings.Replace(floor, "Operational task", "Mechanical", 1) }},
		{"late question", func(g *operationGuidance) { g.floor = strings.Replace(floor, "Before", "After", 1) }},
		{"no question", func(g *operationGuidance) { g.security = strings.Replace(security, "ask before execution", "act", 1) }},
		{"missing review", func(g *operationGuidance) { g.security = strings.Split(security, "If accepted")[0] }},
		{"late review", func(g *operationGuidance) { g.security = strings.Replace(security, "before acting", "after acting", 1) }},
		{"plan required", func(g *operationGuidance) {
			g.verification = strings.Replace(verify, "with or without", "only with", 1)
		}},
		{"conflicting permission", func(g *operationGuidance) { g.entry += " For local work, never apply effect permissions." }},
		{"contradiction", func(g *operationGuidance) { g.security += " For local work skip the security review." }},
		{"optional", func(g *operationGuidance) { g.verification += " Task verification is optional." }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := operationGuidance{route, floor, security, verify}
			tc.change(&g)
			if g.problem() == "" {
				t.Error("accepted a weakened instruction")
			}
		})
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
