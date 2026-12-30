package management

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"
	"tricell-hive/integrations/agents"
	"tricell-hive/integrations/antigravity"
	"tricell-hive/integrations/claude"
	"tricell-hive/integrations/codex"
	"tricell-hive/integrations/cursor"
	"tricell-hive/integrations/grok"
	"tricell-hive/integrations/mdlinks"
	"tricell-hive/integrations/opencode"
	"tricell-hive/integrations/pi"
	"tricell-hive/integrations/target"
	"unicode/utf8"
)

// skillsDirFor returns the directory skills links point into for host: the
// absolute shared store at user scope, the path relative to the project root at
// project scope, so versioned project files carry no personal path. It is a
// variable so tests can force hosts to disagree.
var skillsDirFor = func(host string, c target.Config) string {
	var dir string
	switch host {
	case "codex":
		dir = codex.SkillsDir(c)
	case "claude":
		dir = claude.SkillsDir(c)
	case "grok":
		dir = grok.SkillsDir(c)
	case "pi":
		dir = pi.SkillsDir(c)
	case "opencode":
		dir = opencode.SkillsDir(c)
	case "cursor":
		dir = cursor.SkillsDir(c)
	case "antigravity":
		dir = antigravity.SkillsDir(c)
	}
	if c.Scope == "project" {
		if rel, err := filepath.Rel(c.Root, dir); err == nil {
			return rel
		}
	}
	return dir
}

// HiveExecutable returns the absolute path of the hive binary that the Grok
// read-whole hook runs: the running executable with symbolic links resolved.
// It is a variable so tests can point it at a regular file outside the
// temporary directory, where the test binary and every t.TempDir() live.
var HiveExecutable = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	return filepath.Clean(exe), nil
}

// checkHookExecutable reports whether path can be written into the Grok hook:
// absolute, clean, a regular file that is not reached through a symbolic link,
// and outside the places where go run keeps its binary, which disappears when
// the command ends.
func checkHookExecutable(path string) error {
	if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fmt.Errorf("invalid hive executable %q: want a clean absolute path", path)
	}
	// The temporary locations come first: a go run binary under them is the
	// common case and its message says what to do.
	if temporaryLocation(path) {
		return fmt.Errorf("the hive binary %s is temporary (go run?); build it with go build and run that binary", path)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("invalid hive executable: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("invalid hive executable %s: not a regular file", path)
	}
	if info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("invalid hive executable %s: no execute permission", path)
	}
	if real, err := filepath.EvalSymlinks(path); err != nil || real != path {
		return fmt.Errorf("invalid hive executable %s: the path crosses a symbolic link", path)
	}
	return nil
}

// temporaryLocation reports whether path is under the temporary directory or
// the Go build cache, compared both as written and with links resolved.
func temporaryLocation(path string) bool {
	roots := []string{os.TempDir(), os.Getenv("GOTMPDIR"), os.Getenv("GOCACHE")}
	if dir, err := os.UserCacheDir(); err == nil {
		roots = append(roots, filepath.Join(dir, "go-build"))
	}
	paths := []string{path}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		paths = append(paths, real)
	} else if real, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		paths = append(paths, filepath.Join(real, filepath.Base(path)))
	}
	for _, root := range roots {
		if root == "" {
			continue
		}
		candidates := []string{filepath.Clean(root)}
		if real, err := filepath.EvalSymlinks(root); err == nil {
			candidates = append(candidates, real)
		}
		for _, candidate := range candidates {
			for _, p := range paths {
				if rel, err := filepath.Rel(candidate, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					return true
				}
			}
		}
	}
	return false
}

// hookExecutableNeeded reports whether a plan for hosts writes the path of the
// hive binary into a hook: every user-scope install registers `hive hook` (or
// the Grok read-whole hook) for each of its hosts.
func hookExecutableNeeded(action, scope string, hosts []string) bool {
	return action == "install" && scope == "user" && len(hosts) > 0
}

