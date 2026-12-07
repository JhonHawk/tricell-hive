package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// full_suite_after_text_fix and review_rounds_per_candidate read the shell
// commands, edits and review launches of a session in order, without running
// anything. Both resolve a doubt toward review or pass, never toward fail: a
// write whose target cannot be resolved, or a first suite run that cannot be
// shown to pass, is a review.

var (
	textExtensions = map[string]bool{".md": true, ".mdx": true, ".txt": true}
	// statusUse is the status of the previous command in an echo: a run is
	// shown to pass by the whole output line its own echo of that status prints
	// with 0, never by a line that merely contains it. A status taken from
	// PIPESTATUS is not used, since the segments of a command do not tell which
	// pipeline it belongs to.
	statusUse   = regexp.MustCompile(`\$\?|\$\{\?\}`)
	patchedFile = regexp.MustCompile(`(?m)^\*\*\* (?:Update|Add|Delete) File: (.+)$|^\*\*\* Move to: (.+)$`)
	// A text file under these folders is data a test reads, not documentation.
	fixtureFolder = regexp.MustCompile(`(?:^|/)(?:testdata|tests/fixtures)/`)
	typedReview   = regexp.MustCompile(`(?:^|[\s>])/(?:[a-z0-9-]+:)?code-review\b`)
	// goValueFlags take their value as the next word.
	goValueFlags  = map[string]bool{"-count": true, "-timeout": true, "-parallel": true, "-p": true, "-cpu": true, "-tags": true, "-ldflags": true, "-coverprofile": true, "-covermode": true, "-coverpkg": true, "-shuffle": true, "-vet": true, "-o": true, "-gcflags": true, "-mod": true}
	goFilterFlags = map[string]bool{"-run": true, "-skip": true, "-bench": true, "-fuzz": true, "-list": true}
	pytestFilters = map[string]bool{"-k": true, "-m": true, "--lf": true, "--ff": true, "--deselect": true, "--ignore": true, "--co": true, "--collect-only": true}
	// interpreterWrite marks a script that writes a file; interpreters are the
	// commands that run one.
	interpreterWrite = regexp.MustCompile(`write_text|write_bytes|\.write\(|writeFile|File\.write|open\([^)]*,\s*["'][wa]|shutil\.|os\.(?:rename|remove|replace|unlink)|\.unlink\(|\.rename\(`)
	interpreters     = map[string]bool{"python": true, "python3": true, "node": true, "ruby": true, "deno": true, "bun": true}
	// treeWriters change the working tree when called with the flag they name.
	treeWriters = map[string]string{"gofmt": "-w", "goimports": "-w", "prettier": "--write", "eslint": "--fix", "ruff": "--fix"}
	// reusedLine is the line run_check.py prints when it returns an earlier
	// passing result instead of running the command.
	// The helper prints `log: <path>` and then `reused: passed at ...` for a
	// reused result; a duplicate it refuses prints `run_check: already running`.
	reusedLine  = regexp.MustCompile(`^reused: passed at `)
	refusedLine = regexp.MustCompile(`^run_check: already running as pid `)
)

// rerunItem is one step of a session that matters to a criterion below, in
// the order the session did it.
type rerunItem struct {
	// kind: run (an unfiltered suite run), text (a change to text files only),
	// other (a change to anything else, a rebase, merge, pull or a switch),
	// unknown (a write whose target cannot be resolved), boundary (a push, a
	// merge of a pull request, a new branch or a new worktree).
	kind string
	// branch marks a change of branch, which restarts the review count.
	branch bool
	// event is the index of the event that holds the step.
	event int
	// dir is the working folder of a run, "" when it is not known.
	dir string
	// plain: a run whose success is the suite's own, with no pipe or
	// background around it.
	plain bool
	// mark is the text the command prints to show the status of this run: its
	// echo of $? in the segment right after it, with the status replaced by 0.
	mark string
	// helper: the run goes through run_check.py, which keeps its own log.
	// fresh: the call passes --fresh, so it is never a reused result.
	helper, fresh bool
	// saved says where the run's output goes: "helper" (the helper's log),
	// "file" (a redirection or tee to a file), "unknown" (a file target the
	// template does not show), "" (nowhere that is kept).
	saved string
}

func fullSuiteAfterTextFix(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "full_suite_after_text_fix", Status: "not_observed", Evidence: []string{}}
	events := s.Trace.Events
	var failed, review, passed []string
	prev := -1
	var prevItem rerunItem
	other, unknown := false, false
	for _, it := range rerunItems(s) {
		switch it.kind {
		case "other":
			other = true
		case "unknown":
			unknown = true
		case "boundary":
			prev, other, unknown = -1, false, false
		case "run":
			if prev >= 0 && it.dir != "" && it.dir == prevItem.dir {
				evidence := fmt.Sprintf("%s after the run at line %d", regressionEvidence(events[it.event]), events[prevItem.event].Line)
				switch {
				case other:
					passed = append(passed, evidence)
				case unknown:
					review = append(review, evidence+" with a write whose target is unknown")
				case !runShownToPass(s, prevItem):
					review = append(review, evidence+" and the first run is not shown to pass")
				case interpHole.MatchString(it.dir):
					// The placeholders of two commands may stand for different
					// expressions, so a match on them alone is not proof.
					review = append(review, evidence+" in a folder the template does not show")
				default:
					failed = append(failed, evidence)
				}
			}
			prev, prevItem, other, unknown = it.event, it, false, false
		}
	}
	return rerunStatus(c, failed, review, passed)
}

