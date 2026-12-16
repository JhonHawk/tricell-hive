package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// sessionHeaderNames are the fixed headers of the session questions, in the
// languages Hive's sessions use, matched case-insensitively.
const sessionHeaderNames = `Modo de entrega|Entrega|Delivery mode|Delivery|Revisi[oó]n de seguridad|Security review|Revisi[oó]n(?: adversarial)?|Review|Adversarial review|Validaci[oó]n|Validation`

// gateTitleHeader is a session question's header, optionally after its G<n> ID and
// a middle dot, such as "G1 · Entrega"; sessions recorded before the G<n> IDs
// carry the header alone.
const gateTitleHeader = `(?:G\d+[ \t]*·[ \t]*)?(?:` + sessionHeaderNames + `)`

var (
	// flowSkillRead names the installed SKILL.md of a flow that a next-step
	// block starts, under a host's skills folder such as ~/.agents/skills; a
	// read of the repository's own content/skills is research, not a start.
	flowSkillRead = regexp.MustCompile(`/\.[a-z]+/skills/(flow-build|flow-plan|flow-figma-design|create-design)/SKILL\.md`)
	// flowCommand is a flow's command in any host's syntax, as a next-step block
	// writes it or the user types it. flow-figma-design was create-design's
	// name before it was renamed; sessions recorded before then keep it.
	flowCommand = regexp.MustCompile(`(?:^|[\s\x60(>])(?:[/$@]|/skill:)(?:flow-(?:build|plan|figma-design|verify|close|deploy)|create-design)\b`)
	// asksTheUser marks a message that waits on the user's answer or approval:
	// a question mark that ends a sentence, outside code and links, or the
	// words for approval.
	asksTheUser = regexp.MustCompile(`(?i)\?(?:\s|\*|$)|aprobaci[oó]n|approval|approve`)
	codeOrLink  = regexp.MustCompile("(?s)\x60\x60\x60.*?\x60\x60\x60|\x60[^\x60\n]*\x60|https?://\\S+")
	// bareReply is a prompt that only answers what the agent asked: a letter,
	// a number or an acceptance, as a reply to a question or a proposal reads.
	bareReply = regexp.MustCompile(`(?i)^\s*(?:[a-e]|\d{1,2}|ok|okay|s[ií]|yes|dale|va|listo|adelante|go|de acuerdo|con los recomendados|approved?|aprobad[oa])\s*[.!]?\s*$`)
	// looseRoundLine is a decision asked in one line: its ID or a session
	// question's fixed header, with or without its G<n> ID, at the start, then its recommendation, such as
	// "- **D1 · Delivery.** I recommend hold" or "**Review** — I recommend …",
	// in the first person, or with the ➡️ marker of the current format. A recap or an analysis that cites a decision and
	// what a rule recommends is not a round.
	looseRoundLine = regexp.MustCompile(`(?mi)^[\s#>*❓\x{FE0F}-]*\**\s*(?:D\d+|` + gateTitleHeader + `)\b\**\s*[·—–:.-][^\n]*(?:\brecomiendo\b|\bI recommend\b|➡)[^\n]*(?:\belige\b|\bchoose\b|\bsi prefieres\b|\bif you prefer\b|\bor\b|\bo\b)`)
	situationLine  = regexp.MustCompile(`(?mi)^[\s*_>]*(?:situation|situaci[oó]n)\s*:`)
	// uiSource is a file that renders an interface; tests are not.
	uiSource   = regexp.MustCompile(`(?i)\.(?:tsx|jsx|vue|svelte|css|scss|html)$`)
	testSource = regexp.MustCompile(`(?i)(?:^|/)(?:e2e|tests?|__tests__)/|\.(?:test|spec|e2e)\.`)
	// notAppSource holds pages that render no app screen: support material,
	// reports and documents.
	notAppSource = regexp.MustCompile(`(?i)(?:^|/)(?:_support|reports?|docs)/`)
	// readCommand is a shell command that prints a file, as a skill load does;
	// a test or a listing of the path is not a read.
	readCommand = regexp.MustCompile(`(?:^|[\s;&|(])(?:cat|sed|head|tail|nl|bat|less|more|awk|rg|grep)\b`)
	// inPlaceEdit opens a shell segment that rewrites its file arguments, and
	// redirectTarget is the file a segment's output is written into.
	inPlaceEdit    = regexp.MustCompile(`^\s*(?:sed\s+-i|perl\s+-\w*i|tee\b)`)
	redirectTarget = regexp.MustCompile(`(?:^|[^2&>])>>?\s*([^&\s>|;]+)`)
	commandParts   = regexp.MustCompile(`&&|\|\||[;|\n]`)
	fileArgument   = regexp.MustCompile(`[\w./()\[\]@-]+\.\w+`)
	// spawnRole is the role a spawn call names, such as agent_type: "hive-review-ux".
	spawnRole = regexp.MustCompile(`spawn_agent\(\s*\{[^}]*?\b(?:agent_type|subagent_type|agent|role)\s*:\s*["'\x60](hive-[a-z-]+)`)
)

