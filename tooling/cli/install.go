package main

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"tricell-hive/integrations/target"
	"tricell-hive/tooling/distribution"
	"tricell-hive/tooling/management"
	"tricell-hive/tooling/providers"
)

var installerHosts = []string{"antigravity", "claude", "codex", "cursor", "grok", "opencode", "pi"}

// hostBinaries lists, for a host whose executables are not just its own name,
// the programs whose presence on PATH shows its CLI is installed. The first one
// is the CLI itself and reports the version; the others only count as evidence.
// Cursor's CLI is cursor-agent, while the cursor launcher may be the only one
// installed. Both installer detection and Diagnostics read this list.
var hostBinaries = map[string][]string{"cursor": {"cursor-agent", "cursor"}, "antigravity": {"agy"}}

// detectionBinaries returns the executables to look for on PATH for a host.
func detectionBinaries(host string) []string {
	if bins, ok := hostBinaries[host]; ok {
		return bins
	}
	return []string{host}
}

// hostDetected reports whether any of the host's executables is found by lookPath.
func hostDetected(lookPath func(string) (string, error), host string) bool {
	for _, bin := range detectionBinaries(host) {
		if _, err := lookPath(bin); err == nil {
			return true
		}
	}
	return false
}

type hostCandidate struct {
	Name     string
	Detected bool
	// EditorOnly marks a detected host whose CLI executable is missing while a
	// secondary one, such as Cursor's editor launcher, was found. It stays
	// installable.
	EditorOnly bool
	// SwitchedToGrok marks Cursor when cursor-agent runs Grok Build's binary.
	SwitchedToGrok bool
	Registered     bool
	Legacy         bool
	// Offered marks a candidate listed although nothing was looked up: under a
	// synthetic home no executable is detected, so every supported host is a
	// not-detected candidate a view may offer. It selects nothing.
	Offered bool
}

type installTerminal struct {
	reader      *bufio.Reader
	out         io.Writer
	interactive bool
}

// SelectHosts, SelectProviders and Confirm are thin methods
// over the plain-text functions below, which own the printed text.
func (t installTerminal) SelectHosts(candidates []hostCandidate) ([]string, bool, error) {
	return selectInstallerHosts(t, candidates)
}

func (t installTerminal) SelectProviders(offers []providerOffer) ([]providerRequest, bool, error) {
	return selectProviderRequests(t, offers)
}

func (t installTerminal) Confirm(prompt string, allowBack bool) (installDecision, error) {
	return confirmInstall(t, prompt, allowBack)
}

type installDecision int

const (
	installCancelled installDecision = iota
	installApply
	installBack
)

type onboardingAdapter interface {
	Detect(management.Options) ([]providerOffer, error)
	Plan(management.Plan, []providerRequest) (onboardingPreview, error)
	Runner() management.ExternalRunner
}

type providerOffer struct {
	ID     string
	Name   string
	Source string
	// ManualOnly marks a capability whose outcome is manual for this run: the
	// wizard skips the exact-version prompt for it and labels it accordingly.
	ManualOnly bool
	// Unversioned marks an installable capability that always installs the
	// latest version: the wizard asks for no version and says so.
	Unversioned bool
	// DefaultOn marks an executable capability the wizard selects by default;
	// the operator still confirms the plan before anything runs. A manual
	// offer is never DefaultOn.
	DefaultOn bool
	// Effect describes in a few words what a capability that installs no
	// program does, for the wizard's label.
	Effect  string
	Effects []string
}

type providerRequest struct {
	ID      string
	Version string
}

type onboardingPreview struct {
	Steps   []management.ExternalStep
	Details []providerDetail
}

type providerDetail struct {
	ID, Version, Source string
	Effects             []string
}

type onboardingInput struct {
	Options management.Options
	// DryRun mirrors the invocation's --dry-run flag as a plain bool: an
	// adapter that needs to know must read this field, never re-scan raw CLI
	// arguments for it.
	DryRun bool
	// Interactive is true when a person is answering prompts. An adapter that
	// would run a program to detect a requirement does so only then.
	Interactive bool
}

type onboardingAdapterFactory func(onboardingInput) (onboardingAdapter, error)

type installDependencies struct {
	DiscoverHosts func(management.Options) ([]hostCandidate, error)
	RequiredHosts func(management.Options) ([]string, error)
	// Pending reports which of the two independent journals (optional
	// onboarding, or a core transaction) blocks a new operation, so the flow
	// never reads pending.json by name to answer that question itself.
	Pending           func(string) (management.PendingKind, error)
	RecoverOnboarding func(string, onboardingAdapter) (management.OnboardingResult, error)
	RecoverCore       func(string) (string, error)
	AdapterFactory    onboardingAdapterFactory
}

func install(args []string, in io.Reader, out io.Writer, interactive bool) error {
	return installWithAdapterFactory(args, in, out, interactive, nativeProviderAdapterFactory)
}

// installWithAdapterFactory creates a fresh adapter for each invocation. The
// CLI retains no cross-run adapter state.
func installWithAdapterFactory(args []string, in io.Reader, out io.Writer, interactive bool, factory onboardingAdapterFactory) error {
	return installWithDependencies(args, in, out, interactive, defaultInstallDependencies(factory))
}

func defaultInstallDependencies(factory onboardingAdapterFactory) installDependencies {
	return installDependencies{
		DiscoverHosts:     detectInstallerHosts,
		RequiredHosts:     management.RequiredHosts,
		Pending:           management.Pending,
		RecoverOnboarding: recoverInstallOnboarding,
		RecoverCore:       (management.Engine{}).Recover,
		AdapterFactory:    factory,
	}
}

