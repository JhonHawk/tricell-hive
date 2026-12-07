// doctor_project.go builds the Project section: it validates the `## Hive`
// section of the AGENTS.md at the root of the Git repository that contains a
// directory (design.md "Reglas por sección"). It only reads; the only
// processes it starts are fixed `git` argument vectors without a shell.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// retiredHiveKeys are keys the section no longer reads as settings: Hive asks
// them each session and the old value only informs the recommended option. A
// test keeps them in step with «Retired keys:» in the rule leaf
// content/skills/hive-core/plan/project-settings.md.
var retiredHiveKeys = []string{"Review", "UI verification"}

// retiredDeliveryValues are the retired Delivery values.
var retiredDeliveryValues = []string{"automatic", "interactive"}

// hiveKey is one setting `## Hive` may hold.
type hiveKey struct {
	Name     string
	Required bool
}

// hiveSettingKeys is the table of known settings, in display order. The
// canonical definition is the rule leaf
// content/skills/hive-core/plan/project-settings.md, and a test keeps the two in step.
var hiveSettingKeys = []hiveKey{
	{"Project", true},
	{"Base branch", true},
	{"Tracker", true},
	{"Other trackers", false},
	{"Specs", false},
	{"Environments", false},
	{"Delivery", false},
	{"Completion", false},
	{"Hive guidance", false},
}

const (
	hiveFileLimit      = 1 << 20 // AGENTS.md is read up to this many bytes
	hiveValueRunes     = 200     // longest value shown
	gitTimeout         = 5 * time.Second
	gitWaitDelay       = time.Second
	gitMaxOutput       = 64 << 10
	outsideGitLine     = "Not inside a Git repository; run hive from a repository."
	outsideGitLineTwo  = "Workspace-level ## Hive sections are not checked."
	hiveHeading        = "## Hive"
	hiveGuidanceWant   = "required"
	completionShape    = "<state> on <ref> · <state> on <ref>"
	otherTrackersShape = "<tool> · <location> · keys <PREFIX>[, <PREFIX>]"
)

// completionPattern is the shape of a Completion value: a state and a ref for
// the intermediate point, then the same for the final one.
var completionPattern = regexp.MustCompile(`^.+ on \S+ · .+ on \S+$`)

// otherTrackerKeys is the last part of one Other trackers entry: `keys` with
// one or more prefixes, or `key` with exactly one.
var otherTrackerKeys = regexp.MustCompile(`^(?:keys [A-Z][A-Z0-9_]*(?:, [A-Z][A-Z0-9_]*)*|key [A-Z][A-Z0-9_]*)$`)

// completionPrefix opens a Completion value that applies to the tickets of
// the key prefixes it lists.
var completionPrefix = regexp.MustCompile(`^([A-Z][A-Z0-9_]*(?:, [A-Z][A-Z0-9_]*)*): `)

// splitEntries splits a value on ";", trims each entry and drops the empty
// ones that a trailing or doubled separator leaves.
func splitEntries(value string) []string {
	var entries []string
	for _, e := range strings.Split(value, ";") {
		if e = strings.TrimSpace(e); e != "" {
			entries = append(entries, e)
		}
	}
	return entries
}

// otherTrackerFindings checks the value of Other trackers, entry by entry, and
// returns the finding texts (without the key) with the declared prefixes.
func otherTrackerFindings(value string) (texts []string, declared map[string]bool) {
	declared = map[string]bool{}
	reported := map[string]bool{}
	entries := splitEntries(value)
	if len(entries) == 0 {
		return []string{fmt.Sprintf("expected %q, found %q", otherTrackersShape, shown(value))}, declared
	}
	for _, entry := range entries {
		parts := strings.Split(entry, " · ")
		last := strings.TrimSpace(parts[len(parts)-1])
		if len(parts) < 3 || !otherTrackerKeys.MatchString(last) {
			texts = append(texts, fmt.Sprintf("expected %q, found %q", otherTrackersShape, shown(entry)))
			continue
		}
		_, list, _ := strings.Cut(last, " ")
		for _, prefix := range strings.Split(list, ", ") {
			if declared[prefix] && !reported[prefix] {
				reported[prefix] = true
				texts = append(texts, fmt.Sprintf("prefix %s is declared more than once", prefix))
			}
			declared[prefix] = true
		}
	}
	return texts, declared
}

