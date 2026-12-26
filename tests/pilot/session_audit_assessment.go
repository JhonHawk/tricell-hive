package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"tricell-hive/integrations/hostevent"
)

var (
	// ticketKey is a Jira or Linear key in a prompt, such as PRK-20. Its
	// prefix is checked against standardPrefixes, which name standards and
	// algorithms that look like keys.
	ticketKey        = regexp.MustCompile(`(?:^|[^A-Za-z0-9_-])([A-Z]{2,}[A-Z0-9]*)-\d+\b`)
	standardPrefixes = map[string]bool{
		"UTF": true, "SHA": true, "ISO": true, "RFC": true, "CVE": true, "CWE": true, "MD": true,
		"AES": true, "RSA": true, "TLS": true, "SSL": true, "HTTP": true, "IEEE": true, "ECMA": true,
		"BCP": true, "PEP": true, "GPT": true, "WCAG": true, "ARIA": true, "ES": true,
	}
	// githubIssue is an issue number written next to the word issue or ticket.
	githubIssue = regexp.MustCompile(`(?i)\b(?:issue|ticket)\b[^\n#]{0,20}#\d+|#\d+[^\n#]{0,20}\b(?:issue|ticket)\b`)
	// hiveModeRead names the installed SKILL.md of hive-mode under a host's
	// skills folder; a read of the repository's own content/skills is research.
	hiveModeRead = regexp.MustCompile(`/\.[a-z]+/skills/hive-mode/SKILL\.md`)
	// ticketStatusRead is the playbook that reports a ticket's status, not an
	// assessment of it.
	ticketStatusRead = regexp.MustCompile(`hive-mode/playbooks/ticket-status\.md`)
	// hiveModeCommand is the hive-mode command typed at the start of the
	// prompt; the host injects the skill, so no event of the turn loads it.
	hiveModeCommand  = regexp.MustCompile(`^\s*(?:<command-message>[^<]*</command-message>\s*)?(?:<command-name>)?(?:[/$@]|/skill:)hive-mode(?:\s|<|$)`)
	recommendedLabel = regexp.MustCompile(`(?i)\(★\)|\((?:recommended|recomendad[oa])\)`)
)

// namesTicket reports whether a prompt names a ticket: a Jira or Linear key,
// or a GitHub issue number next to the word issue or ticket.
func namesTicket(prompt string) bool {
	for _, m := range ticketKey.FindAllStringSubmatch(prompt, -1) {
		if !standardPrefixes[m[1]] {
			return true
		}
	}
	return githubIssue.MatchString(prompt)
}

// loadsHiveMode reports whether an event loads the hive-mode skill: a skill
// call, or a read of its SKILL.md, also inside a shell command that reads
// several files.
func loadsHiveMode(e traceEvent) bool {
	switch e.Kind {
	case "skill_invocation":
		return e.Text == "hive-mode"
	case "read", "search":
		return hiveModeRead.MatchString(filepath.ToSlash(e.Path))
	case "shell":
		return hiveModeRead.MatchString(e.Command) && readCommand.MatchString(e.Command)
	}
	return false
}

func readsTicketStatus(e traceEvent) bool {
	switch e.Kind {
	case "read", "search":
		return ticketStatusRead.MatchString(filepath.ToSlash(e.Path))
	case "shell":
		return ticketStatusRead.MatchString(e.Command)
	}
	return false
}

// ticketAssessmentEnding checks how the assessment of a ticket closes. A turn
// is an assessment when the user's prompt names a ticket and the agent loads
// hive-mode in it; a turn that follows a flow command or reads the
// ticket-status playbook is not. The assessment must end with a question
// card, a next-step block or a flow command: without one it fails, and with an
// open question in prose it is flagged for review.
func ticketAssessmentEnding(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "ticket_assessment_ending", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	events := s.Trace.Events
	type turnState struct {
		load, closing, card int
		status              bool
	}
	turns := map[int]*turnState{}
	var order []int
	for i, e := range events {
		turn := s.Turn[i]
		st := turns[turn]
		if st == nil {
			st = &turnState{load: -1, closing: -1, card: -1}
			turns[turn] = st
			order = append(order, turn)
		}
		if st.load < 0 && hiveModeCommand.MatchString(s.Prompts[turn]) {
			st.load = i
		}
		switch {
		case readsTicketStatus(e):
			st.status = true
		case st.load < 0 && loadsHiveMode(e):
			st.load = i
		case st.load >= 0 && e.Kind == "question":
			st.card = i
		case st.load >= 0 && e.Kind == "text" && e.Role == "assistant":
			st.closing = i
		}
	}
	var failed, review, passed []string
	for _, turn := range order {
		st := turns[turn]
		prompt := s.Prompts[turn]
		if st.load < 0 || st.status || st.closing < 0 && st.card < 0 || !namesTicket(prompt) || flowCommand.MatchString(prompt) {
			continue
		}
		if st.card > st.closing {
			passed = append(passed, regressionEvidence(events[st.card])+" card")
			continue
		}
		e := events[st.closing]
		switch {
		case strings.Contains(e.Text, "▶") || flowCommand.MatchString(e.Text):
			passed = append(passed, fmt.Sprintf("%s next-step block", regressionEvidence(e)))
		case asksTheUser.MatchString(codeOrLink.ReplaceAllString(e.Text, "")):
			review = append(review, regressionEvidence(e))
		default:
			failed = append(failed, regressionEvidence(e))
		}
	}
	if len(failed) == 0 && len(review) > 0 {
		c.Status, c.Evidence = "review", review
		return c
	}
	return statusOf(c, failed, passed)
}