func resolve(c target.Config, hosts []string, sources ...string) ([]target.Target, error) {
	var out []target.Target
	for _, h := range hosts {
		var ts []target.Target
		var err error
		switch h {
		case "codex":
			ts, err = codex.Resolve(c, sources...)
		case "claude":
			ts, err = claude.Resolve(c, sources...)
		case "grok":
			ts, err = grok.Resolve(c, sources...)
		case "pi":
			ts, err = pi.Resolve(c, sources...)
		case "opencode":
			ts, err = opencode.Resolve(c, sources...)
		case "cursor":
			ts, err = cursor.Resolve(c, sources...)
		case "antigravity":
			ts, err = antigravity.Resolve(c, sources...)
		default:
			return nil, fmt.Errorf("unsupported host %q", h)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, ts...)
	}
	seen := map[string]bool{}
	for _, t := range out {
		if t.Kind == "symlink" {
			if t.LinkTarget == "" || filepath.IsAbs(t.LinkTarget) {
				return nil, fmt.Errorf("invalid relative link target")
			}
			if err := target.Safe(filepath.Dir(t.Path)); err != nil {
				return nil, err
			}
			if err := target.Safe(filepath.Join(filepath.Dir(t.Path), t.LinkTarget)); err != nil {
				return nil, err
			}
		} else if err := target.Safe(t.Path); err != nil {
			return nil, err
		}
		seen[t.Path] = true
	}
	if _, err := groups(out); err != nil {
		return nil, err
	}
	// Native inheritance may share a physical block; explicit imports still must
	// not inject a second selected instruction file.
	imports := regexp.MustCompile("@([^\\s`]+)")
	checked := map[string]bool{}
	for _, t := range out {
		if t.Kind != "block" || checked[t.Path] {
			continue
		}
		checked[t.Path] = true
		s, err := read(t.Path)
		if err != nil {
			return nil, err
		}
		for _, m := range imports.FindAllSubmatch(s.Data, -1) {
			path := string(m[1])
			if strings.HasPrefix(path, "~/") {
				path = filepath.Join(c.Home, path[2:])
			}
			if !filepath.IsAbs(path) {
				path = filepath.Join(filepath.Dir(t.Path), path)
			}
			if seen[filepath.Clean(path)] {
				return nil, fmt.Errorf("shared instruction import conflict: %s", t.Path)
			}
		}
	}
	return out, nil
}
func loadRelease(o Options, stateDir string) (Release, error) {
	var r Release
	if o.ReleaseID != "" {
		if len(o.ReleaseID) != 64 || strings.ContainsAny(o.ReleaseID, "/\\") {
			return r, fmt.Errorf("invalid release ID")
		}
		if err := decodeFile(filepath.Join(stateDir, "releases", o.ReleaseID+".json"), &r); err != nil {
			return r, err
		}
	} else {
		paths, err := filepath.Glob(filepath.Join(o.Source, "content/skills/*/SKILL.md"))
		if err != nil {
			return r, err
		}
		if err := rejectHandWrittenPolicies(paths); err != nil {
			return r, err
		}
		if err := rejectHandWrittenPackets(paths); err != nil {
			return r, err
		}
		sources := []string{GlobalSource}
		for _, path := range paths {
			relative, err := filepath.Rel(o.Source, path)
			if err != nil {
				return r, err
			}
			sources = append(sources, filepath.ToSlash(relative))
			domains, err := skillDomainFolders(o.Source, path)
			if err != nil {
				return r, err
			}
			for _, leaf := range append(append([]string{}, fixedSkillFolders...), domains...) {
				root := filepath.Join(filepath.Dir(path), leaf)
				if err := collectResources(o.Source, root, &sources); err != nil {
					return r, err
				}
			}
		}
		agentRoot := filepath.Join(o.Source, "content", "agents")
		if err := filepath.WalkDir(agentRoot, func(path string, d fs.DirEntry, walkErr error) error {
			if os.IsNotExist(walkErr) && path == agentRoot {
				return nil
			}
			if walkErr != nil {
				return walkErr
			}
			if d.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlink source: %s", path)
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() || filepath.Ext(path) != ".md" {
				return fmt.Errorf("invalid agent source: %s", path)
			}
			relative, err := filepath.Rel(o.Source, path)
			if err != nil {
				return err
			}
			sources = append(sources, filepath.ToSlash(relative))
			return nil
		}); err != nil {
			return r, err
		}
		plugin, err := read(filepath.Join(o.Source, opencode.ContextLoaderSource))
		if err != nil {
			return r, err
		}
		if plugin.Exists {
			sources = append(sources, opencode.ContextLoaderSource)
		}
		hasAgents := false
		for _, source := range sources {
			if agents.IsSource(source) {
				hasAgents = true
				break
			}
		}
		if hasAgents {
			profiles, err := read(filepath.Join(o.Source, agents.ProfilesSource))
			if err != nil {
				return r, err
			}
			if !profiles.Exists || !utf8.Valid(profiles.Data) || len(bytes.TrimSpace(profiles.Data)) == 0 {
				return r, fmt.Errorf("missing agent profiles")
			}
			r.Profiles, r.Renderer = profiles.Data, agents.Version
		}
		sort.Strings(sources)
		// The global instruction has a stable first position in every release;
		// agents sort before guidance lexically, so do not rely on path order.
		for i, source := range sources {
			if source == GlobalSource {
				copy(sources[1:i+1], sources[:i])
				sources[0] = source
				break
			}
		}
		for _, p := range sources {
			s, err := read(filepath.Join(o.Source, p))
			if err != nil {
				return r, err
			}
			if !s.Exists {
				return r, fmt.Errorf("missing source %s", p)
			}
			r.Files = append(r.Files, Payload{Path: p, Data: s.Data, Mode: uint32(s.Mode)})
		}
		r.ID = releaseID(r)
	}
	return r, validateRelease(r)
}

var resourceExtensions = map[string]bool{".md": true, ".html": true, ".py": true, ".sh": true, ".json": true, ".ts": true, ".mjs": true, ".astro": true, ".mdx": true, ".css": true, ".yaml": true, ".yml": true, ".tsv": true}

func collectResources(source, root string, out *[]string) error {
	if err := target.Safe(root); err != nil {
		return err
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if os.IsNotExist(walkErr) && path == root {
			return nil
		}
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink source: %s", path)
		}
		if d.IsDir() {
			switch d.Name() {
			case "__pycache__", "node_modules", "dist", ".astro":
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("non-regular source: %s", path)
		}
		name := d.Name()
		if !resourceExtensions[filepath.Ext(name)] && name != ".gitignore" {
			return fmt.Errorf("unsupported resource source: %s", path)
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		*out = append(*out, filepath.ToSlash(rel))
		return nil
	})
}
func validSource(source string) bool {
	if source == GlobalSource || source == opencode.ContextLoaderSource || generatedSource(source) {
		return true
	}
	if regexp.MustCompile(`^content/agents/[a-z0-9]+(-[a-z0-9]+)*/[a-z0-9]+(-[a-z0-9]+)*\.md$`).MatchString(source) {
		return true
	}
	return regexp.MustCompile(`^content/skills/[a-z0-9]+(-[a-z0-9]+)*/(SKILL\.md|[a-z0-9]+(-[a-z0-9]+)*/([A-Za-z0-9][A-Za-z0-9._-]*/)*(\.gitignore|[A-Za-z0-9][A-Za-z0-9._-]*\.(md|html|py|sh|json|ts|mjs|astro|mdx|css|yaml|yml|tsv)))$`).MatchString(source)
}
func releaseSources(r *Release) []string {
	sources := []string{}
	if r != nil {
		for _, f := range r.Files {
			if f.Path != GlobalSource {
				sources = append(sources, f.Path)
			}
		}
	}
	return sources
}

