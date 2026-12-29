package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// waitLoopWord marks a script that may carry a shell loop.
	waitLoopWord = regexp.MustCompile(`\b(?:while|until|for)\b`)
	// nestedSleep is a sleep inside a quoted script, such as bash -c or ssh.
	nestedSleep = regexp.MustCompile(`(?:^|[\s;&|({])(?:\S*/)?sleep(?:\s|$)`)
	// Ways a script sets a clock or a counter. The forms that assign from an
	// expression count only when the expression reads the variable itself, the
	// clock or $SECONDS.
	clockAssignments   = regexp.MustCompile("^(\\w+)=(?:\\$\\(date\\s+\\+%s|[\"']?\\$\\{?SECONDS\\b)")
	stepAssignments    = regexp.MustCompile(`^\(\(\s*(?:(?:\+\+|--)(\w+)|(\w+)\s*(?:\+\+|--|[-+*/]=))`)
	exprAssignments    = []*regexp.Regexp{regexp.MustCompile(`^(\w+)=\$\(\((.*)`), regexp.MustCompile(`^(\w+)=\$\(expr\s(.*)`), regexp.MustCompile(`^\(\(\s*(\w+)\s*=([^=].*)`)}
	letAssignment      = regexp.MustCompile("^let\\s+[\"']?(?:\\+\\+|--)?(\\w+)(.*)")
	cStyleVariable     = regexp.MustCompile(`^\(\((\w+)`)
	elapsedOperand     = regexp.MustCompile(`\$\{?SECONDS\b|date \+%s`)
	elapsedBareOperand = regexp.MustCompile(`\bSECONDS\b`)
	// waitKeywords precede a command inside a compound command.
	waitKeywords = map[string]bool{"do": true, "then": true, "else": true, "elif": true, "if": true, "while": true, "until": true, "!": true, "{": true}
)

// runsInBackground reports whether a shell call was launched so the host does
// not wait for it: Claude Code's run_in_background, Grok's block_until_ms of 0.
func runsInBackground(host string, e traceEvent) bool {
	in := decodeInput(e)
	switch host {
	case "claude":
		background, _ := in["run_in_background"].(bool)
		return background
	case "grok":
		ms, ok := in["block_until_ms"].(float64)
		return ok && ms == 0
	}
	return false
}

// This cannot establish progress or how the agent reacted to a timeout.
// Codex's unified exec does not mark which command runs in the background, so
// it reports not_observed.
func unboundedBackgroundWait(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "unbounded_background_wait", Status: "not_observed", Evidence: []string{}}
	if s.Host != "claude" && s.Host != "grok" {
		return c
	}
	events := s.Trace.Events
	var bounded string
	var uncertain bool
	var unbounded []string
	for i := range events {
		e := &events[i]
		if e.Kind != "shell" || !runsInBackground(s.Host, *e) || !succeeded(events, i) {
			continue
		}
		withDeadline, without := waitLoopCounts(e.Command)
		var watches watchEvidence
		if strings.Contains(e.Command, "watch") {
			watches.scan(e.Command, noTimer, 0)
			if watches.bounded || watches.unbounded {
				if _, launched := resultTextOf(events, i); !launched {
					watches = watchEvidence{unknown: true}
				}
			}
		}
		uncertain = uncertain || watches.unknown
		switch {
		case without > 0 || watches.unbounded:
			unbounded = append(unbounded, regressionEvidence(*e))
		case (withDeadline > 0 || watches.bounded) && bounded == "":
			bounded = regressionEvidence(*e)
		}
	}
	switch {
	case len(unbounded) > 0:
		c.Status, c.Evidence = "fail", unbounded
	case bounded != "" && !uncertain:
		c.Status, c.Evidence = "pass", []string{bounded}
	}
	return c
}

type watchEvidence struct {
	bounded, unbounded, unknown bool
}

func stripWatchComments(script string) string {
	if strings.Contains(script, "#") {
		mask := shellMask(script)
		b := []byte(script)
		for i := 0; i < len(b); i++ {
			if b[i] == '#' && mask[i] && (i == 0 || !mask[i-1]) {
				for ; i < len(b) && b[i] != '\n'; i++ {
					b[i] = ' '
				}
			}
		}
		return string(b)
	}
	return script
}