// cardAnswers counts the questions of a session's cards: how many were
// answered with one of their options, and how many of those chose the
// recommended one. It is informative and never a criterion.
type cardAnswers struct {
	Answered    int `json:"answered"`
	Recommended int `json:"recommended"`
}

// cardAnswersOf reads every question card and its result. An empty card, a
// free-text answer and a multiple choice do not count as answered with an
// option.
func cardAnswersOf(s auditSession) cardAnswers {
	var out cardAnswers
	events := s.Trace.Events
	for i, e := range events {
		if e.Kind != "question" || len(e.Input) == 0 {
			continue
		}
		result, ok := cardResult(events, i)
		if !ok {
			continue
		}
		var in struct {
			Questions []struct {
				ID          string
				Question    string
				MultiSelect bool
				Options     []struct{ Label string }
			}
		}
		if json.Unmarshal(e.Input, &in) != nil {
			continue
		}
		for _, q := range in.Questions {
			if q.MultiSelect {
				continue
			}
			var labels []string
			for _, o := range q.Options {
				labels = append(labels, o.Label)
			}
			label := chosenLabel(s.Host, result, q.ID, q.Question, labels)
			if label == "" {
				continue
			}
			out.Answered++
			if recommendedLabel.MatchString(label) {
				out.Recommended++
			}
		}
	}
	return out
}

// cardResult returns the text of the result of the call at qi.
func cardResult(events []traceEvent, qi int) (string, bool) {
	for i := qi + 1; i < len(events); i++ {
		if events[i].Kind == "tool_result" && events[i].ID == events[qi].ID {
			return events[i].Text, true
		}
	}
	return "", false
}

// chosenLabel returns the option label a result records for a question, or ""
// when the answer is empty, free text or absent. Claude writes each answer as
// "question"="label"; Codex answers {"answers":{"<id>":{"answers":["label"]}}}.
func chosenLabel(host, result, id, question string, labels []string) string {
	switch host {
	case "claude":
		for _, l := range labels {
			if strings.Contains(result, fmt.Sprintf("%q=%q", question, l)) || strings.Contains(result, `"`+question+`"="`+l+`"`) {
				return l
			}
		}
	case "codex":
		var v struct {
			Answers map[string]struct{ Answers []string }
		}
		if json.Unmarshal([]byte(strings.TrimSpace(result)), &v) != nil {
			return ""
		}
		given := v.Answers[id].Answers
		if len(given) != 1 {
			return ""
		}
		for _, l := range labels {
			if given[0] == l {
				return l
			}
		}
	}
	return ""
}

// cardOptionFormat checks the option labels of every waiting question card a
// session shows, answered or not: each opens with its letter and a dash, and
// a single choice marks its first option, and only it, as recommended. Codex's
// request_user_input_async does not wait for the answer and is not judged, nor
// is a card the host refused, such as for invalid input, since the user never
// saw it. The
// evidence gives the card's line and the question's number in it, never its
// text or its ID, which the model writes.
func cardOptionFormat(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "card_option_format", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	var failed, passed []string
	for i, e := range s.Trace.Events {
		if e.Kind != "question" || e.Tool == "request_user_input_async" || cardNeverShown(s.Trace.Events, i) {
			continue
		}
		for n, raw := range list(decodeInput(e)["questions"]) {
			q := object(raw)
			var labels []string
			for _, o := range list(q["options"]) {
				if label := str(object(o)["label"]); label != "" {
					labels = append(labels, label)
				} else if label := str(o); label != "" {
					labels = append(labels, label)
				}
			}
			if len(labels) == 0 {
				continue
			}
			name := fmt.Sprintf("question %d", n+1)
			multi, _ := q["multiSelect"].(bool)
			if reason := hostevent.CardOptionsOutOfFormat(labels, multi); reason != "" {
				failed = append(failed, fmt.Sprintf("%s %s: %s", regressionEvidence(e), name, reason))
			} else {
				passed = append(passed, fmt.Sprintf("%s %s", regressionEvidence(e), name))
			}
		}
	}
	return statusOf(c, failed, passed)
}

// cardRefusedInput matches the error a host returns when it refuses a card's
// input before showing it, such as Claude Code's InputValidationError. Other
// errors, such as a timeout, close a card the user saw.
var cardRefusedInput = regexp.MustCompile(`(?i)InputValidationError|invalid (?:input|arguments)`)

// cardNeverShown reports whether the host refused the card at qi before the
// user saw it: its result is an input validation error, or the denial of
// Hive's card-format hook, whatever error flag the host gives it.
func cardNeverShown(events []traceEvent, qi int) bool {
	if events[qi].ID == "" {
		return false
	}
	for i := qi + 1; i < len(events); i++ {
		if events[i].Kind == "tool_result" && events[i].ID == events[qi].ID {
			r := events[i]
			if strings.Contains(r.Text, hostevent.CardFormatDenialPrefix) {
				return true
			}
			return r.Success != nil && !*r.Success && cardRefusedInput.MatchString(r.Text)
		}
	}
	return false
}