// completionFindings checks each `;`-separated Completion value on its own
// and returns the finding texts (without the key).
func completionFindings(value string, declared map[string]bool) (texts []string) {
	seen := map[string]bool{}
	reported := map[string]bool{}
	unprefixed := 0
	entries := splitEntries(value)
	if len(entries) == 0 {
		return []string{fmt.Sprintf("expected %q, found %q", completionShape, shown(value))}
	}
	for _, entry := range entries {
		rest := entry
		if m := completionPrefix.FindStringSubmatch(entry); m != nil {
			rest = entry[len(m[0]):]
			for _, prefix := range strings.Split(m[1], ", ") {
				switch {
				case seen[prefix] && !reported[prefix]:
					reported[prefix] = true
					texts = append(texts, fmt.Sprintf("prefix %s appears more than once", prefix))
				case !seen[prefix] && !declared[prefix]:
					texts = append(texts, fmt.Sprintf("prefix %s is not declared in Other trackers", prefix))
				}
				seen[prefix] = true
			}
		} else if unprefixed++; unprefixed == 2 {
			texts = append(texts, "at most one value may have no prefix")
		}
		if !completionPattern.MatchString(rest) {
			texts = append(texts, fmt.Sprintf("expected %q, found %q", completionShape, shown(entry)))
		}
	}
	return texts
}

// projectBlockingMessage is the error hive doctor returns when the Project
// section has a blocking finding; main prints it with the "hive:" prefix.
const projectBlockingMessage = "Project section has blocking findings"

// gitRunner runs `git -C dir args...` and returns its standard output. A
// non-zero exit is an *exec.ExitError; any other error means git could not be
// run at all.
type gitRunner func(dir string, args ...string) (string, error)

// newGitRunner returns the production runner. It finds git in PATH and
// computes the environment of filteredGitEnv once, on first use, so an
// inherited GIT_DIR cannot override -C. Each call has a time limit and a
// capped output; the arguments are never interpreted by a shell.
func newGitRunner() gitRunner {
	var once sync.Once
	var gitPath string
	var env []string
	var setupErr error
	return func(dir string, args ...string) (string, error) {
		once.Do(func() {
			if gitPath, setupErr = exec.LookPath("git"); setupErr != nil {
				return
			}
			ctx, cancel := context.WithTimeoutCause(context.Background(), gitTimeout, fmt.Errorf("git timed out after %s", gitTimeout))
			defer cancel()
			env, setupErr = filteredGitEnv(ctx, gitPath)
		})
		if setupErr != nil {
			return "", setupErr
		}
		ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
		defer cancel()
		cmd := newGitReadCommand(ctx, gitPath, env, dir, args...)
		cmd.WaitDelay = gitWaitDelay
		out := &cappedBuffer{limit: gitMaxOutput}
		cmd.Stdout = out
		err := cmd.Run()
		if ctx.Err() != nil {
			return "", fmt.Errorf("git timed out after %s", gitTimeout)
		}
		if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
			return "", err
		}
		return out.buf.String(), nil
	}
}

// gitAnswered reports whether err is git's own negative answer (a non-zero
// exit), as opposed to a failure to run git.
func gitAnswered(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit)
}

// projectCheck is the outcome of checking one directory: the section plus what
// the Project view shows above it.
type projectCheck struct {
	Dir     string // the directory checked, absolute
	Root    string // the repository root; "" outside a repository
	File    string // path of AGENTS.md; "" outside a repository
	Section doctorSection
}

// collectProject builds the Project section for the directory project ("" means
// the current directory). deps arrives already adapted to the options; git is
// not one of its members because the validation runs `git` only against the
// chosen repository, whatever a synthetic --home says about CLIs.
func collectProject(project string, deps doctorDeps) doctorSection {
	return checkProject(project, newGitRunner()).sectionWithLocation()
}

// sectionWithLocation is the section with the location line first. The Project
// view shows this same line at the top of its scrolling text.
func (c projectCheck) sectionWithLocation() doctorSection {
	sec := c.Section
	if label, path := c.location(); path != "" {
		sec.Lines = append([]string{label + path}, sec.Lines...)
		sec.Healthy = append([]bool{true}, sec.Healthy...)
		if len(sec.Advice) > 0 {
			sec.Advice = append([]bool{false}, sec.Advice...)
		}
	}
	return sec
}

