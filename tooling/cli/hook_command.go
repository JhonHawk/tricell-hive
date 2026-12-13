package main

// hook_command.go is `hive hook <host> <event>`, the subcommand every host's
// hook (or plugin, or extension) runs. It reads the host's payload on stdin,
// tells which host really ran it, records the session map, and reports the
// event to the viewer or queues it. It never fails: hosts read a non-zero exit,
// and some read stdout, as a verdict or as model context, so every error and
// panic ends in exit 0. It prints nothing, with three exceptions. Antigravity's
// contract wants a JSON object from every hook: there every path, errors
// included, prints the smallest object its event accepts (antigravityReply).
// Codex adds what SessionStart prints to the model's developer context: there
// the main session's start prints Hive's entry (codex.DeveloperContext).
// PreToolUse runs only for the question tool (Claude Code's AskUserQuestion,
// Grok's ask_user_question, Codex's request_user_input): a card whose option labels leave the format of
// the questions leaf gets a deny decision whose reason tells the model how to
// fix it (cardFormatDenial). Every other PreToolUse prints nothing and, like
// the denial, sends no viewer event.
//
// The host named on the command line is only a hint: Grok and Cursor CLI also
// run the hooks registered in Claude Code's settings, with their own payloads.

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"tricell-hive/integrations/antigravity"
	"tricell-hive/integrations/claude"
	"tricell-hive/integrations/codex"
	"tricell-hive/integrations/cursor"
	"tricell-hive/integrations/grok"
	"tricell-hive/integrations/hostevent"
	"tricell-hive/integrations/opencode"
	"tricell-hive/integrations/pi"
	"tricell-hive/integrations/target"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/viewer"
)

const (
	hookInputLimit = 1 << 20
	// hookBudget bounds the whole run. Hosts kill a slow hook, and a Claude Code
	// SessionEnd hook may have 1.5 s: whatever is unfinished stays in the queues.
	hookBudgetDefault = 2 * time.Second
)

var (
	hookBudget = hookBudgetDefault
	hookNow    = time.Now
	// hookClock and hookAfter are the budget's clock and timer; tests replace
	// them so the budget is driven by observable events, not by sleeping.
	hookClock = time.Now
	hookAfter = time.After
)

type hookOptions struct{ home, stateDir string }

// antigravityReply is the object `hive hook antigravity <event>` prints, or ""
// when the first positional argument does not name Antigravity. It skips
// --home and --state-dir with their values, as runHook does, but tolerates a
// flag missing its value, so a malformed flag or an unknown event cannot hide
// the host.
func antigravityReply(args []string) string {
	var positional []string
	for i := 0; i < len(args); i++ {
		name, _, has := strings.Cut(args[i], "=")
		if name == "--home" || name == "--state-dir" {
			if !has {
				i++
			}
			continue
		}
		positional = append(positional, args[i])
	}
	if len(positional) == 0 || canonicalHookHost(positional[0]) != antigravity.HookHost {
		return ""
	}
	event := ""
	if len(positional) > 1 {
		event = positional[1]
	}
	return antigravity.Reply(event)
}

// runHook never returns an error and writes nothing to stderr. It writes nothing
// to stdout either, except the reply Antigravity's contract requires, the
// developer context of a Codex session's start and the denial of a question
// card out of format.
func runHook(args []string, stdin io.Reader) {
	reply := antigravityReply(args)
	defer func() {
		_ = recover()
		if reply != "" {
			_, _ = io.WriteString(os.Stdout, reply+"\n")
		}
	}()
	var opts hookOptions
	var positional []string
	for i := 0; i < len(args); i++ {
		name, value, has := strings.Cut(args[i], "=")
		switch name {
		case "--home", "--state-dir":
			if !has {
				if i+1 >= len(args) {
					return
				}
				i++
				value = args[i]
			}
			if name == "--home" {
				opts.home = value
			} else {
				opts.stateDir = value
			}
		default:
			positional = append(positional, args[i])
		}
	}
	if len(positional) != 2 {
		return
	}
	deps := viewIdentityDepsFn()
	done := make(chan struct{})
	run := newHookRun(hookClock().Add(hookBudget))
	go func() {
		defer close(done)
		defer func() { _ = recover() }()
		processHook(opts, positional[0], positional[1], stdin, deps, run)
	}()
	select {
	case <-done:
	case <-hookAfter(hookBudget):
		run.finish() // the budget ended: what is not delivered stays queued
	}
}

