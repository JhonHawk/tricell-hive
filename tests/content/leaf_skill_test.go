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

// Leaves are files the model does not load on its own: a flow step or an index
// line names them with the condition to read them, and the agent reads the
// file. The rule and principle leaves are files of the hidden hive-core skill,
// without frontmatter; the language leaf stays a skill. Each rule and principle
// leaf and each playbook stays within wholeReadLimit (skill_size_test.go), with
// no limit of its own; the language leaf keeps its languageLeafBudget.
const (
	ruleLeavesHeading = "## Rule leaves"
	languageLeafName  = "hive-typescript"
	coreSkillName     = "hive-core"
	// principlesDomain is the domain of the principle leaves; its index is
	// principles/index.md and is not a leaf.
	principlesDomain = "principles"
	// goLeafName is the language principle for Go files, which keeps the
	// languageLeafBudget besides the whole-read limit.
	goLeafName          = "go"
	principleIndexFile  = "index.md"
	domainsManifestPath = "assets/domains.json"
	// legacyRulePrefix and legacyPrincipleSkillPrefix are the directory
	// prefixes the rule leaves and the principles had before they moved into
	// hive-core; no directory with them may remain.
	legacyRulePrefix           = "hive-" + "rule-"
	legacyPrincipleSkillPrefix = "hive-" + "principle-"
	// legacyReferencesDir is the folder the rule leaves shared before the
	// domain folders replaced it; hive-core may not hold it.
	legacyReferencesDir = "references"
)

// ruleLeafLinkPattern matches a link to a file of a hive-core domain folder and
// captures the domain and the file name without its extension.
var ruleLeafLinkPattern = regexp.MustCompile(`hive-core/([a-z0-9-]+)/([a-z0-9-]+)\.md`)

// principleIndexLinkPattern matches a link of the principle index to a file of
// the same folder and captures the file name without its extension.
var principleIndexLinkPattern = regexp.MustCompile(`\]\(([a-z0-9-]+)\.md(?:#[^)]*)?\)`)

// notRuleDomain reports whether a folder of hive-core cannot hold rule leaves
// even when a link names a file in it.
func notRuleDomain(domain string) bool {
	return domain == principlesDomain || domain == "scripts" || domain == "assets"
}

// readDomains returns the domain folders hive-core/assets/domains.json lists.
func readDomains(coreDir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(coreDir, filepath.FromSlash(domainsManifestPath)))
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Domains []string `json:"domains"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("%s: %w", domainsManifestPath, err)
	}
	return manifest.Domains, nil
}

// sectionText returns the text of the `## ` section that starts with heading,
// up to the next `## ` heading.
func sectionText(text, heading string) (string, bool) {
	start := strings.Index(text, "\n"+heading+"\n")
	if start < 0 {
		return "", false
	}
	rest := text[start+len(heading)+2:]
	if end := strings.Index(rest, "\n## "); end >= 0 {
		rest = rest[:end]
	}
	return rest, true
}

// countRuleLinks counts the links of text to rule leaves, keyed by
// "<domain>/<name>".
func countRuleLinks(text string) map[string]int {
	counts := map[string]int{}
	for _, match := range ruleLeafLinkPattern.FindAllStringSubmatch(text, -1) {
		if !notRuleDomain(match[1]) {
			counts[match[1]+"/"+match[2]]++
		}
	}
	return counts
}

func countPrincipleLinks(text string) map[string]int {
	counts := map[string]int{}
	for _, match := range principleIndexLinkPattern.FindAllStringSubmatch(text, -1) {
		counts[match[1]]++
	}
	return counts
}

// leafFileProblems checks the size limit a rule leaf and a principle share,
// whose failure names the leaf by file, its path from the repository root.
func leafFileProblems(file string, data []byte) []string {
	if problem := wholeReadProblem(file, int64(len(data))); problem != "" {
		return []string{problem}
	}
	return nil
}

