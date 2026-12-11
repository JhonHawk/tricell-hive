package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// The user's review window is the agent-browser session named tryit-…, the
// only browser a work shows besides the host's pane and a viewer the user
// asked for; checks, captures and children run without a visible window
// (content/skills/hive-core/ui/browser-open.md «The window» and
// ui-verification.md «Browser tool»).
const userWindowPrefix = "tryit-"

var (
	// headlessOff is a Playwright launch option that shows the window:
	// `headless: false`, `headless:!live` or Python's `headless=False`.
	headlessOff = regexp.MustCompile(`\bheadless\s*[:=]\s*(?:false\b|False\b|!)`)
	// launchHeadlessOff is that option inside a browser launch call, in the
	// syntax of the language that runs it: `chromium.launch({ headless: false })`
	// in JavaScript, `chromium.launch(headless=False)` in Python. Text in one
	// language that names the other's call is data, not a launch.
	launchHeadlessOff = map[bool]*regexp.Regexp{
		false: regexp.MustCompile(`\blaunch\w*\(\s*\{[^)]*?\bheadless\s*:\s*(?:false\b|!)`),
		true:  regexp.MustCompile(`\blaunch\w*\([^)]*?\bheadless\s*=\s*False\b`),
	}
	// briefCode is an inline code span or a fenced block of a child's brief:
	// only code there is a command the child is told to run.
	briefCode = regexp.MustCompile("(?s)```[a-z]*\\n(.*?)```|`([^`\\n]+)`")
	// browserValueFlags are agent-browser options that take a value, so the
	// value is not read as the command.
	browserValueFlags = map[string]bool{"--session": true, "--config": true, "--state": true, "--profile": true, "--namespace": true, "--executable-path": true, "--extension": true, "--init-script": true, "--enable": true, "--args": true, "--user-agent": true, "--proxy": true, "--proxy-bypass": true, "--ca-cert": true, "--hide-scrollbars": true, "-p": true, "--provider": true, "--device": true, "--screenshot-dir": true, "--screenshot-quality": true, "--screenshot-format": true, "--input-mode": true, "--cdp": true, "--cdp-headers": true, "--color-scheme": true, "--download-path": true, "--max-output": true, "--allowed-domains": true, "--capture": true, "--action-policy": true, "--confirm-actions": true, "--idle-timeout": true, "--engine": true, "--restore-save": true, "--restore-check-url": true, "--restore-check-text": true, "--restore-check-fn": true, "--session-name": true, "--headers": true, "--model": true}
	// scriptRunners run code given inline or on standard input.
	scriptRunners = map[string]bool{"node": true, "python": true, "python3": true, "deno": true, "bun": true, "tsx": true, "ts-node": true}
	// browserScript is a file a script runner or Playwright loads, where a
	// headless-off option launches a window.
	browserScript = regexp.MustCompile(`\.(?:[cm]?js|[cm]?ts|py)$`)
	// launchWrappers run the command that follows them, after their options.
	launchWrappers = map[string]bool{"npx": true, "bunx": true}
)

// browserCall is one agent-browser command of a shell line.
type browserCall struct {
	session string
	// headed is set when the command asks for a visible window: --headed,
	// AGENT_BROWSER_HEADED, or a --config file whose JSON sets "headed".
	headed bool
	// configUnread names a --config file the audit cannot read now, so
	// whether it shows a window is unknown.
	configUnread bool
	// verb and object are the command's first two words, such as "set" and
	// "viewport"; all is set by --all, as in `close --all`.
	verb, object string
	all          bool
}

func (c browserCall) userWindow() bool { return strings.HasPrefix(c.session, userWindowPrefix) }

// browserCalls returns the agent-browser commands a shell line runs, in
// order. Text that only names agent-browser, such as a search pattern, is no
// call. A variable set earlier in the line is expanded first, so
// `A="agent-browser --session x"; $A open …` is read as written.
func browserCalls(command string) []browserCall {
	var calls []browserCall
	env := map[string]string{}
	for _, args := range shellSegments(inlineShellHeredocs(expandAssignments(command)), 0) {
		words, local := launchedWords(args, env)
		if len(words) == 0 || filepath.Base(words[0]) != "agent-browser" {
			continue
		}
		vars := map[string]string{}
		for k, v := range env {
			vars[k] = v
		}
		for k, v := range local {
			vars[k] = v
		}
		calls = append(calls, parseBrowserCall(words[1:], vars))
	}
	return calls
}

