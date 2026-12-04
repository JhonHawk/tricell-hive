package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeAuditor(byFile map[string][]criterionAssessment) auditRunner {
	return func(path, host string) (auditReport, error) {
		c, ok := byFile[path]
		if !ok {
			return auditReport{}, fmt.Errorf("unexpected %s", path)
		}
		return auditReport{Host: host, File: path, Criteria: c}, nil
	}
}

func TestAuditCompareShowsOnlyChangedStatusesWithoutSessionText(t *testing.T) {
	path := "/home/u/.codex/sessions/2026/11/23/rollout-a.jsonl"
	secret := "SESSION-TEXT-MUST-NOT-APPEAR"
	oldRun := fakeAuditor(map[string][]criterionAssessment{path: {
		{Criterion: "kept", Status: "pass"},
		{Criterion: "became_fail", Status: "pass"},
		{Criterion: "became_pass", Status: "fail", Evidence: []string{"rollout-a.jsonl:408 text " + secret, "rollout-a.jsonl:421 text " + secret}},
	}})
	newRun := fakeAuditor(map[string][]criterionAssessment{path: {
		{Criterion: "kept", Status: "pass"},
		{Criterion: "became_fail", Status: "fail", Evidence: []string{"rollout-a.jsonl:496 text " + secret}},
		{Criterion: "became_pass", Status: "pass"},
	}})
	var out bytes.Buffer
	if err := compareAudit(&out, []string{path}, "", oldRun, newRun); err != nil {
		t.Fatal(err)
	}
	want := "rollout-a.jsonl · became_fail · pass → fail · 496\n" +
		"rollout-a.jsonl · became_pass · fail → pass · 408,421\n"
	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
	if strings.Contains(out.String(), secret) {
		t.Fatal("session text leaked")
	}
}

func TestAuditCompareDeducesHostFromPathAndHostFlagOverrides(t *testing.T) {
	for path, want := range map[string]string{
		"/h/.claude/projects/-p/abc.jsonl":                                          "claude",
		"/h/.codex/sessions/2026/11/23/r.jsonl":                                     "codex",
		"/h/.codex/archived_sessions/rollout-2026-11-23T10-00-00-abc.jsonl":         "codex",
		"/h/.grok/sessions/proj/id/updates.jsonl":                                   "grok",
		"/h/.grok/agent-host/projects/slug/agent-transcripts/s1/s1.jsonl":           "grok",
		"/h/.grok/agent-host/projects/slug/agent-transcripts/s1/subagents/c1.jsonl": "grok",
		"/h/.grok/agent-host/projects/slug/agent-transcripts/s1/other.jsonl":        "",
	} {
		var got string
		run := func(p, host string) (auditReport, error) { got = host; return auditReport{}, nil }
		if err := compareAudit(&bytes.Buffer{}, []string{path}, "", run, run); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: host %q, want %q", path, got, want)
		}
	}
	var got string
	run := func(p, host string) (auditReport, error) { got = host; return auditReport{}, nil }
	if err := compareAudit(&bytes.Buffer{}, []string{"/elsewhere/x.jsonl"}, "grok", run, run); err != nil || got != "grok" {
		t.Fatalf("override: host %q err %v", got, err)
	}
}

func TestAuditCompareNamesGrokSessionsByFolder(t *testing.T) {
	path := "/h/.grok/sessions/project-a/session-one/updates.jsonl"
	oldRun := fakeAuditor(map[string][]criterionAssessment{path: {{Criterion: "c", Status: "pass"}}})
	newRun := fakeAuditor(map[string][]criterionAssessment{path: {{Criterion: "c", Status: "fail", Evidence: []string{"updates.jsonl:7 x"}}}})
	var out bytes.Buffer
	if err := compareAudit(&out, []string{path}, "", oldRun, newRun); err != nil {
		t.Fatal(err)
	}
	if want := "session-one · c · pass → fail · 7\n"; out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
}