// ruleLeafProblems checks the hive-core skill, its folders (no retired
// references folder, none unlisted) and each rule leaf of the domains assets/domains.json lists: the size limit,
// a name unique across domains, and exactly one line of the global index.
func ruleLeafProblems(skillsDir string, ruleIndex string, hasRuleIndex bool) []string {
	var problems []string
	coreDir := filepath.Join(skillsDir, coreSkillName)
	coreData, err := os.ReadFile(filepath.Join(coreDir, "SKILL.md"))
	if err != nil {
		problems = append(problems, fmt.Sprintf("%s: no SKILL.md", coreSkillName))
	} else {
		coreText := string(coreData)
		if hidden, _, _ := frontmatterScalar(coreText, "disable-model-invocation"); hidden != "true" {
			problems = append(problems, fmt.Sprintf("%s: frontmatter lacks `disable-model-invocation: true`", coreSkillName))
		}
	}

	domains, domainsErr := readDomains(coreDir)
	if domainsErr != nil {
		problems = append(problems, fmt.Sprintf("%s: %v", coreSkillName, domainsErr))
	}
	// The manager installs only the folders the manifest lists and skips an
	// unlisted one without a word, so a leaf placed there never reaches a host;
	// this check is the only one that reads the source folders.
	listed := map[string]bool{}
	for _, domain := range domains {
		listed[domain] = true
	}
	if entries, err := os.ReadDir(coreDir); err == nil {
		for _, entry := range entries {
			name := entry.Name()
			switch {
			case !entry.IsDir() || name == "assets" || name == "scripts":
			case name == legacyReferencesDir:
				problems = append(problems, fmt.Sprintf("%s/%s: the folder remains; the leaves live in the domain folders", coreSkillName, name))
			case domainsErr == nil && !listed[name]:
				problems = append(problems, fmt.Sprintf("%s/%s: folder is not listed in %s", coreSkillName, name, domainsManifestPath))
			}
		}
	}

	ruleCounts := countRuleLinks(ruleIndex)
	present := map[string]bool{}
	owner := map[string]string{}
	for _, domain := range domains {
		if domain == principlesDomain {
			continue
		}
		paths, _ := filepath.Glob(filepath.Join(coreDir, domain, "*.md"))
		sort.Strings(paths)
		for _, path := range paths {
			name := strings.TrimSuffix(filepath.Base(path), ".md")
			key := domain + "/" + name
			present[key] = true
			if first, ok := owner[name]; ok {
				problems = append(problems, fmt.Sprintf("%s: the leaf name is in both %s/%s and %s/%s", name, coreSkillName, first, coreSkillName, domain))
			} else {
				owner[name] = domain
			}
			data, err := os.ReadFile(path)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", name, err))
				continue
			}
			problems = append(problems, leafFileProblems("content/skills/"+coreSkillName+"/"+key+".md", data)...)
			if !hasRuleIndex {
				problems = append(problems, fmt.Sprintf("%s: global.md has no %q section", name, ruleLeavesHeading))
			} else if n := ruleCounts[key]; n != 1 {
				problems = append(problems, fmt.Sprintf("%s: listed %d times in %q, want 1", name, n, ruleLeavesHeading))
			}
		}
	}
	for key := range ruleCounts {
		if !present[key] {
			problems = append(problems, fmt.Sprintf("%q lists %s, which does not exist", ruleLeavesHeading, key))
		}
	}
	return problems
}

// principleProblems checks the principle domain: every file of principles/
// other than index.md stays within the size limit and has exactly one link in
// principles/index.md.
func principleProblems(skillsDir string) []string {
	var problems []string
	dir := filepath.Join(skillsDir, coreSkillName, principlesDomain)
	indexData, indexErr := os.ReadFile(filepath.Join(dir, principleIndexFile))
	if indexErr != nil {
		problems = append(problems, fmt.Sprintf("%s/%s/%s: %v", coreSkillName, principlesDomain, principleIndexFile, indexErr))
	}
	counts := countPrincipleLinks(string(indexData))
	paths, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	sort.Strings(paths)
	present := map[string]bool{}
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".md")
		if filepath.Base(path) == principleIndexFile {
			continue
		}
		present[name] = true
		data, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		file := "content/skills/" + coreSkillName + "/" + principlesDomain + "/" + name + ".md"
		problems = append(problems, leafFileProblems(file, data)...)
		if name == goLeafName {
			if problem := languageLeafProblem(file, int64(len(data))); problem != "" {
				problems = append(problems, problem)
			}
		}
		if indexErr == nil {
			if n := counts[name]; n != 1 {
				problems = append(problems, fmt.Sprintf("%s: listed %d times in %s/%s, want 1", name, n, principlesDomain, principleIndexFile))
			}
		}
	}
	if len(present) == 0 {
		problems = append(problems, fmt.Sprintf("%s/%s: domain holds no principle", coreSkillName, principlesDomain))
	}
	for name := range counts {
		if !present[name] {
			problems = append(problems, fmt.Sprintf("%s/%s lists %s, which does not exist", principlesDomain, principleIndexFile, name))
		}
	}
	return problems
}

