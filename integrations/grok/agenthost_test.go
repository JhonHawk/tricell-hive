package grok

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testSession = "11111111-aaaa-4bbb-8ccc-000000000001"
	testChild   = "22222222-aaaa-4bbb-8ccc-000000000002"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// agentHostFixture writes a synthetic 2.x session under a fresh GROK_HOME and
// returns the home and the main transcript's path.
func agentHostFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	tdir := filepath.Join(home, "agent-host", "projects", "Users-me-project-a", "agent-transcripts", testSession)
	transcript := filepath.Join(tdir, testSession+".jsonl")
	writeFile(t, transcript, strings.Join([]string{
		`{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>Thursday, Dec 3, 2026, 1:08 PM (UTC-6)</timestamp>\n<user_query>\nfix the login\n</user_query>"}]}}`,
		`{"role":"assistant","message":{"content":[{"type":"text","text":"Reading."},{"type":"tool_use","id":"call-1","name":"Shell","input":{"command":"go test ./..."}}]}}`,
		`{"role":"user","message":{"content":[{"type":"text","text":"<available_subagent_types>\nexplore\n</available_subagent_types>"}]}}`,
		`{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>Thursday, Dec 3, 2026, 1:20 PM (UTC-6)</timestamp>\n<user_query>\nPerform any necessary follow-up actions in response to the subagent.\n</user_query>"}]}}`,
	}, "\n")+"\n")
	writeFile(t, filepath.Join(tdir, "subagents", testChild+".jsonl"), `{"role":"user","message":{"content":[{"type":"text","text":"task"}]}}`+"\n")
	sdir := filepath.Join(home, "agent-host", "sessions", testSession)
	writeFile(t, filepath.Join(sdir, "meta.json"), `{"sessionId":"`+testSession+`","createdAtMs":1796324903824,"updatedAtMs":1796365694121,"workspacePaths":["/Users/me/project-a"]}`)
	writeFile(t, filepath.Join(sdir, "grok-session-model"), "grok-4.7\n")
	writeFile(t, filepath.Join(sdir, "usage.json"), `{"session":{"inputTokens":30,"outputTokens":6,"totalTokens":36,"primaryModelId":"grok-4.7"},"turns":[`+
		`{"turnId":"turn-1","endedAt":"2026-12-03T19:13:00.411738+00:00","inputTokens":20,"outputTokens":4,"primaryModelId":"grok-4.7"},`+
		`{"turnId":"usage:`+testChild+`:4595:0:1796334873006","endedAt":"2026-12-03T19:15:00+00:00","inputTokens":10,"outputTokens":2}]}`)
	writeFile(t, filepath.Join(home, "logs", "unified.jsonl"), strings.Join([]string{
		`{"ts":"2026-12-03T19:08:35.674Z","sid":"` + testSession + `","msg":"agent-host live turn started","ctx":{"turn_id":"turn-1","is_wake":false}}`,
		`{"ts":"2026-12-03T19:09:00.000Z","sid":"33333333-other","msg":"agent-host live turn started","ctx":{"turn_id":"other","is_wake":false}}`,
		`{"ts":"2026-12-03T19:10:00.000Z","sid":"` + testSession + `","msg":"turn.complete","ctx":{}}`,
		`{"ts":"2026-12-03T19:20:01.000Z","sid":"` + testSession + `","msg":"agent-host live turn started","ctx":{"turn_id":"turn-2","is_wake":true}}`,
	}, "\n")+"\n")
	return home, transcript
}

