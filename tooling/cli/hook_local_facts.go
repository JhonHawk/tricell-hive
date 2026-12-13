package main

// hook_local_facts.go puts the local facts block (integrations/localfacts) in
// the model's context through each host's hook channel, so the HIVE.local.md
// files reach the agent without it having to read them.
//
//   - Claude Code adds SessionStart's plain stdout to the context: the block is
//     printed at the start of a main session's history (startup, clear,
//     compact, or no source), not on resume or fork, whose history holds it.
//   - Codex adds UserPromptSubmit's plain stdout to the context (codex-rs
//     0.177.1 hooks/src/events/user_prompt_submit.rs), and its SessionStart
//     output already carries Hive's developer context: the block goes with the
//     first prompt of each main-session history that lacks it, kept to one copy
//     by a per-session marker that a new, cleared or compacted start removes and
//     a resumed or forked start claims. A compaction's start also names the
//     files, since an automatic compaction continues the turn with no prompt.
//   - Grok's SessionStart output never reaches the model, and it fires no
//     SessionStart on compaction; PostToolUse's
//     hookSpecificOutput.additionalContext does (Grok 2.0.15 docs, 10-hooks.md
//     «PostToolUse Output»). The block goes with the first tool call of a main
//     session and again after each PostCompact, which removes the marker. A
//     new or cleared session has its own sessionId, so it starts unmarked; a
//     reopened one (load) keeps its marker.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"tricell-hive/integrations/claude"
	"tricell-hive/integrations/codex"
	"tricell-hive/integrations/grok"
	"tricell-hive/integrations/hostevent"
	"tricell-hive/integrations/localfacts"
	"tricell-hive/tooling/management"
)

// hookHomeDir is the home whose machine file applies: the hook's --home,
// else $HOME (%USERPROFILE% on Windows) read through getenv, so a test's
// environment decides it rather than the developer's home.
func hookHomeDir(opts hookOptions, getenv func(string) string) string {
	if opts.home != "" {
		return opts.home
	}
	if home := getenv("HOME"); home != "" {
		return home
	}
	return getenv("USERPROFILE")
}

// claudeLocalFacts returns what `hive hook claude SessionStart` prints for a
// Claude Code session, or "" for any other host, event or start source.
func claudeLocalFacts(opts hookOptions, host, event string, payload map[string]any, getenv func(string) string) string {
	if host != claude.HookHost || hostevent.Normalize(event) != "sessionstart" {
		return ""
	}
	switch hostevent.Str(payload, "source") {
	case "", "startup", "clear", "compact":
	default:
		return ""
	}
	block := localfacts.Block(hostevent.Str(payload, "cwd"), hookHomeDir(opts, getenv), getenv)
	if block == "" {
		return ""
	}
	return strings.TrimRight(block, "\n") + "\n"
}

// hookStateDir is the absolute state folder the hook's options name, or ""
// when it cannot be resolved.
func hookStateDir(opts hookOptions) string {
	_, state, err := management.NormalizeOptions(management.Options{Scope: "user", Home: opts.home, StateDir: opts.stateDir})
	if err != nil || state == "" {
		return ""
	}
	if abs, err := filepath.Abs(state); err == nil {
		return abs
	}
	return state
}

// codexLocalFacts keeps the delivery marker of a Codex main session and returns
// what the event prints: the block for the first UserPromptSubmit since the
// marker was removed, "" otherwise. A subagent's event (agent_id) touches
// nothing, and a state folder that cannot be resolved delivers nothing.
func codexLocalFacts(opts hookOptions, host, event string, payload map[string]any, getenv func(string) string, now time.Time) string {
	if host != codex.HookHost || hostevent.ID(payload["agent_id"]) != "" {
		return ""
	}
	session := hostevent.Str(payload, "session_id")
	switch hostevent.Normalize(event) {
	case "sessionstart":
		state := hookStateDir(opts)
		switch hostevent.Str(payload, "source") {
		case "", "startup", "clear", "compact":
			localfacts.Reset(state, codex.HookHost, session)
		default: // resume, fork: the history carried holds the block
			localfacts.Claim(state, codex.HookHost, session, now)
		}
		return ""
	case "userpromptsubmit":
		cwd := hostevent.Str(payload, "cwd")
		block := localfacts.Block(cwd, hookHomeDir(opts, getenv), getenv)
		if block == "" || !localfacts.Claim(hookStateDir(opts), codex.HookHost, session, now) {
			return ""
		}
		return strings.TrimRight(block, "\n") + "\n"
	}
	return ""
}

// codexCompactPointer is the line a Codex main session's SessionStart after a
// compaction adds after Hive's entry, naming the local facts files; "" for any
// other event or start source, or when neither file exists.
func codexCompactPointer(opts hookOptions, host, event string, payload map[string]any, getenv func(string) string) string {
	if host != codex.HookHost || hostevent.Normalize(event) != "sessionstart" || hostevent.ID(payload["agent_id"]) != "" || hostevent.Str(payload, "source") != "compact" {
		return ""
	}
	return localfacts.Pointer(hostevent.Str(payload, "cwd"), hookHomeDir(opts, getenv), getenv)
}

// grokLocalFacts handles Grok's PostToolUse and PostCompact for the local
// facts and returns what the hook prints: for the first PostToolUse of a main
// session since its marker was removed, the JSON reply that hands the block to
// the model; "" otherwise. The files are those of workspaceRoot, since a tool
// event's cwd is the directory its step ran in. PostCompact removes the marker. An event inside a
// subagent (subagentType) touches nothing, and a state folder that cannot be
// resolved delivers nothing.
func grokLocalFacts(opts hookOptions, event string, payload map[string]any, getenv func(string) string, now time.Time) string {
	if hostevent.Str(payload, "subagentType", "subagent_type") != "" {
		return ""
	}
	session := hostevent.Str(payload, "sessionId", "session_id")
	switch hostevent.Normalize(event) {
	case "postcompact":
		localfacts.Reset(hookStateDir(opts), grok.HookHost, session)
	case "posttooluse":
		block := localfacts.Block(hostevent.Str(payload, "workspaceRoot", "workspace_root", "cwd"), hookHomeDir(opts, getenv), getenv)
		if block == "" || !localfacts.Claim(hookStateDir(opts), grok.HookHost, session, now) {
			return ""
		}
		var reply strings.Builder
		enc := json.NewEncoder(&reply)
		enc.SetEscapeHTML(false) // the tag stays literal for the session audit
		if enc.Encode(map[string]any{"hookSpecificOutput": map[string]string{
			"hookEventName":     "PostToolUse",
			"additionalContext": block,
		}}) != nil {
			return ""
		}
		return reply.String()
	}
	return ""
}
