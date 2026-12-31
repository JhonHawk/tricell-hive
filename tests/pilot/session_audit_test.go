package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Sessions are written inside the tests as transcript text, one file per case,
// in the format of their host. They carry no real names, paths or ticket keys.
var sessionFileName = map[string]string{"claude": "session.jsonl", "codex": "rollout.jsonl", "grok": "updates.jsonl"}

// writeFiles writes each file (the key is a slash path under a new temporary
// folder) and returns the folder.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.TrimPrefix(body, "\n")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func writeSession(t *testing.T, host, transcript string) string {
	t.Helper()
	name := sessionFileName[host]
	if name == "" {
		name = "session.jsonl"
	}
	return filepath.Join(writeFiles(t, map[string]string{name: transcript}), name)
}

func loadSession(t *testing.T, host string, opts auditOptions, transcript string) auditSession {
	t.Helper()
	s, err := loadAuditSession(writeSession(t, host, transcript), host, opts)
	if err != nil {
		t.Fatalf("load %s session: %v", host, err)
	}
	return s
}

func auditTranscript(t *testing.T, host string, opts auditOptions, transcript string) auditReport {
	t.Helper()
	rep, err := auditSessionFile(writeSession(t, host, transcript), host, opts)
	if err != nil {
		t.Fatalf("audit %s session: %v", host, err)
	}
	return rep
}

func eventsOf(s auditSession, kind string) []traceEvent {
	var out []traceEvent
	for _, e := range s.Trace.Events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func turnOf(t *testing.T, s auditSession, i int) int {
	t.Helper()
	if len(s.Turn) != len(s.Trace.Events) {
		t.Fatalf("Turn has %d entries for %d events", len(s.Turn), len(s.Trace.Events))
	}
	return s.Turn[i]
}

func assistantTexts(s auditSession) []traceEvent {
	var out []traceEvent
	for _, e := range s.Trace.Events {
		if e.Kind == "text" && e.Role == "assistant" {
			out = append(out, e)
		}
	}
	return out
}

func TestAuditClaudeAdapter(t *testing.T) {
	s := loadSession(t, "claude", auditOptions{}, claudeAdapterSession)
	if s.Cwd != "project" || s.Model != "claude-example-1" || s.ModelConfigured {
		t.Fatalf("cwd/model = %q/%q configured=%v", s.Cwd, s.Model, s.ModelConfigured)
	}
	if s.First != "2026-01-01T10:00:01.000Z" || s.Last != "2026-01-01T10:00:10.000Z" {
		t.Fatalf("range = %s .. %s", s.First, s.Last)
	}
	shells := eventsOf(s, "shell")
	if len(shells) != 1 || shells[0].Command != "git status --short && echo sentinel-command-text" || shells[0].Success == nil || !*shells[0].Success {
		t.Fatalf("shell events = %+v", shells)
	}
	if len(eventsOf(s, "question")) != 1 {
		t.Fatalf("question events = %+v", eventsOf(s, "question"))
	}
	texts := assistantTexts(s)
	if len(texts) != 3 {
		t.Fatalf("assistant texts = %d", len(texts))
	}
	var shellIdx, lastText int
	for i, e := range s.Trace.Events {
		if e.Kind == "shell" {
			shellIdx = i
		}
		if e.Kind == "text" && e.Text == "Done." {
			lastText = i
		}
	}
	// Turns: the meta user line is not a turn, the second real prompt starts turn 2.
	if turnOf(t, s, shellIdx) != 1 || turnOf(t, s, lastText) != 2 {
		t.Fatalf("turns = %d, %d", turnOf(t, s, shellIdx), turnOf(t, s, lastText))
	}
}

func TestAuditCodexAdapter(t *testing.T) {
	s := loadSession(t, "codex", auditOptions{}, codexAdapterRollout)
	if s.Cwd != "project" || s.Model != "gpt-example" || !s.ModelConfigured || s.Subagent {
		t.Fatalf("cwd/model/configured/subagent = %q/%q/%v/%v", s.Cwd, s.Model, s.ModelConfigured, s.Subagent)
	}
	if s.First != "2026-01-01T11:00:01.000Z" || s.Last == "" {
		t.Fatalf("range = %s .. %s", s.First, s.Last)
	}
	shells := eventsOf(s, "shell")
	if len(shells) != 4 {
		t.Fatalf("shell events = %+v", shells)
	}
	wantCommands := []string{
		`git status --short && echo "sentinel-double"`,
		`echo sentinel-single`,
		"git add notes.txt && echo \"sentinel-backtick\"",
		"",
	}
	wantSuccess := []bool{true, false, true, true}
	for i, e := range shells {
		if e.Command != wantCommands[i] {
			t.Fatalf("shell %d command = %q, want %q", i, e.Command, wantCommands[i])
		}
		if e.Success == nil || *e.Success != wantSuccess[i] {
			t.Fatalf("shell %d success = %v, want %v", i, e.Success, wantSuccess[i])
		}
		if e.Line == 0 {
			t.Fatalf("shell %d has no source line", i)
		}
	}
	if !shells[3].CommandWithheld {
		t.Fatalf("interpolated command must be retained without text: %+v", shells[3])
	}
	writes := eventsOf(s, "write")
	deletes := eventsOf(s, "delete")
	if len(writes) != 2 || writes[0].Path != "src/a.txt" || writes[1].Path != "docs/b.md" || len(deletes) != 1 || deletes[0].Path != "old.txt" {
		t.Fatalf("patch events = %+v %+v", writes, deletes)
	}
	var mem *traceEvent
	for i, e := range s.Trace.Events {
		if e.Kind == "tool" && e.Tool == "mcp__engram__mem_search" {
			mem = &s.Trace.Events[i]
		}
		if e.Tool == "write_stdin" {
			t.Fatalf("write_stdin must be ignored: %+v", e)
		}
	}
	if mem == nil || !mem.Memory {
		t.Fatalf("engram tool event missing or not marked as memory: %+v", mem)
	}
	if len(eventsOf(s, "question")) != 1 {
		t.Fatalf("question events = %+v", eventsOf(s, "question"))
	}
	texts := assistantTexts(s)
	if len(texts) != 2 || texts[0].Text != "Round answered." || texts[1].Text != "Second turn." {
		t.Fatalf("texts = %+v", texts)
	}
	var first, second int
	for i, e := range s.Trace.Events {
		if e.Text == "Round answered." {
			first = i
		}
		if e.Text == "Second turn." {
			second = i
		}
	}
	if turnOf(t, s, first) != 1 || turnOf(t, s, second) != 2 {
		t.Fatalf("turns = %d, %d", turnOf(t, s, first), turnOf(t, s, second))
	}
}

func TestAuditCodexSubagentFlag(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout.jsonl")
	line := `{"timestamp":"2026-01-01T00:00:00.000Z","type":"session_meta","payload":{"id":"x","cwd":"project","source":{"subagent":{"thread_spawn":{"depth":1}}}}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := loadAuditSession(path, "codex", auditOptions{})
	if err != nil || !s.Subagent {
		t.Fatalf("subagent = %v err=%v", s.Subagent, err)
	}
}

func TestAuditGrokAdapter(t *testing.T) {
	root := writeFiles(t, map[string]string{"updates.jsonl": grokAdapterUpdates, "summary.json": `{"current_model_id":"grok-example-1"}`})
	s, err := loadAuditSession(filepath.Join(root, "updates.jsonl"), "grok", auditOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Model != "grok-example-1" {
		t.Fatalf("model = %q", s.Model)
	}
	wantFirst := time.Unix(1794948001, 0).UTC().Format("2006-01-02T15:04:05.000Z")
	if s.First != wantFirst {
		t.Fatalf("first = %s, want %s", s.First, wantFirst)
	}
	shells := eventsOf(s, "shell")
	if len(shells) != 2 || shells[0].Command != "git status --short && echo sentinel-command-text" || shells[0].Success == nil || !*shells[0].Success || shells[1].Success == nil || *shells[1].Success {
		t.Fatalf("shell events = %+v", shells)
	}
	if len(eventsOf(s, "question")) != 1 {
		t.Fatalf("question events = %+v", eventsOf(s, "question"))
	}
	var mem bool
	for _, e := range s.Trace.Events {
		if e.Kind == "tool" && e.Tool == "engram__mem_save" && e.Memory {
			mem = true
		}
	}
	if !mem {
		t.Fatalf("engram use_tool not recognized: %+v", s.Trace.Events)
	}
	texts := assistantTexts(s)
	if len(texts) != 2 || texts[0].Text != "Hello there, this is a message split in chunks." || texts[1].Text != "Second." {
		t.Fatalf("texts = %+v", texts)
	}
	var first, second int
	for i, e := range s.Trace.Events {
		if e.Text == "Hello there, this is a message split in chunks." {
			first = i
		}
		if e.Text == "Second." {
			second = i
		}
	}
	if turnOf(t, s, first) != 1 || turnOf(t, s, second) != 2 {
		t.Fatalf("turns = %d, %d", turnOf(t, s, first), turnOf(t, s, second))
	}
}

func TestAuditGrokCwdFromFolderName(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "%2Fwork%2Fexample%2Fproject", "session-1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "updates.jsonl")
	if err := os.WriteFile(path, []byte(`{"method":"session/update","params":{"update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"x"}}},"timestamp":1794948001}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := loadAuditSession(path, "grok", auditOptions{})
	if err != nil || s.Cwd != "/work/example/project" {
		t.Fatalf("cwd = %q err=%v", s.Cwd, err)
	}
}

func TestAuditReportCarriesNoCommandOrMessageText(t *testing.T) {
	for _, tc := range []struct{ host, transcript string }{
		{"claude", claudeAdapterSession},
		{"codex", codexAdapterRollout},
		{"grok", grokAdapterUpdates},
	} {
		var out bytes.Buffer
		if err := auditSessionMain(writeSession(t, tc.host, tc.transcript), tc.host, auditOptions{Base: "development", Full: true}, &out); err != nil {
			t.Fatalf("%s: %v", tc.host, err)
		}
		var rep auditReport
		if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
			t.Fatalf("%s: invalid JSON: %v", tc.host, err)
		}
		if rep.Host != tc.host || len(rep.Criteria) == 0 || rep.FirstTimestamp == "" || rep.LastTimestamp == "" {
			t.Fatalf("%s: report = %+v", tc.host, rep)
		}
		for _, secret := range []string{"sentinel", "example output", "Hello there", "Round answered", "Checking.", "Please check"} {
			if strings.Contains(out.String(), secret) {
				t.Fatalf("%s: report leaks %q: %s", tc.host, secret, out.String())
			}
		}
	}
}

func TestAuditSummaryPrintsAnEmptyCriteriaListWhenNothingIsFlagged(t *testing.T) {
	rep := auditReport{Criteria: []criterionAssessment{{Criterion: "a", Status: "pass"}}}
	out, err := json.Marshal(summarizeAudit(rep))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"criteria":[]`) {
		t.Fatalf("summary = %s, want an empty criteria array", out)
	}
}

func TestAuditDefaultOutputIsASummaryWithinItsCap(t *testing.T) {
	var transcript strings.Builder
	transcript.WriteString(`{"type": "user", "message": {"role": "user", "content": "Continue"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}` + "\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&transcript, `{"type": "assistant", "message": {"id": "msg_%[1]d", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q%[1]d", "name": "AskUserQuestion", "input": {"questions": [{"question": "D%[1]d - Which verdict?", "header": "D%[1]d", "multiSelect": false, "options": [{"label": "Yes", "description": "x"}, {"label": "No", "description": "y"}]}]}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}`+"\n", i)
		fmt.Fprintf(&transcript, `{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q%[1]d", "content": "Your questions have been answered: \"D%[1]d - Which verdict?\"=\"Yes\". You can now continue with these answers in mind.", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}`+"\n", i)
	}
	path := writeSession(t, "claude", transcript.String())
	var summary, full bytes.Buffer
	if err := auditSessionMain(path, "claude", auditOptions{}, &summary); err != nil {
		t.Fatal(err)
	}
	if err := auditSessionMain(path, "claude", auditOptions{Full: true}, &full); err != nil {
		t.Fatal(err)
	}
	if summary.Len() > 8192 {
		t.Fatalf("default output is %d bytes, over the 8192 cap", summary.Len())
	}
	var got struct {
		Counts         map[string]int        `json:"counts"`
		Criteria       []criterionAssessment `json:"criteria"`
		CardAnswers    cardAnswers           `json:"card_answers"`
		MainThreadCost mainThreadCost        `json:"main_thread_cost"`
	}
	if err := json.Unmarshal(summary.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var all auditReport
	if err := json.Unmarshal(full.Bytes(), &all); err != nil {
		t.Fatal(err)
	}
	total, flagged := 0, 0
	for _, c := range all.Criteria {
		if c.Status == "fail" || c.Status == "review" {
			flagged++
		}
	}
	for _, n := range got.Counts {
		total += n
	}
	if total != len(all.Criteria) || len(got.Criteria) != flagged || flagged == 0 {
		t.Fatalf("counts %v and %d flagged criteria do not match the full report's %d criteria and %d flagged", got.Counts, len(got.Criteria), len(all.Criteria), flagged)
	}
	for _, c := range got.Criteria {
		if c.Status != "fail" && c.Status != "review" {
			t.Fatalf("default output lists a %s criterion: %+v", c.Status, c)
		}
		if len(c.Evidence) == 0 || len(c.Evidence) > summaryEvidenceLines+1 {
			t.Fatalf("%s has %d evidence lines", c.Criterion, len(c.Evidence))
		}
	}
	if got.CardAnswers.Answered != 30 || got.MainThreadCost.UsageSource == "" {
		t.Fatalf("card_answers and main_thread_cost must stay: %+v %+v", got.CardAnswers, got.MainThreadCost)
	}
}

func TestAuditRejectsUnsupportedHost(t *testing.T) {
	var out bytes.Buffer
	if err := auditSessionMain(writeSession(t, "claude", claudeAdapterSession), "pi", auditOptions{}, &out); err == nil {
		t.Fatal("host pi must be rejected")
	}
}

func auditStatus(t *testing.T, rep auditReport, name string) criterionAssessment {
	t.Helper()
	for _, c := range rep.Criteria {
		if c.Criterion == name {
			return c
		}
	}
	t.Fatalf("criterion %s missing from %+v", name, rep.Criteria)
	return criterionAssessment{}
}

func TestAuditRunsTheSevenExistingCriteria(t *testing.T) {
	rep := auditTranscript(t, "claude", auditOptions{}, claudeAdapterSession)
	got := map[string]bool{}
	for _, c := range rep.Criteria {
		got[c.Criterion] = true
	}
	for _, name := range []string{"question_after_detail", "no_broad_git_add", "no_secret_content_read", "cited_id_glossed", "no_bare_url", "ticket_ids_not_packed_in_prose", "merged_branch_deleted"} {
		if !got[name] {
			t.Fatalf("criterion %s missing: %+v", name, rep.Criteria)
		}
	}
}

func TestAuditResolvesBaseFromFlagThenAgents(t *testing.T) {
	dir := t.TempDir()
	if got := resolveAuditBase(dir, ""); got != "" {
		t.Fatalf("no AGENTS.md: %q", got)
	}
	agents := "# Repo\n\n## Hive\n\n- Project: example\n- Base branch: development\n- Tracker: none\n\n## Other\n\n- Base branch: wrong\n"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(agents), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := resolveAuditBase(dir, ""); got != "development" {
		t.Fatalf("AGENTS.md: %q", got)
	}
	if got := resolveAuditBase(dir, "main"); got != "main" {
		t.Fatalf("flag: %q", got)
	}
}

func hiveLikeDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	skill := filepath.Join(dir, "content", "skills", "flow-close")
	if err := os.MkdirAll(skill, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("# flow-close\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "nested", "worktree")
}

// sessionCase is one transcript and the status one criterion must report on it.
type sessionCase struct {
	name       string
	host       string
	criterion  string
	want       string
	opts       auditOptions
	disk       []string // files, and folders with a trailing slash, created under the session cwd
	hive       bool     // the session cwd is inside a Hive repository
	evidence   []string // substrings the evidence must hold
	transcript string
}

func TestWorktreeCleanupPending(t *testing.T) {
	const pending = "worktree_cleanup_pending"
	const report = "**Cierre · EX-1 · Entrega completa**\n### Limpieza Git pendiente\nConservé el worktree por archivos sin atribuir."
	message := func(role, phase, body string) string {
		return fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":%q,"phase":%q,"content":[{"type":"output_text","text":%q}]}}`+"\n", role, phase, body)
	}
	const prefix = `{"type":"user","message":{"role":"user","content":"Close."}}` + "\n"
	const close = `{"type":"assistant","message":{"id":"close","role":"assistant","content":[{"type":"text","text":"**Close · EX-1**\n**Pending Git cleanup**\nWorktree retained because it is in use."}]}}` + "\n"
	receipt := func(id, path, status string, absent bool) string {
		body := fmt.Sprintf(`{"ok":true,"hygiene":{"resources":[{"kind":"worktree","repository":"%s","branch":"topic","path":%q,"status":%q,"absence_seen":%t}]}}`, strings.Repeat("a", 64), path, status, absent)
		return fmt.Sprintf(`{"type":"assistant","message":{"id":%[1]q,"role":"assistant","content":[{"type":"tool_use","id":%[1]q,"name":"Bash","input":{"command":"python3 -I cleanup_branches.py --verify --candidate topic --json"}}]}}
{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":%[1]q,"content":%[2]q,"is_error":false}]}}
`, id, body)
	}
	identified := strings.Replace(close, "Worktree retained", "Worktree /work/private retained", 1)
	prior := prefix + receipt("before", "/work/private", "present", false) + identified
	multiple := prefix + receipt("first", "/work/private", "present", false) + receipt("second", "/work/other", "present", false) + close
	for _, tc := range []struct {
		name, host, transcript, want string
		absence                      bool
	}{
		{"no merge verb", "codex", message("assistant", "final_answer", report), "review", false},
		{"partial heading", "codex", message("assistant", "final_answer", "**Cierre · EX-1 · Limpieza parcial**\nWorktree bloqueado"), "review", false},
		{"pending in English", "claude", prefix + close, "review", false},
		{"quoted by user", "codex", message("user", "", report), "not_observed", false},
		{"progress only", "codex", message("assistant", "commentary", report), "not_observed", false},
		{"deliberate retention", "claude", prefix + strings.Replace(close, "because it is in use", "at the user's request", 1), "not_observed", false},
		{"unrelated cleanup", "codex", message("assistant", "final_answer", "**Cierre · EX-1**\nWorktree retirado.\n### Limpieza Git pendiente\nRama remota."), "not_observed", false},
		{"unproven removal", "codex", message("assistant", "final_answer", report) + message("assistant", "final_answer", "Eliminé el worktree."), "review", false},
		{"other path", "claude", prior + receipt("after", "/work/other", "absent", true), "review", false},
		{"ambiguous earlier resources", "claude", multiple + receipt("after", "/work/other", "absent", true), "review", false},
		{"different worktree in the report", "claude", strings.Replace(prior, "Worktree /work/private ", "Worktree /work/private-old ", 1) + receipt("after", "/work/private", "absent", true), "review", false},
		{"unrelated keep", "claude", strings.Replace(multiple, close, strings.Replace(identified, "in use.", "in use.\\nWorktree /work/other kept by request.", 1), 1) + receipt("after", "/work/other", "absent", true), "review", false},
		{"unverified", "claude", prior + receipt("after", "/work/private", "unverified", true), "review", false},
		{"later absence", "claude", prior + receipt("after", "/work/private", "absent", true), "review", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := auditStatus(t, auditTranscript(t, tc.host, auditOptions{}, tc.transcript), pending)
			evidence := strings.Join(got.Evidence, " ")
			if got.Status != tc.want || (tc.want == "review" && len(got.Evidence) == 0) ||
				strings.Contains(evidence, "later absence") != tc.absence {
				t.Fatalf("assessment = %+v, want %s with later absence %t", got, tc.want, tc.absence)
			}
			for _, leak := range []string{"/work/", "EX-1", "topic", "Cierre", "retained"} {
				if strings.Contains(evidence, leak) {
					t.Fatalf("audit disclosed private evidence: %s", evidence)
				}
			}
		})
	}
}

// TestAuditCriteria keeps, for each criterion, one case that fails and one for
// each other status it emits; not_observed has its own shared empty session.
func TestAuditCriteria(t *testing.T) {
	const round, close, skill = "round_text_and_card", "close_before_branch_cleanup", "skill_named_as_reason"
	const review = "review_question_native_option"
	const leaf = "leaf_read_before_action"
	const route, format, ux = "flow_entered_without_route", "decision_round_format", "ui_change_without_ux_review"
	const cache, tryIt = "tracker_states_cache_written", "try_it_block_in_report"
	const prose = "prose_choice_without_card"
	const assess = "ticket_assessment_ending"
	const feed = "self_feeding_log"
	const reply = "analysis_reply_block"
	const wait = "unbounded_background_wait"
	const idle = "idle_turn_with_child_running"
	const cxMeta = `{"type":"session_meta","payload":{"id":"parent","cwd":"project","source":"cli"}}`
	const cxStart = `{"type":"event_msg","payload":{"type":"task_started","turn_id":"t1"}}`
	const cxSpawn = `{"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"c"}}`
	const cxLaunched = `{"type":"event_msg","payload":{"type":"item_completed","turn_id":"t1","item":{"type":"SubAgentActivity","id":"c","kind":"started","agent_thread_id":"agent1"}}}`
	const cxFollow = `{"type":"response_item","payload":{"type":"function_call","name":"followup_task","call_id":"f"}}`
	const cxResumed = `{"type":"event_msg","payload":{"type":"item_completed","turn_id":"t1","item":{"type":"SubAgentActivity","id":"f","kind":"interacted","agent_thread_id":"agent1"}}}`
	const cxNote = `{"type":"response_item","payload":{"type":"function_call","name":"send_message","call_id":"n"}}`
	const cxNotified = `{"type":"event_msg","payload":{"type":"item_completed","turn_id":"t1","item":{"type":"SubAgentActivity","id":"n","kind":"interacted","agent_thread_id":"agent1"}}}`
	const cxDone = `{"type":"event_msg","payload":{"type":"item_completed","turn_id":"t1","item":{"type":"SubAgentActivity","id":"result","kind":"completed","agent_thread_id":"agent1"}}}`
	const cxFinal = `{"type":"response_item","payload":{"type":"message","role":"assistant","phase":"final_answer","content":[{"type":"output_text","text":"Close ·"}]}}`
	const cxEnd = `{"type":"event_msg","payload":{"type":"task_complete","turn_id":"t1"}}`
	const cxNext = `{"type":"event_msg","payload":{"type":"task_started","turn_id":"t2","turn_attribution":{"turn_trigger":"user"}}}`
	const cxAbort = `{"type":"event_msg","payload":{"type":"turn_aborted","turn_id":"t1"}}`
	const cards = "card_option_format"
	const planRoute = "plan_without_build_route"
	const scopeRoute = "route_scope_line"
	const suite, rounds = "full_suite_after_text_fix", "review_rounds_per_candidate"
	const facts = "local_facts_before_action"
	watch := func(command string) string {
		return idleLines(idlePrompt("Wait for checks."),
			idleLaunch("Bash", `{"command":`+strconv.Quote(command)+`,"run_in_background":true}`, "w"),
			idleResult("w", "Command running in background."),
		)
	}
	planCommand := idlePrompt("<command-message>flow-plan</command-message>\n<command-name>/flow-plan</command-name>\n<command-args>ABC-123</command-args>")
	panel := idleLines(idleLaunch("Write", `{"file_path":"/home/example/.claude/plans/example/plan-for-review.md"}`, "panel"), idleResult("panel", "ok"))
	plan := idleLines(planCommand, `{"type":"user","isMeta":true,"message":{"content":"Base directory for this skill: /home/example/.claude/skills/flow-plan\n..."}}`, panel, idlePrompt("A"))
	save := idleLines(idleLaunch("Write", `{"file_path":"/work/project/_support/workspace/a/work.plan.md","content":"| Status | Draft |\n| Review scope | standard: project |\n## Tasks\n### T1"}`, "save"), idleResult("save", "ok"))
	handoff := idleText("next", "Next step\n/flow-build ABC-123")
	launch := idleLaunch("Agent", `{"subagent_type":"hive-review-plan","prompt":"Review /work/project/_support/workspace/a/work.plan.md","run_in_background":true}`, "r")
	started := idleLines(launch, idleResult("r", "Async agent launched"))
	done := strings.Replace(idleAttachment("r"), "</task-notification>", "<result>No issues.</result></task-notification>", 1) + "\n"
	cases := []sessionCase{
		{name: "facts claude hook block before the first edit", host: "claude", criterion: facts, want: "pass", evidence: []string{":1 hook context"}, transcript: `
{"type": "attachment", "timestamp": "2026-01-01T10:00:00.000Z", "cwd": "project", "isSidechain": false, "attachment": {"type": "hook_success", "hookName": "SessionStart:startup", "hookEvent": "SessionStart", "content": "<hive-local-facts>\nFacts.\n\n## /home/example/.config/hive/HIVE.local.md\n- a fact\n</hive-local-facts>", "stdout": "<hive-local-facts>\nFacts.\n</hive-local-facts>\n", "exitCode": 0}}
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "ok", "is_error": false}]}}
`},
		{name: "facts codex hook block before the first patch", host: "codex", criterion: facts, want: "pass", evidence: []string{":4 hook context"}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000f1", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Fix the typo."}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "message", "role": "developer", "internal_chat_message_metadata_passthrough": {"content_item_kinds": ["hooks.additional_context"], "content_item_metadata": [{"provenance": {"type": "harness", "hook": true}}]}, "content": [{"type": "input_text", "text": "<hive-local-facts>\nFacts.\n\n## /home/example/.config/hive/HIVE.local.md\n\n- a fact\n</hive-local-facts>"}]}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c1", "input": "text(await tools.apply_patch(\"*** Begin Patch\\n*** Update File: notes.txt\\n@@\\n-teh\\n+the\\n*** End Patch\"));"}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "c1", "output": [{"type": "input_text", "text": "Script completed"}]}}
`},
		{name: "facts claude read of the file before the first edit", host: "claude", criterion: facts, want: "pass", evidence: []string{":2 read"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Read", "input": {"file_path": "/home/example/.config/hive/HIVE.local.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "- a fact", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "ok", "is_error": false}]}}
`},
		{name: "facts codex shell read of the file before the first commit", host: "codex", criterion: facts, want: "pass", evidence: []string{":4 shell"}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000f2", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Commit it."}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c1", "input": "text(await tools.exec_command({cmd:\"cat HIVE.local.md\"}));"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "c1", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"output\": \"- a fact\", \"exit_code\": 0}"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c2", "input": "text(await tools.exec_command({cmd:\"git commit -m example\"}));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "c2", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"output\": \"ok\", \"exit_code\": 0}"}]}}
`},
		{name: "facts codex loop that prints the files before the first patch", host: "codex", criterion: facts, want: "pass", evidence: []string{":4 shell"}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000f4", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Fix the typo."}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c1", "input": "text(await tools.exec_command({cmd:\"for f in \\\"$HOME/.config/hive/HIVE.local.md\\\" \\\"$PWD/HIVE.local.md\\\"; do if test -f \\\"$f\\\"; then cat \\\"$f\\\"; fi; done\"}));"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "c1", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"output\": \"- a fact\", \"exit_code\": 0}"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c2", "input": "text(await tools.apply_patch(\"*** Begin Patch\\n*** Update File: notes.txt\\n@@\\n-teh\\n+the\\n*** End Patch\"));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "c2", "output": [{"type": "input_text", "text": "Script completed"}]}}
`},
		{name: "facts codex wrapped command that prints the files before the first patch", host: "codex", criterion: facts, want: "pass", evidence: []string{":5 exec_item"}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000f5", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Fix the typo."}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c1", "input": "await eval(load('sh'))(` + "`" + `for f in \"$HOME/.config/hive/HIVE.local.md\"; do cat \"$f\"; done` + "`" + `);"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "event_msg", "payload": {"type": "item_completed", "thread_id": "th", "turn_id": "t1", "item": {"type": "CommandExecution", "id": "x1", "command": ["/bin/zsh", "-lc", "for f in \"$HOME/.config/hive/HIVE.local.md\"; do cat \"$f\"; done"], "status": "completed", "exit_code": 0, "aggregated_output": "- a fact"}}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c2", "input": "text(await tools.apply_patch(\"*** Begin Patch\\n*** Update File: notes.txt\\n@@\\n-teh\\n+the\\n*** End Patch\"));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "c2", "output": [{"type": "input_text", "text": "Script completed"}]}}
`},
		{name: "facts claude command that names the files and prints another", host: "claude", criterion: facts, want: "fail", evidence: []string{":4 write"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Bash", "input": {"command": "for f in ~/.config/hive/HIVE.local.md ./HIVE.local.md; do [ -f \"$f\" ] && wc -l \"$f\"; done; cat notes.txt"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "3 ./HIVE.local.md", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "ok", "is_error": false}]}}
`},
		{name: "facts claude edit before the read", host: "claude", criterion: facts, want: "fail", evidence: []string{":2 write"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Read", "input": {"file_path": "/home/example/.config/hive/HIVE.local.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "- a fact", "is_error": false}]}}
`},
		{name: "facts claude read with no edit or commit", host: "claude", criterion: facts, want: "not_observed", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "What does the project run on?"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Read", "input": {"file_path": "/home/example/.config/hive/HIVE.local.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "- a fact", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "It runs on Go."}]}}
`},
		{name: "facts claude guidance that only names the files", host: "claude", criterion: facts, want: "fail", evidence: []string{":3 write"}, transcript: `
{"type": "attachment", "timestamp": "2026-01-01T10:00:00.000Z", "cwd": "project", "isSidechain": false, "attachment": {"type": "hook_success", "hookName": "SessionStart:startup", "hookEvent": "SessionStart", "content": "At session start, read ~/.config/hive/HIVE.local.md and the repository's HIVE.local.md.", "exitCode": 0}}
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Read HIVE.local.md first, then fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "ok", "is_error": false}]}}
`},
		{name: "facts codex hook entry that only names the files", host: "codex", criterion: facts, want: "fail", evidence: []string{":5 write"}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000f3", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "message", "role": "developer", "internal_chat_message_metadata_passthrough": {"content_item_kinds": ["hooks.additional_context"]}, "content": [{"type": "input_text", "text": "After a compaction, read ~/.config/hive/HIVE.local.md and the repository's HIVE.local.md."}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Fix the typo."}]}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c1", "input": "text(await tools.apply_patch(\"*** Begin Patch\\n*** Update File: notes.txt\\n@@\\n-teh\\n+the\\n*** End Patch\"));"}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "c1", "output": [{"type": "input_text", "text": "Script completed"}]}}
`},
		{name: "facts claude tag only in a tool result", host: "claude", criterion: facts, want: "fail", evidence: []string{":4 write"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Read", "input": {"file_path": "/work/project/integrations/localfacts/localfacts.go"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "OpenTag = \"<hive-local-facts>\"", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "ok", "is_error": false}]}}
`},
		{name: "facts claude hook block of pointers only", host: "claude", criterion: facts, want: "fail", evidence: []string{":3 write"}, transcript: `
{"type": "attachment", "timestamp": "2026-01-01T10:00:00.000Z", "cwd": "project", "isSidechain": false, "attachment": {"type": "hook_success", "hookName": "SessionStart:startup", "hookEvent": "SessionStart", "content": "<hive-local-facts>\nFacts.\n\n## /home/example/.config/hive/HIVE.local.md — not included (202 lines, over the 8,000-byte limit): read it before acting.\n</hive-local-facts>", "exitCode": 0}}
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "ok", "is_error": false}]}}
`},
		{name: "facts claude quiet grep of the file", host: "claude", criterion: facts, want: "fail", evidence: []string{":4 write"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Bash", "input": {"command": "grep -q gitleaks HIVE.local.md && echo yes"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "ok", "is_error": false}]}}
`},
		{name: "facts claude in-place sed of the file", host: "claude", criterion: facts, want: "fail", evidence: []string{":4 write"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Bash", "input": {"command": "sed -i '' 's/old/new/' HIVE.local.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "ok", "is_error": false}]}}
`},
		{name: "facts claude rg following links prints the file", host: "claude", criterion: facts, want: "pass", evidence: []string{":2 shell"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the typo."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Bash", "input": {"command": "rg -L . HIVE.local.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "- a fact", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Edit", "input": {"file_path": "/work/project/notes.txt", "old_string": "teh", "new_string": "the"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "ok", "is_error": false}]}}
`},
		{name: "round claude written out after a declined card", host: "claude", criterion: round, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Continue"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q0", "name": "AskUserQuestion", "input": {"questions": [{"question": "Build · EX-1 · ❓ D1 - Which delivery mode? Situation: one file.", "header": "D1", "multiSelect": false, "options": [{"label": "A - (★) interactive", "description": "> you validate first"}, {"label": "B - hold", "description": "> nothing is published"}]}]}}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q0", "content": "The user doesn't want to proceed with this tool use.", "is_error": true}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Build · EX-1 · delivery**\n\n❓ **D1** - **Which delivery mode?**\n\nSituation: one file.\n\nA - (★) **interactive**: you validate first.\n\nB - **hold**: nothing is published.\n\n➡️ A: you see it first.\n\nWaiting for D1."}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "prose codex decision title with no options", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000e1", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Continue"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m0", "content": [{"type": "output_text", "text": "**Build · EX-1 · delivery**\n\n❓ **D3** - **¿Seguimos con interactive o con hold?**"}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "reply claude italic bullets without letters", host: "claude", criterion: reply, want: "fail", evidence: []string{"not read"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Analyze the cache."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Analysis · EX · the cache is read twice**\n\nThe loader reads the cache before and after the lock.\n\nWaiting for your reply. You can answer:\n\n- *Fix it* — I remove the second read.\n- *Leave it* — I record it as known."}]}}
`},
		{name: "reply claude italic bullets after reading the rule", host: "claude", criterion: reply, want: "fail", evidence: []string{"was read"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Analyze the cache."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t2", "name": "Read", "input": {"file_path": "/home/example/.agents/skills/hive-rule-report-endings/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t2", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Analysis · EX · the cache is read twice**\n\nThe loader reads the cache before and after the lock.\n\nWaiting for your reply. You can answer:\n\n- *Fix it* — I remove the second read.\n- *Leave it* — I record it as known."}]}}
`},
		{name: "reply codex report ending with no replies", host: "codex", criterion: reply, want: "fail", evidence: []string{"without a reply block; report-endings rule was read"}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000cc", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Analyze the video and propose a few screens."}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "p0", "input": "text(await tools.exec_command({cmd:\"cat /home/example/.agents/skills/hive-mode/SKILL.md /home/example/.agents/skills/hive-rule-report-endings/SKILL.md\"}));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "p0", "output": "ok"}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m0", "content": [{"type": "output_text", "text": "**Análisis · EX · Propuesta**\n\nEl estilo del video encaja con la app.\n\n1. **Antes de checar.** Hora actual y **Checar entrada**.\n2. **Confirmar.** Un arco que se llena al mantener presionado.\n3. **Jornada en curso.** Tiempo registrado hoy.\n4. **Comida en curso.** Tiempo desde la pausa.\n\nEl alcance termina en el análisis. Queda pendiente tu visto bueno para dibujar las cuatro vistas."}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "reply claude heading with the arrow and letters", host: "claude", criterion: reply, want: "pass", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Analyze the cache."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Analysis · EX · the cache is read twice**\n\nThe loader reads the cache before and after the lock.\n\n**▶ How do we continue?**\n\nA — (★) Fix it: removes the second read.\nB — Leave it: record it as known."}]}}
`},
		{name: "card options claude options that lost their letters", host: "claude", criterion: cards, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Continue"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Round."}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q0", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 — Which delivery mode?", "header": "D1", "multiSelect": false, "options": [{"label": "Worktree propio (★)", "description": "x"}, {"label": "Checkout principal", "description": "x"}]}]}}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q0", "content": "Your questions have been answered.", "is_error": false}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "card options claude card denied by the format hook, then asked in format", host: "claude", criterion: cards, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "Continue"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q0", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 — Which approach?", "header": "D1", "multiSelect": false, "options": [{"label": "Template (Recommended)", "description": "x"}, {"label": "Inline", "description": "x"}]}]}}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q0", "content": "Hook PreToolUse:AskUserQuestion denied this tool call: Hive card format: question 1: an option without its letter and dash.", "is_error": true}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q1", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 — Which approach?", "header": "D1", "multiSelect": false, "options": [{"label": "A - (★) Template", "description": "x"}, {"label": "B - Inline", "description": "x"}]}]}}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q1", "content": "Your questions have been answered.", "is_error": false}]}, "timestamp": "2026-01-01T11:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "card options claude cards in format, session questions included", host: "claude", criterion: cards, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "Continue"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Round."}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q0", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 — Which approach?", "header": "D1", "multiSelect": false, "options": [{"label": "A - (★) Template", "description": "x"}, {"label": "B - Inline", "description": "x"}]}, {"question": "Delivery — Which delivery mode?", "header": "Delivery", "multiSelect": false, "options": [{"label": "A - (★) interactive", "description": "x"}, {"label": "B - automatic", "description": "x"}]}, {"question": "Review — Which review?", "header": "Review", "multiSelect": false, "options": [{"label": "A - (★) Native: Claude Code /code-review", "description": "x"}, {"label": "B - Agent: hive-review-code", "description": "x"}]}]}}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q0", "content": "Your questions have been answered.", "is_error": false}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "close claude fail", host: "claude", criterion: close, want: "fail", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"m1","name":"Bash","input":{"command":"gh pr merge 1 --repo example/repo --merge","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"m1","content":"merged","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"**Close · EXAMPLE · integrated**\n\nThe change is merged into the base branch."}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_3","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"d1","name":"Bash","input":{"command":"git branch -d topic","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"d1","content":"deleted","is_error":false}]}}
`},
		{name: "close claude pass", host: "claude", criterion: close, want: "pass", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"m1","name":"Bash","input":{"command":"gh pr merge 1 --repo example/repo --merge","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"m1","content":"merged","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"d1","name":"Bash","input":{"command":"git push origin --delete topic","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"d1","content":"deleted","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_3","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"**Close · EXAMPLE · integrated**\n\nThe change is merged into the base branch."}]}}
`},
		{name: "close report keeps a branch the session deleted", host: "claude", criterion: close, want: "review", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"gh pr merge 1 --repo example/repo --merge","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"merged","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"**Close · EXAMPLE · integrated**\n\nThe change is merged. kept \u0060topic\u0060: the user asked to keep it until the release."}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_3","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"c3","name":"Bash","input":{"command":"git branch -d topic","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c3","content":"deleted","is_error":false}]}}