// cardFormatDenial returns the PreToolUse decision that denies a question card
// whose option labels leave the format, or "" to let the call run. A payload
// it cannot read lets the call run: an error here must never stop a question.
func cardFormatDenial(payload map[string]any) string {
	switch hostevent.Str(payload, "tool_name", "toolName") {
	case "AskUserQuestion", "ask_user_question", codex.QuestionToolMatcher:
	default:
		return ""
	}
	problem := hostevent.CardFormatProblem(payload)
	if problem == "" {
		return ""
	}
	// The reason says the user never saw the card: a model that reads the
	// denial as the user's rejection would drop the round instead of asking it.
	reason := hostevent.CardFormatDenialPrefix + problem + ". The user has not seen this card and gave no answer: " +
		"this denial is the host's required response. Fix the option labels as hive-core/messages/questions.md " +
		"«Channel» sets (each opens with its letter and a dash; a single choice marks its first option alone with " +
		"\"(★)\") and ask the same card again now, with the same IDs."
	out, err := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":            "PreToolUse",
		"permissionDecision":       "deny",
		"permissionDecisionReason": reason,
	}})
	if err != nil {
		return ""
	}
	return string(out)
}

// canonicalHookHost maps the host word on the command line to the viewer's host.
func canonicalHookHost(hint string) string {
	switch strings.ToLower(hint) {
	case "claude", "claude-code":
		return claude.HookHost
	case "codex":
		return codex.HookHost
	case "grok":
		return grok.HookHost
	case "opencode":
		return opencode.HookHost
	case "pi":
		return pi.HookHost
	case "cursor", "cursor-agent":
		return cursor.HookHost
	case "antigravity", "agy":
		return antigravity.HookHost
	}
	return ""
}

// detectHookHost tells which host ran the hook. The OpenCode plugin, the Pi
// extension and Antigravity's named hook are Hive's own entries and name themselves; for the others the payload
// and the environment win over the word on the command line, because Grok and
// Cursor CLI run hooks registered for Claude Code.
func detectHookHost(hint string, payload map[string]any, getenv func(string) string) string {
	host := canonicalHookHost(hint)
	switch host {
	case "", opencode.HookHost, pi.HookHost, antigravity.HookHost:
		return host
	}
	switch {
	case grok.IsHookPayload(payload, getenv):
		return grok.HookHost
	case cursor.IsHookPayload(payload):
		return cursor.HookHost
	}
	return host
}

func translateHook(host string, in hostevent.Input) []hostevent.Event {
	switch host {
	case claude.HookHost:
		return claude.HookEvents(in)
	case codex.HookHost:
		return codex.HookEvents(in)
	case grok.HookHost:
		return grok.HookEvents(in)
	case cursor.HookHost:
		return cursor.HookEvents(in)
	case opencode.HookHost:
		return opencode.HookEvents(in)
	case pi.HookHost:
		return pi.HookEvents(in)
	case antigravity.HookHost:
		return antigravity.HookEvents(in)
	}
	return nil
}

