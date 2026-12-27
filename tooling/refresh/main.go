// Command refresh brings the local Hive installation to this checkout's
// commit, as AGENTS.md «Refreshing a local installation» sets for the
// maintainer: the binary, then the deployed content.
//
//	go run ./tooling/refresh                    list the commits not yet installed
//	go run ./tooling/refresh --apply <commit>   install the commit that list named
package main

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	landed     = "origin/development"
	landedRef  = "refs/remotes/" + landed
	shownLimit = 25
	usage      = "usage: go run ./tooling/refresh [--apply <commit>]\n"
)

// The manager package also generates part of what is deployed, such as the
// stage packets and the hook entries.
var (
	binaryPaths  = []string{"tooling", "integrations", "go.mod", "go.sum"}
	contentPaths = []string{"content", "integrations", "tooling/management"}
)

func main() {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	listed := ""
	switch {
	case len(args) == 0:
	case len(args) == 1 && (args[0] == "-h" || args[0] == "--help"):
		fmt.Fprint(stdout, usage)
		return 0
	case len(args) == 2 && args[0] == "--apply" && len(args[1]) >= 7:
		listed = args[1]
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	if err := refresh(ctx, listed, stdout); err != nil {
		fmt.Fprintf(stderr, "refresh: %v\n", err)
		return 1
	}
	return 0
}

// part is one half of the installation and the commits it lacks.
type part struct {
	name    string
	from    string
	pending []string
	// modified marks a binary built from uncommitted changes, which no commit
	// describes, so it is replaced even when no commit is pending.
	modified bool
}

func (p part) current() bool { return len(p.pending) == 0 && !p.modified }

// refresh lists what the installation lacks and, when listed names the
// checkout's commit, installs it. Each run compares with what is installed
// now, so one that stopped halfway is completed by the next.
func refresh(ctx context.Context, listed string, out io.Writer) error {
	root, err := output(ctx, "", "git", "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	head, err := landedHead(ctx, root)
	if err != nil {
		return err
	}
	bin, err := installedBinary()
	if err != nil {
		return err
	}
	built, modified, err := builtFrom(bin)
	if err != nil {
		return err
	}
	deployed, err := deployedFrom(ctx, bin)
	if err != nil {
		return err
	}
	binary, err := lacking(ctx, root, "binary", []string{built}, head, binaryPaths)
	if err != nil {
		return err
	}
	binary.modified = modified
	content, err := lacking(ctx, root, "content", deployed, head, contentPaths)
	if err != nil {
		return err
	}

	if listed == "" {
		fmt.Fprintf(out, "checkout %s, current with %s\n", short(head), landed)
		for _, p := range []part{binary, content} {
			if err := show(out, p); err != nil {
				return err
			}
		}
		if !binary.current() || !content.current() {
			fmt.Fprintf(out, "Nothing was installed. To install this: go run ./tooling/refresh --apply %s\n", short(head))
		}
		return nil
	}
	if !strings.HasPrefix(head, listed) {
		return fmt.Errorf("the checkout is at %s, not at %s: list the commits again before installing", short(head), listed)
	}
	if !binary.current() {
		if err := installBinary(ctx, root, bin, head); err != nil {
			return err
		}
		fmt.Fprintf(out, "binary %s installed in %s, %d commits\n", short(head), bin, len(binary.pending))
	}
	if !content.current() {
		if err := deployContent(ctx, root, bin, head, out); err != nil {
			return err
		}
		if deployed, err = deployedFrom(ctx, bin); err != nil {
			return err
		}
		if len(deployed) != 1 || deployed[0] != head {
			return fmt.Errorf("the releases in use record %s, not only %s", strings.Join(deployed, ", "), short(head))
		}
		fmt.Fprintf(out, "content %s deployed, %d commits\n", short(head), len(content.pending))
	}
	if binary.current() && content.current() {
		fmt.Fprintln(out, "Nothing to install.")
	}
	return nil
}

// landedHead returns the checkout's commit, which must be the fetched base:
// an older one would hide commits, and any other would install unlanded work.
func landedHead(ctx context.Context, root string) (string, error) {
	if _, err := output(ctx, root, "git", "fetch", "--quiet", "origin"); err != nil {
		return "", err
	}
	head, err := output(ctx, root, "git", "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	base, err := output(ctx, root, "git", "rev-parse", landedRef)
	if err != nil {
		return "", err
	}
	if head == base {
		return head, nil
	}
	if _, err := output(ctx, root, "git", "merge-base", "--is-ancestor", head, base); err != nil {
		return "", fmt.Errorf("the checkout at %s holds commits not landed on %s: run this from a checkout of %s", short(head), landed, short(base))
	}
	return "", fmt.Errorf("the checkout is at %s, behind %s at %s: run git merge --ff-only %s", short(head), landed, short(base), landed)
}

func installedBinary() (string, error) {
	found, err := exec.LookPath("hive")
	if err != nil {
		return "", errors.New("no hive command in PATH to refresh")
	}
	return filepath.EvalSymlinks(found)
}

// builtFrom returns the commit Go recorded when it built the binary, and
// whether the checkout then held uncommitted changes.
func builtFrom(bin string) (commit string, modified bool, err error) {
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return "", false, fmt.Errorf("read the build record of %s: %w", bin, err)
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			commit = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if commit == "" {
		return "", false, fmt.Errorf("%s records no source commit, as a release build does: ask the user which commit it was built from", bin)
	}
	return commit, modified, nil
}

// deployedFrom returns the last commit recorded for each release that a host
// uses for the whole user, the only scope an update deploys to.
func deployedFrom(ctx context.Context, bin string) ([]string, error) {
	data, err := output(ctx, "", bin, "releases", "--full")
	if err != nil {
		return nil, err
	}
	var releases []struct {
		Commits   []string `json:"commits"`
		Consumers []struct {
			Scope string `json:"scope"`
		} `json:"consumers"`
	}
	if err := json.Unmarshal([]byte(data), &releases); err != nil {
		return nil, fmt.Errorf("read %s releases: %w", bin, err)
	}
	var commits []string
	for _, r := range releases {
		for _, c := range r.Consumers {
			if c.Scope != "user" {
				continue
			}
			if len(r.Commits) == 0 {
				return nil, errors.New("a deployed release records no commit: ask the user which commit was deployed last")
			}
			commits = append(commits, r.Commits[len(r.Commits)-1])
			break
		}
	}
	if len(commits) == 0 {
		return nil, errors.New("no host uses a deployed release: run hive install first")
	}
	return commits, nil
}

// lacking compares head with the commits installed, and keeps the one that
// lacks the most.
func lacking(ctx context.Context, root, name string, installed []string, head string, paths []string) (part, error) {
	var most part
	for _, from := range installed {
		if _, err := output(ctx, root, "git", "merge-base", "--is-ancestor", from, head); err != nil {
			return part{}, fmt.Errorf("the installed %s comes from %s, which %s does not contain, so a refresh would drop its commits: ask the user before replacing it by hand",
				name, short(from), short(head))
		}
		args := append([]string{"-c", "log.showSignature=false", "log", "--format=%h %s", from + ".." + head, "--"}, paths...)
		log, err := output(ctx, root, "git", args...)
		if err != nil {
			return part{}, err
		}
		p := part{name: name, from: from}
		if log != "" {
			p.pending = strings.Split(log, "\n")
		}
		if most.from == "" || len(p.pending) > len(most.pending) {
			most = p
		}
	}
	return most, nil
}

// show prints the commits p lacks; past shownLimit it writes the whole list to a file it names.
func show(out io.Writer, p part) error {
	if p.current() {
		fmt.Fprintf(out, "%s at %s: up to date\n", p.name, short(p.from))
		return nil
	}
	if p.modified {
		fmt.Fprintf(out, "%s at %s was built with uncommitted changes, which a rebuild drops\n", p.name, short(p.from))
	}
	fmt.Fprintf(out, "%s at %s lacks %d commits\n", p.name, short(p.from), len(p.pending))
	for _, line := range p.pending[:min(len(p.pending), shownLimit)] {
		if r := []rune(line); len(r) > 120 {
			line = string(r[:120]) + "…"
		}
		fmt.Fprintf(out, "  %s\n", line)
	}
	if len(p.pending) <= shownLimit {
		return nil
	}
	file, err := os.CreateTemp("", "hive-refresh-"+p.name+"-*.txt")
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.WriteString(strings.Join(p.pending, "\n") + "\n"); err != nil {
		return err
	}
	fmt.Fprintf(out, "  and %d more, all in %s\n", len(p.pending)-shownLimit, file.Name())
	return nil
}

// installBinary builds head from a clean worktree, so nothing uncommitted
// enters the build, into a temporary folder beside the installed binary. It
// checks that the result reads this installation and moves it over the old
// one: macOS kills a running process whose signed executable is rewritten in
// place, and the move leaves the old one intact.
func installBinary(ctx context.Context, root, bin, head string) (err error) {
	dir, err := os.MkdirTemp(filepath.Dir(bin), ".hive-refresh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	source, err := os.MkdirTemp("", "hive-refresh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(source)
	tree := filepath.Join(source, "tree")
	defer func() {
		_, removed := output(context.WithoutCancel(ctx), root, "git", "worktree", "remove", "--force", tree)
		if err == nil {
			err = removed
		}
	}()
	if _, err := output(ctx, root, "git", "worktree", "add", "--quiet", "--detach", tree, head); err != nil {
		return err
	}
	built := filepath.Join(dir, "hive")
	if _, err := output(ctx, tree, "go", "build", "-o", built, "./tooling/cli"); err != nil {
		return err
	}
	revision, modified, err := builtFrom(built)
	if err != nil {
		return err
	}
	if revision != head || modified {
		return fmt.Errorf("the build records commit %s, modified %t, instead of a clean %s", short(revision), modified, short(head))
	}
	if _, err := deployedFrom(ctx, built); err != nil {
		return fmt.Errorf("the new binary cannot read this installation, so the old one stays: %w", err)
	}
	return os.Rename(built, bin)
}

func deployContent(ctx context.Context, root, bin, head string, out io.Writer) error {
	dir, err := os.MkdirTemp("", "hive-refresh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	plan := filepath.Join(dir, "plan.json")
	if _, err := output(ctx, root, bin, "update", "--source", root, "--rev", head, "--out", plan); err != nil {
		return err
	}
	// Its own session keeps a terminal's interrupt from cutting it halfway.
	// Its notes on standard error name what the user must still do, such as
	// trusting a hook.
	apply := exec.CommandContext(context.WithoutCancel(ctx), bin, "apply", "--plan", plan)
	apply.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	apply.Dir, apply.Stdout, apply.Stderr = root, out, out
	if err := apply.Run(); err != nil {
		return fmt.Errorf("hive apply: %w", err)
	}
	return nil
}

func short(commit string) string {
	return commit[:min(len(commit), 8)]
}

// output runs a command and returns its trimmed standard output; its error
// carries what the command printed.
func output(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		said := strings.TrimSpace(stderr.String())
		if said == "" {
			said = strings.TrimSpace(stdout.String())
		}
		return "", fmt.Errorf("%s %s: %w\n%s", filepath.Base(name), strings.Join(args, " "), err, said)
	}
	return strings.TrimSpace(stdout.String()), nil
}