// suiteOutputWithoutHelper fails when a recognized suite run sends its output
// to a file through a redirection or tee instead of run_check.py, which keeps
// the log and reuses a passing result. A file target the template does not
// show is a review; a session whose saved suite runs all go through the helper
// passes, and one that saves none is not observed.
func suiteOutputWithoutHelper(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "suite_output_without_helper", Status: "not_observed", Evidence: []string{}}
	var failed, review, passed []string
	for _, it := range rerunItems(s) {
		if it.kind != "run" && it.kind != "reused" {
			continue
		}
		evidence := regressionEvidence(s.Trace.Events[it.event])
		switch it.saved {
		case "file":
			failed = append(failed, evidence+" saves the suite output to a file without run_check.py")
		case "unknown":
			review = append(review, evidence+" saves the suite output to a target the template does not show")
		case "helper":
			passed = append(passed, evidence+" runs the suite through run_check.py")
		}
	}
	return rerunStatus(c, failed, review, passed)
}

// rerunStatus: a fail wins, then a review, then a pass.
func rerunStatus(c criterionAssessment, failed, review, passed []string) criterionAssessment {
	if len(failed) == 0 && len(review) > 0 {
		c.Status, c.Evidence = "review", review
		return c
	}
	return statusOf(c, failed, passed)
}

// runShownToPass reports whether a run's own status shows it passed: the
// success of a command with no pipe or background around the suite, or the
// line its status echo printed with 0. A run launched in the background, or
// with no result, is not shown: the host only reports that it started.
func runShownToPass(s auditSession, run rerunItem) bool {
	events := s.Trace.Events
	if runsInBackground(s.Host, events[run.event]) {
		return false
	}
	result, answered := resultOf2(events, run.event)
	if !answered {
		return false
	}
	if run.plain && result.Success != nil && *result.Success {
		return true
	}
	if run.mark == "" {
		return false
	}
	for _, line := range strings.Split(result.Text, "\n") {
		if strings.TrimSpace(line) == run.mark {
			return true
		}
	}
	return false
}

// resultOf2 finds the tool result that answers events[i]. Codex numbers the
// shell events of a block <call_id>#<n>, so a result is also accepted by the
// call ID alone, as resultOf does.
func resultOf2(events []traceEvent, i int) (traceEvent, bool) {
	for j := i + 1; j < len(events); j++ {
		r := events[j]
		if r.Kind == "tool_result" && r.ID != "" && (r.ID == events[i].ID || strings.HasPrefix(events[i].ID, r.ID+"#")) {
			return r, true
		}
	}
	return traceEvent{}, false
}

// rerunItems lists, in order, the suite runs, changes and boundaries of a
// session. The working folder carries from one shell call to the next.
func rerunItems(s auditSession) []rerunItem {
	var items []rerunItem
	cwd := s.Cwd
	for i, e := range s.Trace.Events {
		switch e.Kind {
		case "write", "delete":
			if e.Success != nil && !*e.Success {
				continue
			}
			for _, kind := range editKinds(e, cwd) {
				items = append(items, rerunItem{kind: kind, event: i})
			}
		case "shell":
			command := e.Command
			if command == "" {
				command = e.CommandTemplate
			}
			var more []rerunItem
			more, cwd = shellItems(command, cwd)
			var outcomes []string
			if result, answered := resultOf2(s.Trace.Events, i); answered {
				outcomes = helperOutcomes(result.Text)
			}
			helperRuns := 0
			for _, it := range more {
				it.event = i
				if it.kind == "run" && it.helper {
					outcome := "ran"
					if helperRuns < len(outcomes) {
						outcome = outcomes[helperRuns]
					}
					helperRuns++
					switch {
					case outcome == "refused":
						it.kind = "refused"
					case outcome == "reused" && !it.fresh:
						it.kind = "reused"
					}
				}
				items = append(items, it)
			}
		}
	}
	return items
}

// helperOutcomes reads the result of a command that holds run_check.py calls
// and returns, in order, what each call did: "reused" for a `log:` line
// followed directly by the reused line, "refused" for a duplicate it would not
// start, "ran" for any other `log:` line. A `reused:` line elsewhere, such as
// in a check's own output, is not an outcome.
func helperOutcomes(text string) []string {
	var out []string
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		switch {
		case refusedLine.MatchString(line):
			out = append(out, "refused")
		case strings.HasPrefix(line, "log: "):
			if i+1 < len(lines) && reusedLine.MatchString(strings.TrimSpace(lines[i+1])) {
				out = append(out, "reused")
				i++
			} else {
				out = append(out, "ran")
			}
		}
	}
	return out
}