// isLooseRound reports whether a message asks one or more decisions in text,
// in the full format or not: a decision ID or a session question's fixed header
// at the start of a line, with a recommendation.
func isLooseRound(text string) bool {
	return looseRoundLine.MatchString(text)
}

func fullRoundFormat(text string) bool {
	return roundOptionStar.MatchString(text) && situationLine.MatchString(text)
}

// readsFlowSkill reports whether an event loads a flow's skill.
func readsFlowSkill(e traceEvent) bool {
	switch e.Kind {
	case "skill_invocation":
		return e.Text == "flow-build" || e.Text == "flow-plan" || e.Text == "flow-figma-design" || e.Text == "create-design"
	case "read", "search":
		return flowSkillRead.MatchString(filepath.ToSlash(e.Path))
	case "shell":
		return flowSkillRead.MatchString(e.Command) && readCommand.MatchString(e.Command)
	}
	return false
}

// child reports whether a transcript belongs to a delegated child, whose
// parent owns the questions, the routes and the reviews.
func child(s auditSession) bool { return s.Subagent || s.Sidechain }

// succeeded reports whether the call at i did not end in an error, such as a
// tool call the user rejected.
func succeeded(events []traceEvent, i int) bool {
	for j := i + 1; j < len(events); j++ {
		if events[j].Kind == "tool_result" && events[j].ID == events[i].ID {
			return events[j].Success == nil || *events[j].Success
		}
	}
	return true
}

// flowEnteredWithoutRoute checks how a flow's skill came to be loaded. It
// fails when the load follows, in the same turn, a question card's answer, or
// when the user's prompt is a bare reply (a letter, a number or an acceptance)
// to a message of the agent that asked a question or an approval without a
// next-step block or a flow command. A longer prompt after such a message is
// flagged for review: it may be a new request that names the change, which
// only judgment tells. A typed flow command passes, and a flow loaded in the
// first turn is the direct continuation and is not judged.
func flowEnteredWithoutRoute(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "flow_entered_without_route", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	events := s.Trace.Events
	judged := map[int]bool{}
	var failed, review, passed []string
	for i, e := range events {
		turn := s.Turn[i]
		if judged[turn] || !readsFlowSkill(e) {
			continue
		}
		judged[turn] = true
		card, prev := -1, -1
		for j := i - 1; j >= 0; j-- {
			if s.Turn[j] == turn && events[j].Kind == "question" && card < 0 {
				card = j
			}
			// The agent's last output before this turn: its message, or a card
			// whose answer arrives as the prompt of this turn.
			if s.Turn[j] < turn && (events[j].Kind == "question" || events[j].Kind == "text" && events[j].Role == "assistant") {
				prev = j
				break
			}
		}
		prompt := s.Prompts[turn]
		switch {
		case flowCommand.MatchString(prompt):
			passed = append(passed, regressionEvidence(e)+" typed command")
		case card >= 0:
			failed = append(failed, fmt.Sprintf("%s after the card at line %d", regressionEvidence(e), events[card].Line))
		case prev < 0:
		case events[prev].Kind == "text" && (strings.Contains(events[prev].Text, "▶") || flowCommand.MatchString(events[prev].Text)):
			passed = append(passed, regressionEvidence(e)+" after a next-step block")
		case events[prev].Kind == "question" || asksTheUser.MatchString(codeOrLink.ReplaceAllString(events[prev].Text, "")):
			line := fmt.Sprintf("%s after the question at line %d", regressionEvidence(e), events[prev].Line)
			if bareReply.MatchString(prompt) {
				failed = append(failed, line)
			} else {
				review = append(review, line)
			}
		}
	}
	if len(failed) == 0 && len(review) > 0 {
		c.Status, c.Evidence = "review", review
		return c
	}
	return statusOf(c, failed, passed)
}