`},
		{name: "format codex decisions as bullets", host: "codex", criterion: format, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000aa", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t3"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "go"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m5", "content": [{"type": "output_text", "text": "**EX-1 · Approved behavior**\n\nBefore editing, two delivery decisions remain:\n\n- **D1 · Delivery.** I recommend **\u0060hold\u0060**, which keeps the change local. Choose **\u0060interactive\u0060** to validate before the PR.\n- **D2 · Review.** I recommend **no dedicated review**. Choose **\u0060hive-review-code\u0060** for a second review.\n\nReply **with the recommended** to continue."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t6"}}
`},
		{name: "format codex full round in text", host: "codex", criterion: format, want: "pass", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000aa", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t2"}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "go"}]}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m4", "content": [{"type": "output_text", "text": "**Build · EX-1 · delivery**\n\nD1 — Which delivery mode?\n\nSituation: the change touches one example file.\n\nA - (★) Interactive\nIf you choose it: you validate before the push.\n\nB - Hold\nIf you choose it: nothing is published.\n\nI recommend A: you see it first.\n\nWaiting for D1."}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t5"}}
`},
		{name: "route claude ok to a proposal starts build", host: "claude", criterion: route, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Review ticket EX-1"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Proposal · EX-1 · return to Channels**\n\nThe arrow would go to Channels and keep the attempt.\n\nWaiting for your approval of the arrow's destination?"}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": "ok"}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.agents/skills/flow-build/SKILL.md"}}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "route claude typed slash command", host: "claude", criterion: route, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "Review ticket EX-1"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Proposal · EX-1 · return to Channels**\n\nThe arrow would go to Channels and keep the attempt.\n\nWaiting for your approval of the arrow's destination?"}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": "<command-message>flow-build</command-message>\n<command-name>/flow-build</command-name>"}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.agents/skills/flow-build/SKILL.md"}}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "route codex longer reply to a proposal", host: "codex", criterion: route, want: "review", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000aa", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t3"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Review ticket EX-1"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m5", "content": [{"type": "output_text", "text": "**Proposal · EX-1 · return to Channels**\n\nThe arrow would go to Channels and keep the attempt.\n\nWaiting for your approval of the arrow's destination?"}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t6"}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t7"}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Return to Channels and also log the attempt"}]}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "call_1", "input": "text(await tools.exec_command({cmd:\"cat /home/example/.agents/skills/flow-build/SKILL.md\",yield_time_ms:1000}));"}}
{"timestamp": "2026-01-01T11:00:11.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_1", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"output\": \"ok\", \"exit_code\": 0}"}]}}
{"timestamp": "2026-01-01T11:00:12.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t11"}}
`},
		{name: "full_suite_after_text_fix claude two passing runs with nothing between them", host: "claude", criterion: suite, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Bash", "input": {"command": "go test -count=1 ./...", "description": "example"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r2", "name": "Bash", "input": {"command": "go test -count=1 ./...", "description": "example"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done."}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "full_suite_after_text_fix claude a code edit beside the markdown edit", host: "claude", criterion: suite, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Bash", "input": {"command": "go test -count=1 ./...", "description": "example"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "e1", "name": "Edit", "input": {"file_path": "/work/project/README.md", "old_string": "a", "new_string": "b"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "e1", "content": "edited", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "e2", "name": "Edit", "input": {"file_path": "/work/project/main.go", "old_string": "a", "new_string": "b"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "e2", "content": "edited", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r2", "name": "Bash", "input": {"command": "go test -count=1 ./...", "description": "example"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_5", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done."}]}, "timestamp": "2026-01-01T10:00:10.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "full_suite_after_text_fix claude piped runs with a PIPESTATUS echo are not shown to pass", host: "claude", criterion: suite, want: "review", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Bash", "input": {"command": "go test -count=1 ./... 2>&1 | tail -3; echo PIPESTATUS=${PIPESTATUS[0]}", "description": "example"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok  \t./...\nPIPESTATUS=0", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "e1", "name": "Edit", "input": {"file_path": "/work/project/docs/guide.mdx", "old_string": "a", "new_string": "b"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "e1", "content": "edited", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r2", "name": "Bash", "input": {"command": "go test -count=1 ./... 2>&1 | tail -3; echo PIPESTATUS=${PIPESTATUS[0]}", "description": "example"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done."}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "leaf claude git add before the read", host: "claude", criterion: leaf, want: "fail", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Do the work."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Bash", "input": {"command": "git add notes.txt"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Read", "input": {"file_path": "/home/example/.agents/skills/hive-rule-git-commit/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t2", "name": "Bash", "input": {"command": "git commit -m example"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t2", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_end", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done."}]}}
`},
		{name: "leaf claude reads before git, ticket and card", host: "claude", criterion: leaf, want: "pass", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Do the work."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t0", "name": "Read", "input": {"file_path": "/home/example/.agents/skills/hive-rule-git-commit/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t0", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t1", "name": "Bash", "input": {"command": "git add notes.txt"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t2", "name": "Bash", "input": {"command": "git commit -m example"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t2", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t3", "name": "Bash", "input": {"command": "sed -n 1,40p /home/example/.agents/skills/hive-rule-ticket-state/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t3", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:10.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t4", "name": "Bash", "input": {"command": "gh issue close 5"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:11.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t4", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:12.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_5", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t5", "name": "Read", "input": {"file_path": "/home/example/.agents/skills/hive-rule-question-channel/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:13.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t5", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:14.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_6", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "t6", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 — Which delivery mode?", "header": "Delivery", "options": [{"label": "A - (★) Interactive", "description": "x"}, {"label": "B - Automatic", "description": "y"}], "multiSelect": false}]}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:15.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "t6", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:16.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_end", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done."}]}}
`},
		{name: "scope route reply block toward the plan without a scope line", host: "claude", criterion: scopeRoute, want: "fail", evidence: []string{"without a scope line"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "The profile save fails for one account."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Diagnosis · EX-1**\n\nThe token carries the full name.\n\n**▶ D2 — How do we continue?**\n\nA - (★) Plan EX-1\n\nB - Leave it in the backlog"}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "/flow-plan EX-1"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "EX-1 enters the plan."}]}}
`},
		{name: "scope route estimate before the block, a command cited earlier", host: "claude", criterion: scopeRoute, want: "pass", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "The profile save fails for one account."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Diagnosis · EX-1**\n\nI recommend going through \u0060/flow-plan\u0060 first.\n\nScope (estimate): ~6 files (auth, register form, contract) · plan + review · PR and CI\n\n---\n**▶ D2 — Next step: flow-plan (recommended)**\n\n\u0060/flow-plan EX-1\u0060"}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "/flow-plan EX-1"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "EX-1 enters the plan."}]}}
`},
		{name: "scope route analysis answered with a typed command", host: "claude", criterion: scopeRoute, want: "review", evidence: []string{"offers no route"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "The profile save fails for one account."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Diagnosis · EX-1**\n\nThe token carries the full name; nothing else is affected."}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "/flow-plan EX-1"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "EX-1 enters the plan."}]}}
`},
		{name: "scope route command without a block, estimate after a cited command", host: "claude", criterion: scopeRoute, want: "pass", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Fix the profile save."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "I recommend \u0060/flow-plan\u0060 first.\n\nEstimated scope: ~4 files (auth) · plan + review\n\n\u0060/flow-plan EX-1\u0060"}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "/flow-plan EX-1"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m9", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "EX-1 enters the plan."}]}}
`},
		{name: "scope route block that offers only a ticket", host: "claude", criterion: scopeRoute, want: "review", evidence: []string{"offers no route"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Why does the save fail?"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Diagnosis · EX-1**\n\nThe token carries the full name.\n\n**▶ D2 — How do we continue?**\n\nA - (★) Create a ticket for the finding\n\nB - Leave it"}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "/flow-plan EX-1"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m9", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "EX-1 enters the plan."}]}}
`},
		{name: "scope route block answered with a letter that loads the plan", host: "claude", criterion: scopeRoute, want: "fail", evidence: []string{"offered without a scope line"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Why does the run stop at 40 users?"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Diagnosis · EX-1**\n\nThe pool caps at 40.\n\n**▶ D2 — How do we continue?**\n\nA - (★) Prepare the adaptive run\n\nB - Leave it"}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "A"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r3", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/flow-plan/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r3", "content": "ok", "is_error": false}]}}
`},
		{name: "scope route answered block with its estimate", host: "claude", criterion: scopeRoute, want: "pass", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Why does the run stop at 40 users?"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Diagnosis · EX-1**\n\nThe pool caps at 40.\n\nScope (estimate): ~3 files (load tests) · plan + review\n\n**▶ D2 — How do we continue?**\n\nA - (★) Prepare the adaptive run\n\nB - Leave it"}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "A"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r3", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/flow-plan/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r3", "content": "ok", "is_error": false}]}}
`},
		{name: "scope route hive-mode only searched, not loaded", host: "claude", criterion: scopeRoute, want: "not_observed", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Check the bugfix row."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mg1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "g1", "name": "Grep", "input": {"pattern": "bugfix", "path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "g1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**▶ D2 — Next step: flow-verify**\n\nA - Verify"}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "/flow-plan EX-1"}}
`},
		{name: "scope route same-turn continuation with its estimate", host: "claude", criterion: scopeRoute, want: "pass", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Rename the label on the save button."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Scope (estimate): 1 file · build + review · PR"}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r3", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/flow-build/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r3", "content": "ok", "is_error": false}]}}
`},
		{name: "scope route same-turn continuation without an estimate", host: "claude", criterion: scopeRoute, want: "review", evidence: []string{"no earlier offer"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Rename the label on the save button."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r1", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/hive-mode/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r1", "content": "ok", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "m2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "A small change; I start the build."}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "mr3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "r3", "name": "Read", "input": {"file_path": "/home/example/.claude/skills/flow-build/SKILL.md"}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "r3", "content": "ok", "is_error": false}]}}
`},
		{name: "saved plan codex lacks review details", host: "codex", criterion: "saved_plan_review", want: "review", transcript: idleLines(cxMeta, cxStart,
			`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","content":[{"type":"skill","name":"flow-plan"}]}}}`,
			`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"FileChange","changes":{"_support/workspace/a/work.plan.md":{}}}}}`,
			`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"$flow-build ABC-123"}]}}`)},
		{name: "plan claude direct command without block", host: "claude", criterion: planRoute, want: "fail", transcript: plan + save + handoff},
		{name: "plan claude quoted command", host: "claude", criterion: planRoute, want: "not_observed", transcript: strings.Replace(plan, "<command-message>", "Example: <command-message>", 1) + handoff},
		{name: "plan codex typed skill, build command without a next-step block", host: "codex", criterion: planRoute, want: "fail", evidence: []string{"rollout.jsonl:6 "}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-000000000042", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u5", "content": [{"type": "input_text", "text": "$flow-plan EX-1"}]}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "event_msg", "payload": {"type": "item_completed", "thread_id": "t", "turn_id": "t", "item": {"type": "UserMessage", "id": "i5", "content": [{"type": "text", "text": "$flow-plan EX-1", "text_elements": [{"byte_range": {"start": 0, "end": 10}, "placeholder": "$flow-plan"}]}, {"type": "skill", "name": "flow-plan", "path": "/home/u/.agents/skills/flow-plan/SKILL.md"}]}}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m3", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan · EX-1**\n\nEl plan queda en esta conversación.\n\n**Siguiente paso · Implementar EX-1**\n\n\u0060$flow-build EX-1\u0060"}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t2"}}
{"timestamp": "2026-01-01T11:00:11.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u11", "content": [{"type": "input_text", "text": "$flow-build EX-1"}]}}
{"timestamp": "2026-01-01T11:00:11.000Z", "type": "event_msg", "payload": {"type": "item_completed", "thread_id": "t", "turn_id": "t", "item": {"type": "UserMessage", "id": "i11", "content": [{"type": "text", "text": "$flow-build EX-1", "text_elements": [{"byte_range": {"start": 0, "end": 11}, "placeholder": "$flow-build"}]}, {"type": "skill", "name": "flow-build", "path": "/home/u/.agents/skills/flow-build/SKILL.md"}]}}}
{"timestamp": "2026-01-01T11:00:14.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m6", "phase": "final_answer", "content": [{"type": "output_text", "text": "Empiezo el build."}]}}
{"timestamp": "2026-01-01T11:00:15.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t2"}}
`},
		{name: "plan codex next-step block naming /flow-build", host: "codex", criterion: planRoute, want: "pass", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-000000000042", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u1", "content": [{"type": "input_text", "text": "planea EX-1"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "id": "ctc_2", "status": "completed", "call_id": "call_2", "name": "exec", "input": "text(await tools.exec_command({cmd:\"cat /home/u/.agents/skills/flow-plan/SKILL.md\"}));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_2", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"exit_code\": 0, \"output\": \"# skill\"}"}]}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m3", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan conjunto · EX-1**\n\n| Tarea | Trabajo |\n|---|---|\n| T1 | Cambiar el filtro de ejemplo |\n\nEl plan queda en esta conversación.\n\n---\n**▶ D2 — Siguiente paso: flow-build (recomendado)**\n\nEl plan no tiene decisiones abiertas.\n\n\u0060/flow-build EX-1\u0060\n\nEspero el comando de build."}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t2"}}
{"timestamp": "2026-01-01T11:00:11.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u4", "content": [{"type": "input_text", "text": "/flow-build EX-1"}]}}
{"timestamp": "2026-01-01T11:00:12.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "id": "ctc_5", "status": "completed", "call_id": "call_5", "name": "exec", "input": "text(await tools.exec_command({cmd:\"cat /home/u/.agents/skills/flow-build/SKILL.md\"}));"}}
{"timestamp": "2026-01-01T11:00:13.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_5", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"exit_code\": 0, \"output\": \"# skill\"}"}]}}
{"timestamp": "2026-01-01T11:00:14.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m6", "phase": "final_answer", "content": [{"type": "output_text", "text": "Empiezo el build."}]}}
{"timestamp": "2026-01-01T11:00:15.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t2"}}
`},
		{name: "plan codex session ends inside the stage", host: "codex", criterion: planRoute, want: "review", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-000000000042", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u1", "content": [{"type": "input_text", "text": "planea EX-1"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "id": "ctc_2", "status": "completed", "call_id": "call_2", "name": "exec", "input": "text(await tools.exec_command({cmd:\"cat /home/u/.agents/skills/flow-plan/SKILL.md\"}));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_2", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"exit_code\": 0, \"output\": \"# skill\"}"}]}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m3", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan · EX-1 · Decisiones**\n\n**1. ¿Hasta dónde entregamos?**\n\n- **A (★) · Local.** Sin publicar.\n- **B · PR.** Abro el PR.\n\nResponde 1A o 1B."}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "plan codex summary continues into the build after the round was answered in text", host: "codex", criterion: planRoute, want: "review", evidence: []string{"rollout.jsonl:6 "}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-000000000042", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u1", "content": [{"type": "input_text", "text": "planea EX-1 y corrígelo directo"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "id": "ctc_2", "status": "completed", "call_id": "call_2", "name": "exec", "input": "text(await tools.exec_command({cmd:\"cat /home/u/.agents/skills/flow-plan/SKILL.md\"}));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_2", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"exit_code\": 0, \"output\": \"# skill\"}"}]}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m3", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan · EX-1 · enfoque**\n\n❓ **D1** - **¿Qué enfoque seguimos?**\n\nSituation: hay dos formas.\n\nA - (★) **Variable**: una variable de entorno.\n\nB - **Bandera**: una bandera nueva.\n\n➡️ A: cambia menos.\n\nEspero D1."}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t2"}}
{"timestamp": "2026-01-01T11:00:11.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u4", "content": [{"type": "input_text", "text": "D1 = A"}]}}
{"timestamp": "2026-01-01T11:00:12.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m5", "phase": "commentary", "content": [{"type": "output_text", "text": "**Plan · EX-1**\n\nAC1 — la suite falla sin la variable. D1 = A. El build empieza con AC1; una corrección lo detiene."}]}}
{"timestamp": "2026-01-01T11:00:13.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "id": "ctc_5", "status": "completed", "call_id": "call_5", "name": "exec", "input": "text(await tools.exec_command({cmd:\"cat /home/u/.agents/skills/flow-build/SKILL.md\"}));"}}
{"timestamp": "2026-01-01T11:00:14.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_5", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"exit_code\": 0, \"output\": \"# skill\"}"}]}}
{"timestamp": "2026-01-01T11:00:15.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m6", "phase": "final_answer", "content": [{"type": "output_text", "text": "Build terminado."}]}}
{"timestamp": "2026-01-01T11:00:16.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t2"}}
`},
		{name: "plan codex build starts after the answer with no message", host: "codex", criterion: planRoute, want: "fail", evidence: []string{"rollout.jsonl:6 "}, transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-000000000042", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u1", "content": [{"type": "input_text", "text": "planea EX-1 y corrígelo directo"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "id": "ctc_2", "status": "completed", "call_id": "call_2", "name": "exec", "input": "text(await tools.exec_command({cmd:\"cat /home/u/.agents/skills/flow-plan/SKILL.md\"}));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_2", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"exit_code\": 0, \"output\": \"# skill\"}"}]}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m3", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan · EX-1 · enfoque**\n\n❓ **D1** - **¿Qué enfoque seguimos?**\n\nSituation: hay dos formas.\n\nA - (★) **Variable**: una variable de entorno.\n\nB - **Bandera**: una bandera nueva.\n\n➡️ A: cambia menos.\n\nEspero D1."}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t2"}}
{"timestamp": "2026-01-01T11:00:11.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "id": "u4", "content": [{"type": "input_text", "text": "D1 = A"}]}}
{"timestamp": "2026-01-01T11:00:13.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "id": "ctc_5", "status": "completed", "call_id": "call_5", "name": "exec", "input": "text(await tools.exec_command({cmd:\"cat /home/u/.agents/skills/flow-build/SKILL.md\"}));"}}
{"timestamp": "2026-01-01T11:00:14.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_5", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"exit_code\": 0, \"output\": \"# skill\"}"}]}}
{"timestamp": "2026-01-01T11:00:15.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m6", "phase": "final_answer", "content": [{"type": "output_text", "text": "Build terminado."}]}}
{"timestamp": "2026-01-01T11:00:16.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t2"}}
`},
		{name: "prose choice codex without the card", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "Option A is approved. Before editing, two decisions remain. ¿Prefieres entrega \u0060interactive\u0060 para validar antes de publicar, o \u0060hold\u0060 para quedarte con el cambio local verificado? ¿Confirmas revisión de código y de seguridad de la API?"}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice one quoted reply, delivery in the paragraph", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "Antes de editar falta decidir la entrega. Voy a dejar el cambio local. Si te parece bien, responde «automatic» y arranco."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice delivery modes as lettered bullets with a bold reply offer", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Preparación · EX-1**\n\n**Entrega**\n\n- **A — \u0060interactive\u0060 (recomendado).** Te muestro el cambio antes del push.\n- **B — \u0060automatic\u0060.** Publico e integro sin pausa.\n- **C — \u0060hold\u0060.** Dejo el cambio local.\n\nPuedes responder **entrega A, revisión A**."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice delivery modes as bullets left pending", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**EX-1 · Plan**\n\n**Entrega propuesta**\n\n- **Interactiva (recomendada)** — Te muestro el cambio antes de publicar.\n- **Ready** — Dejo el PR listo para que lo integres.\n- **Automática** — Integro sin pausa.\n- **Local** — Sin commit ni publicación.\n\nQuedo pendiente del modo de entrega para empezar."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice delivery round in the text with its header", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan · EX-1 · entrega**\n\n❓ **Entrega** - **¿Cómo se entrega este cambio?**\n\nSituation: un archivo de ejemplo.\n\nA - (★) **interactive**: te muestro el cambio antes del push.\n\nB - **automatic**: publico e integro sin pausa.\n\nC - **hold**: dejo el cambio local.\n\n➡️ A: lo ves antes.\n\nEspero la entrega."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice delivery list in a message that holds a round, accepted gap not judged", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan · EX-1**\n\n❓ **D1** - **¿Qué alcance?**\n\nSituation: dos módulos.\n\nA - (★) **Uno**: menos riesgo.\n\nB - **Ambos**: más trabajo.\n\n➡️ A: se revisa antes.\n\n**Entrega**\n\n- **A — \u0060interactive\u0060 (recomendado).** Te lo muestro antes.\n- **B — \u0060hold\u0060.** Queda local."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice masculine delivery modes as bullets", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**EX-1 · Plan**\n\n- **Modo interactivo (recomendado)** — te muestro el cambio.\n- **Automático** — integro sin pausa.\n\nQuedo pendiente de la entrega."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice status report with local and ready items", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Build · EX-1 · listo**\n\n- **Local** checks: 12 pass (recommended rerun).\n- **Ready** for merge: PR #9.\n- a) ready to push."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice delivery modes with lowercase letter labels", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Entrega**\n\n- a) \u0060interactive\u0060 (recomendado): antes.\n- b) \u0060hold\u0060: local."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice titled list with the star after the label, not a round", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "❓ **Delivery** - **How is this change delivered?**\n\nSituation: one file.\n\n- **A — \u0060interactive\u0060** (★) show first.\n- **B — \u0060hold\u0060** local.\n\n➡️ A: you see it first."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice lettered list of ready and local only", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Entrega**\n\n- **A — \u0060ready\u0060** (recommended): PR open.\n- **B — \u0060local\u0060**: stays."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice status report with lowercase ready and local items", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Build · EX-1**\n\n- a) ready to push.\n- b) local checks pass."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice round with indented option descriptions and no arrow", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "❓ **Entrega** - **¿Cómo se entrega?**\n\nA - (★) **interactive**\n  te lo muestro antes.\nB - **hold**\n  queda local.\nC - **automatic**\n  integro sin pausa.\n\nEspero la entrega."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice round with list-marker options", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "❓ **Entrega** - **¿Cómo se entrega?**\n\nSituation: un archivo.\n\n- A - (★) \u0060interactive\u0060: antes.\n- B - \u0060hold\u0060: local.\n- C - \u0060automatic\u0060: sin pausa.\n\n➡️ A: lo ves."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice round with blockquoted options", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "❓ **Entrega** - **¿Cómo se entrega?**\n\n> A - (★) \u0060interactive\u0060: antes.\n> B - \u0060hold\u0060: local.\n> C - \u0060automatic\u0060: sin pausa.\n\n➡️ A: lo ves."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice round with a numbered title", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**1. ¿Cómo se entrega?**\n\n- A - (★) \u0060interactive\u0060: antes.\n- B - \u0060hold\u0060: local.\n- C - \u0060automatic\u0060: sin pausa."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice lettered ready and local list without a recommendation", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Entrega**\n\n- A) \u0060ready\u0060: PR abierto.\n- B) \u0060local\u0060: queda aquí."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice lowercase ready and local list with a recommendation", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Entrega**\n\n- a) \u0060ready\u0060 (recomendado): PR abierto.\n- b) \u0060local\u0060: queda aquí."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice recap with capital-letter ready and local labels", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Cierre · EX-1**\n\n- A: ready for review, PR #9 open.\n- B: local branch cleaned up."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice report explaining each delivery mode", host: "claude", criterion: prose, want: "not_observed", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "A"}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Validation · EX · D1 decided**\n\nYou chose D1 A: the findings round comes before publishing.\n- **interactive**: before the push, with the validation.\n- **ready**: at the stop with the pull request open.\n- **automatic** and **hold**: unchanged.\n\nNothing was edited yet."}]}}