func installWithDependencies(args []string, in io.Reader, out io.Writer, interactive bool, dependencies installDependencies) error {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(out)
	o := management.Options{Scope: "user"}
	var hosts string
	var dry, full bool
	fs.StringVar(&hosts, "hosts", "", "selected CLIs, comma-separated; detected by default")
	fs.StringVar(&o.Home, "home", "", "synthetic home; ignores user paths and executables")
	fs.StringVar(&o.StateDir, "state-dir", "", "private state directory")
	fs.StringVar(&o.Source, "source", ".", "this distribution content")
	fs.BoolVar(&dry, "dry-run", false, "preview changes without applying them")
	fs.BoolVar(&full, "full", false, "with --dry-run, list every destination path instead of the files that change")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("install accepts no positional arguments")
	}
	if hosts != "" {
		for _, h := range strings.Split(hosts, ",") {
			o.Hosts = append(o.Hosts, strings.TrimSpace(h))
		}
	}
	return runInstallFlow(o, dry, full, in, out, interactive, dependencies)
}

// runInstallFlow is the interactive core of a local offline install. It
// receives an Options value (hosts, home, state directory, and a source
// distribution tree), then runs package verification, options normalization,
// the pending-operation check and the onboarding wizard.
func runInstallFlow(o management.Options, dry, full bool, in io.Reader, out io.Writer, interactive bool, dependencies installDependencies) error {
	p := installTerminal{reader: bufio.NewReader(in), out: out, interactive: interactive}
	if err := validateInstallDependencies(dependencies); err != nil {
		return err
	}
	if err := distribution.VerifyIfPackaged(o.Source); err != nil {
		return err
	}
	// explicitStateDir is o's own, pre-normalization StateDir: once
	// NormalizeOptions resolves o.StateDir to some concrete path below, this
	// is the only point that can still tell whether the operator asked for a
	// specific one.
	explicitStateDir := o.StateDir != ""
	_, stateDir, err := management.NormalizeOptions(o)
	if err != nil {
		return err
	}
	o.StateDir = stateDir
	// stillNeeded is ignored here: install's own recovery
	// phrase names the concrete next command unconditionally
	// (TestInstallOfflinePendingRecoveryPointsToInstallScript pins this for a
	// successful recovery too). withRecoverySentence embeds
	// the phrase as its own standalone sentence.
	recoveryText := func(stateDir string, stillNeeded bool) string {
		return installRecoveryPhrase
	}
	if handled, err := handlePendingInstallOperation(o, dry, p, out, recoveryText, dependencies); handled {
		return err
	}
	return runOnboardingWizard(o, dry, full, p, out, explicitStateDir, dependencies)
}

func validateInstallDependencies(dependencies installDependencies) error {
	if dependencies.DiscoverHosts == nil || dependencies.RequiredHosts == nil || dependencies.Pending == nil || dependencies.RecoverOnboarding == nil || dependencies.RecoverCore == nil || dependencies.AdapterFactory == nil {
		return fmt.Errorf("incomplete install dependencies")
	}
	return nil
}

// withRecoverySentence appends recovery as its own trailing sentence onto
// base only when recovery is non-empty, so a caller (the recovery view's
// recoverPending) can omit the whole sentence once nothing more needs
// recovering, while install's own closure, which never
// return "", keep their exact existing wording (matching format and trailing
// period) byte for byte.
func withRecoverySentence(base, recovery string) string {
	if recovery == "" {
		return base
	}
	return base + " " + recovery + "."
}

// handlePendingInstallOperation covers M5: a single Pending call (never a
// direct pending.json read by name) answers whether an optional-onboarding
// journal or a core transaction journal blocks a new operation; onboarding
// takes priority, matching management.Pending's own precedence. handled is
// true whenever the caller must return err as-is (including nil) instead of
// continuing into the host-selection wizard: either a pending recovery was
// resolved (or declined, or deferred by --dry-run) here, or resolving it
// itself failed. recoveryText's stillNeeded argument tells the caller
// whether this particular recovery attempt leaves anything unresolved
// (always false for PendingCore, which only reaches its own call site on
// success; result.Phase != "completed" for PendingOnboarding, which can
// finish "partial").
func handlePendingInstallOperation(o management.Options, dry bool, terminal installTerminal, out io.Writer, recoveryText func(stateDir string, stillNeeded bool) string, dependencies installDependencies) (handled bool, err error) {
	stateDir := o.StateDir
	kind, err := dependencies.Pending(stateDir)
	if err != nil {
		return true, err
	}
	switch kind {
	case management.PendingOnboarding:
		fmt.Fprintf(out, "Optional onboarding is pending. Recovery directory: %s\n", stateDir)
		if dry {
			return true, nil
		}
		decision, err := terminal.Confirm("Reconcile the pending optional steps?", false)
		if err != nil || decision != installApply {
			return true, err
		}
		adapter, err := dependencies.AdapterFactory(newOnboardingInput(o, dry, terminal.interactive))
		if err != nil {
			return true, err
		}
		result, err := dependencies.RecoverOnboarding(stateDir, adapter)
		if err != nil {
			return true, err
		}
		fmt.Fprintln(out, withRecoverySentence(fmt.Sprintf("Onboarding recovery: %s (%s).", result.ID, result.Phase), recoveryText(stateDir, result.Phase != "completed")))
		if result.Phase == "partial" {
			showPartialOnboardingDetail(out, result, true, stateDir, false)
		}
		return true, nil
	case management.PendingCore:
		fmt.Fprintf(out, "An operation is pending. Recovery directory: %s\n", stateDir)
		if dry {
			return true, nil
		}
		decision, err := terminal.Confirm("Recover the pending operation?", false)
		if err != nil || decision != installApply {
			return true, err
		}
		result, err := dependencies.RecoverCore(stateDir)
		if err != nil {
			return true, err
		}
		fmt.Fprintln(out, withRecoverySentence(fmt.Sprintf("Recovery: %s.", result), recoveryText(stateDir, false)))
		return true, nil
	}
	return false, nil
}

