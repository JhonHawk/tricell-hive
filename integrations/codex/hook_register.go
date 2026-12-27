package codex

import (
	"path/filepath"

	"tricell-hive/integrations/hostevent"
	"tricell-hive/integrations/target"
)

// QuestionToolMatcher names Codex's waiting question tool. Codex matches a
// pattern of letters, digits and underscores against the tool name exactly, so
// request_user_input_async, which returns at once, is left out.
const QuestionToolMatcher = "request_user_input"

// SessionEventsFile is where Hive registers `hive hook codex <event>`:
// hooks.json in the Codex home. Stop and SubagentStop are never registered:
// Codex expects JSON on their standard output, and the hook prints nothing for
// them. SessionStart's statusMessage names the developer context that hook also
// prints, so the user approves it knowing it adds instructions for the model,
// and UserPromptSubmit's names the local facts it adds to a session's first
// prompt.
// PreToolUse runs only for the question tool, so the hook can deny a card out of
// format. Hive never writes the trust Codex asks for; the user approves the
// hook in /hooks.
func SessionEventsFile(c target.Config) hostevent.JSONHookFile {
	return hostevent.JSONHookFile{
		Word:   "codex",
		Path:   filepath.Join(c.CodexHome, "hooks.json"),
		Events: []string{"SessionStart", "UserPromptSubmit", "SubagentStart", "SessionEnd", "PreToolUse"},
		// Codex caps SessionEnd at 3 s; larger values emit a startup warning.
		Timeouts: map[string]int{"SessionEnd": 3},
		Matchers: map[string]string{"PreToolUse": QuestionToolMatcher},
		// Codex's /hooks screen names a hook by its statusMessage.
		StatusMessages: map[string]string{
			"SessionStart":     "Hive: add message formats as developer context and report session start",
			"UserPromptSubmit": "Hive: add the HIVE.local.md facts at the first prompt and report prompt activity",
			"SubagentStart":    "Hive: report subagent start to the viewer",
			"SessionEnd":       "Hive: report session end to the viewer",
			"PreToolUse":       "Hive: send a question card out of format back to the model to fix",
		},
	}
}
