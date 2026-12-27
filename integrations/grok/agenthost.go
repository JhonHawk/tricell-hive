package grok

// agenthost.go reads the sessions Grok Build 2.x writes under
// <GROK_HOME>/agent-host: the transcript JSONL, the sidecar files of
// agent-host/sessions/<id>, the tool results kept in that folder's
// session.sqlite and the turn events of <GROK_HOME>/logs/unified.jsonl. The
// formats are observed on Grok 2.0.7 (channel unified, 2026-12-04), not
// documented. Grok 1.0.x sessions (sessions/<enc>/<id>/updates.jsonl) are read
// elsewhere.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var agentHostID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// ValidSessionID reports whether id has the shape of a Grok session ID, so it
// can name a file without leaving its folder.
func ValidSessionID(id string) bool {
	return agentHostID.MatchString(id) && id != "." && id != ".."
}

// AgentHostPath locates a Grok 2.x transcript: the folder that holds
// agent-host (GROK_HOME), the main session's ID and, for a subagent's
// transcript, the child's ID.
type AgentHostPath struct {
	Home    string
	Session string
	Child   string
}

// ID is the session whose sidecar files describe the transcript.
func (p AgentHostPath) ID() string {
	if p.Child != "" {
		return p.Child
	}
	return p.Session
}

// SessionDir is the folder of the transcript's sidecar files.
func (p AgentHostPath) SessionDir() string {
	return filepath.Join(p.Home, "agent-host", "sessions", p.ID())
}

// ParseAgentHostPath recognises the three transcript paths Grok 2.0.7 writes:
// agent-transcripts/<id>/<id>.jsonl, …/<id>/subagents/<child>.jsonl and
// …/<id>/subagents/<child>/<child>.jsonl, each under
// <home>/agent-host/projects/<slug>/.
func ParseAgentHostPath(path string) (AgentHostPath, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return AgentHostPath{}, false
	}
	parts := strings.Split(abs, string(filepath.Separator))
	at := -1
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] == "agent-host" {
			at = i
			break
		}
	}
	if at < 1 || len(parts) < at+6 || parts[at+1] != "projects" || parts[at+3] != "agent-transcripts" {
		return AgentHostPath{}, false
	}
	p := AgentHostPath{Home: strings.Join(parts[:at], string(filepath.Separator)), Session: parts[at+4]}
	if p.Home == "" {
		p.Home = string(filepath.Separator)
	}
	rest := parts[at+5:]
	switch {
	case len(rest) == 1 && rest[0] == p.Session+".jsonl":
	case len(rest) == 2 && rest[0] == "subagents" && strings.HasSuffix(rest[1], ".jsonl"):
		p.Child = strings.TrimSuffix(rest[1], ".jsonl")
	case len(rest) == 3 && rest[0] == "subagents" && rest[2] == rest[1]+".jsonl":
		p.Child = rest[1]
	default:
		return AgentHostPath{}, false
	}
	if !ValidSessionID(p.Session) || (p.Child != "" && !ValidSessionID(p.Child)) {
		return AgentHostPath{}, false
	}
	return p, true
}

// OpenOwned opens path for reading without following a symlink, and only when
// it is a regular file owned by the current user.
func OpenOwned(path string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || !ownedByCurrentUser(st) {
		f.Close()
		return nil, nil, fmt.Errorf("unsafe session file %s", filepath.Base(path))
	}
	return f, st, nil
}

func ownedByCurrentUser(st os.FileInfo) bool {
	stat, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid()
}