// runOnboardingWizard walks the host-selection/summary/consent/apply loop
// once no pending operation blocks it.
func runOnboardingWizard(o management.Options, dry, full bool, terminal installTerminal, out io.Writer, explicitStateDir bool, dependencies installDependencies) error {
	stateDir := o.StateDir
	explicitHosts := len(o.Hosts) > 0

	// Only protocol-aware complete packages adopt the stable release command.
	// Source checkouts and older offline distributions keep their current route.
	var imported *distribution.PreparedRelease
	var command management.UpdateCommand
	manifest, manifestErr := distribution.ReadManifest(o.Source)
	if manifestErr != nil && !os.IsNotExist(manifestErr) {
		return manifestErr
	}
	if manifestErr == nil && manifest.UpdateProtocol != 0 {
		if manifest.UpdateProtocol != distribution.UpdateProtocolVersion {
			return fmt.Errorf("unsupported update protocol; install this version manually")
		}
		root, err := target.Canonical(o.Source)
		if err != nil {
			return err
		}
		store, err := management.ReleasePackageStore(o.Home)
		if err != nil {
			return err
		}
		_, maximum := management.UpdateStateVersions()
		imported, err = distribution.PrepareLocalRelease(root, store, maximum)
		if err != nil {
			return err
		}
		defer imported.Cleanup()
		path, err := management.ManagedCommandPath(o.Home)
		if err != nil {
			return err
		}
		command, err = management.InspectUpdateCommand(path, stateDir)
		if err != nil {
			if os.Getenv("HIVE_INSTALL_TEMPORARY_SOURCE") == "1" {
				return fmt.Errorf("%w; download and extract the complete package, then run ./install.sh for a manual installation", err)
			}
			return fmt.Errorf("%w; verified package executable: %s", err, imported.Binding.PreparationExecutor.Path)
		}
	}
	buildPlan := func(options management.Options, final bool) (management.Plan, error) {
		if imported == nil {
			return management.BuildPlan("install", options)
		}
		if final {
			return management.BuildPackageInstallPlan(options, imported.Binding)
		}
		return management.BuildPackageInstallPreview(options, imported.Binding)
	}

	for {
		if !explicitHosts {
			candidates, err := dependencies.DiscoverHosts(o)
			if err != nil {
				return err
			}
			selected, ok, err := terminal.SelectHosts(candidates)
			if err != nil {
				return err
			}
			if !ok {
				fmt.Fprintln(out, "Cancelled. No changes applied.")
				return nil
			}
			o.Hosts = selected
		}

		expanded, ok, err := expandToRequiredHosts(terminal, out, o, dependencies)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(out, "Cancelled. No changes applied.")
			return nil
		}
		o.Hosts = expanded

		p, err := buildPlan(o, false)
		if err != nil {
			return err
		}
		unchanged, err := management.PlanUnchanged(p)
		if err != nil {
			return err
		}
		adapter, err := dependencies.AdapterFactory(newOnboardingInput(o, dry, terminal.interactive))
		if err != nil {
			return err
		}
		chosen, ok, err := previewInstallOnboarding(terminal, o, p, unchanged, adapter)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Fprintln(out, "Cancelled. No changes applied.")
			return nil
		}
		p, unchanged, preview := chosen.plan, chosen.unchanged, chosen.preview
		showInstallSummary(out, p, preview, dry, unchanged, true, full)
		if imported != nil {
			fmt.Fprintf(out, "Stable Hive command: %s -> %s\n", command.Path, imported.Binding.TargetExecutable.Path)
			fmt.Fprintf(out, "PATH is unchanged. Add %s to PATH if needed, or run %s directly.\n", filepath.Dir(command.Path), command.Path)
		}
		if dry {
			fmt.Fprintln(out, "Preview: installation was not changed.")
			return nil
		}
		decision, err := terminal.Confirm("Apply these changes?", !explicitHosts)
		if err != nil {
			return err
		}
		switch decision {
		case installBack:
			o.Hosts = nil
			continue
		case installCancelled:
			fmt.Fprintln(out, "Cancelled. No changes applied.")
			return nil
		}
		notes, notesErr := management.HostHookNotes(p)
		if notesErr != nil {
			return notesErr
		}
		notes = append(notes, management.HostHookWarnings(p)...)
		var result management.OnboardingResult
		if imported == nil {
			result, err = applyInstallOnboarding(p, preview, adapter)
		} else {
			// Retain only after the one combined core/command consent.
			// The parent coordinator owns the durable core/activation boundary.
			if err = imported.Retain(); err != nil {
				return err
			}
			o.CodexWaitFloor = p.CodexWaitFloor != nil
			// Freeze the consented preview, including its state/destination
			// fingerprints. Replanning here would adopt concurrent edits.
			parent, prepareErr := management.PreparePackageInstallation(p, imported.Binding, command, rand.Text())
			if prepareErr != nil {
				return prepareErr
			}
			_, err = (management.Engine{}).ApplyReleaseUpdate(parent)
			result = management.OnboardingResult{ID: parent.CoreTransactionID, Phase: "completed"}
			if err == nil && len(preview.Steps) > 0 {
				p, err = buildPlan(o, true)
				if err == nil {
					result, err = (management.Engine{}).OnboardPackageProviders(p, preview.Steps, adapter.Runner())
				}
			}
		}
		if ferr := finalizeInstallResult(out, result, err, explicitStateDir, stateDir, false); ferr != nil {
			return ferr
		}
		printHookNotes(out, notes)
		return nil
	}
}

// describeRequiredHosts covers U8's notice: when shared resources force
// additional hosts into the selection, it names them and the affected
// resources, and the consequence of accepting, on out. needsConsent is false,
// with hosts o.Hosts unchanged and nothing printed, when nothing needs
// expanding; otherwise hosts is the full required set the operator must accept.
func describeRequiredHosts(out io.Writer, o management.Options, dependencies installDependencies) (hosts []string, needsConsent bool, err error) {
	required, err := dependencies.RequiredHosts(o)
	if err != nil {
		return nil, false, err
	}
	additional := additionalHosts(o.Hosts, required)
	if len(additional) == 0 {
		return o.Hosts, false, nil
	}
	fmt.Fprintf(out, "Shared resources require selecting: %s\n", strings.Join(additional, ", "))
	sharedHostsOptions := o
	sharedHostsOptions.Hosts = required
	if sharedPlan, err := management.BuildPlan("install", sharedHostsOptions); err == nil {
		if resources := sharedResourceRoots(sharedPlan, additional); len(resources) > 0 {
			fmt.Fprintf(out, "Affected shared resources: %s\n", strings.Join(resources, ", "))
		}
	}
	fmt.Fprintln(out, "Accepting will rewrite those resources too, on already-installed hosts that share them.")
	return required, true, nil
}

