package project

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"gopkg.in/yaml.v3"
)

// PipelineSettings is an optional, independently versioned settings extension.
// Reading or editing
// assembly-only settings never resolves these tools, catalogs or design files.
type PipelineSettings struct {
	SchemaVersion   int                     `yaml:"schemaVersion"`
	ConsumerProfile string                  `yaml:"consumerProfile"`
	Designs         map[string]DesignSource `yaml:"designs"`
	Tools           PipelineTools           `yaml:"tools"`
	Fonts           FontSettings            `yaml:"fonts"`
}

// DesignSource pins exact local definition-file bytes with an ordinary SHA-256 digest.
type DesignSource struct {
	File     string                 `yaml:"file"`
	Revision contract.ContentDigest `yaml:"revision"`
}

// PipelineTools configures independent TySE, fontfind and optional qpdf invocations.
type PipelineTools struct {
	TySE     ToolSettings  `yaml:"tyse"`
	Fontfind ToolSettings  `yaml:"fontfind"`
	QPDF     *ToolSettings `yaml:"qpdf,omitempty"`
}

// ToolSettings defines an executable, positive duration spelling and explicit environment overrides.
type ToolSettings struct {
	Executable         string    `yaml:"executable"`
	Timeout            string    `yaml:"timeout,omitempty"`
	ProcessEnvironment Overrides `yaml:"processEnvironment,omitempty"`
}

// CatalogSettings selects a saved fontconfig or macos catalog without refreshing it.
type CatalogSettings struct {
	Provider string `yaml:"provider"`
	Path     string `yaml:"path"`
}

// FontSettings supplies ordered saved catalogs and an explicitly named acceptance policy.
type FontSettings struct {
	Catalogs []CatalogSettings `yaml:"catalogs,omitempty"`
	// Explicit named policy; fontset validates it at plan/apply time. No default.
	AcceptancePolicy string `yaml:"acceptancePolicy,omitempty"`
}

// Validate checks pipeline structure and settings syntax without reading design/catalog files or tools.
func (s PipelineSettings) Validate() error {
	if s.SchemaVersion != 1 || s.ConsumerProfile != contract.PreProfileV1 || len(s.Designs) == 0 {
		return fmt.Errorf("unsupported or incomplete pipeline settings")
	}
	for name, d := range s.Designs {
		if !contract.Name(name) || d.File == "" || !contract.Text(d.File) || !d.Revision.Valid() {
			return fmt.Errorf("invalid pinned print design")
		}
	}
	tools := []ToolSettings{s.Tools.TySE, s.Tools.Fontfind}
	if s.Tools.QPDF != nil {
		tools = append(tools, *s.Tools.QPDF)
	}
	for _, t := range tools {
		if t.Executable == "" || !contract.Text(t.Executable) {
			return fmt.Errorf("pipeline tool executable is required")
		}
		if t.Timeout != "" {
			d, err := time.ParseDuration(t.Timeout)
			if err != nil || d <= 0 {
				return fmt.Errorf("invalid pipeline tool timeout")
			}
		}
		if err := t.ProcessEnvironment.Validate(); err != nil {
			return err
		}
	}
	if s.Fonts.AcceptancePolicy != "" && !contract.Name(s.Fonts.AcceptancePolicy) {
		return fmt.Errorf("invalid font acceptance policy name")
	}
	seen := map[string]bool{}
	for _, c := range s.Fonts.Catalogs {
		if (c.Provider != "fontconfig" && c.Provider != "macos") || c.Path == "" || !contract.Text(c.Path) || seen[c.Path] {
			return fmt.Errorf("unsupported or duplicate saved catalog")
		}
		seen[c.Path] = true
	}
	return nil
}

// SetPipeline explicitly adds/replaces the extension. Other YAML fields/comments
// and the outer schema version are preserved. No files or executables are read.
func (d *Document) SetPipeline(s PipelineSettings) (*Document, error) {
	return d.edited(func(n *yaml.Node) error { put(n, "pipeline", s); return nil })
}

// ResolvedTool carries a configured timeout and captured environment. Executable
// may still be a bare name; invoking services must resolve it explicitly.
type ResolvedTool struct {
	Executable    string                 `json:"executable"`
	Timeout       time.Duration          `json:"timeout_ns"`
	EnvironmentID contract.EnvironmentID `json:"environment_id"`
	Environment   Environment            `json:"-"`
}