// leafProblems checks every leaf skill under root/content/skills against its
// invariants and returns one line per problem.
func leafProblems(root string) []string {
	var problems []string
	skillsDir := filepath.Join(root, "content", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return []string{err.Error()}
	}
	leaves := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), legacyRulePrefix) {
			problems = append(problems, fmt.Sprintf("%s: a %s directory remains; the rule leaves are files of %s", entry.Name(), legacyRulePrefix+"*", coreSkillName))
		}
		if entry.IsDir() && strings.HasPrefix(entry.Name(), legacyPrincipleSkillPrefix) {
			problems = append(problems, fmt.Sprintf("%s: a %s directory remains; the principles are files of %s/%s", entry.Name(), legacyPrincipleSkillPrefix+"*", coreSkillName, principlesDomain))
		}
		if entry.IsDir() && entry.Name() == languageLeafName {
			leaves[entry.Name()] = true
		}
	}

	globalText := ""
	if data, err := os.ReadFile(filepath.Join(root, "content", "guidance", "global.md")); err == nil {
		globalText = string(data)
	}
	ruleIndex, hasRuleIndex := sectionText(globalText, ruleLeavesHeading)
	problems = append(problems, ruleLeafProblems(skillsDir, ruleIndex, hasRuleIndex)...)
	problems = append(problems, principleProblems(skillsDir)...)

	names := make([]string, 0, len(leaves))
	for name := range leaves {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(skillsDir, name, "SKILL.md")
		data, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: no SKILL.md", name))
			continue
		}
		text := string(data)
		hidden, _, _ := frontmatterScalar(text, "disable-model-invocation")
		if name == languageLeafName {
			if hidden == "true" {
				problems = append(problems, fmt.Sprintf("%s: must stay model-invocable so `paths` can load it", name))
			}
			if !strings.Contains(frontmatterBlock(text), "\npaths:") {
				problems = append(problems, fmt.Sprintf("%s: frontmatter has no `paths`", name))
			}
			if problem := languageLeafProblem("content/skills/"+name+"/SKILL.md", int64(len(data))); problem != "" {
				problems = append(problems, problem)
			}
		} else if hidden != "true" {
			problems = append(problems, fmt.Sprintf("%s: frontmatter lacks `disable-model-invocation: true`", name))
		}
	}

	playbooks, _ := filepath.Glob(filepath.Join(skillsDir, "hive-mode", "playbooks", "*.md"))
	for _, path := range playbooks {
		if info, err := os.Stat(path); err == nil {
			if problem := wholeReadProblem("content/skills/hive-mode/playbooks/"+filepath.Base(path), info.Size()); problem != "" {
				problems = append(problems, problem)
			}
		}
	}
	sort.Strings(problems)
	return problems
}

// frontmatterBlock returns the frontmatter text, starting with a newline, or
// an empty string when the document has none.
func frontmatterBlock(text string) string {
	if !strings.HasPrefix(text, "---\n") {
		return ""
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return ""
	}
	return "\n" + text[4:4+end]
}