// expandToRequiredHosts covers U8: when shared resources force additional
// hosts into the selection, name them, the affected resources, and the
// consequence of accepting, then ask for explicit consent. ok=false means
// the operator declined the expansion (already reported by the caller);
// hosts is o.Hosts unchanged when nothing needs expanding.
func expandToRequiredHosts(terminal installTerminal, out io.Writer, o management.Options, dependencies installDependencies) (hosts []string, ok bool, err error) {
	required, needsConsent, err := describeRequiredHosts(out, o, dependencies)
	if err != nil {
		return nil, false, err
	}
	if !needsConsent {
		return o.Hosts, true, nil
	}
	decision, err := terminal.Confirm("Select all required hosts?", false)
	if err != nil {
		return nil, false, err
	}
	if decision != installApply {
		return nil, false, nil
	}
	return required, true, nil
}

// finalizeInstallResult renders applyInstallOnboarding's outcome (success,
// no-op, or partial) and turns a partial or failed apply into the CLI's own
// error; the core mutation, if any, has already happened by the time this
// runs, so it never decides whether to retry. fromInterface/explicitStateDir
// route every recovery phrase here through recoveryPhraseFor: the CLIs view
// passes true, the install command false.
func finalizeInstallResult(out io.Writer, result management.OnboardingResult, err error, explicitStateDir bool, stateDir string, fromInterface bool) error {
	if err != nil {
		if result.Phase == "partial" {
			showPartialOnboardingDetail(out, result, explicitStateDir, stateDir, fromInterface)
			return fmt.Errorf("optional capabilities incomplete (%s)", result.ID)
		}
		return fmt.Errorf("installation did not complete: %w; %s to check recovery", err, recoveryPhraseFor(fromInterface, explicitStateDir, stateDir))
	}
	if result.ID == "unchanged" {
		// management.Engine.Apply's own literal sentinel ID (no exported
		// constant) for a no-op core with no provider steps: render a
		// distinct user-facing phrase instead of leaking the bare
		// English literal (U10).
		fmt.Fprintln(out, "Hive was already installed and verified (no changes). Open new CLI sessions.")
		return nil
	}
	fmt.Fprintf(out, "Hive installed and verified (%s).\nOpen new CLI sessions.\n", result.ID)
	return nil
}

// installRecoveryPhrase names the concrete next command for a pending or
// interrupted operation, as a lower-case clause fit for embedding mid
// sentence.
const installRecoveryPhrase = "run ./install.sh again"

// recoveryPhraseFor returns the recovery phrase for the caller. Inside the
// full-screen interface (fromInterface true) it names hive recover, which the
// operator can always run directly, instead of ./install.sh, a script this
// process may not have been launched from. When the interface was opened with
// an explicit --state-dir, the phrase names it too, so the operator recovers
// the same, possibly synthetic, state they are looking at rather than the real
// user's default. Outside the interface it returns installRecoveryPhrase and
// ignores explicitStateDir.
func recoveryPhraseFor(fromInterface, explicitStateDir bool, stateDir string) string {
	if fromInterface {
		if explicitStateDir {
			return "run hive recover --state-dir " + shellQuote(stateDir)
		}
		return "run hive recover"
	}
	return installRecoveryPhrase
}

// capitalize upper-cases a phrase's first byte for sentence-initial use,
// without otherwise altering it (every phrase here is plain ASCII).
func capitalize(phrase string) string {
	if phrase == "" {
		return phrase
	}
	return strings.ToUpper(phrase[:1]) + phrase[1:]
}

func newOnboardingInput(o management.Options, dryRun, interactive bool) onboardingInput {
	return onboardingInput{Options: o, DryRun: dryRun, Interactive: interactive}
}

// previewInstallOnboarding's bool result mirrors selectInstallerHosts's own
// ok/cancel signal: false means the operator cancelled (including a genuine
// EOF while entering a capability version), which the caller must report the
// same way as any other cancellation — quietly, with no error and no writes.
//
// The plan comes back rebuilt when the choice changes what the core writes
// (the Codex wait floor): that choice enters the plan through an option, and a
// plan's ID is a hash of its content, so it cannot be added afterwards.
func previewInstallOnboarding(terminal installTerminal, o management.Options, p management.Plan, unchanged bool, adapter onboardingAdapter) (installChoice, bool, error) {
	offers, err := adapter.Detect(o)
	if err != nil {
		return installChoice{}, false, err
	}
	requests, ok, err := terminal.SelectProviders(offers)
	if err != nil || !ok {
		return installChoice{}, ok, err
	}
	p, unchanged, err = planWithWaitFloor(o, p, unchanged, offers, requests)
	if err != nil {
		return installChoice{}, false, err
	}
	preview, err := adapter.Plan(p, requests)
	return installChoice{plan: p, unchanged: unchanged, preview: preview}, true, err
}

// installChoice is what the operator's capability choice leaves to apply.
type installChoice struct {
	plan      management.Plan
	unchanged bool
	preview   onboardingPreview
}

func applyInstallOnboarding(p management.Plan, preview onboardingPreview, adapter onboardingAdapter) (management.OnboardingResult, error) {
	return (management.Engine{}).Onboard(p, preview.Steps, adapter.Runner())
}

func recoverInstallOnboarding(stateDir string, adapter onboardingAdapter) (management.OnboardingResult, error) {
	return (management.Engine{}).RecoverOnboarding(stateDir, adapter.Runner())
}