func TestParseAgentHostPath(t *testing.T) {
	base := filepath.Join("/Users/me/.grok", "agent-host", "projects", "slug", "agent-transcripts", testSession)
	cases := []struct {
		path  string
		ok    bool
		child string
	}{
		{filepath.Join(base, testSession+".jsonl"), true, ""},
		{filepath.Join(base, "subagents", testChild+".jsonl"), true, testChild},
		{filepath.Join(base, "subagents", testChild, testChild+".jsonl"), true, testChild},
		{filepath.Join(base, "other.jsonl"), false, ""},
		{filepath.Join(base, "subagents", testChild, "other.jsonl"), false, ""},
		{filepath.Join("/Users/me/.grok", "sessions", "enc", testSession, "updates.jsonl"), false, ""},
		{filepath.Join("/Users/me/.grok", "agent-host", "projects", "slug", "agent-transcripts", "-bad", "-bad.jsonl"), false, ""},
	}
	for _, c := range cases {
		p, ok := ParseAgentHostPath(c.path)
		if ok != c.ok {
			t.Errorf("%s: ok %v, want %v", c.path, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if p.Home != "/Users/me/.grok" || p.Session != testSession || p.Child != c.child {
			t.Errorf("%s: got %+v", c.path, p)
		}
	}
}

func TestReadAgentHostSession(t *testing.T) {
	home, transcript := agentHostFixture(t)
	p, ok := ParseAgentHostPath(transcript)
	if !ok || p.Home != home {
		t.Fatalf("path %+v %v", p, ok)
	}
	b, err := os.ReadFile(transcript)
	if err != nil {
		t.Fatal(err)
	}
	var prompts []Prompt
	var calls []ToolUse
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		r, err := DecodeRecord([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		if pr, ok := UserPrompt(r); ok {
			prompts = append(prompts, pr)
		}
		calls = append(calls, r.ToolUses...)
	}
	if len(prompts) != 2 {
		t.Fatalf("prompts: %+v (the injected block opens no turn)", prompts)
	}
	if want := time.Date(2026, 12, 3, 19, 8, 0, 0, time.UTC); !prompts[0].Time.Equal(want) || prompts[0].Query != "fix the login" || prompts[0].Wake {
		t.Fatalf("first prompt: %+v", prompts[0])
	}
	if !prompts[1].Wake {
		t.Fatalf("second prompt is a wake turn: %+v", prompts[1])
	}
	if len(calls) != 1 || calls[0].ID != "call-1" || calls[0].Name != "Shell" {
		t.Fatalf("calls: %+v", calls)
	}
	meta, err := ReadMeta(p.SessionDir())
	if err != nil || len(meta.WorkspacePaths) != 1 || meta.WorkspacePaths[0] != "/Users/me/project-a" || meta.Updated.UnixMilli() != 1796365694121 {
		t.Fatalf("meta: %+v %v", meta, err)
	}
	if model, err := ReadModel(p.SessionDir()); err != nil || model != "grok-4.7" {
		t.Fatalf("model: %q %v", model, err)
	}
	usage, err := ReadUsage(p.SessionDir())
	if err != nil || len(usage.Turns) != 2 || usage.Turns[0].Child != "" || usage.Turns[1].Child != testChild || usage.Turns[0].Tokens.Input != 20 {
		t.Fatalf("usage: %+v %v", usage, err)
	}
	if want := time.Date(2026, 12, 3, 19, 13, 0, 411738000, time.UTC); !usage.Turns[0].Ended.Equal(want) {
		t.Fatalf("turn end: %v", usage.Turns[0].Ended)
	}
	turns, err := TurnStarts(home, testSession)
	if err != nil || len(turns) != 2 || turns[0].TurnID != "turn-1" || turns[0].Wake || !turns[1].Wake {
		t.Fatalf("turn starts: %+v %v", turns, err)
	}
}

func TestParsePromptTime(t *testing.T) {
	cases := map[string]time.Time{
		"Thursday, Dec 3, 2026, 1:08 PM (UTC-6)":  time.Date(2026, 12, 3, 19, 8, 0, 0, time.UTC),
		"Friday, Dec 4, 2026, 12:22 AM (UTC-6)":   time.Date(2026, 12, 4, 6, 22, 0, 0, time.UTC),
		"Friday, Dec 4, 2026, 9:05 AM (UTC+5:30)": time.Date(2026, 12, 4, 3, 35, 0, 0, time.UTC),
		"Friday, Dec 4, 2026, 9:05 AM (UTC)":      time.Date(2026, 12, 4, 9, 5, 0, 0, time.UTC),
		"Friday, Dec 4, 2026, 9:05 AM":            {},
		"Friday, Dec 4, 2026, 25:05 AM (UTC-6)":   {},
		"Friday, Dec 4, 2026, 9:05 AM (UTC-99)":   {},
		"yesterday (UTC-6)":                       {},
	}
	for in, want := range cases {
		if got := ParsePromptTime(in); !got.Equal(want) {
			t.Errorf("%q: got %v, want %v", in, got, want)
		}
	}
}

func TestSidecarRefusesSymlink(t *testing.T) {
	home, transcript := agentHostFixture(t)
	p, _ := ParseAgentHostPath(transcript)
	target := filepath.Join(home, "elsewhere.json")
	writeFile(t, target, `{"workspacePaths":["/elsewhere"]}`)
	meta := filepath.Join(p.SessionDir(), "meta.json")
	if err := os.Remove(meta); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, meta); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadMeta(p.SessionDir()); err == nil {
		t.Fatal("a symlinked meta.json was read")
	}
}

func TestToolResults(t *testing.T) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 is not on PATH")
	}
	home, transcript := agentHostFixture(t)
	p, _ := ParseAgentHostPath(transcript)
	db := filepath.Join(p.SessionDir(), "session.sqlite")
	setup := `CREATE TABLE cursorDiskKV (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB);` +
		`INSERT INTO cursorDiskKV VALUES ('agentKv:blob:a', CAST('{"role":"tool","content":[{"type":"tool-result","toolCallId":"call-1","toolName":"Shell","result":"exit: 0\nok"}]}' AS BLOB));` +
		`INSERT INTO cursorDiskKV VALUES ('agentKv:blob:b', CAST('{"role":"tool","content":[{"type":"tool-result","toolCallId":"call-2","toolName":"CallDynamicTool","result":{"project":"project-a"}}]}' AS BLOB));` +
		`INSERT INTO cursorDiskKV VALUES ('agentKv:blob:c', CAST('{"role":"assistant","content":[]}' AS BLOB));` +
		`INSERT INTO cursorDiskKV VALUES ('agentKv:blob:d', X'00FF10');` +
		`INSERT INTO cursorDiskKV VALUES ('other:key', CAST('{"role":"tool","content":[{"type":"tool-result","toolCallId":"call-3","toolName":"Read","result":"x"}]}' AS BLOB));`
	if out, err := exec.Command(bin, db, setup).CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 setup: %v %s", err, out)
	}
	results, err := ToolResults(context.Background(), p.SessionDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || results["call-1"].Text != "exit: 0\nok" || results["call-1"].Name != "Shell" || results["call-2"].Text != `{"project":"project-a"}` {
		t.Fatalf("results: %+v", results)
	}

	t.Run("closed WAL database", func(t *testing.T) {
		// Grok's database is in WAL mode; once its session closes, no -wal or
		// -shm file is left, and a -readonly open then fails (SQLITE_CANTOPEN).
		if out, err := exec.Command(bin, db, "PRAGMA journal_mode=WAL;").CombinedOutput(); err != nil {
			t.Fatalf("sqlite3 wal: %v %s", err, out)
		}
		for _, suffix := range []string{"-wal", "-shm"} {
			if _, err := os.Lstat(db + suffix); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("%s left behind: %v", suffix, err)
			}
		}
		got, err := ToolResults(context.Background(), p.SessionDir())
		if err != nil || len(got) != 2 {
			t.Fatalf("got %d results, %v", len(got), err)
		}
		// The immutable open names the file as a URI: a folder name with URI
		// characters still reaches the same file.
		odd := filepath.Join(home, "a?b%3F#c")
		if err := os.Mkdir(odd, 0o700); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(db)
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(odd, "session.sqlite"), string(data))
		if got, err := ToolResults(context.Background(), odd); err != nil || len(got) != 2 {
			t.Fatalf("folder with URI characters: got %d results, %v", len(got), err)
		}
	})
	t.Run("without sqlite3", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, err := ToolResults(context.Background(), p.SessionDir()); !errors.Is(err, ErrResultsUnavailable) {
			t.Fatalf("got %v, want unavailable", err)
		}
	})
	t.Run("symlinked wal file", func(t *testing.T) {
		wal := db + "-wal"
		if err := os.Symlink(filepath.Join(home, "elsewhere"), wal); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(wal)
		if _, err := ToolResults(context.Background(), p.SessionDir()); !errors.Is(err, ErrResultsUnavailable) {
			t.Fatalf("got %v, want unavailable", err)
		}
	})
	t.Run("symlinked database", func(t *testing.T) {
		dir := filepath.Join(home, "agent-host", "sessions", testChild)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(db, filepath.Join(dir, "session.sqlite")); err != nil {
			t.Fatal(err)
		}
		if _, err := ToolResults(context.Background(), dir); !errors.Is(err, ErrResultsUnavailable) {
			t.Fatalf("got %v, want unavailable", err)
		}
	})
}

