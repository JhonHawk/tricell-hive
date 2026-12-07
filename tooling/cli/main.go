// Command hive manages versioned Hive content from this checkout.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"tricell-hive/integrations/grok/readhook"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/version"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "hive:", err)
		var ee *exitError
		if errors.As(err, &ee) {
			os.Exit(ee.code)
		}
		os.Exit(1)
	}
}
func output(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// usageMessage is hive's own top-level usage error. It is unchanged by the
// interface (D14-A): bare `hive` outside a terminal still prints exactly this
// (runBareInterface, tui.go).
const usageMessage = "usage: hive --version | setup | install | plan install|remove | apply --plan FILE | status | recover --state-dir DIR | update | releases | voice list|set|off"

// run resolves --version and --help, then delegates every subcommand to its
// own function. Each subcommand function defines its own flag.FlagSet, so
// its flags and usage text stay local to it.
func run(args []string) error {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println(version.Current)
		return nil
	}
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		printHelp()
		return nil
	}
	if len(args) == 0 {
		return runBareInterface()
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "__hive-update-v1":
		if len(rest) != 0 {
			return fmt.Errorf("internal update accepts no arguments")
		}
		return runReleaseExecutor(os.Stdin, os.Stdout)
	case "setup":
		return runSetup(rest)
	case "install":
		return runInstall(rest)
	case "plan":
		return runPlan(rest)
	case "apply":
		return runApply(rest)
	case "status":
		return runStatus(rest)
	case "recover":
		return runRecover(rest)
	case "update":
		return runUpdate(rest)
	case "releases":
		return runReleases(rest)
	case "voice":
		return runVoice(rest)
	case "doctor":
		return runDoctor(rest, os.Stdout, realDoctorDeps())
	case "models":
		return runModels(rest, os.Stdout)
	case "project":
		return runProject(rest)
	case "view":
		return runView(rest, os.Stdout, realViewDeps())
	case "time":
		return runTime(rest, os.Stdout)
	case "tui":
		return runInterfaceCommand(rest)
	case "hook":
		runHook(rest, os.Stdin)
		return nil
	case "grok-hook":
		runGrokHook(rest, os.Stdin, os.Stdout, readhook.ReadWhole)
		return nil
	default:
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func printHelp() {
	fmt.Println("hive tui [--home DIR] [--state-dir DIR] [--source DIR]  (full-screen interface; bare `hive` in a terminal opens it too; without a terminal use the text commands below)")
	fmt.Println("hive install [--hosts codex,claude,grok,pi,opencode,cursor,antigravity] [--dry-run [--full]]  (interactive installer; --dry-run lists the files that change, --full every path)")
	fmt.Println("hive setup [--home DIR]  (read-only optional Context7 guidance)")
	fmt.Println("hive plan install|remove --hosts codex,claude,grok,pi,opencode,cursor,antigravity --scope user [--out FILE] [--full]\nhive plan install|remove --hosts codex,claude --scope project --root DIR [--out FILE] [--full]  (the targets that change, one line each; --full adds the unchanged targets and the managed text before and after)\nhive apply --plan FILE\nhive status --hosts codex,claude,grok,pi,opencode,cursor,antigravity --scope user [--full]  (per-host counts and problem rows; --full lists every row)\nhive recover [--state-dir DIR]")
	fmt.Println("hive update [--version X.Y.Z | --source DIR [--rev REV]] [--home DIR] [--state-dir DIR] [--dry-run [--full]] [--out FILE]  (update the binary and integrations from a release; explicit source updates require Git)\nhive releases [--home DIR] [--state-dir DIR] [--full]  (the newest 10 retained release snapshots; --full lists all)")
	fmt.Println("hive voice list [--source DIR]  (print each voice's ID and description)\nhive voice set ID [--address sir|name|none] [--name NAME] [--intensity subtle|marked] [--source DIR] [--home DIR] [--state-dir DIR] [--dry-run] [--out FILE]\nhive voice off [--source DIR] [--home DIR] [--state-dir DIR] [--dry-run] [--out FILE]")
	fmt.Println("hive doctor [--home DIR] [--state-dir DIR] [--project DIR] [--full]  (read-only diagnostics: the CLIs, a count per other section and its problems; --project keeps the project section whole, --full prints every line)\nhive models [--home DIR] [--state-dir DIR] [--full]  (read-only: a line per host with its inherited-role count and each override; --full prints the effective model and effort of every role)")
	fmt.Println("hive models set --host H (--role R | --group G) [--model M] [--effort E] [--home DIR] [--state-dir DIR] [--dry-run | --out FILE]\nhive models reset --host H ((--role R | --group G) [--only model|effort] | --all) [--home DIR] [--state-dir DIR] [--dry-run | --out FILE]  (override a role's or a group's model or effort; reset returns to the release's values)")
	printViewHelp(os.Stdout)
	fmt.Println("hive time [--since RFC3339] [--factor 1..3] [--host claude-code|codex|grok|pi (--session-file FILE | --session ID)] [--home DIR] [--state-dir DIR]  (active time of the current session read from its transcript, as JSON)")
	fmt.Println("hive project set [--project DIR] --set 'Key: value'... [--unset Key...] [--dry-run]  (edit the ## Hive section of the repository's AGENTS.md after confirmation)")
}

// readOnlyOptions parses the --home and --state-dir flags that the read-only
// commands share, and fails when the state directory cannot be one: findings
// never fail these commands, only their own errors do. The one exception is
// hive doctor's Project section, whose blocking findings runDoctor turns into
// an error.
func readOnlyOptions(fs *flag.FlagSet, args []string) (management.Options, bool, error) {
	var o management.Options
	fs.StringVar(&o.Home, "home", "", "explicit synthetic home; ignores host environment paths")
	fs.StringVar(&o.StateDir, "state-dir", "", "state directory (default: user Application Support/tricell-hive)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return o, false, nil
		}
		return o, false, err
	}
	if fs.NArg() != 0 {
		return o, false, fmt.Errorf("unexpected positional arguments")
	}
	o.Scope = "user"
	_, stateDir, err := management.NormalizeOptions(o)
	if err != nil {
		return o, false, err
	}
	if info, err := os.Stat(stateDir); err == nil && !info.IsDir() {
		return o, false, fmt.Errorf("state directory %s is not a directory", stateDir)
	}
	return o, true, nil
}