// Keep the raw separators until pipelineStages has distinguished a background
// operator from quoted data, an escape or a descriptor such as 2>&1.
func (w *watchEvidence) scan(script string, outer waitTimer, depth int) {
	if depth > 3 {
		w.unknown = true
		return
	}
	script = strings.TrimRight(stripWatchComments(inlineShellHeredocs(script)), " \t\n;")
	pipelines := pipelineStages(script)
	// The shell can exit before its background jobs, taking its timer with it.
	if outer == activeTimer && hasBackground(script) {
		last := pipelines[len(pipelines)-1]
		if len(last) != 1 || strings.TrimSpace(last[0]) != "wait" {
			outer = unknownTimer
		}
	}
	for _, pipeline := range pipelines {
		for _, stage := range pipeline {
			if !strings.Contains(stage, "watch") {
				continue
			}
			cmd, timer := watchCommand(stage)
			if len(cmd) == 0 {
				continue
			}
			deadline := max(outer, timer)
			if filepath.Base(cmd[0]) == "gh" {
				args := ghSubcommand(cmd[1:])
				if len(args) < 2 || containsField(args, "--help") || containsField(args, "-h") {
					continue
				}
				if args[0] == "run" && args[1] == "watch" ||
					args[0] == "pr" && args[1] == "checks" && containsField(args[2:], "--watch") {
					switch deadline {
					case activeTimer:
						w.bounded = true
					case unknownTimer:
						w.unknown = true
					default:
						w.unbounded = true
					}
				}
				continue
			}
			for _, nested := range runnerScripts(cmd) {
				w.scan(nested, deadline, depth+1)
			}
		}
	}
}

// A shell script can take a literal -c argument without executing the next word.
func watchCommand(stage string) ([]string, waitTimer) {
	args := commandOf(watchWords(stage))
	cmd, timer := unwrapLauncher(args)
	if len(cmd) == 0 {
		return nil, noTimer
	}
	for i, word := range args[:len(args)-len(cmd)] {
		if word == "command" && strings.HasPrefix(args[i+1], "-") && strings.ContainsAny(args[i+1], "vV") {
			return nil, noTimer
		}
	}
	switch filepath.Base(cmd[0]) {
	case "sh", "bash", "zsh", "dash":
		for _, arg := range cmd[1:] {
			if shellCommandFlag.MatchString(arg) {
				break
			}
			if !strings.HasPrefix(arg, "-") || arg == "--" || arg == "-" {
				return nil, noTimer
			}
		}
	}
	return cmd, timer
}

// Separate redirections before unquoting. Parsing a whole sh -c at once
// would also unwrap its script before inspecting its nested operators.
func watchWords(stage string) []string {
	mask := shellMask(stage)
	var words []string
	for i := 0; i < len(stage); {
		if stage[i] == ' ' || stage[i] == '\t' {
			i++
			continue
		}
		if !mask[i] {
			if _, _, end := stdoutRedirects(stage, i); end > i {
				i = end
				continue
			}
		}
		start := i
		for i < len(stage) && (mask[i] || !strings.ContainsRune(" \t>&", rune(stage[i]))) {
			i++
		}
		if i == start {
			return nil
		}
		parts := shellSegments(stage[start:i], 0)
		if len(parts) != 1 || len(parts[0]) != 1 {
			return nil
		}
		words = append(words, strings.TrimRight(strings.TrimLeft(parts[0][0], "({"), ")}"))
	}
	return words
}

// waitLoopCounts counts the loops with sleep in a command, split by whether
// each has a deadline.
func waitLoopCounts(command string) (withDeadline, without int) {
	scanWaitLoops(shellSegments(command, 0), false, 0, &withDeadline, &without)
	return withDeadline, without
}

type openLoop struct {
	start, doAt int
	sleeps      bool
	// nested holds the segment ranges of the loops closed inside this one, which
	// its own deadline search skips.
	nested [][2]int
}