// location names what was checked: the AGENTS.md path, or the directory when
// it is not inside a repository.
func (c projectCheck) location() (label, path string) {
	switch {
	case c.File != "":
		return "", sanitizeLine(c.File)
	case c.Dir != "":
		return "Directory: ", sanitizeLine(c.Dir)
	}
	return "", ""
}

func checkProject(project string, git gitRunner) projectCheck {
	res := projectCheck{Section: doctorSection{Title: "Project"}}
	fail := func(format string, a ...any) projectCheck {
		res.Section.Err = sanitizeLine(fmt.Sprintf(format, a...))
		return res
	}
	dir := project
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return fail("cannot read the current directory: %v", err)
		}
		dir = wd
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return fail("cannot resolve %s: %v", dir, err)
	}

	// git -C on a missing directory exits like a directory outside a
	// repository, so look at the directory first and say what is wrong.
	switch info, err := os.Stat(dir); {
	case errors.Is(err, os.ErrNotExist):
		res.Section.Lines = []string{"Directory not found: " + sanitizeLine(dir)}
		res.Section.Unchecked = true
		return res
	case err != nil:
		return fail("cannot read %s: %v", dir, err)
	case !info.IsDir():
		res.Section.Lines = []string{"Not a directory: " + sanitizeLine(dir)}
		res.Section.Unchecked = true
		return res
	}
	res.Dir = dir

	out, err := git(dir, "rev-parse", "--show-toplevel")
	root := strings.TrimRight(out, "\r\n")
	switch {
	case err != nil && !gitAnswered(err):
		return fail("cannot run git: %v", err)
	case err != nil || root == "":
		res.Section.Lines = []string{outsideGitLine, outsideGitLineTwo}
		res.Section.Unchecked = true
		return res
	}
	res.Root = root
	res.File = filepath.Join(root, "AGENTS.md")

	// From here the file exists, so a failure to read it blocks.
	failFile := func(format string, a ...any) projectCheck {
		res.Section.Blocking = true
		return fail(format, a...)
	}
	info, err := os.Stat(res.File)
	switch {
	case errors.Is(err, os.ErrNotExist):
		res.Section.Lines = []string{"AGENTS.md: not found at the repository root", addHiveSectionLine()}
		res.Section.Absent = true
		return res
	case err != nil:
		return failFile("cannot read AGENTS.md: %v", err)
	case !info.Mode().IsRegular():
		res.Section.Lines = []string{"AGENTS.md: not a regular file"}
		res.Section.Blocking = true
		return res
	}
	f, err := os.Open(res.File)
	if err != nil {
		return failFile("cannot read AGENTS.md: %v", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, hiveFileLimit+1))
	if err != nil {
		return failFile("cannot read AGENTS.md: %v", err)
	}
	truncated := len(data) > hiveFileLimit
	if truncated {
		data = data[:hiveFileLimit]
	}
	verdict := validateHiveSection(root, string(data), git)
	lines := verdict.Lines
	healthy, advice := verdict.Healthy, verdict.Advice
	if truncated {
		if len(lines) > 0 && lines[0] == "Valid" {
			healthy = healthy[1:]
			advice = advice[1:]
		}
		lines = append([]string{"AGENTS.md: larger than 1 MiB; only the first 1 MiB was read"}, dropValid(lines)...)
		healthy = append([]bool{false}, healthy...)
		advice = append([]bool{false}, advice...)
	}
	res.Section.Lines = lines
	res.Section.Healthy = healthy
	res.Section.Advice = advice
	res.Section.Blocking = verdict.Blocking || truncated
	res.Section.Absent = verdict.Absent && !truncated
	return res
}

// dropValid removes the "Valid" verdict, which a truncated read cannot claim.
func dropValid(lines []string) []string {
	if len(lines) > 0 && lines[0] == "Valid" {
		return lines[1:]
	}
	return lines
}

// hiveItem is one `- Key: value` line of the section.
type hiveItem struct{ Key, Value string }

