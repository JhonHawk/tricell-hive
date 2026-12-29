package content

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"
)

type readingSize struct{ bytes, characters int }

// readingUnion counts each declared source once, not each request or reader.
func readingUnion(paths []string, read func(string) ([]byte, error)) (readingSize, error) {
	var size readingSize
	seen := map[string]bool{}
	for _, path := range paths {
		if seen[path] {
			continue
		}
		data, err := read(path)
		if err != nil {
			return readingSize{}, fmt.Errorf("required source %s: %w", path, err)
		}
		seen[path] = true
		size.bytes += len(data)
		size.characters += utf8.RuneCount(data)
	}
	return size, nil
}

func TestGuidanceReadingFootprintUnion(t *testing.T) {
	reads := map[string]int{}
	got, err := readingUnion([]string{"one", "two", "one"}, func(path string) ([]byte, error) {
		reads[path]++
		return []byte("é"), nil
	})
	if err != nil || got != (readingSize{4, 2}) || reads["one"] != 1 || reads["two"] != 1 {
		t.Fatalf("unique union: got %+v, reads %v, error %v", got, reads, err)
	}
	if _, err := readingUnion([]string{"missing"}, func(string) ([]byte, error) {
		return nil, os.ErrNotExist
	}); err == nil {
		t.Fatal("missing required source must fail measurement")
	}
}

func TestPacketReadsRespectFirstUse(t *testing.T) {
	const build = "content/skills/flow-build/SKILL.md"
	member := "content/skills/" + readStageManifest(t, "flow-build")["stage"][0]
	for _, tc := range []struct {
		name    string
		route   []string
		ordered []string
	}{
		{"needed before Build", []string{member, build}, []string{member, build, "content/skills/flow-build/stage.md"}},
		{"available at Build", []string{build, member}, []string{build, "content/skills/flow-build/stage.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := routePacketReads(t, repoRoot(t), tc.route, []string{"flow-build"})
			if !slices.Equal(got.reads, tc.ordered) {
				t.Errorf("reads %v, want %v", got.reads, tc.ordered)
			}
		})
	}
}

// baselinePath maps a current path to the path it had at a baseline commit:
// hive-mode was flow-research there, so its entry compares with the old one.
func baselinePath(path string) string {
	return strings.Replace(path, "content/skills/hive-mode/", "content/skills/flow-research/", 1)
}