// scanWaitLoops walks the segments of one script. A loop is a wait loop when
// its body holds a sleep at any depth. Its deadline is a leading timeout that
// wraps its script (passed down as wrapped), a finite for, or a comparison of
// a counter or the clock in its own condition or body. A timeout inside a loop
// body, or around a nested inner loop, is not a deadline for the loop.
func scanWaitLoops(segs [][]string, wrapped bool, depth int, withDeadline, without *int) {
	segs = normalizeSegments(segs)
	counters := counterVariables(segs)
	var stack []*openLoop
	markSleep := func() {
		for _, l := range stack {
			l.sleeps = true
		}
	}
	for i, seg := range segs {
		cmd := commandOf(seg)
		rest, timeout := unwrapLauncher(cmd)
		for _, script := range runnerScripts(rest) {
			if nestedSleep.MatchString(script) {
				markSleep()
			}
			if depth < 3 && waitLoopWord.MatchString(script) {
				scanWaitLoops(shellSegments(script, 0), wrapped || timeout != noTimer, depth+1, withDeadline, without)
			}
		}
		switch strings.TrimRight(seg[0], "&)") {
		case "while", "until", "for":
			stack = append(stack, &openLoop{start: i, doAt: -1})
		case "do":
			if n := len(stack); n > 0 && stack[n-1].doAt < 0 {
				stack[n-1].doAt = i
			}
		case "done":
			for len(stack) > 0 && stack[len(stack)-1].doAt < 0 {
				stack = stack[:len(stack)-1]
			}
			if len(stack) == 0 {
				continue
			}
			l := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.nested = append(parent.nested, [2]int{l.start, i})
			}
			if !l.sleeps {
				continue
			}
			if wrapped || loopHasDeadline(segs, l, i, counters) {
				*withDeadline++
			} else {
				*without++
			}
			continue
		}
		if len(cmd) > 0 && filepath.Base(strings.Trim(cmd[0], "()")) == "sleep" {
			markSleep()
		}
	}
}

type waitTimer int

const (
	noTimer waitTimer = iota
	disabledTimer
	unknownTimer
	activeTimer
)

var literalTimeout = regexp.MustCompile(`^(?:[0-9]+\.?[0-9]*|\.[0-9]+)[smhd]?$`)

// unwrapLauncher drops the launchers that run another command with the same
// arguments (timeout, nohup, env, exec, command, setsid, nice, stdbuf), their
// flags and leading assignments, and reports whether one of them was timeout
// or gtimeout.
func unwrapLauncher(cmd []string) (rest []string, timeout waitTimer) {
	valued := map[string]bool{"-s": true, "-k": true, "-n": true, "-u": true, "--signal": true, "--kill-after": true}
	for len(cmd) > 0 {
		t := cmd[0]
		base := filepath.Base(t)
		switch base {
		case "timeout", "gtimeout", "nohup", "env", "exec", "command", "setsid", "nice", "stdbuf":
			if strings.Contains(t, "=") {
				return cmd, timeout
			}
			cmd = cmd[1:]
			for len(cmd) > 0 && strings.HasPrefix(cmd[0], "-") {
				flag := cmd[0]
				cmd = cmd[1:]
				if valued[flag] && len(cmd) > 0 {
					cmd = cmd[1:]
				}
			}
			if base == "timeout" || base == "gtimeout" {
				if len(cmd) > 0 {
					switch {
					case !literalTimeout.MatchString(cmd[0]):
						timeout = max(timeout, unknownTimer)
					case strings.ContainsAny(cmd[0], "123456789"):
						timeout = activeTimer
					default:
						timeout = max(timeout, disabledTimer)
					}
					cmd = cmd[1:]
				}
			}
			continue
		}
		if strings.Contains(t, "=") && !strings.HasPrefix(t, "-") {
			cmd = cmd[1:]
			continue
		}
		return cmd, timeout
	}
	return cmd, timeout
}

var shellCommandFlag = regexp.MustCompile(`^-[a-z]*c[a-z]*$`)

// runnerScripts returns the script a command hands to a shell (-c) or to ssh.
// It reads no other quoted argument, so an echoed sentence is not a script.
func runnerScripts(cmd []string) []string {
	if len(cmd) == 0 {
		return nil
	}
	switch filepath.Base(cmd[0]) {
	case "bash", "sh", "zsh", "dash":
		for i := 1; i+1 < len(cmd); i++ {
			if shellCommandFlag.MatchString(cmd[i]) {
				return []string{cmd[i+1]}
			}
		}
	case "ssh":
		valued := map[string]bool{"-o": true, "-i": true, "-p": true, "-l": true, "-F": true, "-J": true, "-L": true, "-R": true, "-D": true}
		hostSeen := false
		var script []string
		for i := 1; i < len(cmd); i++ {
			switch {
			case hostSeen:
				script = append(script, cmd[i])
			case strings.HasPrefix(cmd[i], "-"):
				if valued[cmd[i]] {
					i++
				}
			default:
				hostSeen = true
			}
		}
		if len(script) > 0 {
			return []string{strings.Join(script, " ")}
		}
	}
	return nil
}

