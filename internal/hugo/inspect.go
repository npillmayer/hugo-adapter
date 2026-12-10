package hugo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// ErrIncomplete means required effective configuration or capability evidence is unavailable.
var ErrIncomplete = errors.New("inspection incomplete")

// ErrStale means observed inspection inputs changed while they were being checked.
var ErrStale = errors.New("inspection inputs changed")

// Options selects source-only or full inspection and explicit invocation overrides.
// ManagedOverlay must identify retained adapter-owned candidate bytes.
type Options struct {
	SourceOnly    bool     `json:"source_only"`
	Language      string   `json:"language"`
	Clock         string   `json:"clock"`
	BaseURL       string   `json:"base_url"`
	SemanticFlags []string `json:"semantic_flags"`
	// ManagedOverlay is an owned immutable plans artifact containing
	// hugo.tyse.json. Its exact bytes are appended to the ordered base inputs.
	ManagedOverlay *workspace.ArtifactRef `json:"managed_overlay,omitempty"`
}
type binding struct {
	Context project.Context
	Options Options
}

// Inspector probes Hugo through Runner; a nil Runner uses bounded process supervision.
type Inspector struct{ Runner Runner }

func makeBinding(doc *project.Document, base []string, o Options) (binding, project.Environment, error) {
	c, e, err := doc.InspectionContext(base)
	if err != nil {
		return binding{}, e, err
	}
	if o.Language == "" {
		s := doc.Settings()
		if p, ok := s.Proofs[s.Active.Proof]; ok {
			o.Language = s.Publications[p.Publication].Language
		}
	}
	if o.Clock == "" {
		o.Clock = c.Clock
	}
	if o.BaseURL == "" {
		o.BaseURL = c.BaseURL
	}
	if o.Language != "" && !contract.Language(o.Language) {
		return binding{}, e, fmt.Errorf("invalid inspection language")
	}
	if o.Clock != "" {
		if _, err := time.Parse(time.RFC3339, o.Clock); err != nil {
			return binding{}, e, fmt.Errorf("invalid inspection clock")
		}
	}
	if o.BaseURL != "" {
		u, err := url.Parse(o.BaseURL)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return binding{}, e, fmt.Errorf("invalid base URL")
		}
	}
	o.SemanticFlags = append([]string{}, o.SemanticFlags...)
	if o.ManagedOverlay != nil {
		ref := *o.ManagedOverlay
		o.ManagedOverlay = &ref
		if ref.Kind != "plans" {
			return binding{}, e, fmt.Errorf("overlay must belong to a plan artifact")
		}
		store, err := workspace.OpenExisting(c.WorkDir, doc.Path())
		if err != nil {
			return binding{}, e, err
		}
		files, err := store.Read(ref)
		store.Close()
		if err != nil {
			return binding{}, e, err
		}
		if len(files["hugo.tyse.json"]) == 0 {
			return binding{}, e, fmt.Errorf("missing managed overlay")
		}
		c.ConfigFiles = append(c.ConfigFiles, filepath.Join(c.WorkDir, ref.Kind, ref.ID, "hugo.tyse.json"))
	}
	return binding{c, o}, e, nil
}