func readOwned(path string, limit int64) ([]byte, error) {
	f, _, err := OpenOwned(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

// --- transcript ---

// Record is one line of a 2.x transcript.
type Record struct {
	Role     string
	Texts    []string
	ToolUses []ToolUse
}

// ToolUse is a tool call of an assistant record.
type ToolUse struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// DecodeRecord parses one transcript line.
func DecodeRecord(line []byte) (Record, error) {
	var raw struct {
		Role    string `json:"role"`
		Message struct {
			Content []struct {
				Type  string          `json:"type"`
				Text  string          `json:"text"`
				ID    string          `json:"id"`
				Name  string          `json:"name"`
				Input json.RawMessage `json:"input"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(line, &raw); err != nil {
		return Record{}, err
	}
	if raw.Role == "" {
		return Record{}, errors.New("transcript record without a role")
	}
	r := Record{Role: raw.Role}
	for _, c := range raw.Message.Content {
		switch c.Type {
		case "text":
			r.Texts = append(r.Texts, c.Text)
		case "tool_use":
			r.ToolUses = append(r.ToolUses, ToolUse{ID: c.ID, Name: c.Name, Input: c.Input})
		}
	}
	return r, nil
}

// Prompt is what a user record says a person or Grok sent: the time in its
// <timestamp> tag, zero when missing or malformed, and its <user_query>.
type Prompt struct {
	Time  time.Time
	Query string
	Wake  bool
}

var (
	promptTimestamp = regexp.MustCompile(`(?s)<timestamp>(.*?)</timestamp>`)
	promptQuery     = regexp.MustCompile(`(?s)<user_query>\s*(.*?)\s*</user_query>`)
	promptOffset    = regexp.MustCompile(`^(.*?)\s*\(UTC(?:([+-])(\d{1,2})(?::(\d{2}))?)?\)$`)
)

// wakeQuery starts the query Grok writes for a turn it starts itself when a
// background task or subagent ends.
const wakeQuery = "Perform any necessary follow-up actions"

// UserPrompt returns the prompt of a user record; false when the record
// carries neither tag, such as the injected <available_subagent_types> block,
// which opens no turn.
func UserPrompt(r Record) (Prompt, bool) {
	if r.Role != "user" {
		return Prompt{}, false
	}
	text := strings.Join(r.Texts, "\n")
	ts := promptTimestamp.FindStringSubmatch(text)
	q := promptQuery.FindStringSubmatch(text)
	if ts == nil && q == nil {
		return Prompt{}, false
	}
	var p Prompt
	if ts != nil {
		p.Time = ParsePromptTime(ts[1])
	}
	if q != nil {
		p.Query = q[1]
		p.Wake = strings.HasPrefix(p.Query, wakeQuery)
	}
	return p, true
}

// ParsePromptTime parses a <timestamp> such as
// "Thursday, Dec 3, 2026, 1:08 PM (UTC-6)"; minute precision.
func ParsePromptTime(s string) time.Time {
	m := promptOffset.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return time.Time{}
	}
	offset := 0
	if m[2] != "" {
		h, _ := strconv.Atoi(m[3])
		mins := 0
		if m[4] != "" {
			mins, _ = strconv.Atoi(m[4])
		}
		if h > 14 || mins > 59 {
			return time.Time{}
		}
		offset = h*3600 + mins*60
		if m[2] == "-" {
			offset = -offset
		}
	}
	t, err := time.ParseInLocation("Monday, Jan 2, 2006, 3:04 PM", m[1], time.FixedZone("", offset))
	if err != nil {
		return time.Time{}
	}
	return t.UTC()
}

// --- sidecars ---

const sidecarLimit = 16 << 20

// Meta is agent-host/sessions/<id>/meta.json.
type Meta struct {
	WorkspacePaths []string
	Created        time.Time
	Updated        time.Time
}

// ReadMeta reads the session folder's meta.json.
func ReadMeta(dir string) (Meta, error) {
	b, err := readOwned(filepath.Join(dir, "meta.json"), sidecarLimit)
	if err != nil {
		return Meta{}, err
	}
	var raw struct {
		WorkspacePaths []string `json:"workspacePaths"`
		CreatedAtMs    int64    `json:"createdAtMs"`
		UpdatedAtMs    int64    `json:"updatedAtMs"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Meta{}, err
	}
	m := Meta{WorkspacePaths: raw.WorkspacePaths}
	if raw.CreatedAtMs > 0 {
		m.Created = time.UnixMilli(raw.CreatedAtMs).UTC()
	}
	if raw.UpdatedAtMs > 0 {
		m.Updated = time.UnixMilli(raw.UpdatedAtMs).UTC()
	}
	return m, nil
}

// ReadModel reads the session folder's grok-session-model.
func ReadModel(dir string) (string, error) {
	b, err := readOwned(filepath.Join(dir, "grok-session-model"), 4096)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

// Tokens is one usage count of usage.json.
type Tokens struct {
	Input       int64 `json:"inputTokens"`
	Output      int64 `json:"outputTokens"`
	CachedRead  int64 `json:"cachedReadTokens"`
	CacheCreate int64 `json:"cacheCreationTokens"`
	Reasoning   int64 `json:"reasoningTokens"`
	Total       int64 `json:"totalTokens"`
	ModelCalls  int64 `json:"modelCalls"`
}

// UsageTurn is one entry of usage.json turns. Child names the subagent whose
// usage Grok folded into the parent, from a turn ID "usage:<child>:…".
type UsageTurn struct {
	TurnID string
	Ended  time.Time
	Child  string
	Model  string
	Tokens Tokens
}

// Usage is the session folder's usage.json.
type Usage struct {
	Session Tokens
	Model   string
	Turns   []UsageTurn
}

// ReadUsage reads the session folder's usage.json.
func ReadUsage(dir string) (Usage, error) {
	b, err := readOwned(filepath.Join(dir, "usage.json"), sidecarLimit)
	if err != nil {
		return Usage{}, err
	}
	type turn struct {
		Tokens
		TurnID  string `json:"turnId"`
		EndedAt string `json:"endedAt"`
		Model   string `json:"primaryModelId"`
	}
	var raw struct {
		Session struct {
			Tokens
			Model string `json:"primaryModelId"`
		} `json:"session"`
		Turns []turn `json:"turns"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return Usage{}, err
	}
	u := Usage{Session: raw.Session.Tokens, Model: raw.Session.Model}
	for _, t := range raw.Turns {
		ended, _ := time.Parse(time.RFC3339Nano, t.EndedAt)
		ut := UsageTurn{TurnID: t.TurnID, Ended: ended.UTC(), Model: t.Model, Tokens: t.Tokens}
		if rest, ok := strings.CutPrefix(t.TurnID, "usage:"); ok {
			ut.Child, _, _ = strings.Cut(rest, ":")
		}
		u.Turns = append(u.Turns, ut)
	}
	return u, nil
}

// --- tool results ---

// ErrResultsUnavailable says the tool results could not be read: sqlite3 is
// missing, failed or timed out, or the database is not a safe file.
var ErrResultsUnavailable = errors.New("tool results unavailable")

// ToolResult is the result Grok recorded for one tool call.
type ToolResult struct {
	CallID string
	Name   string
	Text   string
}

// resultsLimit bounds the bytes read from sqlite3: twice the largest
// session.sqlite seen on this machine (83 MB, 2026-12-04).
var resultsLimit int64 = 128 << 20

const (
	resultsTimeout = 30 * time.Second
	// The query reads every stored blob that starts as a tool message; the
	// JSON is decoded in Go, so no SQLite JSON function is needed.
	resultsQuery = `SELECT CAST(value AS TEXT) AS v FROM cursorDiskKV WHERE key LIKE 'agentKv:blob:%' AND CAST(substr(value, 1, 14) AS TEXT) = '{"role":"tool"';`
)

// ToolResults reads the tool results of the session folder's session.sqlite
// through the sqlite3 command, keyed by tool call ID.
func ToolResults(ctx context.Context, dir string) (map[string]ToolResult, error) {
	// -nofollow refuses a symlink anywhere in the path, so the folder is
	// resolved first: a home under a linked folder (macOS /var, a linked
	// ~/.grok) still works, while the database file itself must not be a link.
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: the session folder is missing", ErrResultsUnavailable)
	}
	db, err := filepath.Abs(filepath.Join(real, "session.sqlite"))
	if err != nil {
		return nil, fmt.Errorf("%w: the session folder is missing", ErrResultsUnavailable)
	}
	// sqlite3 opens the database and its -wal and -shm files itself: each one
	// present must be a regular file of the current user, and -nofollow refuses
	// a database swapped for a symlink after this check.
	walFiles := 0
	for _, name := range []string{db, db + "-wal", db + "-shm"} {
		f, _, err := OpenOwned(name)
		if err != nil {
			if name != db && errors.Is(err, os.ErrNotExist) {
				continue
			}
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("%w: the session has no session.sqlite", ErrResultsUnavailable)
			}
			return nil, fmt.Errorf("%w: %s is not a regular file of the current user", ErrResultsUnavailable, filepath.Base(name))
		}
		f.Close()
		if name != db {
			walFiles++
		}
	}
	// Grok keeps the database in WAL mode. A closed session leaves no -wal or
	// -shm file, and a read-only open of a WAL database then fails because it
	// cannot create -shm; with no WAL to read, an immutable open reads the file
	// as it is (observed with sqlite3 3.54 on a Grok 2.0.7 session, 2026-12-04).
	target := db
	if walFiles == 0 {
		target = (&url.URL{Scheme: "file", Path: db, RawQuery: "immutable=1"}).String()
	}
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		return nil, fmt.Errorf("%w: sqlite3 is not on PATH", ErrResultsUnavailable)
	}
	ctx, cancel := context.WithTimeout(ctx, resultsTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-batch", "-init", os.DevNull, "-safe", "-nofollow", "-readonly", "-json", target, resultsQuery)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("%w: sqlite3 did not start", ErrResultsUnavailable)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: sqlite3 did not start", ErrResultsUnavailable)
	}
	in := &countingReader{r: stdout, limit: resultsLimit}
	results, derr := decodeToolResults(in)
	if derr != nil {
		cancel()
	}
	werr := cmd.Wait()
	switch {
	case in.over:
		return nil, fmt.Errorf("%w: sqlite3 output is over %d MiB", ErrResultsUnavailable, resultsLimit>>20)
	case derr != nil:
		return nil, derr
	case werr != nil:
		return nil, fmt.Errorf("%w: sqlite3 did not finish", ErrResultsUnavailable)
	}
	return results, nil
}

// countingReader fails once more than limit bytes are read.
type countingReader struct {
	r     io.Reader
	n     int64
	limit int64
	over  bool
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	if c.n > c.limit {
		c.over = true
		return n, errors.New("output over limit")
	}
	return n, err
}

// decodeToolResults reads sqlite3's JSON array one row at a time, so memory
// holds one row and the results kept, never the whole output.
func decodeToolResults(r io.Reader) (map[string]ToolResult, error) {
	results := map[string]ToolResult{}
	dec := json.NewDecoder(r)
	notJSON := fmt.Errorf("%w: sqlite3 output is not JSON", ErrResultsUnavailable)
	tok, err := dec.Token()
	if err == io.EOF {
		return results, nil
	}
	if delim, ok := tok.(json.Delim); err != nil || !ok || delim != '[' {
		return nil, notJSON
	}
	for dec.More() {
		var row struct {
			V string `json:"v"`
		}
		if err := dec.Decode(&row); err != nil {
			return nil, notJSON
		}
		var msg struct {
			Role    string `json:"role"`
			Content []struct {
				Type   string          `json:"type"`
				CallID string          `json:"toolCallId"`
				Name   string          `json:"toolName"`
				Result json.RawMessage `json:"result"`
			} `json:"content"`
		}
		if json.Unmarshal([]byte(row.V), &msg) != nil || msg.Role != "tool" {
			continue
		}
		for _, c := range msg.Content {
			if c.Type != "tool-result" || c.CallID == "" {
				continue
			}
			results[c.CallID] = ToolResult{CallID: c.CallID, Name: c.Name, Text: resultText(c.Result)}
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, notJSON
	}
	return results, nil
}

// resultText is a string result as it is, and any other JSON as its text.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

// --- unified log ---

// TurnStart is a turn of the session as logs/unified.jsonl records it: when
// it started and whether Grok started it itself (a wake turn).
type TurnStart struct {
	TurnID string
	At     time.Time
	Wake   bool
}

// TurnStarts reads the turn starts of session sid from <home>/logs/unified.jsonl,
// in file order. A missing log returns no turn and its error.
func TurnStarts(home, sid string) ([]TurnStart, error) {
	if !ValidSessionID(sid) {
		return nil, fmt.Errorf("invalid session ID")
	}
	f, _, err := OpenOwned(filepath.Join(home, "logs", "unified.jsonl"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	needle := []byte(`"sid":"` + sid + `"`)
	var turns []TurnStart
	br := bufio.NewReaderSize(f, 1<<20)
	for {
		line, _, rerr := ReadLine(br, MaxLineBytes)
		if bytes.Contains(line, needle) && bytes.Contains(line, []byte("agent-host live turn started")) {
			var l struct {
				TS  string `json:"ts"`
				SID string `json:"sid"`
				Msg string `json:"msg"`
				Ctx struct {
					TurnID string `json:"turn_id"`
					Wake   bool   `json:"is_wake"`
				} `json:"ctx"`
			}
			if json.Unmarshal(line, &l) == nil && l.SID == sid && l.Msg == "agent-host live turn started" {
				at, perr := time.Parse(time.RFC3339Nano, l.TS)
				if perr == nil {
					turns = append(turns, TurnStart{TurnID: l.Ctx.TurnID, At: at.UTC(), Wake: l.Ctx.Wake})
				}
			}
		}
		if rerr != nil {
			if rerr != io.EOF {
				return turns, rerr
			}
			return turns, nil
		}
	}
}

// MaxLineBytes bounds one line of a session file or of the unified log; the
// longest real line seen was 40 KB (Grok 2.0.7, 2026-12-04).
const MaxLineBytes = 64 << 20

// ReadLine reads the next line of br with its newline, holding at most max
// bytes: a longer line is read to its end and dropped, with long true. err is
// io.EOF after the last line, as bufio.Reader.ReadBytes returns it.
func ReadLine(br *bufio.Reader, max int) (line []byte, long bool, err error) {
	for {
		chunk, err := br.ReadSlice('\n')
		if !long {
			if len(line)+len(chunk) > max {
				long, line = true, nil
			} else {
				line = append(line, chunk...)
			}
		}
		if err != bufio.ErrBufferFull {
			return line, long, err
		}
	}
}