// hiveWalk is the result of walking a document for its `## Hive` section.
// Positions are indexes into strings.Split(content, "\n"), so the validator
// and the editor read the same lines.
type hiveWalk struct {
	Items    []hiveItem // the `- Key: value` lines of the first section
	Lines    []int      // Lines[i] is the line index of Items[i]
	Headings int        // how many exact `## Hive` headings the document has
	Heading  int        // line index of the first heading; -1 without one
	End      int        // line index of the heading that ends the first section, or the line count
}

// walkHiveSection finds the exact `## Hive` headings and returns the items of
// the first one: the `- Key: value` lines until the next heading. Lines inside
// fenced code blocks are neither headings nor items, so an example of the
// section in documentation is not mistaken for the section.
func walkHiveSection(content string) hiveWalk {
	lines := strings.Split(content, "\n")
	w := hiveWalk{Heading: -1, End: len(lines)}
	fenced, in := false, false
	for i, raw := range lines {
		line := strings.TrimRight(raw, " \t\r")
		if trimmed := strings.TrimLeft(line, " "); strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if in && w.Headings == 1 {
				w.End = i
			}
			in = line == hiveHeading
			if in {
				w.Headings++
				if w.Headings == 1 {
					w.Heading = i
				}
			}
			continue
		}
		if !in || w.Headings != 1 {
			continue
		}
		rest, ok := strings.CutPrefix(line, "- ")
		if !ok {
			continue
		}
		key, value, ok := strings.Cut(rest, ":")
		if key = strings.TrimSpace(key); !ok || key == "" {
			continue
		}
		w.Items = append(w.Items, hiveItem{Key: key, Value: strings.TrimSpace(value)})
		w.Lines = append(w.Lines, i)
	}
	return w
}

// parseHiveSection returns the items of the first `## Hive` section and how
// many such headings the content holds.
func parseHiveSection(content string) (items []hiveItem, headings int) {
	w := walkHiveSection(content)
	return w.Items, w.Headings
}

// hiveFinding is one validation finding, in display order.
type hiveFinding struct {
	Text     string
	Blocking bool // a write must not proceed; otherwise it only warns
	// Unchecked: git could not judge the value. The doctor only warns; a write
	// stops, as it would not know what it writes.
	Unchecked bool
}

// checkHiveText validates a section's items without reading the file: it
// returns the findings that must stop a write apart from those that only
// warn. A missing or invalid required setting, an invalid Delivery or Hive
// guidance, and a branch name git rejects block; a branch or Specs path that
// does not exist, and an unknown key, warn.
func checkHiveText(items []hiveItem, root string, git gitRunner) (blocking, warnings []string) {
	return splitFindings(hiveFindings(items, root, git), false)
}

// splitFindings separates the findings that stop a write from the warnings;
// blockUnchecked makes a value git could not judge stop it too.
func splitFindings(findings []hiveFinding, blockUnchecked bool) (blocking, warnings []string) {
	for _, f := range findings {
		if f.Blocking || (blockUnchecked && f.Unchecked) {
			blocking = append(blocking, f.Text)
		} else {
			warnings = append(warnings, f.Text)
		}
	}
	return blocking, warnings
}