func processHook(opts hookOptions, hint, event string, stdin io.Reader, deps viewIdentityDeps, run *hookRun) {
	raw, err := io.ReadAll(io.LimitReader(stdin, hookInputLimit+1))
	if err != nil || len(raw) > hookInputLimit {
		return
	}
	payload := hostevent.Decode(raw)
	if payload == nil {
		return
	}
	host := detectHookHost(hint, payload, deps.getenv)
	if text := claudeLocalFacts(opts, host, event, payload, deps.getenv); text != "" {
		// Printed before any viewer work, like Codex's entry below.
		_, _ = io.WriteString(os.Stdout, text)
	}
	if host == codex.HookHost {
		// Printed before any viewer work, and from the home alone, so neither a
		// slow viewer nor a state folder that cannot be resolved costs the session
		// its developer context.
		text := codex.DeveloperContext(event, payload, codexSkillsDir(opts.home))
		if pointer := codexCompactPointer(opts, host, event, payload, deps.getenv); pointer != "" && len(text)+len(pointer) <= codex.DeveloperContextLimit {
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			text += pointer
		}
		text += codexLocalFacts(opts, host, event, payload, deps.getenv, hookNow())
		if text != "" {
			_, _ = io.WriteString(os.Stdout, text)
		}
	}
	if host == grok.HookHost {
		switch hostevent.Normalize(event) {
		case "posttooluse", "postcompact":
			// They carry the local facts only; the viewer gets nothing from them.
			if reply := grokLocalFacts(opts, event, payload, deps.getenv, hookNow()); reply != "" {
				_, _ = io.WriteString(os.Stdout, reply)
			}
			return
		}
	}
	if strings.EqualFold(event, "PreToolUse") {
		// Decided before any viewer work, which a tool call does not need.
		if reply := cardFormatDenial(payload); reply != "" {
			_, _ = io.WriteString(os.Stdout, reply+"\n")
		}
		return
	}
	events := translateHook(host, hostevent.Input{Event: event, Payload: payload, Getenv: deps.getenv})
	if len(events) == 0 {
		return
	}
	options := management.Options{Scope: "user", Home: opts.home, StateDir: opts.stateDir}
	_, state, err := management.NormalizeOptions(options)
	if err != nil {
		return
	}
	if abs, err := filepath.Abs(state); err == nil {
		state = abs
	}
	var built []viewer.TimelineHostEvent
	for n, ev := range events {
		if validateViewWorkSource(viewWorkSource{Host: viewer.TimelineHost(ev.Host), NativeSessionID: ev.SessionID}) != nil {
			continue
		}
		var hostStart time.Time
		if hookUsesMap(ev.Host) && n == 0 {
			// The map is written whether or not the viewer runs.
			hostStart, _ = recordSessionMap(state, deps, ev, hookNow())
		} else if hookUsesMap(ev.Host) && ev.OccurredAt.IsZero() {
			if pid, ok := findHostProcess(deps, ev.Host); ok && deps.processStart != nil {
				hostStart, _ = deps.processStart(pid)
			}
		}
		built = append(built, buildHostEvent(ev, hostStart))
	}
	sendHookEvents(options, state, built, run)
}

// codexSkillsDir is the user-scope Codex skills folder under home, or under the
// user's home when the hook got no --home, resolved as the installer resolves
// it; "" when no home can be found.
func codexSkillsDir(home string) string {
	if home == "" {
		var err error
		if home, err = os.UserHomeDir(); err != nil {
			return ""
		}
	}
	home, err := target.Canonical(home)
	if err != nil {
		return ""
	}
	return codex.SkillsDir(target.Config{Scope: "user", Home: home})
}

// hookOccurredAt is the time the event is reported with. The viewer derives the
// operation ID from the event's content, and stamps last activity with this
// time. A task event is reported with a time that is stable across runs and
// never the hook's clock: the host's own timestamp, the modification time of the
// host's transcript, the start time of the host process, then the Unix epoch. An
// activity-only event (a prompt, a stop, a subagent, a session start or end) has
// no such need, since applying activity twice only moves it forward: it takes
// the host's timestamp, then the transcript's, then the hook's clock, so the
// activity counts as it happens whatever the host reports.
func hookOccurredAt(ev hostevent.Event, hostStart time.Time) time.Time {
	if !ev.OccurredAt.IsZero() {
		return ev.OccurredAt.UTC()
	}
	if ev.TranscriptPath != "" {
		if st, err := os.Stat(ev.TranscriptPath); err == nil && st.Mode().IsRegular() {
			return st.ModTime().UTC()
		}
	}
	if !strings.HasPrefix(ev.Type, "task_") {
		return hookNow().UTC()
	}
	if !hostStart.IsZero() {
		return hostStart.UTC()
	}
	return time.Unix(0, 0).UTC()
}