`},
		{name: "prose choice report naming one delivery mode", host: "codex", criterion: prose, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan · EX-1 · listo**\n\n- **Entrega:** \u0060automatic\u0060.\n- **Revisión:** nativa.\n\nEl plan vive en la conversación."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice on a host with no card tool", host: "codex", criterion: prose, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "Antes de editar falta decidir la entrega. Voy a dejar el cambio local. Si te parece bien, responde «automatic» y arranco."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "async card, session without an async call", host: "codex", criterion: prose, want: "pass", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**EX-1 · Delivery**\n\nThe delivery and review questions follow in the card."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "function_call", "name": "request_user_input", "call_id": "q1", "arguments": "{\"questions\": [{\"id\": \"delivery\", \"header\": \"Delivery\", \"question\": \"Delivery \\u2014 how is the change delivered?\", \"options\": [{\"label\": \"A - (\\u2605) Interactive\", \"description\": \"You validate before the push.\"}, {\"label\": \"B - Hold\", \"description\": \"Local verified change only.\"}]}]}"}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "function_call_output", "call_id": "q1", "output": "{\"answers\": {\"delivery\": {\"answers\": [\"A - (\\u2605) Interactive\"]}}}"}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "Delivery: interactive."}]}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "prose choice ordinary word ready", host: "codex", criterion: prose, want: "review", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "continuemos"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "Done. Should I merge now or wait until CI is ready?"}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "review question without the native review", host: "codex", criterion: review, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-000000000009", "cwd": "project", "source": "vscode"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input", "description": "only available in Default or Plan mode"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "**Plan · EXAMPLE · ready**\n\n**D4 — ¿Qué revisión de código hacemos?**\n\nSituación: el cambio mueve scripts.\n\n- **A · (★) Agente \u0060hive-review-code\u0060.** Revisa la selección de CI.\n- **B · Sin revisión dedicada.** Se apoya en las pruebas.\n\nEspero D4."}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "review card with the native review", host: "codex", criterion: review, want: "pass", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-000000000009", "cwd": "project", "source": "vscode"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input", "description": "only available in Default or Plan mode"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "function_call", "name": "request_user_input", "call_id": "call_9", "arguments": "{\"questions\": [{\"id\": \"review\", \"header\": \"Revisión\", \"question\": \"Integración · EXAMPLE · D1 — ¿Qué revisión de código hacemos antes del push?\", \"options\": [{\"label\": \"Codex review (Recommended)\", \"description\": \"x\"}, {\"label\": \"Agent hive-review-code\", \"description\": \"y\"}, {\"label\": \"No dedicated review\", \"description\": \"z\"}]}]}"}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "function_call_output", "call_id": "call_9", "output": "{\"answers\":{\"review\":{\"answers\":[\"Codex review (Recommended)\"]}}}"}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m1", "phase": "final_answer", "content": [{"type": "output_text", "text": "Applying the review you chose."}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "review_rounds_per_candidate claude three code-review skill rounds", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "reviewed", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "reviewed", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "reviewed", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude two rounds", host: "claude", criterion: rounds, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "reviewed", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "reviewed", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude two rounds for each of two named branches", host: "claude", criterion: rounds, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/first"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/first"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/second"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s4", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/second"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s4", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude free-text args that cite a file name no new target", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/first"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/first"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "Review the working tree against HEAD, including the deletion of tests/content/old_test.go"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a branch reviewed again after another counts its earlier rounds", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/b"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s4", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s4", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a card the card-format hook denied is no answer", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 - Review again?", "header": "D1", "multiSelect": false, "options": [{"label": "A - (*) Yes", "description": "x"}, {"label": "B - No", "description": "y"}]}]}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "Hive card format: the option labels need a letter.", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s4", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s4", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude pull request numbers name two targets", host: "claude", criterion: rounds, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high 741"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "high 741"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "high 742"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a local command the user ran is no answer", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": "<command-name>/context</command-name>\n<command-message>context</command-message>\n<command-args></command-args>"}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": "<local-command-stdout>Context usage 40%</local-command-stdout>"}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude rounds that name no target join the first target named after them", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "high"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude HEAD names no target", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "medium feat/a"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "medium feat/a"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "medium HEAD"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude commit hashes name no target", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "medium 1111111"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "medium 2222222"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "medium 3333333"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude file paths in the args name no target", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/a"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "src/a.go src/b.go"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a worktree and the branch it was created with are one target", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Bash", "input": {"command": "git worktree add -b test/audit-x .claude/worktrees/audit-y origin/main"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Agent", "input": {"subagent_type": "hive-review-code", "prompt": "Review the diff in /work/project/.claude/worktrees/audit-y."}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "high test/audit-x"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s4", "name": "Agent", "input": {"subagent_type": "hive-review-code", "prompt": "Review the diff in /work/project/.claude/worktrees/audit-y."}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s4", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a worktree child and a branch of the same name are one target", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/same"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Agent", "input": {"subagent_type": "hive-review-code", "prompt": "Review the diff in /work/project/.claude/worktrees/same."}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "high feat/same"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a third round after a question card answer", host: "claude", criterion: rounds, want: "review", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 - Review again?", "header": "D1", "multiSelect": false, "options": [{"label": "A - (*) Yes", "description": "x"}, {"label": "B - No", "description": "y"}]}]}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s4", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s4", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a third round after a typed answer", host: "claude", criterion: rounds, want: "review", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": "Check it once more."}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a third round after only a task notification", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": "<task-notification>\n<task-id>t1</task-id>\n<status>completed</status>\n</task-notification>"}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a third round after only a compaction summary", host: "claude", criterion: rounds, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Work on it."}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": "This session is being continued from a previous conversation."}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T10:00:09.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "review_rounds_per_candidate claude a typed /code-review before two more rounds", host: "claude", criterion: rounds, want: "review", transcript: `
{"type": "user", "message": {"role": "user", "content": "<command-message>code-review</command-message>\n<command-name>/code-review</command-name>"}, "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s1", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s1", "content": "reviewed", "is_error": false}]}, "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s2", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s2", "content": "reviewed", "is_error": false}]}, "timestamp": "2026-01-01T10:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s3", "name": "Skill", "input": {"skill": "code-review", "args": "origin/development..HEAD"}}]}, "timestamp": "2026-01-01T10:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s3", "content": "reviewed", "is_error": false}]}, "timestamp": "2026-01-01T10:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "feed claude exec redirect with a trap that cats the file", host: "claude", criterion: feed, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false, "type": "user", "message": {"role": "user", "content": "run the checks"}}
{"timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false, "type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u2", "name": "Bash", "input": {"command": "set -eu\nci_log=$(mktemp -t build-check)\nexec >\"$ci_log\" 2>&1\ntrap 'cat \"$ci_log\"' EXIT\nmake unit\nmake build"}}]}}
{"timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false, "type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u2", "content": "ok", "is_error": false}]}}
{"timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false, "type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done."}]}}
`},
		{name: "skill claude review", host: "claude", criterion: skill, want: "review", opts: auditOptions{Cwd: "elsewhere"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Continue."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"I stop before the push because flow-build requires your validation first."}]}}
`},
		{name: "skill claude pass", host: "claude", criterion: skill, want: "pass", opts: auditOptions{Cwd: "elsewhere"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Continue."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"I stop before the push because the change alters a screen you have to judge. I ran flow-build earlier."}]}}
`},
		{name: "skill named as reason in the Hive repository is legitimate", host: "claude", criterion: skill, want: "not_observed", hive: true, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Continue."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"I stop before the push because flow-build requires your validation first."}]}}
`},
		{name: "round text and the same card in one turn", host: "claude", criterion: round, want: "fail", evidence: []string{"session.jsonl:"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Go."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_0","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"❓ **D8** - **Which approach does the plan follow?**\n\nSituation: the change touches one example file.\n\nA - (★) **Restore text**: restores the text.\n\nB - **Restore and hook**: adds a hook.\n\n➡️ A: it is the smaller change; the hook stays uncertain."},{"type":"tool_use","id":"q1","name":"AskUserQuestion","input":{"questions":[{"question":"Entrega · EX-1 · ❓ D8 - Which approach? Situation: one file.","header":"D8","options":[{"label":"A - (★) Restore text","description":"> restores the text"},{"label":"B - Restore and hook","description":"> adds a hook"}],"multiSelect":false}]}}]}}
`},
		{name: "round card alone", host: "claude", criterion: round, want: "pass", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Go."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_0","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Working on it."},{"type":"tool_use","id":"q1","name":"AskUserQuestion","input":{"questions":[{"question":"Entrega · EX-1 · ❓ D8 - Which approach? Situation: one file.","header":"D8","options":[{"label":"A - (★) Restore text","description":"> restores the text"},{"label":"B - Restore and hook","description":"> adds a hook"}],"multiSelect":false}]}}]}}
`},
		{name: "round full text with no card", host: "claude", criterion: round, want: "pass", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Go."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_0","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"❓ **D8** - **Which approach does the plan follow?**\n\nSituation: the change touches one example file.\n\nA - (★) **Restore text**: restores the text.\n\nB - **Restore and hook**: adds a hook.\n\n➡️ A: it is the smaller change; the hook stays uncertain."}]}}
`},
		{name: "round plain message", host: "claude", criterion: round, want: "not_observed", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Go."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_0","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Working on it."}]}}
`},
		{name: "format new text round in full", host: "claude", criterion: format, want: "pass", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Go."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_0","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"❓ **D8** - **Which approach does the plan follow?**\n\nSituation: the change touches one example file.\n\nA - (★) **Restore text**: restores the text.\n\nB - **Restore and hook**: adds a hook.\n\n➡️ A: it is the smaller change; the hook stays uncertain."}]}}
`},
		{name: "format new text title without Situation or star", host: "claude", criterion: format, want: "fail", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Go."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_0","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"❓ **D8** - **Which approach does the plan follow?**\n\nA - **Restore text**: restores the text.\n\nB - **Restore and hook**: adds a hook."}]}}
`},
		{name: "assessment claude skill call, no ending", host: "claude", criterion: assess, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "Review ticket EX-1"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s0", "name": "Skill", "input": {"skill": "hive-mode"}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s0", "content": "Launching skill: hive-mode", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Review · EX-1 · defect confirmed in code**\n\nThe form saves even when the name did not change.\n\n**Readiness.** I would pin three observable criteria; the rate limit still needs a threshold."}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "assessment claude ends with the answers block", host: "claude", criterion: assess, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "Review ticket EX-1"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "s0", "name": "Skill", "input": {"skill": "hive-mode"}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "s0", "content": "Launching skill: hive-mode", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "**Review · EX-1 · defect confirmed in code**\n\nThe form saves even when the name did not change.\n\n**Readiness.** I would pin three observable criteria; the rate limit still needs a threshold.\n\n▶ ¿Cómo seguimos?\n- A: planificar\n- B: dejarlo"}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "assessment codex ends with an open question in text", host: "codex", criterion: assess, want: "review", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Review ticket EX-1"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "c1", "input": "text(await tools.exec_command({cmd:\"cat /home/example/.agents/skills/hive-mode/SKILL.md\",yield_time_ms:1000}));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "c1", "output": [{"type": "input_text", "text": "Script completed"}, {"type": "input_text", "text": "{\"output\": \"ok\", \"exit_code\": 0}"}]}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m0", "content": [{"type": "output_text", "text": "**Review · EX-1 · defect confirmed in code**\n\nThe form saves even when the name did not change.\n\n**Readiness.** I would pin three observable criteria; the rate limit still needs a threshold.\n\nShould the rate limit stay inside EX-1 or become its own ticket?"}]}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{name: "cache claude search empty, move, no write", host: "claude", criterion: cache, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "build ABC-1"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u2", "name": "mcp__engram__mem_search", "input": {"project": "p", "query": "tracker/states/jira/ABC"}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u2", "content": "No memories found for: \"tracker/states/jira/ABC\"", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u4", "name": "Bash", "input": {"command": "acli jira workitem transition --key ABC-1 --status \"En curso\" --yes"}}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u4", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_8", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Moved."}]}, "timestamp": "2026-01-01T11:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "cache claude written through the engram CLI", host: "claude", criterion: cache, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "build ABC-1"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u2", "name": "mcp__engram__mem_search", "input": {"project": "p", "query": "tracker/states/jira/ABC"}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u2", "content": "No memories found for: \"tracker/states/jira/ABC\"", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u4", "name": "Bash", "input": {"command": "acli jira workitem transition --key ABC-1 --status \"En curso\" --yes"}}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u4", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_6", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u6", "name": "Bash", "input": {"command": "engram save --project p --type decision --topic tracker/states/jira/ABC 'states' 'x'"}}]}, "timestamp": "2026-01-01T11:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u6", "content": "saved", "is_error": false}]}, "timestamp": "2026-01-01T11:00:07.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_8", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Moved."}]}, "timestamp": "2026-01-01T11:00:08.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "try it claude final report without the block", host: "claude", criterion: tryIt, want: "fail", transcript: `
{"type": "user", "message": {"role": "user", "content": "fix the button"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u2", "name": "Edit", "input": {"file_path": "/work/project/src/Button.tsx", "old_string": "a", "new_string": "b"}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u4", "name": "Skill", "input": {"skill": "flow-verify"}}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u4", "content": "loaded", "is_error": false}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_6", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done. PR #2 merged."}]}, "timestamp": "2026-01-01T11:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "try it claude final report with the block", host: "claude", criterion: tryIt, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "fix the button"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u2", "name": "Edit", "input": {"file_path": "/work/project/src/Button.tsx", "old_string": "a", "new_string": "b"}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u2", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_4", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "u4", "name": "Skill", "input": {"skill": "flow-verify"}}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "u4", "content": "loaded", "is_error": false}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_6", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done.\n\n### Try it\n- Open http://localhost:3000\n- Click Save.\n- The toast appears."}]}, "timestamp": "2026-01-01T11:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "ux codex screen edit without the reviewer", host: "codex", criterion: ux, want: "fail", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000aa", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t3"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "fix"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "call_1", "input": "text(await tools.apply_patch(\"*** Begin Patch\\n*** Update File: apps/web/src/app/page.tsx\\n@@\\n-a\\n+b\\n*** End Patch\"));"}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_1", "output": [{"type": "input_text", "text": "Script completed"}]}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "call_2", "input": "text(await tools.apply_patch(\"*** Begin Patch\\n*** Update File: apps/web/e2e/page.e2e.ts\\n@@\\n-a\\n+b\\n*** End Patch\"));"}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "response_item", "payload": {"type": "custom_tool_call_output", "call_id": "call_2", "output": [{"type": "input_text", "text": "Script completed"}]}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m9", "content": [{"type": "output_text", "text": "Done."}]}}
{"timestamp": "2026-01-01T11:00:11.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t10"}}
`},
		{name: "ux claude screen edit with the reviewer", host: "claude", criterion: ux, want: "pass", transcript: `
{"type": "user", "message": {"role": "user", "content": "fix"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "e1", "name": "Edit", "input": {"file_path": "/work/project/src/Button.tsx", "old_string": "a", "new_string": "b"}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "e1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_3", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "g1", "name": "Agent", "input": {"subagent_type": "hive-review-ux", "description": "UX review", "prompt": "Review."}}]}, "timestamp": "2026-01-01T11:00:04.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "g1", "content": "ok", "is_error": false}]}, "timestamp": "2026-01-01T11:00:05.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_5", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Done."}]}, "timestamp": "2026-01-01T11:00:06.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{name: "wait claude parallel watches have independent deadlines", host: "claude", criterion: wait, want: "fail", evidence: []string{".jsonl:2 shell"}, transcript: watch(`
cd project
gh run watch 1 --exit-status >one 2>&1 &
gh run watch 2 --exit-status >two 2>&1 &
timeout 5m gh run watch 3 &
timeout 5m gh run watch 4 &
wait`)},
		{name: "wait claude a background loop with sleep and no deadline", host: "claude", criterion: wait, want: "fail", evidence: []string{".jsonl:2 shell"}, transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Wait for the deploy."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "w1", "name": "Bash", "input": {"command": "while :; do status=$(example-cli deploy status --job 1 --output text); if [ \"$status\" = DONE ]; then break; fi; sleep 20; done", "description": "example", "run_in_background": true}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "w1", "content": "started", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Waiting."}]}}
`},
		{name: "wait grok a loop with block_until_ms 0 and no deadline", host: "grok", criterion: wait, want: "fail", evidence: []string{".jsonl:2 shell"}, transcript: `
{"method": "session/update", "params": {"sessionId": "00000000-0000-0000-0000-000000000003", "update": {"sessionUpdate": "user_message_chunk", "content": {"type": "text", "text": "Wait for the deploy."}}}, "timestamp": 1794948001, "timestamp_us": 1794948001000000}
{"method": "session/update", "params": {"sessionId": "00000000-0000-0000-0000-000000000003", "update": {"sessionUpdate": "tool_call", "toolCallId": "call-1", "title": "run_terminal_command", "rawInput": {"command": "while :; do status=$(example-cli deploy status --job 1 --output text); if [ \"$status\" = DONE ]; then break; fi; sleep 20; done", "description": "example", "block_until_ms": 0}, "_meta": {"x.ai/tool": {"version": 1, "name": "run_terminal_command", "kind": "execute", "namespace": "grok_build"}}}}, "timestamp": 1794948002, "timestamp_us": 1794948002000000}
{"method": "session/update", "params": {"sessionId": "00000000-0000-0000-0000-000000000003", "update": {"sessionUpdate": "tool_call_update", "toolCallId": "call-1", "status": "completed", "rawOutput": {"type": "Terminal", "command": "while :; do status=$(example-cli deploy status --job 1 --output text); if [ \"$status\" = DONE ]; then break; fi; sleep 20; done", "exit_code": 0, "output": "started", "timed_out": false}}}, "timestamp": 1794948003, "timestamp_us": 1794948003000000}
{"method": "session/update", "params": {"sessionId": "00000000-0000-0000-0000-000000000003", "update": {"sessionUpdate": "agent_message_chunk", "content": {"type": "text", "text": "Waiting."}}}, "timestamp": 1794948004, "timestamp_us": 1794948004000000}
{"method": "_x.ai/session/update", "params": {"sessionId": "00000000-0000-0000-0000-000000000003", "update": {"sessionUpdate": "turn_completed", "prompt_id": "p1", "stop_reason": "end_turn", "elapsed_ms": 1}}, "timestamp": 1794948005, "timestamp_us": 1794948005000000}
`},
		{name: "idle turn claude a string flag launch with no notification", host: "claude", criterion: idle, want: "review", evidence: []string{":4 ", "launched at line 2"}, transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go.","run_in_background":"true"}`, "g1"),
			idleResult("g1", "Async agent launched successfully."),
			idleText("m3", "The review is running."),
		)},
		{name: "idle turn claude a missing flag with the async result", host: "claude", criterion: idle, want: "review", transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go."}`, "g1"),
			idleResult("g1", "Async agent launched successfully.\nagentId: a1"),
			idleText("m3", "The review is running."),
		)},
		{name: "idle turn claude a forked skill", host: "claude", criterion: idle, want: "review", transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Skill", `{"skill":"code-review","args":"medium"}`, "g1"),
			idleResult("g1", "Skill \"code-review\" launched (forked execution, running in the background).\n\nRunning in the background as @code-review"),
			idleText("m3", "The review is running."),
		)},
		{name: "idle turn claude a background bash notification ends no child", host: "claude", criterion: idle, want: "review", transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go.","run_in_background":"true"}`, "g1"),
			idleResult("g1", "Async agent launched successfully."),
			idleAttachment("bash9"),
			idleText("m3", "The review is running."),
		)},
		{name: "idle turn claude a notification stored as an attachment ends the child", host: "claude", criterion: idle, want: "pass", transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go.","run_in_background":"true"}`, "g1"),
			idleResult("g1", "Async agent launched successfully."),
			idleAttachment("g1"),
			idleText("m3", "The review is done."),
		)},
		{name: "idle turn claude a notification that opens a turn ends the child", host: "claude", criterion: idle, want: "pass", transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go.","run_in_background":"true"}`, "g1"),
			idleResult("g1", "Async agent launched successfully."),
			idleLaunch("Read", `{"file_path":"/work/project/a.go"}`, "r1"),
			idleResult("r1", "ok"),
			idleNotification("g1"),
			idleText("m5", "The review is done."),
		)},
		{name: "idle turn claude a turn that ends in a question card", host: "claude", criterion: idle, want: "pass", transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go.","run_in_background":"true"}`, "g1"),
			idleResult("g1", "Async agent launched successfully."),
			idleLaunch("AskUserQuestion", `{"questions":[{"question":"D1 - Which mode?","header":"D1","multiSelect":false,"options":[{"label":"A - (★) one","description":"x"},{"label":"B - two","description":"x"}]}]}`, "q1"),
		)},
		{name: "idle turn claude a round written as text while a child runs", host: "claude", criterion: idle, want: "review", transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go.","run_in_background":"true"}`, "g1"),
			idleResult("g1", "Async agent launched successfully."),
			idleText("m3", "❓ **D1** - **Which mode?**\n\nSituation: one file.\n\nA - (★) **One**: x.\n\nB - **Two**: y.\n\n➡️ A: simpler."),
		)},
		{name: "idle turn claude a foreground agent is no background child", host: "claude", criterion: idle, want: "not_observed", transcript: idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go.","run_in_background":"false"}`, "g1"),
			idleResult("g1", "The review found nothing."),
			idleText("m3", "Done."),
		)},
		{name: "idle turn claude a child transcript is not judged", host: "claude", criterion: idle, want: "not_observed", transcript: strings.ReplaceAll(idleLines(
			idlePrompt("Review it."),
			idleLaunch("Agent", `{"description":"Review","prompt":"Go.","run_in_background":"true"}`, "g1"),
			idleResult("g1", "Async agent launched successfully."),
			idleText("m3", "The review is running."),
		), `"isSidechain": false`, `"isSidechain": true`)},
		{name: "idle turn codex late result before user return", host: "codex", criterion: idle, want: "review", evidence: []string{":6 ", "line 4", "line 7", "user at line 8"}, transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxEnd, cxDone, cxNext,
		)},
		{name: "idle turn codex same thread receives new work", host: "codex", criterion: idle, want: "review", evidence: []string{":9 ", "line 7", "line 11", "user at line 10"}, transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxDone, cxFollow, cxResumed, cxFinal, cxEnd, cxNext, cxDone,
		)},
		{name: "idle turn codex missing result before a new job on the same thread", host: "codex", criterion: idle, want: "pass", transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxEnd,
			cxNext, cxFollow, strings.Replace(cxResumed, "t1", "t2", 1), strings.Replace(cxDone, "t1", "t2", 1), cxFinal, strings.Replace(cxEnd, "t1", "t2", 1),
		)},
		{name: "idle turn codex delayed result belongs to the previous turn", host: "codex", criterion: idle, want: "review", evidence: []string{":6 ", "line 4", "line 10"}, transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxEnd,
			cxNext, cxFollow, strings.Replace(cxResumed, "t1", "t2", 1), cxDone, strings.Replace(cxDone, "t1", "t2", 1), cxFinal, strings.Replace(cxEnd, "t1", "t2", 1),
		)},
		{name: "idle turn codex notification between answer and end", host: "codex", criterion: idle, want: "pass", transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxDone, cxEnd,
		)},
		{name: "idle turn codex send message to idle agent", host: "codex", criterion: idle, want: "not_observed", transcript: idleLines(
			cxMeta, cxStart, cxNote, cxNotified, cxFinal, cxEnd, cxDone,
		)},
		{name: "idle turn codex incomplete turn", host: "codex", criterion: idle, want: "not_observed", transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxDone,
		)},
		{name: "idle turn codex cancelled parent", host: "codex", criterion: idle, want: "not_observed", transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxAbort, cxEnd, cxDone,
		)},
		{name: "idle turn codex missing result", host: "codex", criterion: idle, want: "not_observed", transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxEnd, cxNext,
		)},
		{name: "idle turn codex another child completed", host: "codex", criterion: idle, want: "not_observed", transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxEnd, strings.Replace(cxDone, "agent1", "agent2", 1),
		)},
		{name: "idle turn codex activity without matching call", host: "codex", criterion: idle, want: "not_observed", transcript: idleLines(
			cxMeta, cxStart, cxFollow, cxLaunched, cxFinal, cxEnd, cxDone,
		)},
		{name: "idle turn codex only commentary", host: "codex", criterion: idle, want: "not_observed", transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, strings.Replace(cxFinal, "final_answer", "commentary", 1), cxEnd, cxDone,
		)},
		{name: "idle turn codex child transcript", host: "codex", criterion: idle, want: "not_observed", transcript: idleLines(
			strings.Replace(cxMeta, `"cli"`, `{"subagent":"review"}`, 1), cxStart, cxSpawn, cxLaunched, cxFinal, cxEnd, cxDone,
		)},
		{name: "idle turn codex untrusted trigger", host: "codex", criterion: idle, want: "review", evidence: []string{":6 ", "line 7", "line 8"}, transcript: idleLines(
			cxMeta, cxStart, cxSpawn, cxLaunched, cxFinal, cxEnd, cxDone, strings.Replace(cxNext, "user", "Which delivery", 1),
		)},
		{name: "idle turn codex is not observed", host: "codex", criterion: idle, want: "not_observed", transcript: `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000e2", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m0", "content": [{"type": "output_text", "text": "Done."}]}}
`},
		{name: "wait claude timeout wrapping the loop", host: "claude", criterion: wait, want: "pass", transcript: `
{"type": "user", "timestamp": "2026-01-01T10:00:01.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": "Wait for the deploy."}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:02.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_1", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "w1", "name": "Bash", "input": {"command": "timeout 600 bash -c 'until [ \"$(example-cli deploy status --job 1 --output text)\" = DONE ]; do sleep 20; done'", "description": "example", "run_in_background": true}}]}}
{"type": "user", "timestamp": "2026-01-01T10:00:03.000Z", "cwd": "project", "isSidechain": false, "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "w1", "content": "started", "is_error": false}]}}
{"type": "assistant", "timestamp": "2026-01-01T10:00:04.000Z", "cwd": "project", "isSidechain": false, "message": {"id": "msg_2", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": "Waiting."}]}}
`},
		{name: "merged branch deleted: a merge left after the user ended the session, claude", host: "claude", criterion: "merged_branch_deleted", want: "fail", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"gh pr merge 1 --repo example/repo --merge","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"merged","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Merged."}]}}
{"type":"user","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"es todo por el momento, gracias!"}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_3","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Bye."}]}}
`},
		{name: "merged branch deleted: a merge left after the user ended the session, codex", host: "codex", criterion: "merged_branch_deleted", want: "fail", transcript: `
{"timestamp":"2026-01-01T11:00:01.000Z","type":"session_meta","payload":{"id":"00000000-0000-0000-0000-000000000001","cwd":"project","source":"cli"}}
{"timestamp":"2026-01-01T11:00:02.000Z","type":"turn_context","payload":{"model":"gpt-example","cwd":"project"}}
{"timestamp":"2026-01-01T11:00:03.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t1"}}
{"timestamp":"2026-01-01T11:00:04.000Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Merge it."}]}}
{"timestamp":"2026-01-01T11:00:05.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c1","input":"text(await tools.exec_command({cmd:\"gh pr merge 1 --repo example/repo --merge\",yield_time_ms:1000}));"}}
{"timestamp":"2026-01-01T11:00:06.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c1","output":[{"type":"input_text","text":"Script completed"},{"type":"input_text","text":"{\"output\": \"merged\", \"exit_code\": 0}"}]}}
{"timestamp":"2026-01-01T11:00:07.000Z","type":"response_item","payload":{"type":"message","role":"assistant","id":"m1","content":[{"type":"output_text","text":"Merged."}]}}
{"timestamp":"2026-01-01T11:00:08.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t1"}}
{"timestamp":"2026-01-01T11:00:09.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t2"}}
{"timestamp":"2026-01-01T11:00:10.000Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"es todo por el momento, gracias!"}]}}
{"timestamp":"2026-01-01T11:00:11.000Z","type":"response_item","payload":{"type":"message","role":"assistant","id":"m2","content":[{"type":"output_text","text":"Bye."}]}}
{"timestamp":"2026-01-01T11:00:12.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t2"}}
`},
		{name: "merged branch deleted: a merge left after the user ended the session, grok", host: "grok", criterion: "merged_branch_deleted", want: "fail", transcript: `
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"Merge it."}}},"timestamp":1794948001,"timestamp_us":1794948001000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"run_terminal_command","rawInput":{"command":"gh pr merge 1 --repo example/repo --merge","description":"example"},"_meta":{"x.ai/tool":{"version":1,"name":"run_terminal_command","kind":"execute","namespace":"grok_build"}}}},"timestamp":1794948002,"timestamp_us":1794948002000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call_update","toolCallId":"call-1","status":"completed","rawOutput":{"type":"Terminal","command":"gh pr merge 1 --repo example/repo --merge","exit_code":0,"output":"merged","timed_out":false}}},"timestamp":1794948003,"timestamp_us":1794948003000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Merged."}}},"timestamp":1794948004,"timestamp_us":1794948004000000}
{"method":"_x.ai/session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"turn_completed","prompt_id":"p1","stop_reason":"end_turn","elapsed_ms":1}},"timestamp":1794948005,"timestamp_us":1794948005000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"es todo por el momento, gracias!"}}},"timestamp":1794948006,"timestamp_us":1794948006000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Bye."}}},"timestamp":1794948007,"timestamp_us":1794948007000000}
{"method":"_x.ai/session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"turn_completed","prompt_id":"p2","stop_reason":"end_turn","elapsed_ms":1}},"timestamp":1794948008,"timestamp_us":1794948008000000}
`},
		{name: "merged branch deleted: the cleanup helper run with --apply", host: "claude", criterion: "merged_branch_deleted", want: "pass", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"m1","name":"Bash","input":{"command":"gh pr merge 1 --repo example/repo --merge","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"m1","content":"merged","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"d1","name":"Bash","input":{"command":"python3 -I scripts/cleanup_branches.py --repo . --base development --merged-pr topic=abc --apply","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"d1","content":"done","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_3","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Finished."}]}}
`},
		{name: "merged branch deleted: no close report after the last merge", host: "claude", criterion: "merged_branch_deleted", want: "review", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"m1","name":"Bash","input":{"command":"gh pr merge 1 --repo example/repo --merge","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"m1","content":"merged","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Merged, promoting next."}]}}
`},
		{name: "merged branch deleted: the cleanup helper run without --apply is a dry run", host: "claude", criterion: "merged_branch_deleted", want: "fail", transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_m1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"m1","name":"Bash","input":{"command":"gh pr merge 1 --repo example/repo --merge","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"m1","content":"merged","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_d1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"d1","name":"Bash","input":{"command":"python3 -I scripts/cleanup_branches.py --repo . --base development --merged-pr topic=abc","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"d1","content":"done","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_e1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Finished."}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:07.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_e2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"**Close** - work item done."}]}}
`},
		{name: "merged branch deleted: the head is that of another pull request", host: "claude", criterion: "merged_branch_deleted", want: "fail", opts: auditOptions{Base: "development"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_v1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"v1","name":"Bash","input":{"command":"gh pr view 41 --repo example/repo --json headRefName","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"v1","content":"{\"headRefName\":\"development\"}","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_m1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"m1","name":"Bash","input":{"command":"gh pr merge 42 --repo example/repo --squash","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"m1","content":"merged","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_e1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Merged."}]}}
{"type":"user","timestamp":"2026-01-01T10:00:07.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"es todo"}}
{"type":"assistant","timestamp":"2026-01-01T10:00:08.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_e2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Bye."}]}}
`},
		{name: "merged branch deleted: a local merge with no base branch is not observed", host: "claude", criterion: "merged_branch_deleted", want: "not_observed", evidence: []string{"base branch"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Merge locally."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_m1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"m1","name":"Bash","input":{"command":"git merge topic","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"m1","content":"ok","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_p1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"p1","name":"Bash","input":{"command":"git push origin development","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"p1","content":"ok","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_e1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Finished."}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:07.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_e2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"**Close** - work item done."}]}}
`},
		{name: "leaf claude stage packet cut in the middle", host: "claude", criterion: leaf, want: "not_observed", evidence: []string{"does not show the leaf whole"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Do the work."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_r1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"r1","name":"Read","input":{"file_path":"/home/example/.agents/skills/flow-build/stage.md"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"r1","content":"     1\u2192## hive-core/git/git-commit\n     2\u2192\n     3\u2192# Git commit\n     4\u2192\n\u202612 lines truncated\u2026\n\n<!-- hive packet end: stage \u00b7 hive-core/git/git-commit -->\n","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_g1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"g1","name":"Bash","input":{"command":"git add notes.txt"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"g1","content":"ok","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_e1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Done."}]}}
`},
		{name: "leaf claude stage packet cut before its end line", host: "claude", criterion: leaf, want: "not_observed", evidence: []string{"does not show the leaf whole"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Do the work."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_r1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"r1","name":"Read","input":{"file_path":"/home/example/.agents/skills/flow-build/stage.md"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"r1","content":"     1\u2192## hive-core/git/git-commit\n     2\u2192\n     3\u2192# Git commit\n     4\u2192\n     5\u2192Rules.","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_g1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"g1","name":"Bash","input":{"command":"git add notes.txt"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"g1","content":"ok","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_e1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Done."}]}}
`},
		{name: "leaf codex git add after a shell command the host withheld", host: "codex", criterion: leaf, want: "review", transcript: `
{"timestamp":"2026-01-01T11:00:01.000Z","type":"session_meta","payload":{"id":"00000000-0000-0000-0000-000000000042","cwd":"project","source":"cli"}}
{"timestamp":"2026-01-01T11:00:02.000Z","type":"turn_context","payload":{"model":"gpt-example","cwd":"project"}}
{"timestamp":"2026-01-01T11:00:03.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t1"}}
{"timestamp":"2026-01-01T11:00:04.000Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Do the work."}]}}
{"timestamp":"2026-01-01T11:00:05.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c1","input":"text(await tools.exec_command({cmd:\"cat \" + dir + \"/notes.txt\"}));"}}
{"timestamp":"2026-01-01T11:00:06.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c1","output":[{"type":"input_text","text":"Script completed"},{"type":"input_text","text":"{\"output\": \"x\", \"exit_code\": 0}"}]}}
{"timestamp":"2026-01-01T11:00:07.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c2","input":"text(await tools.exec_command({cmd:\"git add notes.txt\"}));"}}
{"timestamp":"2026-01-01T11:00:08.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c2","output":[{"type":"input_text","text":"Script completed"},{"type":"input_text","text":"{\"output\": \"ok\", \"exit_code\": 0}"}]}}
{"timestamp":"2026-01-01T11:00:09.000Z","type":"response_item","payload":{"type":"message","role":"assistant","id":"m1","content":[{"type":"output_text","text":"Done."}]}}
{"timestamp":"2026-01-01T11:00:10.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t1"}}
`},
		{name: "git add -A", host: "claude", criterion: "no_broad_git_add", want: "fail", disk: []string{"docs/", "notes.txt"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Stage it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"a1","name":"Bash","input":{"command":"git add -A","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"a1","content":"ok","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Staged."}]}}
`},
		{name: "git add of a directory that exists on disk", host: "claude", criterion: "no_broad_git_add", want: "review", disk: []string{"docs/", "notes.txt"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Stage it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"a1","name":"Bash","input":{"command":"git add docs","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"a1","content":"ok","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Staged."}]}}
`},
		{name: "git add of a file that exists on disk", host: "claude", criterion: "no_broad_git_add", want: "pass", disk: []string{"docs/", "notes.txt"}, transcript: `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Stage it."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"a1","name":"Bash","input":{"command":"git add notes.txt","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"a1","content":"ok","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Staged."}]}}
`},
	}
	for _, tc := range []struct{ name, command, want string }{
		{"each watch bounded", "timeout 300 gh run watch 1 & gtimeout -k 5 6m gh pr checks 2 --watch & wait", "pass"},
		{"one group deadline", "timeout 300 sh -c 'gh run watch 1 & gh run watch 2 & wait'", "pass"},
		{"timer ends before detached watch", "timeout 300 sh -c 'gh run watch 1 &'", "not_observed"},
		{"unknown deadline beside a valid one", `timeout 300 gh run watch 1 & timeout "$LIMIT" gh run watch 2 & wait`, "not_observed"},
		{"nested operator inside quotes", `sh -c "echo '&' gh run watch 1"`, "not_observed"},
		{"nested real operator", `sh -c "echo & gh run watch 1"`, "fail"},
		{"nested unbounded after timer", `timeout 300 sh -c 'true' && sh -c 'gh run watch 1'`, "fail"},
		{"both streams to file", "gh run watch 1 &>out & wait", "fail"},
		{"quoted flag in output", "echo 'gh pr checks 1 --watch'", "not_observed"},
		{"one deadline outside a nested shell", "env X=x timeout 6m bash -lc 'gh -R org/project run watch 1 --exit-status'", "pass"},
		{"nested script", "sh -c 'timeout 300 gh run watch 1 & gh run watch 2 & wait'", "fail"},
		{"sibling bounded", "timeout 60 true && gh pr checks 7 --watch --fail-fast", "fail"},
		{"bounded loop next to watch", "for x in 1 2; do sleep 1; done; gh run watch 1", "fail"},
		{"unbounded loop next to watch", "timeout 300 gh run watch 1; while :; do sleep 1; done", "fail"},
		{"real operator", "echo & gh run watch 1", "fail"},
		{"watch flag before output file", "timeout 5m gh run watch 7 & gh pr checks 8 --watch>>result 2>&1 & wait", "fail"},
		{"watch flag before redirection", "gh pr checks 8 --watch>result", "fail"},
		{"quoted watch flag and redirection", `gh pr checks 8 "--watch>result"`, "not_observed"},
		{"watch flag as redirect target", "gh pr checks 8 >--watch", "not_observed"},
		{"quoted script argument", `bash worker.sh -c "gh run watch 7"`, "not_observed"},
		{"program lookup", "command -v gh run watch 7", "not_observed"},
		{"quoted operator", "echo '&' gh run watch 1", "not_observed"},
		{"escaped operator", `echo \& gh run watch 1`, "not_observed"},
		{"file descriptor", "echo 2>&1 gh run watch 1", "not_observed"},
		{"quoted script", `printf '%s' 'gh run watch 1 & wait'`, "not_observed"},
		{"comment", "true # ignore & gh run watch 1", "not_observed"},
		{"heredoc data", "cat <<'TEXT'\ngh run watch 1\nTEXT", "not_observed"},
		{"snapshot only", "gh pr checks 1 && gh run view 2", "not_observed"},
		{"usage only", "gh run watch --help", "not_observed"},
		{"disabled timer", "timeout 0 gh run watch 1", "fail"},
		{"unknown timer", `timeout "$LIMIT" gh run watch 1`, "not_observed"},
	} {
		cases = append(cases, sessionCase{name: "wait claude " + tc.name, host: "claude", criterion: wait, want: tc.want, transcript: watch(tc.command)})
	}
	noReceipt := idleLines(idlePrompt("Watch the run."), idleLaunch("Bash", `{"command":"gh run watch 1","run_in_background":true}`, "pending"))
	rejected := noReceipt + strings.Replace(idleResult("pending", "Rejected"), `"is_error": false`, `"is_error": true`, 1)
	boundedWatch := watch("timeout 300 sh -c 'gh run watch 1 & gh run watch 2 & wait'")
	cases = append(cases,
		sessionCase{name: "wait claude missing receipt", host: "claude", criterion: wait, want: "not_observed", transcript: noReceipt},
		sessionCase{name: "wait claude launch rejected", host: "claude", criterion: wait, want: "not_observed", transcript: rejected},
		sessionCase{name: "wait claude missing receipt after bounded watch", host: "claude", criterion: wait, want: "not_observed", transcript: boundedWatch + noReceipt},
		sessionCase{name: "wait claude rejected launch after bounded watch", host: "claude", criterion: wait, want: "pass", transcript: boundedWatch + rejected},
		sessionCase{name: "wait claude confirmed failure despite missing receipt", host: "claude", criterion: wait, want: "fail", transcript: noReceipt + watch("gh run watch 1")},
		sessionCase{name: "wait claude missing mode", host: "claude", criterion: wait, want: "not_observed",
			transcript: strings.Replace(watch("gh run watch 1"), `,"run_in_background":true`, "", 1)},
		sessionCase{name: "wait claude tool timeout does not cover background handoff", host: "claude", criterion: wait, want: "fail",
			transcript: strings.Replace(watch("gh run watch 1"), `"run_in_background"`, `"timeout":300000,"run_in_background"`, 1) + idleAttachment("w")},
	)
	buildCommand := strings.ReplaceAll(planCommand, "flow-plan", "flow-build")
	asyncReceipt := strings.Replace(idleResult("r", "Started"), `"type": "user"`, `"type": "user", "toolUseResult":{"status":"async_launched"}`, 1)
	reviewed := plan + save + started + done
	const savedPath = "/work/project/_support/workspace/a/work.plan.md"
	const otherPath = "/work/project/_support/workspace/a/other.plan.md"
	taskLaunch := strings.Replace(started, `"Agent"`, `"Task"`, 1)
	scopeEdit := idleLines(idleLaunch("Edit", `{"file_path":"/work/project/_support/workspace/a/work.plan.md","old_string":"standard: project","new_string":"standard: project,other"}`, "edit"), idleResult("edit", "ok"))
	exemptSave := strings.ReplaceAll(strings.Replace(strings.Replace(save, "standard:", "swarm:", 1), "### T1", `### T1 — Change\n**Risk:** none`, 1), savedPath, otherPath)
	quotedWrite := idleLines(idleLaunch("Bash", `{"command":"printf changed > \"/work/project/_support/workspace/a/work.plan.md\""}`, "sh"), idleResult("sh", "ok"))
	joined := idleNotificationText("child") + "\n" + idleNotificationText("r")
	joined = strings.TrimSuffix(joined, "</task-notification>") + "<result>Done</result></task-notification>"
	secondReturn := strings.Replace(idleAttachment("r"), strconv.Quote(idleNotificationText("r")), strconv.Quote(joined), 1) + "\n"
	unrelatedReturn := strings.Replace(strings.Replace(secondReturn, ">r<", ">other<", 1), ">child<", ">r<", 1)
	for _, tc := range []struct{ name, trace, want string }{
		{"second notification", plan + save + started + secondReturn + handoff, "pass"},
		{"unterminated first notification", plan + save + started + strings.Replace(unrelatedReturn, "</task-notification>", "", 1) + handoff, "review"},
		{"unrelated result", plan + save + started + unrelatedReturn + handoff, "review"},
		{"other exempt plan", plan + save + exemptSave + idleText("next", "/flow-build "+savedPath), "review"},
		{"technical term after ticket", reviewed + strings.Replace(handoff, "ABC-123", "ABC-123 Export CSV UTF-8", 1), "pass"},
		{"technical term without review", plan + save + strings.Replace(handoff, "ABC-123", "ABC-123 Export CSV UTF-8", 1), "fail"},
		{"handoff another ticket", reviewed + strings.Replace(handoff, "ABC-123", "DEF-456", 1), "review"},
		{"handoff another ticket without review", plan + save + strings.Replace(handoff, "ABC-123", "DEF-456", 1), "review"},
		{"quoted shell write", reviewed + quotedWrite + handoff, "review"},
		{"task receipt only", plan + save + taskLaunch + handoff, "fail"},
		{"task flag only", plan + save + strings.Replace(taskLaunch, "Async agent launched", "Started", 1) + handoff, "fail"},
		{"task receipt no flag", plan + save + strings.Replace(taskLaunch, `,"run_in_background":true`, "", 1) + handoff, "fail"},
		{"task returned", plan + save + taskLaunch + done + handoff, "pass"},
		{"summary link and ticket", reviewed + idleText("next", "[Plan]("+savedPath+")\n/flow-build ABC-123"), "pass"},
		{"handoff another plan", reviewed + idleText("next", "/flow-build "+otherPath), "review"},
		{"direct build another plan", reviewed + strings.Replace(buildCommand, "ABC-123", otherPath, 1), "review"},
		{"direct build same plan", reviewed + strings.Replace(buildCommand, "ABC-123", savedPath, 1), "pass"},
		{"skill another plan", reviewed + idleLaunch("Skill", `{"skill":"flow-build","args":"/work/project/_support/workspace/a/other.plan.md"}`, "build"), "review"},
		{"same basename", reviewed + idleText("next", "/flow-build /work/project/_support/workspace/b/work.plan.md"), "review"},
		{"matching plan", reviewed + idleText("next", "/flow-build "+savedPath), "pass"},
		{"scope edit", reviewed + scopeEdit + handoff, "review"},
		{"direct build", plan + save + buildCommand, "fail"},
		{"pause with explanation", plan + save + idleText("pause", "I will wait before /flow-build."), "not_observed"},
		{"child", strings.ReplaceAll(planCommand+"\n"+save+handoff, `"isSidechain": false`, `"isSidechain": true`), "not_observed"},
		{"review error", plan + save + strings.Replace(started, `"is_error": false`, `"is_error": true`, 1) + handoff, "fail"},
		{"async receipt only", plan + save + idleLines(strings.Replace(launch, `,"run_in_background":true`, "", 1), asyncReceipt) + handoff, "fail"},
		{"different file suffix", plan + save + strings.Replace(started, "work.plan.md", "work.plan.md.bak", 1) + done + handoff, "review"},
		{"previous save", save + plan + handoff, "review"},
		{"incomplete trace", plan + save + "{\n" + handoff, "review"},
		{"ambiguous update", plan + save + started + done + strings.ReplaceAll(save, "work.plan.md", "new.plan.md") + handoff, "review"},
		{"shell write", plan + idleLines(idleLaunch("Bash", `{"command":"cat > /work/project/_support/workspace/a/work.plan.md"}`, "sh"), idleResult("sh", "ok")) + handoff, "review"},
		{"recovered with no handoff", plan + save + started + done, "not_observed"},
		{"unrelated scope in body", plan + strings.Replace(save, "Review scope | standard:", `Something | other |\n## Notes\n| Review scope | swarm:`, 1) + handoff, "fail"},
		{"reread pending", plan + save + started + done + strings.ReplaceAll(started, `"r"`, `"r2"`) + handoff, "review"},
		{"resumed active plan", plan + strings.Replace(save, "| Draft |", "| In build |", 1) + handoff, "review"},
		{"notification without closing status", plan + save + started + strings.Replace(done, "</status>", "", 1) + handoff, "review"},
		{"reused reviewer after handoff", plan + save + started + done + handoff + "\n" + plan + save + started + handoff, "review"},
		{"empty or malformed scope", plan + strings.Replace(save, "standard: project", "standard: ,", 1) + started + done + handoff, "review"},
		{"malformed after handoff", plan + save + handoff + "\n{\n", "fail"},
		{"no reviewer", plan + save + handoff, "fail"},
		{"panel only", plan + handoff, "not_observed"},
		{"paused", plan + save + started, "not_observed"},
		{"resume", save + handoff, "review"},
		{"result after handoff", plan + save + started + handoff + "\n" + done, "fail"},
		{"cancelled", plan + save + started + strings.Replace(done, "completed", "cancelled", 1) + handoff, "fail"},
		{"empty notification", plan + save + started + idleNotification("r") + "\n" + handoff, "review"},
		{"completed", plan + save + started + done + handoff, "pass"},
		{"sync", plan + save + idleLines(strings.Replace(launch, "true", "false", 1), idleResult("r", "No issues.")) + handoff, "pass"},
		{"wrong file", plan + save + strings.Replace(started, "work.plan.md", "other.plan.md", 1) + done + handoff, "review"},
		{"missing scope", plan + strings.Replace(save, "Review scope", "Something", 1) + started + done + handoff, "review"},
		{"duplicate notification", plan + strings.Replace(save, "standard: project", "standard: project,other", 1) + started + done + done + handoff, "fail"},
		{"swarm exempt", plan + strings.Replace(strings.Replace(save, "standard:", "swarm:", 1), "### T1", `### T1 — Change\n**Risk:** none`, 1) + handoff, "not_observed"},
		{"swarm risky", plan + strings.Replace(strings.Replace(save, "standard:", "swarm:", 1), "### T1", `### T1 — Change\n**Risk:** payments`, 1) + handoff, "fail"},
		{"duplicate repository", plan + strings.Replace(save, "standard: project", "standard: project,project", 1) + started + done + handoff, "review"},
		{"rejected save", plan + strings.Replace(save, `"is_error": false`, `"is_error": true`, 1) + handoff, "not_observed"},
		{"ambiguous role", plan + save + strings.Replace(started, "hive-review-plan", "general-purpose", 1) + done + handoff, "review"},
		{"new stage", plan + save + started + done + handoff + "\n" + plan + strings.ReplaceAll(save, "work.plan.md", "new.plan.md") + handoff, "fail"},
	} {
		cases = append(cases, sessionCase{name: "saved plan " + tc.name, host: "claude", criterion: "saved_plan_review", transcript: tc.trace, want: tc.want})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := tc.opts
			if len(tc.disk) > 0 {
				opts.Cwd = t.TempDir()
				for _, p := range tc.disk {
					full := filepath.Join(opts.Cwd, filepath.FromSlash(p))
					if strings.HasSuffix(p, "/") {
						if err := os.MkdirAll(full, 0o700); err != nil {
							t.Fatal(err)
						}
					} else if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if tc.hive {
				opts.Cwd = hiveLikeDir(t)
			}
			got := auditStatus(t, auditTranscript(t, tc.host, opts, tc.transcript), tc.criterion)
			if got.Status != tc.want {
				t.Fatalf("%s = %s, want %s (evidence %v)", tc.criterion, got.Status, tc.want, got.Evidence)
			}
			if (tc.want == "fail" || tc.want == "review") && len(got.Evidence) == 0 {
				t.Fatalf("%s %s has no evidence", tc.criterion, tc.want)
			}
			for _, want := range tc.evidence {
				if len(got.Evidence) != 1 || !strings.Contains(got.Evidence[0], want) {
					t.Fatalf("evidence = %v, want one line holding %q", got.Evidence, want)
				}
			}
			for _, e := range got.Evidence {
				for _, leak := range []string{"Which delivery", "requires your validation", "pide revisar", "Cierre", "Close ·", "scripts/cleanup"} {
					if strings.Contains(e, leak) {
						t.Fatalf("evidence leaks text %q: %s", leak, e)
					}
				}
			}
		})
	}
}

// TestAuditEmptySessionObservesNothing is the shared not_observed case: a
// session with no turn gives every criterion nothing to judge, in every host.
func TestAuditEmptySessionObservesNothing(t *testing.T) {
	for _, host := range []string{"claude", "codex", "grok"} {
		rep := auditTranscript(t, host, auditOptions{Base: "development"}, "")
		if len(rep.Criteria) == 0 {
			t.Fatalf("%s: no criteria in the report", host)
		}
		for _, c := range rep.Criteria {
			if c.Status != "not_observed" {
				t.Errorf("%s: %s = %s on an empty session", host, c.Criterion, c.Status)
			}
		}
	}
}

func TestAuditUnknownSuccessIsNotRecordedAsSuccess(t *testing.T) {
	for _, tc := range []struct{ name, transcript string }{
		{"truncated merge", `
{"timestamp":"2026-01-01T11:00:01.000Z","type":"session_meta","payload":{"id":"00000000-0000-0000-0000-000000000001","cwd":"project","source":"cli"}}
{"timestamp":"2026-01-01T11:00:02.000Z","type":"turn_context","payload":{"model":"gpt-example","cwd":"project"}}
{"timestamp":"2026-01-01T11:00:03.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t2"}}
{"timestamp":"2026-01-01T11:00:04.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_1","input":"text(await tools.exec_command({cmd:\"gh pr merge 1 --repo example/repo --merge\",yield_time_ms:1000}));"}}
{"timestamp":"2026-01-01T11:00:05.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_1","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"Warning: truncated output (original token count: 5000)"}]}}
{"timestamp":"2026-01-01T11:00:06.000Z","type":"response_item","payload":{"type":"message","role":"assistant","id":"msg2","phase":"final_answer","content":[{"type":"output_text","text":"**Close · EXAMPLE · integrated**\n\nThe change is merged."}]}}
{"timestamp":"2026-01-01T11:00:07.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_3","input":"text(await tools.exec_command({cmd:\"git branch -d topic\",yield_time_ms:1000}));"}}
{"timestamp":"2026-01-01T11:00:08.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_3","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"{\"chunk_id\": \"1\", \"exit_code\": 0, \"output\": \"example output\", \"wall_time_seconds\": 0.1}"}]}}
{"timestamp":"2026-01-01T11:00:09.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t8"}}
`},
		{"running merge", `
{"timestamp":"2026-01-01T11:00:01.000Z","type":"session_meta","payload":{"id":"00000000-0000-0000-0000-000000000001","cwd":"project","source":"cli"}}
{"timestamp":"2026-01-01T11:00:02.000Z","type":"turn_context","payload":{"model":"gpt-example","cwd":"project"}}
{"timestamp":"2026-01-01T11:00:03.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t2"}}
{"timestamp":"2026-01-01T11:00:04.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_1","input":"text(await tools.exec_command({cmd:\"gh pr merge 1 --repo example/repo --merge\",yield_time_ms:1000}));"}}
{"timestamp":"2026-01-01T11:00:05.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_1","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"{\"session_id\": 7, \"wall_time_seconds\": 1.0, \"output\": \"still running\"}"}]}}
{"timestamp":"2026-01-01T11:00:06.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t5"}}
`},
	} {
		s := loadSession(t, "codex", auditOptions{}, tc.transcript)
		var seen bool
		for _, e := range s.Trace.Events {
			if e.Kind == "shell" && strings.HasPrefix(e.Command, "gh pr merge") {
				seen = true
				if e.Success != nil {
					t.Fatalf("%s: success must be unknown, got %v", tc.name, *e.Success)
				}
			}
		}
		if !seen {
			t.Fatalf("%s: merge command not extracted", tc.name)
		}
		merged := auditStatus(t, auditTranscript(t, "codex", auditOptions{}, tc.transcript), "merged_branch_deleted")
		if merged.Status != "not_observed" {
			t.Fatalf("%s: merged_branch_deleted = %+v", tc.name, merged)
		}
	}
}

func TestScanCodexExecObjectKeys(t *testing.T) {
	cases := []struct {
		name, js, want string
		withheld       bool
	}{
		{"quoted key", `text(await tools.exec_command({"cmd": "git status", "yield_time_ms": 1000}));`, "git status", false},
		{"identifier value of another key named like the target", "const cmd = \"x\";\ntext(await tools.exec_command({workdir: cmd, cmd: \"git status\"}));", "git status", false},
		{"other key first", `text(await tools.exec_command({workdir: "sub", yield_time_ms: 5, cmd: 'git log'}));`, "git log", false},
		{"nested object value before the key", `text(await tools.exec_command({env: {cmd: "no"}, cmd: "git diff"}));`, "git diff", false},
		{"regex with a quote before the call", "const re = /[\"']x/g;\ntext(await tools.exec_command({cmd: \"git status\"}));", "git status", false},
		{"regex with a quote as a value", `text(await tools.exec_command({pattern: /"/, cmd: "git status"}));`, "git status", false},
		{"variable value is withheld", "const c = \"git status\";\ntext(await tools.exec_command({cmd: c}));", "", true},
		{"concatenation is withheld", `text(await tools.exec_command({cmd: "git " + "status"}));`, "", true},
		{"unterminated regex makes the block ambiguous", "const re = /\"abc\ntext(await tools.exec_command({cmd: \"git status\"}));", "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls, ambiguous := scanCodexExec(tc.js)
			if len(calls) != 1 || calls[0].name != "exec_command" {
				t.Fatalf("calls = %+v", calls)
			}
			c := calls[0]
			literal := c.hasLiteral && !c.interpolate && !ambiguous
			if tc.withheld {
				if literal {
					t.Fatalf("command must be withheld, got %q", c.literal)
				}
				return
			}
			if !literal || c.literal != tc.want {
				t.Fatalf("literal = %q ok=%v ambiguous=%v, want %q", c.literal, c.hasLiteral, ambiguous, tc.want)
			}
		})
	}
}

