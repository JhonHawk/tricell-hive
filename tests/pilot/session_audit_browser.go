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
	// forbidding ends the text right before a code span when it tells the
	// child not to run that code, such as "Never run ", with at most two words
	// between the negation and the span.
	forbidding = regexp.MustCompile(`(?i)\b(?:never|don'?t|do not|must not|nunca)\s+(?:\S+\s+){0,2}$`)
	// browserValueFlags are agent-browser options that take a value, so the
	// value is not read as the command.
	browserValueFlags = map[string]bool{"--session": true, "--config": true, "--state": true, "--profile": true, "--namespace": true, "--executable-path": true, "--extension": true, "--init-script": true, "--enable": true, "--args": true, "--user-agent": true, "--proxy": true, "--proxy-bypass": true, "--ca-cert": true, "-p": true, "--provider": true, "--device": true, "--screenshot-dir": true, "--screenshot-quality": true, "--screenshot-format": true, "--input-mode": true, "--cdp": true, "--cdp-headers": true, "--color-scheme": true, "--download-path": true, "--max-output": true, "--allowed-domains": true, "--capture": true, "--action-policy": true, "--confirm-actions": true, "--idle-timeout": true, "--engine": true, "--restore-save": true, "--restore-check-url": true, "--restore-check-text": true, "--restore-check-fn": true, "--session-name": true, "--headers": true, "--model": true}
	// scriptRunners run code given inline or on standard input.
	scriptRunners = map[string]bool{"node": true, "python": true, "python3": true, "deno": true, "bun": true, "tsx": true, "ts-node": true}
	// browserScript is a file a script runner or Playwright loads, where a
	// headless-off option launches a window.
	browserScript = regexp.MustCompile(`\.(?:[cm]?js|[cm]?ts|py)$`)
	// wrapperValueOptions are the options of a command wrapper that take a
	// separate value, so the value is not read as the wrapped command. Each
	// wrapper here runs the command that follows its options.
	wrapperValueOptions = map[string]map[string]bool{
		"env":      {"-u": true, "--unset": true, "-C": true, "--chdir": true, "-S": true, "--split-string": true},
		"sudo":     {"-u": true, "-g": true, "-C": true, "-D": true, "-h": true, "-p": true, "-U": true, "-r": true, "-t": true},
		"nice":     {"-n": true, "--adjustment": true},
		"npx":      {"-p": true, "--package": true, "-c": true, "--call": true},
		"bunx":     {"-p": true, "--package": true},
		"time":     {},
		"command":  {},
		"nohup":    {},
		"exec":     {"-a": true},
		"xargs":    {"-I": true, "-n": true, "-P": true, "-L": true, "-s": true, "-d": true, "-E": true},
		"timeout":  {"-k": true, "--kill-after": true, "-s": true, "--signal": true},
		"gtimeout": {"-k": true, "--kill-after": true, "-s": true, "--signal": true},
	}
	// idleCommands open no browser.
	idleCommands = map[string]bool{"close": true, "session": true, "install": true, "upgrade": true, "doctor": true, "help": true, "version": true}
	// captureCommands make a capture or change the page's size or device.
	captureCommands = map[string]bool{"screenshot": true, "pdf": true, "record": true, "set viewport": true, "set device": true, "diff screenshot": true}
)

// browserCall is one agent-browser invocation of a shell line.
type browserCall struct {
	session string
	headed  bool
	// configUnread names a config file the audit cannot read now, so whether
	// it shows a window is unknown.
	configUnread bool
	// commands holds the command the invocation runs, or each command of a
	// `batch`, as its words, such as ["set", "viewport", "1280", "900"].
	commands [][]string
	all      bool
}

func (c browserCall) userWindow() bool { return strings.HasPrefix(c.session, userWindowPrefix) }

// opensWindow reports whether the call shows a window: it asks for one and
// runs a command that opens a browser, not only reads a version or closes.
func (c browserCall) opensWindow() bool {
	return c.headed && len(c.commands) > 0 && !idleCommands[c.commands[0][0]]
}