// hiveFindings is checkHiveText in the order the doctor shows it.
func hiveFindings(items []hiveItem, root string, git gitRunner) []hiveFinding {
	values := map[string]string{}
	for _, it := range items {
		if _, dup := values[it.Key]; !dup {
			values[it.Key] = it.Value
		}
	}
	var findings []hiveFinding
	add := func(blocking bool, key, format string, a ...any) {
		findings = append(findings, hiveFinding{Text: key + ": " + fmt.Sprintf(format, a...), Blocking: blocking})
	}
	// Other trackers comes before Completion in hiveSettingKeys, so its prefixes
	// are known when Completion is checked.
	var declaredPrefixes map[string]bool
	for _, k := range hiveSettingKeys {
		v, present := values[k.Name]
		switch {
		case k.Required && !present:
			add(true, k.Name, "required value is missing")
			continue
		case k.Required && v == "":
			add(true, k.Name, "value is empty")
			continue
		}
		switch k.Name {
		case "Specs":
			path, _, _ := strings.Cut(v, " · ")
			path = strings.TrimSpace(path)
			full := path
			if !filepath.IsAbs(full) {
				full = filepath.Join(root, full)
			}
			if info, err := os.Stat(full); err != nil || !info.IsDir() {
				add(false, k.Name, "%s is not an existing directory", shown(path))
			}
		case "Base branch":
			branch := strings.Fields(v)[0]
			if problem := checkBaseBranch(root, branch, git); problem != "" {
				add(problem == branchInvalid, k.Name, "%s %s", shown(branch), problem)
				findings[len(findings)-1].Unchecked = strings.HasPrefix(problem, branchUnchecked)
			}
		case "Delivery":
			if present && !slices.Contains(hiveDeliveryValues, v) && !slices.Contains(retiredDeliveryValues, v) {
				add(true, k.Name, "expected %s, found %q", quotedList(hiveDeliveryValues), shown(v))
			}
		case "Completion":
			if present {
				for _, text := range completionFindings(v, declaredPrefixes) {
					add(false, k.Name, "%s", text)
				}
			}
		case "Other trackers":
			if present {
				var texts []string
				texts, declaredPrefixes = otherTrackerFindings(v)
				for _, text := range texts {
					add(false, k.Name, "%s", text)
				}
			}
		case "Hive guidance":
			if present && v != hiveGuidanceWant {
				add(true, k.Name, "expected %q, found %q", hiveGuidanceWant, shown(v))
			}
		}
	}
	reported := map[string]bool{}
	retired := func(key string) {
		findings = append(findings, hiveFinding{Text: retiredSubject(key, values[key], "retired") + "; Hive asks it each session, and the old value only informs the recommended option — remove it with hive project set --unset " + key + " or run audit-harness"})
	}
	for _, name := range retiredHiveKeys {
		if _, present := values[name]; present {
			retired(name)
		}
	}
	if slices.Contains(retiredDeliveryValues, values["Delivery"]) {
		retired("Delivery")
	}
	for _, it := range items {
		if !knownHiveKey(it.Key) && !retiredHiveKey(it.Key) && !reported[it.Key] {
			reported[it.Key] = true
			add(false, truncateRunes(sanitizeLine(it.Key), 60), "unknown key")
		}
	}
	return findings
}

// retiredSubject opens a message about a retired setting: the key, or for
// Delivery the retired value, so it does not read as if the key were retired.
// state is the verdict, such as "retired".
func retiredSubject(key, value, state string) string {
	if key == "Delivery" {
		return key + ": " + value + " is " + state
	}
	return key + ": " + state
}

// hiveVerdict is what validateHiveSection found: the lines to show, whether a
// finding blocks (hive doctor then exits non-zero), and whether the document
// has no section at all (it blocks only for an explicit --project).
type hiveVerdict struct {
	Lines    []string
	Blocking bool
	Absent   bool
	Healthy  []bool
	Advice   []bool
}

// validateHiveSection checks the section in content, the text of the AGENTS.md
// at root, and returns the lines to show: one finding per line, each naming
// its key, or "Valid"; then the values read.
func validateHiveSection(root, content string, git gitRunner) hiveVerdict {
	items, headings := parseHiveSection(content)
	switch {
	case headings == 0:
		return hiveVerdict{Lines: []string{hiveHeading + ": section not found in AGENTS.md", addHiveSectionLine()}, Absent: true}
	case headings > 1:
		return hiveVerdict{Lines: []string{fmt.Sprintf("%s: section appears %d times; keep one", hiveHeading, headings)}, Blocking: true}
	}
	var findings []string
	unknown, blocking := false, false
	for _, f := range hiveFindings(items, root, git) {
		findings = append(findings, f.Text)
		blocking = blocking || f.Blocking
	}
	for _, f := range localProjectFindings(root, git) {
		findings = append(findings, f.Text)
		blocking = blocking || f.Blocking
	}
	for _, it := range items {
		unknown = unknown || (!knownHiveKey(it.Key) && !retiredHiveKey(it.Key))
	}
	lines := findings
	healthy := make([]bool, len(lines))
	advice := make([]bool, len(lines))
	if unknown {
		lines, healthy, advice = append(lines, "Known keys: "+strings.Join(hiveKeyNames(false), ", ")), append(healthy, false), append(advice, true)
	}
	if len(lines) == 0 {
		lines, healthy, advice = []string{"Valid"}, []bool{true}, []bool{false}
	}
	if len(items) > 0 {
		lines, healthy, advice = append(lines, "Values read:"), append(healthy, true), append(advice, false)
		for _, it := range items {
			lines = append(lines, "  "+truncateRunes(sanitizeLine(it.Key), 60)+": "+shown(it.Value))
			healthy, advice = append(healthy, true), append(advice, false)
		}
	}
	return hiveVerdict{Lines: lines, Blocking: blocking, Healthy: healthy, Advice: advice}
}