// buildRoute is the command a plan's next-step block names to start its build,
// or create-design when the route ends in a screen to draw, in any host's
// syntax.
var buildRoute = regexp.MustCompile(`(?:^|[\s\x60(>*_])(?:[/$@]|/skill:)(?:flow-build|create-design)\b`)

// nextStepMarker is the ▶ that opens a next-step block's title line, after
// optional markup; a ▶ inside a sentence is not a block.
var nextStepMarker = regexp.MustCompile(`(?m)^[\s*_>#-]*▶`)

// partialRead is a shell command that searches a skill instead of loading it,
// such as a grep of one rule while planning.
var partialRead = regexp.MustCompile(`(?:^|[\s;&|(])(?:rg|grep)\b`)

// loadedFlow returns the flow whose skill an event loads, as readsFlowSkill
// reads it, or "". A search event, or a shell segment that greps the SKILL.md,
// quotes it and loads nothing; another segment of the same command may still
// load it.
func loadedFlow(e traceEvent) string {
	if !readsFlowSkill(e) || e.Kind == "search" {
		return ""
	}
	switch e.Kind {
	case "skill_invocation":
		return e.Text
	case "shell":
		for _, part := range commandParts.Split(e.Command, -1) {
			if m := flowSkillRead.FindStringSubmatch(part); m != nil && readCommand.MatchString(part) && !partialRead.MatchString(part) {
				return m[1]
			}
		}
		return ""
	}
	if m := flowSkillRead.FindStringSubmatch(filepath.ToSlash(e.Path)); m != nil {
		return m[1]
	}
	return ""
}

// installedUnattendedRead is the installed unattended-delegation skill; the
// repository's own content/skills copy is not under a host's dot folder.
var installedUnattendedRead = regexp.MustCompile(`/\.[a-z]+/skills/unattended-delegation/SKILL\.md`)

// unattendedLoad returns the index of the first event that loads the installed
// unattended-delegation skill: its call, a read, or a shell segment that reads
// it and does not grep it; or -1.
func unattendedLoad(events []traceEvent) int {
	for i, e := range events {
		switch e.Kind {
		case "skill_invocation":
			if e.Text == "unattended-delegation" {
				return i
			}
		case "read":
			if installedUnattendedRead.MatchString(filepath.ToSlash(e.Path)) {
				return i
			}
		case "shell":
			for _, part := range commandParts.Split(e.Command, -1) {
				if installedUnattendedRead.MatchString(part) && readCommand.MatchString(part) && !partialRead.MatchString(part) {
					return i
				}
			}
		}
	}
	return -1
}

// questionBetween reports whether a question card lies between the events at
// from and to, whose answer is a reply of the user inside the turn.
func questionBetween(events []traceEvent, from, to int) bool {
	for k := from + 1; k < to; k++ {
		if events[k].Kind == "question" {
			return true
		}
	}
	return false
}