// Compare the same pre-existing sources on both sides; new sources are separate.
func TestRequiredProcedureReadingFootprint(t *testing.T) {
	const base = "2bb96478"
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	skills := "content/skills/"
	cycle := []string{
		"content/guidance/global.md", skills + "unslop/SKILL.md",
		skills + "hive-core/plan/proportionality.md",

		skills + "hive-mode/SKILL.md", skills + "hive-core/messages/questions.md",
		skills + "hive-core/messages/report-endings.md", skills + "hive-core/delegation/delegation.md",

		skills + "flow-plan/SKILL.md", skills + "hive-core/plan/project-settings.md",
		skills + "hive-core/plan/reuse-before-writing.md", skills + "hive-core/build/tests.md",
		skills + "hive-core/build/checks.md", skills + "hive-core/plan/plan-record.md",
		skills + "project-layout/references/layout.md", skills + "hive-core/delegation/child-brief.md",
		skills + "hive-core/delegation/reviewer-brief.md", "content/agents/review/hive-review-plan.md",
		skills + "hive-core/close/close-report.md",
		skills + "hive-core/git/delivery-ask.md", skills + "flow-plan/references/plan-handoff.md",

		skills + "flow-build/SKILL.md", skills + "hive-core/plan/checkpoint.md",
		"content/agents/development/hive-build-code.md", "content/agents/quality/hive-verify-task.md",

		skills + "flow-verify/SKILL.md", skills + "hive-core/review/suppression-review.md",
		"content/agents/review/hive-review-code.md", skills + "hive-core/review/review-findings.md",
		skills + "hive-core/review/review-evidence.md",

		skills + "flow-close/SKILL.md", skills + "hive-core/close/close-modes.md",
		skills + "hive-core/tracker/ticket-state.md", skills + "hive-core/business/business-rules.md",
		skills + "hive-core/business/business-record.md", skills + "hive-core/business/business-ticket.md",
		skills + "flow-close/references/support-material.md", skills + "hive-core/close/close-hygiene.md",
		skills + "hive-core/close/close-cleanup.md",
	}
	// baselineCycle is the plan-build-required list as 2bb96478 declared it: the
	// sources the same scenario read before the rules moved into leaves.
	baselineCycle := []string{
		"content/guidance/global.md",
		skills + "flow-research/SKILL.md", skills + "flow-plan/SKILL.md",
		skills + "flow-build/SKILL.md", skills + "flow-verify/SKILL.md", skills + "flow-close/SKILL.md",
		skills + "flow-build/references/delegation.md",
		skills + "flow-plan/references/plan-handoff.md", skills + "flow-plan/references/business-rules.md",
		skills + "project-layout/references/layout.md", skills + "flow-close/references/support-material.md",
		skills + "flow-verify/references/project-verification.md", skills + "flow-verify/references/suppression-review.md",
		"content/agents/review/hive-review-plan.md", "content/agents/development/hive-build-backend.md",
		"content/agents/quality/hive-verify-task.md", "content/agents/review/hive-review-code.md",
	}
	// A source is new when its baseline path does not exist at the base commit.
	added := func(path string) bool {
		return exec.Command("git", "-C", root, "cat-file", "-e", base+":"+baselinePath(path)).Run() != nil
	}
	for _, scenario := range []struct {
		name, predicate string
		paths           []string
	}{
		{"plan-build-required", "retained backend plan, delegated implementation and independent reviews; project verification contract maintained; hold and pause; no UI, external system, data migration, defect correction or unattended authority", cycle},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Logf("predicate: %s", scenario.predicate)
			before, comparable, fresh, prose, references, code := 0, 0, 0, 0, 0, 0
			_, err := readingUnion(scenario.paths, func(path string) ([]byte, error) {
				data, err := os.ReadFile(filepath.Join(root, path))
				if err != nil {
					return nil, err
				}
				kind := "prose"
				if isReferencePath(root, path) {
					kind = "reference"
					references += len(data)
				} else if strings.HasSuffix(path, ".py") {
					kind = "code"
					code += len(data)
				} else {
					prose += len(data)
				}
				if added(path) {
					fresh += len(data)
					t.Logf("new %s %s: %d B", kind, path, len(data))
				} else {
					old, err := exec.Command("git", "-C", root, "show", base+":"+baselinePath(path)).Output()
					if err != nil {
						return nil, fmt.Errorf("baseline %s: %w", path, err)
					}
					before += len(old)
					comparable += len(data)
					t.Logf("same-path %s %s: %d -> %d B", kind, path, len(old), len(data))
				}
				return data, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("same-path baseline %s: %d B -> %d B (%+d); new sources %d B; total %d B; prose %d B; references %d B; executable code %d B", base, before, comparable, comparable-before, fresh, comparable+fresh, prose, references, code)
			if scenario.name == "plan-build-required" {
				declared, err := readingUnion(baselineCycle, func(path string) ([]byte, error) {
					return exec.Command("git", "-C", root, "show", base+":"+path).Output()
				})
				if err != nil {
					t.Fatal(err)
				}
				// Local delivery stops before staging. Both lists exclude publication,
				// so subtracting Git leaves here would credit the saving twice.
				like := comparable + fresh
				t.Logf("plan/build union at %s: %d B; hold: %d B (%+d B, %+.2f%%)", base, declared.bytes, like, like-declared.bytes, 100*float64(like-declared.bytes)/float64(declared.bytes))
				// The ceiling is the union without git-commit and merge-gate on
				// development at 15ee6597 (199044 B) plus 4000 B of headroom, about 2 %,
				// so that growth below it needs no question; the user set it on
				// 2026-12-04 (D1 A), raised it to 203250 B on 2026-12-07 for the
				// delegated tracker writes rule, to 203600 B on 2026-12-08 (D9 A)
				// for the pointers to the waits rule, and to 205300 B on 2026-12-08
				// (D16 A) for hive-build-code, which merges three builder roles, and
				// to 205400 B on 2026-12-08 (D18 A) for that merge's review fixes.
				// The prune round of 2026-12-09 (D6) lowered it to 193400 B, which
				// the user kept as its maximum the same day (D8 A). The free question
				// channel of 2026-12-20 (D6 A) took the union to 192705 B and the
				// ceiling to 193100 B. The route to the end point of 2026-12-25 (D4 A)
				// moved the stop list to a leaf this route does not read, and the ceiling
				// went to 192888 B.
				const planBuildReadingCeiling = 187400
				t.Logf("plan/build reading ceiling %d B: %d B of headroom left", planBuildReadingCeiling, planBuildReadingCeiling-like)
				if problem := readingCeilingProblem(like, planBuildReadingCeiling); problem != "" {
					t.Error(problem)
				}
			}
		})
	}
	t.Run("plan-build-packets", func(t *testing.T) {
		t.Log("predicate: the plan-build-required route, unchanged scope, one plan finding, no earlier ticket or rule decision, code reviews at Verify entry, local delivery then requested close")
		packetReads := routePacketReads(t, root, cycle, planBuildRouteFlows)
		publication := routePacketReads(t, root, []string{skills + "git-workflow/SKILL.md"}, []string{"git-workflow"})
		for _, action := range []string{"git-commit", "foreign-commits", "merge-gate", "pr-reviews"} {
			file := skills + "hive-core/git/" + action + ".md"
			if packetReads.sources[file] {
				t.Errorf("hold loads %s before publication", action)
			}
			if !publication.sources[file] {
				t.Errorf("ready misses %s", action)
			}
		}
		if len(packetReads.reads) > planBuildPacketReadLimit {
			t.Errorf("plan/build with packets declares %d file reads, over %d: %v", len(packetReads.reads), planBuildPacketReadLimit, packetReads.reads)
		}
		t.Logf("file reads: %d (without packets: %d)", len(packetReads.reads), len(cycle))
		t.Logf("bytes without repetitions: %d B", packetReads.unique)
		t.Logf("leaves the packets bring that the route did not read: %d B %v", packetReads.newBytes, packetReads.newLeaves)
		t.Logf("bytes with repetitions (each packet counts its members again): %d B", packetReads.repeated)
	})
	t.Run("direct-build-entry", func(t *testing.T) {
		t.Log("predicate: specified local backend feature through Build entry and its first delivery round, before editing, without a ticket, plan, external effect, security boundary, UI or additional playbook file")
		before := []string{
			"content/guidance/global.md", skills + "unslop/SKILL.md",
			skills + "hive-core/plan/proportionality.md", skills + "hive-core/delegation/delegation.md",
			skills + "flow-build/SKILL.md",
		}
		entry := []string{
			skills + "hive-core/plan/project-settings.md", skills + "hive-core/git/delivery-ask.md",
			skills + "hive-core/messages/questions.md", skills + "hive-core/messages/questions/gate.md",
			skills + "hive-core/messages/reasons-and-blockers.md", skills + "hive-core/build/background-wait.md",
		}
		packets := routePacketReads(t, root, append(before, entry...), []string{"flow-build"})
		if len(packets.reads) > directBuildPacketReadLimit {
			t.Errorf("direct Build entry: %d reads, want at most %d", len(packets.reads), directBuildPacketReadLimit)
		}
		t.Logf("%d reads, %d unique bytes: %v, extra packet members: %v", len(packets.reads), packets.unique, packets.reads, packets.newLeaves)
	})
	t.Log("Explicit source unions, not transitive loading or observed tokens. Excludes native metadata/rendering, repeated reads, project inputs, history and host policies. The one aggregate limit is the plan/build ceiling; each entrypoint keeps its 16000-byte check and each other whole-read file its 24000-byte check.")
}

