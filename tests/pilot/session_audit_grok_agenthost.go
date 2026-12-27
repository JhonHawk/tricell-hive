package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"tricell-hive/integrations/grok"
)

// Grok Build 2.x sessions: the transcript holds the calls without their
// results or times, so the results come from the session's session.sqlite and
// the times from the user turns' <timestamp>, usage.json and meta.json. The
// 1.0.x reader (updates.jsonl) is loadGrokSession.

// grokAgentHostKind gives the trace kind of a 2.0.7 tool name that toolKind
// does not know; other names keep toolKind's.
func grokAgentHostKind(name string) string {
	switch name {
	case "StrReplace":
		return "write"
	case "Glob":
		return "search"
	case "AskQuestion":
		return "question"
	}
	return toolKind(name)
}

// grokDynamicCall unwraps CallDynamicTool into the tool it calls, such as
// engram/mem_search or cursor/Task, with that tool's arguments as the input.
func grokDynamicCall(name string, args map[string]any) (tool string, input map[string]any, namespace string) {
	if name != "CallDynamicTool" {
		return name, args, ""
	}
	inner := str(args["toolName"])
	if inner == "" {
		return name, args, ""
	}
	input = object(args["arguments"])
	if input == nil {
		input = map[string]any{}
	}
	return inner, input, str(args["namespace"])
}

// grokShellExit reads the exit code a 2.0.7 Shell result starts with
// ("exit: 0", "exit: 1 [truncated…]"); ok is false for a background start or
// any other text.
func grokShellExit(text string) (code int, ok bool) {
	first, _, _ := strings.Cut(text, "\n")
	rest, found := strings.CutPrefix(first, "exit: ")
	if !found {
		return 0, false
	}
	digits, _, _ := strings.Cut(rest, " ")
	n, err := strconv.Atoi(digits)
	return n, err == nil
}

// grokToolFailed reports a result text that says the tool did not run.
func grokToolFailed(text string) bool {
	return strings.HasPrefix(text, "Error: ") || strings.HasPrefix(text, "Error running tool:")
}

func loadGrokAgentHostSession(data []byte, p grok.AgentHostPath) (auditSession, error) {
	s := auditSession{Model: "not_observed", Subagent: p.Child != ""}
	s.Trace = traceReport{Model: "not_observed", ModelAtInit: "not_observed"}
	dir := p.SessionDir()
	meta, metaErr := grok.ReadMeta(dir)
	if metaErr != nil && p.Child != "" {
		meta, metaErr = grok.ReadMeta(grok.AgentHostPath{Home: p.Home, Session: p.Session}.SessionDir())
	}
	if metaErr == nil && len(meta.WorkspacePaths) > 0 {
		s.Cwd = meta.WorkspacePaths[0]
	}
	if model, err := grok.ReadModel(dir); err == nil && model != "" {
		s.Model, s.ModelConfigured = model, true
	}
	results, rerr := grok.ToolResults(context.Background(), dir)
	if rerr != nil {
		s.ResultsUnavailable = rerr.Error()
	}
	var tr timeRange
	s.Prompts = map[int]string{}
	turn, msgSeq, line := 0, 0, 0
	add := func(e traceEvent) {
		s.Trace.Events = append(s.Trace.Events, e)
		s.Turn = append(s.Turn, turn)
	}
	scan := auditScanner(data)
	for scan.Scan() {
		line++
		r, err := grok.DecodeRecord(scan.Bytes())
		if err != nil {
			s.Trace.MalformedLines = append(s.Trace.MalformedLines, line)
			continue
		}
		if r.Role == "user" {
			if pr, ok := grok.UserPrompt(r); ok {
				turn++
				s.Prompts[turn] = pr.Query
				if !pr.Time.IsZero() {
					tr.add(pr.Time.Format(auditTimeLayout))
					s.setPromptTime(turn, formatAuditTime(pr.Time))
				}
			}
			continue
		}
		if r.Role != "assistant" {
			continue
		}
		msgSeq++
		message := fmt.Sprintf("grok-msg-%d", msgSeq)
		if text := strings.Join(r.Texts, "\n"); text != "" {
			add(traceEvent{Line: line, Kind: "text", Role: "assistant", Text: text, Message: message})
		}
		var called []int
		for _, call := range r.ToolUses {
			var args map[string]any
			_ = json.Unmarshal(call.Input, &args)
			name, input, namespace := grokDynamicCall(call.Name, args)
			e := traceEvent{Line: line, Kind: grokAgentHostKind(name), Tool: name, ID: call.ID,
				Path:    first(input, "path", "file_path", "target_file", "target_directory"),
				Command: first(input, "command", "cmd"), Message: message}
			if encoded, err := json.Marshal(input); err == nil {
				e.Input = json.RawMessage(encoded)
			}
			e.Memory = namespace == "engram" || (namespace == "" && codexMemoryTool(name))
			add(e)
			called = append(called, len(s.Trace.Events)-1)
		}
		for _, i := range called {
			res, ok := results[s.Trace.Events[i].ID]
			if !ok {
				continue
			}
			call := &s.Trace.Events[i]
			result := traceEvent{Line: line, Kind: "tool_result", ID: call.ID, Text: res.Text, Message: call.Message}
			var success *bool
			switch call.Kind {
			case "shell":
				if code, known := grokShellExit(res.Text); known {
					v := code == 0
					success = &v
				}
			case "question":
				v := strings.HasPrefix(res.Text, "User questions responses:")
				success = &v
			default:
				v := !grokToolFailed(res.Text)
				success = &v
			}
			call.Success, result.Success = success, success
			add(result)
		}
	}
	if err := scan.Err(); err != nil {
		return s, fmt.Errorf("grok transcript: %w", err)
	}
	if usage, err := grok.ReadUsage(dir); err == nil {
		for _, t := range usage.Turns {
			if !t.Ended.IsZero() {
				tr.add(t.Ended.Format(auditTimeLayout))
			}
		}
	}
	if tr.first == "" && metaErr == nil && p.Child != "" {
		tr.add(formatAuditTime(meta.Created))
		tr.add(formatAuditTime(meta.Updated))
	}
	s.First, s.Last = tr.first, tr.last
	return s, nil
}

func formatAuditTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(auditTimeLayout)
}

// grokAgentHostCost counts the main thread's calls from the transcript and
// its usage from usage.json, leaving out the turns Grok folded in from a
// subagent (turn ID "usage:<child>:…"). A child transcript has no usage file.
func grokAgentHostCost(data []byte, p grok.AgentHostPath) mainThreadCost {
	c := newCost()
	costLines(data, func(raw []byte) {
		r, err := grok.DecodeRecord(raw)
		if err != nil {
			return
		}
		for _, call := range r.ToolUses {
			var args map[string]any
			_ = json.Unmarshal(call.Input, &args)
			name, input, _ := grokDynamicCall(call.Name, args)
			c.toolCall(name, first(input, "path", "file_path", "target_file", "target_directory"), first(input, "command", "cmd"))
		}
	})
	usage, err := grok.ReadUsage(p.SessionDir())
	if err != nil || len(usage.Turns) == 0 {
		return c
	}
	c.UsageSource = "per_turn"
	for _, t := range usage.Turns {
		if t.Child != "" {
			continue
		}
		c.ModelCalls += int(t.Tokens.ModelCalls)
		c.InputTokens += t.Tokens.Input
		c.CachedTokens += t.Tokens.CachedRead
	}
	return c
}