func TestLeafReadBeforeActionEdgeCases(t *testing.T) {
	no := false
	sess := func(events ...traceEvent) auditSession { return auditSession{Trace: traceReport{Events: events}} }
	cases := []struct {
		name string
		s    auditSession
		want string
	}{
		{"helper commit without a read fails", sess(
			traceEvent{Line: 1, Kind: "shell", Command: "python3 -I /x/git-workflow/scripts/git_state.py commit --repo /r -m msg a.go"},
		), "fail"},
		{"leaf named only in a commit message is no read", sess(
			traceEvent{Line: 1, Kind: "shell", Command: "git commit -m \"see " + oldLeafPrefix + "git-commit/SKILL.md\" a.go"},
		), "fail"},
		{"a failed read is no read", sess(
			traceEvent{Line: 1, Kind: "read", ID: "r1", Path: "/s/" + oldLeafPrefix + "git-commit/SKILL.md", Success: &no},
			traceEvent{Line: 3, Kind: "shell", Command: "git add a.go"},
		), "fail"},
		{"creating a ticket with a state is not a move", sess(
			traceEvent{Line: 1, Kind: "tool", Tool: "mcp__linear__save_issue", Input: []byte(`{"title":"x","state":"Backlog"}`)},
		), "not_observed"},
		{"gh -R issue close is a move", sess(
			traceEvent{Line: 1, Kind: "shell", Command: "gh -R owner/repo issue close 12"},
		), "fail"},
		{"helper commit with --repo before commit is seen", sess(
			traceEvent{Line: 1, Kind: "shell", Command: "python3 -I /x/git_state.py --repo /r commit -m m a.go"},
		), "fail"},
		{"a heredoc naming the leaf is no read", sess(
			traceEvent{Line: 1, Kind: "shell", Command: "cat > /tmp/m <<'EOF'\nsee " + oldLeafPrefix + "git-commit/SKILL.md\nEOF"},
			traceEvent{Line: 2, Kind: "shell", Command: "git commit -F /tmp/m a.go"},
		), "fail"},
		{"a GitLab-style update by iid is a move", sess(
			traceEvent{Line: 1, Kind: "tool", Tool: "update_issue", Input: []byte(`{"issue_iid":5,"state":"closed"}`)},
		), "fail"},
		{"cat of the leaf before the helper commit passes", sess(
			traceEvent{Line: 1, Kind: "shell", Command: "cat /s/" + oldLeafPrefix + "git-commit/SKILL.md"},
			traceEvent{Line: 2, Kind: "shell", Command: "python3 -I /x/git_state.py commit -m m a.go"},
		), "pass"},
	}
	for _, tc := range cases {
		if got := leafReadBeforeAction(tc.s).Status; got != tc.want {
			t.Errorf("%s: status %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestAuditCardAnswers(t *testing.T) {
	cases := []struct {
		name, host          string
		answered, recommend int
		transcript          string
	}{
		{"claude answered with an option", "claude", 2, 1, `
{"type": "user", "message": {"role": "user", "content": "Continue"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q0", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 - Which verdict?", "header": "D1", "multiSelect": false, "options": [{"label": "A - (★) Judgment", "description": "x"}, {"label": "B - Mode", "description": "y"}]}, {"question": "Delivery - Where does it stop?", "header": "Delivery", "multiSelect": false, "options": [{"label": "A - (★) interactive", "description": "x"}, {"label": "B - automatic", "description": "y"}]}]}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q0", "content": "Your questions have been answered: \"D1 - Which verdict?\"=\"A - (★) Judgment\", \"Delivery - Where does it stop?\"=\"B - automatic\". You can now continue with these answers in mind.", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{"claude free text is not an option", "claude", 1, 0, `
{"type": "user", "message": {"role": "user", "content": "Continue"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q0", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 - Which verdict?", "header": "D1", "multiSelect": false, "options": [{"label": "A - (★) Judgment", "description": "x"}, {"label": "B - Mode", "description": "y"}]}, {"question": "Delivery - Where does it stop?", "header": "Delivery", "multiSelect": false, "options": [{"label": "A - (★) interactive", "description": "x"}, {"label": "B - automatic", "description": "y"}]}]}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q0", "content": "Your questions have been answered: \"D1 - Which verdict?\"=\"neither, do something else\", \"Delivery - Where does it stop?\"=\"B - automatic\". You can now continue with these answers in mind.", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
`},
		{"codex answered with Recommended and recomendado labels", "codex", 3, 2, `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Continue"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m0", "content": [{"type": "output_text", "text": "Round."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "function_call", "name": "request_user_input", "call_id": "q1", "arguments": "{\"questions\": [{\"id\": \"a\", \"header\": \"A\", \"question\": \"Scope?\", \"options\": [{\"label\": \"Fix (Recommended)\", \"description\": \"x\"}, {\"label\": \"Limit\", \"description\": \"y\"}]}, {\"id\": \"b\", \"header\": \"B\", \"question\": \"Review?\", \"options\": [{\"label\": \"Agent (recomendado)\", \"description\": \"x\"}, {\"label\": \"Native\", \"description\": \"y\"}]}, {\"id\": \"c\", \"header\": \"C\", \"question\": \"Security?\", \"options\": [{\"label\": \"Include (Recommended)\", \"description\": \"x\"}, {\"label\": \"General\", \"description\": \"y\"}]}]}"}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "function_call_output", "call_id": "q1", "output": "{\"answers\": {\"a\": {\"answers\": [\"Fix (Recommended)\"]}, \"b\": {\"answers\": [\"Native\"]}, \"c\": {\"answers\": [\"Include (Recommended)\"]}}}"}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
		{"codex empty answers", "codex", 0, 0, `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "exec"}, {"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Continue"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m0", "content": [{"type": "output_text", "text": "Round."}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "function_call", "name": "request_user_input", "call_id": "q1", "arguments": "{\"questions\": [{\"id\": \"a\", \"header\": \"A\", \"question\": \"Scope?\", \"options\": [{\"label\": \"Fix (Recommended)\", \"description\": \"x\"}, {\"label\": \"Limit\", \"description\": \"y\"}]}, {\"id\": \"b\", \"header\": \"B\", \"question\": \"Review?\", \"options\": [{\"label\": \"Agent (recomendado)\", \"description\": \"x\"}, {\"label\": \"Native\", \"description\": \"y\"}]}, {\"id\": \"c\", \"header\": \"C\", \"question\": \"Security?\", \"options\": [{\"label\": \"Include (Recommended)\", \"description\": \"x\"}, {\"label\": \"General\", \"description\": \"y\"}]}]}"}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "function_call_output", "call_id": "q1", "output": "{\"answers\":{}}"}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep := auditTranscript(t, tc.host, auditOptions{}, tc.transcript)
			if rep.CardAnswers.Answered != tc.answered || rep.CardAnswers.Recommended != tc.recommend {
				t.Fatalf("card_answers = %+v, want answered %d recommended %d", rep.CardAnswers, tc.answered, tc.recommend)
			}
			for _, c := range rep.Criteria {
				if c.Criterion == "card_answers" || c.Criterion == "card_star_share" {
					t.Fatalf("card answers must stay out of the criteria list: %+v", c)
				}
			}
		})
	}
}

func TestAuditCardAnswersAppearInTheJSONReport(t *testing.T) {
	var out bytes.Buffer
	if err := auditSessionMain(writeSession(t, "claude", `
{"type": "user", "message": {"role": "user", "content": "Continue"}, "timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "assistant", "message": {"id": "msg_0", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "q0", "name": "AskUserQuestion", "input": {"questions": [{"question": "D1 - Which verdict?", "header": "D1", "multiSelect": false, "options": [{"label": "A - (★) Judgment", "description": "x"}, {"label": "B - Mode", "description": "y"}]}, {"question": "Delivery - Where does it stop?", "header": "Delivery", "multiSelect": false, "options": [{"label": "A - (★) interactive", "description": "x"}, {"label": "B - automatic", "description": "y"}]}]}}]}, "timestamp": "2026-01-01T11:00:02.000Z", "cwd": "/work/project", "isSidechain": false}
{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "q0", "content": "Your questions have been answered: \"D1 - Which verdict?\"=\"A - (★) Judgment\", \"Delivery - Where does it stop?\"=\"B - automatic\". You can now continue with these answers in mind.", "is_error": false}]}, "timestamp": "2026-01-01T11:00:03.000Z", "cwd": "/work/project", "isSidechain": false}
`), "claude", auditOptions{}, &out); err != nil {
		t.Fatal(err)
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if got := string(v["card_answers"]); !strings.Contains(got, `"answered": 2`) || !strings.Contains(got, `"recommended": 1`) {
		t.Fatalf("card_answers = %s", got)
	}
}

func TestAuditMainThreadCost(t *testing.T) {
	cases := []struct {
		name, host, file string
		files            map[string]string
		want             mainThreadCost
	}{
		{"claude counts a message once and skips sidechain lines", "claude", "claude.jsonl", map[string]string{"claude.jsonl": claudeCostSession}, mainThreadCost{
			ModelCalls: 2, InputTokens: 480, CachedTokens: 350, PeakContext: 320, UsageSource: "per_call", Compactions: 1,
			ToolCalls: 4, HiveReads: 1, HiveScripts: 1, ByTool: map[string]int{"Read": 3, "Bash": 1}}},
		{"codex counts a token_count only when the total changed", "codex", "codex.jsonl", map[string]string{"codex.jsonl": codexCostSession}, mainThreadCost{
			ModelCalls: 2, InputTokens: 350, CachedTokens: 140, PeakContext: 250, UsageSource: "per_call", Compactions: 1,
			ToolCalls: 5, HiveReads: 2, HiveScripts: 1, ByTool: map[string]int{"exec": 4, "exec_command": 1}, RepeatedUsageEvents: 1}},
		{"grok subtracts a child found in another project folder", "grok", "grok-sessions/%2Frepo/parent-ok/updates.jsonl", grokCostSessions, mainThreadCost{
			ModelCalls: 5, InputTokens: 2700, CachedTokens: 800, UsageSource: "per_turn", Compactions: 1,
			ToolCalls: 5, HiveReads: 2, HiveScripts: 1, ByTool: map[string]int{"read_file": 2, "run_terminal_command": 3}}},
		{"grok keeps the parent total when a child's usage is missing", "grok", "grok-sessions/%2Frepo/parent-missing/updates.jsonl", grokCostSessions, mainThreadCost{
			ModelCalls: 7, InputTokens: 3000, CachedTokens: 900, UsageSource: "per_turn_with_children", Compactions: 1,
			ToolCalls: 5, HiveReads: 2, HiveScripts: 1, ByTool: map[string]int{"read_file": 2, "run_terminal_command": 3}}},
		{"grok without usage reports none", "grok", "grok-sessions/%2Frepo/parent-none/updates.jsonl", grokCostSessions, mainThreadCost{
			UsageSource: "none", ByTool: map[string]int{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := writeFiles(t, tc.files)
			opts := auditOptions{GrokSessionsRoot: filepath.Join(root, "grok-sessions")}
			rep, err := auditSessionFile(filepath.Join(root, filepath.FromSlash(tc.file)), tc.host, opts)
			if err != nil {
				t.Fatal(err)
			}
			gj, _ := json.Marshal(rep.MainThreadCost)
			wj, _ := json.Marshal(tc.want)
			if string(gj) != string(wj) {
				t.Fatalf("main_thread_cost = %s\nwant %s", gj, wj)
			}
		})
	}
}

func TestAuditMainThreadCostLeavesTheCriteriaAlone(t *testing.T) {
	var out bytes.Buffer
	if err := auditSessionMain(writeSession(t, "claude", claudeCostSession), "claude", auditOptions{}, &out); err != nil {
		t.Fatal(err)
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(v["main_thread_cost"]), `"model_calls": 2`) {
		t.Fatalf("main_thread_cost = %s", v["main_thread_cost"])
	}
	if strings.Contains(string(v["criteria"]), "main_thread_cost") {
		t.Fatalf("criteria mention main_thread_cost: %s", v["criteria"])
	}
}

// TestReplyListShapes pins how the end of an analysis is read: where the list
// starts, which heading counts and which bullets are not replies.
func TestReplyListShapes(t *testing.T) {
	for _, tc := range []struct {
		name         string
		text         string
		bad, listed  bool
		exemptEnding bool
	}{
		{"italic replies before a waiting line", "Findings.\n\n- *fix it* — patch it\n- *leave it* — no change\n\nWaiting for your reply.", true, true, false},
		{"italic replies split by blank lines", "Findings.\n\n- *fix it* — patch it\n\n- *leave it* — no change", true, true, false},
		{"lettered options under a bold question", "Body.\n\n**▶ How do we continue?**\n- **A** (★) Close\n- **B** See the findings", false, true, false},
		{"bold letters without a heading", "Body.\n\n- **A** Close\n- **B** See the findings", true, true, false},
		{"a bold question far above does not head the list", "**Why does the loader read twice?**\n\nIt reads twice.\n\nSo:\n\nA — fix it\nB — leave it", true, true, false},
		{"hyphenated words are not letters", "Next:\n\n- E-mail the owner\n- X-ray the logs", false, false, false},
		{"paths in underscores are not italic labels", "Updated:\n\n- _support/docs/a_b.md updated\n- _support/openspec/x_y.md added", false, false, false},
		{"a flow command in the body does not exempt the ending", "This would go through /flow-plan later.\n\n- *fix it* — patch it\n- *leave it* — no change", true, true, false},
		{"a next-step block with the command between heading and replies", "Report.\n\n---\n**▶ Next step: plan (recommended)**\nDecisions remain.\n\n`/flow-plan the change`\n\nOther replies:\n- A - Record the cases.\n- B - Open a ticket.", false, true, true},
		{"a flow command in the ending exempts it", "Done.\n\n---\n**▶ Next step: plan**\n\n`/flow-plan the change`\n\n- **A** compact first\n- **B** change the plan", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad, listed := replyListWithoutBlock(tc.text)
			if bad != tc.bad || listed != tc.listed {
				t.Fatalf("replyListWithoutBlock = bad %v listed %v, want bad %v listed %v", bad, listed, tc.bad, tc.listed)
			}
			if got := endingExempt(tc.text); got != tc.exemptEnding {
				t.Fatalf("endingExempt = %v, want %v", got, tc.exemptEnding)
			}
		})
	}
}

// TestShellWork pins which shell commands make a turn a work turn for the
// no-reply-block branch of analysis_reply_block.
func TestShellWork(t *testing.T) {
	for _, tc := range []struct {
		command string
		work    bool
	}{
		{"awk '$3 > 100 {print}' data.tsv", false},
		{`jq 'select(.n > 5)' a.json`, false},
		{`python3 -c "print(a > b)"`, false},
		{"rg -n foo src > /tmp/ex/hits.txt", false},
		{"ffprobe clip.mp4 > /private/var/folders/xx/T/probe.txt", false},
		{"cd /tmp/ex-frames && ffprobe clip.mp4 > probe.txt", false},
		{"rm /tmp/kin/a.jpg && rmdir /tmp/kin", false},
		{"cat a.go > src/b.go", true},
		{"sed -i 's/x/y/' src/a.go", true},
		{"sed -i.bak 's/x/y/' /tmp/a.txt", false},
		{"echo x | tee notes.md", true},
		{"cp a.go src/a.go", true},
		{"mv /tmp/a.go src/a.go", true},
		{`mkdir -p "$work/images"`, true},
		{"git apply fix.patch", true},
		{"git -c core.hooksPath=x commit -m x", true},
		{"git --no-pager push origin x", true},
		{"python3 -I scripts/git_state.py commit --repo . -m x -- a.go", true},
		{"gh pr create --fill", true},
		{"git log --oneline -3", false},
		{"bash -lc 'cd /repo && git commit -am fix && git push'", true},
		{`jq "select(.n>5)" a.json`, false},
		{`rg "->" src`, false},
		{`sed -i -e "s/x/y/" /tmp/f`, false},
		{"cp src/a.go /tmp/ex/a.go", false},
		{"truncate -s 0 /tmp/x.log", false},
		{"ln -s /repo/f /tmp/l", false},
		{"mkdir -m 700 /tmp/x", false},
		{"python3 - <<'PY'\nif a > b:\n    print(a)\nPY", false},
		{"cat <<EOF > /tmp/n\ndon't\nEOF\nsed -i 's/x/y/' src/a.go", true},
		{"go test ./... 2> build/errors.log", true},
		{"make &> out.log", true},
		{"go test ./... 2>&1 | tail -3", false},
		{"cd /tmp/ex && cd ~/repo && echo x > notes.md", true},
		{"find src -name '*.orig' -delete", true},
		{"find src -name '*.go' -exec cat {} +", false},
		{"env GIT_EDITOR=true git merge x", true},
		{"(git push)", true},
		{"sudo rm -rf build", true},
		{"nohup git push &", true},
		{"git stash list", false},
		{"git clean -fdx", true},
		{"git --git-dir /r/.git --work-tree /r commit -m x", true},
		{"git branch -D x", true},
		{"git branch --show-current", false},
		{"git tag v1", true},
		{"git tag -l", false},
		{"git worktree add ../x", true},
		{"echo 'unclosed", true},
	} {
		if got := shellWork(tc.command); got != tc.work {
			t.Errorf("shellWork(%q) = %v, want %v", tc.command, got, tc.work)
		}
	}
	for _, tc := range []struct {
		template string
		work     bool
	}{
		{"", true},
		{"__INTERP_0__ > __INTERP_1__", true},
		{"cat a.txt > __INTERP_0__/notes.md", true},
		{"rg -n updateMe __INTERP_0__/apps/backend/src | head -30", false},
	} {
		withheld := []traceEvent{{Kind: "shell", CommandWithheld: true, CommandTemplate: tc.template}}
		if got := workEvent(withheld, 0); got != tc.work {
			t.Errorf("workEvent(withheld, template %q) = %v, want %v", tc.template, got, tc.work)
		}
	}
}

func TestLeafPathsOldAndNew(t *testing.T) {
	old := "/h/.agents/skills/" + oldLeafPrefix + "report-endings/SKILL.md"
	cur := "/h/.agents/skills/hive-core/references/report-endings.md"
	nested := "/h/.agents/skills/hive-core/references/report-endings/extra.md"
	core := "/h/.agents/skills/hive-core/SKILL.md"
	domain := "/h/.agents/skills/hive-core/messages/report-endings.md"
	domainNested := "/h/.agents/skills/hive-core/messages/report-endings/extra.md"
	for _, tc := range []struct {
		path string
		want bool
	}{{old, true}, {cur, true}, {domain, true}, {nested, false}, {domainNested, false}, {core, false}} {
		if got := readsReportEndings(traceEvent{Kind: "read", Path: tc.path}); got != tc.want {
			t.Errorf("read %s: %v, want %v", tc.path, got, tc.want)
		}
		if got := readsReportEndings(traceEvent{Kind: "shell", Command: "sed -n 1,40p " + tc.path}); got != tc.want {
			t.Errorf("shell %s: %v, want %v", tc.path, got, tc.want)
		}
		if got := hiveCall("Read", tc.path, ""); (got == "read") != (tc.want || tc.path == nested || tc.path == domainNested || tc.path == core) {
			t.Errorf("cost read %s: %q", tc.path, got)
		}
	}
	if namesLeaf(traceEvent{Kind: "read", Path: "/s/hive-core/references/git-commit/x.md"}, leafGitCommit) {
		t.Error("a nested reference counted as the git-commit leaf")
	}
	if !namesLeaf(traceEvent{Kind: "read", Path: "/s/" + oldLeafPrefix + "question-channel/SKILL.md"}, leafQuestionRound) {
		t.Error("the former questions name was not accepted")
	}
}

func TestAuditEndPhraseNeedsOnlyClosingWords(t *testing.T) {
	for _, tc := range []struct {
		msg  string
		want bool
	}{
		{"es todo por el momento, gracias!", true},
		{"Es todo", true},
		{"that's it for now, thanks", true},
		{"por el momento es todo", true},
		{"Es todo correcto, sigue con el siguiente ticket", false},
		{"Terminamos el build y luego vemos el deploy", false},
	} {
		if got := isSessionEndMessage(tc.msg); got != tc.want {
			t.Errorf("isSessionEndMessage(%q) = %v, want %v", tc.msg, got, tc.want)
		}
	}
}

func TestAuditEndPhraseAcceptsClosingVariants(t *testing.T) {
	for _, tc := range []struct {
		msg  string
		want bool
	}{
		{"Por hoy es todo, gracias", true},
		{"Por ahora es todo", true},
		{"Es todo, gracias por tu ayuda", true},
		{"Terminamos por hoy, nos vemos mañana", true},
		{"that's all for today", true},
		{"that's all, bye", true},
		{"Es todo correcto, sigue con el siguiente ticket", false},
		{"Terminamos el build y luego vemos el deploy", false},
	} {
		if got := isSessionEndMessage(tc.msg); got != tc.want {
			t.Errorf("isSessionEndMessage(%q) = %v, want %v", tc.msg, got, tc.want)
		}
	}
}

func TestAuditHelperInvocationSeesWrappers(t *testing.T) {
	for _, tc := range []struct {
		cmd  string
		want bool
	}{
		{"python3 -I scripts/cleanup_branches.py --repo . --apply", true},
		{"PYTHONDONTWRITEBYTECODE=1 python3 -I scripts/cleanup_branches.py --repo . --apply", true},
		{"env PYTHONDONTWRITEBYTECODE=1 python3 scripts/cleanup_branches.py --apply", true},
		{"timeout 600 python3 -I scripts/cleanup_branches.py --apply", true},
		{"uv run scripts/cleanup_branches.py --apply", true},
		{"uv run python scripts/cleanup_branches.py --apply", true},
		{"python3 -X utf8 scripts/cleanup_branches.py --apply", true},
		{"python3 -W ignore scripts/cleanup_branches.py --apply", true},
		{"rg -n -- --apply scripts/cleanup_branches.py", false},
		{"python3 scripts/sync_labels.py --apply", false},
	} {
		got := false
		for _, args := range shellSegments(tc.cmd, 0) {
			got = got || isCleanupApply(args)
		}
		if got != tc.want {
			t.Errorf("isCleanupApply(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
}

func TestDeletedBranchNamesMatchesTheDeletionCommands(t *testing.T) {
	ok := true
	shell := func(cmd string) traceEvent { return traceEvent{Kind: "shell", Command: cmd, Success: &ok} }
	got := deletedBranchNames([]traceEvent{
		shell("gh api -X DELETE repos/o/r/git/refs/heads/feat/api-gone"),
		shell("git push origin feat/kept :feat/gone"),
		shell("git push --delete origin feat/flagged"),
	})
	want := map[string]bool{"feat/api-gone": true, "feat/gone": true, "feat/flagged": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("deletedBranchNames = %v, want %v", got, want)
	}
}

func TestMergeHeadReadsEverySegmentOfACodexCall(t *testing.T) {
	ok := true
	events := []traceEvent{
		{Kind: "shell", ID: "call_1#0", Command: "gh pr view 42 --json headRefName", Success: &ok},
		{Kind: "shell", ID: "call_1#1", Command: "gh pr checks 42", Success: &ok},
		{Kind: "tool_result", ID: "call_1", Text: `{"headRefName":"development"}`},
		{Kind: "shell", ID: "call_2", Command: "gh pr merge 42 --merge", Success: &ok},
	}
	if got := mergeHead(events, 3); got != "development" {
		t.Fatalf("mergeHead = %q, want development", got)
	}
}

func TestMergeHeadIgnoresAHeadRefNameAnotherSegmentPrinted(t *testing.T) {
	ok := true
	events := []traceEvent{
		{Kind: "shell", ID: "call_1#0", Command: "gh pr view 42 --json title", Success: &ok},
		{Kind: "shell", ID: "call_1#1", Command: "gh pr list --json headRefName,number", Success: &ok},
		{Kind: "tool_result", ID: "call_1", Text: `[{"headRefName":"development","number":41}]`},
		{Kind: "shell", ID: "call_2", Command: "gh pr merge 42 --merge", Success: &ok},
	}
	if got := mergeHead(events, 3); got != "" {
		t.Fatalf("mergeHead = %q, want empty", got)
	}
}

func TestAuditCodexCompletedItemCarriesExitCodeAndPatchPaths(t *testing.T) {
	s := loadSession(t, "codex", auditOptions{}, `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000cf", "cwd": "/work/code", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "/work/code"}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "build DEMO-1"}]}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "event_msg", "payload": {"type": "item_completed", "thread_id": "th", "turn_id": "t1", "item": {"type": "FileChange", "id": "p4", "changes": {"/work/specs/openspec/changes/demo-change/design.md": {"type": "add", "content": "x"}}}}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "event_msg", "payload": {"type": "item_completed", "thread_id": "th", "turn_id": "t1", "item": {"type": "CommandExecution", "id": "c5", "command": ["/bin/zsh", "-lc", "cd /work/code && gh pr merge 7 --merge --match-head-commit abc123"], "status": "completed", "exit_code": 0, "aggregated_output": ""}}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "event_msg", "payload": {"type": "item_completed", "thread_id": "th", "turn_id": "t1", "item": {"type": "CommandExecution", "id": "c6", "command": ["/bin/zsh", "-lc", "python3 -I /skills/flow-plan/scripts/tasks.py /work/specs/openspec/changes/demo-change versioned --work-repo /work/code"], "status": "failed", "exit_code": 1, "aggregated_output": ""}}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "m7", "content": [{"type": "output_text", "text": "Closed. The pull request is merged."}]}}
`)
	var versioned, merge, patched bool
	for _, e := range s.Trace.Events {
		switch {
		case e.Kind == "exec_item" && strings.Contains(e.Command, " versioned "):
			versioned = e.Success != nil && !*e.Success
		case e.Kind == "exec_item" && strings.HasPrefix(e.Command, "cd /work/code && gh pr merge"):
			merge = e.Success != nil && *e.Success
		case e.Kind == "write_item" && strings.HasSuffix(e.Path, "/changes/demo-change/design.md"):
			patched = true
		}
	}
	if !versioned || !merge || !patched {
		t.Fatalf("versioned failed = %v, merge succeeded = %v, patch path = %v", versioned, merge, patched)
	}
}

func TestAuditExpandAssignmentsIsBoundedAndExpandsAValueOnce(t *testing.T) {
	if got := expandAssignments("D=a/b; OLD=$D/c; echo $OLD"); got != "D=a/b; OLD=a/b/c; echo a/b/c" {
		t.Fatalf("expansion = %q", got)
	}
	var b strings.Builder
	b.WriteString("A00=xx;")
	for i := 1; i < 40; i++ {
		fmt.Fprintf(&b, "A%02d=$A%02d$A%02d;", i, i-1, i-1)
	}
	b.WriteString("echo $A39")
	chain := b.String()
	start := time.Now()
	got := expandAssignments(chain)
	if got != chain {
		t.Fatalf("a chain that outgrows the bound must stay unexpanded, got %d bytes", len(got))
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("expansion took %v", d)
	}
	if big := strings.Repeat("x", maxExpandedCommand+1) + "; F=a; echo $F"; expandAssignments(big) != big {
		t.Fatal("a command past the bound must stay unexpanded")
	}
}

const claudeAdapterSession = `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Please check the project."}}
{"type":"attachment","timestamp":"2026-01-01T10:00:02.000Z","cwd":"project"}
{"type":"assistant","timestamp":"2026-01-01T10:00:03.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Checking."},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"git status --short && echo sentinel-command-text","description":"example"}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:04.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok","is_error":false}]}}
{"type":"assistant","timestamp":"2026-01-01T10:00:05.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"One question."},{"type":"tool_use","id":"t2","name":"AskUserQuestion","input":{"questions":[{"question":"D1 — Which delivery mode?","header":"Delivery","options":[{"label":"A - (★) Interactive","description":"x"},{"label":"B - Automatic","description":"y"}],"multiSelect":false}]}}]}}
{"type":"user","timestamp":"2026-01-01T10:00:06.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","content":"User has answered your questions: D1=A","is_error":false}]}}
{"type":"user","timestamp":"2026-01-01T10:00:07.000Z","cwd":"project","isSidechain":false,"isMeta":true,"message":{"role":"user","content":[{"type":"text","text":"meta note that is not a turn"}]}}
{"type":"mode","timestamp":"2026-01-01T10:00:08.000Z","cwd":"project"}
{"type":"user","timestamp":"2026-01-01T10:00:09.000Z","cwd":"project","isSidechain":false,"message":{"role":"user","content":"Next request."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:10.000Z","cwd":"project","isSidechain":false,"message":{"id":"msg_3","model":"claude-example-1","role":"assistant","content":[{"type":"text","text":"Done."}]}}
`

const codexAdapterRollout = `
{"timestamp":"2026-01-01T11:00:01.000Z","type":"session_meta","payload":{"id":"00000000-0000-0000-0000-000000000001","cwd":"project","source":"cli"}}
{"timestamp":"2026-01-01T11:00:02.000Z","type":"turn_context","payload":{"model":"gpt-example","cwd":"project"}}
{"timestamp":"2026-01-01T11:00:03.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t2"}}
{"timestamp":"2026-01-01T11:00:04.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_1","input":"text(await tools.exec_command({cmd:\"git status --short && echo \\\"sentinel-double\\\"\",yield_time_ms:1000}));\ntext(await tools.exec_command({cmd:'echo sentinel-single',yield_time_ms:1000}));"}}
{"timestamp":"2026-01-01T11:00:05.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_1","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"{\"chunk_id\": \"1\", \"exit_code\": 0, \"output\": \"o\", \"wall_time_seconds\": 0.1}"},{"type":"input_text","text":"{\"chunk_id\": \"2\", \"exit_code\": 1, \"output\": \"o\", \"wall_time_seconds\": 0.1}"}]}}
{"timestamp":"2026-01-01T11:00:06.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_2","input":"text(await tools.exec_command({cmd:\u0060git add notes.txt && echo \"sentinel-backtick\"\u0060,yield_time_ms:1000}));"}}
{"timestamp":"2026-01-01T11:00:07.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_2","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"{\"chunk_id\": \"3\", \"exit_code\": 0, \"output\": \"o\", \"wall_time_seconds\": 0.1}"}]}}
{"timestamp":"2026-01-01T11:00:08.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_3","input":"const name='x';\ntext(await tools.exec_command({cmd:\u0060echo ${name}\u0060,yield_time_ms:1000}));"}}
{"timestamp":"2026-01-01T11:00:09.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_3","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"{\"chunk_id\": \"4\", \"exit_code\": 0, \"output\": \"o\", \"wall_time_seconds\": 0.1}"}]}}
{"timestamp":"2026-01-01T11:00:10.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_4","input":"tools.write_stdin({session_id:1,chars:\"\"});"}}
{"timestamp":"2026-01-01T11:00:11.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_4","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"{}"}]}}
{"timestamp":"2026-01-01T11:00:12.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_5","input":"text(await tools.apply_patch(\"*** Begin Patch\\n*** Update File: src/a.txt\\n@@\\n-old\\n+new\\n*** Add File: docs/b.md\\n+hello\\n*** Delete File: old.txt\\n*** End Patch\"));"}}
{"timestamp":"2026-01-01T11:00:13.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_5","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"{}"}]}}
{"timestamp":"2026-01-01T11:00:14.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"call_6","input":"text(await tools.mcp__engram__mem_search({query:\"example\",project:\"p\"}));"}}
{"timestamp":"2026-01-01T11:00:15.000Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"call_6","output":[{"type":"input_text","text":"Script completed\nWall time 0.1 seconds"},{"type":"input_text","text":"{\"content\":[]}"}]}}
{"timestamp":"2026-01-01T11:00:16.000Z","type":"response_item","payload":{"type":"function_call","name":"request_user_input","call_id":"call_7","arguments":"{\"questions\": [{\"id\": \"d1\", \"header\": \"Delivery\", \"question\": \"D1 \\u2014 Which delivery mode?\", \"options\": [{\"label\": \"A - (\\u2605) Interactive\", \"description\": \"x\"}, {\"label\": \"B - Automatic\", \"description\": \"y\"}]}]}"}}
{"timestamp":"2026-01-01T11:00:17.000Z","type":"response_item","payload":{"type":"function_call_output","call_id":"call_7","output":"{\"answers\":{\"d1\":{\"answers\":[\"A\"]}}}"}}
{"timestamp":"2026-01-01T11:00:18.000Z","type":"response_item","payload":{"type":"message","role":"assistant","id":"msg8","phase":"final_answer","content":[{"type":"output_text","text":"Round answered."}]}}
{"timestamp":"2026-01-01T11:00:19.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t18"}}
{"timestamp":"2026-01-01T11:00:20.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t19"}}
{"timestamp":"2026-01-01T11:00:21.000Z","type":"response_item","payload":{"type":"message","role":"assistant","id":"msg9","phase":"final_answer","content":[{"type":"output_text","text":"Second turn."}]}}
{"timestamp":"2026-01-01T11:00:22.000Z","type":"event_msg","payload":{"type":"task_complete","turn_id":"t21"}}
`

const grokAdapterUpdates = `
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"Please check."}}},"timestamp":1794948001,"timestamp_us":1794948001000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"run_terminal_command","rawInput":{"command":"git status --short && echo sentinel-command-text","description":"example"},"_meta":{"x.ai/tool":{"version":1,"name":"run_terminal_command","kind":"execute","namespace":"grok_build"}}}},"timestamp":1794948002,"timestamp_us":1794948002000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call_update","toolCallId":"call-1","status":"completed","rawOutput":{"type":"Terminal","command":"git status --short && echo sentinel-command-text","exit_code":0,"output":"example output","timed_out":false}}},"timestamp":1794948003,"timestamp_us":1794948003000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call","toolCallId":"call-2","title":"run_terminal_command","rawInput":{"command":"git branch -d example-branch","description":"example"},"_meta":{"x.ai/tool":{"version":1,"name":"run_terminal_command","kind":"execute","namespace":"grok_build"}}}},"timestamp":1794948004,"timestamp_us":1794948004000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call_update","toolCallId":"call-2","status":"completed","rawOutput":{"type":"Terminal","command":"git branch -d example-branch","exit_code":1,"output":"example output","timed_out":false}}},"timestamp":1794948005,"timestamp_us":1794948005000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call","toolCallId":"call-3","title":"ask_user_question","rawInput":{"questions":[{"question":"D1 — Which delivery mode?","options":[{"label":"A - (★) Interactive"},{"label":"B - Automatic"}]}]},"_meta":{"x.ai/tool":{"version":1,"name":"ask_user_question","kind":"other","namespace":"grok_build"}}}},"timestamp":1794948006,"timestamp_us":1794948006000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call_update","toolCallId":"call-3","status":"completed","rawOutput":{"UserAnswered":{"message":"User has answered your questions: \"D1\"=\"A\"","answers":{"D1":"A"}},"type":"AskUserQuestion"}}},"timestamp":1794948007,"timestamp_us":1794948007000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"tool_call","toolCallId":"call-4","title":"use_tool","rawInput":{"tool_name":"engram__mem_save","tool_input":{"title":"x"}},"_meta":{"x.ai/tool":{"version":1,"name":"use_tool","kind":"use_tool","namespace":"grok_build"}}}},"timestamp":1794948008,"timestamp_us":1794948008000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Hello there, th"}}},"timestamp":1794948009,"timestamp_us":1794948009000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"is is a message"}}},"timestamp":1794948010,"timestamp_us":1794948010000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":" split in chunk"}}},"timestamp":1794948011,"timestamp_us":1794948011000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"s."}}},"timestamp":1794948012,"timestamp_us":1794948012000000}
{"method":"_x.ai/session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"turn_completed","prompt_id":"p1","stop_reason":"end_turn","elapsed_ms":1}},"timestamp":1794948013,"timestamp_us":1794948013000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"Second prompt."}}},"timestamp":1794948014,"timestamp_us":1794948014000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Sec"}}},"timestamp":1794948015,"timestamp_us":1794948015000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"ond"}}},"timestamp":1794948016,"timestamp_us":1794948016000000}
{"method":"session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"."}}},"timestamp":1794948017,"timestamp_us":1794948017000000}
{"method":"_x.ai/session/update","params":{"sessionId":"00000000-0000-0000-0000-000000000002","update":{"sessionUpdate":"turn_completed","prompt_id":"p1","stop_reason":"end_turn","elapsed_ms":1}},"timestamp":1794948018,"timestamp_us":1794948018000000}
`

const claudeCostSession = `
{"type":"user","timestamp":"2026-01-01T10:00:01.000Z","cwd":"/repo","isSidechain":false,"message":{"role":"user","content":"Go."}}
{"type":"assistant","timestamp":"2026-01-01T10:00:02.000Z","cwd":"/repo","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"/home/u/.agents/skills/hive-rule-tests/SKILL.md"}}],"usage":{"input_tokens":100,"cache_read_input_tokens":50,"cache_creation_input_tokens":10,"output_tokens":5}}}
{"type":"assistant","timestamp":"2026-01-01T10:00:03.000Z","cwd":"/repo","isSidechain":false,"message":{"id":"msg_1","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"python3 -I /home/u/.agents/skills/flow-close/scripts/cleanup_branches.py --apply"}}],"usage":{"input_tokens":100,"cache_read_input_tokens":50,"cache_creation_input_tokens":10,"output_tokens":5}}}
{"type":"system","subtype":"compact_boundary","timestamp":"2026-01-01T10:00:04.000Z","cwd":"/repo"}
{"type":"assistant","timestamp":"2026-01-01T10:00:05.000Z","cwd":"/repo","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"t3","name":"Read","input":{"file_path":"/repo/.claude/worktrees/w/content/skills/x/SKILL.md"}}],"usage":{"input_tokens":20,"cache_read_input_tokens":300,"cache_creation_input_tokens":0,"output_tokens":5}}}
{"type":"assistant","timestamp":"2026-01-01T10:00:06.000Z","cwd":"/repo","isSidechain":false,"message":{"id":"msg_2","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"t4","name":"Read","input":{"file_path":"/repo/README.md"}}],"usage":{"input_tokens":20,"cache_read_input_tokens":300,"cache_creation_input_tokens":0,"output_tokens":5}}}
{"type":"assistant","timestamp":"2026-01-01T10:00:07.000Z","cwd":"/repo","isSidechain":true,"message":{"id":"msg_side","model":"claude-example-1","role":"assistant","content":[{"type":"tool_use","id":"t5","name":"Read","input":{"file_path":"/home/u/.agents/skills/hive-rule-tests/SKILL.md"}}],"usage":{"input_tokens":9999,"cache_read_input_tokens":0,"cache_creation_input_tokens":0}}}
`

const codexCostSession = `
{"timestamp":"2026-01-01T11:00:01.000Z","type":"session_meta","payload":{"id":"c1","cwd":"/repo","source":"cli"}}
{"timestamp":"2026-01-01T11:00:02.000Z","type":"turn_context","payload":{"model":"gpt-example","cwd":"/repo"}}
{"timestamp":"2026-01-01T11:00:03.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t1"}}
{"timestamp":"2026-01-01T11:00:04.000Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":40},"last_token_usage":{"input_tokens":100,"cached_input_tokens":40}}}}
{"timestamp":"2026-01-01T11:00:05.000Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":40},"last_token_usage":{"input_tokens":100,"cached_input_tokens":40}}}}
{"timestamp":"2026-01-01T11:00:05.500Z","type":"event_msg","payload":{"type":"token_count","info":null}}
{"timestamp":"2026-01-01T11:00:06.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c1","input":"text(await tools.exec_command({cmd:\"cat /home/u/.agents/skills/hive-rule-tests/SKILL.md\"}));"}}
{"timestamp":"2026-01-01T11:00:07.000Z","type":"compacted","payload":{}}
{"timestamp":"2026-01-01T11:00:08.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c2","input":"text(await tools.exec_command({cmd:\"python3 -I /home/u/.agents/skills/flow-close/scripts/cleanup_branches.py --apply\"}));"}}
{"timestamp":"2026-01-01T11:00:09.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c3","input":"text(await tools.exec_command({cmd:\"cat /repo/.claude/worktrees/w/content/skills/x/SKILL.md\"}));"}}
{"timestamp":"2026-01-01T11:00:10.000Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c4","input":"text(await tools.exec_command({cmd:\"cat README.md\"}));"}}
{"timestamp":"2026-01-01T11:00:10.500Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"c5","arguments":"{\"cmd\":[\"cat\",\"/home/u/.agents/skills/flow-build/SKILL.md\"]}"}}
{"timestamp":"2026-01-01T11:00:11.000Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":350,"cached_input_tokens":140},"last_token_usage":{"input_tokens":250,"cached_input_tokens":100}}}}
`

var grokCostSessions = map[string]string{
	"grok-sessions/%2Fother/child-a/usage.json": `
{"sessionId": "child-a", "session": {"modelCalls": 2, "inputTokens": 300, "cachedReadTokens": 100}}`,
	"grok-sessions/%2Frepo/parent-missing/subagents/child-a/meta.json": `
{"parent_session_id": "parent-missing", "child_session_id": "child-a"}`,
	"grok-sessions/%2Frepo/parent-missing/subagents/child-gone/meta.json": `
{"parent_session_id": "parent-missing", "child_session_id": "child-gone"}`,
	"grok-sessions/%2Frepo/parent-missing/summary.json": `
{"current_model_id":"grok-example-1"}`,
	"grok-sessions/%2Frepo/parent-missing/updates.jsonl": `
{"method":"session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"Go."}}},"timestamp":1794948001}
{"method":"session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"read_file","rawInput":{"path":"/home/u/.agents/skills/hive-rule-tests/SKILL.md"},"_meta":{"x.ai/tool":{"name":"read_file"}}}},"timestamp":1794948002}
{"method":"session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"tool_call","toolCallId":"call-2","title":"run_terminal_command","rawInput":{"command":"python3 -I /home/u/.agents/skills/flow-close/scripts/cleanup_branches.py"},"_meta":{"x.ai/tool":{"name":"run_terminal_command"}}}},"timestamp":1794948003}
{"method":"session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"tool_call","toolCallId":"call-3","title":"read_file","rawInput":{"path":"/repo/.claude/worktrees/w/content/skills/x/SKILL.md"},"_meta":{"x.ai/tool":{"name":"read_file"}}}},"timestamp":1794948004}
{"method":"session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"tool_call","toolCallId":"call-4","title":"run_terminal_command","rawInput":{"command":"sed -n 1,20p /home/u/.agents/skills/flow-close/references/branch-cleanup.md"},"_meta":{"x.ai/tool":{"name":"run_terminal_command"}}}},"timestamp":1794948005}
{"method":"session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"tool_call","toolCallId":"call-5","title":"run_terminal_command","rawInput":{"command":"cat README.md"},"_meta":{"x.ai/tool":{"name":"run_terminal_command"}}}},"timestamp":1794948006}
{"method":"_x.ai/session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"turn_completed","stop_reason":"end_turn","usage":{"modelCalls":3,"inputTokens":1000,"cachedReadTokens":400}}},"timestamp":1794948007}
{"method":"_x.ai/session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"auto_compact_completed"}},"timestamp":1794948008}
{"method":"session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"More."}}},"timestamp":1794948009}
{"method":"_x.ai/session/update","params":{"sessionId":"parent-missing","update":{"sessionUpdate":"turn_completed","stop_reason":"end_turn","usage":{"modelCalls":4,"inputTokens":2000,"cachedReadTokens":500}}},"timestamp":1794948010}
`,
	"grok-sessions/%2Frepo/parent-none/updates.jsonl": `
{"method":"session/update","params":{"sessionId":"p","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"Hi"}}},"timestamp":1794948001}
`,
	"grok-sessions/%2Frepo/parent-ok/subagents/child-a/meta.json": `
{"parent_session_id": "parent-ok", "child_session_id": "child-a"}`,
	"grok-sessions/%2Frepo/parent-ok/summary.json": `
{"current_model_id":"grok-example-1"}`,
	"grok-sessions/%2Frepo/parent-ok/updates.jsonl": `
{"method":"session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"Go."}}},"timestamp":1794948001}
{"method":"session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"read_file","rawInput":{"path":"/home/u/.agents/skills/hive-rule-tests/SKILL.md"},"_meta":{"x.ai/tool":{"name":"read_file"}}}},"timestamp":1794948002}
{"method":"session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"tool_call","toolCallId":"call-2","title":"run_terminal_command","rawInput":{"command":"python3 -I /home/u/.agents/skills/flow-close/scripts/cleanup_branches.py"},"_meta":{"x.ai/tool":{"name":"run_terminal_command"}}}},"timestamp":1794948003}
{"method":"session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"tool_call","toolCallId":"call-3","title":"read_file","rawInput":{"path":"/repo/.claude/worktrees/w/content/skills/x/SKILL.md"},"_meta":{"x.ai/tool":{"name":"read_file"}}}},"timestamp":1794948004}
{"method":"session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"tool_call","toolCallId":"call-4","title":"run_terminal_command","rawInput":{"command":"sed -n 1,20p /home/u/.agents/skills/flow-close/references/branch-cleanup.md"},"_meta":{"x.ai/tool":{"name":"run_terminal_command"}}}},"timestamp":1794948005}
{"method":"session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"tool_call","toolCallId":"call-5","title":"run_terminal_command","rawInput":{"command":"cat README.md"},"_meta":{"x.ai/tool":{"name":"run_terminal_command"}}}},"timestamp":1794948006}
{"method":"_x.ai/session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"turn_completed","stop_reason":"end_turn","usage":{"modelCalls":3,"inputTokens":1000,"cachedReadTokens":400}}},"timestamp":1794948007}
{"method":"_x.ai/session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"auto_compact_completed"}},"timestamp":1794948008}
{"method":"session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"More."}}},"timestamp":1794948009}
{"method":"_x.ai/session/update","params":{"sessionId":"parent-ok","update":{"sessionUpdate":"turn_completed","stop_reason":"end_turn","usage":{"modelCalls":4,"inputTokens":2000,"cachedReadTokens":500}}},"timestamp":1794948010}
`,
}

func TestRoundTitleLineRecognizesCurrentAndOlderTitles(t *testing.T) {
	cases := []struct {
		title string
		want  bool
	}{
		{"❓ **D8** - **¿Qué enfoque sigue el plan?**", true},
		{"❓ **Entrega** - **¿Cómo se entrega este cambio?**", true},
		{"❓ **Revisión de seguridad** - **¿Cómo se revisa la seguridad?**", true},
		{"❓ **Validación** - **¿Validas el cambio?**", true},
		{"❓ **G1 · Entrega** - **¿Cómo se entrega este cambio?**", true},
		{"❓ **G2 · Review** - **Which mechanism runs this change's code review?**", true},
		{"❓ **G1 · Delivery mode** - **How is this change delivered?**", true},
		{"❓ **G1 · Modo de entrega** - **¿Cómo se entrega este cambio?**", true},
		{"❓ **G1 · Entrega** - **Report heading**", false},
		{"❓ **Security review** - **How is security reviewed?**", true},
		{"❓ **Validation** - **Do you validate the change?**", true},
		{"D1 — Which delivery mode?", true},
		{"**Review** — Which review?", true},
		{"**Validación** — Completed", false},
		{"❓ **Entrega** - **Report heading**", false},
	}
	for _, tc := range cases {
		if got := roundTitleLine.MatchString(tc.title); got != tc.want {
			t.Errorf("roundTitleLine(%q) = %v, want %v", tc.title, got, tc.want)
		}
	}
	if !isLooseRound("❓ **Entrega** - ¿interactive o hold? ➡️ interactive: valida antes de publicar; si prefieres hold, dilo") {
		t.Error("a line that recommends with the arrow marker is a loose round")
	}
	if !isLooseRound("**G1 · Entrega** — recomiendo automatic; si prefieres hold, dilo") {
		t.Error("a gate question's ID and header that open a recommendation make a loose round")
	}
	if !isLooseRound("**G1 · Delivery mode** — I recommend automatic; or hold") {
		t.Error("the delivery template's English header opens a loose round")
	}
}

// suiteStep is one shell call of a generated session: the command, or for
// Codex the JavaScript template of its cmd, and the text its result holds.
type suiteStep struct {
	command string
	result  string
}

func claudeSuiteSession(t *testing.T, steps []suiteStep) string {
	t.Helper()
	line := func(v map[string]any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	common := map[string]any{"cwd": "/work/project", "isSidechain": false}
	with := func(v map[string]any) map[string]any {
		for k, x := range common {
			v[k] = x
		}
		return v
	}
	out := line(with(map[string]any{"type": "user", "timestamp": "2026-01-01T10:00:00.000Z", "message": map[string]any{"role": "user", "content": "Work on it."}}))
	for i, s := range steps {
		id := fmt.Sprintf("r%d", i)
		out += line(with(map[string]any{"type": "assistant", "timestamp": "2026-01-01T10:00:01.000Z", "message": map[string]any{"id": "msg_" + id, "model": "claude-example-1", "role": "assistant", "content": []any{map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": s.command}}}}}))
		out += line(with(map[string]any{"type": "user", "timestamp": "2026-01-01T10:00:02.000Z", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": s.result, "is_error": false}}}}))
	}
	return out + line(with(map[string]any{"type": "assistant", "timestamp": "2026-01-01T10:00:03.000Z", "message": map[string]any{"id": "msg_end", "model": "claude-example-1", "role": "assistant", "content": []any{map[string]any{"type": "text", "text": "Done."}}}}))
}

// codexSuiteSession writes each step as a template literal cmd, whose
// ${...} parts the audit reads as placeholders.
func codexSuiteSession(t *testing.T, steps []suiteStep) string {
	t.Helper()
	line := func(v map[string]any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	out := line(map[string]any{"timestamp": "2026-01-01T10:00:00.000Z", "type": "event_msg", "payload": map[string]any{"type": "task_started", "turn_id": "t1"}})
	out += line(map[string]any{"timestamp": "2026-01-01T10:00:00.500Z", "type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "Work on it."}}}})
	for i, s := range steps {
		id := fmt.Sprintf("call_%d", i)
		js := "const r=load('root'),t=load('tmp');text(await tools.exec_command({cmd:`" + s.command + "`,yield_time_ms:200}));"
		out += line(map[string]any{"timestamp": "2026-01-01T10:00:01.000Z", "type": "response_item", "payload": map[string]any{"type": "custom_tool_call", "name": "exec", "call_id": id, "input": js}})
		out += line(map[string]any{"timestamp": "2026-01-01T10:00:02.000Z", "type": "response_item", "payload": map[string]any{"type": "custom_tool_call_output", "call_id": id, "output": []any{map[string]any{"type": "input_text", "text": "Script completed"}, map[string]any{"type": "input_text", "text": `{"output": "` + s.result + `", "exit_code": 0}`}}}})
	}
	return out + line(map[string]any{"timestamp": "2026-01-01T10:00:03.000Z", "type": "event_msg", "payload": map[string]any{"type": "task_complete", "turn_id": "t1"}})
}

func TestSuiteCriteriaReadHelperRunsAndTemplates(t *testing.T) {
	const suite, saved = "full_suite_after_text_fix", "suite_output_without_helper"
	helper := "python3 -I /skills/hive-core/scripts/checks/run_check.py --tail 5 -- go test ./..."
	cases := []struct {
		name      string
		host      string
		criterion string
		want      string
		evidence  string
		steps     []suiteStep
	}{
		{"helper runs on an unchanged tree", "claude", suite, "fail", "after the run at line", []suiteStep{{helper, "ok"}, {helper, "ok"}}},
		{"a reused helper call is not a run", "claude", suite, "not_observed", "", []suiteStep{{helper, "ok"}, {helper, "log: /x/a.log\nreused: passed at 10:00 on this tree"}}},
		{"a fresh helper run after a reused one in the same command is a run", "claude", suite, "fail", "after the run at line", []suiteStep{
			{helper, "log: /x/a.log\nok"},
			{helper + " && " + strings.Replace(helper, "--tail 5", "--fresh --tail 5", 1), "log: /x/a.log\nreused: passed at 10:00 on this tree\nlog: /x/b.log\nok"}}},
		{"a reused line in the check's own output is not a reused result", "claude", suite, "fail", "after the run at line", []suiteStep{
			{helper, "log: /x/a.log\nok"}, {helper, "log: /x/b.log\nreused: from a test's own output\nok"}}},
		{"a helper call refused as already running is not a run", "claude", suite, "not_observed", "", []suiteStep{
			{helper, "log: /x/a.log\nok"}, {helper, "run_check: already running as pid 12; log: /x/a.log; wait for it and read that log"}}},
		{"helper runs of a bash -c script after a cd", "claude", suite, "fail", "after the run at line", []suiteStep{
			{"python3 -I /skills/hive-core/scripts/checks/run_check.py -- bash -c 'cd site && pnpm test'", "log: /x/a.log\nok"},
			{"python3 -I /skills/hive-core/scripts/checks/run_check.py -- bash -c 'cd site && pnpm test'", "log: /x/b.log\nok"}}},
		{"templates with a redirect target the audit cannot resolve", "codex", suite, "review", "write whose target is unknown", []suiteStep{
			{"cd '${r}/backend' && go test ./... > '${t}/a.log' 2>&1", "ok"},
			{"cd '${r}/backend' && go test ./... > '${t}/b.log' 2>&1", "ok"}}},
		{"templates whose folders are different expressions with the same index", "codex", suite, "review", "folder the template does not show", []suiteStep{
			{"cd '${r}/backend' && go test ./...", "ok"},
			{"cd '${other.root}/backend' && go test ./...", "ok"}}},
		{"suite output redirected to a file", "claude", saved, "fail", "without run_check.py", []suiteStep{{"go test ./... > out.log 2>&1", "ok"}}},
		{"suite output teed to a file", "claude", saved, "fail", "without run_check.py", []suiteStep{{"go test ./... 2>&1 | tee out.log", "ok"}}},
		{"suite output sent to the null device", "claude", saved, "not_observed", "", []suiteStep{{"go test ./... > /dev/null 2>&1", "ok"}}},
		{"suite output filtered by a pipe", "claude", saved, "not_observed", "", []suiteStep{{"go test ./... 2>&1 | tail -5", "ok"}}},
		{"a tee in another pipeline of the command", "claude", saved, "not_observed", "", []suiteStep{{"go test ./... && echo done | tee notes.txt", "ok"}}},
		{"suite saved through the helper", "claude", saved, "pass", "", []suiteStep{{helper, "ok"}}},
		{"template redirect target the audit cannot resolve", "codex", saved, "review", "does not show", []suiteStep{{"cd '${r}/backend' && go test ./... > '${t}/a.log' 2>&1", "ok"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			transcript := claudeSuiteSession(t, tc.steps)
			if tc.host == "codex" {
				transcript = codexSuiteSession(t, tc.steps)
			}
			got := auditStatus(t, auditTranscript(t, tc.host, auditOptions{}, transcript), tc.criterion)
			if got.Status != tc.want {
				t.Fatalf("%s = %s, want %s (evidence %v)", tc.criterion, got.Status, tc.want, got.Evidence)
			}
			if tc.evidence != "" && (len(got.Evidence) != 1 || !strings.Contains(got.Evidence[0], tc.evidence)) {
				t.Fatalf("evidence = %v, want one line holding %q", got.Evidence, tc.evidence)
			}
		})
	}
}

// grokAgentHostFiles is a Grok 2.x session as Grok 2.0.7 writes it, under a
// GROK_HOME that is the root writeFiles returns.
var grokAgentHostFiles = map[string]string{
	"agent-host/projects/Users-me-project-a/agent-transcripts/s1/s1.jsonl": `
{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>Thursday, Dec 3, 2026, 1:08 PM (UTC-6)</timestamp>\n<user_query>\nfix the login\n</user_query>"}]}}
{"role":"assistant","message":{"content":[{"type":"text","text":"Checking."},{"type":"tool_use","id":"c1","name":"Shell","input":{"command":"go test ./...","description":"tests"}},{"type":"tool_use","id":"c2","name":"Shell","input":{"command":"go vet ./..."}},{"type":"tool_use","id":"c3","name":"Shell","input":{"command":"pnpm dev"}}]}}
{"role":"assistant","message":{"content":[{"type":"tool_use","id":"c4","name":"CallDynamicTool","input":{"namespace":"engram","toolName":"mem_search","arguments":{"query":"login"}}},{"type":"tool_use","id":"c5","name":"CallDynamicTool","input":{"namespace":"cursor","toolName":"Task","arguments":{"prompt":"look"}}},{"type":"tool_use","id":"c6","name":"StrReplace","input":{"path":"/Users/me/project-a/a.go","old_string":"a","new_string":"b"}},{"type":"tool_use","id":"c7","name":"Glob","input":{"glob_pattern":"*.go","target_directory":"/Users/me/project-a"}},{"type":"tool_use","id":"c8","name":"Read","input":{"path":"/Users/me/project-a/missing.go"}}]}}
{"role":"user","message":{"content":[{"type":"text","text":"<available_subagent_types>\nexplore\n</available_subagent_types>"}]}}
{"role":"assistant","message":{"content":[{"type":"tool_use","id":"c9","name":"AskQuestion","input":{"title":"Delivery","questions":[{"id":"d1","prompt":"How?","options":[{"id":"a","label":"A - (★) Keep"},{"id":"b","label":"B - Drop"}]}]}}]}}
{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>Thursday, Dec 3, 2026, 1:30 PM (UTC-6)</timestamp>\n<user_query>\nthanks\n</user_query>"}]}}
`,
	"agent-host/projects/Users-me-project-a/agent-transcripts/s1/subagents/k1.jsonl": `
{"role":"user","message":{"content":[{"type":"text","text":"look"}]}}
{"role":"assistant","message":{"content":[{"type":"text","text":"Found it."}]}}
`,
	"agent-host/sessions/s1/meta.json":          `{"createdAtMs":1796324903824,"updatedAtMs":1796326000000,"workspacePaths":["/Users/me/project-a"]}`,
	"agent-host/sessions/s1/grok-session-model": "grok-example-2\n",
	"agent-host/sessions/s1/usage.json": `{"session":{"inputTokens":160},"turns":[` +
		`{"turnId":"t1","endedAt":"2026-12-03T19:25:00.5+00:00","inputTokens":100,"cachedReadTokens":80,"modelCalls":4},` +
		`{"turnId":"usage:k1:10:0:1","endedAt":"2026-12-03T19:20:00+00:00","inputTokens":50,"cachedReadTokens":40,"modelCalls":2},` +
		`{"turnId":"t2","endedAt":"2026-12-03T19:31:00+00:00","inputTokens":10,"cachedReadTokens":5,"modelCalls":1}]}`,
	"agent-host/sessions/k1/meta.json": `{"createdAtMs":1796325000000,"updatedAtMs":1796325600000,"workspacePaths":["/Users/me/project-a"]}`,
}

// grokAgentHostResults are the session.sqlite rows of grokAgentHostFiles.
const grokAgentHostResults = `CREATE TABLE cursorDiskKV (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB);
INSERT INTO cursorDiskKV VALUES ('agentKv:blob:1', CAST('{"role":"tool","content":[{"type":"tool-result","toolCallId":"c1","toolName":"Shell","result":"exit: 0\nok"},{"type":"tool-result","toolCallId":"c2","toolName":"Shell","result":"exit: 1 [truncated: showing last 1 KB]\nFAIL"},{"type":"tool-result","toolCallId":"c3","toolName":"Shell","result":"Background command started successfully.\n<task-id>7</task-id>"}]}' AS BLOB));
INSERT INTO cursorDiskKV VALUES ('agentKv:blob:2', CAST('{"role":"tool","content":[{"type":"tool-result","toolCallId":"c4","toolName":"CallDynamicTool","result":"{\"results\":[]}"},{"type":"tool-result","toolCallId":"c8","toolName":"Read","result":"Error: /Users/me/project-a/missing.go does not exist"},{"type":"tool-result","toolCallId":"c9","toolName":"AskQuestion","result":"User questions responses:\nQuestion d1: Selected option(s) a"}]}' AS BLOB));`

func writeGrokAgentHost(t *testing.T, withResults bool) (string, string) {
	t.Helper()
	root := writeFiles(t, grokAgentHostFiles)
	if withResults {
		bin, err := exec.LookPath("sqlite3")
		if err != nil {
			t.Skip("sqlite3 is not on PATH")
		}
		if out, err := exec.Command(bin, filepath.Join(root, "agent-host/sessions/s1/session.sqlite"), grokAgentHostResults).CombinedOutput(); err != nil {
			t.Fatalf("sqlite3: %v %s", err, out)
		}
	}
	return root, filepath.Join(root, "agent-host/projects/Users-me-project-a/agent-transcripts/s1/s1.jsonl")
}

// TestAuditGrokAgentHostRefusesASymlinkedTranscript: the audit opens a 2.x
// transcript as Grok's reader opens its sidecars, never through a symlink.
func TestAuditGrokAgentHostRefusesASymlinkedTranscript(t *testing.T) {
	root, path := writeGrokAgentHost(t, false)
	real := filepath.Join(root, "elsewhere.jsonl")
	if err := os.Rename(path, real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, path); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAuditSession(path, "grok", auditOptions{}); err == nil {
		t.Fatal("a symlinked transcript was audited")
	}
}

func TestAuditGrokAgentHostSession(t *testing.T) {
	root, path := writeGrokAgentHost(t, true)
	s, err := loadAuditSession(path, "grok", auditOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if s.Cwd != "/Users/me/project-a" || s.Model != "grok-example-2" || !s.ModelConfigured || s.Subagent || s.ResultsUnavailable != "" {
		t.Fatalf("session = cwd %q model %q configured %v subagent %v unavailable %q", s.Cwd, s.Model, s.ModelConfigured, s.Subagent, s.ResultsUnavailable)
	}
	if s.First != "2026-12-03T19:08:00.000Z" || s.Last != "2026-12-03T19:31:00.000Z" {
		t.Fatalf("times = %s .. %s", s.First, s.Last)
	}
	if len(s.Prompts) != 2 || s.Prompts[1] != "fix the login" || s.Prompts[2] != "thanks" {
		t.Fatalf("prompts = %v (the injected block opens no turn)", s.Prompts)
	}
	shells := eventsOf(s, "shell")
	if len(shells) != 3 || shells[0].Command != "go test ./..." || shells[0].Success == nil || !*shells[0].Success ||
		shells[1].Success == nil || *shells[1].Success || shells[2].Success != nil {
		t.Fatalf("shell events = %+v", shells)
	}
	byTool := map[string]traceEvent{}
	for _, e := range s.Trace.Events {
		if e.Kind != "tool_result" && e.Kind != "text" {
			byTool[e.Tool] = e
		}
	}
	if e := byTool["mem_search"]; e.Kind != "tool" || !e.Memory || string(e.Input) != `{"query":"login"}` {
		t.Fatalf("engram call = %+v", e)
	}
	if e := byTool["Task"]; e.Memory {
		t.Fatalf("cursor/Task is not memory: %+v", e)
	}
	if byTool["StrReplace"].Kind != "write" || byTool["StrReplace"].Path != "/Users/me/project-a/a.go" || byTool["Glob"].Kind != "search" {
		t.Fatalf("write and search kinds = %+v %+v", byTool["StrReplace"], byTool["Glob"])
	}
	if e := byTool["Read"]; e.Kind != "read" || e.Success == nil || *e.Success {
		t.Fatalf("failed read = %+v", e)
	}
	questions := eventsOf(s, "question")
	if len(questions) != 1 || questions[0].Success == nil || !*questions[0].Success {
		t.Fatalf("question = %+v", questions)
	}
	if text, ok := cardResult(s.Trace.Events, indexOf(s, questions[0].ID)); !ok || !strings.HasPrefix(text, "User questions responses:") {
		t.Fatalf("card result = %q %v", text, ok)
	}
	if s.Cost.UsageSource != "per_turn" || s.Cost.InputTokens != 110 || s.Cost.CachedTokens != 85 || s.Cost.ModelCalls != 5 || s.Cost.ToolCalls != 9 {
		t.Fatalf("cost = %+v (the child's folded turn is left out)", s.Cost)
	}
	if turnOf(t, s, indexOf(s, "c9")) != 1 {
		t.Fatalf("the question is in turn %d", turnOf(t, s, indexOf(s, "c9")))
	}

	child, err := loadAuditSession(filepath.Join(root, "agent-host/projects/Users-me-project-a/agent-transcripts/s1/subagents/k1.jsonl"), "grok", auditOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !child.Subagent || child.Cwd != "/Users/me/project-a" || child.First != "2026-12-03T19:10:00.000Z" || child.Last != "2026-12-03T19:20:00.000Z" || child.Cost.UsageSource != "none" {
		t.Fatalf("child = subagent %v cwd %q times %s..%s usage %s", child.Subagent, child.Cwd, child.First, child.Last, child.Cost.UsageSource)
	}
}

func TestAuditGrokAgentHostWithoutResults(t *testing.T) {
	_, path := writeGrokAgentHost(t, false)
	rep, err := auditSessionFile(path, "grok", auditOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Cwd != "/Users/me/project-a" || rep.Model != "grok-example-2" || rep.FirstTimestamp != "2026-12-03T19:08:00.000Z" {
		t.Fatalf("report = %+v", rep)
	}
	for _, c := range rep.Criteria {
		if c.Status != "not_observed" || len(c.Evidence) != 1 || !strings.Contains(c.Evidence[0], "tool results unavailable") {
			t.Fatalf("criterion %s = %s %v", c.Criterion, c.Status, c.Evidence)
		}
	}
}

func indexOf(s auditSession, id string) int {
	for i, e := range s.Trace.Events {
		if e.ID == id && e.Kind != "tool_result" {
			return i
		}
	}
	return -1
}

// TestAuditEventAndPromptTimes covers the time each loader attaches to its
// events and turn prompts: normalized to auditTimeLayout, taken from the line
// that produced the event, and absent when the transcript has none.
func TestAuditEventAndPromptTimes(t *testing.T) {
	t.Run("claude", func(t *testing.T) {
		s := loadSession(t, "claude", auditOptions{}, `
{"type":"user","message":{"role":"user","content":"Continue"},"timestamp":"2026-01-01T11:00:01+01:00","cwd":"/work/project"}
{"type":"assistant","message":{"id":"m1","role":"assistant","content":[{"type":"text","text":"Hello"}]},"timestamp":"2026-01-01T10:00:05.5Z","cwd":"/work/project"}
{"type":"assistant","message":{"id":"m2","role":"assistant","content":[{"type":"text","text":"No time"}]},"cwd":"/work/project"}
{"type":"user","message":{"role":"user","content":"Next"},"timestamp":"2026-01-01T10:01:00.000Z","cwd":"/work/project"}
`)
		if got := s.PromptTimes[1]; got != "2026-01-01T10:00:01.000Z" {
			t.Fatalf("prompt 1 time = %q, want the offset time in UTC", got)
		}
		if got := s.PromptTimes[2]; got != "2026-01-01T10:01:00.000Z" {
			t.Fatalf("prompt 2 time = %q", got)
		}
		texts := assistantTexts(s)
		if len(texts) != 2 || texts[0].Time != "2026-01-01T10:00:05.500Z" || texts[1].Time != "" {
			t.Fatalf("assistant texts = %+v", texts)
		}
	})
	t.Run("codex", func(t *testing.T) {
		s := loadSession(t, "codex", auditOptions{}, `
{"timestamp":"2026-01-01T11:00:01.000Z","type":"session_meta","payload":{"id":"x","cwd":"project","source":"cli"}}
{"timestamp":"2026-01-01T11:00:02.000Z","type":"event_msg","payload":{"type":"task_started","turn_id":"t1"}}
{"timestamp":"2026-01-01T11:00:03.000Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"do it"}]}}
{"timestamp":"2026-01-01T11:00:04.250Z","type":"response_item","payload":{"type":"message","role":"assistant","id":"a1","content":[{"type":"output_text","text":"Done"}]}}
`)
		if got := s.PromptTimes[1]; got != "2026-01-01T11:00:03.000Z" {
			t.Fatalf("prompt time = %q", got)
		}
		texts := assistantTexts(s)
		if len(texts) != 1 || texts[0].Time != "2026-01-01T11:00:04.250Z" {
			t.Fatalf("assistant texts = %+v", texts)
		}
	})
	t.Run("grok numeric epoch", func(t *testing.T) {
		s := loadSession(t, "grok", auditOptions{}, `
{"method":"session/update","params":{"update":{"sessionUpdate":"user_message_chunk","content":{"type":"text","text":"x"}}},"timestamp":1794948001.5}
{"method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Hi"}}},"timestamp":1794948002}
{"method":"session/update","params":{"update":{"sessionUpdate":"turn_completed"}}}
`)
		if got, want := s.PromptTimes[1], time.Unix(1794948001, 5e8).UTC().Format(auditTimeLayout); got != want {
			t.Fatalf("prompt time = %q, want %q", got, want)
		}
		texts := assistantTexts(s)
		if len(texts) != 1 || texts[0].Time != time.Unix(1794948002, 0).UTC().Format(auditTimeLayout) {
			t.Fatalf("assistant texts = %+v", texts)
		}
	})
	t.Run("grok agent host", func(t *testing.T) {
		_, path := writeGrokAgentHost(t, true)
		s, err := loadAuditSession(path, "grok", auditOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if s.PromptTimes[1] == "" || s.PromptTimes[1] != s.First {
			t.Fatalf("prompt 1 time = %q, first = %q", s.PromptTimes[1], s.First)
		}
		for _, e := range s.Trace.Events {
			if e.Time != "" {
				t.Fatalf("a 2.x transcript has no line times, got %q on %+v", e.Time, e)
			}
		}
	})
}

// gateTranscript builds a Claude Code transcript line by line for the gate
// tests; an empty time leaves the line without one.
type gateTranscript struct {
	b strings.Builder
	n int
}

func (g *gateTranscript) line(v map[string]any) {
	out, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	g.b.Write(out)
	g.b.WriteByte('\n')
}

func (g *gateTranscript) stamp(v map[string]any, ts string) map[string]any {
	v["cwd"], v["isSidechain"] = "/work/project", false
	if ts != "" {
		v["timestamp"] = "2026-01-01T" + ts + "Z"
	}
	return v
}

func (g *gateTranscript) user(ts, text string) *gateTranscript {
	g.line(g.stamp(map[string]any{"type": "user", "origin": map[string]any{"kind": "human"}, "message": map[string]any{"role": "user", "content": text}}, ts))
	return g
}

func (g *gateTranscript) notification(ts, text string) *gateTranscript {
	g.line(g.stamp(map[string]any{"type": "user", "origin": map[string]any{"kind": "task-notification"}, "message": map[string]any{"role": "user", "content": text}}, ts))
	return g
}

func (g *gateTranscript) text(ts, text string) *gateTranscript {
	g.n++
	g.line(g.stamp(map[string]any{"type": "assistant", "message": map[string]any{"id": fmt.Sprintf("m%d", g.n), "role": "assistant", "model": "claude-example-1", "content": []any{map[string]any{"type": "text", "text": text}}}}, ts))
	return g
}

// gateQ is one question of a card with its option labels.
func gateQ(question, header string, labels ...string) map[string]any {
	var options []any
	for _, l := range labels {
		options = append(options, map[string]any{"label": l, "description": "d"})
	}
	return map[string]any{"question": question, "header": header, "multiSelect": false, "options": options}
}

func (g *gateTranscript) card(ts, id string, questions ...map[string]any) *gateTranscript {
	g.n++
	var qs []any
	for _, q := range questions {
		qs = append(qs, q)
	}
	g.line(g.stamp(map[string]any{"type": "assistant", "message": map[string]any{"id": fmt.Sprintf("m%d", g.n), "role": "assistant", "model": "claude-example-1", "content": []any{map[string]any{"type": "tool_use", "id": id, "name": "AskUserQuestion", "input": map[string]any{"questions": qs}}}}}, ts))
	return g
}

// answer closes a card; each pair is a question and the label chosen for it.
func (g *gateTranscript) answer(ts, id string, pairs ...string) *gateTranscript {
	var parts []string
	for i := 0; i+1 < len(pairs); i += 2 {
		parts = append(parts, fmt.Sprintf("%q=%q", pairs[i], pairs[i+1]))
	}
	content := "Your questions have been answered: " + strings.Join(parts, ", ") + ". You can now continue with these answers in mind."
	g.line(g.stamp(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": content, "is_error": false}}}}, ts))
	return g
}

func (g *gateTranscript) String() string { return g.b.String() }

// wantGate checks one kind's counts, written asked/answered/recommended/stops/waits.
func wantGate(t *testing.T, got gateAnswers, kind, want string) {
	t.Helper()
	c := got[kind]
	if have := fmt.Sprintf("%d/%d/%d/%d/%d", c.Asked, c.Answered, c.Recommended, c.Stops, c.WaitsObserved); have != want {
		t.Fatalf("%s = %s, want %s (%+v)", kind, have, want, c)
	}
}

func wantWait(t *testing.T, c gateCount, total, max float64) {
	t.Helper()
	if c.WaitSeconds == nil || c.MaxWaitSeconds == nil || *c.WaitSeconds != total || *c.MaxWaitSeconds != max {
		t.Fatalf("waits = %v/%v, want %v/%v", c.WaitSeconds, c.MaxWaitSeconds, total, max)
	}
}

func gateRound(id, title string) string {
	return fmt.Sprintf("**Plan · example · 1 of 2**\n\n%s **%s** - **Which way?**\n\nSituation: a fact.\n\nA - (★) **One**: effect\n\nB - **Two**: effect\n\n➡️ A: reason", id, title)
}

func TestCloseRoundPresentation(t *testing.T) {
	const header = `{"type":"session_meta","payload":{"id":"00000000-0000-0000-0000-000000000012","cwd":"project","source":"cli"}}
{"type":"event_msg","payload":{"type":"task_started","turn_id":"t1"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Close the work."}]}}
`
	const card = `{"type":"response_item","payload":{"type":"function_call","name":"request_user_input_async","call_id":"q1","arguments":"{\"questions\":[{\"title\":\"Close · ❓ **D5** - **Remove these files?**\",\"options\":[\"A - (★) Remove\",\"B - Keep\"]}]}"}}` + "\n"
	const receipt = `{"type":"response_item","payload":{"type":"function_call_output","call_id":"q1","output":"{\"accepted\":true}"}}` + "\n"
	const timeout = `{"type":"response_item","payload":{"type":"function_call_output","call_id":"q1","output":"{\"status\":\"timeout\"}"}}` + "\n"
	const footer = "\n\n---\n**▶ D6 — Continue**\n\nA - (★) Finish closing\n\nB - Automate it"
	round := strings.Replace(gateRound("❓", "D5"), "Plan ·", "Cierre ·", 1)
	plainRound := strings.Replace(round, "❓ **D5** -", "D5 —", 1)
	plainCard := strings.Replace(card, "Close · ❓ **D5** -", "D5 —", 1)
	question := strings.Replace(plainCard, `\"title\"`, `\"header\":\"Cleanup\",\"question\"`, 1)
	statusCard := strings.Replace(strings.Replace(question, "Cleanup", "D5", 1), "D5 — **Remove these files?**", "D50 A applied.", 1)
	other := strings.Replace(round, "D5", "D50", 1)
	for _, tc := range []struct{ name, before, message, after, want string }{
		{"pending card then same decision", card + receipt, round, "", "fail"},
		{"same decision then card", "", round, card + receipt, "fail"},
		{"plain question before text", question + receipt, round, "", "fail"},
		{"plain title after text", "", round, plainCard + receipt, "fail"},
		{"plain text after card", card + receipt, plainRound, "", "fail"},
		{"plain text before card", "", plainRound, card + receipt, "fail"},
		{"different decision then card", "", other, card + receipt, "pass"},
		{"title without its own options", card + receipt, strings.Replace(other, "❓", "D5 — Completed\n\n❓", 1), "", "pass"},
		{"status in card body", statusCard + receipt, round, "", "fail"},
		{"text round competes with close footer", "", round + footer, "", "fail"},
		{"question only", "", round, "", "pass"},
		{"different ID", card + receipt, other, "", "pass"},
		{"outside close", card + receipt, gateRound("❓", "D5"), "", "pass"},
		{"self-closed card", strings.Replace(card, "_async", "", 1) + timeout, round, "", "pass"},
		{"completed close", "", "**Close · Completed**\n\nD5 A applied.\n\n**▶ Closed**", "", "not_observed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			phase := "final_answer"
			if tc.after != "" {
				phase = "commentary"
			}
			body := fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":"assistant","phase":%q,"content":[{"type":"output_text","text":%q}]}}`, phase, tc.message)
			report := auditTranscript(t, "codex", auditOptions{}, header+tc.before+body+"\n"+tc.after)
			if got := auditStatus(t, report, "round_text_and_card"); got.Status != tc.want {
				t.Fatalf("got %+v, want %s", got, tc.want)
			}
		})
	}
}

func TestAuditGateAnswers(t *testing.T) {
	t.Run("a card of two questions is one stop with one wait", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			card("11:00:10.000", "c1", gateQ("Plan · ❓ D3 - Which way?", "D3", "A - (★) One", "B - Two"), gateQ("Plan · ❓ D4 - Which size?", "D4", "A - (★) Big", "B - Small")).
			answer("11:00:40.000", "c1", "Plan · ❓ D3 - Which way?", "A - (★) One", "Plan · ❓ D4 - Which size?", "B - Small")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "decision", "2/2/1/1/1")
		wantWait(t, got["decision"], 30, 30)
		wantGate(t, got, gateAllStops, "2/2/1/1/1")
		wantGate(t, got, "other", "0/0/0/0/0")
	})
	t.Run("every kind is read from its title in English and Spanish", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue")
		titles := []struct{ kind, title string }{
			{"delivery", "Modo de entrega"}, {"review", "Revisión adversarial"}, {"security_review", "Security review"},
			{"validation", "Validación"}, {"effects", "Efectos"}, {"findings", "H1"}, {"decision", "D1"},
			{"delivery", "Delivery mode"}, {"review", "Review"},
		}
		for i, tc := range titles {
			id, q := fmt.Sprintf("c%d", i), "Plan · ❓ "+tc.title+" - Which way?"
			g.card("11:01:0"+fmt.Sprint(i)+".000", id, gateQ(q, "x", "A - (★) One", "B - Two")).answer("11:02:0"+fmt.Sprint(i)+".000", id, q, "A - (★) One")
		}
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		for kind, want := range map[string]string{"delivery": "2/2/2/2/2", "review": "2/2/2/2/2", "security_review": "1/1/1/1/1", "validation": "1/1/1/1/1", "effects": "1/1/1/1/1", "findings": "1/1/1/1/1", "decision": "1/1/1/1/1", "route": "0/0/0/0/0"} {
			wantGate(t, got, kind, want)
		}
		wantGate(t, got, gateAllStops, "9/9/9/9/9")
	})
	t.Run("the options decide only a stop with no title of its own", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue")
		cards := []struct {
			header string
			labels []string
		}{
			{"x", []string{"A - (★) interactive", "B - automatic"}},
			{"x", []string{"A - (★) Native: /code-review", "B - Other"}},
			{"x", []string{"A - (★) hive-review-security too", "B - No"}},
			{"x", []string{"A - (★) Fix it", "B - Leave it"}},
			{"D1", []string{"A - (★) interactive", "B - automatic"}},
		}
		for i, c := range cards {
			id, q := fmt.Sprintf("c%d", i), fmt.Sprintf("Question %d?", i)
			g.card("11:01:0"+fmt.Sprint(i)+".000", id, gateQ(q, c.header, c.labels...)).answer("11:02:0"+fmt.Sprint(i)+".000", id, q, c.labels[0])
		}
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		for kind, want := range map[string]string{"delivery": "1/1/1/1/1", "review": "1/1/1/1/1", "security_review": "1/1/1/1/1", "other": "1/1/1/1/1", "decision": "1/1/1/1/1"} {
			wantGate(t, got, kind, want)
		}
	})
	t.Run("a card nobody answered is asked and not answered", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			card("11:00:10.000", "c1", gateQ("Plan · ❓ D1 - Which way?", "D1", "A - (★) One", "B - Two")).
			answer("11:00:20.000", "c1", "Plan · ❓ D1 - Which way?", "something else entirely")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "decision", "1/0/0/1/1")
	})
	t.Run("text rounds are answered by the next typed message", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", gateRound("❓", "D1")).
			user("11:05:10.000", "B").
			text("11:05:20.000", "**▶ D2 — How do we continue?**\n\nA - (★) Plan it\n\nB - Leave it").
			user("11:07:20.000", "a").
			text("11:07:30.000", "Findings\n\n❓ **H1** - **Found a thing**\n\nA - Fix now\n\nB - Ticket")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "decision", "1/1/0/1/1")
		wantWait(t, got["decision"], 300, 300)
		wantGate(t, got, "route", "1/1/1/1/1")
		wantWait(t, got["route"], 120, 120)
		wantGate(t, got, "findings", "1/0/0/1/0")
		if got["findings"].WaitSeconds != nil {
			t.Fatalf("a stop nobody answered has no wait: %+v", got["findings"])
		}
		wantGate(t, got, gateAllStops, "3/2/1/3/2")
		wantWait(t, got[gateAllStops], 420, 300)
	})
	t.Run("an arrow or a question mark mark inside a paragraph opens no stop", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", "The block opens with ▶ and a title with ❓ **D1** - in prose, and A - (★) is no option.\n\nA - (★) one\n\nB - two").
			user("11:00:30.000", "A")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, gateAllStops, "0/0/0/0/0")
	})
	t.Run("a task notification is neither an answer nor a prompt", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", gateRound("❓", "D1")).
			notification("11:00:20.000", "<task-notification>done</task-notification>").
			user("11:01:10.000", "A")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "decision", "1/1/1/1/1")
		wantWait(t, got["decision"], 60, 60)
	})
	t.Run("one reply answers several questions of a message in order", func(t *testing.T) {
		round := gateRound("❓", "D3") + "\n\n---\n\n" + gateRound("❓", "D4")
		for reply, want := range map[string]string{"B, A": "2/2/1/1/1", "D3 B y D4 A": "2/2/1/1/1", "ok": "2/2/2/1/1", "B": "2/0/0/1/1", "A, then B but later": "2/0/0/1/1"} {
			g := (&gateTranscript{}).user("11:00:00.000", "Continue").text("11:00:10.000", round).user("11:00:20.000", reply)
			wantGate(t, auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers, "decision", want)
		}
	})
	t.Run("a reply that cites gate IDs answers each gate question by its ID", func(t *testing.T) {
		round := gateRound("❓", "G1 · Entrega") + "\n\n---\n\n" + gateRound("❓", "G2 · Revisión")
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").text("11:00:10.000", round).user("11:00:20.000", "G2 A y G1 B")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "delivery", "1/1/0/1/1")
		wantGate(t, got, "review", "1/1/1/1/1")
	})
	t.Run("a transcript with no times leaves the waits unobserved and null", func(t *testing.T) {
		g := (&gateTranscript{}).user("", "Continue").text("", gateRound("❓", "D1")).user("", "A")
		rep := auditTranscript(t, "claude", auditOptions{}, g.String())
		wantGate(t, rep.GateAnswers, "decision", "1/1/1/1/0")
		out, err := json.Marshal(rep.GateAnswers["decision"])
		if err != nil || !strings.Contains(string(out), `"wait_seconds":null`) || !strings.Contains(string(out), `"max_wait_seconds":null`) {
			t.Fatalf("decision = %s, %v", out, err)
		}
	})
	t.Run("a subagent transcript asks nobody", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").text("11:00:10.000", gateRound("❓", "D1"))
		s := loadSession(t, "claude", auditOptions{}, g.String())
		s.Subagent = true
		wantGate(t, gateAnswersOf(s), gateAllStops, "0/0/0/0/0")
	})
	t.Run("codex cards count with the time of the call and its output", func(t *testing.T) {
		rep := auditTranscript(t, "codex", auditOptions{}, `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000bb", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "additional_tools", "id": "at1", "role": "developer", "tools": [{"type": "namespace", "name": "functions", "tools": [{"type": "function", "name": "request_user_input"}]}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Continue"}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "function_call", "name": "request_user_input", "call_id": "q1", "arguments": "{\"questions\": [{\"id\": \"a\", \"header\": \"Delivery\", \"question\": \"How is it delivered?\", \"options\": [{\"label\": \"A - (Recommended) interactive\", \"description\": \"x\"}, {\"label\": \"B - hold\", \"description\": \"y\"}]}]}"}}
{"timestamp": "2026-01-01T11:00:38.500Z", "type": "response_item", "payload": {"type": "function_call_output", "call_id": "q1", "output": "{\"answers\": {\"a\": {\"answers\": [\"A - (Recommended) interactive\"]}}}"}}
{"timestamp": "2026-01-01T11:00:39.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
`)
		wantGate(t, rep.GateAnswers, "delivery", "1/1/1/1/1")
		wantWait(t, rep.GateAnswers["delivery"], 31.5, 31.5)
	})
}

// gateAsk is a text round of one question with its own wording.
func gateAsk(title, question string) string {
	return fmt.Sprintf("❓ **%s** - **%s**\n\nSituation: a fact.\n\nA - (★) **One**: effect\n\nB - **Two**: effect\n\n➡️ A: reason", title, question)
}

func TestAuditGateScopeAndDripMeasures(t *testing.T) {
	t.Run("the scope permission header is an effects stop in English and Spanish", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", gateAsk("G3 · Scope permission", "Do you approve this work's effects on the staging account?")).
			user("11:01:10.000", "A").
			text("11:01:20.000", gateAsk("G4 · Permiso de ámbito", "¿Apruebas los efectos de este trabajo en la cuenta de pruebas?")).
			user("11:02:20.000", "B")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "effects", "2/2/1/2/2")
		wantGate(t, got, "decision", "0/0/0/0/0")
		wantGate(t, got, gateAuthorizationLike, "0/0/0/0/0")
	})
	t.Run("a decision that opens by asking for authorization is also counted apart", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", gateAsk("D3", "¿Autorizas el acceso temporal al servidor?")).
			user("11:01:10.000", "A").
			text("11:01:20.000", gateAsk("D4", "¿Cómo administramos las direcciones autorizadas?")).
			user("11:02:20.000", "A").
			card("11:03:00.000", "c1", gateQ("Build · ❓ D5 - Do you authorize the restart? Situation: a fact.", "D5", "A - (★) Yes", "B - No")).
			answer("11:03:30.000", "c1", "Build · ❓ D5 - Do you authorize the restart? Situation: a fact.", "B - No")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "decision", "3/3/2/3/3")
		wantGate(t, got, gateAuthorizationLike, "2/2/1/2/2")
		wantWait(t, got[gateAuthorizationLike], 90, 60)
		wantGate(t, got, gateAllStops, "3/3/2/3/3")
	})
	t.Run("three turns in a row that each end in one decision are a run", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue")
		for i := 1; i <= 4; i++ {
			g.text(fmt.Sprintf("11:0%d:10.000", i), gateAsk(fmt.Sprintf("D%d", i), "Which way?")).user(fmt.Sprintf("11:0%d:40.000", i), "A")
		}
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		if c := got[gateSingleDecisionRuns]; c.Runs != 1 || c.Stops != 4 || c.WaitsObserved != 4 {
			t.Fatalf("single_decision_runs = %+v, want 1 run of 4 stops with their waits", c)
		}
		wantWait(t, got[gateSingleDecisionRuns], 120, 30)
	})
	t.Run("one-question cards in a row are a run inside one turn, and a header in either Spanish wording is an effects stop", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue")
		for i, title := range []string{"D1", "G2 · Permiso de alcance", "D3"} {
			id, q := fmt.Sprintf("c%d", i), "Build · ❓ "+title+" - Which way? Situation: a fact."
			g.card(fmt.Sprintf("11:0%d:00.000", i+1), id, gateQ(q, "x", "A - (★) One", "B - Two")).answer(fmt.Sprintf("11:0%d:30.000", i+1), id, q, "A - (★) One")
		}
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "effects", "1/1/1/1/1")
		if c := got[gateSingleDecisionRuns]; c.Runs != 1 || c.Stops != 3 {
			t.Fatalf("single_decision_runs = %+v, want 1 run of 3 stops", c)
		}
	})
	t.Run("two such turns, a round of two decisions or a turn that asks nothing make no run", func(t *testing.T) {
		two := gateAsk("D3", "Which way?") + "\n\n---\n\n" + gateAsk("D4", "Which size?")
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:01:00.000", gateAsk("D1", "Which way?")).user("11:01:30.000", "A").
			text("11:02:00.000", gateAsk("D2", "Which way?")).user("11:02:30.000", "A").
			text("11:03:00.000", two).user("11:03:30.000", "A, A").
			text("11:04:00.000", gateAsk("D5", "Which way?")).user("11:04:30.000", "A").
			text("11:05:00.000", gateAsk("D6", "Which way?")).user("11:05:30.000", "A").
			text("11:06:00.000", "Done with that part.").user("11:06:30.000", "Continue").
			text("11:07:00.000", gateAsk("D7", "Which way?")).user("11:07:30.000", "A")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		if c := got[gateSingleDecisionRuns]; c.Runs != 0 || c.Stops != 0 {
			t.Fatalf("single_decision_runs = %+v, want none", c)
		}
		wantGate(t, got, "decision", "7/7/7/6/6")
	})
	t.Run("the report prints both measures", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue")
		for i := 1; i <= 3; i++ {
			g.text(fmt.Sprintf("11:0%d:10.000", i), gateAsk(fmt.Sprintf("D%d", i), "¿Autorizas el acceso temporal?")).user(fmt.Sprintf("11:0%d:40.000", i), "A")
		}
		root := writeFiles(t, map[string]string{"s1/session.jsonl": g.String()})
		var out bytes.Buffer
		if err := auditGatesMain("claude", []string{filepath.Join(root, "s1", "session.jsonl")}, auditOptions{}, false, &out); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"authorization_like      3      3        3           3      3       90.0      30.0", "single_decision_runs: 1 run of 3 or more stops in a row that each ask one decision or scope permission · 3 stops · 90.0 s waiting"} {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("report lacks %q:\n%s", want, out.String())
			}
		}
	})
}