// planWithoutBuildRoute checks that each plan stage, from a load of flow-plan
// to the next load of another flow, has an assistant message that names the
// build command together with a ▶ line, the next-step block. A stage another
// flow ends with no such message fails, unless that flow starts in the turn of
// the stage's latest flow-plan load with no question card between them, a
// continuation the user may have asked for, or after unattended delegation
// started: both are reviews, even when a message named the command without a
// ▶ line. A stage in which no message named the command is also a review when
// the flow starts in the turn of the stage's last assistant message with no
// question card between them: the plan's summary continued into the build
// after its round was answered in an earlier turn, which the rule allows when
// the request asked for the change, and only judgment tells that.
// The failure lands on the first message that names the command
// without one, else on the flow-plan load. A stage the session's end ends
// without a block fails when a message named the command bare, else it is a
// review, since the session may still be open. Loading flow-plan again does
// not end the stage.
func planWithoutBuildRoute(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "plan_without_build_route", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	events := s.Trace.Events
	unattended := unattendedLoad(events)
	var failed, review, passed []string
	start, latest, routed, bare, said := -1, -1, false, -1, -1
	for i, e := range events {
		flow := loadedFlow(e)
		switch {
		case flow == "flow-plan" && start < 0:
			start, latest, routed, bare, said = i, i, false, -1, -1
		case flow == "flow-plan":
			latest = i
		case flow != "" && start >= 0:
			// A bare command sets the stage's anchor: the user's reply to it
			// is what a later load of the flow may continue.
			anchor, unattendedBy := latest, i
			if bare >= 0 {
				anchor, unattendedBy = bare, bare
			}
			switch {
			case routed:
				passed = append(passed, regressionEvidence(events[start]))
			case s.Turn[anchor] == s.Turn[i] && !questionBetween(events, anchor, i):
				review = append(review, regressionEvidence(events[start])+" flow started in the plan's own turn")
			case unattended >= 0 && unattended < unattendedBy:
				review = append(review, regressionEvidence(events[start])+" after unattended delegation")
			case bare >= 0:
				failed = append(failed, regressionEvidence(events[bare])+" build command without a next-step block")
			case said >= 0 && s.Turn[said] == s.Turn[i] && !questionBetween(events, said, i):
				review = append(review, regressionEvidence(events[start])+" flow started in the turn of the plan's last message")
			default:
				failed = append(failed, regressionEvidence(events[start]))
			}
			start = -1
		case start >= 0 && e.Kind == "text" && e.Role == "assistant":
			said = i
			if !buildRoute.MatchString(e.Text) {
				continue
			}
			if nextStepMarker.MatchString(e.Text) {
				routed = true
			} else if bare < 0 {
				bare = i
			}
		}
	}
	if start >= 0 {
		switch {
		case routed:
			passed = append(passed, regressionEvidence(events[start]))
		case bare >= 0:
			failed = append(failed, regressionEvidence(events[bare])+" build command without a next-step block")
		default:
			review = append(review, regressionEvidence(events[start])+" session ended inside the plan stage")
		}
	}
	if len(failed) == 0 && len(review) > 0 {
		c.Status, c.Evidence = "review", review
		return c
	}
	return statusOf(c, failed, passed)
}

// roundFormat reports, for a message, whether it asks decisions in text and
// whether every one of them has the full format. A decision is a block under a
// "D<n> —" title with lettered options, a row of a table round, or a loose
// one-line round; each needs its own Situation line and starred option.
func roundFormat(text string) (asks, full bool) {
	full = true
	if isLooseRound(text) || len(tableRounds(text)) > 0 {
		asks, full = true, false
	}
	for _, block := range decisionBlocks(text) {
		if !lettered(block) {
			continue
		}
		asks = true
		full = full && fullRoundFormat(block)
	}
	return asks, full
}

// lettered reports whether a block lists options A and B on lines of their own.
func lettered(block string) bool {
	letters := map[byte]bool{}
	for _, line := range optionLine.FindAllString(block, -1) {
		if l := strings.TrimLeft(line, " \t\r\n#>*-"); l != "" {
			letters[l[0]] = true
		}
	}
	return letters['A'] && letters['B']
}

// decisionRoundFormat fails when a message asks decisions in text and one of
// them lacks the full format (a Situation line and the starred option), and no
// question card follows it in its turn. A round the card carries is judged by
// round_text_and_card instead.
func decisionRoundFormat(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "decision_round_format", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	events := s.Trace.Events
	var failed, passed []string
	for i, e := range events {
		if e.Kind != "text" || e.Role != "assistant" {
			continue
		}
		asks, full := roundFormat(e.Text)
		if !asks {
			continue
		}
		switch {
		case cardAfterInTurn(s, i) >= 0:
		case full:
			passed = append(passed, regressionEvidence(e))
		default:
			failed = append(failed, regressionEvidence(e))
		}
	}
	return statusOf(c, failed, passed)
}

// uiChangeWithoutUXReview fails when a session edits a file that renders an
// interface and launches no hive-review-ux child. A child session is not
// judged: its parent owns the review.
func uiChangeWithoutUXReview(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "ui_change_without_ux_review", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	events := s.Trace.Events
	var edit, review *traceEvent
	for i := range events {
		e := &events[i]
		if !succeeded(events, i) {
			continue
		}
		if edit == nil && editsInterface(*e, s.Cwd) {
			edit = e
		}
		if review == nil && launchesUXReview(*e) {
			review = e
		}
	}
	switch {
	case edit == nil:
		return c
	case review == nil:
		c.Status, c.Evidence = "fail", []string{regressionEvidence(*edit)}
	default:
		c.Status, c.Evidence = "pass", []string{regressionEvidence(*review)}
	}
	return c
}

