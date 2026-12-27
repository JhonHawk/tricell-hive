package content

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// readStageManifest returns the manifest of a flow, keyed by packet key, with
// each member as a path under content/skills.
func readStageManifest(t *testing.T, flow string) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "content", "skills", flow, "assets", "stage.json"))
	if err != nil {
		t.Fatal(err)
	}
	manifest := map[string][]string{}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("%s/assets/stage.json: %v", flow, err)
	}
	return manifest
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// packetHoldsLine matches the sentence of a flow's SKILL.md that names the
// leaves one stage packet holds, such as "read `stage.md` … it holds the
// leaves a, b, c".
var packetHoldsLine = regexp.MustCompile("read `(stage(?:-[a-z]+)?)\\.md`[^:]*: it holds (?:the leaves )?([a-z0-9-]+(?:, [a-z0-9-]+)*)(?:, so |\\.)")

// packetHoldsPhrase matches the words of a flow's SKILL.md that announce a
// stage packet and what it holds, however the list that follows is written.
var packetHoldsPhrase = regexp.MustCompile("read `stage(?:-[a-z]+)?\\.md`[^:]*: it holds")

// packetHoldsProblems checks every flow under skills that has a stage manifest
// (assets/stage.json) or a SKILL.md with the packet sentence. A flow with one
// and not the other is a problem, as is a SKILL.md whose list of leaves a
// packet holds differs from that packet's manifest, or that names no leaves
// for a packet the manifest lists.
func packetHoldsProblems(skills string) ([]string, error) {
	flows := map[string]bool{}
	manifests, err := filepath.Glob(filepath.Join(skills, "*", "assets", "stage.json"))
	if err != nil {
		return nil, err
	}
	for _, path := range manifests {
		flows[filepath.Base(filepath.Dir(filepath.Dir(path)))] = true
	}
	skillFiles, err := filepath.Glob(filepath.Join(skills, "*", "SKILL.md"))
	if err != nil {
		return nil, err
	}
	skillText := map[string]string{}
	for _, path := range skillFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		flow := filepath.Base(filepath.Dir(path))
		skillText[flow] = string(data)
		if packetHoldsPhrase.Match(data) {
			flows[flow] = true
		}
	}
	var names []string
	for flow := range flows {
		names = append(names, flow)
	}
	sort.Strings(names)
	var problems []string
	for _, flow := range names {
		data, err := os.ReadFile(filepath.Join(skills, flow, "assets", "stage.json"))
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s/SKILL.md says a stage packet holds leaves, but the flow has no assets/stage.json: add the manifest or drop the sentence", flow))
			continue
		}
		if !packetHoldsPhrase.MatchString(skillText[flow]) {
			problems = append(problems, fmt.Sprintf("%s has assets/stage.json but its SKILL.md has no sentence that says what the packet holds", flow))
		}
		manifest := map[string][]string{}
		if err := json.Unmarshal(data, &manifest); err != nil {
			problems = append(problems, fmt.Sprintf("%s/assets/stage.json: %v", flow, err))
			continue
		}
		if len(manifest) == 0 {
			problems = append(problems, fmt.Sprintf("%s: empty stage manifest", flow))
		}
		seen := map[string]bool{}
		for _, m := range packetHoldsLine.FindAllStringSubmatch(skillText[flow], -1) {
			key := m[1]
			seen[key] = true
			var want []string
			for _, member := range manifest[key] {
				want = append(want, strings.TrimSuffix(filepath.Base(member), ".md"))
			}
			if got := strings.Split(m[2], ", "); strings.Join(got, ",") != strings.Join(want, ",") {
				problems = append(problems, fmt.Sprintf("%s/SKILL.md says %s.md holds %v, but assets/stage.json lists %v: name exactly the packet's members, in its order", flow, key, got, want))
			}
		}
		for key := range manifest {
			if !seen[key] {
				problems = append(problems, fmt.Sprintf("%s/SKILL.md names no leaves for packet %s.md: add the sentence that says what it holds", flow, key))
			}
		}
	}
	return problems, nil
}

// TestPacketHoldsLinesMatchManifests fails when the leaves a SKILL.md says a
// packet holds differ from that packet's stage.json: a step relies on that
// list to skip reading a leaf, so a leaf named there but left out of the
// packet is never read. The flows are those with a manifest or with the
// sentence, so a flow that gains either is checked without a list to update.
func TestPacketHoldsLinesMatchManifests(t *testing.T) {
	skills := filepath.Join(repoRoot(t), "content", "skills")
	problems, err := packetHoldsProblems(skills)
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
	manifests, _ := filepath.Glob(filepath.Join(skills, "*", "assets", "stage.json"))
	if len(manifests) < 8 {
		t.Errorf("found %d stage manifests, want at least 8: the scan no longer reaches the flows", len(manifests))
	}
}

func TestPacketHoldsLinesCatchDrift(t *testing.T) {
	skills := t.TempDir()
	flow := func(name, skill, manifest string) {
		if skill != "" {
			writeFile(t, filepath.Join(skills, name, "SKILL.md"), skill)
		}
		if manifest != "" {
			writeFile(t, filepath.Join(skills, name, "assets", "stage.json"), manifest)
		}
	}
	const sentence = "At entry read `stage.md` for the flow: it holds the leaves a, b, so the steps below skip them.\n"
	flow("ok", sentence, `{"stage": ["hive-core/x/a.md", "hive-core/x/b.md"]}`)
	if problems, err := packetHoldsProblems(skills); err != nil || len(problems) != 0 {
		t.Fatalf("a consistent flow: problems = %v, err = %v", problems, err)
	}
	flow("extra-member", sentence, `{"stage": ["hive-core/x/a.md", "hive-core/x/b.md", "hive-core/x/c.md"]}`)
	flow("missing-member", sentence, `{"stage": ["hive-core/x/a.md"]}`)
	flow("no-manifest", sentence, "")
	flow("no-sentence", "A flow with no packet sentence.\n", `{"stage": ["hive-core/x/a.md"]}`)
	flow("unlisted-packet", sentence, `{"stage": ["hive-core/x/a.md", "hive-core/x/b.md"], "stage-extra": ["hive-core/x/d.md"]}`)
	problems, err := packetHoldsProblems(skills)
	if err != nil {
		t.Fatal(err)
	}
	for flowName, want := range map[string]string{
		"extra-member":    "assets/stage.json lists [a b c]",
		"missing-member":  "assets/stage.json lists [a]",
		"no-manifest":     "has no assets/stage.json",
		"no-sentence":     "has no sentence that says what the packet holds",
		"unlisted-packet": "names no leaves for packet stage-extra.md",
	} {
		found := false
		for _, problem := range problems {
			found = found || (strings.HasPrefix(problem, flowName+"/") || strings.HasPrefix(problem, flowName+" ")) && strings.Contains(problem, want)
		}
		if !found {
			t.Errorf("%s: no problem containing %q in %v", flowName, want, problems)
		}
	}
	for _, problem := range problems {
		if strings.HasPrefix(problem, "ok/") || strings.HasPrefix(problem, "ok ") {
			t.Errorf("the consistent flow was reported: %s", problem)
		}
	}
}
