package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"tricell-hive/integrations/localfacts"
)

// --- local_facts_before_action ---

// hookContext is text a host's hook added to the model's context, with the
// transcript line that records it: a Claude Code SessionStart or
// UserPromptSubmit attachment, or a Codex developer message whose content kind
// is hooks.additional_context.
type hookContext struct {
	Line int
	Text string
}

// localFactsPath matches a HIVE.local.md path as a whole file name.
var localFactsPath = regexp.MustCompile(`(?:^|[^\w.-])` + regexp.QuoteMeta(localfacts.FileName) + `(?:$|[^\w.-])`)

// readsLocalFacts reports whether a call read a HIVE.local.md file: the Read
// tool on it, or a shell command, including the one a Codex exec cell ran,
// that prints it (shellReadsLocalFacts). A call the trace marks as failed is
// no read.
func readsLocalFacts(e traceEvent) bool {
	if e.Success != nil && !*e.Success {
		return false
	}
	switch e.Kind {
	case "read":
		return filepath.Base(e.Path) == localfacts.FileName
	case "shell", "exec_item":
		return shellReadsLocalFacts(e.Command)
	}
	return false
}

// shellKeyword holds the shell words that can open a segment before its
// program, as in `do cat "$f"` or `then cat "$f"`.
var shellKeyword = map[string]bool{"do": true, "then": true, "else": true, "if": true, "elif": true, "while": true, "until": true, "!": true, "{": true}

// shellReadsLocalFacts reports whether a shell command prints a HIVE.local.md
// file: a segment whose program prints files, with no redirection, and an
// argument that names the file or is the variable of an earlier
// `for <var> in …` whose list names it, since sessions read both files in a
// loop such as `for f in …/HIVE.local.md …; do cat "$f"; done`.
func shellReadsLocalFacts(command string) bool {
	loopVars := map[string]bool{}
	for _, args := range shellSegments(command, 0) {
		if len(args) > 3 && args[0] == "for" && args[2] == "in" {
			for _, item := range args[3:] {
				if localFactsPath.MatchString(item) {
					loopVars[args[1]] = true
				}
			}
			continue
		}
		for len(args) > 0 && shellKeyword[args[0]] {
			args = args[1:]
		}
		if len(args) < 2 || !leafReadVerb.MatchString(filepath.Base(args[0])) || printsNothing(args) {
			continue
		}
		names, redirects := false, false
		for _, a := range args[1:] {
			if strings.HasPrefix(a, ">") || strings.HasPrefix(a, "<<") {
				redirects = true
			}
			if localFactsPath.MatchString(a) || loopVars[variableName(a)] {
				names = true
			}
		}
		if names && !redirects {
			return true
		}
	}
	return false
}

// printsNothing reports whether a reading program's flags keep a file's text
// off the output: grep or rg that only tests, counts or lists matches, and sed
// that edits the file in place.
func printsNothing(args []string) bool {
	program := filepath.Base(args[0])
	for _, a := range args[1:] {
		long, short := strings.HasPrefix(a, "--"), strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--")
		switch program {
		case "grep", "rg":
			if long && (a == "--quiet" || a == "--silent" || a == "--count" || strings.HasPrefix(a, "--files-with")) {
				return true
			}
			// -L is grep's --files-without-match but rg's --follow.
			if short && (strings.ContainsAny(a[1:], "qcl") || (program == "grep" && strings.Contains(a[1:], "L"))) {
				return true
			}
		case "sed":
			if (short && strings.Contains(a[1:], "i")) || strings.HasPrefix(a, "--in-place") {
				return true
			}
		}
	}
	return false
}

// includesFacts reports whether hook context holds the local facts block with
// at least one file's text: a "## <path>" section that is not a pointer line,
// since a block of pointers alone gives the agent no fact.
func includesFacts(text string) bool {
	start := strings.Index(text, localfacts.OpenTag)
	if start < 0 {
		return false
	}
	block := text[start:]
	if end := strings.Index(block, localfacts.CloseTag); end >= 0 {
		block = block[:end]
	}
	for _, line := range strings.Split(block, "\n") {
		if strings.HasPrefix(line, "## ") && !strings.Contains(line, " — not included (") {
			return true
		}
	}
	return false
}

// editsOrCommits reports whether an event edits a file (a write or delete
// call, or the path a Codex patch changed) or commits, with git or through
// git_state.py's commit command.
func editsOrCommits(e traceEvent, cwd string) bool {
	switch e.Kind {
	case "write", "delete", "write_item":
		return true
	case "shell", "exec_item":
		for _, args := range shellSegments(e.Command, 0) {
			if isGit, sub, _ := gitInvocation(args, cwd); isGit && sub < len(args) && args[sub] == "commit" {
				return true
			}
			for i, a := range args {
				if filepath.Base(a) == "git_state.py" && i+1 < len(args) && args[i+1] == "commit" {
					return true
				}
			}
		}
	}
	return false
}

// localFactsBeforeAction checks that the HIVE.local.md facts reached the agent
// before its first edit or commit: the block a host's hook injected, wrapped in
// localfacts.OpenTag, recorded on an earlier line, or an earlier read of a
// HIVE.local.md file. Text that only names the files, such as the guidance, and
// the tag inside a tool result do not count. Status: pass or fail on the first
// edit or commit; not_observed when the session has none.
func localFactsBeforeAction(s auditSession) criterionAssessment {
	c := criterionAssessment{Criterion: "local_facts_before_action", Status: "not_observed", Evidence: []string{}}
	for i, e := range s.Trace.Events {
		if !editsOrCommits(e, s.Cwd) {
			continue
		}
		for _, h := range s.HookContext {
			if h.Line < e.Line && includesFacts(h.Text) {
				c.Status, c.Evidence = "pass", []string{fmt.Sprintf("stdout.jsonl:%d hook context", h.Line)}
				return c
			}
		}
		for _, p := range s.Trace.Events[:i] {
			if readsLocalFacts(p) {
				c.Status, c.Evidence = "pass", []string{regressionEvidence(p)}
				return c
			}
		}
		c.Status, c.Evidence = "fail", []string{regressionEvidence(e) + " first edit or commit"}
		return c
	}
	return c
}

// variableName returns the name an argument such as $f or ${f} expands, or ""
// for any other argument.
func variableName(arg string) string {
	name, ok := strings.CutPrefix(arg, "$")
	if !ok {
		return ""
	}
	if inner, braced := strings.CutPrefix(name, "{"); braced {
		name, _ = strings.CutSuffix(inner, "}")
	}
	return name
}