func TestAuditCompareNamesGrokAgentHostSessionsByID(t *testing.T) {
	for path, want := range map[string]string{
		"/h/.grok/agent-host/projects/slug/agent-transcripts/session-one/session-one.jsonl":                   "session-one",
		"/h/.grok/agent-host/projects/slug/agent-transcripts/session-one/subagents/child-two/child-two.jsonl": "child-two",
	} {
		oldRun := fakeAuditor(map[string][]criterionAssessment{path: {{Criterion: "c", Status: "pass"}}})
		newRun := fakeAuditor(map[string][]criterionAssessment{path: {{Criterion: "c", Status: "fail", Evidence: []string{"x.jsonl:7 x"}}}})
		var out bytes.Buffer
		if err := compareAudit(&out, []string{path}, "", oldRun, newRun); err != nil {
			t.Fatal(err)
		}
		if line := want + " · c · pass → fail · 7\n"; out.String() != line {
			t.Errorf("%s: got %q, want %q", path, out.String(), line)
		}
	}
}

func TestAuditCompareReportsAnUnknownHostAndContinues(t *testing.T) {
	unknown, known := "/elsewhere/x.jsonl", "/h/.codex/sessions/2026/11/23/r.jsonl"
	oldRun := fakeAuditor(map[string][]criterionAssessment{known: {{Criterion: "c", Status: "pass"}}})
	newRun := fakeAuditor(map[string][]criterionAssessment{known: {{Criterion: "c", Status: "fail"}}})
	var out bytes.Buffer
	if err := compareAudit(&out, []string{unknown, known}, "", oldRun, newRun); err != nil {
		t.Fatalf("an unknown host must not abort the run: %v", err)
	}
	want := "x.jsonl · host unknown: cannot tell the host from the path; pass --host\nr.jsonl · c · pass → fail · \n"
	if out.String() != want {
		t.Fatalf("got %q, want %q", out.String(), want)
	}
	var got string
	run := func(p, host string) (auditReport, error) { got = host; return auditReport{}, nil }
	if err := compareAudit(&bytes.Buffer{}, []string{unknown}, "grok", run, run); err != nil || got != "grok" {
		t.Fatalf("override: host %q err %v", got, err)
	}
}

func TestAuditCompareSkipsCompressedSessions(t *testing.T) {
	called := false
	run := func(p, host string) (auditReport, error) { called = true; return auditReport{}, nil }
	var out bytes.Buffer
	if err := compareAudit(&out, []string{"/h/.codex/archived_sessions/rollout-x.jsonl.zst"}, "", run, run); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("a compressed session was audited; it would read as empty and hide every change")
	}
	if !strings.Contains(out.String(), "compressed") {
		t.Fatalf("no notice for the compressed session: %q", out.String())
	}
}

// fakeRefBinary writes a script that stands for the pilot binary of an old
// revision: it exits 2 on --full when knowsFull is false, as Go's flag package does.
func fakeRefBinary(t *testing.T, knowsFull bool) string {
	t.Helper()
	reject := `for a in "$@"; do [ "$a" = --full ] && { echo "flag provided but not defined: -full" >&2; exit 2; }; done`
	if knowsFull {
		reject = ":"
	}
	bin := filepath.Join(t.TempDir(), "pilot-ref")
	script := "#!/bin/sh\n" + reject + "\necho '{\"host\":\"claude\",\"criteria\":[{\"criterion\":\"c\",\"status\":\"fail\",\"evidence\":[]}]}'\n"
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestAuditCompareAsksTheOldAuditorForFullAndRetriesWithoutItOnAUsageError(t *testing.T) {
	for _, knowsFull := range []bool{true, false} {
		rep, err := refAuditorRunner(fakeRefBinary(t, knowsFull), auditOptions{})("/s/a.jsonl", "claude")
		if err != nil {
			t.Fatalf("knowsFull=%v: %v", knowsFull, err)
		}
		if len(rep.Criteria) != 1 || rep.Criteria[0].Status != "fail" {
			t.Fatalf("knowsFull=%v: report = %+v", knowsFull, rep)
		}
	}
}

func TestAuditCompareKeepsAnOldAuditorFailureThatIsNotAUsageError(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "pilot-ref")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho broken >&2\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := refAuditorRunner(bin, auditOptions{})("/s/a.jsonl", "claude"); err == nil || !strings.Contains(err.Error(), "broken") {
		t.Fatalf("err = %v", err)
	}
}