func TestLeafSkillInvariants(t *testing.T) {
	for _, problem := range leafProblems("../..") {
		t.Error(problem)
	}
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func leafDoc(name, extra string) string {
	return "---\nname: " + name + "\ndescription: Read before a commit.\n" + extra + "---\n\n# Body\n"
}

func TestLeafSkillInvariantsCatchViolations(t *testing.T) {
	root := t.TempDir()
	skills := filepath.Join(root, "content", "skills")
	core := filepath.Join(skills, coreSkillName)
	link := func(domain, name string) string { return "[x](skill:hive-core/" + domain + "/" + name + ".md)" }
	writeFile(t, filepath.Join(root, "content", "guidance", "global.md"),
		"# Guide\n\n"+ruleLeavesHeading+"\n\n- Before a commit: "+link("build", "a")+".\n- Again: "+link("build", "a")+".\n- Plain: "+link("build", "c")+".\n- Big: "+link("build", "big")+".\n- Gone: "+link("build", "gone")+".\n\n## Next\n")
	writeFile(t, filepath.Join(core, "SKILL.md"), leafDoc(coreSkillName, ""))
	writeFile(t, filepath.Join(core, "assets", "domains.json"), `{"domains": ["build", "plan", "principles"]}`)
	writeFile(t, filepath.Join(core, "build", "a.md"), "# A\n\nRead before a commit.\n")
	writeFile(t, filepath.Join(core, "build", "b.md"), "---\nname: b\n---\n\n# B\n\nRead never.\n")
	writeFile(t, filepath.Join(core, "build", "c.md"), "# C\n\nWhen a commit is made.\n")
	writeFile(t, filepath.Join(core, "build", "big.md"), "# Big\n\nRead always.\n"+strings.Repeat("x", wholeReadLimit))
	writeFile(t, filepath.Join(core, "plan", "a.md"), "# A again\n\nRead before a plan.\n")
	writeFile(t, filepath.Join(core, legacyReferencesDir, "old.md"), "# Old\n\nRead never.\n")
	writeFile(t, filepath.Join(core, "stray", "s.md"), "# S\n\nRead never.\n")
	writeFile(t, filepath.Join(core, principlesDomain, principleIndexFile), "# Principles\n\nRead first.\n\n- [one](p1.md)\n- [again](p1.md)\n- [two](p2.md)\n- [three](p3.md)\n- [gone](p5.md)\n- [go]("+goLeafName+".md)\n")
	writeFile(t, filepath.Join(core, principlesDomain, goLeafName+".md"), "# Go\n\nRead when you edit Go.\n"+strings.Repeat("g", languageLeafBudget))
	writeFile(t, filepath.Join(core, principlesDomain, "p1.md"), "---\nname: p1\n---\n\n# P1\n\nRead when you design.\n")
	writeFile(t, filepath.Join(core, principlesDomain, "p2.md"), "# P2\n\nRead when you write.\n"+strings.Repeat("x", wholeReadLimit))
	writeFile(t, filepath.Join(core, principlesDomain, "p3.md"), "# P3\n\nWhen you review.\n")
	writeFile(t, filepath.Join(core, principlesDomain, "p4.md"), "# P4\n\nRead when you ship.\n")
	writeFile(t, filepath.Join(skills, legacyRulePrefix+"x", "keep"), "")
	writeFile(t, filepath.Join(skills, legacyPrincipleSkillPrefix+"x", "keep"), "")
	writeFile(t, filepath.Join(skills, languageLeafName, "SKILL.md"), leafDoc(languageLeafName, "disable-model-invocation: true\n")+strings.Repeat("z", languageLeafBudget))
	writeFile(t, filepath.Join(skills, "hive-mode", "playbooks", "perf.md"), strings.Repeat("y", wholeReadLimit+1))

	got := strings.Join(leafProblems(root), "\n")
	for _, want := range []string{
		legacyRulePrefix + "x: a " + legacyRulePrefix + "* directory remains",
		legacyPrincipleSkillPrefix + "x: a " + legacyPrincipleSkillPrefix + "* directory remains",
		"hive-core: frontmatter lacks `disable-model-invocation: true`",
		"hive-core/references: the folder remains",
		"hive-core/stray: folder is not listed in assets/domains.json",
		"a: the leaf name is in both hive-core/build and hive-core/plan",
		"a: listed 2 times",
		"b: listed 0 times",
		"content/skills/hive-core/build/big.md: whole-read file is",
		"lists build/gone, which does not exist",
		"p1: listed 2 times in principles/index.md",
		"content/skills/hive-core/principles/p2.md: whole-read file is",
		"content/skills/hive-core/principles/go.md: ",
		"p4: listed 0 times in principles/index.md",
		"principles/index.md lists p5, which does not exist",
		"hive-typescript: must stay model-invocable",
		"hive-typescript: frontmatter has no `paths`",
		"content/skills/hive-typescript/SKILL.md: ",
		"content/skills/hive-mode/playbooks/perf.md: whole-read file is",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing problem %q in:\n%s", want, got)
		}
	}

	empty := t.TempDir()
	emptyCore := filepath.Join(empty, "content", "skills", coreSkillName)
	writeFile(t, filepath.Join(emptyCore, principlesDomain, principleIndexFile), "# Principles\n\nRead first.\n")
	if got := strings.Join(principleProblems(filepath.Join(empty, "content", "skills")), "\n"); !strings.Contains(got, "hive-core/principles: domain holds no principle") {
		t.Errorf("an empty principles domain is not reported: %q", got)
	}
	if got := strings.Join(leafProblems(empty), "\n"); !strings.Contains(got, domainsManifestPath) {
		t.Errorf("a missing %s is not reported: %q", domainsManifestPath, got)
	}
}