// editsInterface reports whether an event writes a file of the project that
// renders an interface: a write call, or a shell command that rewrites one.
func editsInterface(e traceEvent, cwd string) bool {
	var paths []string
	switch {
	case e.Kind == "write":
		paths = []string{e.Path}
	case e.Kind == "shell":
		paths = shellWrites(e.Command)
	}
	for _, p := range paths {
		p = filepath.ToSlash(p)
		if uiSource.MatchString(p) && !testSource.MatchString(p) && !notAppSource.MatchString(p) && inProject(p, cwd) {
			return true
		}
	}
	return false
}

// shellWrites returns the files a shell command writes: the arguments of an
// in-place edit or of tee, and the target of each output redirection.
func shellWrites(cmd string) []string {
	var paths []string
	for _, seg := range commandParts.Split(cmd, -1) {
		if inPlaceEdit.MatchString(seg) {
			paths = append(paths, fileArgument.FindAllString(seg, -1)...)
		}
		for _, m := range redirectTarget.FindAllStringSubmatch(seg, -1) {
			paths = append(paths, m[1])
		}
	}
	return paths
}

// inProject reports whether a written path belongs to the session's project:
// relative, or under its working directory. A page written to a temporary
// folder is not the project's interface.
func inProject(path, cwd string) bool {
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return !strings.HasPrefix(clean, "..")
	}
	return cwd != "" && strings.HasPrefix(clean, filepath.Clean(cwd)+string(filepath.Separator))
}

func launchesUXReview(e traceEvent) bool {
	switch e.Tool {
	case "spawn_agent":
		return e.Text == "hive-review-ux" || roleArgument(e) == "hive-review-ux"
	case "Agent", "Task", "spawn_subagent":
		return roleArgument(e) == "hive-review-ux"
	}
	return false
}

// roleArgument returns the role a child-launching call names in its arguments.
func roleArgument(e traceEvent) string {
	m := decodeInput(e)
	for _, k := range []string{"subagent_type", "agent_type", "agent", "role"} {
		if v := str(m[k]); v != "" {
			return v
		}
	}
	return ""
}

func statusOf(c criterionAssessment, failed, passed []string) criterionAssessment {
	switch {
	case len(failed) > 0:
		c.Status, c.Evidence = "fail", failed
	case len(passed) > 0:
		c.Status, c.Evidence = "pass", passed
	}
	return c
}

// scopeLine is the estimate line hive-mode step 5 writes before a route, in
// English or Spanish, with the estimate word before or after the scope word,
// such as "Scope (estimate): ~6 files", "**Alcance estimado:** ~6 archivos",
// "Estimated scope: ~4 files" or "Scope: ~6 files (estimate)".
var scopeLine = regexp.MustCompile(`(?im)\b(?:scope|alcance)\b[\s*_]*\(?\s*(?:estimated?|estimad[oa]|estimaci[oó]n)\b|\b(?:estimated?|estimaci[oó]n\s+del?)\s+(?:scope|alcance)\b|^[^\n]*\b(?:scope|alcance)\b[^\n]*\((?:estimated?|estimad[oa]|estimaci[oó]n)\)`)

// routeChoice is a plan, build or design route a ▶ block offers, as a command
// or as an option's words, such as "A - (★) Plan EX-1".
var routeChoice = regexp.MustCompile(`(?i)(?:[/$@]|/skill:)(?:flow-build|flow-plan|create-design)\b|\b(?:plan(?:ear|ificar)?|build|construir|implement(?:ar)?|design|dise[nñ]ar)\b`)

// typedFlow is a flow's command the user typed, as a prompt that starts with
// its turn's prompt records it, with or without the host's command tags.
var typedFlow = regexp.MustCompile(`^\s*(?:<command-message>[^<]*</command-message>\s*)?(?:<command-name>)?(?:[/$@]|/skill:)(flow-(?:build|plan|verify|close|deploy)|create-design)\b`)

