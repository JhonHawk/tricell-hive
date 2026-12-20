package hostevent

import (
	"regexp"
	"strconv"
)

var (
	// cardOptionLetter opens an option label of a question card: a capital
	// letter, a space, a dash and a space, as "A - (★) Accept".
	cardOptionLetter = regexp.MustCompile(`^[A-Z] - `)
	// cardOptionMark is the recommended mark of a label: the star right after
	// its letter, or the host's "(Recommended)" at its end. A star quoted later
	// in another option's name is not a mark.
	cardOptionMark = regexp.MustCompile(`^[A-Z] - \(★\)|(?i)\(recommended\)\s*$`)
)

// CardFormatDenialPrefix opens the reason of every question card the hook
// denies, so the session auditor can tell those results from a card the user
// saw.
const CardFormatDenialPrefix = "Hive card format: "

// CardOptionsOutOfFormat says why a question's option labels leave the card
// format, or "" when they keep it: each label opens with its own letter and a
// dash, and a single choice marks its first option, and only it, as
// recommended. The hook's denial states this format to the model, so it holds
// whether or not the guidance that also states it was read.
func CardOptionsOutOfFormat(labels []string, multi bool) string {
	seen := map[byte]bool{}
	for _, l := range labels {
		if !cardOptionLetter.MatchString(l) {
			return "an option without its letter and dash"
		}
		if seen[l[0]] {
			return "two options with the same letter"
		}
		seen[l[0]] = true
	}
	if multi {
		return ""
	}
	var marked []int
	for i, l := range labels {
		if cardOptionMark.MatchString(l) {
			marked = append(marked, i)
		}
	}
	switch {
	case len(marked) == 0:
		return "no option marked as recommended"
	case len(marked) > 1 || marked[0] != 0:
		return "the recommended mark is not on the first option alone"
	}
	return ""
}

// CardFormatProblem says why the question card a PreToolUse payload carries
// leaves the card format, naming the question by its number, or "" when every
// question keeps it or the payload holds no card it can read. It reads the
// tool input under tool_input (Claude Code) or toolInput (Grok), and the
// multi-select flag as multiSelect or multi_select.
func CardFormatProblem(payload map[string]any) string {
	input, ok := payload["tool_input"].(map[string]any)
	if !ok {
		input, _ = payload["toolInput"].(map[string]any)
	}
	questions, _ := input["questions"].([]any)
	for n, raw := range questions {
		q, _ := raw.(map[string]any)
		options, _ := q["options"].([]any)
		var labels []string
		for _, o := range options {
			if s, ok := o.(string); ok && s != "" {
				labels = append(labels, s)
			} else if m, ok := o.(map[string]any); ok {
				if s := Str(m, "label"); s != "" {
					labels = append(labels, s)
				}
			}
		}
		if len(labels) == 0 {
			continue
		}
		multi, _ := q["multiSelect"].(bool)
		if !multi {
			multi, _ = q["multi_select"].(bool)
		}
		if reason := CardOptionsOutOfFormat(labels, multi); reason != "" {
			return "question " + strconv.Itoa(n+1) + ": " + reason
		}
	}
	return ""
}