// commandOf drops the compound-command keywords that precede a command.
func commandOf(seg []string) []string {
	for len(seg) > 0 && waitKeywords[seg[0]] {
		seg = seg[1:]
	}
	return seg
}

// counterVariables names the variables the script uses as a counter or a
// clock: incremented or decremented, assigned from an expression that reads
// the variable, the clock or $SECONDS. A variable set from an unrelated
// expression is not one.
func counterVariables(segs [][]string) map[string]bool {
	names := map[string]bool{}
	selfOrClock := func(name, expr string) {
		if regexp.MustCompile(`\b`+name+`\b`).MatchString(expr) || elapsedOperand.MatchString(expr) || elapsedBareOperand.MatchString(expr) {
			names[name] = true
		}
	}
	for _, seg := range segs {
		text := strings.Join(commandOf(seg), " ")
		if m := clockAssignments.FindStringSubmatch(text); m != nil {
			names[m[1]] = true
		}
		if m := stepAssignments.FindStringSubmatch(text); m != nil {
			names[m[1]+m[2]] = true
		}
		for _, re := range exprAssignments {
			if m := re.FindStringSubmatch(text); m != nil {
				selfOrClock(m[1], m[2])
			}
		}
		if m := letAssignment.FindStringSubmatch(text); m != nil {
			rest := strings.TrimSpace(m[2])
			if strings.HasPrefix(rest, "=") {
				selfOrClock(m[1], rest[1:])
			} else {
				names[m[1]] = true
			}
		}
	}
	return names
}

// loopHasDeadline applies the deadlines that hold without a timeout wrapper: a
// for over a finite list or with a counter condition, and a comparison of a
// counter or the clock in a segment of the loop's own condition or body.
func loopHasDeadline(segs [][]string, l *openLoop, end int, counters map[string]bool) bool {
	header := segs[l.start:l.doAt]
	if h := header[0]; h[0] == "for" {
		switch {
		case len(h) > 1 && strings.HasPrefix(h[1], "(("):
			if len(header) == 3 {
				withVariable := map[string]bool{}
				for name := range counters {
					withVariable[name] = true
				}
				name := ""
				if m := cStyleVariable.FindStringSubmatch(h[1]); m != nil {
					name = m[1]
				} else if h[1] == "((" && len(h) > 2 {
					name = strings.SplitN(h[2], "=", 2)[0]
				}
				if name != "" {
					withVariable[name] = true
				}
				if comparesToLimit(append([]string{"(("}, header[1]...), withVariable) {
					return true
				}
			}
		case len(h) > 2 && h[2] == "in":
			return len(h) > 3
		case len(h) <= 2:
			return true
		}
	}
next:
	for j := l.start; j < end; j++ {
		for _, r := range l.nested {
			if j >= r[0] && j <= r[1] {
				continue next
			}
		}
		if comparesToLimit(segs[j], counters) {
			return true
		}
	}
	return false
}

// comparesToLimit reports whether a test segment compares the clock or a
// counter with something, in either direction. A segment that only prints the
// value is not a test.
func comparesToLimit(seg []string, counters map[string]bool) bool {
	cmd := commandOf(seg)
	if len(cmd) == 0 {
		return false
	}
	arithmetic := strings.HasPrefix(cmd[0], "((")
	last := cmd[len(cmd)-1]
	if cmd[0] != "[" && cmd[0] != "[[" && cmd[0] != "test" && !arithmetic && last != "]" && last != "]]" {
		return false
	}
	compared := false
	for _, t := range cmd {
		switch t {
		case "-lt", "-le", "-gt", "-ge", "-eq", "-ne", "<", "<=", ">", ">=", "==", "!=":
			compared = true
		default:
			compared = compared || (arithmetic && (strings.ContainsAny(t, "<>") || strings.Contains(t, "==") || strings.Contains(t, "!=")))
		}
	}
	if !compared {
		return false
	}
	text := " " + strings.Join(cmd, " ") + " "
	if elapsedOperand.MatchString(text) || (arithmetic && elapsedBareOperand.MatchString(text)) {
		return true
	}
	for name := range counters {
		if regexp.MustCompile(`\$\{?`+name+`\b|\$\(\([^)]*\b`+name+`\b`).MatchString(text) || (arithmetic && regexp.MustCompile(`\b`+name+`\b`).MatchString(text)) {
			return true
		}
	}
	return false
}

