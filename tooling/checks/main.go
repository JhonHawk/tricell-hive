// Command checks runs the named check groups of the AGENTS.md «Checks by path»
// table, each command through content/skills/hive-core/scripts/checks/run_check.py,
// which keeps its log and reuses a passing run on an unchanged tree.
//
//	go run ./tooling/checks [--dry-run] [--fresh] <group>... [<path>...]
//
// Paths narrow the skills group to the tests that cover them.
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
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
)

type step struct {
	dir  string
	env  []string
	argv []string
	// alongside starts the step together with the one before it, for commands
	// that share no output and need no result of each other.
	alongside bool
}

func (s step) String() string {
	words := make([]string, 0, len(s.env)+len(s.argv))
	for _, a := range append(append([]string{}, s.env...), s.argv...) {
		words = append(words, quote(a))
	}
	shown := strings.Join(words, " ")
	if s.dir != "" {
		shown = "(in " + s.dir + ") " + shown
	}
	return shown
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

// noBytecode cuts the __pycache__ files the Python tests write into the content
// the Go tests walk and copy at the same time. Scripts started with python3 -I
// ignore it and may still write some.
var noBytecode = []string{"PYTHONDONTWRITEBYTECODE=1"}

// skillTests runs the skill tests in several processes; paths after it narrow
// them to the tests that cover those files.
var skillTests = []string{"python3", "tests/skills/run_parallel.py"}

var groups = map[string][]step{
	"text": {
		{argv: []string{"go", "test", "-count=1", "./tests/content/...", "./integrations/..."}},
		{argv: []string{"go", "test", "-count=1", "-run", "TestRealStagePacketsKeepAMarginUnderTheCap|TestRealContentInstallsHiveCoreAndResolvesEveryGlobalLink|TestRepositoryInstructionAnchorsResolve|TestRepositoryCatalogueInstructionReferences|TestAntigravityRulePartsFromRealGuidanceFitAndReproduceIt", "./tooling/management/"}},
		{argv: []string{"go", "test", "-count=1", "-run", "TestFrozenInputsIncludeRuntimeAndLocalDependencies", "./tooling/package/"}},
		{argv: []string{"go", "test", "-count=1", "-run", "TestVoiceListShowsRepositoryVoices", "./tooling/cli/"}},
	},
	"skills": {{env: noBytecode, argv: skillTests}},
	// The tests of what create-report prints. HIVE_CHECKS_PDF gives them a real
	// browser, which loads the computer: the other groups skip those that need it.
	"pdf":     {{env: append([]string{"HIVE_CHECKS_PDF=1"}, noBytecode...), argv: []string{"python3", "-m", "unittest", "discover", "-s", "tests/skills", "-p", "print_*_test.py"}}},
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
		{alongside: true, env: noBytecode, argv: skillTests},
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
	fmt.Fprintf(w, "usage: go run ./tooling/checks [--dry-run] [--fresh] <group>... [<path>...]\ngroups: %s\npaths, which hold a slash, narrow skills to the tests that cover them\n", strings.Join(names, ", "))
}

// run returns the exit status: 0 when every command passed, the status of the
// first command that failed, 2 for a usage error. A failure stops the commands
// not started yet; those running alongside it end and show their result.
func run(args []string, root string, stdout, stderr io.Writer) int {
	dryRun, fresh := false, false
	var names, paths []string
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
		case strings.Contains(a, "/"):
			paths = append(paths, a)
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
	if len(paths) > 0 && !slices.Contains(names, "skills") {
		fmt.Fprintf(stderr, "checks: paths narrow only the skills group, which was not named: %s\n", strings.Join(paths, " "))
		return 2
	}
	if _, err := os.Stat(filepath.Join(root, helper)); err != nil && !dryRun {
		fmt.Fprintf(stderr, "checks: cannot find %s under %s\n", helper, root)
		return 127
	}
	for _, name := range names {
		steps := groups[name]
		if name == "skills" && len(paths) > 0 {
			steps = slices.Clone(steps)
			steps[0].argv = slices.Concat(steps[0].argv, paths)
		}
		if dryRun {
			for _, s := range steps {
				fmt.Fprintf(stdout, "%s: %s\n", name, s)
			}
			continue
		}
		for len(steps) > 0 {
			select {
			case <-interrupted:
				fmt.Fprintln(stderr, "checks: interrupted")
				return 130
			default:
			}
			end := 1
			for end < len(steps) && steps[end].alongside {
				end++
			}
			if code := runTogether(name, steps[:end], root, fresh, stdout, stderr); code != 0 {
				return code
			}
			steps = steps[end:]
		}
	}
	return 0
}

// runTogether runs the steps at the same time and returns the status of the
// first one, in the listed order, that failed. A single step streams its
// output; each of several writes to a file named at the start, shown whole and
// removed when it ends. A file, unlike a pipe, outlives this process, so a
// helper still records its result and its output stays readable when the
// process is killed.
func runTogether(name string, steps []step, root string, fresh bool, stdout, stderr io.Writer) int {
	if len(steps) == 1 {
		return runStep(name, steps[0], root, fresh, stdout, stderr)
	}
	files := make([]*os.File, len(steps))
	for i := range steps {
		file, err := os.CreateTemp("", "hive-checks-*.out")
		if err != nil {
			fmt.Fprintf(stderr, "checks: cannot create an output file: %v\n", err)
			return 1
		}
		defer os.Remove(file.Name())
		defer file.Close()
		files[i] = file
	}
	type result struct{ index, code int }
	ended := make(chan result)
	for i, s := range steps {
		fmt.Fprintf(stdout, "started with the others: %s\n  output until it ends: %s\n", s, files[i].Name())
		go func() {
			ended <- result{i, runStep(name, s, root, fresh, files[i], files[i])}
		}()
	}
	codes := make([]int, len(steps))
	for range steps {
		r := <-ended
		codes[r.index] = r.code
		if err := show(files[r.index].Name(), stdout); err != nil {
			fmt.Fprintf(stderr, "checks: cannot show the output of %s: %v\n", steps[r.index], err)
		}
	}
	for _, code := range codes {
		if code != 0 {
			return code
		}
	}
	return 0
}

func show(path string, w io.Writer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(w, file)
	return err
}

func runStep(name string, s step, root string, fresh bool, stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "== %s: %s\n", name, s)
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
	return code
}