func TestOpenOwnedRefusesSymlinkedTranscript(t *testing.T) {
	home, transcript := agentHostFixture(t)
	link := filepath.Join(filepath.Dir(transcript), "subagents", testChild+"-link.jsonl")
	if err := os.Symlink(transcript, link); err != nil {
		t.Fatal(err)
	}
	if f, _, err := OpenOwned(link); err == nil {
		f.Close()
		t.Fatal("a symlinked transcript was opened")
	}
	if f, _, err := OpenOwned(filepath.Join(home, "agent-host")); err == nil {
		f.Close()
		t.Fatal("a folder was opened as a session file")
	}
}

func TestParseAgentHostPathRelative(t *testing.T) {
	home, transcript := agentHostFixture(t)
	t.Chdir(home)
	rel, err := filepath.Rel(home, transcript)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := ParseAgentHostPath(rel)
	if !ok || p.Session != testSession {
		t.Fatalf("relative path: %+v %v", p, ok)
	}
}

func TestTurnStartsRejectsInvalidID(t *testing.T) {
	home, _ := agentHostFixture(t)
	if _, err := TurnStarts(home, "../x"); err == nil {
		t.Fatal("an invalid session ID was accepted")
	}
}

func TestReadLineDropsALongLine(t *testing.T) {
	br := bufio.NewReaderSize(strings.NewReader("short\n"+strings.Repeat("x", 100)+"\nnext"), 16)
	var got []string
	var longs []bool
	for {
		line, long, err := ReadLine(br, 32)
		got, longs = append(got, string(line)), append(longs, long)
		if err != nil {
			if err != io.EOF {
				t.Fatal(err)
			}
			break
		}
	}
	if strings.Join(got, "|") != "short\n||next" || longs[0] || !longs[1] || longs[2] {
		t.Fatalf("lines %q long %v", got, longs)
	}
}