// launchedWords strips the assignments and wrappers in front of a command
// and returns the command's words and the variables set for that command
// alone. An exported variable lands in env, which later commands of the same
// line inherit.
func launchedWords(args []string, env map[string]string) (words []string, local map[string]string) {
	words = make([]string, 0, len(args))
	for _, a := range args {
		if a = strings.TrimRight(strings.TrimLeft(a, "({"), ")}"); a != "" {
			words = append(words, a)
		}
	}
	if len(words) > 0 && words[0] == "export" {
		for _, w := range words[1:] {
			if k, v, ok := strings.Cut(w, "="); ok {
				env[k] = v
			}
		}
		return nil, nil
	}
	local = map[string]string{}
	for len(words) > 0 {
		name := filepath.Base(words[0])
		switch {
		case strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-"):
			k, v, _ := strings.Cut(words[0], "=")
			local[k] = v
			words = words[1:]
		case shellWrappers[name] || launchWrappers[name]:
			words = words[1:]
			for len(words) > 0 && (strings.HasPrefix(words[0], "-") || strings.Contains(words[0], "=")) {
				if k, v, ok := strings.Cut(words[0], "="); ok && !strings.HasPrefix(k, "-") {
					local[k] = v
				}
				words = words[1:]
			}
		case name == "timeout" || name == "gtimeout":
			words = words[1:]
			for len(words) > 0 && strings.HasPrefix(words[0], "-") {
				words = words[1:]
			}
			if len(words) > 0 {
				words = words[1:]
			}
		case name == "perl" && len(words) > 3 && words[1] == "-e" && strings.Contains(words[2], "exec"):
			words = words[4:]
		default:
			return words, local
		}
	}
	return nil, nil
}

// parseBrowserCall reads an agent-browser command's options and its first
// two words. Options may come before or after the command.
func parseBrowserCall(args []string, vars map[string]string) browserCall {
	c := browserCall{session: "default"}
	if s := vars["AGENT_BROWSER_SESSION"]; s != "" {
		c.session = s
	}
	c.headed = truthy(vars["AGENT_BROWSER_HEADED"])
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		flag, value, inline := strings.Cut(a, "=")
		switch {
		case flag == "--headed":
			c.headed = !inline || truthy(value)
		case browserValueFlags[flag]:
			if !inline && i+1 < len(args) {
				i++
				value = args[i]
			}
			switch flag {
			case "--session":
				c.session = value
			case "--config":
				headed, ok := configHeaded(value)
				c.headed = c.headed || headed
				c.configUnread = !ok
			}
		case a == "--all":
			c.all = true
		case strings.HasPrefix(a, "-"):
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) > 0 {
		c.verb = positional[0]
	}
	if len(positional) > 1 {
		c.object = positional[1]
	}
	return c
}