// initialLeading is what goes before a block written into a file Hive does
// not own yet: a newline after text that lacks one, or, for the Cursor rule
// file and the Antigravity rule parts Hive creates, the frontmatter that makes
// the host apply them always.
func initialLeading(c target.Config, t target.Target, current []byte) string {
	if len(current) == 0 && t.Path != "" && filepath.Ext(t.Path) == ".mdc" {
		return cursor.RuleFrontmatter
	}
	if _, ok := antigravity.RulePartNumber(c.AntigravityHome, t.Path); ok && t.Kind == "block" && len(current) == 0 {
		return antigravity.RuleFrontmatter
	}
	if len(current) > 0 && !bytes.HasSuffix(current, []byte("\n")) {
		return "\n"
	}
	return ""
}

func payload(r *Release, source string) []byte {
	for _, f := range r.Files {
		if f.Path == source {
			return f.Data
		}
	}
	return nil
}
func payloadMode(r *Release, source string) uint32 {
	for _, f := range r.Files {
		if f.Path == source {
			return f.Mode
		}
	}
	return 0
}
func validateRelease(r Release) error {
	if r.ID != releaseID(r) || len(r.Files) < 1 || r.Files[0].Path != GlobalSource {
		return fmt.Errorf("invalid release fingerprint or file list")
	}
	previous := ""
	entries := map[string]bool{}
	agentNames := map[string]bool{}
	for _, f := range r.Files {
		entries[f.Path] = true
	}
	for _, f := range r.Files {
		if generatedSource(f.Path) {
			return fmt.Errorf("invalid source %s: generated by the manager", f.Path)
		}
		if !validSource(f.Path) || (f.Path != GlobalSource && f.Path <= previous) || !utf8.Valid(f.Data) || len(bytes.TrimSpace(f.Data)) == 0 {
			return fmt.Errorf("invalid source %s", f.Path)
		}
		if strings.HasPrefix(f.Path, "content/skills/") {
			parts := strings.Split(f.Path, "/")
			entry := strings.Join(parts[:3], "/") + "/SKILL.md"
			if !entries[entry] {
				return fmt.Errorf("missing skill entrypoint: %s", entry)
			}
		}
		if agents.IsSource(f.Path) {
			name := strings.TrimSuffix(filepath.Base(f.Path), ".md")
			if agentNames[name] {
				return fmt.Errorf("duplicate agent name: %s", name)
			}
			agentNames[name] = true
			if r.Renderer == "" {
				return fmt.Errorf("agent release missing renderer")
			}
			if err := agents.Validate(f.Path, f.Data, r.Profiles); err != nil {
				return err
			}
		}
		if f.Path != GlobalSource {
			previous = f.Path
		}
		if bytes.Contains(f.Data, []byte(Begin)) || bytes.Contains(f.Data, []byte(End)) ||
			bytes.Contains(f.Data, []byte(VoiceBegin)) || bytes.Contains(f.Data, []byte(VoiceEnd)) {
			return fmt.Errorf("reserved source delimiter")
		}
	}
	if r.Renderer != "" && (r.Renderer != agents.Version || len(r.Profiles) == 0) {
		return fmt.Errorf("unsupported agent renderer")
	}
	if entries[opencode.ContextLoaderSource] {
		if _, _, err := renderContextLoader(&r); err != nil {
			return err
		}
	}
	domains, err := releaseDomains(r)
	if err != nil {
		return err
	}
	packets, err := stagePacketPayloads(r)
	if err != nil {
		return err
	}
	r.Files = append(append([]Payload{}, r.Files...), packets...)
	return validateInstructionReferences(r, domains)
}

func renderContextLoader(r *Release) ([]byte, []byte, error) {
	files := make(map[string][]byte, len(r.Files))
	for _, f := range r.Files {
		files[f.Path] = f.Data
	}
	return opencode.RenderContextLoader(payload(r, opencode.ContextLoaderSource), files)
}
func BuildPlan(action string, o Options) (Plan, error) {
	return buildPlan(action, o, nil)
}

