package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitTestConfig replaces the developer's global Git configuration for every
// git process the tests start, the fixture helpers of main.go and the
// receive-pack of a push to a fixture remote included: a fixed identity and no
// automatic maintenance. The maintenance a commit or a received push starts in
// the background (`git maintenance run --auto` since Git 2.29, `git gc --auto`
// before it) keeps writing under .git after git returns, racing the reads and
// the t.TempDir cleanup that follow. A file, not `-c` options, because git
// does not pass the client's `-c` options to the receive-pack of a local push.
const gitTestConfig = `[user]
	name = t
	email = t@example.com
[maintenance]
	auto = false
[gc]
	auto = 0
[receive]
	autogc = false
`

func TestMain(m *testing.M) {
	os.Exit(runWithIsolatedGit(m))
}

func runWithIsolatedGit(m *testing.M) int {
	dir, err := os.MkdirTemp("", "pilot-git-config-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	config := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(config, []byte(gitTestConfig), 0o600); err != nil {
		panic(err)
	}
	// Repository variables inherited from a Git hook would point the fixtures'
	// git at the hook's repository.
	if gitPath, err := exec.LookPath("git"); err == nil {
		cmd := exec.Command(gitPath, "rev-parse", "--local-env-vars")
		cmd.Dir = os.TempDir()
		listed, err := cmd.Output()
		if err != nil {
			panic(err)
		}
		for _, key := range strings.Fields(string(listed)) {
			os.Unsetenv(key)
		}
	}
	os.Setenv("GIT_CONFIG_GLOBAL", config)
	os.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	return m.Run()
}