// Inspect returns a report even when effective resolution fails. Ordinary full
// inspection failures also return ErrIncomplete/ErrStale, so nil error cannot
// accidentally certify a failed process. Source-only never launches a process
// or creates storage. Full probes require the qualified local-module setup.
func (in Inspector) Inspect(ctx context.Context, doc *project.Document, baseEnv []string, o Options) (snap *Snapshot, err error) {
	b, env, err := makeBinding(doc, baseEnv, o)
	if err != nil {
		return nil, err
	}
	observation, err := contract.NewGenerationID()
	if err != nil {
		return nil, err
	}
	s := &Snapshot{input: b, report: Report{SchemaVersion: 1, Observation: observation, ObservedAt: time.Now().UTC(), Mode: "source-only", Site: b.Context.Source, Environment: b.Context.Environment, EnvironmentID: env.Identity(), Language: b.Options.Language,
		Coverage: Coverage{InputConsistency: "not-rechecked", Limitations: []string{"Configuration observation, not an atomic content snapshot.", "Page membership, template lookup, HTML and resources await assembly."}}},
		evidence: PrivateEvidence{Context: b.Context, Options: b.Options, Configs: map[string]Object{}}}
	defer func() {
		identity := struct {
			Binding  binding
			Tool     ToolIdentity
			Sources  contract.FileRevision
			Configs  map[string]Object
			Mounts   []MountGroup
			Coverage Coverage
		}{s.input, s.report.Tool, s.fingerprint, s.evidence.Configs, s.evidence.MountGroups, s.report.Coverage}
		s.report.ID, _ = contract.NewInspectionID(identity)
	}()
	before := inventory(b.Context, env, b.Options.ManagedOverlay)
	s.fingerprint = before.fingerprint()
	s.report.Sources = before.Records
	s.report.Provenance = before.Declarations
	s.evidence.Sources = before.Raw
	s.evidence.Errors = before.Errors
	s.report.Coverage.SourceInventory = !contains(before.Issues, "source_unreadable") && !contains(before.Issues, "selected_config_unavailable")
	for _, issue := range before.Issues {
		s.diagnostic(issue, "Source evidence requires additional support or dependencies; effective planning is unavailable.")
	}
	if b.Options.SourceOnly {
		after := inventory(b.Context, env, b.Options.ManagedOverlay)
		if before.fingerprint() != after.fingerprint() {
			s.report.Coverage.InputConsistency = "changed"
			s.diagnostic("inputs_changed", "Source inputs changed during inspection.")
			return s, ErrStale
		}
		s.report.Coverage.InputConsistency = "observed-stable"
		if !s.report.Coverage.SourceInventory {
			return s, ErrIncomplete
		}
		return s, nil
	}
	s.report.Mode = "effective"
	if len(b.Options.SemanticFlags) > 0 {
		s.diagnostic("unsupported_semantic_flags", "Build flags have no qualified probe mapping; none were silently dropped.")
		return s, ErrIncomplete
	}
	if len(before.Issues) > 0 {
		return s, ErrIncomplete
	}
	if err := ctx.Err(); err != nil {
		s.diagnostic("inspection_cancelled", "Inspection was cancelled before launch.")
		return s, err
	}
	path, digest, err := executable(b.Context.Executable, env)
	if err != nil {
		s.evidence.Errors = append(s.evidence.Errors, err.Error())
		s.diagnostic("executable_unavailable", "The configured executable could not be resolved in the captured environment.")
		return s, ErrIncomplete
	}
	s.report.Tool = ToolIdentity{Path: path, Digest: digest}
	runner := in.Runner
	if runner == nil {
		runner = ProcessRunner{}
	}
	run := func(name string, args []string) ProcessResult {
		c := Command{Executable: path, Args: args, Dir: b.Context.Source, Env: env.Entries()}
		r := runner.Run(ctx, c)
		s.report.Probes = append(s.report.Probes, ProbeReport{name, r.Summary})
		s.evidence.Probes = append(s.evidence.Probes, ProbeEvidence{Name: name, Executable: path, Args: args, Directory: c.Dir, Process: r.Summary, Stdout: r.Stdout(), Stderr: r.Stderr(), Error: r.PrivateError()})
		return r
	}
	version := run("version", []string{"version"})
	if !version.Success() {
		s.diagnostic("version_probe_failed", "Hugo version probe failed; see private evidence.")
		return s, ErrIncomplete
	}
	// Raw version output stays private, like all process output. Export only
	// the recognized numeric release rather than arbitrary banner text. Official
	// release binaries include a full commit hash before the build-feature suffix;
	// accepting that banner form does not qualify prereleases or other releases.
	match := regexp.MustCompile(`^hugo v([0-9]+\.[0-9]+\.[0-9]+)(?:-[0-9a-f]{40})?(?:[+ ]|$)`).FindSubmatch(version.Stdout())
	if len(match) == 2 {
		s.report.Tool.Version = "hugo v" + string(match[1])
	}
	if s.report.Tool.Version != "hugo v0.170.1" {
		s.diagnostic("unqualified_hugo_version", "This Hugo version has not been qualified for the probe decoder.")
		return s, ErrIncomplete
	}
	for _, probe := range []struct {
		name        string
		args, flags []string
	}{
		{"config-help", []string{"config", "--help"}, []string{"--format", "--printZero", "--lang", "--source", "--configDir", "--environment", "--cacheDir", "--destination", "--clock", "--baseURL"}},
		{"mounts-help", []string{"config", "mounts", "--help"}, []string{"--source", "--config", "--configDir", "--environment", "--cacheDir", "--destination", "--clock", "--baseURL"}},
	} {
		r := run(probe.name, probe.args)
		if !r.Success() {
			s.diagnostic("capability_probe_failed", "Hugo help probe failed.")
			return s, ErrIncomplete
		}
		for _, flag := range probe.flags {
			if !strings.Contains(string(r.Stdout()), flag) {
				s.diagnostic("capability_missing", "A required inspection option is unavailable.")
				return s, ErrIncomplete
			}
		}
	}
	s.report.Tool.Capabilities = []string{"config-json-printZero-lang", "mounts-json-stream"}
	// The chosen cache belongs to the adapter workspace; never repair dependencies
	// or modify Hugo's own lock behavior. The caller's environment is unchanged.
	store, err := workspace.Open(b.Context.WorkDir, doc.Path())
	if err != nil {
		s.evidence.Errors = append(s.evidence.Errors, err.Error())
		s.diagnostic("workspace_unavailable", "An owned workspace is required for the probe cache.")
		return s, ErrIncomplete
	}
	store.Close()
	if err := prepareCache(b.Context.WorkDir); err != nil {
		s.evidence.Errors = append(s.evidence.Errors, err.Error())
		s.diagnostic("cache_unavailable", "The managed probe cache is unavailable or contains a symlink.")
		return s, ErrIncomplete
	}
	common := []string{"--source", b.Context.Source, "--config", strings.Join(b.Context.ConfigFiles, ","), "--configDir", b.Context.ConfigDir, "--environment", b.Context.Environment,
		"--cacheDir", filepath.Join(b.Context.WorkDir, "cache", "hugo"), "--destination", filepath.Join(b.Context.WorkDir, "inspection-publish")}
	if b.Options.Clock != "" {
		common = append(common, "--clock", b.Options.Clock)
	}
	if b.Options.BaseURL != "" {
		common = append(common, "--baseURL", b.Options.BaseURL)
	}
	probeConfig := func(language string) (Effective, error) {
		args := append([]string{"config"}, common...)
		args = append(args, "--format", "json", "--printZero")
		if language != "" {
			args = append(args, "--lang", language)
		}
		r := run("config:"+language, args)
		if !r.Success() {
			return Effective{}, processError(r)
		}
		v, err := DecodeConfig(r.Stdout())
		return v, err
	}
	first, err := probeConfig(b.Options.Language)
	if err != nil {
		s.evidence.Errors = append(s.evidence.Errors, err.Error())
		s.diagnostic("config_probe_failed", "Hugo config failed or returned an unsupported shape.")
		return s, ErrIncomplete
	}
	language := b.Options.Language
	if language == "" {
		language = first.DefaultLanguage
	}
	s.report.Language = language
	s.evidence.Configs[language] = first.Raw
	s.report.View.DefaultLanguage = first.DefaultLanguage
	s.report.View.EnabledLanguages = first.EnabledLanguages
	s.report.View.Outputs = first.Outputs
	for _, lang := range first.EnabledLanguages {
		if lang == language {
			continue
		}
		v, err := probeConfig(lang)
		if err != nil {
			s.diagnostic("language_probe_failed", "An enabled language could not be inspected.")
			return s, ErrIncomplete
		}
		s.evidence.Configs[lang] = v.Raw
	}
	mountResult := run("mounts", append([]string{"config", "mounts"}, common...))
	if !mountResult.Success() {
		s.diagnostic("mount_probe_failed", "Hugo mounts probe failed; see private evidence.")
		return s, ErrIncomplete
	}
	groups, err := DecodeMounts(mountResult.Stdout())
	if err != nil {
		s.evidence.Errors = append(s.evidence.Errors, err.Error())
		s.diagnostic("mount_shape_unsupported", "Mount output is not the qualified owner-grouped object stream.")
		return s, ErrIncomplete
	}
	s.evidence.MountGroups = groups
	after := inventory(b.Context, env, b.Options.ManagedOverlay)
	pathAfter, digestAfter, toolErr := executable(b.Context.Executable, env)
	if before.fingerprint() != after.fingerprint() || toolErr != nil || pathAfter != path || digestAfter != digest {
		s.report.Coverage.InputConsistency = "changed"
		s.diagnostic("inputs_changed", "Configuration, module inputs, or executable changed during the probes; discard effective resolution.")
		return s, ErrStale
	}
	s.report.Coverage.InputConsistency = "observed-stable"
	s.report.Coverage.EffectiveResolution = true
	canPlan := true
	if len(first.EnabledLanguages) != 1 || language != "en" || first.EnabledLanguages[0] != "en" {
		canPlan = false
		s.diagnostic("language_planning_unqualified", "Effective language views were read; automatic planning currently requires English only.")
	}
	if !s.projectView(before, first, groups) {
		canPlan = false
	}
	s.report.Coverage.CanPlanOverlay = canPlan
	return s, nil
}
func contains(xs []string, s string) bool {
	for _, v := range xs {
		if v == s {
			return true
		}
	}
	return false
}

