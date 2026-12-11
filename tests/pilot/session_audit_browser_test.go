package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// browserTranscript writes a Claude Code session whose assistant makes the
// given tool calls, each answered with a plain result.
func browserTranscript(t *testing.T, calls ...map[string]any) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(`{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Check the page."}}` + "\n")
	for i, call := range calls {
		use, err := json.Marshal(map[string]any{"type": "tool_use", "id": fmt.Sprintf("b%d", i), "name": call["name"], "input": call["input"]})
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, `{"type":"assistant","timestamp":"2026-01-01T10:00:%02d.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_%d","model":"claude-example-1","role":"assistant","content":[%s]}}`+"\n", 2+2*i, i, use)
		fmt.Fprintf(&b, `{"type":"user","timestamp":"2026-01-01T10:00:%02d.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"b%d","content":"ok","is_error":false}]}}`+"\n", 3+2*i, i)
	}
	b.WriteString(`{"type":"assistant","timestamp":"2026-01-01T10:00:59.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_end","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Done."}]}}` + "\n")
	return b.String()
}

func shell(command string) map[string]any {
	return map[string]any{"name": "Bash", "input": map[string]any{"command": command, "description": "example"}}
}

func brief(prompt string) map[string]any {
	return map[string]any{"name": "Agent", "input": map[string]any{"subagent_type": "hive-review-ux", "description": "UX review", "prompt": prompt}}
}