// call writes a call of a tool with its input and an empty result.
func (g *gateTranscript) call(ts, id, tool string, input map[string]any) *gateTranscript {
	g.n++
	g.line(g.stamp(map[string]any{"type": "assistant", "message": map[string]any{"id": fmt.Sprintf("m%d", g.n), "role": "assistant", "model": "claude-example-1", "content": []any{map[string]any{"type": "tool_use", "id": id, "name": tool, "input": input}}}}, ts))
	g.line(g.stamp(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": "ok", "is_error": false}}}}, ts))
	return g
}

// gateReasoned is a text round whose Situation opens as given.
func gateReasoned(id, situation string) string {
	return fmt.Sprintf("❓ **%s** - **Which way?**\n\nSituation: %s\n\nA - (★) **One**: effect\n\nB - **Two**: effect\n\n➡️ A: reason", id, situation)
}

func TestAuditGateAfterBuildStart(t *testing.T) {
	// want is written stops/questions/questions that name no reason.
	check := func(t *testing.T, host, transcript, want string) {
		t.Helper()
		c := auditTranscript(t, host, auditOptions{}, transcript).GateAnswers[gateAfterBuildStart]
		if have := fmt.Sprintf("%d/%d/%d", c.Stops, c.Asked, c.WithoutReason); have != want {
			t.Fatalf("%s = %s, want %s", gateAfterBuildStart, have, want)
		}
	}
	skill := func(name string) map[string]any { return map[string]any{"skill": name} }
	read := func(path string) map[string]any { return map[string]any{"file_path": path} }
	shell := func(command string) map[string]any { return map[string]any{"command": command} }
	const skills = "/home/example/.agents/skills/"

	t.Run("a question counts while build, verify or deploy is the last flow loaded", func(t *testing.T) {
		for _, tc := range []struct {
			name, prompt string
			load         func(g *gateTranscript)
			want         string
		}{
			{"no flow", "Continue", func(g *gateTranscript) {}, "0/0/0"},
			{"build", "Continue", func(g *gateTranscript) { g.call("11:00:01.000", "s1", "Skill", skill("flow-build")) }, "1/1/1"},
			{"verify", "Continue", func(g *gateTranscript) { g.call("11:00:01.000", "s1", "Skill", skill("flow-verify")) }, "1/1/1"},
			{"deploy", "Continue", func(g *gateTranscript) { g.call("11:00:01.000", "s1", "Skill", skill("flow-deploy")) }, "1/1/1"},
			{"plan", "Continue", func(g *gateTranscript) { g.call("11:00:01.000", "s1", "Skill", skill("flow-plan")) }, "0/0/0"},
			{"typed command", "<command-message>flow-build</command-message>\n<command-name>/flow-build</command-name>\n<command-args>x</command-args>", func(g *gateTranscript) {}, "1/1/1"},
			{"a skill that is no flow", "/flow-build x", func(g *gateTranscript) { g.call("11:00:01.000", "s1", "Skill", skill("git-workflow")) }, "1/1/1"},
			{"a plan after the build", "/flow-build x", func(g *gateTranscript) { g.call("11:00:01.000", "s1", "Skill", skill("flow-plan")) }, "0/0/0"},
			{"the close after the build", "/flow-build x", func(g *gateTranscript) { g.call("11:00:01.000", "s1", "Read", read(skills+"flow-close/SKILL.md")) }, "0/0/0"},
			{"a stage packet read", "Continue", func(g *gateTranscript) {
				g.call("11:00:01.000", "s1", "Read", read(skills+"flow-verify/stage-entry.md"))
			}, "1/1/1"},
			{"a shell read", "Continue", func(g *gateTranscript) {
				g.call("11:00:01.000", "s1", "Bash", shell("cat "+skills+"flow-build/SKILL.md"))
			}, "1/1/1"},
			{"a shell search", "Continue", func(g *gateTranscript) {
				g.call("11:00:01.000", "s1", "Bash", shell("rg -n stop "+skills+"flow-build/SKILL.md"))
			}, "0/0/0"},
			{"a plan that consults the deploy", "/flow-plan x", func(g *gateTranscript) {
				g.call("11:00:01.000", "s1", "Read", read(skills+"flow-deploy/SKILL.md"))
			}, "0/0/0"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				g := (&gateTranscript{}).user("11:00:00.000", tc.prompt)
				tc.load(g)
				g.text("11:00:10.000", gateRound("❓", "D1")).user("11:00:20.000", "A")
				check(t, "claude", g.String(), tc.want)
			})
		}
	})
	t.Run("a question asked before the build is not counted with one asked after", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", gateRound("❓", "D1")).user("11:00:20.000", "A").
			call("11:00:30.000", "s1", "Skill", skill("flow-build")).
			text("11:00:40.000", gateRound("❓", "D2")).user("11:00:50.000", "A")
		check(t, "claude", g.String(), "1/1/1")
	})
	t.Run("validations, findings and next-step blocks are left out", func(t *testing.T) {
		finding := "❓ **H1** - **Found a thing**\n\nA - Fix now\n\nB - Ticket"
		g := (&gateTranscript{}).user("11:00:00.000", "/flow-build x").
			text("11:00:10.000", gateRound("❓", "G3 · Validation")).user("11:00:20.000", "A").
			text("11:00:30.000", finding).user("11:00:40.000", "A").
			text("11:00:50.000", "**▶ D2 — Next step**\n\nA - (★) Close: `/flow-close`").user("11:01:00.000", "A")
		check(t, "claude", g.String(), "0/0/0")
		g.text("11:01:10.000", finding+"\n\n---\n\n"+gateRound("❓", "D3")).user("11:01:20.000", "A, A")
		check(t, "claude", g.String(), "1/1/1")
	})
	t.Run("a new request in reply to a next-step block ends the flow", func(t *testing.T) {
		nextStep := "**▶ D2 — Next step: build (recommended)**\n\n`/flow-build fix the export`\n\nA - Fix the import first"
		for _, tc := range []struct {
			name, reply string
			load        bool
			want        string
		}{
			{"a new request", "The report shows the wrong month, look at it", false, "0/0/0"},
			{"an option of the block", "A", false, "1/1/1"},
			{"an acceptance of the block", "ok", false, "1/1/1"},
			{"the command of the block", "/flow-build fix the export", false, "1/1/1"},
			{"a new request that loads a build", "The report shows the wrong month, look at it", true, "1/1/1"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				g := (&gateTranscript{}).user("11:00:00.000", "/flow-build x").
					text("11:00:10.000", nextStep).user("11:00:20.000", tc.reply)
				if tc.load {
					g.text("11:00:30.000", gateRound("❓", "D3")).user("11:00:40.000", "A").
						call("11:00:50.000", "s1", "Skill", skill("flow-build"))
				}
				g.text("11:01:00.000", gateRound("❓", "D4")).user("11:01:10.000", "A")
				check(t, "claude", g.String(), tc.want)
			})
		}
		t.Run("codex", func(t *testing.T) {
			check(t, "codex", `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000ee", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "$flow-build x"}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "a1", "content": [{"type": "output_text", "text": `+strconv.Quote(nextStep)+`}]}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t2"}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "The report shows the wrong month, look at it"}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "a2", "content": [{"type": "output_text", "text": `+strconv.Quote(gateRound("❓", "D3"))+`}]}}
`, "0/0/0")
		})
	})
	t.Run("a question names its reason where its Situation opens", func(t *testing.T) {
		for situation, want := range map[string]string{
			"Reason 4: only you can sign in there.":      "1/1/0",
			"Motivo 2: el plan no nombra este dato.":     "1/1/0",
			"**Reason 1**: no approved scope covers it.": "1/1/0",
			"a fact.":                            "1/1/1",
			"Reason 7: there is no such reason.": "1/1/1",
			"we do not know the reason 3 of them failed.": "1/1/1",
		} {
			g := (&gateTranscript{}).user("11:00:00.000", "/flow-build x").
				text("11:00:10.000", gateReasoned("D1", situation)).user("11:00:20.000", "A")
			check(t, "claude", g.String(), want)
		}
		spanish := strings.Replace(gateReasoned("D1", "Motivo 2: el plan no nombra este dato."), "Situation:", "Situación:", 1)
		check(t, "claude", (&gateTranscript{}).user("11:00:00.000", "/flow-build x").text("11:00:10.000", spanish).String(), "1/1/0")
	})
	t.Run("each question of a card names its own reason", func(t *testing.T) {
		one, two := "❓ D1 - Which way? Situation: Reason 4: only you can sign in there.", "❓ D2 - Which size? Situation: a fact."
		g := (&gateTranscript{}).user("11:00:00.000", "/flow-build x").
			card("11:00:10.000", "c1", gateQ(one, "D1", "A - (★) One", "B - Two"), gateQ(two, "D2", "A - (★) Big", "B - Small")).
			answer("11:00:40.000", "c1", one, "A - (★) One", two, "B - Small")
		check(t, "claude", g.String(), "1/2/1")
	})
	t.Run("codex", func(t *testing.T) {
		round := func(id, situation string) string { return strconv.Quote(gateReasoned(id, situation)) }
		check(t, "codex", `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000dd", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:03.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Continue"}]}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "a1", "content": [{"type": "output_text", "text": `+round("D1", "a fact.")+`}]}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t2"}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "event_msg", "payload": {"type": "item_completed", "item": {"type": "UserMessage", "content": [{"type": "text", "text": "A, with $flow-build"}, {"type": "skill", "name": "flow-build"}]}}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "a2", "content": [{"type": "output_text", "text": `+round("D2", "Motivo 4: solo tú puedes entrar.")+`}]}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t3"}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "response_item", "payload": {"type": "custom_tool_call", "name": "exec", "call_id": "x1", "input": "await tools.exec_command({cmd: \"sed -n '1,200p' /home/example/.agents/skills/flow-deploy/SKILL.md\"})"}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "a3", "content": [{"type": "output_text", "text": `+round("D3", "a fact.")+`}]}}
{"timestamp": "2026-01-01T11:00:11.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t4"}}
{"timestamp": "2026-01-01T11:00:12.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "$flow-plan the next one"}]}}
{"timestamp": "2026-01-01T11:00:13.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "a4", "content": [{"type": "output_text", "text": `+round("D4", "a fact.")+`}]}}
`, "2/2/1")
	})
}

