package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type planCommand struct {
	line, turn int
	flow       string
}

var directFlow = regexp.MustCompile(`^\s*<command-message>(flow-plan|flow-build|create-design)</command-message>\s*<command-name>/(flow-plan|flow-build|create-design)</command-name>\s*(?:<command-args>|$)`)

// String prompts aren't trace events. Add their commands only to the two
// plan checks so that other criteria keep their original events and turns.
func withPlanCommands(s auditSession) auditSession {
	if len(s.planCommands) == 0 {
		return s
	}
	var events []traceEvent
	var turns []int
	i := 0
	for _, cmd := range s.planCommands {
		for i < len(s.Trace.Events) && s.Trace.Events[i].Line < cmd.line {
			events = append(events, s.Trace.Events[i])
			turns = append(turns, s.Turn[i])
			i++
		}
		events = append(events, traceEvent{Line: cmd.line, Kind: "skill_invocation", Text: cmd.flow})
		turns = append(turns, cmd.turn)
	}
	events = append(events, s.Trace.Events[i:]...)
	turns = append(turns, s.Turn[i:]...)
	s.Trace.Events, s.Turn = events, turns
	return s
}

type reviewReturn struct {
	line   int
	status string
}

func (s *auditSession) noteReviewReturn(line int, text string) {
	for strings.HasPrefix(strings.TrimSpace(text), "<task-notification>") {
		notification, rest, closed := strings.Cut(text, "</task-notification>")
		s.recordReviewNotification(line, notification, closed && strings.Count(notification, "<task-notification>") == 1)
		if !closed {
			return
		}
		text = rest
	}
}

func (s *auditSession) recordReviewNotification(line int, text string, complete bool) {
	id := notificationToolUse.FindStringSubmatch(text)
	if id == nil {
		return
	}
	if s.childReturns == nil {
		s.childReturns = map[string]reviewReturn{}
	}
	if _, exists := s.childReturns[id[1]]; exists {
		return
	}
	_, rest, _ := strings.Cut(text, "<status>")
	status, _, _ := strings.Cut(rest, "</status>")
	_, rest, _ = strings.Cut(text, "<result>")
	result, _, closed := strings.Cut(rest, "</result>")
	if !complete || status == "completed" && (!closed || strings.TrimSpace(result) == "") {
		status = ""
	}
	s.childReturns[id[1]] = reviewReturn{line, status}
}

var (
	draftPlan       = regexp.MustCompile(`(?m)^\|[ \t]*Status[ \t]*\|[ \t]*Draft\b`)
	repoName        = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	taskHeading     = regexp.MustCompile(`(?m)^###\s+T\d+\b`)
	planScope       = regexp.MustCompile(`(?m)^\|\s*Review scope\s*\|\s*(standard|swarm):\s*([^|\n]+)\|`)
	standaloneBuild = regexp.MustCompile(`(?m)^[ \t>*_\x60-]*(?:[/$@]|/skill:)(?:flow-build|create-design)\b`)
)

func writesPlan(e traceEvent) bool {
	if e.Success != nil && !*e.Success {
		return false
	}
	var paths []string
	switch e.Kind {
	case "write", "write_item":
		paths = []string{e.Path}
	case "shell":
		paths = shellWrites(e.Command)
	}
	for _, path := range paths {
		path = strings.Trim(path, "'\"")
		if strings.HasSuffix(path, ".plan.md") && strings.Contains("/"+filepath.Clean(path), "/_support/") {
			return true
		}
	}
	return false
}

func offersBuild(e traceEvent) bool {
	return e.Role == "assistant" && e.Kind == "text" && (standaloneBuild.MatchString(e.Text) || nextStepMarker.MatchString(e.Text) && buildRoute.MatchString(e.Text))
}

func savedPlanReview(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "saved_plan_review", Status: "not_observed", Evidence: []string{}}
	if child(s) {
		return c
	}
	var failed, review, passed []string
	events := s.Trace.Events
	start, save := -1, -1
	ambiguous := false
	for i, e := range events {
		flow := loadedFlow(e)
		switch {
		case flow == "flow-plan":
			if start < 0 {
				start = i
			}
		case writesPlan(e):
			ambiguous = save >= 0
			save = i
		case flow == "flow-build" || flow == "create-design" || offersBuild(e):
			if save >= 0 {
				status, reason := planReviewAt(s, start, save, i, ambiguous)
				evidence := fmt.Sprintf("%s plan saved on line %d: %s", regressionEvidence(e), events[save].Line, reason)
				switch status {
				case "fail":
					failed = append(failed, evidence)
				case "review":
					review = append(review, evidence)
				case "pass":
					passed = append(passed, evidence)
				}
			}
			start, save = -1, -1
		case flow != "":
			start, save = -1, -1
		}
	}
	return rerunStatus(c, failed, review, passed)
}