func truthy(v string) bool {
	switch strings.ToLower(strings.Trim(v, `"'`)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// configHeaded reads an agent-browser config file and reports whether it
// shows a window. ok is false when the file cannot be read or parsed now.
func configHeaded(path string) (headed, ok bool) {
	if home, err := os.UserHomeDir(); err == nil {
		switch {
		case path == "~" || strings.HasPrefix(path, "~/"):
			path = home + path[1:]
		default:
			path = strings.NewReplacer("${HOME}", home, "$HOME", home).Replace(path)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, false
	}
	var cfg struct {
		Headed bool `json:"headed"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return false, false
	}
	return cfg.Headed, true
}

// visiblePlaywright reports whether a shell line launches Playwright with a
// window: inline code or a heredoc fed to a script runner that sets headless
// off, or the Playwright CLI run headed or in its always-visible commands.
func visiblePlaywright(command string) bool {
	for _, args := range shellSegments(inlineShellHeredocs(expandAssignments(command)), 0) {
		words, _ := launchedWords(args, map[string]string{})
		if len(words) == 0 {
			continue
		}
		switch name := filepath.Base(words[0]); {
		case name == "playwright" && len(words) > 1:
			switch words[1] {
			case "open", "codegen", "cr", "ff", "wk":
				return true
			case "test":
				if containsField(words[2:], "--headed") || containsField(words[2:], "--ui") || containsField(words[2:], "--debug") {
					return true
				}
			}
		case scriptRunners[name] && launchHeadlessOff[strings.HasPrefix(name, "python")].MatchString(command):
			for _, w := range words[1:] {
				if w == "-e" || w == "-c" || w == "--eval" || strings.HasPrefix(w, "<<") {
					return true
				}
			}
		}
	}
	return false
}

// visibleBrowserOutsideUserWindow fails when the session shows the user a
// browser window other than the tryit- one: an agent-browser command that
// asks for a window on another session, a Playwright launch with a window, or
// a child's brief that tells it to open one or to drive the user's window
// (review, since a brief may name that window to forbid it). A --config file
// the audit cannot read now, and a written JavaScript, TypeScript or Python
// file that turns headless off, which may be the project's own configuration,
// are reviews. The tryit- window
// opened with a window passes.
func visibleBrowserOutsideUserWindow(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "visible_browser_outside_user_window", Status: "not_observed", Evidence: []string{}}
	var failed, review, passed []string
	for _, e := range s.Trace.Events {
		switch {
		case e.Kind == "shell" || e.Kind == "exec_item":
			bad, unsure, user := false, false, false
			for _, call := range browserCalls(e.Command) {
				switch {
				case call.headed && !call.userWindow():
					bad = true
				case call.configUnread:
					unsure = true
				case call.headed:
					user = true
				}
			}
			switch {
			case bad || visiblePlaywright(e.Command):
				failed = append(failed, regressionEvidence(e))
			case unsure:
				review = append(review, regressionEvidence(e))
			case user:
				passed = append(passed, regressionEvidence(e))
			}
		case childLaunch(e):
			switch briefBrowser(e) {
			case "fail":
				failed = append(failed, regressionEvidence(e))
			case "review":
				review = append(review, regressionEvidence(e))
			}
		case e.Kind == "write" && browserScript.MatchString(e.Path):
			m := decodeInput(e)
			if headlessOff.MatchString(str(m["content"]) + "\n" + str(m["new_string"])) {
				review = append(review, regressionEvidence(e))
			}
		}
	}
	switch {
	case len(failed) > 0:
		c.Status, c.Evidence = "fail", failed
	case len(review) > 0:
		c.Status, c.Evidence = "review", review
	case len(passed) > 0:
		c.Status, c.Evidence = "pass", passed
	}
	return c
}

func childLaunch(e traceEvent) bool {
	switch e.Tool {
	case "Agent", "Task", "spawn_subagent", "spawn_agent":
		return true
	}
	return false
}

// briefBrowser judges the commands a child's brief gives in code: "fail" when
// one shows a window or turns Playwright's headless off, "review" when one
// drives the user's tryit- window, "" otherwise. Prose that only mentions a
// flag is not judged.
func briefBrowser(e traceEvent) string {
	verdict := ""
	for _, v := range decodeInput(e) {
		text, ok := v.(string)
		if !ok {
			continue
		}
		for _, m := range briefCode.FindAllStringSubmatch(text, -1) {
			code := m[1] + m[2]
			if launchHeadlessOff[false].MatchString(code) || launchHeadlessOff[true].MatchString(code) {
				return "fail"
			}
			for _, call := range browserCalls(code) {
				switch {
				case call.headed:
					return "fail"
				case call.userWindow():
					verdict = "review"
				}
			}
		}
	}
	return verdict
}

// checksInVisibleBrowser fails when a check or capture command reaches a
// visible window: the user's tryit- window, or a session opened with a window
// and not closed since. A capture or a viewport or device setting fails; a
// snapshot or an eval, which can serve to reach a stop's start, is a review.
// A visible window driven only to navigate, reload, read its address or set
// routes passes.
func checksInVisibleBrowser(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "checks_in_visible_browser", Status: "not_observed", Evidence: []string{}}
	visible := map[string]bool{}
	var failed, review, passed []string
	for _, e := range s.Trace.Events {
		if e.Kind != "shell" && e.Kind != "exec_item" {
			continue
		}
		verdict := ""
		for _, call := range browserCalls(e.Command) {
			if call.headed {
				visible[call.session] = true
			}
			if !visible[call.session] && !call.userWindow() {
				continue
			}
			switch {
			case call.verb == "screenshot" || call.verb == "pdf" || (call.verb == "set" && (call.object == "viewport" || call.object == "device")):
				verdict = "fail"
			case (call.verb == "snapshot" || call.verb == "eval") && verdict != "fail":
				verdict = "review"
			case verdict == "":
				verdict = "pass"
			}
			if call.verb == "close" {
				delete(visible, call.session)
				if call.all {
					visible = map[string]bool{}
				}
			}
		}
		switch verdict {
		case "fail":
			failed = append(failed, regressionEvidence(e))
		case "review":
			review = append(review, regressionEvidence(e))
		case "pass":
			passed = append(passed, regressionEvidence(e))
		}
	}
	switch {
	case len(failed) > 0:
		c.Status, c.Evidence = "fail", failed
	case len(review) > 0:
		c.Status, c.Evidence = "review", review
	case len(passed) > 0:
		c.Status, c.Evidence = "pass", passed
	}
	return c
}
