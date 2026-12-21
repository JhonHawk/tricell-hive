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
	shownLimit = 25
	usage      = "usage: go run ./tooling/refresh [--apply <commit>]\n"
)

var (
	binaryPaths  = []string{"tooling", "integrations", "go.mod", "go.sum"}
	contentPaths = []string{"content", "integrations"}
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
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
}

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
	built, err := builtFrom(bin)
	if err != nil {
		return err
	}
	deployed, err := deployedFrom(ctx, bin)
	if err != nil {
		return err
	}
	binary, err := lacking(ctx, root, "binary", built, head, binaryPaths)
	if err != nil {
		return err
	}
	content, err := lacking(ctx, root, "content", deployed, head, contentPaths)
	if err != nil {
		return err
	}

	if listed == "" {
		fmt.Fprintf(out, "checkout %s, current with %s\n", short(head), landed)
		show(out, binary)
		show(out, content)
		if len(binary.pending)+len(content.pending) > 0 {
			fmt.Fprintf(out, "Nothing was installed. To install these commits: go run ./tooling/refresh --apply %s\n", short(head))
		}
		return nil
	}
	if !strings.HasPrefix(head, listed) {
		return fmt.Errorf("the checkout is at %s, not at %s: list the commits again before installing", short(head), listed)
	}
	if len(binary.pending) > 0 {
		if err := installBinary(ctx, root, bin, head); err != nil {
			return err
		}
		built = head
	}
	if len(content.pending) > 0 {
		if err := deployContent(ctx, root, bin, head, out); err != nil {
			return err
		}
		if deployed, err = deployedFrom(ctx, bin); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "binary %s (%s), %d commits installed\ncontent %s, %d commits deployed\n",
		short(built), bin, len(binary.pending), short(deployed), len(content.pending))
	if len(content.pending) > 0 && deployed != head {
		return fmt.Errorf("the deployed release records commit %s, not %s", short(deployed), short(head))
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
	base, err := output(ctx, root, "git", "rev-parse", landed)
	if err != nil {
		return "", err
	}
	if head != base {
		return "", fmt.Errorf("the checkout is at %s and %s at %s: run git merge --ff-only %s, or refresh by hand to install another commit",
			short(head), landed, short(base), landed)
	}
	return head, nil
}

func installedBinary() (string, error) {
	found, err := exec.LookPath("hive")
	if err != nil {
		return "", errors.New("no hive command in PATH to refresh")
	}
	return filepath.EvalSymlinks(found)
}

// builtFrom returns the commit Go recorded when it built the binary.
func builtFrom(bin string) (string, error) {
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return "", fmt.Errorf("read the build record of %s: %w", bin, err)
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value, nil
		}
	}
	return "", fmt.Errorf("%s records no source commit, as a release build does: ask which commit it was built from", bin)
}

// deployedFrom returns the last commit recorded for the newest release a host uses.
func deployedFrom(ctx context.Context, bin string) (string, error) {
	data, err := output(ctx, "", bin, "releases", "--full")
	if err != nil {
		return "", err
	}
	var releases []struct {
		Commits   []string          `json:"commits"`
		Consumers []json.RawMessage `json:"consumers"`
	}
	if err := json.Unmarshal([]byte(data), &releases); err != nil {
		return "", fmt.Errorf("read hive releases: %w", err)
	}
	for _, r := range releases {
		if len(r.Consumers) == 0 {
			continue
		}
		if len(r.Commits) == 0 {
			break
		}
		return r.Commits[len(r.Commits)-1], nil
	}
	return "", errors.New("the deployed release records no commit: ask which commit was deployed last")
}

func lacking(ctx context.Context, root, name, from, head string, paths []string) (part, error) {
	if _, err := output(ctx, root, "git", "merge-base", "--is-ancestor", from, head); err != nil {
		return part{}, fmt.Errorf("the installed %s comes from %s, which %s does not contain: refreshing would drop its commits",
			name, short(from), short(head))
	}
	args := append([]string{"log", "--format=%h %s", from + ".." + head, "--"}, paths...)
	log, err := output(ctx, root, "git", args...)
	if err != nil {
		return part{}, err
	}
	p := part{name: name, from: from}
	if log != "" {
		p.pending = strings.Split(log, "\n")
	}
	return p, nil
}

func show(out io.Writer, p part) {
	if len(p.pending) == 0 {
		fmt.Fprintf(out, "%s at %s: up to date\n", p.name, short(p.from))
		return
	}
	fmt.Fprintf(out, "%s at %s lacks %d commits:\n", p.name, short(p.from), len(p.pending))
	for i, line := range p.pending {
		if i == shownLimit {
			fmt.Fprintf(out, "  and %d more\n", len(p.pending)-shownLimit)
			break
		}
		if r := []rune(line); len(r) > 120 {
			line = string(r[:120]) + "…"
		}
		fmt.Fprintf(out, "  %s\n", line)
	}
}

// installBinary builds into a temporary folder beside the installed binary
// and moves the result over it: macOS kills a running process whose signed
// executable is rewritten in place, and the move leaves the old one intact.
func installBinary(ctx context.Context, root, bin, head string) error {
	changed, err := output(ctx, root, "git", append([]string{"status", "--porcelain", "--"}, binaryPaths...)...)
	if err != nil {
		return err
	}
	if changed != "" {
		return fmt.Errorf("the build would include uncommitted changes:\n%s", changed)
	}
	dir, err := os.MkdirTemp(filepath.Dir(bin), ".hive-refresh-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	built := filepath.Join(dir, "hive")
	if _, err := output(ctx, root, "go", "build", "-o", built, "./tooling/cli"); err != nil {
		return err
	}
	revision, err := builtFrom(built)
	if err != nil {
		return err
	}
	if revision != head {
		return fmt.Errorf("the checkout moved to %s during the build: list the commits again", short(revision))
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
	// An interrupt does not cancel it halfway, and its notes on standard error
	// name what the user must still do, such as trusting a hook.
	apply := exec.CommandContext(context.WithoutCancel(ctx), bin, "apply", "--plan", plan)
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
