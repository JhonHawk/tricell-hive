package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tricell-hive/integrations/target"
	"tricell-hive/tooling/legacy"
	"tricell-hive/tooling/management"
)

func TestSummarizeStatusLabelsRowsWithoutAHostShared(t *testing.T) {
	sum := summarizeStatus([]management.StatusEntry{
		{Host: "", Status: "installed", Path: "/a"},
		{Host: "codex", Status: "installed", Path: "/b"},
		{Host: "", Status: "drift", Path: "/c"},
	})
	if len(sum.Hosts) != 2 || sum.Hosts[0].Host != "shared" || sum.Hosts[0].Rows != 2 || sum.Hosts[1].Host != "codex" {
		t.Fatalf("expected a shared group of 2 rows then codex, got %+v", sum.Hosts)
	}
}

func TestContentChangedCountsAMovedRecordButNotARelease(t *testing.T) {
	rec := management.Record{Target: target.Target{Path: "/x"}, Managed: []byte("same"), Release: "r1"}
	moved := rec
	moved.Release = "r2"
	if contentChanged(management.Change{Before: &rec, After: &moved}) {
		t.Error("a record that differs only by release ID must not count")
	}
	old := management.Record{Target: target.Target{Path: "/old"}, Managed: []byte("same")}
	if !contentChanged(management.Change{Before: &rec, After: &moved, Replaces: &old}) {
		t.Error("a record that replaces another target with equal bytes must count")
	}
}

func TestInstallSummaryListsOnlyLegacyEditsThatWrite(t *testing.T) {
	p := management.Plan{
		StateDir: t.TempDir(),
		Legacy: []legacy.Edit{
			{Path: "/h/same", Before: []byte("a"), After: []byte("a")},
			{Path: "/h/edited", Before: []byte("a"), After: []byte("b")},
			{Path: "/h/deleted", Before: []byte("a"), Delete: true},
		},
	}
	var out bytes.Buffer
	showInstallSummary(&out, p, onboardingPreview{}, true, false, true, false)
	got := out.String()
	if !strings.Contains(got, "Files that change (2):") {
		t.Fatalf("expected the two writing legacy edits listed:\n%s", got)
	}
	list := got[strings.Index(got, "Files that change"):]
	if strings.Contains(list, "/h/same") || !strings.Contains(list, "/h/edited") || !strings.Contains(list, "/h/deleted") {
		t.Fatalf("wrong changed list:\n%s", list)
	}
}

func TestInstallDryRunAfterInstallListsNoHookFile(t *testing.T) {
	home := t.TempDir()
	args := installArgs(t, home)
	var first bytes.Buffer
	if err := install(args, strings.NewReader("\ny\n"), &first, true); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := install(append(args, "--dry-run"), strings.NewReader("\n"), &out, true); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "Files that change") {
		t.Fatalf("an up-to-date install lists changed files:\n%s", out.String())
	}
}

func TestRunReleasesDefaultKeepsEveryReleaseInUse(t *testing.T) {
	f := newCharacterizationFixture(t)
	var oldest string
	for i := 0; i < 14; i++ {
		hosts := []string{"claude"}
		if i == 0 {
			hosts = []string{"codex"}
		}
		o := management.Options{Scope: "user", Home: f.home, StateDir: f.stateDir, Source: f.source, Hosts: hosts}
		putCharacterization(t, filepath.Join(f.source, management.GlobalSource), fmt.Sprintf("# Rules\nRevision %d.\n", i))
		p, err := management.BuildPlan("install", o)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := (management.Engine{}).Apply(p); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			oldest = p.Release.ID
		}
		when := timeAgo(14 - i)
		if err := os.Chtimes(filepath.Join(f.stateDir, "releases", p.Release.ID+".json"), when, when); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := management.Releases(management.Options{Scope: "user", Home: f.home, StateDir: f.stateDir})
	if err != nil || len(entries) <= releasesDefaultLimit {
		t.Fatalf("fixture needs more than %d releases, got %d (err %v)", releasesDefaultLimit, len(entries), err)
	}
	out := captureStdout(t, func() {
		if err := run([]string{"releases", "--home", f.home, "--state-dir", f.stateDir}); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(out, oldest) {
		t.Fatalf("the release still in use by codex is missing from the default output:\n%s", out)
	}
}

func timeAgo(hours int) time.Time { return time.Now().Add(-time.Duration(hours) * time.Hour) }

func TestIntegrationRowIsHealthyOnlyWhenNothingNeedsAction(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  integrationRow
		want bool
	}{
		{"found, no record", integrationRow{Found: "detected", Record: recordNone}, true},
		{"found, verified", integrationRow{Found: "detected", Record: management.StepVerified}, true},
		{"not detected", integrationRow{Found: "not detected", Record: recordNone}, false},
		{"not checked", integrationRow{Found: "not checked", Record: recordNone}, false},
		{"browser missing", integrationRow{Found: "cli + skill", Record: recordNone, BrowserMissing: true}, false},
		{"skill without its program", integrationRow{Found: "skill", Record: recordNone}, false},
		{"failed record", integrationRow{Found: "detected", Record: management.StepFailed}, false},
		{"manual record", integrationRow{Found: "detected", Record: management.StepManual}, false},
		{"unreadable record", integrationRow{Found: "detected", Record: recordUnreadable}, false},
	} {
		if got := tc.row.healthy(); got != tc.want {
			t.Errorf("%s: healthy() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestDoctorSummaryCountsStatusRowsNotAdviceAndShowsNotes(t *testing.T) {
	var sec doctorSection
	sec.Title = "Installation"
	sec.add(false, "drift  codex  changed", "  /path")
	sec.addAdvice("If the file was edited, undo it.")
	sec.add(false, "Hive cannot see Cursor sessions; restart them after each update.")
	text := doctorSummaryText(doctorReport{Installation: sec}, false)
	if !strings.Contains(text, "Installation: 0 ok, 2 to review\n") || !strings.Contains(text, "If the file was edited, undo it.") || !strings.Contains(text, "restart them after each update") {
		t.Fatalf("advice must print without counting, notes must print:\n%s", text)
	}
}

func TestDoctorSummaryStopsAtTheCapWithAFullHint(t *testing.T) {
	var sec doctorSection
	sec.Title = "Installation"
	for i := 0; i < 200; i++ {
		sec.add(false, fmt.Sprintf("drift  codex  problem row %d", i), "  /some/path/to/a/managed/file")
	}
	text := doctorSummaryText(doctorReport{Installation: sec}, false)
	if len(text) > doctorSummaryCap || !strings.HasSuffix(text, doctorCapNotice) || !strings.Contains(doctorCapNotice, "--full") {
		t.Fatalf("expected at most %d bytes ending with the --full notice, got %d bytes", doctorSummaryCap, len(text))
	}
	project := doctorSection{Title: "Project"}
	for i := 0; i < 200; i++ {
		project.add(false, fmt.Sprintf("key %d  value  a project setting line", i))
	}
	whole := doctorSummaryText(doctorReport{Project: project}, true)
	if strings.Contains(whole, doctorCapNotice) || !strings.Contains(whole, "key 199") {
		t.Fatalf("an explicit --project must print its section whole, got %d bytes", len(whole))
	}
}