// recoverWithAdapterFactory keeps command recovery on the same per-invocation
// adapter path as install.
func recoverWithAdapterFactory(o management.Options, factory onboardingAdapterFactory) (management.OnboardingResult, error) {
	adapter, err := factory(newOnboardingInput(o, false, false))
	if err != nil {
		return management.OnboardingResult{}, err
	}
	return recoverInstallOnboarding(o.StateDir, adapter)
}

// legacyScanError is the error of the legacy-installation scan alone. The
// candidates that detectInstallerHosts returns with it are complete except for
// their Legacy flag, so a caller that only lists hosts can still show them,
// while a caller that treats any error as fatal (the installer) is unchanged.
type legacyScanError struct{ err error }

func (e *legacyScanError) Error() string { return e.err.Error() }
func (e *legacyScanError) Unwrap() error { return e.err }

// detectInstallerHosts lists the supported hosts with what is known about
// each. When only the legacy scan fails, it returns the candidates together
// with a *legacyScanError.
func detectInstallerHosts(o management.Options) ([]hostCandidate, error) {
	lookPath := exec.LookPath
	if o.Home != "" {
		lookPath = nil // a synthetic home never detects the real machine's executables
	}
	return discoverInstallerHosts(o, lookPath)
}

// discoverInstallerHosts is detectInstallerHosts with the executable lookup
// passed in; a nil lookPath detects no executable.
func discoverInstallerHosts(o management.Options, lookPath func(string) (string, error)) ([]hostCandidate, error) {
	registered, err := management.RegisteredHosts(o)
	if err != nil {
		return nil, err
	}
	legacy, legacyErr := management.DetectLegacyHosts(o)
	seenRegistered := hostSet(registered)
	seenLegacy := hostSet(legacy)
	cursorHome := ""
	if cfg, _, err := management.NormalizeOptions(o); err == nil {
		cursorHome = cfg.CursorHome
	}
	candidates := make([]hostCandidate, 0, len(installerHosts))
	for _, host := range installerHosts {
		candidate := hostCandidate{Name: host, Registered: seenRegistered[host], Legacy: seenLegacy[host], Offered: lookPath == nil}
		if lookPath != nil {
			candidate.Detected = hostDetected(lookPath, host)
			candidate.EditorOnly = editorOnly(lookPath, host, candidate.Detected)
			candidate.SwitchedToGrok = host == "cursor" && candidate.Detected && !candidate.EditorOnly && cursorSwitchedToGrok(cursorHome, "")
		}
		candidates = append(candidates, candidate)
	}
	if legacyErr != nil {
		return candidates, &legacyScanError{err: legacyErr}
	}
	return candidates, nil
}

// cursorSwitchedToGrok reports that cursor-agent runs Grok Build's binary, as
// `cursor-agent update --channel grok` leaves it: the version line is Grok's,
// or Cursor's switch record <cursor home>/grok-switch.json is active.
// Observed on Cursor CLI with Grok 2.0.7 (2026-12-04), not documented; Hive's
// Cursor files (.mdc rules, agents) do not reach Grok's binary.
func cursorSwitchedToGrok(cursorHome, versionLine string) bool {
	if strings.HasPrefix(versionLine, "grok ") {
		return true
	}
	if cursorHome == "" {
		return false
	}
	f, _, err := openSessionFile(filepath.Join(cursorHome, "grok-switch.json"))
	if err != nil {
		return false
	}
	defer f.Close()
	var record struct {
		State string `json:"state"`
	}
	return json.NewDecoder(io.LimitReader(f, 64<<10)).Decode(&record) == nil && record.State == "active"
}

// cursorSwitchedNote explains a Cursor row whose cursor-agent runs Grok Build.
const cursorSwitchedNote = "cursor: cursor-agent runs Grok Build (cursor-agent update --channel grok), which reads Grok's files, not Cursor's: Hive reaches it through the grok install. --channel cursor switches back."

func selectInstallerHosts(terminal installTerminal, candidates []hostCandidate) ([]string, bool, error) {
	if !terminal.interactive {
		return nil, false, fmt.Errorf("an interactive terminal is required to select hosts; use --hosts to select them explicitly")
	}
	fmt.Fprintln(terminal.out, "Select CLI hosts")
	for i, candidate := range candidates {
		status := "not detected"
		if candidate.Detected {
			status = "executable detected"
		} else if candidate.Registered {
			status = "registered by Hive"
		} else if candidate.Legacy {
			status = "legacy installation detected"
		}
		fmt.Fprintf(terminal.out, "%d. %s (%s)\n", i+1, candidate.Name, status)
	}
	for {
		fmt.Fprint(terminal.out, "Enter host numbers separated by commas, or press Enter to cancel: ")
		line, complete, err := terminal.readLine()
		if err != nil {
			return nil, false, err
		}
		if !complete || strings.TrimSpace(line) == "" {
			return nil, false, nil
		}
		indices := strings.Split(line, ",")
		selected := map[string]bool{}
		var invalid error
		for _, value := range indices {
			var index int
			if _, err := fmt.Sscanf(strings.TrimSpace(value), "%d", &index); err != nil || index < 1 || index > len(candidates) {
				invalid = fmt.Errorf("select host numbers from 1 to %d", len(candidates))
				break
			}
			if selected[candidates[index-1].Name] {
				invalid = fmt.Errorf("duplicate host selection %q", candidates[index-1].Name)
				break
			}
			selected[candidates[index-1].Name] = true
		}
		if invalid != nil {
			// Re-prompt in place instead of ending the whole install: prior
			// answers (there are none yet at this step) are never lost.
			fmt.Fprintln(terminal.out, invalid.Error())
			continue
		}
		result := make([]string, 0, len(selected))
		for host := range selected {
			result = append(result, host)
		}
		sort.Strings(result)
		return result, true, nil
	}
}