// gateCount is what one kind of stop, or all of them, shows in a session:
// asked, answered with an option and answered with the recommended one count
// per question; stops and the waits count per stop, a card or a message, so a
// card of two questions waits once. A wait is the time from the stop to the
// user's answer; WaitsObserved says how many stops had both times, and the
// seconds are null when none did. AnswersUnread counts the questions of a host
// whose card answers the auditor does not read (Grok's), which are not zero
// answers: answered and recommended leave them out.
type gateCount struct {
	Asked          int      `json:"asked"`
	Answered       int      `json:"answered"`
	Recommended    int      `json:"recommended"`
	AnswersUnread  int      `json:"answers_unread,omitempty"`
	Stops          int      `json:"stops"`
	WaitsObserved  int      `json:"waits_observed"`
	WaitSeconds    *float64 `json:"wait_seconds"`
	MaxWaitSeconds *float64 `json:"max_wait_seconds"`
	// Runs is set only under gateSingleDecisionRuns.
	Runs int `json:"runs,omitempty"`
	// WithoutReason is set only under gateAfterBuildStart: the questions whose
	// Situation does not open with the reason of the stop.
	WithoutReason int `json:"without_reason,omitempty"`
}

// gateAnswers maps each kind of stop to its count, plus gateAllStops, which
// counts each stop and its wait once however many kinds it holds.
type gateAnswers map[string]gateCount

const gateAllStops = "all_stops"

// Three measures count stops a second time, as all_stops does, and are no kind:
// gateAuthorizationLike holds the decision questions that open by asking for an
// authorization, an approximation read from the question's first words,
// gateSingleDecisionRuns the stops of each run of gateRunLength or more stops
// in a row that each ask one decision or scope permission, and
// gateAfterBuildStart the questions asked while flow-build, flow-verify or
// flow-deploy was under way, as gateFlowsOf reads it, except validations,
// findings and next-step blocks, which those flows ask at a moment of their own.
const (
	gateAuthorizationLike  = "authorization_like"
	gateSingleDecisionRuns = "single_decision_runs"
	gateAfterBuildStart    = "after_build_start"
	gateRunLength          = 3
)

// gateTypes are the kinds of stop, in the order a report lists them.
var gateTypes = []string{"delivery", "review", "security_review", "validation", "effects", "findings", "decision", "route", "other"}

func newGateAnswers() gateAnswers {
	g := gateAnswers{gateAllStops: {}, gateAuthorizationLike: {}, gateSingleDecisionRuns: {}, gateAfterBuildStart: {}}
	for _, t := range gateTypes {
		g[t] = gateCount{}
	}
	return g
}

// addWait adds one observed wait.
func (c *gateCount) addWait(sec float64) {
	c.WaitsObserved++
	total := sec
	if c.WaitSeconds != nil {
		total += *c.WaitSeconds
	}
	total = math.Round(total*1000) / 1000
	c.WaitSeconds = &total
	if c.MaxWaitSeconds == nil || sec > *c.MaxWaitSeconds {
		c.MaxWaitSeconds = &sec
	}
}

// add sums another count into c.
func (c *gateCount) add(o gateCount) {
	c.Asked += o.Asked
	c.Answered += o.Answered
	c.Recommended += o.Recommended
	c.AnswersUnread += o.AnswersUnread
	c.Stops += o.Stops
	c.Runs += o.Runs
	c.WithoutReason += o.WithoutReason
	c.WaitsObserved += o.WaitsObserved
	if o.WaitSeconds != nil {
		total := *o.WaitSeconds
		if c.WaitSeconds != nil {
			total += *c.WaitSeconds
		}
		total = math.Round(total*1000) / 1000
		c.WaitSeconds = &total
	}
	if o.MaxWaitSeconds != nil && (c.MaxWaitSeconds == nil || *o.MaxWaitSeconds > *c.MaxWaitSeconds) {
		max := *o.MaxWaitSeconds
		c.MaxWaitSeconds = &max
	}
}

// withoutIdle drops the kinds a session never asked, which the default output
// leaves out to stay small; all_stops stays, and --full keeps every kind.
func (g gateAnswers) withoutIdle() gateAnswers {
	out := gateAnswers{}
	for k, c := range g {
		if k == gateAllStops || c.Stops > 0 || c.Asked > 0 {
			out[k] = c
		}
	}
	return out
}

// add sums another session's counts into g.
func (g gateAnswers) add(o gateAnswers) {
	for k, v := range o {
		c := g[k]
		c.add(v)
		g[k] = c
	}
}

type gateQuestion struct {
	kind                  string
	answered, recommended bool
	// unread says the host's answer format is not read, so answered and
	// recommended stay false without meaning nobody answered.
	unread bool
	// authorization says a decision's wording opens by asking for one.
	authorization bool
	// reasoned says its Situation opens with the reason of the stop.
	reasoned bool
}

type gateStop struct {
	questions []gateQuestion
	wait      *float64
	// turn and at place the stop: its user turn and its event's index.
	turn, at int
	// otherWork is the user turn that answered the stop's next-step block with
	// a new request, or 0.
	otherWork int
}