// runDoctor prints the read-only diagnostics with the same text as the views.
func runDoctor(args []string, w io.Writer, deps doctorDeps) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	var project string
	fs.StringVar(&project, "project", "", "project directory whose ## Hive section is checked (default: the current directory)")
	full := fs.Bool("full", false, "print every line of every section, as the Diagnostics view does")
	o, ok, err := readOnlyOptions(fs, args)
	if !ok {
		return err
	}
	explicit := project != ""
	if !explicit {
		if project, err = os.Getwd(); err != nil {
			return err
		}
	}
	report := collectDoctor(o, project, deps)
	if *full {
		renderDoctorText(report, w)
	} else {
		io.WriteString(w, doctorSummaryText(report, explicit))
	}
	// Only the Project section fails the command (D6-A): a blocking finding in
	// a section that exists, and, for an explicit --project, a missing file or
	// section, or a path that cannot be checked (D10-A, D11-A), so audit-harness can tell that its write did not land.
	if report.Project.Blocking || (explicit && (report.Project.Absent || report.Project.Unchecked || report.Project.Err != "")) {
		return errors.New(projectBlockingMessage)
	}
	return nil
}

func runUpdate(args []string) error {
	return update(args, os.Stdin, os.Stdout, terminalInput(os.Stdin))
}

const releasesDefaultLimit = 10

func runReleases(args []string) error {
	var o management.Options
	fs := flag.NewFlagSet("releases", flag.ContinueOnError)
	fs.StringVar(&o.Home, "home", "", "explicit synthetic home; ignores host environment paths")
	fs.StringVar(&o.StateDir, "state-dir", "", "state directory (default: user Application Support/tricell-hive)")
	var full bool
	fs.BoolVar(&full, "full", false, "print every retained release instead of the newest "+strconv.Itoa(releasesDefaultLimit))
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	o.Scope = "user"
	entries, err := management.Releases(o)
	if err != nil {
		return err
	}
	if entries == nil {
		entries = []management.ReleaseEntry{}
	}
	if !full && len(entries) > releasesDefaultLimit {
		kept := entries[:releasesDefaultLimit:releasesDefaultLimit]
		for _, e := range entries[releasesDefaultLimit:] {
			if len(e.Consumers) > 0 {
				kept = append(kept, e)
			}
		}
		fmt.Fprintf(os.Stderr, "showing %d of %d releases (the newest %d and every release in use); use --full for all\n", len(kept), len(entries), releasesDefaultLimit)
		entries = kept
	}
	return output(entries)
}

func runSetup(args []string) error {
	return setup(args, os.Stdout)
}

func runInstall(args []string) error {
	return install(args, os.Stdin, os.Stdout, terminalInput(os.Stdin))
}

