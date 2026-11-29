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
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type step struct {
	dir  string
	argv []string
}

const helper = "content/skills/hive-core/scripts/checks/run_check.py"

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
		{argv: []string{"go", "test", "./..."}},
		{argv: []string{"python3", "-m", "unittest", "discover", "-s", "tests/skills", "-p", "*_test.py"}},
	},
}

func main() {
	root, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		fmt.Fprintln(os.Stderr, "checks: run it inside the repository")
		os.Exit(2)
	}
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
	for _, name := range names {
		for _, s := range groups[name] {
			shown := strings.Join(s.argv, " ")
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
			began := time.Now()
			err := cmd.Run()
			code := 0
			var exit *exec.ExitError
			switch {
			case errors.As(err, &exit):
				code = exit.ExitCode()
			case err != nil:
				fmt.Fprintf(stderr, "checks: cannot run python3: %v\n", err)
				return 127
			}
			fmt.Fprintf(stdout, "== %s: exit %d, %.0f s\n", name, code, time.Since(began).Seconds())
			if code != 0 {
				return code
			}
		}
	}
	return 0
}