// hiveKeyNames lists the names of hiveSettingKeys in display order: only the
// required ones when requiredOnly, every known key otherwise.
func hiveKeyNames(requiredOnly bool) []string {
	var names []string
	for _, k := range hiveSettingKeys {
		if k.Required || !requiredOnly {
			names = append(names, k.Name)
		}
	}
	return names
}

// addHiveSectionLine says what to add when AGENTS.md has no usable section.
func addHiveSectionLine() string {
	return "Add a " + hiveHeading + " section with: " + strings.Join(hiveKeyNames(true), ", ")
}

func knownHiveKey(name string) bool {
	for _, k := range hiveSettingKeys {
		if k.Name == name {
			return true
		}
	}
	return false
}

func retiredHiveKey(name string) bool { return slices.Contains(retiredHiveKeys, name) }

// shown makes text from AGENTS.md safe and short enough to display.
func shown(s string) string { return truncateRunes(sanitizeLine(s), hiveValueRunes) }

// branchAbsent is the checkBaseBranch problem for a well-formed name that is
// neither a local branch nor on origin; a write only warns about it.
const branchAbsent = "is not a local branch or on origin"

// branchInvalid is the checkBaseBranch problem for a name Git rejects; it is
// the only one that blocks. "could not be checked" (git failed to run) warns.
const branchInvalid = "is not a valid branch name"

// branchUnchecked starts the checkBaseBranch problem when git failed to run.
const branchUnchecked = "could not be checked: "

// checkBaseBranch returns why branch is not usable as the base branch, or "".
// A name that starts with "-" or holds "@{" is rejected without running git:
// the first would be read as an option and the second expands through the
// reflog. Otherwise git validates the name, then looks for it as a local
// branch and as a branch of origin.
func checkBaseBranch(root, branch string, git gitRunner) string {
	if strings.HasPrefix(branch, "-") || strings.Contains(branch, "@{") || sanitizeLine(branch) != branch {
		return branchInvalid
	}
	if _, err := git(root, "check-ref-format", "--branch", branch); err != nil {
		if gitAnswered(err) {
			return branchInvalid
		}
		return branchUnchecked + shown(err.Error())
	}
	for _, ref := range []string{"refs/heads/" + branch, "refs/remotes/origin/" + branch} {
		_, err := git(root, "show-ref", "--verify", "--quiet", ref)
		switch {
		case err == nil:
			return ""
		case !gitAnswered(err):
			return branchUnchecked + shown(err.Error())
		}
	}
	return branchAbsent
}

// hiveDeliveryValues are the Delivery values the section accepts; automatic
// and interactive are retiredDeliveryValues.
var hiveDeliveryValues = []string{"direct-base"}

// quotedList renders values as "a", "b", "c" for a message.
func quotedList(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = fmt.Sprintf("%q", v)
	}
	return strings.Join(quoted, ", ")
}