// browserCalls returns the agent-browser invocations a shell line runs, in
// order. Text that only names agent-browser, such as a search pattern, is no
// call. A variable set earlier in the line is expanded first, so
// `A="agent-browser --session x"; $A open …` is read as written. cwd is the
// session's working directory, where a relative config path and the project
// config agent-browser.json are read; "" when unknown.
func browserCalls(command, cwd string) []browserCall {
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
		calls = append(calls, parseBrowserCall(words[1:], vars, cwd))
	}
	return calls
}

// launchedWords strips the assignments and wrappers in front of a command
// and returns the command's words and the variables set for that command
// alone. An exported variable lands in env, which later commands of the same
// line inherit. A command substitution's opening `$(` is dropped, so the
// command inside it is read.
func launchedWords(args []string, env map[string]string) (words []string, local map[string]string) {
	words = make([]string, 0, len(args))
	for _, a := range args {
		a = strings.TrimPrefix(a, "$(")
		if k, v, ok := strings.Cut(a, "=$("); ok && !strings.HasPrefix(k, "-") && !strings.HasSuffix(v, ")") {
			a = v
		}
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
		case wrapperValueOptions[name] != nil:
			options := wrapperValueOptions[name]
			words = words[1:]
			for len(words) > 0 && (strings.HasPrefix(words[0], "-") || (name == "env" && strings.Contains(words[0], "="))) {
				if k, v, ok := strings.Cut(words[0], "="); ok && !strings.HasPrefix(k, "-") {
					local[k] = v
				} else if options[words[0]] {
					words = words[1:]
				}
				if len(words) > 0 {
					words = words[1:]
				}
			}
			if (name == "timeout" || name == "gtimeout") && len(words) > 0 {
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

// parseBrowserCall reads an agent-browser invocation. Whether it shows a
// window follows agent-browser's precedence: the config file (--config or
// AGENT_BROWSER_CONFIG, else ~/.agent-browser/config.json then the project's
// agent-browser.json), then AGENT_BROWSER_HEADED, then --headed with its
// optional true or false. Options may come before or after the command.
func parseBrowserCall(args []string, vars map[string]string, cwd string) browserCall {
	c := browserCall{session: "default"}
	if s := vars["AGENT_BROWSER_SESSION"]; s != "" {
		c.session = s
	}
	configPath := vars["AGENT_BROWSER_CONFIG"]
	var cliHeaded *bool
	var positional []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		flag, value, inline := strings.Cut(a, "=")
		switch {
		case browserValueFlags[flag]:
			if !inline && i+1 < len(args) {
				i++
				value = args[i]
			}
			switch flag {
			case "--session":
				c.session = value
			case "--config":
				configPath = value
			}
		case strings.HasPrefix(a, "-"):
			if !inline && i+1 < len(args) && (args[i+1] == "true" || args[i+1] == "false") {
				i++
				value, inline = args[i], true
			}
			switch flag {
			case "--headed":
				on := !inline || truthy(value)
				cliHeaded = &on
			case "--all":
				c.all = true
			}
		default:
			positional = append(positional, a)
		}
	}
	if configPath != "" {
		headed, ok := configHeaded(configPath, cwd)
		c.headed, c.configUnread = headed != nil && *headed, !ok
	} else {
		for _, p := range []string{"~/.agent-browser/config.json", "agent-browser.json"} {
			if headed, _ := configHeaded(p, cwd); headed != nil {
				c.headed = *headed
			}
		}
	}
	if v := vars["AGENT_BROWSER_HEADED"]; v != "" {
		c.headed = truthy(v)
	}
	if cliHeaded != nil {
		c.headed = *cliHeaded
	}
	if len(positional) > 0 && positional[0] == "batch" {
		for _, sub := range positional[1:] {
			if fields := strings.Fields(sub); len(fields) > 0 {
				c.commands = append(c.commands, fields)
			}
		}
	} else if len(positional) > 0 {
		c.commands = [][]string{positional}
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

// configHeaded reads an agent-browser config file and returns its "headed"
// value, nil when the file does not set it. ok is false when the file cannot
// be read or parsed now, or its relative path has no known directory. The file
// is read as it is when the audit runs, not as the session saw it.
func configHeaded(path, cwd string) (headed *bool, ok bool) {
	if home, err := os.UserHomeDir(); err == nil {
		switch {
		case path == "~" || strings.HasPrefix(path, "~/"):
			path = home + path[1:]
		default:
			path = strings.NewReplacer("${HOME}", home, "$HOME", home).Replace(path)
		}
	}
	if !filepath.IsAbs(path) {
		if !filepath.IsAbs(cwd) {
			return nil, false
		}
		path = filepath.Join(cwd, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var cfg struct {
		Headed *bool `json:"headed"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return nil, false
	}
	return cfg.Headed, true
}

// runnerCode is code a shell line hands a script runner inline (-e, -c,
// --eval), in a here-string or in a heredoc, with whether Python runs it.
type runnerCode struct {
	python bool
	code   string
}

func runnerCodes(command string) []runnerCode {
	var codes []runnerCode
	expanded := expandAssignments(command)
	for _, args := range shellSegments(inlineShellHeredocs(expanded), 0) {
		words, _ := launchedWords(args, map[string]string{})
		if len(words) == 0 || !scriptRunners[filepath.Base(words[0])] {
			continue
		}
		for i := 1; i+1 < len(words); i++ {
			if words[i] == "-e" || words[i] == "-c" || words[i] == "--eval" || words[i] == "<<<" {
				codes = append(codes, runnerCode{strings.HasPrefix(filepath.Base(words[0]), "python"), words[i+1]})
			}
		}
		for _, w := range words[1:] {
			if code, ok := strings.CutPrefix(w, "<<<"); ok && code != "" {
				codes = append(codes, runnerCode{strings.HasPrefix(filepath.Base(words[0]), "python"), code})
			}
		}
	}
	lines := strings.Split(expanded, "\n")
	for i := 0; i < len(lines); i++ {
		m := heredocStart.FindStringSubmatchIndex(lines[i])
		if m == nil {
			continue
		}
		segments := shellSegments(lines[i][:m[0]], 0)
		if len(segments) == 0 {
			continue
		}
		words, _ := launchedWords(segments[len(segments)-1], map[string]string{})
		delim := ""
		for g := 1; g <= 3; g++ {
			if m[2*g] >= 0 {
				delim = lines[i][m[2*g]:m[2*g+1]]
			}
		}
		var body []string
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != delim; i++ {
			body = append(body, lines[i])
		}
		if len(words) > 0 && scriptRunners[filepath.Base(words[0])] {
			codes = append(codes, runnerCode{strings.HasPrefix(filepath.Base(words[0]), "python"), strings.Join(body, "\n")})
		}
	}
	return codes
}

// visiblePlaywright reports whether a shell line launches Playwright with a
// window: code it hands a script runner that launches a browser with headless
// off, in that runner's language, or the Playwright CLI run headed or in its
// always-visible commands.
func visiblePlaywright(command string) bool {
	for _, rc := range runnerCodes(command) {
		if launchHeadlessOff[rc.python].MatchString(rc.code) {
			return true
		}
	}
	for _, args := range shellSegments(inlineShellHeredocs(expandAssignments(command)), 0) {
		words, _ := launchedWords(args, map[string]string{})
		if len(words) < 2 || filepath.Base(words[0]) != "playwright" {
			continue
		}
		switch words[1] {
		case "open", "codegen", "cr", "ff", "wk":
			return true
		case "test":
			if containsField(words[2:], "--headed") || containsField(words[2:], "--ui") || containsField(words[2:], "--debug") {
				return true
			}
		}
	}
	return false
}

// visibleBrowserOutsideUserWindow fails when the session shows the user a
// browser window other than the tryit- one: an agent-browser command that
// asks for a window on another session, a Playwright launch with a window, or
// a child's brief whose code tells it to open one. A brief that hands the
// child the user's window, or whose sentence forbids the window it quotes, a
// config file the audit cannot read now, and a written JavaScript, TypeScript
// or Python file that turns headless off, which may be the project's own
// configuration, are reviews. Claude Code's Write, Edit and MultiEdit carry
// that text; a Codex patch does not reach the audit. The tryit- window opened
// with a window passes.
func visibleBrowserOutsideUserWindow(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "visible_browser_outside_user_window", Status: "not_observed", Evidence: []string{}}
	var failed, review, passed []string
	for _, e := range s.Trace.Events {
		switch {
		case e.Kind == "shell" || e.Kind == "exec_item":
			bad, unsure, user := false, false, false
			for _, call := range browserCalls(e.Command, s.Cwd) {
				switch {
				case call.opensWindow() && !call.userWindow():
					bad = true
				case call.configUnread:
					unsure = true
				case call.opensWindow():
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
			if headlessOff.MatchString(writtenText(e)) {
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

// writtenText is the text a Claude Code Write, Edit or MultiEdit call writes.
func writtenText(e traceEvent) string {
	m := decodeInput(e)
	parts := []string{str(m["content"]), str(m["new_string"])}
	if edits, ok := m["edits"].([]any); ok {
		for _, ed := range edits {
			if em, ok := ed.(map[string]any); ok {
				parts = append(parts, str(em["new_string"]))
			}
		}
	}
	return strings.Join(parts, "\n")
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
// drives the user's tryit- window or the sentence before the code forbids it,
// "" otherwise. Prose that only mentions a flag is not judged.
func briefBrowser(e traceEvent) string {
	verdict := ""
	for _, v := range decodeInput(e) {
		text, ok := v.(string)
		if !ok {
			continue
		}
		for _, m := range briefCode.FindAllStringSubmatchIndex(text, -1) {
			code := text[m[0]:m[1]]
			if m[2] >= 0 {
				code = text[m[2]:m[3]]
			} else if m[4] >= 0 {
				code = text[m[4]:m[5]]
			}
			visible := launchHeadlessOff[false].MatchString(code) || launchHeadlessOff[true].MatchString(code)
			userWindow := false
			for _, call := range browserCalls(code, "") {
				visible = visible || call.opensWindow()
				userWindow = userWindow || call.userWindow()
			}
			switch {
			case visible && !forbidding.MatchString(sentenceBefore(text, m[0])):
				return "fail"
			case visible || userWindow:
				verdict = "review"
			}
		}
	}
	return verdict
}

// sentenceBefore is the text of the sentence that leads up to position i.
func sentenceBefore(text string, i int) string {
	start := strings.LastIndexAny(text[:i], ".\n") + 1
	return text[start:i]
}

// checksInVisibleBrowser fails when a check or capture command reaches a
// visible window: the user's tryit- window, or a session opened with a window
// and not closed since. A capture, a recording or a viewport or device setting
// fails; a snapshot or an eval, which can serve to reach a stop's start, is a
// review. A visible window driven only to navigate, reload, read its address
// or set routes passes.
func checksInVisibleBrowser(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "checks_in_visible_browser", Status: "not_observed", Evidence: []string{}}
	visible := map[string]bool{}
	var failed, review, passed []string
	for _, e := range s.Trace.Events {
		if e.Kind != "shell" && e.Kind != "exec_item" {
			continue
		}
		verdict := ""
		for _, call := range browserCalls(e.Command, s.Cwd) {
			if call.opensWindow() {
				visible[call.session] = true
			}
			if !visible[call.session] && !call.userWindow() {
				continue
			}
			for _, cmd := range call.commands {
				switch {
				case captureCommands[cmd[0]] || (len(cmd) > 1 && captureCommands[cmd[0]+" "+cmd[1]]):
					verdict = "fail"
				case (cmd[0] == "snapshot" || cmd[0] == "eval") && verdict != "fail":
					verdict = "review"
				case verdict == "":
					verdict = "pass"
				}
				if cmd[0] == "close" {
					delete(visible, call.session)
					if call.all {
						visible = map[string]bool{}
					}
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