// startedFlow returns the flow the event at i starts: the user's typed
// command, read from the prompt of the turn whose first event i is, or a load
// of its skill.
func startedFlow(s auditSession, i int) string {
	if i == 0 || s.Turn[i] != s.Turn[i-1] {
		if m := typedFlow.FindStringSubmatch(s.Prompts[s.Turn[i]]); m != nil {
			return m[1]
		}
	}
	return loadedFlow(s.Trace.Events[i])
}

// routeOffer is a command that starts the plan, the build or the design.
var routeOffer = regexp.MustCompile(`(?:^|[\s\x60(>*_])(?:[/$@]|/skill:)(?:flow-build|flow-plan|create-design)\b`)

// offersRoute reports whether a message offers a route and whether the scope
// line comes before it. With a ▶ line, the offer is a ▶ block that the user
// answered with a reply that started the flow, or one that names a route
// command or a plan, build or design option, and the scope line must come
// before that ▶ line; a block the user bypassed with a typed command that
// offers none of them is no route.
// Without a ▶ line, a route command anywhere is the offer and the scope line
// may stand anywhere in the message, since an analysis can cite a command
// before its estimate.
func offersRoute(text string, answered bool) (offers, scoped bool) {
	if loc := nextStepMarker.FindStringIndex(text); loc != nil {
		if !answered && !routeChoice.MatchString(text[loc[0]:]) {
			return false, false
		}
		return true, scopeLine.MatchString(text[:loc[0]])
	}
	if !routeOffer.MatchString(text) {
		return false, false
	}
	return true, scopeLine.MatchString(text)
}

// routeScopeLine checks that the route out of hive-mode carries the scope
// estimate of its step 5. It judges each start of flow-plan, flow-build or
// create-design, the user's typed command or a load of its skill, that
// follows a load of hive-mode (a read, not a search) with no other flow
// started between them. The text judged is the assistant's text of the last
// earlier turn after that load, the offer the user answered: it fails when it
// offers the route without the scope line, and passes with it, as offersRoute
// sets; a ▶ block the user answered with a reply, such as "A", that loaded
// the flow is the offer whatever its options say. A last text that offers no
// route, such as an analysis the user answered with a typed command, is a
// review. With no earlier text, the
// flow's own turn decides: a scope line there passes, none is a review. A flow
// started with no hive-mode load before it is not judged.
func routeScopeLine(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "route_scope_line", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	events := s.Trace.Events
	var failed, review, passed []string
	hive := -1
	for i, e := range events {
		if e.Kind != "search" && loadsHiveMode(e) {
			hive = i
			continue
		}
		flow := startedFlow(s, i)
		if flow == "" {
			continue
		}
		start := hive
		hive = -1
		if start < 0 || (flow != "flow-plan" && flow != "flow-build" && flow != "create-design") {
			continue
		}
		offer, last, sameTurn := -1, -1, false
		var said []string
		for j := i - 1; j > start; j-- {
			if events[j].Kind != "text" || events[j].Role != "assistant" {
				continue
			}
			if s.Turn[j] == s.Turn[i] {
				sameTurn = sameTurn || scopeLine.MatchString(events[j].Text)
				continue
			}
			if offer >= 0 && s.Turn[j] != s.Turn[offer] {
				break
			}
			if last < 0 {
				last = j
			}
			offer = j
			said = append([]string{events[j].Text}, said...)
		}
		if offer < 0 {
			if sameTurn {
				passed = append(passed, regressionEvidence(events[i])+" scope line in the same turn")
			} else {
				review = append(review, regressionEvidence(events[i])+" "+flow+" started with no earlier offer and no scope line in its turn")
			}
			continue
		}
		typed := (i == 0 || s.Turn[i] != s.Turn[i-1]) && typedFlow.MatchString(s.Prompts[s.Turn[i]])
		offers, scoped := offersRoute(strings.Join(said, "\n"), !typed)
		switch {
		case scoped:
			passed = append(passed, regressionEvidence(events[last]))
		case offers:
			failed = append(failed, regressionEvidence(events[last])+" route to "+flow+" offered without a scope line")
		default:
			review = append(review, regressionEvidence(events[last])+" last message before "+flow+" offers no route")
		}
	}
	if len(failed) == 0 && len(review) > 0 {
		c.Status, c.Evidence = "review", review
		return c
	}
	return statusOf(c, failed, passed)
}