// planFlagSet registers the flags shared by plan and status (scope, home,
// root, state-dir, hosts) on a FlagSet named for the given subcommand.
func planFlagSet(name string, o *management.Options, hosts *string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.StringVar(&o.Scope, "scope", "", "user or project (required for plan/status)")
	fs.StringVar(&o.Home, "home", "", "explicit synthetic home; ignores host environment paths")
	fs.StringVar(&o.Root, "root", "", "project root")
	fs.StringVar(&o.StateDir, "state-dir", "", "state directory (default: user Application Support/tricell-hive)")
	fs.StringVar(hosts, "hosts", "", "comma-separated codex,claude,grok,pi,opencode,cursor,antigravity (project scope: codex,claude)")
	return fs
}

func runPlan(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("plan requires install or remove")
	}
	action := args[0]
	args = args[1:]
	var o management.Options
	var hosts, out string
	var full bool
	fs := planFlagSet("plan", &o, &hosts)
	fs.BoolVar(&full, "full", false, "also print each target's managed text before and after")
	fs.StringVar(&o.Source, "source", ".", "source checkout")
	fs.StringVar(&o.ReleaseID, "release", "", "previously installed release hash")
	fs.StringVar(&out, "out", "", "new plan output file")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if hosts != "" {
		o.Hosts = strings.Split(hosts, ",")
	}
	p, err := management.BuildPlan(action, o)
	if err != nil {
		return err
	}
	if action == "install" && o.Scope == "user" {
		if _, err := os.Stat(filepath.Join(p.StateDir, "state.json")); os.IsNotExist(err) {
			fmt.Println("First setup: Context7 is recommended but optional. Run hive setup for local discovery and official install/update guidance; this plan can proceed without it.")
		}
	}
	if out != "" {
		if err = management.SavePlan(out, p); err != nil {
			return err
		}
	}
	// Only managed content is printed: never personal text outside the block.
	listed, changed := 0, 0
	for _, ch := range p.Changes {
		if !full {
			if !contentChanged(ch) {
				continue
			}
			changed++
			if listed == changedFilesShown {
				continue
			}
			listed++
		}
		fmt.Printf("%s %s [%s]\n", action, ch.Target.Path, ch.Target.Kind)
		if !full {
			continue
		}
		if ch.Before != nil {
			printRecord("--- managed before", ch.Before)
		}
		if ch.After != nil {
			printRecord("+++ managed after", ch.After)
		}
	}
	if !full {
		if changed > listed {
			fmt.Printf("… %d more changed targets; use --full to list every target with its managed text\n", changed-listed)
		}
		fmt.Printf("%d of %d targets change\n", changed, len(p.Changes))
	}
	for _, vc := range p.Voice {
		fmt.Printf("%s voice %s\n", action, vc.Path)
		if vc.Before != nil {
			printVoiceSpan("--- managed before", vc.Before)
		}
		if vc.After != nil {
			printVoiceSpan("+++ managed after", vc.After)
		}
	}
	if p.VoiceWarning != "" {
		fmt.Println(p.VoiceWarning)
	}
	fmt.Printf("Plan %s\n", p.ID)
	if out == "" {
		fmt.Println("Preview only; use --out FILE to save an applicable plan.")
	}
	return nil
}

func runApply(args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	var planFile string
	fs.StringVar(&planFile, "plan", "", "saved plan")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if planFile == "" {
		return fmt.Errorf("apply requires --plan")
	}
	data, err := os.ReadFile(planFile)
	if err != nil {
		return err
	}
	if routed, err := routeSavedUpdate(data, os.Stdout, os.Stderr); routed {
		return err
	}
	p, err := management.LoadPlan(planFile)
	if err != nil {
		return err
	}
	// The notes update prints, computed before Apply while the hook entries are
	// not yet in place, and printed on stderr so stdout stays the result. A hook
	// file that changed since the plan was saved drops them: Apply then reports
	// that stale target by its path.
	notes, err := management.HostHookNotes(p)
	if err != nil {
		notes = nil
	}
	notes = append(notes, management.HostHookWarnings(p)...)
	result, err := (management.Engine{}).Apply(p)
	if err != nil {
		return err
	}
	if err := output(map[string]string{"result": result}); err != nil {
		return err
	}
	printHookNotes(os.Stderr, notes)
	return nil
}

func runStatus(args []string) error {
	var o management.Options
	var hosts string
	var full bool
	fs := planFlagSet("status", &o, &hosts)
	fs.BoolVar(&full, "full", false, "print every status row instead of the per-host summary and the problem rows")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if hosts != "" {
		o.Hosts = strings.Split(hosts, ",")
	}
	s, err := management.Status(o)
	if err != nil {
		return err
	}
	if full {
		return output(s)
	}
	return output(summarizeStatus(s))
}

