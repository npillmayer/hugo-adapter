// Package project loads and edits adapter-owned YAML settings.
//
// Load retains a byte revision. Typed Document edits return validated copies;
// Save uses that revision to reject concurrent changes. Parse and New create
// unsaved documents and cannot grant permission to overwrite an existing file.
// Editing a proof does not activate it; use Document.Use explicitly.
//
// Resolve normalizes proof intent and captures a caller-supplied environment without
// running Hugo. Saved filesystem paths resolve beside the settings file, while
// EditSite receives an explicit command working directory. Hugo config spellings
// remain source-relative. Environment formatting is redacted; Bytes and Settings
// still contain the original private values.
package project

import (
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Settings is the adapter YAML schema. Pipeline may be nil for assembly-only use.
// Relative saved filesystem paths resolve beside the settings file.
type Settings struct {
	SchemaVersion  int                    `yaml:"schemaVersion"`
	Hugo           Hugo                   `yaml:"hugo"`
	WorkDir        string                 `yaml:"workDir"`
	IntegrationDir string                 `yaml:"integrationDir,omitempty"`
	Publications   map[string]Publication `yaml:"publications,omitempty"`
	Proofs         map[string]Proof       `yaml:"proofs,omitempty"`
	Active         Active                 `yaml:"active,omitempty"`
	Pipeline       *PipelineSettings      `yaml:"pipeline,omitempty"`
}

// Hugo selects source, ordered configuration and process context. ConfigFiles and
// ConfigDir remain source-relative; executable lookup belongs to the invoking service.
type Hugo struct {
	Clock              string    `yaml:"clock,omitempty"`
	BaseURL            string    `yaml:"baseURL,omitempty"`
	AssemblyConfig     string    `yaml:"assemblyConfig,omitempty"`
	Source             string    `yaml:"source"`
	Executable         string    `yaml:"executable,omitempty"`
	ConfigFiles        []string  `yaml:"configFiles,omitempty"`
	ConfigDir          string    `yaml:"configDir,omitempty"`
	Environment        string    `yaml:"environment"`
	ProcessEnvironment Overrides `yaml:"processEnvironment,omitempty"`
}

// Publication defines a root and default assembly policies. PrintDesign selects
// a registered downstream design; PageTemplate is independent assembly metadata.
type Publication struct {
	PrintDesign        string `yaml:"printDesign,omitempty"`
	Root               string `yaml:"root"`
	Language           string `yaml:"language"`
	Order              string `yaml:"order,omitempty"`
	IncludeRootContent *bool  `yaml:"includeRootContent,omitempty"`
	PageTemplate       string `yaml:"pageTemplate,omitempty"`
	ChapterNumbers     string `yaml:"chapterNumbers,omitempty"`
}

// Proof selects a publication subset. Exactly one of All or Include must be set;
// nil policy pointers inherit defaults rather than supplying false.
type Proof struct {
	Publication        string    `yaml:"publication"`
	Include            *[]string `yaml:"include,omitempty"`
	All                *bool     `yaml:"all,omitempty"`
	IncludeRootContent *bool     `yaml:"includeRootContent,omitempty"`
	TOC                *bool     `yaml:"toc,omitempty"`
	OmittedReferences  string    `yaml:"omittedReferences,omitempty"`
}

// Active names the proof used by Resolve; editing another proof does not activate it.
type Active struct {
	Proof string `yaml:"proof,omitempty"`
}

func defaultString(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
func boolValue(p *bool, fallback bool) bool {
	if p == nil {
		return fallback
	}
	return *p
}
func (p Proof) selection() (contract.Selection, error) {
	if (p.All == nil) == (p.Include == nil) {
		return contract.Selection{}, fmt.Errorf("specify exactly one of all or include")
	}
	if p.All != nil {
		if !*p.All {
			return contract.Selection{}, fmt.Errorf("all must be true; use include to select members")
		}
		return contract.Selection{Mode: "all"}, nil
	}
	s := contract.Selection{Mode: "include", Paths: append([]string{}, (*p.Include)...)}
	return s, s.Validate()
}

// Validate checks schema, policy and reference consistency without invoking Hugo or tools.
func (s Settings) Validate() error {
	if s.Hugo.Clock != "" {
		if _, err := time.Parse(time.RFC3339, s.Hugo.Clock); err != nil {
			return fmt.Errorf("invalid Hugo clock")
		}
	}
	if s.Hugo.BaseURL != "" {
		u, err := url.Parse(s.Hugo.BaseURL)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
			return fmt.Errorf("invalid Hugo baseURL")
		}
	}
	if s.SchemaVersion != contract.SchemaVersion {
		return fmt.Errorf("unsupported schemaVersion")
	}
	if s.Hugo.Source == "" || s.Hugo.Environment == "" || s.WorkDir == "" {
		return fmt.Errorf("hugo.source, hugo.environment, and workDir are required")
	}
	if !contract.Name(s.Hugo.Environment) {
		return fmt.Errorf("invalid Hugo environment name")
	}
	for _, v := range []string{s.Hugo.Source, s.Hugo.Executable, s.Hugo.ConfigDir, s.Hugo.Environment, s.Hugo.AssemblyConfig, s.WorkDir, s.IntegrationDir} {
		if !contract.Text(v) {
			return fmt.Errorf("invalid path or Hugo context value")
		}
	}
	seen := map[string]bool{}
	for _, v := range s.Hugo.ConfigFiles {
		if v == "" || !contract.Text(v) || strings.Contains(v, ",") || seen[v] {
			return fmt.Errorf("hugo.configFiles requires unique, nonempty filenames without commas")
		}
		seen[v] = true
	}
	if err := s.Hugo.ProcessEnvironment.Validate(); err != nil {
		return err
	}
	if s.Pipeline != nil {
		if err := s.Pipeline.Validate(); err != nil {
			return err
		}
	}
	for _, name := range sortedKeys(s.Publications) {
		p := s.Publications[name]
		if p.PrintDesign != "" {
			if s.Pipeline == nil {
				return fmt.Errorf("printDesign requires pipeline settings")
			}
			if _, ok := s.Pipeline.Designs[p.PrintDesign]; !ok {
				return fmt.Errorf("unknown printDesign")
			}
		}
		if !contract.Name(name) {
			return fmt.Errorf("invalid publication name")
		}
		if err := contract.LogicalPath(p.Root); err != nil {
			return fmt.Errorf("publications.%s.root: %w", name, err)
		}
		if !contract.Language(p.Language) || defaultString(p.Order, "navigation") != "navigation" ||
			defaultString(p.ChapterNumbers, "authored") != "authored" || !contract.Text(p.PageTemplate) {
			return fmt.Errorf("publications.%s: unsupported publication policy", name)
		}
	}
	for _, name := range sortedKeys(s.Proofs) {
		p := s.Proofs[name]
		if !contract.Name(name) {
			return fmt.Errorf("invalid proof name")
		}
		if _, ok := s.Publications[p.Publication]; !ok {
			return fmt.Errorf("proofs.%s: unknown publication", name)
		}
		if _, err := p.selection(); err != nil {
			return fmt.Errorf("proofs.%s: %w", name, err)
		}
		if defaultString(p.OmittedReferences, "website") != "website" {
			return fmt.Errorf("proofs.%s: unsupported omittedReferences", name)
		}
	}
	if s.Active.Proof != "" {
		if _, ok := s.Proofs[s.Active.Proof]; !ok {
			return fmt.Errorf("active.proof: unknown proof")
		}
	}
	return nil
}
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Context contains resolved Hugo input paths and identities, excluding environment values.
type Context struct {
	Clock          string                 `json:"clock,omitempty"`
	BaseURL        string                 `json:"base_url,omitempty"`
	Source         string                 `json:"source"`
	Executable     string                 `json:"executable"`
	ConfigFiles    []string               `json:"config_files"`
	ConfigDir      string                 `json:"config_dir"`
	Environment    string                 `json:"environment"`
	EnvironmentID  contract.EnvironmentID `json:"environment_id"`
	WorkDir        string                 `json:"work_dir"`
	IntegrationDir string                 `json:"integration_dir"`
}

// Resolved binds normalized proof intent to a Hugo context and captured process environment.
type Resolved struct {
	Request              contract.Request `json:"request"`
	Context              Context          `json:"context"`
	ExecutionEnvironment Environment      `json:"-"`
}

func resolvePath(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}
func overlap(a, b string) bool {
	within := func(a, b string) bool {
		r, e := filepath.Rel(a, b)
		return e == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
	}
	return within(a, b) || within(b, a)
}
func (d *Document) context(baseEnv []string) (Context, Environment, error) {
	s := d.Settings()
	base := filepath.Dir(d.filename)
	env, err := s.Hugo.ProcessEnvironment.Apply(baseEnv)
	if err != nil {
		return Context{}, Environment{}, err
	}
	c := Context{Clock: s.Hugo.Clock, BaseURL: s.Hugo.BaseURL, Source: resolvePath(base, s.Hugo.Source), Executable: defaultString(s.Hugo.Executable, "hugo"),
		ConfigDir: defaultString(s.Hugo.ConfigDir, "config"), Environment: s.Hugo.Environment,
		ConfigFiles: append([]string{}, s.Hugo.ConfigFiles...), WorkDir: resolvePath(base, s.WorkDir), EnvironmentID: env.Identity()}
	if s.IntegrationDir != "" {
		c.IntegrationDir = resolvePath(base, s.IntegrationDir)
	}
	if strings.ContainsAny(c.Executable, `/\`) {
		c.Executable = resolvePath(base, c.Executable)
	}
	return c, env, nil
}

// InspectionContext works before a publication/proof has been configured.
// It binds the same explicit environment and path rules used by Resolve.
func (d *Document) InspectionContext(baseEnv []string) (Context, Environment, error) {
	if err := d.validatePaths(); err != nil {
		return Context{}, Environment{}, err
	}
	return d.context(baseEnv)
}

func (d *Document) validatePaths() error {
	s := d.Settings()
	base := filepath.Dir(d.filename)
	work, err := workspace.CanonicalPath(resolvePath(base, s.WorkDir))
	if err != nil {
		return err
	}
	source, err := workspace.CanonicalPath(resolvePath(base, s.Hugo.Source))
	if err != nil {
		return err
	}
	if overlap(work, source) {
		return fmt.Errorf("workDir must not overlap the Hugo source tree")
	}
	if s.IntegrationDir != "" {
		integration, err := workspace.CanonicalPath(resolvePath(base, s.IntegrationDir))
		if err != nil {
			return err
		}
		if overlap(work, integration) {
			return fmt.Errorf("workDir must not overlap integrationDir")
		}
	}
	return nil
}

// Resolve computes desired state only. It neither looks up the executable nor
// checks page existence, module availability, template support, or package bytes.
func (d *Document) Resolve(baseEnv []string) (Resolved, error) {
	s := d.Settings()
	if s.Active.Proof == "" {
		return Resolved{}, fmt.Errorf("no active proof")
	}
	p := s.Proofs[s.Active.Proof]
	pub := s.Publications[p.Publication]
	selection, err := p.selection()
	if err != nil {
		return Resolved{}, err
	}
	// An include list is a set of requested members. Hugo supplies render order.
	sort.Strings(selection.Paths)
	c, env, err := d.context(baseEnv)
	if err != nil {
		return Resolved{}, err
	}
	r := contract.Request{SchemaVersion: 1, PublicationID: p.Publication, ProofID: s.Active.Proof,
		Root: pub.Root, Language: pub.Language, Order: defaultString(pub.Order, "navigation"),
		IncludeRootContent: boolValue(p.IncludeRootContent, boolValue(pub.IncludeRootContent, true)),
		Selection:          selection, PageTemplate: pub.PageTemplate, ChapterNumbers: defaultString(pub.ChapterNumbers, "authored"),
		TOC: boolValue(p.TOC, true), OmittedReferences: defaultString(p.OmittedReferences, "website")}
	r, err = r.WithRevision(c)
	if err != nil {
		return Resolved{}, err
	}
	return Resolved{r, c, env}, nil
}