// selectProviderRequests returns ok=false only when the operator cancels the
// whole install: a genuine EOF (input ends outright, not merely an empty
// line) while selecting capabilities or entering one's version. Any other
// invalid entry re-prompts in place, showing the same error text the CLI
// always used for it, keeping every earlier capability's already-recorded
// version.
func selectProviderRequests(terminal installTerminal, offers []providerOffer) ([]providerRequest, bool, error) {
	if len(offers) == 0 {
		return nil, true, nil
	}
	if !terminal.interactive {
		return nil, true, nil
	}
	fmt.Fprintln(terminal.out, "Select optional capabilities")
	for i, offer := range offers {
		// A long source name must not push the line past 80 columns.
		label := providerOfferLabel(offer)
		if offer.DefaultOn {
			label += " (selected by default)"
		}
		printLabeled(terminal.out, fmt.Sprintf("%d. ", i+1), label)
	}
	hasDefault := false
	for _, offer := range offers {
		hasDefault = hasDefault || offer.DefaultOn
	}
	prompt := "Enter capability numbers separated by commas, or press Enter to skip: "
	if hasDefault {
		fmt.Fprintln(terminal.out, "Press Enter to accept the default selection, or type none to skip.")
		prompt = "Enter capability numbers separated by commas: "
	}
	for {
		fmt.Fprint(terminal.out, prompt)
		line, complete, err := terminal.readLine()
		if err != nil {
			return nil, false, err
		}
		if !complete {
			return nil, false, nil
		}
		if hasDefault && strings.EqualFold(line, "none") {
			return nil, true, nil
		}
		if line == "" {
			var requests []providerRequest
			for _, offer := range offers {
				if offer.DefaultOn {
					requests = append(requests, providerRequest{ID: offer.ID})
				}
			}
			return requests, true, nil
		}
		indices := strings.Split(line, ",")
		chosen := make([]int, 0, len(indices))
		seen := map[int]bool{}
		var invalid error
		for _, value := range indices {
			var index int
			if _, err := fmt.Sscanf(strings.TrimSpace(value), "%d", &index); err != nil || index < 1 || index > len(offers) || seen[index] {
				invalid = fmt.Errorf("select capability numbers from 1 to %d without duplicates", len(offers))
				break
			}
			seen[index] = true
			chosen = append(chosen, index)
		}
		if invalid != nil {
			fmt.Fprintln(terminal.out, invalid.Error())
			continue
		}
		requests := make([]providerRequest, 0, len(chosen))
		cancelled := false
		for _, index := range chosen {
			offer := offers[index-1]
			if !offerAsksVersion(offer) {
				// A manual outcome needs no version, an unversioned recipe
				// always installs the latest, and an effect-only capability
				// installs no program.
				requests = append(requests, providerRequest{ID: offer.ID})
				continue
			}
			version, ok, err := readProviderVersion(terminal, offer)
			if err != nil {
				return nil, false, err
			}
			if !ok {
				cancelled = true
				break
			}
			requests = append(requests, providerRequest{ID: offer.ID, Version: version})
		}
		if cancelled {
			return nil, false, nil
		}
		return requests, true, nil
	}
}

// offerAsksVersion reports whether choosing the offer needs an exact version.
func offerAsksVersion(o providerOffer) bool {
	return !o.ManualOnly && !o.Unversioned && o.Effect == ""
}

func readProviderVersion(terminal installTerminal, offer providerOffer) (string, bool, error) {
	prompt := fmt.Sprintf("Exact version for %s", offer.Name)
	for {
		fmt.Fprint(terminal.out, prompt+": ")
		version, complete, err := terminal.readLine()
		if err != nil {
			return "", false, err
		}
		if !complete {
			return "", false, nil
		}
		if version == "" {
			fmt.Fprintf(terminal.out, "exact version required for %s\n", offer.Name)
			continue
		}
		return version, true, nil
	}
}

// changedChangeCount counts only the Changes whose Before and After differ,
// or that put back a deleted file (Gone), excluding the no-op entries
// BuildPlan always includes for an already up-to-date resource.
func changedChangeCount(changes []management.Change) int {
	n := 0
	for _, ch := range changes {
		if ch.Gone || !reflect.DeepEqual(ch.Before, ch.After) {
			n++
		}
	}
	return n
}