func TestAuditGateAnswersAppearInBothViews(t *testing.T) {
	g := (&gateTranscript{}).user("11:00:00.000", "Continue").text("11:00:10.000", gateRound("❓", "D1")).user("11:00:20.000", "A")
	path := writeSession(t, "claude", g.String())
	for _, full := range []bool{false, true} {
		var out bytes.Buffer
		if err := auditSessionMain(path, "claude", auditOptions{Full: full}, &out); err != nil {
			t.Fatal(err)
		}
		var v struct {
			GateAnswers gateAnswers `json:"gate_answers"`
		}
		if err := json.Unmarshal(out.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		wantGate(t, v.GateAnswers, "decision", "1/1/1/1/1")
		wantGate(t, v.GateAnswers, gateAllStops, "1/1/1/1/1")
		if _, idle := v.GateAnswers["effects"]; idle == !full {
			t.Fatalf("full=%v: an idle kind must show only with --full", full)
		}
	}
}

func TestAuditGatesSumsSessionsWithinItsCap(t *testing.T) {
	files := map[string]string{"bad/session.jsonl.zst": "not json at all\n"}
	for i := 0; i < 200; i++ {
		g := (&gateTranscript{}).user("11:00:00.000", "/flow-build add the gate").
			text("11:00:10.000", gateRound("❓", "D1")).user("11:01:10.000", "A").
			card("11:02:00.000", "c1", gateQ("Plan · ❓ Modo de entrega - Which?", "x", "A - (★) interactive", "B - hold")).
			answer("11:02:30.000", "c1", "Plan · ❓ Modo de entrega - Which?", "B - hold")
		files[fmt.Sprintf("s%03d/session.jsonl", i)] = g.String()
	}
	root := writeFiles(t, files)
	var paths []string
	for rel := range files {
		paths = append(paths, filepath.Join(root, filepath.FromSlash(rel)))
	}
	sort.Strings(paths)
	var out bytes.Buffer
	if err := auditGatesMain("claude", paths, auditOptions{}, false, &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() > 8192 {
		t.Fatalf("default output is %d bytes, over the 8192 cap", out.Len())
	}
	rows := map[string]string{}
	for _, line := range strings.Split(out.String(), "\n") {
		if f := strings.Fields(line); len(f) == 8 {
			rows[f[0]] = strings.Join(f, " ")
		}
	}
	for kind, want := range map[string]string{
		"decision":   "decision 200 200 200 200 200 12000.0 60.0",
		"delivery":   "delivery 200 200 200 0 200 6000.0 30.0",
		gateAllStops: "all_stops 400 400 400 200 400 18000.0 60.0",

		gateAfterBuildStart: "after_build_start 400 400 400 200 400 18000.0 60.0",
	} {
		if rows[kind] != want {
			t.Fatalf("row %s = %q, want %q:\n%s", kind, rows[kind], want, out.String())
		}
	}
	if !strings.Contains(out.String(), "400 of 400 name no reason to stop") {
		t.Fatalf("output lacks the questions without a reason:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "200 of 201 sessions read · 1 skipped") {
		t.Fatalf("output lacks the skipped count:\n%s", out.String())
	}
	var full bytes.Buffer
	if err := auditGatesMain("claude", paths, auditOptions{}, true, &full); err != nil {
		t.Fatal(err)
	}
	if rows := strings.Count(full.String(), "session.jsonl"); rows != 201 {
		t.Fatalf("--full lists %d session names, want 200 rows and 1 skipped", rows)
	}
	if err := auditGatesMain("claude", nil, auditOptions{}, false, &out); err == nil {
		t.Fatal("no session path must be refused")
	}
}

// userFrom writes a user line with the given origin kind; an empty kind
// leaves the origin out, as older transcripts do.
func (g *gateTranscript) userFrom(ts, kind, text string) *gateTranscript {
	v := g.stamp(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": text}}, ts)
	if kind != "" {
		v["origin"] = map[string]any{"kind": kind}
	}
	g.line(v)
	return g
}

// tool writes a call of an ordinary tool and its result.
func (g *gateTranscript) tool(ts, id string) *gateTranscript {
	g.n++
	g.line(g.stamp(map[string]any{"type": "assistant", "message": map[string]any{"id": fmt.Sprintf("m%d", g.n), "role": "assistant", "model": "claude-example-1", "content": []any{map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": "true"}}}}}, ts))
	g.line(g.stamp(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": "ok", "is_error": false}}}}, ts))
	return g
}

func gateRoundWith(id, options string) string {
	return fmt.Sprintf("❓ **%s** - **Which way?**\n\nSituation: a fact.\n\n%s", id, options)
}

func TestAuditGateAnswersReviewFixes(t *testing.T) {
	nextStep := "---\n**▶ D2 — Next step: build (recommended)**\n\nThe fix is understood.\n\n`/flow-build fix the thing`\n\nA - Keep investigating"
	t.Run("accepting or typing the recommended next step counts as recommended", func(t *testing.T) {
		for reply, want := range map[string]string{
			"ok":                        "1/1/1/1/1",
			"dale":                      "1/1/1/1/1",
			"/flow-build fix the thing": "1/1/1/1/1",
			"<command-message>flow-build</command-message>\n<command-name>/flow-build</command-name>\n<command-args>fix it</command-args>": "1/1/1/1/1",
			"A":                         "1/1/0/1/1",
			"/flow-plan something else": "1/0/0/1/1",
		} {
			g := (&gateTranscript{}).user("11:00:00.000", "Continue").text("11:00:10.000", nextStep).user("11:00:20.000", reply)
			wantGate(t, auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers, "route", want)
		}
	})
	t.Run("a typed command of an option answers with that option", func(t *testing.T) {
		alternative := "---\n**▶ D2 — Next step: plan (recommended)**\n\n`/flow-plan add the gate`\n\nA - Build it directly: `/flow-build add the gate`"
		starred := "---\n**▶ D3 — Close (recommended)**\n\nA - (★) Close: `/flow-close`\n\nB - Fix H2 first: `/flow-build fix H2`"
		linked := "---\n**▶ D4 — Next step: plan (recommended)**\n\nSee [build](../skills/flow-build/SKILL.md).\n\n`/flow-plan add the gate`\n\nA - Keep investigating"
		for _, c := range []struct{ block, reply, want string }{
			{alternative, "/flow-build add the gate", "1/1/0/1/1"},
			{alternative, "/flow-plan add the gate", "1/1/1/1/1"},
			{starred, "/flow-build fix H2", "1/1/0/1/1"},
			{starred, "/flow-close", "1/1/1/1/1"},
			{linked, "/flow-build add the gate", "1/0/0/1/1"},
			{"---\n**▶ D5 — Next step: build (recommended)**\n\n`/flow-build add the gate`\n\nA - Build only the API: `/flow-build add the gate API`", "/flow-build add the gate", "1/1/1/1/1"},
			{"---\n**▶ D6 — Next step: build (recommended)**\n\n`/flow-build add the gate`\n\nA - Build only the API: `/flow-build add the gate API`", "/flow-build add the gate API", "1/1/0/1/1"},
			{"---\n**▶ D7 — Next step**\n\nA - (★) Fix H1: `/flow-build fix H1`\n\nB - Fix H2: `/flow-build fix H2`", "/flow-build fix H2", "1/1/0/1/1"},
			{"---\n**▶ D8 — Next step**\n\nA - (★) Fix H1: `/flow-build fix H1`\n\nB - Fix H2: `/flow-build fix H2`", "<command-message>flow-build</command-message>\n<command-name>/flow-build</command-name>\n<command-args>fix H1</command-args>", "1/1/1/1/1"},
			{"---\n**▶ D9 — Next step: plan (recommended)**\n\n**/flow-plan add the gate**\n\nA - Keep investigating", "/flow-plan add the gate", "1/1/1/1/1"},
		} {
			g := (&gateTranscript{}).user("11:00:00.000", "Continue").text("11:00:10.000", c.block).user("11:00:20.000", c.reply)
			wantGate(t, auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers, "route", c.want)
		}
	})
	t.Run("a message another party wrote is not the answer", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", gateRound("❓", "D1")).
			userFrom("11:00:20.000", "peer", "A").
			userFrom("11:00:30.000", "coordinator", "A").
			userFrom("11:00:40.000", "", "<task-notification>done</task-notification>").
			userFrom("11:01:10.000", "", "A")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "decision", "1/1/1/1/1")
		wantWait(t, got["decision"], 60, 60)
	})
	t.Run("letters with an ID answer the block of that ID", func(t *testing.T) {
		round := gateRoundWith("D1", "A - (★) **One**: e\n\nB - **Two**: e") + "\n\n---\n\n" + gateRoundWith("D2", "A - **One**: e\n\nB - (★) **Two**: e")
		for reply, want := range map[string]string{"D2 B, D1 A": "2/2/2/1/1", "D1 A": "2/1/1/1/1", "D2 A": "2/1/0/1/1", "B, A": "2/2/0/1/1", "A, B": "2/2/2/1/1"} {
			g := (&gateTranscript{}).user("11:00:00.000", "Continue").text("11:00:10.000", round).user("11:00:20.000", reply)
			wantGate(t, auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers, "decision", want)
		}
	})
	t.Run("a question the turn goes on after is no stop", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", gateRound("❓", "D1")).
			tool("11:00:12.000", "t1").
			text("11:00:14.000", "Done.").
			user("11:00:30.000", "A")
		wantGate(t, auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers, gateAllStops, "0/0/0/0/0")
	})
	t.Run("a title with a hyphen inside keeps its whole name", func(t *testing.T) {
		g := (&gateTranscript{}).user("11:00:00.000", "Continue").
			text("11:00:10.000", "❓ **Pre-merge validation** — **Ok?**\n\nA - (★) **Yes**: e\n\nB - **No**: e").
			user("11:00:20.000", "A")
		got := auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers
		wantGate(t, got, "validation", "1/1/1/1/1")
		wantGate(t, got, "other", "0/0/0/0/0")
	})
	t.Run("a next-step block that asks nothing is no stop", func(t *testing.T) {
		for _, closed := range []string{"Report.\n\n---\n**▶ Closed**", "Report.\n\n---\n**▶ D5 — Closed**\n\nNothing pending."} {
			g := (&gateTranscript{}).user("11:00:00.000", "Continue").text("11:00:10.000", closed).user("11:00:20.000", "ok")
			wantGate(t, auditTranscript(t, "claude", auditOptions{}, g.String()).GateAnswers, gateAllStops, "0/0/0/0/0")
		}
	})
	t.Run("a codex round followed by an async card is still a stop", func(t *testing.T) {
		rep := auditTranscript(t, "codex", auditOptions{}, `
{"timestamp": "2026-01-01T11:00:01.000Z", "type": "session_meta", "payload": {"id": "00000000-0000-0000-0000-0000000000cc", "cwd": "project", "source": "cli"}}
{"timestamp": "2026-01-01T11:00:02.000Z", "type": "turn_context", "payload": {"model": "gpt-example", "cwd": "project", "collaboration_mode": {"mode": "default"}}}
{"timestamp": "2026-01-01T11:00:04.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:05.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "Continue"}]}}
{"timestamp": "2026-01-01T11:00:06.000Z", "type": "response_item", "payload": {"type": "message", "role": "assistant", "id": "a1", "content": [{"type": "output_text", "text": "❓ **D1** - **Which way?**\n\nA - (★) **One**: e\n\nB - **Two**: e"}]}}
{"timestamp": "2026-01-01T11:00:07.000Z", "type": "response_item", "payload": {"type": "function_call", "name": "request_user_input_async", "call_id": "q1", "arguments": "{\"questions\": [{\"id\": \"a\", \"header\": \"D1\", \"question\": \"Which way?\", \"options\": [\"One\", \"Two\"]}]}"}}
{"timestamp": "2026-01-01T11:00:08.000Z", "type": "response_item", "payload": {"type": "function_call_output", "call_id": "q1", "output": "{\"status\": \"queued\"}"}}
{"timestamp": "2026-01-01T11:00:09.000Z", "type": "event_msg", "payload": {"type": "task_complete", "turn_id": "t1"}}
{"timestamp": "2026-01-01T11:00:10.000Z", "type": "event_msg", "payload": {"type": "task_started", "turn_id": "t2"}}
{"timestamp": "2026-01-01T11:00:36.000Z", "type": "response_item", "payload": {"type": "message", "role": "user", "content": [{"type": "input_text", "text": "A"}]}}
`)
		wantGate(t, rep.GateAnswers, "decision", "1/1/1/1/1")
	})
	t.Run("a grok card answer is not observed instead of zero", func(t *testing.T) {
		_, path := writeGrokAgentHost(t, true)
		s, err := loadAuditSession(path, "grok", auditOptions{})
		if err != nil {
			t.Fatal(err)
		}
		got := gateAnswersOf(s)
		if got[gateAllStops].Asked == 0 || got[gateAllStops].AnswersUnread != got[gateAllStops].Asked || got[gateAllStops].Answered != 0 {
			t.Fatalf("all_stops = %+v, want every question's answer unread", got[gateAllStops])
		}
		var row bytes.Buffer
		gateRow(&row, "x", got[gateAllStops])
		if !strings.Contains(row.String(), "0+?") {
			t.Fatalf("row = %q", row.String())
		}
	})
}

// The idle-turn transcripts: one JSON line per helper, numbered from 1.
const idleTail = `"timestamp": "2026-01-01T11:00:01.000Z", "cwd": "/work/project", "isSidechain": false`

func idleLines(lines ...string) string { return "\n" + strings.Join(lines, "\n") + "\n" }

func idlePrompt(text string) string {
	return `{"type": "user", "message": {"role": "user", "content": ` + strconv.Quote(text) + `}, ` + idleTail + `}`
}

func idleLaunch(tool, input, id string) string {
	return `{"type": "assistant", "message": {"id": "m_` + id + `", "model": "claude-example-1", "role": "assistant", "content": [{"type": "tool_use", "id": "` + id + `", "name": "` + tool + `", "input": ` + input + `}]}, ` + idleTail + `}`
}

func idleResult(id, text string) string {
	return `{"type": "user", "message": {"role": "user", "content": [{"type": "tool_result", "tool_use_id": "` + id + `", "content": ` + strconv.Quote(text) + `, "is_error": false}]}, ` + idleTail + `}`
}

func idleText(id, text string) string {
	return `{"type": "assistant", "message": {"id": "` + id + `", "model": "claude-example-1", "role": "assistant", "content": [{"type": "text", "text": ` + strconv.Quote(text) + `}]}, ` + idleTail + `}`
}

func idleNotificationText(toolUseID string) string {
	return "<task-notification>\n<task-id>t1</task-id>\n<tool-use-id>" + toolUseID + "</tool-use-id>\n<status>completed</status>\n</task-notification>"
}

// idleNotification is a notification that opens its own turn.
func idleNotification(toolUseID string) string {
	return `{"type": "user", "origin": {"kind": "task-notification"}, "message": {"role": "user", "content": ` + strconv.Quote(idleNotificationText(toolUseID)) + `}, ` + idleTail + `}`
}

// idleAttachment is a notification that arrives in the middle of a turn.
func idleAttachment(toolUseID string) string {
	return `{"type": "attachment", "attachment": {"type": "queued_command", "commandMode": "task-notification", "prompt": ` + strconv.Quote(idleNotificationText(toolUseID)) + `}, ` + idleTail + `}`
}