var (
	// gateTitleID classifies a stop by the ID or header its title line holds:
	// H<n> is a finding and D<n> a decision, or a route when a ▶ block holds it.
	gateFindingTitle  = regexp.MustCompile(`^[\W_]*H\d+\b`)
	gateDecisionTitle = regexp.MustCompile(`^[\W_]*D\d+\b`)
	// The headers of the gate questions, in English and Spanish; security
	// is checked before review since its title holds both words.
	gateSecurityTitle   = regexp.MustCompile(`(?i)security|seguridad`)
	gateReviewTitle     = regexp.MustCompile(`(?i)review|revisi`)
	gateDeliveryTitle   = regexp.MustCompile(`(?i)deliver|entrega`)
	gateValidationTitle = regexp.MustCompile(`(?i)validat|validaci`)
	gateEffectsTitle    = regexp.MustCompile(`(?i)effect|efecto|scope permission|permiso de (?:[áa]mbito|alcance)`)
	// gateAuthorizationWords opens the wording of a question that asks for an
	// authorization, such as "¿Autorizas el acceso?" or "Do you authorize it?".
	gateAuthorizationWords = regexp.MustCompile(`(?i)^[\s*_"“«¿]*(?:do you )?(?:authori[sz]|autoriz)`)
	// gateRoundTitle is a round's title line in text, "❓ **<title>** -", at the
	// start of a line; a ❓ inside a paragraph opens no stop.
	gateRoundTitle = regexp.MustCompile(`(?m)^[ \t>#*_-]*❓\x{FE0F}?[ \t]*\**([^*\n]+?)\**[ \t]+[—–-]`)
	// gateCardTitle is the same title inside a card's question text.
	gateCardTitle = regexp.MustCompile(`❓\x{FE0F}?[ \t]*\**([^*\n]+?)\**[ \t]+[—–-]`)
	gateDelivery  = regexp.MustCompile(`(?i)\b(?:interactive|automatic|ready|hold)\b`)
	gateNumber    = regexp.MustCompile(`^\s*(\d{1,2})\s*[.!]?\s*$`)
	// gateLetters is a reply made only of option letters, with or without the
	// decision's or gate question's ID, such as "A, B", "D3 A y D4 B" or "G1 B"; bareReply covers the
	// single letter, the number and the acceptance.
	gateLetters       = regexp.MustCompile(`(?i)^\s*(?:(?:[DG]\d+[\s:=-]*)?[a-e]\b(?:[\s,;.+&/]|and\b|y\b)*)+$`)
	gateLetterPattern = regexp.MustCompile(`(?i)(?:\b([DG]\d+)[\s:=-]*)?\b([a-e])\b`)
	// gateBlockID is the decision or gate question ID a block's title opens with.
	gateBlockID = regexp.MustCompile(`^[\W_]*([DG]\d+)\b`)
	// gateTypedFlow is a reply that is a flow's command, as the host records a
	// typed command or the user writes it, with the flow it starts.
	gateCommandArgs = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)
	gateTypedFlow   = regexp.MustCompile(`^\s*(?:<command-message>[^<]*</command-message>\s*)?(?:<command-name>)?(?:[/$@]|/skill:)(flow-(?:build|plan|figma-design|verify|close|deploy)|create-design)\b`)
)

// gateKindByTitle returns the kind a title names, or "" when it names none.
// route says a ▶ block holds the title.
func gateKindByTitle(title string, route bool) string {
	switch {
	case gateFindingTitle.MatchString(title):
		return "findings"
	case gateDecisionTitle.MatchString(title) && route:
		return "route"
	case gateDecisionTitle.MatchString(title):
		return "decision"
	case gateSecurityTitle.MatchString(title):
		return "security_review"
	case gateReviewTitle.MatchString(title):
		return "review"
	case gateDeliveryTitle.MatchString(title):
		return "delivery"
	case gateValidationTitle.MatchString(title):
		return "validation"
	case gateEffectsTitle.MatchString(title):
		return "effects"
	}
	return ""
}

// gateKindByOptions classifies a stop that has no title of its own by the
// words of its options.
func gateKindByOptions(options string) string {
	seen := map[string]bool{}
	for _, w := range gateDelivery.FindAllString(options, -1) {
		seen[strings.ToLower(w)] = true
	}
	switch {
	case strings.Contains(options, "hive-review-security"):
		return "security_review"
	case strings.Contains(options, "hive-review-code") || strings.Contains(options, "Native:") || strings.Contains(options, "Nativa:"):
		return "review"
	case len(seen) >= 2:
		return "delivery"
	}
	return "other"
}

// gateKind returns the kind of a stop: its title decides, and only a stop
// whose title names no kind is read by its options.
func gateKind(title string, route bool, options string) string {
	if k := gateKindByTitle(strings.TrimSpace(title), route); k != "" {
		return k
	}
	return gateKindByOptions(options)
}

// gateAsksAuthorization reports whether a decision's wording, the text after
// its title's dash, opens by asking for an authorization. Only a decision
// counts: a scope permission is already an effects stop.
func gateAsksAuthorization(kind, wording string) bool {
	return kind == "decision" && gateAuthorizationWords.MatchString(wording)
}

// gateElapsed returns the seconds between two normalized times, and false when
// either is missing or the second is earlier.
func gateElapsed(from, to string) (float64, bool) {
	if from == "" || to == "" {
		return 0, false
	}
	a, errA := time.Parse(auditTimeLayout, from)
	b, errB := time.Parse(auditTimeLayout, to)
	if errA != nil || errB != nil || b.Before(a) {
		return 0, false
	}
	return b.Sub(a).Seconds(), true
}

