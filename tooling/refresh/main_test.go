package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

// fakeCLI stands for tooling/cli: it answers the three commands the refresh
// runs and keeps the deployed commits in the file DEPLOYED names.
const fakeCLI = `package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	state := os.Getenv("DEPLOYED")
	switch os.Args[1] {
	case "releases":
		data, _ := os.ReadFile(state)
		fmt.Print("[{\"commits\":[\"0000000\"],\"consumers\":[]},{\"commits\":[\"1111111\"],\"consumers\":[{\"scope\":\"project\"}]}")
		for _, commit := range strings.Fields(string(data)) {
			fmt.Printf(",{\"commits\":[\"%s\"],\"consumers\":[{\"scope\":\"user\"}]}", commit)
		}
		fmt.Print("]")
	case "update":
		os.WriteFile(os.Args[7], []byte(os.Args[5]), 0o600)
	case "apply":
		if os.Getenv("APPLY_FAILS") != "" {
			fmt.Fprintln(os.Stderr, "stale target")
			os.Exit(1)
		}
		if started := os.Getenv("APPLY_STARTED"); started != "" {
			os.WriteFile(started, nil, 0o600)
			time.Sleep(time.Second)
		}
		plan, _ := os.ReadFile(os.Args[3])
		os.WriteFile(state, plan, 0o600)
		fmt.Fprintln(os.Stderr, "note: trust the hook")
	}
}
`

// signer signs any commit, and git log prints its line as that commit's signature.
const signer = `#!/bin/sh
cat >/dev/null
echo '[GNUPG:] SIG_CREATED ' >&2
printf -- '-----BEGIN PGP SIGNATURE-----\n\n-----END PGP SIGNATURE-----\n'
`

type installation struct {
	t        *testing.T
	repo     string
	bin      string
	deployed string
}

// newInstallation returns a checkout level with origin/development whose
// first commit is both the installed binary and the deployed content.
func newInstallation(t *testing.T) installation {
	t.Helper()
	tmp := t.TempDir()
	in := installation{t, filepath.Join(tmp, "repo"), filepath.Join(tmp, "bin", "hive"), filepath.Join(tmp, "deployed")}
	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Ana", "GIT_AUTHOR_EMAIL": "ana@example.com",
		"GIT_COMMITTER_NAME": "Ana", "GIT_COMMITTER_EMAIL": "ana@example.com",
		"DEPLOYED": in.deployed, "GOFLAGS": "", "GOWORK": "off",
		"PATH": filepath.Dir(in.bin) + string(os.PathListSeparator) + os.Getenv("PATH"),
	} {
		t.Setenv(key, value)
	}
	origin := filepath.Join(tmp, "origin.git")
	in.command(tmp, "git", "init", "-q", "--bare", "-b", "development", origin)
	in.command(tmp, "git", "clone", "-q", origin, in.repo)
	in.write("go.mod", "module fake\n\ngo 1.24\n")
	in.write("tooling/cli/main.go", fakeCLI)
	head := in.land("first")
	in.command(in.repo, "go", "build", "-o", in.bin, "./tooling/cli")
	if err := os.WriteFile(in.deployed, []byte(head), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(in.repo)
	return in
}

func (in installation) command(dir, name string, args ...string) string {
	in.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	data, err := cmd.CombinedOutput()
	if err != nil {
		in.t.Fatalf("%s %v: %v\n%s", name, args, err, data)
	}
	return strings.TrimSpace(string(data))
}

func (in installation) write(path, text string) {
	in.t.Helper()
	path = filepath.Join(in.repo, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		in.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		in.t.Fatal(err)
	}
}

// land commits the working tree, pushes it to the base and returns the commit.
func (in installation) land(subject string) string {
	in.t.Helper()
	in.command(in.repo, "git", "add", ".")
	in.command(in.repo, "git", "commit", "-q", "-m", subject)
	in.command(in.repo, "git", "push", "-q", "origin", "HEAD:development")
	return in.command(in.repo, "git", "rev-parse", "HEAD")
}

func (in installation) refresh(args ...string) (int, string) {
	in.t.Helper()
	var out bytes.Buffer
	code := run(context.Background(), args, &out, &out)
	return code, out.String()
}

// state is what a refresh may change: the binary's commit and the deployed one.
func (in installation) state() [2]string {
	in.t.Helper()
	built, _, err := builtFrom(in.bin)
	if err != nil {
		in.t.Fatal(err)
	}
	data, err := os.ReadFile(in.deployed)
	if err != nil {
		in.t.Fatal(err)
	}
	return [2]string{built, string(data)}
}