func executable(name string, env project.Environment) (string, contract.FileRevision, error) {
	if !filepath.IsAbs(name) {
		found := ""
		for _, dir := range filepath.SplitList(envValues(env)["PATH"]) {
			if !filepath.IsAbs(dir) {
				continue
			}
			p := filepath.Join(dir, name)
			info, err := os.Stat(p)
			if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
				found = p
				break
			}
		}
		if found == "" {
			return "", "", fmt.Errorf("executable not found in captured PATH")
		}
		name = found
	}
	real, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", "", err
	}
	f, err := os.Open(real)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return "", "", err
	}
	if !before.Mode().IsRegular() || before.Mode().Perm()&0111 == 0 {
		return "", "", fmt.Errorf("not an executable regular file")
	}
	hash, err := contract.FileHashReader(f)
	if err != nil {
		return "", "", err
	}
	after, err := os.Stat(real)
	if err != nil {
		return "", "", err
	}
	if !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return "", "", ErrStale
	}
	return real, hash, nil
}
func canonical(name string) string {
	s, err := workspace.CanonicalPath(name)
	if err != nil {
		return ""
	}
	return s
}
func (s *Snapshot) projectView(inv sourceInventory, v Effective, groups []MountGroup) bool {
	valid := true
	declaredModules := make([]string, 0, len(inv.ModuleRoots))
	for name := range inv.ModuleRoots {
		declaredModules = append(declaredModules, name)
	}
	sort.Strings(declaredModules)
	resolvedRoots := map[string]bool{}
	if canonical(groups[0].Dir) != canonical(s.input.Context.Source) {
		s.diagnostic("project_owner_mismatch", "Resolved project directory differs from the invocation.")
		valid = false
	}
	for _, g := range groups {
		mv := ModuleView{ResolvedPath: g.Path, ResolvedVersion: g.Version, Directory: g.Dir, Owner: g.Owner}
		if g.Path != "project" {
			for _, declared := range declaredModules {
				root := inv.ModuleRoots[declared]
				if canonical(g.Dir) == root {
					resolvedRoots[root] = true
					mv.DeclaredPath = declared
					mv.DeclaredVersion = inv.DeclaredVersions[declared]
					break
				}
			}
			if mv.DeclaredPath == "" {
				valid = false
				s.diagnostic("module_owner_untracked", "A resolved module was not included in the before/after inventory.")
			}
		}
		s.report.View.Modules = append(s.report.View.Modules, mv)
		if g.Path != "project" {
			for _, m := range g.Mounts {
				source, _ := required[string](m, "source")
				target, _ := required[string](m, "target")
				s.report.View.Mounts = append(s.report.View.Mounts, MountView{Owner: g.Path, Source: source, Target: target, Origin: "imported"})
			}
		}
	}
	for _, name := range declaredModules {
		if !resolvedRoots[inv.ModuleRoots[name]] {
			valid = false
			s.diagnostic("module_resolution_missing", "A declared local module is absent from resolved mount ownership.")
		}
	}
	// Hugo omits nonexistent *explicit* sources from the mount stream while
	// retaining their full-config records. Implicit component defaults remain
	// in the stream. Compare this qualified projection, never drop config data.
	stream, projectionErr := ProjectMountStream(s.input.Context.Source, v.ProjectMounts, func(m Object) bool {
		source, _ := required[string](m, "source")
		target, _ := required[string](m, "target")
		return projectDeclared(inv, s.input.Context.Source, source, target)
	})
	if projectionErr != nil {
		valid = false
		s.diagnostic("mount_source_unavailable", "Could not verify mount-source availability.")
	}
	if len(stream) != len(groups[0].Mounts) {
		valid = false
		s.diagnostic("mount_views_disagree", "Project mount membership differs between probes.")
	} else {
		for n, m := range stream {
			for _, key := range []string{"source", "target"} {
				a, _ := required[string](m, key)
				b, _ := required[string](groups[0].Mounts[n], key)
				if a != b {
					valid = false
					s.diagnostic("mount_views_disagree", "Project mount sequence differs between probes.")
				}
			}
		}
	}
	for _, m := range v.ProjectMounts {
		source, _ := required[string](m, "source")
		target, _ := required[string](m, "target")
		origin := "unknown"
		if projectDeclared(inv, s.input.Context.Source, source, target) {
			origin = "declared"
		}
		if origin == "unknown" && source == target && contains([]string{"content", "data", "layouts", "i18n", "archetypes", "assets", "static"}, source) {
			origin = "qualified-default"
		}
		if origin == "unknown" {
			valid = false
			s.diagnostic("mount_origin_unknown", "A project mount cannot be attributed to a declaration or qualified default.")
		}
		options := Object{}
		for _, key := range []string{"files", "disablewatch", "sites"} {
			if value, ok := m[key]; ok {
				options[key] = value
			}
		}
		s.report.View.Mounts = append(s.report.View.Mounts, MountView{Owner: "project", Source: source, Target: target, Origin: origin, Options: options})
	}
	return valid
}
func projectDeclared(inv sourceInventory, base, source, target string) bool {
	for _, name := range inv.ProjectConfigs {
		mounts := field(inv.Documents[name], "module", "mounts")
		if mounts == nil {
			continue
		}
		for _, entry := range mounts.Content {
			if scalar(field(entry, "target")) == target && mountPath(base, scalar(field(entry, "source"))) == mountPath(base, source) {
				return true
			}
		}
	}
	return false
}
func mountPath(base, p string) string {
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	return canonical(p)
}