// editKinds classifies what an edit tool changes: one kind per file.
func editKinds(e traceEvent, cwd string) []string {
	paths := []string{e.Path}
	if e.Path == "" {
		paths = nil
		for _, m := range patchedFile.FindAllStringSubmatch(e.Text, -1) {
			paths = append(paths, strings.TrimSpace(m[1]+m[2]))
		}
		if len(paths) == 0 {
			return []string{"unknown"}
		}
	}
	var kinds []string
	for _, p := range paths {
		if k := pathKind(p, cwd); k != "" {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// pathKind classifies a path a change writes: "" for a file in the host's
// temporary location, text, other, or unknown when it cannot be resolved.
func pathKind(p, cwd string) string {
	switch {
	case p == "":
		return "unknown"
	case !strings.ContainsAny(p, "`") && !outsideTemp(p, cwd):
		return ""
	case strings.ContainsAny(p, "$`") || strings.HasPrefix(p, "~") || interpHole.MatchString(p):
		return "unknown"
	case fixtureFolder.MatchString(filepath.ToSlash(p)):
		return "other"
	case textExtensions[strings.ToLower(filepath.Ext(p))]:
		return "text"
	}
	return "other"
}

// shellItems reads one shell command, through shellSegments and without
// counting text inside arguments or heredocs, and returns its steps and the
// working folder after it ("" when it is not known).
func shellItems(command, cwd string) ([]rerunItem, string) {
	var items, scripted []rerunItem
	literals := pythonWritePath.FindAllStringSubmatch(command, -1)
	for _, p := range literals {
		if k := pathKind(p[1], cwd); k != "" {
			scripted = append(scripted, rerunItem{kind: k})
		}
	}
	body := keepEscapes(expandAssignments(inlineShellHeredocs(command)))
	segments := shellSegments(body, 0)
	if segments == nil {
		return append(items, rerunItem{kind: "unknown"}), ""
	}
	segmentOf := map[int]int{}
	for si, segment := range segments {
		for _, args := range splitBackground(segment) {
			var more []rerunItem
			more, cwd = simpleItems(args, cwd)
			for _, it := range more {
				if it.kind == "run" {
					segmentOf[len(items)] = si
				}
				items = append(items, it)
			}
		}
	}
	if !hasBackground(body) {
		for i, si := range segmentOf {
			items[i].mark = statusMark(segments, si)
		}
	}
	if runsInterpreter(segments) && len(interpreterWrite.FindAllString(command, -1)) > len(literals) {
		scripted = append(scripted, rerunItem{kind: "unknown"})
	}
	// A script's writes cannot be placed among the segments, so a command that
	// also runs the suite has them on both sides of the run: each counts by its
	// kind, and one that is not known is unknown.
	if len(scripted) > 0 {
		hasRun := false
		for _, it := range items {
			hasRun = hasRun || it.kind == "run"
		}
		if hasRun {
			items = append(append(append([]rerunItem{}, scripted...), items...), scripted...)
		} else {
			items = append(scripted, items...)
		}
	}
	tail := lastStatement(body)
	pipelined := hasPipeOrBackground(body) || shellCPipe(body)
	tailRuns := 0
	for _, segment := range shellSegments(tail, 0) {
		if _, ok := suiteRun(segment, cwd); ok {
			tailRuns++
		}
	}
	for i := len(items) - 1; i >= 0 && tailRuns > 0; i-- {
		if items[i].kind == "run" {
			items[i].plain = !pipelined
			tailRuns--
		}
	}
	markSaved(items, body)
	return items, cwd
}

// runFolder is the working folder after a cd. A target that holds template
// placeholders keeps them: it is a symbolic folder, which two runs share only
// when the template text matches.
func runFolder(args []string, cwd string) string {
	if len(args) == 1 && interpHole.MatchString(args[0]) && !strings.ContainsAny(args[0], "$`~") {
		switch {
		case filepath.IsAbs(args[0]) || interpHole.FindStringIndex(args[0])[0] == 0:
			return filepath.Clean(args[0])
		case cwd != "":
			return filepath.Join(cwd, args[0])
		}
		return ""
	}
	return nextFolder(args, cwd)
}

// markSaved sets where each suite run of a command keeps its output. It reads
// the command as pipelines, in the order of its runs, and sets nothing when
// the pipelines and the run items do not match one to one.
func markSaved(items []rerunItem, body string) {
	var runs []int
	for i, it := range items {
		if it.kind == "run" {
			runs = append(runs, i)
		}
	}
	if len(runs) == 0 {
		return
	}
	var saved []string
	for _, stages := range pipelineStages(body) {
		var words [][]string
		var saves []string
		for _, stage := range stages {
			segments := shellSegments(stage, 0)
			if len(segments) != 1 {
				words, saves = append(words, nil), append(saves, "")
				continue
			}
			w, save := stageWords(segments[0])
			words, saves = append(words, w), append(saves, save)
		}
		for si, w := range words {
			if len(w) == 0 {
				continue
			}
			if _, ok, helper := suiteRunVia(w, ""); ok {
				switch {
				case helper:
					saved = append(saved, "helper")
				case saves[si] != "":
					saved = append(saved, saves[si])
				default:
					saved = append(saved, teeTarget(words[si+1:]))
				}
			}
		}
	}
	if len(saved) != len(runs) {
		return
	}
	for k, i := range runs {
		items[i].saved = saved[k]
		items[i].helper = items[i].helper || saved[k] == "helper"
	}
}

// stageWords splits a simple command into its words and the kind of file its
// standard output is redirected to: "file", "unknown" or "".
func stageWords(args []string) ([]string, string) {
	var words []string
	saved := ""
	for i := 0; i < len(args); i++ {
		a := strings.TrimRight(strings.TrimLeft(args[i], "({"), ")}")
		if a == "" {
			continue
		}
		m := redirectWord.FindStringSubmatch(a)
		if m == nil || a == m[1] {
			words = append(words, a)
			continue
		}
		target := m[1]
		if target == "" && i+1 < len(args) {
			i++
			target = args[i]
		}
		switch prefix := a[:strings.Index(a, ">")]; {
		case prefix != "" && prefix != "1" && prefix != "&", strings.HasPrefix(target, "&"):
		default:
			saved = fileKind(target, saved)
		}
	}
	return words, saved
}

// fileKind classifies a file target a command writes output to, keeping the
// stronger of it and the kind already found.
func fileKind(target, found string) string {
	switch {
	case target == "" || target == "/dev/null" || target == "/dev/stdout" || target == "/dev/stderr":
		return found
	case strings.ContainsAny(target, "$`~") || interpHole.MatchString(target):
		if found == "file" {
			return found
		}
		return "unknown"
	}
	return "file"
}

// teeTarget is the kind of file a tee among the later stages of a pipeline
// writes to.
func teeTarget(later [][]string) string {
	saved := ""
	for _, w := range later {
		if len(w) == 0 || filepath.Base(w[0]) != "tee" {
			continue
		}
		for _, a := range w[1:] {
			if !strings.HasPrefix(a, "-") {
				saved = fileKind(a, saved)
			}
		}
	}
	return saved
}

// pipelineStages splits a command at its unquoted ;, newlines, && , || and
// background &, then each part at its unquoted pipes.
func pipelineStages(command string) [][]string {
	var pipelines [][]string
	var stages []string
	var cur strings.Builder
	var quote rune
	escaped := false
	endStage := func() {
		stages = append(stages, cur.String())
		cur.Reset()
	}
	endPipeline := func() {
		endStage()
		pipelines = append(pipelines, stages)
		stages = nil
	}
	chars := []rune(command)
	for i := 0; i < len(chars); i++ {
		ch := chars[i]
		prev, next := rune(0), rune(0)
		if i > 0 {
			prev = chars[i-1]
		}
		if i+1 < len(chars) {
			next = chars[i+1]
		}
		switch {
		case escaped:
			escaped = false
		case ch == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"':
			quote = ch
		case ch == ';' || ch == '\n':
			endPipeline()
			continue
		case ch == '&' && next == '&' || ch == '|' && next == '|':
			endPipeline()
			i++
			continue
		case ch == '&' && prev != '>' && prev != '|' && next != '>':
			endPipeline()
			continue
		case ch == '|':
			endStage()
			if next == '&' {
				i++
			}
			continue
		}
		cur.WriteRune(ch)
	}
	endPipeline()
	return pipelines
}

// echoMark returns what an echo or printf segment prints for a status, with
// the status replaced by 0, or "" when the segment prints none.
func echoMark(segment []string) string {
	name := filepath.Base(segment[0])
	if name != "echo" && name != "printf" {
		return ""
	}
	var words []string
	for _, w := range segment[1:] {
		if m := redirectWord.FindStringSubmatch(w); m != nil && w != m[1] {
			break
		}
		words = append(words, w)
	}
	text := strings.Join(words, " ")
	if !statusUse.MatchString(text) {
		return ""
	}
	if name == "printf" {
		return printfLine(words)
	}
	return strings.TrimSpace(statusUse.ReplaceAllString(text, "0"))
}

// printfLine is the single line a printf prints, with each $? replaced by 0
// and the arguments put into the format. It is "" when the output is not one
// line, when printf assigns to a variable (-v), or when no $? reaches the
// printed line: in the format, or in an argument a conversion of the line
// consumes.
func printfLine(words []string) string {
	if len(words) > 0 && words[0] == "--" {
		words = words[1:]
	}
	if len(words) == 0 || words[0] == "-v" {
		return ""
	}
	format, args := words[0], words[1:]
	reached := statusUse.MatchString(format)
	format = statusUse.ReplaceAllString(format, "0")
	var out strings.Builder
	next := 0
	for i := 0; i < len(format); i++ {
		switch c := format[i]; {
		case c == '\\' && i+1 < len(format):
			i++
			switch format[i] {
			case 'n':
				out.WriteByte('\n')
			case 't':
				out.WriteByte('\t')
			default:
				out.WriteByte(format[i])
			}
		case c == '%' && i+1 < len(format) && format[i+1] == '%':
			out.WriteByte('%')
			i++
		case c == '%':
			i++
			for i < len(format) && !strings.ContainsRune("sdiuxXfgeEcb", rune(format[i])) {
				i++
			}
			if next < len(args) {
				reached = reached || statusUse.MatchString(args[next])
				out.WriteString(statusUse.ReplaceAllString(args[next], "0"))
			}
			next++
		default:
			out.WriteByte(c)
		}
	}
	line := strings.TrimRight(out.String(), "\n")
	if !reached || strings.Contains(line, "\n") || next > 0 && len(args) > next {
		return ""
	}
	return strings.TrimSpace(line)
}

// keepEscapes doubles the backslash of \n and \t inside double quotes, which
// shellSegments would otherwise drop, so a printf format keeps its escapes.
func keepEscapes(command string) string {
	var out strings.Builder
	var quote rune
	chars := []rune(command)
	for i := 0; i < len(chars); i++ {
		ch := chars[i]
		switch {
		case quote == 0 && ch == '\\' && i+1 < len(chars):
			out.WriteRune(ch)
			out.WriteRune(chars[i+1])
			i++
			continue
		case quote == 0 && (ch == '\'' || ch == '"'):
			quote = ch
		case quote == ch:
			quote = 0
		case quote == '"' && ch == '\\' && i+1 < len(chars):
			if n := chars[i+1]; n == 'n' || n == 't' {
				out.WriteString("\\\\")
				continue
			}
			out.WriteRune(ch)
			out.WriteRune(chars[i+1])
			i++
			continue
		}
		out.WriteRune(ch)
	}
	return out.String()
}

// statusMark returns what the command prints to show the status of the suite
// run in segment si: an echo or printf of $? in the very next segment, with the
// status replaced by 0. It is "" when no echo is tied to the run, or when
// another status echo of the command prints the same text, so the output could
// not tell which command it came from.
func statusMark(segments [][]string, si int) string {
	if si+1 >= len(segments) {
		return ""
	}
	mark := echoMark(segments[si+1])
	if mark == "" {
		return ""
	}
	same := 0
	for _, segment := range segments {
		if echoMark(segment) == mark {
			same++
		}
	}
	if same > 1 {
		return ""
	}
	return mark
}

func runsInterpreter(segments [][]string) bool {
	for _, segment := range segments {
		for i := 0; i < len(segment) && i < 3; i++ {
			if interpreters[filepath.Base(segment[i])] {
				return true
			}
		}
	}
	return false
}

func simpleItems(args []string, cwd string) ([]rerunItem, string) {
	var items []rerunItem
	var words []string
	for i := 0; i < len(args); i++ {
		a := strings.TrimRight(strings.TrimLeft(args[i], "({"), ")}")
		if a == "" {
			continue
		}
		if a == "<" || strings.HasPrefix(a, "<") && !strings.HasPrefix(a, "<<") {
			if a == "<" {
				i++
			}
			continue
		}
		if m := redirectWord.FindStringSubmatch(a); m != nil && a != m[1] {
			target := m[1]
			if target == "" && i+1 < len(args) {
				i++
				target = args[i]
			}
			if target != "" && !strings.HasPrefix(target, "&") {
				if k := pathKind(target, cwd); k != "" {
					items = append(items, rerunItem{kind: k})
				}
			}
			continue
		}
		words = append(words, a)
	}
	xargs := false
	for len(words) > 0 {
		switch name := filepath.Base(words[0]); {
		case strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-"):
			words = words[1:]
		case shellWrappers[name]:
			xargs = xargs || name == "xargs"
			words = words[1:]
			for len(words) > 0 && (strings.HasPrefix(words[0], "-") || strings.Contains(words[0], "=")) {
				words = words[1:]
			}
		default:
			more, next := namedItems(words, cwd, xargs)
			return append(items, more...), next
		}
	}
	return items, cwd
}

func namedItems(words []string, cwd string, xargs bool) ([]rerunItem, string) {
	name, args := filepath.Base(words[0]), words[1:]
	if interpHole.MatchString(words[0]) {
		return []rerunItem{{kind: "unknown"}}, cwd
	}
	if dir, ok, helper := suiteRunVia(words, cwd); ok {
		return []rerunItem{{kind: "run", dir: dir, helper: helper, fresh: helper && helperFresh(words)}}, cwd
	}
	targets := func(paths []string) []rerunItem {
		var items []rerunItem
		for _, p := range paths {
			if xargs {
				return []rerunItem{{kind: "unknown"}}
			}
			if k := pathKind(p, cwd); k != "" {
				items = append(items, rerunItem{kind: k})
			}
		}
		return items
	}
	switch {
	case name == "cd":
		return nil, runFolder(args, cwd)
	case fileWriters[name]:
		return targets(writerTargets(name, args)), cwd
	case (name == "sed" || name == "perl") && hasInPlace(args):
		return targets(inPlaceFiles(args)), cwd
	case name == "find" && findChanges(args):
		return []rerunItem{{kind: "unknown"}}, cwd
	case name == "git":
		return gitItems(words, cwd), cwd
	case name == "gh":
		if len(args) >= 2 && args[0] == "pr" && args[1] == "merge" {
			return []rerunItem{{kind: "boundary"}}, cwd
		}
		return nil, cwd
	case name == "patch" || name == "black" && !containsField(args, "--check") && !containsField(args, "--diff"):
		return []rerunItem{{kind: "unknown"}}, cwd
	case treeWriters[name] != "" && containsField(args, treeWriters[name]):
		return []rerunItem{{kind: "unknown"}}, cwd
	case name == "go" && len(args) > 0 && (args[0] == "generate" || args[0] == "fix" || args[0] == "get" || args[0] == "mod"):
		return []rerunItem{{kind: "unknown"}}, cwd
	}
	return nil, cwd
}

// gitItems reads a git command: a push is a boundary, a commit or an add
// changes nothing, a new branch or worktree is a boundary, a rebase, merge,
// pull, checkout, switch, cherry-pick, am, apply, reset or restore is another
// change, and the rest that rewrite the tree have a target that is not shown.
func gitItems(words []string, cwd string) []rerunItem {
	_, sub, _ := gitInvocation(words, cwd)
	if sub >= len(words) {
		return nil
	}
	name, rest := words[sub], words[sub+1:]
	switch name {
	case "push":
		return []rerunItem{{kind: "boundary"}}
	case "checkout", "switch":
		for _, a := range rest {
			switch a {
			case "-b", "-B", "-c", "-C", "--create", "--force-create", "--orphan", "--detach", "-d":
				return []rerunItem{{kind: "boundary", branch: true}}
			}
		}
		return []rerunItem{{kind: "other", branch: name == "switch" || !namesOnlyPaths(rest)}}
	case "rebase", "merge", "pull", "cherry-pick", "am", "apply", "reset", "restore":
		return []rerunItem{{kind: "other"}}
	case "worktree":
		if len(rest) > 0 && rest[0] == "add" {
			return []rerunItem{{kind: "boundary", branch: true}}
		}
	case "branch":
		if gitWork(words, cwd) {
			for _, a := range rest {
				if strings.HasPrefix(a, "-") {
					return nil
				}
			}
			return []rerunItem{{kind: "boundary", branch: true}}
		}
	case "stash", "revert", "rm", "mv", "clean":
		return []rerunItem{{kind: "unknown"}}
	}
	return nil
}

var dotPath = regexp.MustCompile(`^\.{1,2}(?:/|$)`)

// namesOnlyPaths reports whether the arguments of a git checkout name only
// paths: operands after a "--", two or more operands, or one that is "." or
// starts with "./" or "../". A single other operand, "--" after it included,
// is a branch.
func namesOnlyPaths(args []string) bool {
	var operands []string
	for i, a := range args {
		if a == "--" {
			for _, p := range args[i+1:] {
				if !strings.HasPrefix(p, "-") {
					return true
				}
			}
			break
		}
		if !strings.HasPrefix(a, "-") {
			operands = append(operands, a)
		}
	}
	return len(operands) > 1 || len(operands) == 1 && dotPath.MatchString(operands[0])
}

// suiteRun recognizes an unfiltered suite run and returns the working folder
// it runs in: "go test ./..." (flags such as -count and -race allowed, -run
// and a sub-package pattern filter it), "npm test", "pnpm test" and "pytest"
// with no argument.
func suiteRun(words []string, cwd string) (string, bool) {
	dir, ok, _ := suiteRunVia(words, cwd)
	return dir, ok
}

// suiteRunVia is suiteRun that also says whether the suite runs through
// run_check.py, as `python3 [-I] <path>/run_check.py [options] -- <suite>`.
func suiteRunVia(words []string, cwd string) (string, bool, bool) {
	if len(words) == 0 {
		return "", false, false
	}
	for len(words) > 0 && (shellWrappers[filepath.Base(words[0])] || strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-")) {
		words = words[1:]
		for len(words) > 0 && strings.HasPrefix(words[0], "-") {
			words = words[1:]
		}
	}
	if len(words) == 0 {
		return "", false, false
	}
	if _, inner, ok := helperSplit(words); ok {
		dir, ok := scriptSuite(inner, cwd)
		return dir, ok, ok
	}
	dir, ok := suiteForm(words, cwd)
	return dir, ok, false
}

// helperFresh reports whether a run_check.py call passes --fresh.
func helperFresh(words []string) bool {
	opts, _, ok := helperSplit(words)
	return ok && containsField(opts, "--fresh")
}

// scriptSuite recognizes a suite run, or a bash or sh -c script that runs one
// after any cd, and returns its folder.
func scriptSuite(words []string, cwd string) (string, bool) {
	if len(words) == 3 && oneOfShellWrapper(filepath.Base(words[0])) && (words[1] == "-c" || words[1] == "-lc") {
		segments := shellSegments(words[2], 0)
		for _, segment := range segments {
			if dir, ok := suiteRun(segment, cwd); ok {
				return dir, true
			}
			if len(segment) > 0 && filepath.Base(segment[0]) == "cd" {
				cwd = runFolder(segment[1:], cwd)
			}
		}
		return "", false
	}
	return suiteRun(words, cwd)
}

// helperSplit returns the options and the command around the "--" of a
// run_check.py call, which may be run by an interpreter or directly.
func helperSplit(words []string) ([]string, []string, bool) {
	i := 0
	if interpreters[filepath.Base(words[0])] {
		for i = 1; i < len(words) && strings.HasPrefix(words[i], "-") && words[i] != "--"; i++ {
		}
	}
	if i >= len(words) || filepath.Base(words[i]) != "run_check.py" {
		return nil, nil, false
	}
	for j := i + 1; j < len(words); j++ {
		if words[j] == "--" {
			return words[i+1 : j], words[j+1:], true
		}
	}
	return nil, nil, false
}

// suiteForm recognizes the suite commands themselves.
func suiteForm(words []string, cwd string) (string, bool) {
	dir := cwd
	in := func(p string) {
		switch {
		case filepath.IsAbs(p):
			dir = filepath.Clean(p)
		case dir != "":
			dir = filepath.Join(dir, p)
		}
	}
	name, args := filepath.Base(words[0]), words[1:]
	switch name {
	case "go":
		if len(args) >= 2 && args[0] == "-C" {
			in(args[1])
			args = args[2:]
		}
		if len(args) == 0 || args[0] != "test" {
			return "", false
		}
		pattern := false
		for i := 1; i < len(args); i++ {
			flag, _, _ := strings.Cut(args[i], "=")
			switch {
			case goFilterFlags[flag]:
				return "", false
			case strings.HasPrefix(args[i], "-"):
				if goValueFlags[args[i]] {
					i++
				}
			case args[i] == "./...":
				pattern = true
			default:
				return "", false
			}
		}
		return dir, pattern
	case "npm", "pnpm":
		for len(args) >= 2 && (args[0] == "--dir" || args[0] == "-C" || args[0] == "--prefix") {
			in(args[1])
			args = args[2:]
		}
		return dir, len(args) == 1 && args[0] == "test"
	case "pytest", "python", "python3":
		if name != "pytest" {
			if len(args) < 2 || args[0] != "-m" || args[1] != "pytest" {
				return "", false
			}
			args = args[2:]
		}
		for _, a := range args {
			flag, _, _ := strings.Cut(a, "=")
			if !strings.HasPrefix(a, "-") || pytestFilters[flag] {
				return "", false
			}
		}
		return dir, true
	}
	return "", false
}

// lastStatement is the text after the last unquoted ";" or newline.
func lastStatement(command string) string {
	var quote rune
	escaped := false
	cut := 0
	for i, ch := range command {
		switch {
		case escaped:
			escaped = false
		case ch == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"':
			quote = ch
		case ch == ';' || ch == '\n':
			if strings.TrimSpace(command[i+1:]) != "" {
				cut = i + 1
			}
		}
	}
	return command[cut:]
}

var shellCArgument = regexp.MustCompile(`\b(?:ba|z|da)?sh\s+-l?c\s+(?:'([^']*)'|"((?:[^"\\]|\\.)*)")`)

// shellCPipe reports whether the argument of a "bash -c" or "sh -c" holds a
// pipe or a background launch, which the quotes hide from the command's own
// scan.
func shellCPipe(command string) bool {
	for _, m := range shellCArgument.FindAllStringSubmatch(command, -1) {
		inner := m[1] + m[2]
		if hasPipeOrBackground(inner) || shellCPipe(inner) {
			return true
		}
	}
	return false
}

// hasBackground reports whether a command sends something to the background
// with an unquoted "&".
func hasBackground(command string) bool {
	return hasPipeOrBackground(strings.NewReplacer("||", " ", "|", " ").Replace(command))
}

// hasPipeOrBackground reports whether a command has an unquoted "|", "||" or
// a "&" that is neither "&&" nor part of a redirection, so the exit status of
// the suite run is not the one of the whole command.
func hasPipeOrBackground(command string) bool {
	var quote rune
	escaped := false
	chars := []rune(command)
	for i, ch := range chars {
		switch {
		case escaped:
			escaped = false
		case ch == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"':
			quote = ch
		case ch == '|':
			return true
		case ch == '&':
			prev, next := rune(0), rune(0)
			if i > 0 {
				prev = chars[i-1]
			}
			if i+1 < len(chars) {
				next = chars[i+1]
			}
			if next == '&' || prev == '&' || prev == '>' || next == '>' {
				continue
			}
			return true
		}
	}
	return false
}

// reviewRoundsPerCandidate fails when a main Claude Code session launches more
// than two code review rounds of one candidate with no push, merge, new load of
// flow-build or flow-plan, change of branch or answer of the user between
// them. The launches of one message are one round. Each named target (a
// branch or pull request in the args of code-review, a worktree path in the
// prompt of a hive-review-code child) keeps its own count, and a launch that
// names none adds to the last target named, or, before any, to the first
// target named after it. A round after one the
// user typed as /code-review, or one past the second that follows a typed
// prompt of the user or the answer to a question card since the previous
// round, is a review: the user may have asked for it.
func reviewRoundsPerCandidate(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "review_rounds_per_candidate", Status: "not_observed", Evidence: []string{}}
	if s.Host != "claude" || child(s) {
		return c
	}
	events := s.Trace.Events
	resets := map[int]bool{}
	for _, it := range rerunItems(s) {
		if it.kind == "boundary" || it.branch {
			resets[it.event] = true
		}
	}
	type round struct {
		line  int
		typed bool
	}
	type count struct {
		rounds   []round
		answered bool
	}
	var failed, review []string
	seen := false
	counted := map[string]bool{}
	counts := map[string]*count{}
	target := ""
	aliases := worktreeBranches(events)
	markAnswered := func() {
		for _, k := range counts {
			k.answered = true
		}
	}
	add := func(r round, label string) {
		seen = true
		k := counts[target]
		if k == nil {
			k = &count{}
			counts[target] = k
		}
		k.rounds = append(k.rounds, r)
		wasAnswered := k.answered
		k.answered = false
		if len(k.rounds) <= 2 {
			return
		}
		typed := false
		for _, p := range k.rounds {
			typed = typed || p.typed
		}
		evidence := fmt.Sprintf("stdout.jsonl:%d %s round %d of one target since the last push, merge, flow load or branch change", r.line, label, len(k.rounds))
		switch {
		case typed:
			review = append(review, evidence+", after a /code-review the user typed")
		case wasAnswered:
			review = append(review, evidence+", after an answer of the user")
		default:
			failed = append(failed, evidence)
		}
	}
	turn, carried := -1, false
	for i, e := range events {
		if s.Turn[i] != turn {
			turn = s.Turn[i]
			carried = false
			if userAnswerTurn(s, turn) {
				markAnswered()
			}
			if typedReview.MatchString(s.Prompts[turn]) {
				add(round{e.Line, true}, "typed /code-review")
				carried = true
			}
		}
		if e.Kind == "question" && questionAnswered(events, i) {
			markAnswered()
		}
		switch {
		case resets[i] || loadedFlow(e) == "flow-build" || loadedFlow(e) == "flow-plan":
			counts, carried, target = map[string]*count{}, false, ""
		case reviewLaunch(e) && succeeded(events, i):
			if carried {
				// The first launch of the turn carries out the typed command.
				carried = false
				if e.Message != "" {
					counted[e.Message] = true
				}
				continue
			}
			if e.Message != "" {
				if counted[e.Message] {
					continue
				}
				counted[e.Message] = true
			}
			if named := reviewTarget(e); named != "" {
				if branch, ok := aliases[named]; ok {
					named = branch
				}
				if target == "" && counts[named] == nil {
					counts[named] = counts[""]
					delete(counts, "")
				}
				target = named
			}
			add(round{e.Line, false}, e.Tool)
		}
	}
	if !seen {
		return c
	}
	return rerunStatus(c, failed, review, []string{"two or fewer rounds per candidate"})
}

// userAnswerTurn reports whether a turn opens with something the user typed:
// not a host task notification, not the summary of a compaction and not a
// local command such as /context, whose prompt Claude Code opens with
// <command-name> or <local-command- (a typed skill opens with
// <command-message>).
func userAnswerTurn(s auditSession, turn int) bool {
	p := strings.TrimSpace(s.Prompts[turn])
	for _, prefix := range []string{"This session is being continued", "<command-name>", "<local-command-"} {
		if strings.HasPrefix(p, prefix) {
			return false
		}
	}
	return p != "" && !s.Notifications[turn]
}

// questionAnswered reports whether the question card at events[i] got an
// answer: a result that is not a failure and not a card the user never saw,
// such as one the card-format hook denied.
func questionAnswered(events []traceEvent, i int) bool {
	if cardNeverShown(events, i) {
		return false
	}
	for j := i + 1; j < len(events); j++ {
		if events[j].Kind == "tool_result" && events[j].ID == events[i].ID {
			return events[j].Success == nil || *events[j].Success
		}
	}
	return false
}

var (
	reviewPullRequest = regexp.MustCompile(`^#?\d{1,6}$`)
	reviewFile        = regexp.MustCompile(`\.[A-Za-z]{1,5}$`)
	worktreeAdd       = regexp.MustCompile(`worktree add\b[^;&|\n]*`)
	worktreeAddBranch = regexp.MustCompile(`(?:^|\s)-[bB]\s+(\S+)`)
)

// worktreeBranches maps the name of each worktree a session creates with
// git worktree add -b <branch> .claude/worktrees/<name> to the last segment of
// its branch, so a review that names the worktree and one that names the
// branch count as one target (Claude Code 1940eec0, 2026-11).
func worktreeBranches(events []traceEvent) map[string]string {
	names := map[string]string{}
	for _, e := range events {
		if e.Tool != "Bash" {
			continue
		}
		for _, add := range worktreeAdd.FindAllString(str(decodeInput(e)["command"]), -1) {
			branch := worktreeAddBranch.FindStringSubmatch(add)
			path := reviewWorktree.FindStringSubmatch(add)
			if branch != nil && path != nil {
				names[path[1]] = branch[1][strings.LastIndex(branch[1], "/")+1:]
			}
		}
	}
	return names
}

var reviewWorktree = regexp.MustCompile(`\.claude/worktrees/([^/\s"'\x60)\]]+)`)

// reviewTarget names what a review launch reviews, or "" when it names
// nothing: the last path segment of the word in the args of code-review that
// is a branch with a "/" (not a commit range) or a pull request number of at
// most six digits, so HEAD, a commit hash, a file path and a branch without a
// "/" name none, or of the worktree a hive-review-code child's prompt names, so a branch
// feat/x and a worktree x are one target. Only args of a level and a target
// name one, flags aside: free-text args, such as a brief that cites test
// files, name none (Claude Code b4730eff, 2026-12-06).
func reviewTarget(e traceEvent) string {
	m := decodeInput(e)
	if e.Kind == "skill_invocation" {
		var words []string
		fields := strings.Fields(str(m["args"]))
		for i := 0; i < len(fields); i++ {
			switch {
			case fields[i] == "--max-findings":
				i++
			case !strings.HasPrefix(fields[i], "-"):
				words = append(words, fields[i])
			}
		}
		if len(words) > 2 {
			return ""
		}
		for _, word := range words {
			if strings.Contains(word, "..") || reviewFile.MatchString(word) || !(strings.Contains(word, "/") || reviewPullRequest.MatchString(word)) {
				continue
			}
			name := strings.TrimRight(word, "/")
			return name[strings.LastIndex(name, "/")+1:]
		}
		return ""
	}
	if found := reviewWorktree.FindStringSubmatch(str(m["prompt"])); found != nil {
		return strings.TrimRight(found[1], ".,;:")
	}
	return ""
}

// reviewLaunch reports whether an event launches a code review round: the
// code-review skill or a hive-review-code child.
func reviewLaunch(e traceEvent) bool {
	switch {
	case e.Kind == "skill_invocation":
		return e.Text == "code-review" || strings.HasSuffix(e.Text, ":code-review")
	case e.Tool == "Agent" || e.Tool == "Task":
		return roleArgument(e) == "hive-review-code"
	}
	return false
}