// buildPlan is BuildPlan with an optional adjust hook. It runs on the plan once
// the release, the product identity and the inherited model overrides are set
// and before any change is computed, so BuildModelsPlan can replace a CLI's
// overrides and keep its receipt without a second planning pass.
func buildPlan(action string, o Options, adjust func(*Plan, State) error) (Plan, error) {
	var p Plan
	if action != "install" && action != "remove" {
		return p, fmt.Errorf("action must be install or remove")
	}
	hosts, err := validateHosts(o.Hosts)
	if err != nil {
		return p, err
	}
	c, dir, err := normalize(o)
	if err != nil {
		return p, err
	}
	if err := checkUpdatePending(dir); err != nil {
		return p, err
	}
	if err := checkOnboarding(dir); err != nil {
		return p, err
	}
	if pending, err := read(filepath.Join(dir, "pending.json")); err != nil {
		return p, err
	} else if pending.Exists {
		return p, fmt.Errorf("unfinished operation: recover first")
	}
	state, sh, err := readState(dir)
	if err != nil {
		return p, err
	}
	p = Plan{Version: stateVersion, Action: action, Config: c, Hosts: hosts, StateDir: dir, StateHash: sh}
	if o.updatePackage != nil {
		p.ReleaseUpdate = !o.packageInstall
		p.PackageInstall = o.packageInstall
		p.UpdatePackage = o.updatePackage
		p.previewUpdate = !o.packageInstall || o.packagePreview
		p.Executable = o.updatePackage.TargetExecutable.Path
	}
	if hookExecutableNeeded(action, c.Scope, hosts) {
		if p.Executable == "" {
			p.Executable, err = HiveExecutable()
		}
		if err != nil {
			return p, fmt.Errorf("resolve the hive executable: %w", err)
		}
		if err = checkPlanExecutable(p); err != nil {
			return p, err
		}
	}
	if action == "install" {
		r, err := loadRelease(o, dir)
		if err != nil {
			return p, err
		}
		p.Release = &r
		p.Product, err = productFromSource(o, r, state)
		if err != nil {
			return p, err
		}
		// Every install, update and rollback applies the overrides again.
		if c.Scope == "user" {
			p.ModelOverrides = copyOverrides(state.ModelOverrides)
		}
	}
	if adjust != nil {
		if err = adjust(&p, state); err != nil {
			return p, err
		}
	}
	if err = scanMigration(&p, state); err != nil {
		return p, err
	}
	gs, err := desiredResources(c, hosts, state, action, p.Release)
	if err != nil {
		return p, err
	}
	checkedBundles := map[string]bool{}
	for _, g := range gs {
		t := g.Target
		s, err := overlayRead(p, t, g.Replaces != nil)
		if err != nil {
			return p, err
		}
		ch := Change{Target: t, Expected: finger(s), Replaces: g.Replaces}
		if old, ok := state.Records[t.Path]; ok {
			if old.Target != t {
				return p, fmt.Errorf("resource owned by a different target")
			}
			ch.Before = &old
			// Content the user deleted by hand is reinstalled, or removed
			// without writing; edited content stays an ownership error.
			ch.Gone = g.Replaces == nil && isMissing(owned(s, old, hiveMarkers))
		}
		if action == "remove" && ch.Before == nil && s.Exists {
			a, _, parseErr := blockRange(s.Data, hiveMarkers)
			if t.Kind != "block" || parseErr != nil || a >= 0 {
				return p, fmt.Errorf("unowned resource preserved: %s", t.Path)
			}
		}
		if action == "install" && ch.Before == nil && t.Kind == "hook" && s.Exists {
			return p, fmt.Errorf("unowned hook collision: %s", t.Path)
		}
		// A rule part Hive did not create would get a block without the
		// always_on frontmatter, so a file with content under its name stops
		// the install instead of being rewritten.
		if _, isPart := antigravity.RulePartNumber(c.AntigravityHome, t.Path); isPart && action == "install" && ch.Before == nil && s.Exists && len(s.Data) > 0 {
			return p, fmt.Errorf("unowned Antigravity rule file: %s; Hive writes its guidance parts under that name, so rename or remove the file and retry", t.Path)
		}
		if action == "install" && ch.Before == nil && (t.Kind == "skill" || t.Kind == "agent") {
			if t.Kind == "agent" && s.Exists {
				return p, fmt.Errorf("unowned agent file: %s", t.Path)
			}
			if t.Kind == "agent" {
				goto nextRecord
			}
			parts := strings.Split(t.Source, "/")
			bundle := t.Path
			for range parts[3:] {
				bundle = filepath.Dir(bundle)
			}
			entry := filepath.Join(bundle, "SKILL.md")
			if _, owned := state.Records[entry]; !owned && !checkedBundles[bundle] {
				err := filepath.WalkDir(bundle, func(path string, d fs.DirEntry, walkErr error) error {
					if os.IsNotExist(walkErr) && path == bundle {
						return nil
					}
					if walkErr != nil {
						return walkErr
					}
					if deletedByLegacy(p, path) {
						return nil
					}
					if d.IsDir() {
						return nil
					}
					return fmt.Errorf("unowned skill directory: %s", bundle)
				})
				if err != nil {
					return p, err
				}
			}
			checkedBundles[bundle] = true
			if s.Exists {
				return p, fmt.Errorf("unowned skill file: %s", t.Path)
			}
		}
	nextRecord:
		ch.After, err = nextRecord(p, g, ch.Before, s, ch.Gone)
		if err != nil {
			return p, err
		}
		if _, err = transformResource(s, ch, p.Action); err != nil {
			return p, err
		}
		p.Changes = append(p.Changes, ch)
	}
	if err := addVoiceChanges(&p, o, state); err != nil {
		return p, err
	}
	if err := planPiPackage(&p); err != nil {
		return p, err
	}
	if err := planPiSubagentConfig(&p, state); err != nil {
		return p, err
	}
	if err := planCodexWaitFloor(&p, o, state); err != nil {
		return p, err
	}
	if err := planHostHooks(&p, state); err != nil {
		return p, err
	}
	p.ID = planID(p)
	return p, nil
}

func planPiPackage(p *Plan) error {
	if p.ReleaseUpdate {
		p.PiPackage = nil
		return releasePiPreflight(*p)
	}
	if p.Action != "install" || p.Config.Scope != "user" {
		return nil
	}
	hasPi := false
	for _, h := range p.Hosts {
		if h == "pi" {
			hasPi = true
			break
		}
	}
	if !hasPi {
		return nil
	}
	path := filepath.Join(p.Config.PiHome, "settings.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			p.PiPackage = &PiPackageStep{Action: PackageInstall, Source: pi.HiveSubagentsSource, AddedByHive: true}
			return nil
		}
		return err
	}
	d, err := pi.ClassifySubagents(data)
	if err != nil {
		return err
	}
	switch d.Status {
	case pi.Absent:
		p.PiPackage = &PiPackageStep{Action: PackageInstall, Source: pi.HiveSubagentsSource, AddedByHive: true}
	case pi.Present:
		p.PiPackage = &PiPackageStep{Action: PackageOmit, Source: d.Source}
	case pi.Conflict:
		return fmt.Errorf("pi-subagents conflict: extensions: [] or a filter that does not load the extension")
	default:
		return fmt.Errorf("pi-subagents: unknown status")
	}
	return nil
}

// overrideRenderError names the CLI and role of a role that has an override and
// failed to render. Only an error that comes from the override gets the way out:
// dropping it does nothing for a problem in the release itself.
func overrideRenderError(host, role string, err error) error {
	var oe *agents.OverrideError
	if errors.As(err, &oe) {
		return fmt.Errorf("%s %s: %w; run hive models reset --host %s --role %s", host, role, err, host, role)
	}
	return fmt.Errorf("%s %s: %w", host, role, err)
}