type hostStatusSummary struct {
	Host           string         `json:"host"`
	Rows           int            `json:"rows"`
	Status         map[string]int `json:"status"`
	VersionStatus  map[string]int `json:"version_status,omitempty"`
	ProductVersion map[string]int `json:"product_version,omitempty"`
}

type statusSummary struct {
	Hosts    []hostStatusSummary      `json:"hosts"`
	Problems []management.StatusEntry `json:"problems"`
}

// See the versioned-installation spec, hive status.
func summarizeStatus(rows []management.StatusEntry) statusSummary {
	sum := statusSummary{Hosts: []hostStatusSummary{}, Problems: []management.StatusEntry{}}
	index := map[string]int{}
	for _, r := range rows {
		host := r.Host
		if host == "" {
			host = "shared"
		}
		i, ok := index[host]
		if !ok {
			i = len(sum.Hosts)
			index[host] = i
			sum.Hosts = append(sum.Hosts, hostStatusSummary{Host: host, Status: map[string]int{}, VersionStatus: map[string]int{}, ProductVersion: map[string]int{}})
		}
		h := &sum.Hosts[i]
		h.Rows++
		h.Status[r.Status]++
		if r.VersionStatus != "" {
			h.VersionStatus[r.VersionStatus]++
		}
		if r.ProductVersion != "" {
			h.ProductVersion[r.ProductVersion]++
		}
		switch r.Status {
		case "installed", "retained_shared", "not_installed":
		default:
			sum.Problems = append(sum.Problems, r)
		}
	}
	return sum
}

func runRecover(args []string) error {
	fs := flag.NewFlagSet("recover", flag.ContinueOnError)
	var o management.Options
	fs.StringVar(&o.StateDir, "state-dir", "", "state directory")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments")
	}
	if o.StateDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		o.StateDir, err = management.DefaultStateDir(home, false)
		if err != nil {
			return err
		}
	}
	// recover has no --home/--scope flags of its own: it always targets
	// the real user's own state, mirroring the user-scope resolution
	// just used above to default o.StateDir. Without an explicit scope,
	// NormalizeOptions (inside the adapter factory) refuses every
	// recovery with "explicit scope must be user or project", so no
	// pending onboarding could ever be reconciled from a second
	// terminal.
	o.Scope = "user"
	if routed, err := routePendingUpdate(o.StateDir, os.Stdout, os.Stderr); routed {
		return err
	}
	// RecoverOnboarding (reached through recoverWithAdapterFactory) is
	// the one recovery path (M5): when no onboarding journal is pending
	// it falls back to the core Engine.Recover itself, so this command
	// never branches on management.OnboardingPending on its own.
	result, err := recoverWithAdapterFactory(o, nativeProviderAdapterFactory)
	if err != nil {
		return err
	}
	return output(result)
}

func printRecord(label string, r *management.Record) {
	fmt.Println(label)
	if r.Target.LinkTarget != "" {
		fmt.Printf("symlink -> %s\n", r.Target.LinkTarget)
	} else {
		fmt.Printf("%s\n", r.Managed)
	}
	for _, c := range r.Consumers {
		fmt.Printf("consumer: %s (%s, %s)\n", c.Host, c.Scope, c.Context)
	}
}

func printVoiceSpan(label string, s *management.VoiceSpan) {
	fmt.Println(label)
	fmt.Printf("%s\n", s.Managed)
	for _, c := range s.Consumers {
		fmt.Printf("consumer: %s (%s, %s)\n", c.Host, c.Scope, c.Context)
	}
}

func printViewHelp(w io.Writer) {
	fmt.Fprintln(w, "hive view start [--port N] [--home DIR] [--state-dir DIR]  (start the local viewer; manual retention, no age expiry)\nhive view stop [--home DIR] [--state-dir DIR]\nhive view restart [--home DIR] [--state-dir DIR]  (restart on the same port with the same access token; open tabs keep working)\nhive view open [--session-id ID [--event-id ID]] [--home DIR] [--state-dir DIR]  (open the library or an exact API target)\nhive view status [--home DIR] [--state-dir DIR]  (print protocol v3 work and repository status)\nhive view register [--dir DIR] [--home DIR] [--state-dir DIR]  (register a repository/workspace; needs no server)\nhive view serve [--port N] [--home DIR] [--state-dir DIR]  (run in the foreground)\nhive view contract [--operation NAME | --for FLOW | --list | --section rules | --full]  (offline compact JSON protocol; no flag prints the --list index and how to ask for each part, --full the whole contract; --for research|plan|build|verify|delivery|close|collab prints that flow's brief)\nhive view session|producer|ticket|delivery|candidate|task|wait|event|stage|artifact|document ...  (native protocol v3; local management and recovery use the browser; read `hive view contract --list` for exact commands and --json FILE|-) ")
}