func wantOutput(t *testing.T, out string, wanted ...string) {
	t.Helper()
	for _, w := range wanted {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
}

func TestRefreshListsThenInstallsTheListedCommit(t *testing.T) {
	in := newInstallation(t)
	first := in.state()
	program := filepath.Join(t.TempDir(), "signer")
	if err := os.WriteFile(program, []byte(signer), 0o700); err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"gpg.program": program, "commit.gpgsign": "true", "log.showSignature": "true"} {
		in.command(in.repo, "git", "config", key, value)
	}
	in.write("tooling/extra.txt", "x")
	in.land("manager change")
	in.write("content/rule.md", "x")
	in.land("content change")
	in.write("README.md", "x")
	head := in.land("unrelated change")

	code, out := in.refresh()
	if code != 0 || in.state() != first {
		t.Fatalf("listing: exit %d, state %v\n%s", code, in.state(), out)
	}
	wantOutput(t, out, "binary at", "manager change", "content at", "content change", "--apply "+head[:8])
	if strings.Count(out, "lacks 1 commits") != 2 {
		t.Errorf("counts more than the commit each half lacks:\n%s", out)
	}
	if strings.Contains(out, "unrelated change") {
		t.Errorf("listed a commit that installs nothing:\n%s", out)
	}

	if code, out = in.refresh("--apply", head[:8]); code != 0 || in.state() != [2]string{head, head} {
		t.Fatalf("apply: exit %d, state %v\n%s", code, in.state(), out)
	}
	wantOutput(t, out, "note: trust the hook")
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(in.bin), ".hive-refresh-*")); len(left) > 0 {
		t.Errorf("left %v beside the binary", left)
	}

	if code, out = in.refresh(); code != 0 || strings.Count(out, "up to date") != 2 {
		t.Errorf("after the refresh: exit %d\n%s", code, out)
	}
}

func TestRefreshBuildsTheCommitAndNotTheWorkingTree(t *testing.T) {
	in := newInstallation(t)
	in.write("tooling/extra.txt", "x")
	head := in.land("manager change")
	in.write("tooling/cli/main.go", "not Go code")
	if code, out := in.refresh("--apply", head); code != 0 || in.state()[0] != head {
		t.Fatalf("exit %d, state %v\n%s", code, in.state(), out)
	}
	if left := in.command(in.repo, "git", "worktree", "list"); strings.Contains(left, "\n") {
		t.Errorf("left a worktree:\n%s", left)
	}
}

func TestRefreshReplacesABinaryBuiltFromUncommittedChanges(t *testing.T) {
	in := newInstallation(t)
	head := in.state()[0]
	in.write("tooling/extra.txt", "x")
	in.command(in.repo, "go", "build", "-o", in.bin, "./tooling/cli")
	in.command(in.repo, "git", "clean", "-qfd")
	code, out := in.refresh()
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	wantOutput(t, out, "uncommitted changes", "--apply "+head[:8])
	if code, out = in.refresh("--apply", head); code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if _, out = in.refresh(); strings.Count(out, "up to date") != 2 {
		t.Errorf("after the refresh:\n%s", out)
	}
}

func TestRefreshDeploysWhatTheManagerGenerates(t *testing.T) {
	in := newInstallation(t)
	in.write("tooling/management/packets.txt", "x")
	head := in.land("generated files")
	if code, out := in.refresh("--apply", head); code != 0 || in.state() != [2]string{head, head} {
		t.Fatalf("exit %d, state %v\n%s", code, in.state(), out)
	}
}

func TestRefreshCountsFromTheHostFurthestBehind(t *testing.T) {
	in := newInstallation(t)
	first := in.state()[1]
	in.write("content/rule.md", "x")
	head := in.land("content change")
	if err := os.WriteFile(in.deployed, []byte(head+" "+first), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := in.refresh()
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	wantOutput(t, out, "content change")
}

func TestRefreshKeepsTheOldBinaryWhenTheNewOneDoesNotRun(t *testing.T) {
	in := newInstallation(t)
	first := in.state()
	in.write("tooling/cli/main.go", "package main\n\nfunc main() { panic(\"broken\") }\n")
	head := in.land("broken manager")
	if code, out := in.refresh("--apply", head); code != 1 || in.state() != first {
		t.Fatalf("exit %d, state %v\n%s", code, in.state(), out)
	}
}

func TestInterruptLetsTheDeployFinish(t *testing.T) {
	in := newInstallation(t)
	in.write("content/rule.md", "x")
	head := in.land("content change")
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("APPLY_STARTED", started)
	t.Setenv("REFRESH_ARGS", "--apply "+head)
	self := exec.Command(os.Args[0])
	self.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := self.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the deploy never started")
		}
	}
	// A terminal sends the interrupt to the whole foreground process group.
	if err := syscall.Kill(-self.Process.Pid, syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	_ = self.Wait()
	if got := in.state()[1]; got != head {
		t.Errorf("the interrupt cut the deploy: %s is deployed", got)
	}
}

// TestMain runs the command itself when a test starts this binary with arguments for it.
func TestMain(m *testing.M) {
	if args := os.Getenv("REFRESH_ARGS"); args != "" {
		os.Args = append(os.Args[:1], strings.Fields(args)...)
		main()
	}
	os.Exit(m.Run())
}