// Hugo is an external process, not confined by os.Root. Reject preexisting
// links throughout its dedicated cache before passing that path to Hugo.
// This does not claim protection against a hostile concurrent filesystem edit.
func prepareCache(work string) error {
	r, err := os.OpenRoot(work)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, name := range []string{"cache", "cache/hugo"} {
		info, err := r.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			if err := r.Mkdir(name, 0700); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("invalid cache directory")
		}
	}
	return filepath.WalkDir(filepath.Join(work, "cache", "hugo"), func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in cache")
		}
		return nil
	})
}

// Freshness describes a recheck of observed configuration inputs, not live page-content freshness.
type Freshness struct {
	Unchanged bool      `json:"unchanged"`
	CheckedAt time.Time `json:"checked_at"`
	Reason    string    `json:"reason"`
}

// CheckFreshness only checks observed configuration inputs. It does not rerun
// Hugo or upgrade the snapshot's coverage. Planning must still verify its candidate.
func (s *Snapshot) CheckFreshness(doc *project.Document, baseEnv []string, o Options) (Freshness, error) {
	f := Freshness{CheckedAt: time.Now().UTC()}
	b, env, err := makeBinding(doc, baseEnv, o)
	if err != nil {
		return f, err
	}
	a, _ := json.Marshal(b)
	old, _ := json.Marshal(s.input)
	if string(a) != string(old) {
		f.Reason = "context_changed"
		return f, nil
	}
	inv := inventory(b.Context, env, b.Options.ManagedOverlay)
	if inv.fingerprint() != s.fingerprint {
		f.Reason = "inputs_changed"
		return f, nil
	}
	if s.report.Tool.Path != "" {
		p, h, err := executable(b.Context.Executable, env)
		if err != nil || p != s.report.Tool.Path || h != s.report.Tool.Digest {
			f.Reason = "executable_changed"
			return f, nil
		}
	}
	f.Unchanged = true
	f.Reason = "observed_inputs_unchanged"
	return f, nil
}