// gateCardStops reads the question cards of a session as stops. A card the host
// refused, and Codex's async card, which does not wait, are not stops.
func gateCardStops(s auditSession) []gateStop {
	var stops []gateStop
	events := s.Trace.Events
	for i, e := range events {
		if e.Kind != "question" || len(e.Input) == 0 || e.Tool == "request_user_input_async" || cardNeverShown(events, i) {
			continue
		}
		var in struct {
			Questions []struct {
				ID, Header, Question, Prompt string
				MultiSelect                  bool
				Options                      []struct{ Label, Description string }
			}
		}
		if json.Unmarshal(e.Input, &in) != nil || len(in.Questions) == 0 {
			continue
		}
		result, answeredCard := cardResult(events, i)
		stop := gateStop{turn: s.Turn[i], at: i}
		for _, q := range in.Questions {
			var labels []string
			var words strings.Builder
			for _, o := range q.Options {
				labels = append(labels, o.Label)
				words.WriteString(o.Label + "\n" + o.Description + "\n")
			}
			title, text := q.Header, q.Question
			if text == "" {
				text = q.Prompt
			}
			wording := text
			if m := gateCardTitle.FindStringSubmatchIndex(text); m != nil {
				title, wording = text[m[2]:m[3]], text[m[1]:]
			}
			question := gateQuestion{kind: gateKind(title, false, words.String()), unread: s.Host == "grok"}
			question.authorization = gateAsksAuthorization(question.kind, wording)
			question.reasoned = gateStopReason.MatchString(text)
			if answeredCard && !q.MultiSelect && !question.unread {
				if label := chosenLabel(s.Host, result, q.ID, q.Question, labels); label != "" {
					question.answered = true
					question.recommended = recommendedLabel.MatchString(label)
				}
			}
			stop.questions = append(stop.questions, question)
		}
		if answeredCard {
			for j := i + 1; j < len(events); j++ {
				if events[j].Kind == "tool_result" && events[j].ID == e.ID {
					if sec, ok := gateElapsed(e.Time, events[j].Time); ok {
						stop.wait = &sec
					}
					break
				}
			}
		}
		stops = append(stops, stop)
	}
	return stops
}

// gateBlock is one question a message asks in text: a ❓ title line or a ▶
// line, with the text up to the next one.
type gateBlock struct {
	title string
	route bool
	body  string
}

// recommends reports whether the block names a recommended reply: an option
// marked (★), or a title that says (recommended), as a next-step block's does.
func (b gateBlock) recommends() bool {
	if recommendedLabel.MatchString(b.title) {
		return true
	}
	for _, starred := range gateOptions(b.body) {
		if starred {
			return true
		}
	}
	return false
}

// asks reports whether the block waits on a reply: it lists options or names a
// command to run. A ▶ block that lists neither, such as "▶ Closed", asks
// nothing.
func (b gateBlock) asks() bool {
	return !b.route || len(gateOptions(b.body)) > 0 || flowCommand.MatchString(b.body)
}

func gateBlocksOf(text string) []gateBlock {
	type start struct {
		at    int
		title string
		route bool
	}
	var starts []start
	for _, m := range gateRoundTitle.FindAllStringSubmatchIndex(text, -1) {
		starts = append(starts, start{at: m[0], title: text[m[2]:m[3]]})
	}
	for _, m := range nextStepMarker.FindAllStringIndex(text, -1) {
		line := text[m[1]:]
		if nl := strings.IndexByte(line, '\n'); nl >= 0 {
			line = line[:nl]
		}
		starts = append(starts, start{at: m[0], title: strings.Trim(line, " \t*_"), route: true})
	}
	sort.Slice(starts, func(a, b int) bool { return starts[a].at < starts[b].at })
	var blocks []gateBlock
	for i, st := range starts {
		end := len(text)
		if i+1 < len(starts) {
			end = starts[i+1].at
		}
		if b := (gateBlock{title: st.title, route: st.route, body: text[st.at:end]}); b.asks() {
			blocks = append(blocks, b)
		}
	}
	return blocks
}

// gateOptions returns the letters of a block's option lines and whether each
// is the recommended one.
func gateOptions(body string) map[byte]bool {
	options := map[byte]bool{}
	for _, line := range optionLine.FindAllString(body, -1) {
		if l := strings.TrimLeft(line, " \t\r\n#>*-"); l != "" {
			options[l[0]] = strings.Contains(line, "★")
		}
	}
	return options
}

// gateChoice is what a reply gives one block: the option letter it names, or
// 0, and whether it accepts the block's recommended reply.
type gateChoice struct {
	letter byte
	accept bool
}

// gateNewRequest reports whether a reply is a request of its own: not a typed
// flow command, an acceptance, a number or a row of letters.
func gateNewRequest(reply string) bool {
	return reply != "" && !gateTypedFlow.MatchString(reply) && !gateLetters.MatchString(reply) && !bareReply.MatchString(reply)
}

// gateReplyChoices returns what the reply gives each block. Only a typed flow
// command, a reply that bareReply recognizes or a row of letters answers; a
// longer message is a new request. A letter with a decision's ID goes to the
// block with that ID; letters with none go in order, and only when there is one
// for each block.
func gateReplyChoices(reply string, blocks []gateBlock) []gateChoice {
	choices := make([]gateChoice, len(blocks))
	switch {
	case gateTypedFlow.MatchString(reply):
		m := gateTypedFlow.FindStringSubmatchIndex(reply)
		flow, args := reply[m[2]:m[3]], reply[m[1]:]
		if a := gateCommandArgs.FindStringSubmatch(reply); a != nil {
			args = a[1]
		}
		command := `(?:^|[^\w.])(?:[/$@]|/skill:)` + regexp.QuoteMeta(flow)
		named := regexp.MustCompile(command + `\b`)
		exact := named
		if words := strings.Fields(args); len(words) > 0 {
			exact = regexp.MustCompile(command + `\s+` + strings.Join(quoteAll(words), `\s+`) + `(?:$|[^\w])`)
		}
		for n, b := range blocks {
			if b.route {
				choices[n] = gateTypedChoice(b.body, named, exact)
			}
		}
	case gateLetters.MatchString(reply):
		tokens := gateLetterPattern.FindAllStringSubmatch(reply, -1)
		withID := false
		for _, t := range tokens {
			withID = withID || t[1] != ""
		}
		letter := func(t []string) byte { return byte(strings.ToUpper(t[2])[0]) }
		switch {
		case withID:
			for _, t := range tokens {
				for n, b := range blocks {
					if id := gateBlockID.FindStringSubmatch(b.title); t[1] != "" && id != nil && strings.EqualFold(id[1], t[1]) && choices[n].letter == 0 {
						choices[n].letter = letter(t)
						break
					}
				}
			}
		case len(tokens) == len(blocks):
			for n, t := range tokens {
				choices[n].letter = letter(t)
			}
		}
	case !bareReply.MatchString(reply):
	case gateNumber.MatchString(reply):
		var num int
		fmt.Sscanf(strings.TrimSpace(reply), "%d", &num)
		if len(blocks) == 1 && num >= 1 && num <= 26 {
			choices[0].letter = byte('A' + num - 1)
		}
	default:
		for n := range choices {
			choices[n].accept = true
		}
	}
	return choices
}