// mentionDryRunFlag governs the closing "Use --dry-run..." hint: true for
// the commands (install's and update's own --dry-run flag really exists
// there), false when a full-screen view calls this (it has no such flag to
// suggest). A dry run lists the destinations grouped by installRoots plus the
// files that change, and every path only when full is set.
func showInstallSummary(out io.Writer, p management.Plan, preview onboardingPreview, dry, unchanged, mentionDryRunFlag, full bool) {
	// A --source checkout without VERSION or release.json (for example, a
	// partial development tree) leaves p.Product nil; that identifies a
	// development build rather than a defect, and must never be dereferenced.
	productVersion := "development build"
	if p.Product != nil {
		productVersion = p.Product.Version
	}
	fmt.Fprintf(out, "Hive %s · %s\n", productVersion, strings.Join(p.Hosts, ", "))
	// hiveChanged is about the Hive files themselves, not the plan as a
	// whole: a voice-only update leaves every p.Changes entry a no-op
	// (Before == After) while the plan overall is not unchanged (its voice
	// changes are real), and the header and the file count below must both
	// reflect that distinction rather than count every no-op entry.
	hiveChanged := changedChangeCount(p.Changes) > 0 || len(p.Legacy) > 0
	if unchanged {
		msg := "Hive's core is already up to date."
		if len(preview.Details) > 0 {
			msg += "\nThe selected optional capabilities still require confirmation."
		}
		fmt.Fprintln(out, msg)
	} else if !hiveChanged {
		fmt.Fprintln(out, "Hive's core is already up to date.")
	} else if len(p.Legacy) > 0 {
		fmt.Fprintln(out, "Migrate legacy Hive and install the rebuild")
	} else {
		fmt.Fprintln(out, "Install / update")
	}
	fmt.Fprintf(out, "Recovery journals (newest %d kept): %s\n", management.RetainedJournals, filepath.Join(p.StateDir, "transactions"))
	if !hiveChanged {
		fmt.Fprintf(out, "Hive files checked: %d; none change.\n", len(p.Changes))
	} else {
		fmt.Fprintf(out, "Hive files to install or update: %d; legacy changes: %d\n", changedChangeCount(p.Changes), len(p.Legacy))
	}
	if len(p.Voice) > 0 {
		fmt.Fprintf(out, "Voice files to regenerate: %d\n", len(p.Voice))
	}
	if p.VoiceWarning != "" {
		fmt.Fprintln(out, p.VoiceWarning)
	}
	if len(preview.Details) == 0 {
		fmt.Fprintln(out, "Optional capabilities: none selected.")
	}
	for _, detail := range preview.Details {
		if detail.Version != "" {
			fmt.Fprintf(out, "Optional capability: %s %s from %s\n", detail.ID, detail.Version, detail.Source)
		} else {
			fmt.Fprintf(out, "Optional capability: %s from %s\n", detail.ID, detail.Source)
		}
		if len(detail.Effects) > 0 {
			fmt.Fprintln(out, "  Effects:")
			for _, effect := range detail.Effects {
				for _, line := range wrapText(effect, terminalWrapWidth) {
					fmt.Fprintf(out, "    %s\n", line)
				}
			}
		}
	}
	destinations := map[string]bool{}
	changed := map[string]bool{}
	for _, ch := range p.Changes {
		destinations[ch.Target.Path] = true
		if contentChanged(ch) {
			changed[ch.Target.Path] = true
		}
	}
	for _, ch := range p.Legacy {
		destinations[ch.Path] = true
		changed[ch.Path] = true
	}
	// The shared JSON hook files are steps, not Changes: list them too.
	for _, path := range management.HostHookPaths(p) {
		destinations[path] = true
		changed[path] = true
	}
	paths := sortedKeys(destinations)
	shown := installRoots(paths, p.Config)
	if dry && full {
		shown = paths
	}
	for _, path := range shown {
		fmt.Fprintf(out, "  %s\n", path)
	}
	if dry && !full {
		listChangedFiles(out, sortedKeys(changed))
	}
	for _, st := range p.HostHooks {
		if st.Skipped != "" {
			fmt.Fprintf(out, "Warning: %s hooks will be skipped in %s (%s).\n", st.Host, st.Path, st.Skipped)
		}
	}
	for _, line := range piConfigSummaryLines(p.PiSubagentConfig) {
		fmt.Fprintln(out, line)
	}
	if !dry && mentionDryRunFlag {
		fmt.Fprintln(out, "Use --dry-run to preview changed files; --dry-run --full lists every path.")
	}
	fmt.Fprintln(out, "Close these CLI sessions before continuing.")
}

const changedFilesShown = 40

// contentChanged reports whether applying ch rewrites what the target holds:
// a record that differs only by its release ID is a bookkeeping move that
// every update makes on every record, so it does not count.
func contentChanged(ch management.Change) bool {
	if ch.Gone {
		return true
	}
	if ch.Before == nil || ch.After == nil {
		return ch.Before != ch.After
	}
	before, after := *ch.Before, *ch.After
	before.Release, after.Release = "", ""
	return !reflect.DeepEqual(before, after)
}

func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// listChangedFiles prints the files a dry run would write, at most
// changedFilesShown of them, and says how many it left out.
func listChangedFiles(out io.Writer, paths []string) {
	if len(paths) == 0 {
		return
	}
	fmt.Fprintf(out, "Files that change (%d):\n", len(paths))
	for i, path := range paths {
		if i == changedFilesShown {
			fmt.Fprintf(out, "  … %d more; use --full to list every path\n", len(paths)-i)
			break
		}
		fmt.Fprintf(out, "  %s\n", path)
	}
}

// showPartialOnboardingDetail lists every provider step's terminal status so a
// partial outcome is never reported as a single opaque message: the core is
// installed, but the operator must see exactly which optional capability
// needs manual follow-up. stateDir lets nextOnboardingStepAction name a
// concrete recovery command instead of a hard-coded ./install.sh (see
// installRecoveryPhrase).
func showPartialOnboardingDetail(out io.Writer, result management.OnboardingResult, explicitStateDir bool, stateDir string, fromInterface bool) {
	fmt.Fprintf(out, "Partial installation (%s).\n", result.ID)
	fmt.Fprintln(out, "The core was installed; optional capabilities pending:")
	for _, step := range result.Steps {
		fmt.Fprintf(out, "  %s: %s\n", step.Step.ID, step.Status)
		// Repeat the human reason and next action here too, not only in the
		// pre-confirmation summary: this is the last thing the operator sees.
		var decoded providers.Step
		if json.Unmarshal(step.Step.Payload, &decoded) == nil && decoded.ManualReason != "" {
			printLabeled(out, "    Reason: ", decoded.ManualReason)
		}
		if message, tail := stepResultDetail(step); message != "" || len(tail) > 0 {
			if message != "" {
				label := "    Error: "
				if step.Status == management.StepSkipped {
					label = "    Reason: "
				}
				printLabeled(out, label, message)
			}
			for _, line := range tail {
				printLabeled(out, "    > ", line)
			}
		}
		if action := nextOnboardingStepAction(step.Status, explicitStateDir, stateDir, fromInterface); action != "" {
			printLabeled(out, "    Next action: ", action)
		}
	}
}

// printLabeled writes label+text wrapped to 80 columns, indenting continuation
// lines under the text so the label is printed once.
func printLabeled(out io.Writer, label, text string) {
	indent := strings.Repeat(" ", len(label))
	for i, line := range wrapText(text, 80-len(label)) {
		if i == 0 {
			fmt.Fprintf(out, "%s%s\n", label, line)
		} else {
			fmt.Fprintf(out, "%s%s\n", indent, line)
		}
	}
}