var (
	localDatePattern       = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	stalePrefixPattern     = regexp.MustCompile(`^STALE \d{4}-\d{2}-\d{2} \([^)]*\):\s*`)
	unverifiedFailPattern  = regexp.MustCompile(`\bunverified \d{4}-\d{2}-\d{2} \([^)]*\):\s*`)
	secretTokenSplitter    = regexp.MustCompile(`[\s|,;]+`)
	secretFlagKeyRegexp    = regexp.MustCompile(`(?i)(?:secret|token|password|passwd|pwd|api[_-]?key|apikey|credential|auth|bearer|private[_-]?key|client[_-]?secret)`)
	base64TokenRegexp      = regexp.MustCompile(`^[A-Za-z0-9+/]{20,}={0,2}$`)
	pathWordRegexp         = regexp.MustCompile(`^(?:[a-z0-9]{3,}|[A-Z][a-z]{2,})$`)
	knownSecretTokenRegexp = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|glpat-[A-Za-z0-9_-]{20,}|(?:AKIA|ASIA)[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{35}|xox[baprs]-[A-Za-z0-9-]{10,}|sk-(?:ant-|proj-|live-)?[A-Za-z0-9_-]{20,})\b|-----BEGIN (?:[A-Z0-9 ]+ )?PRIVATE KEY-----`)
)

// urlPassword returns the password of a URL's userinfo: the authority ends at
// the first / and the userinfo at its last @, so a password may hold @.
func urlPassword(tok string) string {
	_, rest, ok := strings.Cut(tok, "://")
	if !ok {
		return ""
	}
	authority, _, _ := strings.Cut(rest, "/")
	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return ""
	}
	_, password, _ := strings.Cut(authority[:at], ":")
	return password
}

// isLiteralSecretValue reports whether a URL password is written out rather
// than a placeholder such as $VAR or <password> or a short default word such
// as postgres: 12 or more characters of at least two character classes.
func isLiteralSecretValue(v string) bool {
	if len(v) < 12 || strings.HasPrefix(v, "$") || (strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) {
		return false
	}
	classes := 0
	for _, class := range []string{"abcdefghijklmnopqrstuvwxyz", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "0123456789"} {
		if strings.ContainsAny(v, class) {
			classes++
		}
	}
	if strings.IndexFunc(v, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) >= 0 {
		classes++
	}
	return classes >= 2
}

// isBase64Secret reports a base64 value whose / would otherwise split it into
// pieces too short to judge; a relative path has a lowercase word among its parts.
func isBase64Secret(tok string) bool {
	if !base64TokenRegexp.MatchString(tok) || !isMixedClassSecret(tok) {
		return false
	}
	for _, part := range strings.Split(tok, "/") {
		if pathWordRegexp.MatchString(part) {
			return false
		}
	}
	return true
}

func shannonEntropy(s string) float64 {
	if len(s) == 0 {
		return 0
	}
	counts := make(map[byte]int, 32)
	for i := 0; i < len(s); i++ {
		counts[s[i]]++
	}
	n := float64(len(s))
	var ent float64
	for _, c := range counts {
		p := float64(c) / n
		ent -= p * math.Log2(p)
	}
	return ent
}

func isMixedClassSecret(val string) bool {
	if len(val) < 20 {
		return false
	}
	var hasLower, hasUpper, hasDigit, hasSym bool
	for i := 0; i < len(val); i++ {
		b := val[i]
		switch {
		case b >= 'a' && b <= 'z':
			hasLower = true
		case b >= 'A' && b <= 'Z':
			hasUpper = true
		case b >= '0' && b <= '9':
			hasDigit = true
		default:
			hasSym = true
		}
	}
	classes := 0
	for _, has := range []bool{hasLower, hasUpper, hasDigit, hasSym} {
		if has {
			classes++
		}
	}
	return classes >= 3 && shannonEntropy(val) >= 3.3
}

func containsSecretToken(line string) bool {
	if knownSecretTokenRegexp.MatchString(line) {
		return true
	}
	for _, raw := range secretTokenSplitter.Split(line, -1) {
		tok := strings.Trim(raw, "'\"`()[]{}")
		if isLiteralSecretValue(urlPassword(tok)) {
			return true
		}
		if tok == "" || strings.HasPrefix(tok, "http://") || strings.HasPrefix(tok, "https://") ||
			strings.HasPrefix(tok, "engram:") || strings.HasPrefix(tok, "arn:") ||
			strings.HasPrefix(tok, "git@") || strings.HasPrefix(tok, "ssh://") ||
			strings.HasPrefix(tok, "op://") || strings.HasPrefix(tok, "/") ||
			strings.HasPrefix(tok, "~/") || strings.HasPrefix(tok, "./") {
			continue
		}
		if isBase64Secret(tok) {
			return true
		}
		if eq := strings.IndexByte(tok, '='); eq > 0 {
			k, v := tok[:eq], strings.Trim(tok[eq+1:], "'\"`")
			if v == "" || strings.HasPrefix(v, "$") || (strings.HasPrefix(v, "<") && strings.HasSuffix(v, ">")) {
				continue
			}
			if secretFlagKeyRegexp.MatchString(k) && len(v) >= 8 {
				return true
			}
			tok = v
		}
		for _, sub := range strings.FieldsFunc(tok, func(r rune) bool {
			return r == ':' || r == '/' || r == '@' || r == '.'
		}) {
			if isMixedClassSecret(sub) {
				return true
			}
		}
	}
	return false
}

