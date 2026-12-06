// Command checks runs the named check groups of the AGENTS.md «Checks by path»
// table, each command through content/skills/hive-core/scripts/checks/run_check.py,
// which keeps its log and reuses a passing run on an unchanged tree.
//
//	go run ./tooling/checks [--dry-run] [--fresh] <group>...
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

type step struct {
	dir  string
	env  []string
	argv []string
}

const helper = "content/skills/hive-core/scripts/checks/run_check.py"

// running is run_check.py's status for a copy of the check that is still running.
const running = 75

var interrupted = make(chan os.Signal, 1)

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./=:,+@%-]+$`)

func quote(arg string) string {
	if plainWord.MatchString(arg) {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

var groups = map[string][]step{
	"text": {
		{argv: []string{"go", "test", "-count=1", "./tests/content/...", "./integrations/..."}},
		{argv: []string{"go", "test", "-count=1", "-run", "TestRealStagePacketsKeepAMarginUnderTheCap|TestRealContentInstallsHiveCoreAndResolvesEveryGlobalLink|TestRepositoryInstructionAnchorsResolve|TestRepositoryCatalogueInstructionReferences|TestAntigravityRulePartsFromRealGuidanceFitAndReproduceIt", "./tooling/management/"}},
		{argv: []string{"go", "test", "-count=1", "-run", "TestFrozenInputsIncludeRuntimeAndLocalDependencies", "./tooling/package/"}},
		{argv: []string{"go", "test", "-count=1", "-run", "TestVoiceListShowsRepositoryVoices", "./tooling/cli/"}},
	},
	"skills":  {{argv: []string{"python3", "-m", "unittest", "discover", "-s", "tests/skills", "-p", "*_test.py"}}},
	"content": {{argv: []string{"go", "test", "-count=1", "./tests/content/..."}}},
	"pilot":   {{argv: []string{"go", "test", "-count=1", "./tests/pilot/"}}},
	"site": {
		{dir: "site", argv: []string{"pnpm", "check"}},
		{dir: "site", argv: []string{"pnpm", "lint"}},
		{dir: "site", argv: []string{"pnpm", "build"}},
	},
	"viewer": {
		{argv: []string{"pnpm", "--dir", "tooling/viewer/frontend", "check"}},
		{argv: []string{"pnpm", "--dir", "tooling/viewer/frontend", "lint"}},
		{argv: []string{"pnpm", "--dir", "tooling/viewer/frontend", "test"}},
		{argv: []string{"pnpm", "--dir", "tooling/viewer/frontend", "build"}},
		{argv: []string{"pnpm", "--dir", "tooling/viewer/frontend", "verify:dist"}},
	},
	"full": {
		{argv: []string{"go", "vet", "./..."}},
		{env: []string{"HIVE_CHECKS_FULL=1"}, argv: []string{"go", "test", "./..."}},
		{argv: []string{"python3", "-m", "unittest", "discover", "-s", "tests/skills", "-p", "*_test.py"}},
	},
}

func main() {
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "checks: run it inside the repository")
		os.Exit(2)
	}
	// A caught signal is reset to its default in each child, so the helper
	// still handles the interrupt and records its result, while this wrapper
	// stops before the next command instead of dying first.
	signal.Notify(interrupted, os.Interrupt)
	os.Exit(run(os.Args[1:], strings.TrimSpace(string(root)), os.Stdout, os.Stderr))
}

func usage(w io.Writer) {
	names := make([]string, 0, len(groups))
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Fprintf(w, "usage: go run ./tooling/checks [--dry-run] [--fresh] <group>...\ngroups: %s\n", strings.Join(names, ", "))
}

// run returns the exit status: 0 when every command passed, the status of the
// first command that failed (which stops the rest), 2 for a usage error.
func run(args []string, root string, stdout, stderr io.Writer) int {
	dryRun, fresh := false, false
	var names []string
	for _, a := range args {
		switch {
		case a == "--dry-run":
			dryRun = true
		case a == "--fresh":
			fresh = true
		case a == "-h" || a == "--help":
			usage(stdout)
			return 0
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(stderr, "checks: unknown flag %q\n", a)
			usage(stderr)
			return 2
		default:
			if _, ok := groups[a]; !ok {
				fmt.Fprintf(stderr, "checks: unknown group %q\n", a)
				usage(stderr)
				return 2
			}
			names = append(names, a)
		}
	}
	if len(names) == 0 {
		usage(stderr)
		return 2
	}
	if _, err := os.Stat(filepath.Join(root, helper)); err != nil && !dryRun {
		fmt.Fprintf(stderr, "checks: cannot find %s under %s\n", helper, root)
		return 127
	}
	for _, name := range names {
		for _, s := range groups[name] {
			select {
			case <-interrupted:
				fmt.Fprintln(stderr, "checks: interrupted")
				return 130
			default:
			}
			words := make([]string, 0, len(s.env)+len(s.argv))
			for _, a := range append(append([]string{}, s.env...), s.argv...) {
				words = append(words, quote(a))
			}
			shown := strings.Join(words, " ")
			if s.dir != "" {
				shown = "(in " + s.dir + ") " + shown
			}
			if dryRun {
				fmt.Fprintf(stdout, "%s: %s\n", name, shown)
				continue
			}
			fmt.Fprintf(stdout, "== %s: %s\n", name, shown)
			argv := []string{"-I", filepath.Join(root, helper)}
			if fresh {
				argv = append(argv, "--fresh")
			}
			cmd := exec.Command("python3", append(append(argv, "--"), s.argv...)...)
			cmd.Dir = filepath.Join(root, s.dir)
			cmd.Stdout, cmd.Stderr = stdout, stderr
			cmd.Env = append(append(os.Environ(), "HIVE_CHECKS_GO_VERSION="+runtime.Version()), s.env...)
			began := time.Now()
			err := cmd.Run()
			code := 0
			var exit *exec.ExitError
			switch {
			case errors.As(err, &exit):
				code = exit.ExitCode()
				if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
					code = 128 + int(status.Signal())
				}
			case err != nil:
				fmt.Fprintf(stderr, "checks: cannot run python3: %v\n", err)
				return 127
			}
			note := ""
			if code == running {
				note = ", already running elsewhere: wait for it and read its log"
			}
			fmt.Fprintf(stdout, "== %s: exit %d%s, %.0f s\n", name, code, note, time.Since(began).Seconds())
			if code != 0 {
				return code
			}
		}
	}
	return 0
}