// TestToolResultsStreamsAndCapsTheOutput: a result larger than a pipe buffer
// still decodes, and an output over the limit reports results unavailable.
func TestToolResultsStreamsAndCapsTheOutput(t *testing.T) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 is not on PATH")
	}
	_, transcript := agentHostFixture(t)
	p, _ := ParseAgentHostPath(transcript)
	db := filepath.Join(p.SessionDir(), "session.sqlite")
	big := strings.Repeat("y", 300_000)
	setup := `CREATE TABLE cursorDiskKV (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB);` +
		`INSERT INTO cursorDiskKV VALUES ('agentKv:blob:a', CAST('{"role":"tool","content":[{"type":"tool-result","toolCallId":"call-1","toolName":"Read","result":"` + big + `"}]}' AS BLOB));`
	if out, err := exec.Command(bin, db, setup).CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 setup: %v %s", err, out)
	}
	got, err := ToolResults(context.Background(), p.SessionDir())
	if err != nil || got["call-1"].Text != big {
		t.Fatalf("large result: %d results, %v", len(got), err)
	}
	defer func(limit int64) { resultsLimit = limit }(resultsLimit)
	resultsLimit = 100_000
	if _, err := ToolResults(context.Background(), p.SessionDir()); !errors.Is(err, ErrResultsUnavailable) || !strings.Contains(err.Error(), "over") {
		t.Fatalf("got %v, want unavailable over the limit", err)
	}
}