// Zero means exempt, -1 unknown. A legacy plan still needs at least one
// review, but the transcript alone cannot certify how many were due.
func planReviewCount(text string) int {
	header, _, _ := strings.Cut(text, "\n## ")
	scopes := planScope.FindAllStringSubmatch(header, 2)
	if len(scopes) != 1 {
		return -1
	}
	scope := scopes[0]
	repos := map[string]bool{}
	for _, repo := range strings.Split(scope[2], ",") {
		repo = strings.TrimSpace(repo)
		if !repoName.MatchString(repo) || repos[repo] {
			return -1
		}
		repos[repo] = true
	}
	if scope[1] == "standard" {
		return min(len(repos), 3)
	}
	tasks := taskHeading.Split(text, -1)[1:]
	if len(tasks) == 0 {
		return -1
	}
	for _, task := range tasks {
		body, _, _ := strings.Cut(task, "\n## ")
		if strings.Count(body, "**Risk:") != 1 || !strings.Contains(body+"\n", "\n**Risk:** none\n") {
			return 1
		}
	}
	return 0
}

// A handoff can name only a ticket. An explicit file must match the
// reviewed path, including its directory, and so must the reviewer's brief.
func planReferences(text, path string) (named, other bool) {
	for word := range strings.FieldsSeq(text) {
		if !strings.Contains(word, ".plan.md") {
			continue
		}
		word = strings.Trim(word, "\x60\"'<>()[],:")
		if strings.TrimSuffix(word, ".") != path {
			return named, true
		}
		named = true
	}
	return named, false
}

func planArguments(s auditSession, i int) string {
	e := s.Trace.Events[i]
	if e.Kind != "skill_invocation" {
		var commands []string
		for line := range strings.Lines(e.Text) {
			if match := buildRoute.FindStringIndex(line); match != nil {
				commands = append(commands, line[match[1]:])
			}
		}
		return strings.Join(commands, " ")
	}
	if e.Tool != "" {
		return str(decodeInput(e)["args"])
	}
	_, args, _ := strings.Cut(s.Prompts[s.Turn[i]], "<command-args>")
	args, _, _ = strings.Cut(args, "</command-args>")
	return args
}

func planReviewAt(s auditSession, start, save, handoff int, ambiguous bool) (string, string) {
	events := s.Trace.Events[:handoff]
	file := events[save]
	text := writtenText(file)
	header, _, _ := strings.Cut(text, "\n## ")
	required := planReviewCount(text)
	receipt, ok := resultOf2(events, save)
	if start < 0 || start >= save || ambiguous || s.Host != "claude" || file.Tool != "Write" || !ok || file.Success == nil || !draftPlan.MatchString(header) {
		return "review", "check the plan's origin and review history"
	}
	target := planArguments(s, handoff)
	if _, other := planReferences(target, file.Path); other {
		return "review", "handoff names a different or ambiguous plan"
	}
	tickets := ticketIDPattern.FindAllString(planArguments(s, start)+" "+file.Path, -1)
	args := strings.TrimLeft(target, " \t\r\n\x60*_")
	if id := ticketIDPattern.FindStringIndex(args); id != nil && id[0] == 0 &&
		len(tickets) > 0 && !slices.Contains(tickets, args[:id[1]]) {
		return "review", "handoff names another ticket"
	}
	if required == 0 {
		return "not_observed", ""
	}
	duringPlan := func(line int) bool { return line >= events[start].Line && line < s.Trace.Events[handoff].Line }
	if slices.ContainsFunc(s.compactions, duringPlan) || slices.ContainsFunc(s.Trace.MalformedLines, duringPlan) {
		return "review", "incomplete transcript during Plan"
	}
	seen := map[string]bool{}
	completed := 0
	for i := save + 1; i < handoff; i++ {
		e := events[i]
		if !childLaunch(e) {
			continue
		}
		role := roleArgument(e)
		if role != "hive-review-plan" && strings.HasPrefix(role, "hive-") {
			continue
		}
		input := decodeInput(e)
		named, other := planReferences(str(input["prompt"]), file.Path)
		if role != "hive-review-plan" || e.Line <= receipt.Line || e.ID == "" || seen[e.ID] || !named || other {
			return "review", "unclear reviewer assignment"
		}
		seen[e.ID] = true
		result, ok := resultOf2(events, i)
		if !ok || result.Success == nil {
			return "review", "missing reviewer receipt"
		}
		if !*result.Success {
			continue
		}
		flag := input["run_in_background"]
		background := truth(flag) || strings.EqualFold(str(flag), "true")
		output := strings.TrimSpace(result.Text)
		if s.asyncReceipts[result.Line] || background || strings.HasPrefix(output, "Async agent launched") || strings.HasPrefix(output, "async_launched") {
			r := s.childReturns[e.ID]
			if r.line == 0 || r.line >= s.Trace.Events[handoff].Line {
				continue
			}
			switch r.status {
			case "completed":
				if r.line <= e.Line {
					return "review", "unclear notification order"
				}
			case "failed", "cancelled", "stopped":
				continue
			default:
				return "review", "incomplete review notification"
			}
		} else if output == "" {
			return "review", "empty reviewer result"
		}
		completed++
	}
	if completed == 0 {
		return "fail", "no completed plan review before handoff"
	}
	if required < 0 {
		return "review", "unknown repository coverage"
	}
	if completed < required {
		return "fail", "too few completed reviews before handoff"
	}
	if required != 1 || completed != 1 || len(seen) != 1 {
		return "review", "verify repository assignments and rereads"
	}
	return "pass", "plan reviewer returned before handoff"
}