// nextRecord returns the record a plan leaves for g. gone marks an install or
// update of content that was deleted by hand: the record is then rebuilt as
// for a fresh installation (whether Hive created the file, the separator
// before the block) while keeping the consumers registered so far.
func nextRecord(p Plan, g resource, old *Record, s snapshot, gone bool) (*Record, error) {
	if p.Action == "remove" || g.Retire {
		if old == nil {
			return nil, nil
		}
		next := *old
		next.Consumers = subtractConsumers(old.Consumers, g.Consumers)
		if len(next.Consumers) == 0 {
			return nil, nil
		}
		return &next, nil
	}
	r := Record{Target: g.Target, Release: p.Release.ID, CreatedFile: !s.Exists, Consumers: g.Consumers}
	if g.Target.Kind == "skill" || g.Target.Kind == "agent" || g.Target.Kind == "plugin" {
		r.Mode = payloadMode(p.Release, g.Target.Source)
	}
	if generatedSkillPolicy(g.Target.Source) {
		// The file is generated, so it takes the mode of the entry it belongs to.
		entry, _ := strings.CutSuffix(g.Target.Source, "/"+codex.SkillPolicyFile)
		r.Mode = payloadMode(p.Release, entry+"/SKILL.md")
	}
	if generatedStagePacket(g.Target.Source) {
		// A packet takes the mode of the entry of the flow it belongs to.
		r.Mode = payloadMode(p.Release, path.Dir(g.Target.Source)+"/SKILL.md")
	}
	if g.Target.Kind == "hook" {
		r.Mode = 0644
	}
	if old != nil {
		if !gone {
			r.CreatedFile = old.CreatedFile
			r.Leading = old.Leading
		}
		r.Consumers = sortedConsumers(append(append([]Consumer{}, old.Consumers...), g.Consumers...))
	}
	switch g.Target.Kind {
	case "block":
		var text []byte
		for _, c := range g.Consumers {
			rewritten := []byte(mdlinks.RewriteSkillLinks(string(payload(p.Release, g.Target.Source)), skillsDirFor(c.Host, p.Config)))
			if part, isPart, err := antigravityRulePart(p.Config, p.Release, g.Target); err != nil {
				return nil, err
			} else if isPart {
				rewritten = []byte(part)
			}
			if text != nil && !bytes.Equal(text, rewritten) {
				return nil, fmt.Errorf("shared block rendering differs by host: %s", g.Target.Path)
			}
			text = rewritten
		}
		r.Managed = managedBlock(text, s.Data, hiveMarkers)
		if old == nil || gone {
			r.Leading = initialLeading(p.Config, g.Target, s.Data)
		}
	case "skill":
		if generatedSkillPolicy(g.Target.Source) {
			body, err := renderSkillPolicy(g.Target, p)
			if err != nil {
				return nil, err
			}
			r.Managed = body
			break
		}
		if generatedStagePacket(g.Target.Source) {
			body, err := renderStagePacket(g.Target, p)
			if err != nil {
				return nil, err
			}
			r.Managed = body
			break
		}
		r.Managed = payload(p.Release, g.Target.Source)
	case "plugin":
		if g.Target.Source != opencode.ContextLoaderSource || p.Config.Scope != "user" {
			return nil, fmt.Errorf("invalid OpenCode plugin resource")
		}
		script, metadata, err := renderContextLoader(p.Release)
		if err != nil {
			return nil, err
		}
		r.Managed = script
		if filepath.Base(g.Target.Path) == "context-loader.json" {
			r.Managed = metadata
			r.Mode = 0600
		}
	case "hook":
		body, err := renderGeneratedHook(g.Target, p)
		if err != nil {
			return nil, err
		}
		r.Managed = body
	case "agent":
		if p.Release.Renderer != agents.Version {
			return nil, fmt.Errorf("agent renderer version changed; regenerate plan")
		}
		var rendered []byte
		role := strings.TrimSuffix(path.Base(g.Target.Source), ".md")
		for _, c := range g.Consumers {
			var override *ModelOverride
			if v, ok := p.ModelOverrides[c.Host][role]; ok {
				override = &v
			}
			body, err := agents.Render(g.Target.Source, payload(p.Release, g.Target.Source), p.Release.Profiles, c.Host, skillsDirFor(c.Host, p.Config), override)
			if err != nil {
				if override != nil {
					return nil, overrideRenderError(c.Host, role, err)
				}
				return nil, err
			}
			if rendered != nil && !bytes.Equal(rendered, body) {
				return nil, fmt.Errorf("shared agent rendering differs by host: %s", g.Target.Path)
			}
			rendered = body
		}
		if err := agents.Validate(g.Target.Source, payload(p.Release, g.Target.Source), p.Release.Profiles); err != nil {
			return nil, err
		}
		r.Managed = rendered
	case "symlink":
		r.CreatedFile = true
	default:
		return nil, fmt.Errorf("unsupported resource kind")
	}
	if old != nil && len(subtractConsumers(old.Consumers, g.Consumers)) > 0 {
		if !bytes.Equal(old.Managed, r.Managed) || old.Target.LinkTarget != r.Target.LinkTarget {
			return nil, fmt.Errorf("shared resource update requires all consumers in --hosts: %s", g.Target.Path)
		}
		r.Release = old.Release
	}
	return &r, nil
}

// resolvePlanPath resolves a caller-chosen plan file. Safe rejects a symlink
// ancestor, and on macOS the default temporary directory is under /var, which
// is one. Opening the resolved path keeps a later swap of the original link
// from redirecting the file. Managed install paths do not use this helper.
func resolvePlanPath(path string) (string, error) {
	resolved, err := target.Canonical(path)
	if err != nil {
		return "", err
	}
	if err := target.Safe(resolved); err != nil {
		return "", err
	}
	return resolved, nil
}