// readingCeilingSlack bounds the ceiling's headroom: room a reduction frees
// beyond it would fill again without the user's decision (D5 A, 2026-12-09).
const readingCeilingSlack = 500

func readingCeilingProblem(size, ceiling int) string {
	if size >= ceiling {
		return fmt.Sprintf("plan-build-required union without the moments the baseline did not read is %d B, not below the %d B ceiling the user set; remove text from the same union first and, when a raise is still needed, ask the user for a new ceiling with the list of what was removed or weighed (AGENTS.md «Measurement») instead of raising it for this change", size, ceiling)
	}
	if ceiling-size > readingCeilingSlack {
		return fmt.Sprintf("plan-build-required union without the moments the baseline did not read is %d B, more than %d B below the %d B ceiling: lower planBuildReadingCeiling to at most %d in this change, so the room it frees is not filled again without the user's decision", size, readingCeilingSlack, ceiling, size+readingCeilingSlack)
	}
	return ""
}

func TestReadingCeilingProblem(t *testing.T) {
	const ceiling = 10000
	for size, want := range map[int]string{
		ceiling:                           "ask the user for a new ceiling",
		ceiling - 1:                       "",
		ceiling - readingCeilingSlack:     "",
		ceiling - readingCeilingSlack - 1: "lower planBuildReadingCeiling to at most 9999",
	} {
		got := readingCeilingProblem(size, ceiling)
		if want == "" && got != "" || want != "" && !strings.Contains(got, want) {
			t.Errorf("readingCeilingProblem(%d, %d) = %q, want it to contain %q", size, ceiling, got, want)
		}
	}
}