func effectiveLocalEntryRunes(line string) int {
	rest := strings.TrimPrefix(strings.TrimSpace(line), "- ")
	rest = stalePrefixPattern.ReplaceAllString(rest, "")
	rest = unverifiedFailPattern.ReplaceAllString(rest, "unverified ")
	return utf8.RuneCountInString("- " + rest)
}

func localProjectFindings(root string, git gitRunner) []hiveFinding {
	var out []hiveFinding
	add := func(blocking bool, format string, a ...any) {
		out = append(out, hiveFinding{Text: fmt.Sprintf(format, a...), Blocking: blocking})
	}
	for _, rel := range []string{"HIVE.local.md", "_support/secrets", "_support/scripts"} {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if _, err := os.Stat(full); err != nil {
			continue
		}
		if _, err := git(root, "check-ignore", "-q", rel); err != nil && gitAnswered(err) {
			add(true, "%s: not ignored by Git; add it to .git/info/exclude", rel)
		}
	}

	secretsDir := filepath.Join(root, "_support", "secrets")
	if info, err := os.Stat(secretsDir); err == nil && info.IsDir() {
		if perm := info.Mode().Perm(); perm != 0o700 {
			add(true, "_support/secrets: permissions are %04o; expected 0700", perm)
		}
		if entries, err := os.ReadDir(secretsDir); err == nil {
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				name := e.Name()
				fpath := filepath.Join(secretsDir, name)
				if finfo, err := os.Stat(fpath); err == nil && finfo.Mode().IsRegular() {
					if name != "ACCOUNTS.md" && finfo.Mode().Perm() != 0o600 {
						add(true, "_support/secrets/%s: permissions are %04o; expected 0600", shown(name), finfo.Mode().Perm())
					}
				}
				if name == "ACCOUNTS.md" {
					if text, err := readLimited(fpath); err == nil {
						for i, line := range strings.Split(text, "\n") {
							if containsSecretToken(line) {
								add(true, "_support/secrets/ACCOUNTS.md: line %d contains a secret-like value", i+1)
							}
						}
					}
				}
			}
		}
	}

	localFile := filepath.Join(root, "HIVE.local.md")
	if text, err := readLimited(localFile); err == nil {
		totalEntries, staleEntries := 0, 0
		pastIntro := false
		for i, raw := range strings.Split(text, "\n") {
			line := strings.TrimRight(raw, "\r")
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				pastIntro = true
				continue
			}
			if !strings.HasPrefix(trimmed, "- ") {
				if containsSecretToken(trimmed) {
					add(true, "HIVE.local.md: line %d contains a secret-like value", i+1)
				}
				if pastIntro {
					add(true, "HIVE.local.md: line %d is not a '- ' entry", i+1)
				}
				continue
			}
			pastIntro = true
			totalEntries++
			rest := strings.TrimPrefix(trimmed, "- ")
			if strings.HasPrefix(rest, "STALE ") {
				staleEntries++
			}
			if effectiveLocalEntryRunes(trimmed) > 200 {
				add(true, "HIVE.local.md: line %d exceeds 200 characters", i+1)
			}
			if !localDatePattern.MatchString(trimmed) {
				add(true, "HIVE.local.md: line %d is missing a YYYY-MM-DD verification date", i+1)
			}
			if containsSecretToken(trimmed) {
				add(true, "HIVE.local.md: line %d contains a secret-like value", i+1)
			}
		}
		if totalEntries > 50 {
			if staleEntries > 0 {
				add(true, "HIVE.local.md: %d entries (> 50) with unpruned STALE entries", totalEntries)
			} else {
				add(false, "HIVE.local.md: %d entries (> 50 with no STALE entries); curate with audit-harness", totalEntries)
			}
		}
	}
	return out
}

// readLimited reads a regular file up to hiveFileLimit bytes.
func readLimited(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", os.ErrInvalid
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(data) > hiveFileLimit {
		data = data[:hiveFileLimit]
	}
	return string(data), nil
}