// nextOnboardingStepAction turns a provider step's terminal status into the
// concrete next action for the operator, matching design.md's per-provider
// states (pending -> running -> verified|failed|unknown|skipped|auth_pending).
func nextOnboardingStepAction(status string, explicitStateDir bool, stateDir string, fromInterface bool) string {
	recovery := recoveryPhraseFor(fromInterface, explicitStateDir, stateDir)
	switch status {
	case management.StepManual:
		return "Complete the installation following the official instructions, then " + recovery + " to confirm it."
	case management.StepAuthPending:
		return "Complete the pending sign-in, then " + recovery + " to confirm it."
	case management.StepFailed:
		return "Review the error reported by the provider, then " + recovery + " to retry."
	case management.StepUnknown:
		return capitalize(recovery) + " to start recovery; it will not repeat without reconciling the outcome."
	case management.StepSkipped:
		return "This capability was not installed; you may select it again on a future run."
	default:
		return ""
	}
}

func hostSet(hosts []string) map[string]bool {
	set := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		set[host] = true
	}
	return set
}

func additionalHosts(selected, required []string) []string {
	selectedSet := hostSet(selected)
	additional := make([]string, 0, len(required))
	for _, host := range required {
		if !selectedSet[host] {
			additional = append(additional, host)
		}
	}
	sort.Strings(additional)
	return additional
}

// sharedResourceRoots names the shared destinations that pull in a required
// host: every change whose consumers include one of the additional hosts,
// collapsed to the same root directories showInstallSummary already uses so
// the operator sees ".agents" once instead of dozens of individual files.
func sharedResourceRoots(p management.Plan, additional []string) []string {
	additionalSet := hostSet(additional)
	seen := map[string]bool{}
	for _, ch := range p.Changes {
		if ch.After == nil {
			continue
		}
		for _, c := range ch.After.Consumers {
			if additionalSet[c.Host] {
				seen[ch.Target.Path] = true
				break
			}
		}
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return installRoots(paths, p.Config)
}

func installRoots(paths []string, c target.Config) []string {
	roots := []string{c.CodexHome, c.ClaudeHome, c.GrokHome, c.PiHome, c.OpenCodeHome, c.CursorHome, c.AntigravityHome, filepath.Join(c.Home, ".agents"), filepath.Join(c.Home, ".codex"), filepath.Join(c.Home, ".claude"), filepath.Join(c.Home, ".grok"), filepath.Join(c.Home, ".pi", "agent"), filepath.Join(c.Home, ".config", "opencode")}
	sort.Slice(roots, func(i, j int) bool { return len(roots[i]) > len(roots[j]) })
	seen := map[string]bool{}
	for _, path := range paths {
		displayed := path
		for _, root := range roots {
			if root != "" && (path == root || strings.HasPrefix(path, root+string(filepath.Separator))) {
				displayed = root
				break
			}
		}
		seen[displayed] = true
	}
	result := make([]string, 0, len(seen))
	for path := range seen {
		result = append(result, path)
	}
	sort.Strings(result)
	return result
}

// terminalWrapWidth keeps every wrapped detail line at or under 80 columns
// once combined with its indent, for a plain terminal without line wrapping.
const terminalWrapWidth = 74

// wrapText breaks text into lines of at most width columns, splitting only at
// spaces so a source label or sentence is never cut mid-word.
func wrapText(text string, width int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return nil
	}
	lines := make([]string, 0, 1)
	line := words[0]
	for _, word := range words[1:] {
		if len(line)+1+len(word) > width {
			lines = append(lines, line)
			line = word
			continue
		}
		line += " " + word
	}
	lines = append(lines, line)
	return lines
}

func (terminal installTerminal) readLine() (string, bool, error) {
	line, err := terminal.reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", false, err
	}
	if err == io.EOF {
		return "", false, nil
	}
	return strings.TrimSpace(line), true, nil
}

func confirmInstall(terminal installTerminal, prompt string, allowBack bool) (installDecision, error) {
	if !terminal.interactive {
		return installCancelled, fmt.Errorf("an interactive terminal is required to confirm; use --dry-run to inspect")
	}
	if allowBack {
		fmt.Fprintf(terminal.out, "%s [y] apply, [b] back, [N] cancel ", prompt)
	} else {
		fmt.Fprintf(terminal.out, "%s [y/N] ", prompt)
	}
	answer, complete, err := terminal.readLine()
	if err != nil {
		return installCancelled, err
	}
	if !complete {
		return installCancelled, nil
	}
	switch strings.ToLower(answer) {
	case "y", "yes":
		return installApply, nil
	case "b", "back":
		if allowBack {
			return installBack, nil
		}
	}
	return installCancelled, nil
}

// piConfigSummaryLines describes the pi-subagents toolActivation step in the
// install summary: what Hive writes, or why it writes nothing. It never shows
// other text from the file.
func piConfigSummaryLines(st *management.PiSubagentConfigStep) []string {
	if st == nil {
		return nil
	}
	const name = "Pi subagent activation"
	switch st.Status {
	case management.PiConfigWrite:
		return []string{
			fmt.Sprintf("%s: set %q to %s in", name, st.Key, st.Value),
			"  " + st.Path,
			"  Restart open Pi sessions so they start with the subagent tool active.",
		}
	case management.PiConfigApplied:
		return []string{fmt.Sprintf("%s: already set by Hive (%s).", name, st.Value)}
	case management.PiConfigUserSet:
		return []string{fmt.Sprintf("%s: left as you set it (%s).", name, st.Value)}
	case management.PiConfigManual:
		return []string{
			fmt.Sprintf("%s: manual step; Hive does not edit the file:", name),
			"  " + st.Detail + ".",
			fmt.Sprintf("  To activate it, set %q: %s in", st.Key, st.Value),
			"  " + st.Path,
		}
	case management.PiConfigOtherHome:
		return []string{
			fmt.Sprintf("%s: not written; Hive's record is for", name),
			"  " + st.Detail,
		}
	}
	return nil
}