// planBuildPacketReadLimit is the most file reads the plan/build route may
// declare once its flows read stage packets (D6 A).
const planBuildPacketReadLimit = 26
const directBuildPacketReadLimit = 12

var planBuildRouteFlows = []string{"hive-mode", "flow-plan", "flow-build", "flow-verify", "flow-close"}

type packetRoute struct {
	reads            []string
	sources          map[string]bool
	unique, repeated int
	newBytes         int
	newLeaves        []string
}

// Count each source when first needed and each packet in full at its trigger.
// Both Verify packets apply at entry in this scenario. Sizes here exclude
// link rewriting. Only the route's declared sources enter the historical union.
func routePacketReads(t *testing.T, root string, route, flows []string) packetRoute {
	t.Helper()
	const skills = "content/skills/"
	size := func(path string) int {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		return len(data)
	}
	atEntry := make(map[string]string, len(flows))
	for _, flow := range flows {
		atEntry[skills+flow+"/SKILL.md"] = flow
	}
	result := packetRoute{sources: map[string]bool{}}
	inRoute := map[string]bool{}
	for _, path := range route {
		if !result.sources[path] && !inRoute[path] {
			result.reads = append(result.reads, path)
			result.repeated += size(path)
		}
		inRoute[path] = true
		flow, ok := atEntry[path]
		if !ok {
			continue
		}
		delete(atEntry, path)
		manifest := readStageManifest(t, flow)
		keys := make([]string, 0, len(manifest))
		for key := range manifest {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			members := manifest[key]
			packet := len("<!-- hive packet end: " + key + " ·  -->\n")
			for _, member := range members {
				result.sources[skills+member] = true
				packet += size(skills+member) + len("## "+strings.TrimSuffix(member, ".md")+"\n\n") + len(member)
			}
			result.reads = append(result.reads, skills+flow+"/"+key+".md")
			result.repeated += packet
		}
	}
	if len(atEntry) != 0 {
		t.Fatalf("route misses packet triggers: %v", atEntry)
	}
	for path := range result.sources {
		result.unique += size(path)
		if !inRoute[path] {
			result.newBytes += size(path)
			result.newLeaves = append(result.newLeaves, strings.TrimSuffix(filepath.Base(path), ".md"))
		}
	}
	for path := range inRoute {
		if !result.sources[path] {
			result.unique += size(path)
			result.sources[path] = true
		}
	}
	sort.Strings(result.newLeaves)
	return result
}

// isReferencePath classifies a source of the reading union as a reference: a
// file under a skill's references folder or in a hive-core domain folder.
func isReferencePath(root, path string) bool {
	if strings.Contains(path, "/references/") {
		return true
	}
	coreDir := "content/skills/" + coreSkillName + "/"
	if !strings.HasPrefix(path, coreDir) {
		return false
	}
	domains, err := readDomains(filepath.Join(root, "content", "skills", coreSkillName))
	if err != nil {
		return false
	}
	for _, domain := range domains {
		if strings.HasPrefix(path, coreDir+domain+"/") {
			return true
		}
	}
	return false
}

func TestIsReferencePathFollowsTheDomainList(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "content", "skills", coreSkillName, "assets", "domains.json"), `{"domains": ["build", "principles"]}`)
	for path, want := range map[string]bool{
		"content/skills/hive-core/build/tests.md":            true,
		"content/skills/hive-core/principles/index.md":       true,
		"content/skills/hive-core/scripts/x/run.py":          false,
		"content/skills/hive-core/other/x.md":                false,
		"content/skills/flow-plan/references/plan.md":        true,
		"content/skills/flow-plan/SKILL.md":                  false,
		"content/skills/hive-core/build/checks/run-check.md": true,
	} {
		if got := isReferencePath(root, path); got != want {
			t.Errorf("isReferencePath(%q) = %v, want %v", path, got, want)
		}
	}
}