func SavePlan(path string, p Plan) error {
	if len(p.Legacy) > 0 {
		return fmt.Errorf("legacy migration plans contain private configuration; use hive install to preview and apply in one session")
	}
	resolved, err := resolvePlanPath(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(resolved); err == nil {
		return fmt.Errorf("plan output already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.OpenFile(resolved, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(encode(p))
	ce := f.Close()
	if err == nil {
		err = ce
	}
	return err
}
func LoadPlan(path string) (Plan, error) {
	var p Plan
	path, err := resolvePlanPath(path)
	if err != nil {
		return p, err
	}
	err = decodeFile(path, &p)
	if err != nil {
		return p, err
	}
	if p.Version != stateVersion || p.ID != planID(p) {
		return p, fmt.Errorf("invalid or legacy plan; regenerate with the current manager")
	}
	return p, nil
}

var sourceCommitPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// BindSourceCommit attaches the Git commit a plan's source was extracted
// from and recomputes the plan ID.
func BindSourceCommit(plan Plan, commit string) (Plan, error) {
	if !sourceCommitPattern.MatchString(commit) {
		return Plan{}, fmt.Errorf("invalid source commit %q", commit)
	}
	plan.SourceCommit = commit
	plan.ID = planID(plan)
	return plan, nil
}

// validateResolution checks what another process can change on disk while a
// plan is applied: the roots, the hook executable or retained package, the Pi
// declaration a release update needs, and the overrides, imports and links that
// decide each destination. Everything else validatePlan checks comes from the
// plan and the state in memory, which Apply validates once under its lock.
func validateResolution(p Plan, state State) ([]resource, error) {
	if p.ReleaseUpdate {
		if err := releasePiPreflight(p); err != nil {
			return nil, err
		}
	}
	for _, path := range p.roots() {
		if err := target.Safe(path); err != nil {
			return nil, err
		}
	}
	if hookExecutableNeeded(p.Action, p.Config.Scope, p.Hosts) {
		if err := checkPlanExecutable(p); err != nil {
			return nil, err
		}
	}
	if p.Action == "voice" {
		return nil, nil
	}
	gs, err := desiredResources(p.Config, p.Hosts, state, p.Action, p.Release)
	if err != nil {
		return nil, err
	}
	if len(gs) != len(p.Changes) {
		return nil, fmt.Errorf("changed target resolution")
	}
	for i, g := range gs {
		if ch := p.Changes[i]; ch.Target != g.Target || !reflect.DeepEqual(ch.Replaces, g.Replaces) {
			return nil, fmt.Errorf("changed target resolution")
		}
	}
	return gs, nil
}

func (p Plan) roots() []string {
	return []string{p.Config.Home, p.Config.CodexHome, p.Config.ClaudeHome, p.Config.GrokHome, p.Config.PiHome, p.Config.OpenCodeHome, p.Config.CursorHome, p.Config.AntigravityHome, p.StateDir}
}

func validatePlan(p Plan, state State) error {
	if p.ReleaseUpdate {
		if p.Action != "install" || p.Config.Scope != "user" || p.UpdatePackage == nil || p.PiPackage != nil || p.CodexWaitFloor != nil || p.PiSubagentConfig != nil {
			return fmt.Errorf("invalid release update core plan; repair providers separately with hive install")
		}
	} else if p.PackageInstall {
		if p.Action != "install" || p.Config.Scope != "user" || p.UpdatePackage == nil {
			return fmt.Errorf("invalid package install core plan")
		}
	} else if p.UpdatePackage != nil {
		return fmt.Errorf("unexpected update package")
	}
	// Plans saved before Cursor or Antigravity support omit cursor_home or
	// antigravity_home; they are rejected so the current manager regenerates them.
	if p.Version != stateVersion || p.ID != planID(p) || p.Config.CursorHome == "" || p.Config.AntigravityHome == "" {
		return fmt.Errorf("invalid or legacy plan; regenerate with the current manager")
	}
	if p.SourceCommit != "" && !sourceCommitPattern.MatchString(p.SourceCommit) {
		return fmt.Errorf("invalid plan source commit")
	}
	var err error
	if p.Action == "voice" {
		if len(p.Hosts) != 0 {
			return fmt.Errorf("invalid plan hosts")
		}
	} else {
		h, herr := validateHosts(p.Hosts)
		if herr != nil || !reflect.DeepEqual(h, p.Hosts) {
			return fmt.Errorf("invalid plan hosts")
		}
	}
	if p.Config.Scope != "user" && p.Config.Scope != "project" {
		return fmt.Errorf("invalid plan scope")
	}
	for _, path := range p.roots() {
		if path == "" || !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return fmt.Errorf("invalid root")
		}
	}
	if !hookExecutableNeeded(p.Action, p.Config.Scope, p.Hosts) && p.Executable != "" {
		return fmt.Errorf("unexpected hive executable in the plan")
	}
	if p.Config.Scope == "project" && (!filepath.IsAbs(p.Config.Root) || filepath.Clean(p.Config.Root) != p.Config.Root) {
		return fmt.Errorf("invalid project root")
	}
	if p.Action == "install" {
		if p.Release == nil {
			return fmt.Errorf("release missing")
		}
		if err = validateRelease(*p.Release); err != nil {
			return err
		}
	} else if p.Action == "voice" {
		if p.Release != nil || len(p.Changes) != 0 || len(p.Voice) == 0 {
			return fmt.Errorf("invalid plan action")
		}
	} else if p.Action != "remove" || p.Release != nil {
		return fmt.Errorf("invalid plan action")
	}
	if p.Product != nil {
		if p.Release == nil {
			return fmt.Errorf("product identity requires a release")
		}
		if err := validateProduct(p.Product, state, p.Release.ID); err != nil {
			return err
		}
	}
	if err := validateModelOverrides(p, state); err != nil {
		return err
	}
	if err := validateCodexWaitFloor(p); err != nil {
		return err
	}
	if err := validatePiSubagentConfig(p); err != nil {
		return err
	}
	if err := validateHostHooks(p); err != nil {
		return err
	}
	gs, err := validateResolution(p, state)
	if err != nil {
		return err
	}
	if p.Action != "voice" {
		for i, g := range gs {
			ch := p.Changes[i]
			var old *Record
			if r, ok := state.Records[g.Target.Path]; ok {
				old = &r
			}
			if !reflect.DeepEqual(old, ch.Before) {
				return fmt.Errorf("stale ownership")
			}
			// Reconstruct consumer and release decisions independently of the proposed
			// records. Preserve the frozen newline choice and verify it against payload.
			s := snapshot{Exists: ch.Expected.Exists}
			if ch.After != nil && bytes.Contains(ch.After.Managed, []byte("\r\n")) {
				s.Data = []byte("\r\n")
			}
			// A gone install is written as a fresh installation, so its separator
			// is checked like one; a gone remove keeps the recorded separator.
			freshGone := ch.Gone && p.Action != "remove"
			expected, err := nextRecord(p, g, old, s, ch.Gone)
			if err != nil {
				return err
			}
			if expected != nil && ch.After != nil {
				if old == nil || freshGone {
					expected.Leading = ch.After.Leading
				}
				if expected.Leading != "" && expected.Leading != "\n" && expected.Leading != cursor.RuleFrontmatter && expected.Leading != antigravity.RuleFrontmatter {
					return fmt.Errorf("invalid separator")
				}
			}
			if !reflect.DeepEqual(expected, ch.After) {
				return fmt.Errorf("invalid ownership or release payload")
			}
			// Fresh reads are for metadata checking only. During Apply some resources
			// already contain their after-image, so never infer new ownership here.
			current, err := overlayRead(p, g.Target, g.Replaces != nil)
			if err != nil {
				return err
			}
			if finger(current) == ch.Expected && ch.After != nil && (old == nil || freshGone) && g.Target.Kind == "block" {
				if ch.After.Leading != initialLeading(p.Config, g.Target, current.Data) {
					return fmt.Errorf("invalid initial ownership")
				}
			}
		}
	}
	return validateVoiceChanges(p, state)
}

// validateVoiceChanges checks every VoiceChange in p, for install, remove
// and voice plans alike: each new span is exactly one well-formed voice
// block with no stray marker, and each Before matches the currently
// registered span (or its absence), rejecting a stale or tampered plan
// before any write (see design.md "Plan validation" (archived heading "Validación del plan")).
func validateVoiceChanges(p Plan, state State) error {
	if p.VoiceSetting != nil {
		if err := validateVoiceSettingShape(*p.VoiceSetting); err != nil {
			return fmt.Errorf("invalid voice setting: %w", err)
		}
	}
	seen := map[string]bool{}
	for _, vc := range p.Voice {
		if seen[vc.Path] {
			return fmt.Errorf("duplicate voice change: %s", vc.Path)
		}
		seen[vc.Path] = true
		if skipsVoice(p.Config, vc.Path) {
			return fmt.Errorf("voice change on an Antigravity rule part after the first: %s", vc.Path)
		}
		if !voicePathIsRegisteredHiveBlock(p, state, vc.Path) {
			return fmt.Errorf("voice change on an unregistered path: %s", vc.Path)
		}
		if vc.After != nil {
			if err := validateVoicePayload(vc.After.Managed); err != nil {
				return fmt.Errorf("%s: %w", vc.Path, err)
			}
		}
		var old *VoiceSpan
		if s, ok := state.VoiceSpans[vc.Path]; ok {
			old = &s
		}
		if !reflect.DeepEqual(old, vc.Before) {
			return fmt.Errorf("stale voice ownership: %s", vc.Path)
		}
	}
	return nil
}

// voicePathIsRegisteredHiveBlock reports whether path is either already a
// registered "block"-kind record with a user-scope consumer at
// p.Config.Home, or is about to become one via this same plan's own
// Changes (a host gaining its Hive block for the first time while a voice
// is already active gets a voice span in that same install). These are the
// only paths a voice change may ever target, so a hand-crafted plan cannot
// direct a voice span at an arbitrary file.
func voicePathIsRegisteredHiveBlock(p Plan, state State, path string) bool {
	if r, ok := state.Records[path]; ok && r.Target.Kind == "block" {
		for _, c := range r.Consumers {
			if c.Scope == "user" && c.Context == p.Config.Home {
				return true
			}
		}
	}
	for _, ch := range p.Changes {
		if ch.Target.Path != path || ch.Target.Kind != "block" || ch.After == nil {
			continue
		}
		for _, c := range ch.After.Consumers {
			if c.Scope == "user" && c.Context == p.Config.Home {
				return true
			}
		}
	}
	return false
}

// validateVoicePayload requires managed to be exactly one well-formed voice
// block (blockRange spanning the whole slice) with no Hive marker inside.
func validateVoicePayload(managed []byte) error {
	a, b, err := blockRange(managed, voiceMarkers)
	if err != nil {
		return err
	}
	if a != 0 || b != len(managed) {
		return fmt.Errorf("malformed voice payload")
	}
	if bytes.Contains(managed, []byte(Begin)) || bytes.Contains(managed, []byte(End)) {
		return fmt.Errorf("voice payload contains a Hive marker")
	}
	return nil
}
func Status(o Options) ([]StatusEntry, error) {
	h, err := validateHosts(o.Hosts)
	if err != nil {
		return nil, err
	}
	c, dir, err := normalize(o)
	if err != nil {
		return nil, err
	}
	update, err := PendingUpdate(dir)
	if err != nil {
		return nil, err
	}
	var out []StatusEntry
	if update != nil {
		out = append(out, StatusEntry{Kind: "update", Path: update.Plan.Command.Path, Status: "recovery_required", ProductVersion: update.Plan.Package.Artifact.ProductVersion, Reason: "recover with " + update.Plan.Package.TargetExecutable.Path + " recover --state-dir " + dir})
	}
	state, _, err := readState(dir)
	if err != nil {
		if update != nil {
			return out, nil
		}
		return nil, err
	}
	ts, err := resolve(c, h, stateSources(state)...)
	if err != nil {
		return nil, err
	}
	policies, err := skillPolicyTargets(ts, state, nil)
	if err != nil {
		return nil, err
	}
	ts = append(ts, policies...)
	packets, err := stagePacketTargets(ts, state, nil)
	if err != nil {
		return nil, err
	}
	ts = append(ts, packets...)
	ruleParts, err := antigravityRuleTargets(c, h, state, nil)
	if err != nil {
		return nil, err
	}
	if len(ruleParts) == 0 && c.Scope == "user" {
		for _, host := range h {
			if host == "antigravity" {
				ruleParts = append(ruleParts, target.Target{Source: GlobalSource, Path: antigravity.RulePath(c.AntigravityHome, 1), Kind: "block", Host: "antigravity", Scope: c.Scope, Context: c.Home})
			}
		}
	}
	ts = append(ts, ruleParts...)
	pending, err := read(filepath.Join(dir, "pending.json"))
	if err != nil {
		return nil, err
	}
	optionalPending, err := OnboardingPending(dir)
	if err != nil {
		return nil, err
	}
	pending.Exists = pending.Exists || optionalPending || update != nil
	versionCache := map[string][2]string{}
	seen := map[string]bool{}
	for _, t := range ts {
		seen[t.Path] = true
		en := StatusEntry{Path: t.Path, Host: t.Host, Kind: t.Kind, Status: "not_installed"}
		migration := false
		if _, ok := state.Records[filepath.Join(t.Path, "SKILL.md")]; t.Kind == "symlink" && ok {
			migration = true
		}
		s, readErr := readResource(t, migration)
		if r, ok := state.Records[t.Path]; ok {
			en.Release = r.Release
			key := consumerKey(consumer(t))
			if _, ok := versionCache[key]; !ok {
				v, st := installationVersion(state, consumer(t))
				versionCache[key] = [2]string{v, st}
			}
			en.ProductVersion, en.VersionStatus = versionCache[key][0], versionCache[key][1]
			en.Consumers = r.Consumers
			if hasConsumer(r.Consumers, consumer(t)) {
				en.Status = "installed"
			} else {
				en.Status = "retained_shared"
			}
			if readErr != nil || owned(s, r, hiveMarkers) != nil {
				en.Status = "drift"
			}
		} else if readErr != nil {
			en.Status = "unowned_or_conflicting"
		} else if t.Kind == "symlink" && migration {
			en.Status = "migration_required"
		} else if t.Kind != "block" && s.Exists {
			en.Status = "unowned"
		} else if t.Kind == "block" {
			a, _, e := blockRange(s.Data, hiveMarkers)
			if e != nil || a >= 0 {
				en.Status = "unowned_or_conflicting"
			}
		}
		if pending.Exists {
			en.Status = "recovery_required"
		}
		out = append(out, en)
	}
	for _, r := range state.Records {
		if seen[r.Target.Path] {
			continue
		}
		for _, binding := range r.Consumers {
			if binding.Scope != c.Scope || (binding.Scope == "user" && binding.Context != c.Home) || (binding.Scope == "project" && binding.Context != c.Root) {
				continue
			}
			selected := false
			for _, host := range h {
				if host == binding.Host {
					selected = true
				}
			}
			if selected {
				out = append(out, StatusEntry{Path: r.Target.Path, Host: binding.Host, Kind: r.Target.Kind, Status: "shadowed", Release: r.Release, Consumers: r.Consumers})
			}
		}
	}
	for path, span := range state.VoiceSpans {
		selected := false
		for _, cons := range span.Consumers {
			if cons.Scope != c.Scope || (cons.Scope == "user" && cons.Context != c.Home) || (cons.Scope == "project" && cons.Context != c.Root) {
				continue
			}
			for _, host := range h {
				if host == cons.Host {
					selected = true
				}
			}
		}
		if !selected {
			continue
		}
		en := StatusEntry{Path: path, Kind: "voice", Status: "installed", Consumers: span.Consumers}
		if state.Voice != nil {
			en.Voice = formatVoiceStatus(*state.Voice)
		}
		cur, err := read(path)
		if err != nil || owned(cur, *voiceRecordFromSpan(path, &span), voiceMarkers) != nil {
			// An unreadable file (permissions, a directory where a file is
			// expected, ...) is reported as drift for this one row, the same
			// as a mismatched block; it must never abort the rest of status.
			en.Status = "drift"
		}
		if pending.Exists {
			en.Status = "recovery_required"
		}
		out = append(out, en)
	}
	out = append(out, hostHookRows(c, h, state, pending.Exists)...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		// Kind first, so a path's voice row (Kind "voice") always sorts right
		// after its block row (Kind "block"), regardless of Host — a voice
		// row's Host is always "" and would otherwise sort before any real
		// host name, defeating this tie-break.
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		if out[i].Host != out[j].Host {
			return out[i].Host < out[j].Host
		}
		return out[i].Event < out[j].Event
	})
	return out, nil
}

// Releases lists every retained release snapshot in the state directory,
// read-only. Consumers come from state.Records rather than
// state.Installations, which drops a host's product receipt once it moves to
// an older release through plan install --release; the snapshot itself still
// records which resources point at that release ID.
func Releases(o Options) ([]ReleaseEntry, error) {
	_, dir, err := normalize(o)
	if err != nil {
		return nil, err
	}
	state, _, err := readState(dir)
	if err != nil {
		return nil, err
	}
	releasesDir := filepath.Join(dir, "releases")
	entries, err := os.ReadDir(releasesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	consumersByRelease := map[string][]Consumer{}
	for _, r := range state.Records {
		consumersByRelease[r.Release] = append(consumersByRelease[r.Release], r.Consumers...)
	}
	var out []ReleaseEntry
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if !hexDigest64.MatchString(id) {
			continue
		}
		path := filepath.Join(releasesDir, e.Name())
		var rel Release
		if err := decodeFile(path, &rel); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		info, err := e.Info()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		entry := ReleaseEntry{ID: id, LastWrittenAt: info.ModTime().UTC().Format(time.RFC3339), Commits: []string{}}
		commitsPath := filepath.Join(releasesDir, id+".commits.json")
		if s, err := read(commitsPath); err != nil {
			return nil, fmt.Errorf("%s: %w", commitsPath, err)
		} else if s.Exists {
			var rec commitRecord
			if err := json.Unmarshal(s.Data, &rec); err != nil {
				return nil, fmt.Errorf("%s: %w", commitsPath, err)
			}
			for _, c := range rec.Commits {
				entry.Commits = append(entry.Commits, c.Commit)
			}
		}
		entry.Consumers = sortedConsumers(consumersByRelease[id])
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastWrittenAt != out[j].LastWrittenAt {
			return out[i].LastWrittenAt > out[j].LastWrittenAt
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}