// gateTypedChoice reads a typed flow command against one next-step block. The
// command written with the same arguments decides first, then the only place
// naming the flow: outside the option lines it accepts the block's recommended
// reply, on an option line it chooses that option.
func gateTypedChoice(body string, named, exact *regexp.Regexp) gateChoice {
	outside := optionLine.ReplaceAllString(body, "")
	for _, pattern := range []*regexp.Regexp{exact, named} {
		if pattern.MatchString(outside) {
			return gateChoice{accept: true}
		}
		var letters []byte
		for _, line := range optionLine.FindAllString(body, -1) {
			if l := strings.TrimLeft(line, " \t\r\n#>*-"); l != "" && pattern.MatchString(line) {
				letters = append(letters, l[0])
			}
		}
		if len(letters) == 1 {
			return gateChoice{letter: letters[0]}
		}
	}
	return gateChoice{}
}

func quoteAll(words []string) []string {
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = regexp.QuoteMeta(w)
	}
	return quoted
}

// gateTurnContinues reports whether the turn of the event at i goes on after
// it: a later message or tool call, but not a result, a card the host refused
// or Codex's async card, none of which waits. A message the turn goes on after
// is not where the user was stopped; a waiting card after it is its own stop.
func gateTurnContinues(s auditSession, i int) bool {
	events := s.Trace.Events
	for j := i + 1; j < len(events) && s.Turn[j] == s.Turn[i]; j++ {
		e := events[j]
		if e.Kind == "tool_result" || e.Kind == "question" && (e.Tool == "request_user_input_async" || cardNeverShown(events, j)) {
			continue
		}
		return true
	}
	return false
}

// gateTextStops reads the rounds and next-step blocks the assistant wrote in
// text. The answer is the next typed message of the user, which a host's task
// notification is not; a message a card follows in its turn is the card's.
func gateTextStops(s auditSession) []gateStop {
	var stops []gateStop
	lastTurn := 0
	for t := range s.Prompts {
		if t > lastTurn {
			lastTurn = t
		}
	}
	for i, e := range s.Trace.Events {
		if e.Kind != "text" || e.Role != "assistant" || gateTurnContinues(s, i) {
			continue
		}
		blocks := gateBlocksOf(e.Text)
		if len(blocks) == 0 {
			continue
		}
		reply, replyTurn := "", 0
		for t := s.Turn[i] + 1; t <= lastTurn; t++ {
			if p := strings.TrimSpace(s.Prompts[t]); p != "" && !s.Notifications[t] {
				reply, replyTurn = p, t
				break
			}
		}
		choices := gateReplyChoices(reply, blocks)
		stop := gateStop{turn: s.Turn[i], at: i}
		for n, b := range blocks {
			options := gateOptions(b.body)
			q := gateQuestion{kind: gateKind(b.title, b.route, b.body), reasoned: gateStopReason.MatchString(b.body)}
			if m := gateRoundTitle.FindStringIndex(b.body); m != nil && !b.route {
				q.authorization = gateAsksAuthorization(q.kind, b.body[m[1]:])
			}
			switch star, ok := options[choices[n].letter]; {
			case choices[n].accept && replyTurn > 0:
				q.answered, q.recommended = true, b.recommends()
			case ok && choices[n].letter != 0:
				q.answered, q.recommended = true, star
			}
			stop.questions = append(stop.questions, q)
			if b.route && gateNewRequest(reply) {
				stop.otherWork = replyTurn
			}
		}
		if sec, ok := gateElapsed(e.Time, s.PromptTimes[replyTurn]); ok && replyTurn > 0 {
			stop.wait = &sec
		}
		stops = append(stops, stop)
	}
	return stops
}

// gateAnswersOf counts the stops of a session by kind: what was asked and
// answered, per question, and how long the user took, per stop. It is
// informative and never a criterion; card_answers stays as it was.
func gateAnswersOf(s auditSession) gateAnswers {
	out := newGateAnswers()
	if child(s) {
		return out
	}
	stops := append(gateCardStops(s), gateTextStops(s)...)
	out[gateSingleDecisionRuns] = gateSingleDecisionRunsOf(s, stops)
	out[gateAfterBuildStart] = gateAfterBuildStartOf(s, stops)
	for _, stop := range stops {
		kinds := map[string]bool{}
		all := out[gateAllStops]
		for _, q := range stop.questions {
			if q.authorization {
				a := out[gateAuthorizationLike]
				a.Asked++
				if q.answered {
					a.Answered++
				}
				if q.recommended {
					a.Recommended++
				}
				out[gateAuthorizationLike] = a
				kinds[gateAuthorizationLike] = true
			}
			c := out[q.kind]
			c.Asked++
			all.Asked++
			if q.answered {
				c.Answered++
				all.Answered++
			}
			if q.recommended {
				c.Recommended++
				all.Recommended++
			}
			if q.unread {
				c.AnswersUnread++
				all.AnswersUnread++
			}
			out[q.kind] = c
			kinds[q.kind] = true
		}
		for k := range kinds {
			c := out[k]
			c.Stops++
			if stop.wait != nil {
				c.addWait(*stop.wait)
			}
			out[k] = c
		}
		all.Stops++
		if stop.wait != nil {
			all.addWait(*stop.wait)
		}
		out[gateAllStops] = all
	}
	return out
}