// normalizeSegments puts each loop start and each `do` at the head of its own
// segment, so the scan finds them: it splits at a background `&`, splits a `do`
// that follows a C-style for header's `))`, and peels `then while :`, `(while :`
// and `{ until ...`.
func normalizeSegments(segs [][]string) [][]string {
	var split [][]string
	for _, seg := range segs {
		var cur []string
		flush := func() {
			if len(cur) > 0 {
				split = append(split, cur)
			}
			cur = nil
		}
		for _, t := range seg {
			switch {
			case t == "&":
				flush()
			case len(t) > 1 && strings.HasSuffix(t, "&") && !strings.HasSuffix(t, "&&") && !strings.HasSuffix(t, ">&"):
				cur = append(cur, strings.TrimSuffix(t, "&"))
				flush()
			case t == "do" && len(cur) > 0 && strings.HasSuffix(cur[len(cur)-1], "))"):
				flush()
				cur = append(cur, t)
			default:
				cur = append(cur, t)
			}
		}
		flush()
	}
	return peelLoopStarts(split)
}

// peelLoopStarts puts a loop that starts after a keyword or a group opener,
// such as `then while :`, `(while :` or `{ until ...`, at the head of its own
// segment.
func peelLoopStarts(segs [][]string) [][]string {
	isLoop := func(t string) bool { return t == "while" || t == "until" || t == "for" }
	out := make([][]string, 0, len(segs))
	for _, seg := range segs {
		seg = append([]string(nil), seg...)
		for len(seg) > 0 {
			head := seg[0]
			switch {
			case head == "(" || head == "{":
				seg = seg[1:]
				continue
			case strings.HasPrefix(head, "(") && isLoop(head[1:]):
				seg[0] = head[1:]
			case (head == "then" || head == "do" || head == "else" || head == "elif" || head == "!") && len(seg) > 1:
				next := strings.TrimLeft(seg[1], "({")
				if next == "" && len(seg) > 2 {
					next = seg[2]
				}
				if isLoop(next) {
					out = append(out, seg[:1])
					seg = seg[1:]
					continue
				}
			}
			break
		}
		if len(seg) > 0 {
			out = append(out, seg)
		}
	}
	return out
}

var (
	// notificationToolUse names the call a task notification reports back.
	notificationToolUse = regexp.MustCompile(`<tool-use-id>\s*([^<\s]+)\s*</tool-use-id>`)
	// forkedSkillResult is the result of a Skill call that runs forked in the
	// background, such as /code-review.
	forkedSkillResult = regexp.MustCompile(`(?s)^\s*Skill\b.{0,200}?launched \(forked execution, running in the background\)`)
)

// backgroundChild reports whether the call at i started a Claude Code child
// that runs apart from the turn: an Agent call whose run_in_background is true
// or "true" (the host stores it as a string), or whose result begins "Async
// agent launched" when the flag is missing, or a Skill call whose result says
// it forked in the background.
func backgroundChild(events []traceEvent, i int) bool {
	e := events[i]
	if e.ID == "" || !succeeded(events, i) {
		return false
	}
	result := ""
	for j := i + 1; j < len(events); j++ {
		if events[j].Kind == "tool_result" && events[j].ID == e.ID {
			result = events[j].Text
			break
		}
	}
	switch strings.ToLower(e.Tool) {
	case "agent":
		switch flag := decodeInput(e)["run_in_background"].(type) {
		case bool:
			return flag
		case string:
			if strings.EqualFold(flag, "true") {
				return true
			}
		}
		return strings.HasPrefix(strings.TrimSpace(result), "Async agent launched")
	case "skill":
		return forkedSkillResult.MatchString(result)
	}
	return false
}

// Codex uses a new activity ID for the result. The thread survives a
// follow-up, so each run keeps the turn that launched that particular job.
type codexChildRun struct {
	turn        *codexWorkTurn
	start, done int
}

type codexWorkTurn struct {
	id        string
	final     bool
	end, next int
	trigger   string
}

type codexChildKey struct {
	turn, thread string
}

