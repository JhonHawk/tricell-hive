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

// A packet name selects one key in the local manifest. Its members must
// remain reachable by the flow's own links if the packet is unavailable.
var packetMention = regexp.MustCompile("^`(stage(?:-[a-z]+)?)\\.md`$")

func packetPrefixes(text string) map[string]string {
	body := instructionLinks(text)
	prefixes := map[string]string{}
	for _, loc := range literalMarkup.FindAllStringIndex(body, -1) {
		if m := packetMention.FindStringSubmatch(body[loc[0]:loc[1]]); m != nil {
			if _, seen := prefixes[m[1]]; !seen {
				prefixes[m[1]] = body[:loc[0]]
			}
		}
	}
	return prefixes
}

func packetHoldsProblems(skills string) ([]string, error) {
	root := filepath.Dir(filepath.Dir(skills))
	flows, err := os.ReadDir(skills)
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, dir := range flows {
		if !dir.IsDir() {
			continue
		}
		flow := dir.Name()
		entry := filepath.Join(skills, flow, "SKILL.md")
		data, err := os.ReadFile(entry)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		named := packetPrefixes(string(data))
		raw, err := os.ReadFile(filepath.Join(skills, flow, "assets", "stage.json"))
		if os.IsNotExist(err) {
			if len(named) > 0 {
				problems = append(problems, fmt.Sprintf("%s/SKILL.md names a packet but has no assets/stage.json", flow))
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		var manifest map[string][]string
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return nil, fmt.Errorf("%s/assets/stage.json: %w", flow, err)
		}
		if len(manifest) == 0 {
			problems = append(problems, flow+": empty stage manifest")
		}
		linked := linkedDestinations(root, entry, string(data))
		for key, members := range manifest {
			prefix, found := named[key]
			if !found {
				problems = append(problems, fmt.Sprintf("%s/SKILL.md: name %s.md before use", flow, key))
			}
			if len(members) == 0 {
				problems = append(problems, fmt.Sprintf("%s: empty %s.md", flow, key))
			}
			prior := linkedDestinations(root, entry, prefix)
			for _, member := range members {
				target := filepath.Join(skills, member)
				if prior[target] {
					problems = append(problems, fmt.Sprintf("%s/SKILL.md: declare %s.md before its first use of %s", flow, key, member))
				}
				if !linked[target] {
					problems = append(problems, fmt.Sprintf("%s/SKILL.md: link %s at its action for use without %s.md", flow, member, key))
				}
			}
		}
		for key := range named {
			if _, ok := manifest[key]; !ok {
				problems = append(problems, fmt.Sprintf("%s/SKILL.md: %s.md is absent from assets/stage.json", flow, key))
			}
		}
	}
	sort.Strings(problems)
	return problems, nil
}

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
	const one = "`stage.md` before the change. [A](../hive-core/x/a.md).\n"
	const single = `{"stage":["hive-core/x/a.md"]}`
	const two = `{"stage":["hive-core/x/a.md","hive-core/x/b.md"]}`
	for _, tc := range []struct {
		name, entry, manifest, want string
	}{
		{"wording", one, single, ""},
		{"more than one", "Use `stage.md` here. [Second](skill:hive-core/x/b.md) then [first](../hive-core/x/a.md#title).", two, ""},
		{"late packet", "[A](../hive-core/x/a.md). Use `stage.md` after the action.", single, "before its first use"},
		{"extra member", one, two, "hive-core/x/b.md"},
		{"no manifest", one, "", "no assets/stage.json"},
		{"no mention", "[A](../hive-core/x/a.md)", single, "stage.md"},
		{"entry missing", "", single, "stage.md"},
		{"unlisted packet", one + "Use `stage-extra.md`.", single, "stage-extra.md"},
		{"missing packet", one, `{"stage":["hive-core/x/a.md"],"stage-extra":["hive-core/x/a.md"]}`, "stage-extra.md"},
		{"wrong path", "Use `stage.md`. [A](../hive-core/y/a.md)", single, "hive-core/x/a.md"},
		{"example only", "```\n" + one + "```\n", single, "stage.md"},
		{"literal link", "`stage.md` and `[A](../hive-core/x/a.md)`", single, "hive-core/x/a.md"},
		{"broken reference", one, `{"stage":["hive-core/x/b.md"]}`, "hive-core/x/b.md"},
		{"empty packet", one, `{"stage":[]}`, "empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			skills := filepath.Join(t.TempDir(), "content", "skills")
			for _, name := range []string{"a", "b"} {
				writeFile(t, filepath.Join(skills, "hive-core", "x", name+".md"), "# Title\n")
			}
			if tc.entry != "" {
				writeFile(t, filepath.Join(skills, "flow", "SKILL.md"), tc.entry)
			}
			if tc.manifest != "" {
				writeFile(t, filepath.Join(skills, "flow", "assets", "stage.json"), tc.manifest)
			}
			problems, err := packetHoldsProblems(skills)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" && len(problems) > 0 || tc.want != "" && !strings.Contains(strings.Join(problems, "\n"), tc.want) {
				t.Errorf("problems = %v, want %q", problems, tc.want)
			}
		})
	}
}