func TestBrowserWindowCriteria(t *testing.T) {
	dir := t.TempDir()
	headedConfig := filepath.Join(dir, "headed.json")
	if err := os.WriteFile(headedConfig, []byte(`{"executablePath": "/Applications/Browser.app", "headed": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	missingConfig := filepath.Join(dir, "gone.json")
	t.Setenv("HOME", t.TempDir())
	project := t.TempDir()
	for _, name := range []string{"agent-browser.json", "headed.json"} {
		if err := os.WriteFile(filepath.Join(project, name), []byte(`{"headed": true}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const visible, checks = "visible_browser_outside_user_window", "checks_in_visible_browser"
	cases := []struct {
		name, criterion, want string
		calls                 []map[string]any
		inProject             bool
	}{
		{"a window on another session", visible, "fail", []map[string]any{shell("timeout 45 agent-browser --headed --session work-1 open http://localhost:3000 >/dev/null")}, false},
		{"a window through a headed config named in a variable", visible, "fail", []map[string]any{shell(`AB="agent-browser --session main-1 --config ` + headedConfig + `"; $AB auth login staff > /dev/null 2>&1; echo "login $?"`)}, false},
		{"a window through the environment on the default session", visible, "fail", []map[string]any{shell("AGENT_BROWSER_HEADED=1 agent-browser open http://localhost:3000")}, false},
		{"the user's window", visible, "pass", []map[string]any{shell("timeout 45 agent-browser --headed --session tryit-project-0123456789abcdef open http://localhost:3000")}, false},
		{"the user's window named by an exported variable", visible, "pass", []map[string]any{shell("export AGENT_BROWSER_SESSION=tryit-project-1; AGENT_BROWSER_HEADED=true agent-browser open http://localhost:3000")}, false},
		{"a config file gone since the session", visible, "review", []map[string]any{shell("agent-browser --session work-1 --config " + missingConfig + " open http://localhost:3000")}, false},
		{"a brief that tells the child to open a window", visible, "fail", []map[string]any{brief("Sign in with your own session: `agent-browser --session <yours> --config ~/.example/headed.json --headed auth login staff`. Close your browser session when done.")}, false},
		{"a brief that hands the child the user's window", visible, "review", []map[string]any{brief("Read the page in `agent-browser --session tryit-project-1 get url`.")}, false},
		{"a brief that forbids a window in prose", visible, "not_observed", []map[string]any{brief("Run agent-browser without --headed, in a session of your own.")}, false},
		{"a search that names a headed launch", visible, "not_observed", []map[string]any{shell(`rg -n "agent-browser --headed" notes.md; echo 'agent-browser --headed open x'`)}, false},
		{"Playwright inline with headless off", visible, "fail", []map[string]any{shell(`node -e 'require("playwright").chromium.launch({headless: false})'`)}, false},
		{"a script fed on standard input that only edits text naming the option", visible, "not_observed", []map[string]any{shell("python3 -I - <<'PY'\ns = open('a.go').read().replace('x', 'headless: false')\nopen('a.go', 'w').write(s)\nPY")}, false},
		{"Playwright fed on standard input with headless off", visible, "fail", []map[string]any{shell("node <<'EOF'\nconst { chromium } = require('playwright');\nchromium.launch({ headless: false });\nEOF")}, false},
		{"Python Playwright inline with headless off", visible, "fail", []map[string]any{shell(`python3 -c 'from playwright.sync_api import sync_playwright; sync_playwright().start().chromium.launch(headless=False)'`)}, false},
		{"a Python script that writes JavaScript launch text", visible, "not_observed", []map[string]any{shell("python3 -I - <<'PY'\nopen('t.js', 'w').write(\"chromium.launch({ headless: false })\")\nPY")}, false},
		{"Playwright tests run headed", visible, "fail", []map[string]any{shell("npx playwright test --headed")}, false},
		{"a script written with headless off", visible, "review", []map[string]any{{"name": "Write", "input": map[string]any{"file_path": "/tmp/preview.js", "content": "chromium.launch({ headless: !live })"}}}, false},
		{"source that only names the option", visible, "not_observed", []map[string]any{{"name": "Write", "input": map[string]any{"file_path": "/work/audit.go", "content": "pattern := `headless\\s*[:=]\\s*(?:false|!)` // headless: false"}}}, false},
		{"headless checks only", visible, "not_observed", []map[string]any{shell("timeout 45 agent-browser --session work-1 screenshot /tmp/a.png")}, false},

		{"a window turned off with a separate false", visible, "not_observed", []map[string]any{shell("agent-browser --headed false --session work-1 open http://localhost:3000")}, false},
		{"a window through the config variable", visible, "fail", []map[string]any{shell("AGENT_BROWSER_CONFIG=" + headedConfig + " agent-browser --session work-1 open http://localhost:3000")}, false},
		{"a window through the project's config", visible, "fail", []map[string]any{shell("agent-browser --session work-1 open http://localhost:3000")}, true},
		{"the project's window config overridden on the command line", visible, "not_observed", []map[string]any{shell("agent-browser --headed=false --session work-1 open http://localhost:3000")}, true},
		{"a window through a config path relative to the session", visible, "fail", []map[string]any{shell("agent-browser --session work-1 --config ./headed.json open http://localhost:3000")}, true},
		{"a timeout with its own options", visible, "fail", []map[string]any{shell("timeout -k 5 45 agent-browser --headed --session work-1 open http://localhost:3000")}, false},
		{"a window opened inside a command substitution", visible, "fail", []map[string]any{shell("url=$(agent-browser --headed --session work-1 get url); echo $url")}, false},
		{"a search for launch code next to unrelated inline code", visible, "not_observed", []map[string]any{shell(`node -e 'console.log(1)'; rg -n 'chromium.launch({ headless: false })' src`)}, false},
		{"a script edited with headless off in several places", visible, "review", []map[string]any{{"name": "MultiEdit", "input": map[string]any{"file_path": "/work/preview.ts", "edits": []any{map[string]any{"old_string": "a", "new_string": "chromium.launch({ headless: false })"}}}}}, false},
		{"a brief that quotes a window to forbid it", visible, "review", []map[string]any{brief("Never run `agent-browser --headed open http://localhost:3000`; stay headless.")}, false},
		{"a brief that forbids one thing and then asks for a window", visible, "fail", []map[string]any{brief("Do not touch the user's window; run `agent-browser --headed --session work-1 open http://localhost:3000`.")}, false},
		{"a window after an assignment from a command substitution", visible, "fail", []map[string]any{shell("SID=$(uuidgen) agent-browser --headed --session work-1 open http://localhost:3000")}, false},
		{"Playwright fed through a here-string", visible, "fail", []map[string]any{shell(`node <<< 'require("playwright").chromium.launch({headless: false})'`)}, false},
		{"calls that open nothing under a headed project config", visible, "not_observed", []map[string]any{shell("command -v agent-browser; agent-browser --version; agent-browser --session work-1 close")}, true},
		{"a batch with a blank command", checks, "pass", []map[string]any{shell(`agent-browser --headed --session tryit-project-1 batch "open http://localhost:3000" " "`)}, false},
		{"a capture in the user's window turned on with a separate true", checks, "fail", []map[string]any{shell("agent-browser --headed true --session tryit-project-1 screenshot /tmp/a.png")}, false},
		{"a recording in the user's window", checks, "fail", []map[string]any{shell("agent-browser --headed --session tryit-project-1 record start /tmp/a.webm")}, false},
		{"a capture inside a batch in the user's window", checks, "fail", []map[string]any{shell(`agent-browser --headed --session tryit-project-1 batch "open http://localhost:3000" "screenshot /tmp/a.png"`)}, false},
		{"a capture in the user's window", checks, "fail", []map[string]any{shell("agent-browser --headed --session tryit-project-1 open http://localhost:3000"), shell("agent-browser --headed --session tryit-project-1 screenshot /tmp/a.png")}, false},
		{"a viewport set in a window opened earlier", checks, "fail", []map[string]any{shell("agent-browser --headed --session main-1 open http://localhost:3000"), shell(`A="timeout 45 agent-browser --session main-1"; $A get url; $A set viewport 1280 900 >/dev/null`)}, false},
		{"a snapshot in the user's window", checks, "review", []map[string]any{shell("agent-browser --headed --session tryit-project-1 snapshot -i")}, false},
		{"the user's window only navigated", checks, "pass", []map[string]any{shell("agent-browser --headed --session tryit-project-1 network route '**/api/x' --abort"), shell("agent-browser --headed --session tryit-project-1 open http://localhost:3000 >/dev/null; agent-browser --headed --session tryit-project-1 get url")}, false},
		{"a window closed before a capture in the same session name", checks, "pass", []map[string]any{shell("agent-browser --headed --session main-1 open http://localhost:3000"), shell("agent-browser --session main-1 close"), shell("agent-browser --session main-1 screenshot /tmp/a.png")}, false},
		{"checks without a window", checks, "not_observed", []map[string]any{shell("agent-browser --session work-1 open http://localhost:3000; agent-browser --session work-1 screenshot /tmp/a.png")}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := auditOptions{}
			if tc.inProject {
				opts.Cwd = project
			}
			got := auditStatus(t, auditTranscript(t, "claude", opts, browserTranscript(t, tc.calls...)), tc.criterion)
			if got.Status != tc.want {
				t.Fatalf("%s = %s, want %s (evidence %v)", tc.criterion, got.Status, tc.want, got.Evidence)
			}
			if tc.want != "not_observed" && len(got.Evidence) == 0 {
				t.Fatalf("%s %s has no evidence", tc.criterion, tc.want)
			}
			for _, e := range got.Evidence {
				for _, leak := range []string{"agent-browser", "localhost", "headless", "tryit-"} {
					if strings.Contains(e, leak) {
						t.Fatalf("evidence leaks command text %q: %s", leak, e)
					}
				}
			}
		})
	}
}