func TestRefreshInstallsOnlyTheHalfThatChanged(t *testing.T) {
	in := newInstallation(t)
	first := in.state()
	in.write("content/rule.md", "x")
	head := in.land("content change")
	if code, out := in.refresh("--apply", head); code != 0 || in.state() != [2]string{first[0], head} {
		t.Fatalf("exit %d, state %v\n%s", code, in.state(), out)
	}
}

func TestRefreshResumesAfterTheContentFailed(t *testing.T) {
	in := newInstallation(t)
	first := in.state()
	in.write("integrations/profile.json", "{}")
	head := in.land("both halves")
	t.Setenv("APPLY_FAILS", "1")
	if code, out := in.refresh("--apply", head); code != 1 || in.state() != [2]string{head, first[1]} {
		t.Fatalf("failed apply: exit %d, state %v\n%s", code, in.state(), out)
	}
	t.Setenv("APPLY_FAILS", "")
	if code, out := in.refresh("--apply", head); code != 0 || in.state() != [2]string{head, head} {
		t.Fatalf("second run: exit %d, state %v\n%s", code, in.state(), out)
	}
}

func TestRefreshRefusesWithoutChangingTheInstallation(t *testing.T) {
	cases := map[string]struct {
		arrange func(installation) []string
		want    string
	}{
		"a commit landed after the list": {func(in installation) []string {
			listed := in.command(in.repo, "git", "rev-parse", "HEAD")
			in.write("content/late.md", "x")
			in.land("late")
			return []string{"--apply", listed}
		}, "list the commits again"},
		"the checkout is not the fetched base": {func(in installation) []string {
			in.write("content/late.md", "x")
			in.land("late")
			in.command(in.repo, "git", "reset", "-q", "--hard", "HEAD~1")
			return nil
		}, "git merge --ff-only"},
		"the checkout holds unlanded commits": {func(in installation) []string {
			in.command(in.repo, "git", "commit", "-q", "--allow-empty", "-m", "unlanded")
			return nil
		}, "not landed"},
		"a deployed commit the base lacks": {func(in installation) []string {
			in.command(in.repo, "git", "commit", "-q", "--allow-empty", "-m", "unlanded")
			unlanded := in.command(in.repo, "git", "rev-parse", "HEAD")
			in.command(in.repo, "git", "reset", "-q", "--hard", "HEAD~1")
			if err := os.WriteFile(in.deployed, []byte(unlanded), 0o600); err != nil {
				in.t.Fatal(err)
			}
			return nil
		}, "would drop its commits"},
		"a release with no commit record": {func(in installation) []string {
			in.command(in.repo, "go", "build", "-buildvcs=false", "-o", in.bin, "./tooling/cli")
			return nil
		}, "records no source commit"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			in := newInstallation(t)
			args := c.arrange(in)
			before, err := os.Stat(in.bin)
			if err != nil {
				t.Fatal(err)
			}
			deployed, _ := os.ReadFile(in.deployed)
			code, out := in.refresh(args...)
			after, err := os.Stat(in.bin)
			if err != nil {
				t.Fatal(err)
			}
			deployedAfter, _ := os.ReadFile(in.deployed)
			if code != 1 || !os.SameFile(before, after) || !bytes.Equal(deployed, deployedAfter) {
				t.Errorf("exit %d, the installation changed or the refusal is missing\n%s", code, out)
			}
			wantOutput(t, out, c.want)
		})
	}
}

func TestRefreshOutputStaysSmallAndNamesEveryCommit(t *testing.T) {
	in := newInstallation(t)
	subject := strings.Repeat("subject ", 30)
	in.write("tooling/management/f.txt", "0")
	in.command(in.repo, "git", "add", ".")
	in.command(in.repo, "git", "commit", "-q", "-m", "the oldest one")
	for n := range 60 {
		in.write("tooling/management/f.txt", strings.Repeat("x", n+1))
		in.command(in.repo, "git", "commit", "-q", "-a", "-m", subject)
	}
	in.command(in.repo, "git", "push", "-q", "origin", "HEAD:development")
	t.Setenv("TMPDIR", t.TempDir())
	code, out := in.refresh()
	if code != 0 || len(out) > 8192 {
		t.Fatalf("exit %d, %d bytes:\n%s", code, len(out), out)
	}
	found := regexp.MustCompile(`and 36 more, all in (\S+)`).FindStringSubmatch(out)
	if found == nil {
		t.Fatalf("names no file with the whole list:\n%s", out)
	}
	whole, err := os.ReadFile(found[1])
	if err != nil || strings.Count(string(whole), "\n") != 61 || !strings.Contains(string(whole), "the oldest one") {
		t.Errorf("%v\n%s", err, whole)
	}
}