// PipelineContext binds the active publication design, consumer profile, tools and font policy.
type PipelineContext struct {
	DesignName       string                 `json:"design_name"`
	DesignFile       string                 `json:"design_file"`
	DesignRevision   contract.ContentDigest `json:"design_revision"`
	ConsumerProfile  string                 `json:"consumer_profile"`
	TySE             ResolvedTool           `json:"tyse"`
	Fontfind         ResolvedTool           `json:"fontfind"`
	QPDF             *ResolvedTool          `json:"qpdf,omitempty"`
	Catalogs         []CatalogSettings      `json:"catalogs"`
	AcceptancePolicy string                 `json:"acceptance_policy"`
}

// ResolvePipeline does not inspect tool versions, discover fonts or load designs.
// Recipe identity excludes secrets but binds each complete execution environment.
func (d *Document) ResolvePipeline(baseEnv []string) (PipelineContext, contract.RecipeID, error) {
	s := d.Settings()
	if s.Pipeline == nil || s.Active.Proof == "" {
		return PipelineContext{}, "", fmt.Errorf("pipeline and active proof are required")
	}
	pub := s.Publications[s.Proofs[s.Active.Proof].Publication]
	design, ok := s.Pipeline.Designs[pub.PrintDesign]
	if !ok {
		return PipelineContext{}, "", fmt.Errorf("publication requires an explicit printDesign")
	}
	base := filepath.Dir(d.filename)
	resolve := func(t ToolSettings) (ResolvedTool, error) {
		env, err := t.ProcessEnvironment.Apply(baseEnv)
		if err != nil {
			return ResolvedTool{}, err
		}
		exe := t.Executable
		if strings.ContainsAny(exe, `/\`) {
			exe = resolvePath(base, exe)
		}
		timeout := 2 * time.Minute
		if t.Timeout != "" {
			timeout, _ = time.ParseDuration(t.Timeout)
		}
		return ResolvedTool{exe, timeout, env.Identity(), env}, nil
	}
	c := PipelineContext{DesignName: pub.PrintDesign, DesignFile: resolvePath(base, design.File), DesignRevision: design.Revision, ConsumerProfile: s.Pipeline.ConsumerProfile, Catalogs: []CatalogSettings{}, AcceptancePolicy: s.Pipeline.Fonts.AcceptancePolicy}
	var err error
	if c.TySE, err = resolve(s.Pipeline.Tools.TySE); err != nil {
		return c, "", err
	}
	if c.Fontfind, err = resolve(s.Pipeline.Tools.Fontfind); err != nil {
		return c, "", err
	}
	if s.Pipeline.Tools.QPDF != nil {
		v, e := resolve(*s.Pipeline.Tools.QPDF)
		if e != nil {
			return c, "", e
		}
		c.QPDF = &v
	}
	for _, cat := range s.Pipeline.Fonts.Catalogs {
		cat.Path = resolvePath(base, cat.Path)
		c.Catalogs = append(c.Catalogs, cat)
	}
	assembly, err := d.Resolve(baseEnv)
	if err != nil {
		return c, "", err
	}
	id, err := contract.NewRecipeID(struct {
		Assembly contract.Request
		Pipeline PipelineContext
	}{assembly.Request, c})
	return c, id, err
}

// EditTool changes only explicit fields of a registered pipeline tool.
func (d *Document) EditTool(name string, executable, timeout *string, changes []EnvironmentChange, cwd string) (*Document, error) {
	p := d.Settings().Pipeline
	if p == nil {
		return nil, fmt.Errorf("configure a design before tools")
	}
	var tool *ToolSettings
	switch name {
	case "tyse":
		tool = &p.Tools.TySE
	case "fontfind":
		tool = &p.Tools.Fontfind
	case "qpdf":
		if p.Tools.QPDF == nil {
			p.Tools.QPDF = &ToolSettings{Executable: "qpdf"}
		}
		tool = p.Tools.QPDF
	default:
		return nil, fmt.Errorf("unknown pipeline tool")
	}
	if executable != nil {
		tool.Executable = *executable
		if strings.ContainsAny(*executable, `/\`) {
			if !filepath.IsAbs(cwd) {
				return nil, fmt.Errorf("absolute command directory required")
			}
			tool.Executable = resolvePath(cwd, *executable)
		}
	}
	if timeout != nil {
		tool.Timeout = *timeout
	}
	var err error
	tool.ProcessEnvironment, err = editEnvironment(tool.ProcessEnvironment, changes)
	if err != nil {
		return nil, err
	}
	return d.SetPipeline(*p)
}