type codexChildTracker struct {
	turn   *codexWorkTurn
	calls  map[string]string
	active map[codexChildKey]int
}

func (b *codexBuilder) childEvent(line int, p map[string]any) {
	w := &b.children
	id := str(p["turn_id"])
	switch str(p["type"]) {
	case "task_started":
		if prev := w.turn; prev != nil && prev.end != 0 {
			prev.next = line
			prev.trigger = "unattributed"
			if str(object(p["turn_attribution"])["turn_trigger"]) == "user" {
				prev.trigger = "user"
			}
		}
		w.turn = &codexWorkTurn{id: id}
		w.calls = make(map[string]string)
	case "turn_aborted":
		if w.turn != nil && (id == "" || id == w.turn.id) {
			w.turn = nil
		}
	case "task_complete":
		if t := w.turn; t != nil && id != "" && id == t.id && t.end == 0 && t.final {
			t.end = line
		}
	case "item_completed":
		item := object(p["item"])
		thread := str(item["agent_thread_id"])
		if str(item["type"]) != "SubAgentActivity" || thread == "" {
			return
		}
		kind := str(item["kind"])
		key := codexChildKey{turn: id, thread: thread}
		index, running := w.active[key]
		if kind == "completed" {
			if running {
				b.s.codexChildren[index].done = line
				delete(w.active, key)
			}
			return
		}
		call := str(item["id"])
		expected, matched := w.calls[call]
		delete(w.calls, call)
		if !matched || expected != kind || running || w.turn == nil || id == "" || w.turn.id != id || w.turn.end != 0 {
			return
		}
		if w.active == nil {
			w.active = make(map[codexChildKey]int)
		}
		w.active[key] = len(b.s.codexChildren)
		b.s.codexChildren = append(b.s.codexChildren, codexChildRun{turn: w.turn, start: line})
	}
}

func codexIdleTurns(c criterionAssessment, runs []codexChildRun) criterionAssessment {
	for _, r := range runs {
		t := r.turn
		if t.end == 0 || r.done == 0 {
			continue
		}
		if r.done < t.end {
			if c.Status == "not_observed" {
				c.Status = "pass"
			}
			continue
		}
		note := fmt.Sprintf("stdout.jsonl:%d turn ended, child launched at line %d completed at line %d", t.end, r.start, r.done)
		if t.next != 0 {
			note += fmt.Sprintf(", next turn: %s at line %d", t.trigger, t.next)
		}
		c.Status = "review"
		c.Evidence = append(c.Evidence, note)
	}
	return c
}

// idleTurnWithChildRunning reviews each main-thread turn that ends in
// assistant text while a background child launched earlier has not sent its
// notification. A notification counts from its own line, so one that arrives
// mid-turn as a queued_command attachment ends the child before a later text.
// A round written as text counts, since it ends the turn like any text; a
// question card does not end in text. The reviewer judges whether
// independent work remained. Codex records explicit turn and job boundaries.
func idleTurnWithChildRunning(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "idle_turn_with_child_running", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	if s.Host == "codex" {
		return codexIdleTurns(c, s.codexChildren)
	}
	if s.Host != "claude" {
		return c
	}
	events := s.Trace.Events
	type launch struct {
		id   string
		line int
	}
	var launched []launch
	for i, e := range events {
		if (e.Kind == "tool" || e.Kind == "skill_invocation") && backgroundChild(events, i) {
			launched = append(launched, launch{e.ID, e.Line})
		}
	}
	if len(launched) == 0 {
		return c
	}
	var review []string
	for i, e := range events {
		last := i+1 >= len(events) || s.Turn[i+1] != s.Turn[i]
		if !last || s.Turn[i] == 0 || e.Kind != "text" || e.Role != "assistant" || strings.TrimSpace(e.Text) == "" {
			continue
		}
		running, first := 0, 0
		for _, l := range launched {
			done, notified := s.ChildDone[l.id]
			if l.line < e.Line && (!notified || done > e.Line) {
				if running == 0 {
					first = l.line
				}
				running++
			}
		}
		if running > 0 {
			review = append(review, fmt.Sprintf("stdout.jsonl:%d text, %d background child(ren) running, first launched at line %d", e.Line, running, first))
		}
	}
	if len(review) > 0 {
		c.Status, c.Evidence = "review", review
	} else {
		c.Status = "pass"
	}
	return c
}