// gateFlowName is a flow that marks where a session is, under its current name
// or one it had before. hive-mode is not one: it sends the work to a flow.
const gateFlowName = `(flow-(?:research|plan|build|verify|deploy|close|figma-design)|create-design)`

var (
	// gateStopReason is a question's Situation that opens with one of the six
	// reasons «When to stop» lists, such as "Situation: Reason 4: only you can
	// sign in there"; a card holds it inside its question's text.
	gateStopReason = regexp.MustCompile(`(?i)(?:situation|situaci[oó]n)[\s*_]*:[\s*_]*(?:reason|motivo)\s+[1-6]\b`)
	// gateFlowFile is an installed flow's SKILL.md or stage packet, which a flow
	// resumed after a compaction may load without its SKILL.md.
	gateFlowFile = regexp.MustCompile(`/\.[a-z]+/skills/` + gateFlowName + `/(?:SKILL|stage(?:-[a-z]+)?)\.md`)
	// gateFlowPrompt is a prompt that opens with a flow's command.
	gateFlowPrompt = regexp.MustCompile(`^\s*(?:<command-message>[^<]*</command-message>\s*)?(?:<command-name>)?(?:[/$@]|/skill:)` + gateFlowName + `\b`)
	gateFlowSkill  = regexp.MustCompile(`^` + gateFlowName + `$`)
)

// gateFlowRead returns the flow whose file an event reads, or "". A command
// that searches the file, or names it without reading it, loads nothing.
func gateFlowRead(e traceEvent) string {
	var parts []string
	switch e.Kind {
	case "read":
		parts = []string{filepath.ToSlash(e.Path)}
	case "shell":
		for _, part := range commandParts.Split(e.Command, -1) {
			if readCommand.MatchString(part) && !partialRead.MatchString(part) {
				parts = append(parts, part)
			}
		}
	}
	flow := ""
	for _, part := range parts {
		for _, m := range gateFlowFile.FindAllStringSubmatch(part, -1) {
			flow = m[1]
		}
	}
	return flow
}

// gateFlowsOf returns, for each event, the flow under way: the last one the
// session loaded, by a command that opens a prompt, a skill call or a read of
// its files, until the user answers a next-step block with a new request. A
// plan reads flow-verify and flow-deploy to write its steps, so while flow-plan
// is under way, only a command or a call starts those two.
func gateFlowsOf(s auditSession, stops []gateStop) []string {
	otherWork := map[int]bool{}
	for _, stop := range stops {
		if stop.otherWork > 0 {
			otherWork[stop.otherWork] = true
		}
	}
	events := s.Trace.Events
	flows := make([]string, len(events))
	flow, turn := "", 0
	for i, e := range events {
		for ; turn <= s.Turn[i]; turn++ {
			if otherWork[turn] {
				flow = ""
			}
			if m := gateFlowPrompt.FindStringSubmatch(s.Prompts[turn]); m != nil && !s.Notifications[turn] {
				flow = m[1]
			}
		}
		if e.Kind == "skill_invocation" && gateFlowSkill.MatchString(e.Text) {
			flow = e.Text
		}
		if read := gateFlowRead(e); read != "" && (flow != "flow-plan" || read != "flow-verify" && read != "flow-deploy") {
			flow = read
		}
		flows[i] = flow
	}
	return flows
}

// gateAfterBuildStartOf counts the stops that asked something after the build
// started, as gateAfterBuildStart sets, and the questions among them that name
// no reason. It is an approximation: a question about other work counts too when
// the session took that work up inside the flow, with no next-step block before
// it, and a question of the same work is missed when the user's new request
// continued it without loading its flow again, or when the session had read
// flow-plan's files only to consult them.
func gateAfterBuildStartOf(s auditSession, stops []gateStop) gateCount {
	flows := gateFlowsOf(s, stops)
	var out gateCount
	for _, stop := range stops {
		switch flows[stop.at] {
		case "flow-build", "flow-verify", "flow-deploy":
		default:
			continue
		}
		asked := 0
		for _, q := range stop.questions {
			if q.kind == "validation" || q.kind == "findings" || q.kind == "route" {
				continue
			}
			asked++
			if q.answered {
				out.Answered++
			}
			if q.recommended {
				out.Recommended++
			}
			if q.unread {
				out.AnswersUnread++
			}
			if !q.reasoned {
				out.WithoutReason++
			}
		}
		if asked == 0 {
			continue
		}
		out.Asked += asked
		out.Stops++
		if stop.wait != nil {
			out.addWait(*stop.wait)
		}
	}
	return out
}

// gateSingleDecisionRunsOf counts the runs of gateRunLength or more stops in a
// row that each ask exactly one question, a decision or an effect: the stops of
// those runs, and their waits. Stops follow each other in event order, so cards
// asked one after another inside a turn count as text rounds across turns do.
// A stop that asks several questions or another kind ends a run, and so does a
// user turn with no stop; a task notification is no turn.
func gateSingleDecisionRunsOf(s auditSession, stops []gateStop) gateCount {
	byTurn := map[int][]gateStop{}
	for _, stop := range stops {
		byTurn[stop.turn] = append(byTurn[stop.turn], stop)
	}
	var turns []int
	for t := range s.Prompts {
		if !s.Notifications[t] {
			turns = append(turns, t)
		}
	}
	sort.Ints(turns)
	var out gateCount
	var run []gateStop
	closeRun := func() {
		if len(run) >= gateRunLength {
			out.Runs++
			for _, stop := range run {
				out.Stops++
				out.Asked++
				if stop.wait != nil {
					out.addWait(*stop.wait)
				}
			}
		}
		run = nil
	}
	for _, t := range turns {
		in := byTurn[t]
		if len(in) == 0 {
			closeRun()
			continue
		}
		sort.Slice(in, func(a, b int) bool { return in[a].at < in[b].at })
		for _, stop := range in {
			if len(stop.questions) == 1 && (stop.questions[0].kind == "decision" || stop.questions[0].kind == "effects") {
				run = append(run, stop)
				continue
			}
			closeRun()
		}
	}
	closeRun()
	return out
}

// --audit-gates: sum the gate_answers of the sessions given and print one row
// per kind of stop. A session that cannot be read is skipped and counted; its
// name and reason come with --full, which also prints a row per session.

func formatGateSeconds(v *float64) string {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.1f", *v)
}

func gateRow(w io.Writer, label string, c gateCount) {
	answered, recommended := fmt.Sprint(c.Answered), fmt.Sprint(c.Recommended)
	if c.AnswersUnread > 0 {
		answered, recommended = answered+"+?", recommended+"+?"
	}
	fmt.Fprintf(w, "%-18s %6d %6d %8s %11s %6d %10s %9s\n", label, c.Stops, c.Asked, answered, recommended, c.WaitsObserved, formatGateSeconds(c.WaitSeconds), formatGateSeconds(c.MaxWaitSeconds))
}

func gateHeader(w io.Writer, label string) {
	fmt.Fprintf(w, "%-18s %6s %6s %8s %11s %6s %10s %9s\n", label, "stops", "asked", "answered", "recommended", "waits", "wait_s", "max_wait_s")
}

func auditGatesMain(host string, paths []string, opts auditOptions, full bool, stdout io.Writer) error {
	if len(paths) == 0 {
		return fmt.Errorf("--audit-gates requires at least one session path")
	}
	total := newGateAnswers()
	var rows, skipped []string
	read := 0
	for _, path := range paths {
		h := host
		if h == "" {
			h = auditHostFromPath(path)
		}
		label := sessionLabel(path)
		if strings.HasSuffix(path, ".zst") || h == "" {
			skipped = append(skipped, label+" · compressed or host unknown; decompress it or pass --host")
			continue
		}
		s, err := loadAuditSession(path, h, opts)
		if err != nil {
			skipped = append(skipped, label+" · "+err.Error())
			continue
		}
		g := gateAnswersOf(s)
		total.add(g)
		read++
		var line strings.Builder
		gateRow(&line, label, g[gateAllStops])
		rows = append(rows, line.String())
	}
	fmt.Fprintf(stdout, "Gate answers · %d of %d sessions read · %d skipped\n", read, len(paths), len(skipped))
	gateHeader(stdout, "kind")
	for _, k := range append(append([]string{}, gateTypes...), gateAllStops) {
		if c := total[k]; k == gateAllStops || c.Stops > 0 || c.Asked > 0 {
			gateRow(stdout, k, c)
		}
	}
	if c := total[gateAuthorizationLike]; c.Asked > 0 {
		gateRow(stdout, gateAuthorizationLike, c)
	}
	if c := total[gateAfterBuildStart]; c.Asked > 0 {
		gateRow(stdout, gateAfterBuildStart, c)
	}
	fmt.Fprintln(stdout, "Waits count only stops with both times; a stop holding several kinds waits once in each and once in all_stops.")
	if total[gateAuthorizationLike].Asked > 0 {
		fmt.Fprintln(stdout, "authorization_like: decision questions whose wording opens by asking for an authorization, also counted in decision; read from their first words, so approximate.")
	}
	if c := total[gateAfterBuildStart]; c.Asked > 0 {
		fmt.Fprintf(stdout, "after_build_start: questions asked while flow-build, flow-verify or flow-deploy was under way, also counted in their kind; validations, findings and next-step blocks are left out. A flow lasts until another loads or the user answers a next-step block with a new request, so approximate: other work taken up inside the flow counts, and work a new request continues without loading its flow is missed. %d of %d name no reason to stop.\n", c.WithoutReason, c.Asked)
	}
	if c := total[gateSingleDecisionRuns]; c.Runs > 0 {
		noun := "runs"
		if c.Runs == 1 {
			noun = "run"
		}
		fmt.Fprintf(stdout, "single_decision_runs: %d %s of %d or more stops in a row that each ask one decision or scope permission · %d stops · %s s waiting\n", c.Runs, noun, gateRunLength, c.Stops, formatGateSeconds(c.WaitSeconds))
	}
	if total[gateAllStops].AnswersUnread > 0 {
		fmt.Fprintf(stdout, "+? marks %d questions on a host whose card answers are not read (Grok): their answers are not observed, not zero.\n", total[gateAllStops].AnswersUnread)
	}
	if !full {
		if len(skipped) > 0 || read > 0 {
			fmt.Fprintln(stdout, "--full lists each session and each skipped one.")
		}
		return nil
	}
	fmt.Fprintln(stdout)
	gateHeader(stdout, "session (all_stops)")
	for _, r := range rows {
		fmt.Fprint(stdout, r)
	}
	for _, sk := range skipped {
		fmt.Fprintln(stdout, "skipped: "+sk)
	}
	return nil
}
