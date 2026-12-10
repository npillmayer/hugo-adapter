package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/app"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	u "github.com/urfave/cli/v3"
)

func (i *invocation) configureDesign(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "configure design", 1); err != nil {
		return err
	}
	name := c.Args().First()
	if !contract.Name(name) || c.String("file") == "" {
		return invalid("Specify a design name and --file definition.json.")
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	file := c.String("file")
	if !filepath.IsAbs(file) {
		file = filepath.Join(i.cwd, file)
	}
	// The explicit configure operation accepts the definition's current byte pin;
	// Resolve still checks every base and asset pin before saving it.
	raw, err := os.ReadFile(file)
	if err != nil {
		return failure{3, "Design definition is unavailable."}
	}
	pin := contract.DigestBytes(raw)
	if _, err = printdesign.Resolve(ctx, printdesign.Reference{Name: name, File: file, Revision: pin}); err != nil {
		return failure{3, "Design definition, inheritance or asset pins are invalid. Inspect the design sources before configuring them."}
	}
	p := d.Settings().Pipeline
	if p == nil {
		p = &project.PipelineSettings{SchemaVersion: 1, ConsumerProfile: contract.PreProfileV1, Designs: map[string]project.DesignSource{}, Tools: project.PipelineTools{TySE: project.ToolSettings{Executable: "tyse"}, Fontfind: project.ToolSettings{Executable: "fontfind"}, QPDF: &project.ToolSettings{Executable: "qpdf"}}, Fonts: project.FontSettings{AcceptancePolicy: fontset.HighOrModerate}}
	}
	p.Designs[name] = project.DesignSource{File: filepath.Clean(file), Revision: pin}
	err = i.save(d.SetPipeline(*p))
	if err == nil {
		i.result.Next = "configure publication NAME --print-design " + name + " selects this design; design inspect " + name + " reviews it."
	}
	return err
}
func (i *invocation) configureTool(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "configure tool", 1); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	changes := []project.EnvironmentChange{}
	for _, entry := range c.StringSlice("set-env") {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			return invalid("--set-env requires NAME=VALUE")
		}
		changes = append(changes, project.EnvironmentChange{Name: k, Action: "set", Value: v})
	}
	for _, action := range []string{"unset", "inherit"} {
		for _, name := range c.StringSlice(action + "-env") {
			changes = append(changes, project.EnvironmentChange{Name: name, Action: action})
		}
	}
	next, err := d.EditTool(c.Args().First(), strptr(c, "executable"), strptr(c, "tool-timeout"), changes, i.cwd)
	if err != nil {
		return invalid("Invalid pipeline tool edit; configure a design first and use tyse, fontfind or qpdf with a valid timeout/environment.")
	}
	err = i.save(next, nil)
	if err == nil {
		i.result.Next = "build reuses accepted fonts; tool configuration does not apply a Hugo overlay or a font candidate."
	}
	return err
}
func (i *invocation) configureFonts(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "configure fonts", 0); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	p := d.Settings().Pipeline
	if p == nil {
		return invalid("Configure a design before font discovery settings.")
	}
	if c.Bool("clear-catalogs") && c.IsSet("catalog") {
		return invalid("--clear-catalogs and --catalog are mutually exclusive.")
	}
	if c.IsSet("policy") {
		if c.String("policy") != fontset.HighOrModerate {
			return invalid("Supported policy: high-or-moderate-v1 (explicit apply still required).")
		}
		p.Fonts.AcceptancePolicy = c.String("policy")
	}
	if c.Bool("clear-catalogs") {
		p.Fonts.Catalogs = nil
	}
	if c.IsSet("catalog") {
		p.Fonts.Catalogs = []project.CatalogSettings{}
		for _, entry := range c.StringSlice("catalog") {
			provider, file, ok := strings.Cut(entry, "=")
			if !ok || file == "" {
				return invalid("--catalog requires PROVIDER=PATH.")
			}
			if !filepath.IsAbs(file) {
				file = filepath.Join(i.cwd, file)
			}
			p.Fonts.Catalogs = append(p.Fonts.Catalogs, project.CatalogSettings{Provider: provider, Path: file})
		}
	}
	err = i.save(d.SetPipeline(*p))
	if err == nil {
		i.result.Next = "fonts plan reevaluates discovery; fonts apply ID explicitly accepts its candidate. Existing accepted fonts remain selected."
	}
	return err
}
func (i *invocation) inspectDesign(ctx context.Context, c *u.Command) error {
	if c.NArg() > 1 {
		return invalid("design inspect accepts at most one name")
	}
	if err := i.begin(c, "design inspect", c.NArg()); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	s := d.Settings()
	if s.Pipeline == nil {
		return failure{3, "Configure a print design first."}
	}
	name := c.Args().First()
	if name == "" {
		if s.Active.Proof == "" {
			return failure{3, "Select a proof or provide a design name."}
		}
		name = s.Publications[s.Proofs[s.Active.Proof].Publication].PrintDesign
	}
	source, ok := s.Pipeline.Designs[name]
	if !ok {
		return failure{3, "The named print design is not configured."}
	}
	file := source.File
	if !filepath.IsAbs(file) {
		file = filepath.Join(filepath.Dir(d.Path()), file)
	}
	snap, err := printdesign.Resolve(ctx, printdesign.Reference{Name: name, File: file, Revision: source.Revision})
	if err != nil {
		return failure{3, "Pinned print design resolution failed; check its definition, inheritance and asset pins."}
	}
	i.result.Data = map[string]any{"name": name, "definition_revision": source.Revision, "resolved_revision": snap.Revision(), "design": snap.Evidence()}
	i.result.Status = "resolved"
	i.result.Next = "fonts plan creates a reviewable candidate; fonts apply accepts its exact ID."
	return nil
}

// ToolProcess reports a downstream executable and public process summary, excluding raw logs and environment values.
type ToolProcess struct {
	Executable string                 `json:"executable"`
	Process    process.ProcessSummary `json:"process"`
}
type toolObserver struct{ inv *invocation }

// Run records only downstream process summaries; raw output is retained by
// the invoking service. The service supplies the per-tool context deadline.
func (o toolObserver) Run(ctx context.Context, c process.Command) process.ProcessResult {
	runner := o.inv.runner
	if runner == nil {
		runner = process.ProcessRunner{Timeout: 24 * time.Hour}
	}
	r := runner.Run(ctx, c)
	o.inv.result.Tools = append(o.inv.result.Tools, ToolProcess{c.Executable, r.Summary})
	// Raw downstream output stays in inventoried private logs, even in text mode.
	return r
}
func fontRef(id string) (workspace.ArtifactRef, error) {
	ref := workspace.ArtifactRef{Kind: "font-candidates", ID: id}
	if !pipeline.RequestID(contract.GenerationID(id)) {
		return ref, invalid("Expected the complete candidate generation ID from fonts plan.")
	}
	return ref, nil
}
func (i *invocation) fontPlan(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "fonts plan", 0); err != nil {
		return err
	}
	ctx, cancel, _, err := i.process(ctx, c)
	if err != nil {
		return err
	}
	defer cancel()
	store, err := i.store(true)
	if err != nil {
		return err
	}
	defer store.Close()
	p, err := (app.Fonts{Store: store, Runner: toolObserver{i}}).Plan(ctx, i.result.AdapterConfig, i.env, c.String("refresh-catalog"))
	if p.Reference.ID != "" {
		i.result.Data = p
		i.result.Status = "planned"
		i.result.Next = "fonts plan show " + p.Reference.ID + "; fonts apply " + p.Reference.ID
	}
	return err
}
func (i *invocation) fontShow(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "fonts plan show", 1); err != nil {
		return err
	}
	ref, err := fontRef(c.Args().First())
	if err != nil {
		return err
	}
	s, err := i.store(false)
	if err != nil {
		return err
	}
	defer s.Close()
	p, _, err := (fontset.Service{Store: s}).ReadPlan(ref)
	if err != nil {
		return err
	}
	i.result.Data = p
	i.result.Status = "retained"
	i.result.Next = "fonts apply " + ref.ID
	return nil
}
func (i *invocation) fontApply(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "fonts apply", 1); err != nil {
		return err
	}
	ref, err := fontRef(c.Args().First())
	if err != nil {
		return err
	}
	s, err := i.store(false)
	if err != nil {
		return err
	}
	defer s.Close()
	a, err := (app.Fonts{Store: s}).Apply(ctx, i.result.AdapterConfig, i.env, ref)
	if err != nil {
		return err
	}
	i.result.Data = map[string]any{"reference": a.Reference(), "target": a.Target(), "requirements": a.Requirements(), "policy": a.Policy(), "review": a.Review()}
	i.result.Status = "accepted"
	i.result.Next = "build reuses the accepted font set."
	return nil
}
func (i *invocation) workflow(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, c.Name, 0); err != nil {
		return err
	}
	ctx, cancel, runner, err := i.process(ctx, c)
	if err != nil {
		return err
	}
	defer cancel()
	store, err := i.store(true)
	if err != nil {
		return err
	}
	defer store.Close()
	out, err := (app.Workflow{Store: store, Assembler: app.Assembler{Plans: plan.Service{Inspector: hugo.Inspector{Runner: runner}}, Runner: runner}, Runner: toolObserver{i}}).Run(ctx, i.result.AdapterConfig, i.env, c.Name == "build")
	i.result.Data = out
	i.result.Status = out.Operation.Status
	i.result.Diagnostics = append(i.result.Diagnostics, out.Operation.Diagnostics...)
	i.result.Next = "status distinguishes the latest operation from the displayed PDF."
	if err != nil && (out.Operation.Phase == "preparation" || out.Operation.Phase == "assembly" || out.Operation.Phase == "render") {
		// Preserve typed prerequisite/stale/context and process distinctions first.
		code := classify(ctx, err, i.allProcesses())
		if code == 1 {
			return failure{5, "Pipeline validation failed; inspect retained operation/attempt evidence. The previous PDF was preserved."}
		}
	}
	return err
}
func (i *invocation) recoverPipeline(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "recover", 0); err != nil {
		return err
	}
	s, err := i.store(false)
	if err != nil {
		return err
	}
	defer s.Close()
	status, err := app.RecoverPipeline(ctx, s)
	i.result.Data = status
	i.result.Status = "recovered"
	return err
}
func (i *invocation) allProcesses() []hugo.ProcessSummary {
	all := append([]hugo.ProcessSummary{}, i.result.Processes...)
	for _, v := range i.result.Tools {
		all = append(all, v.Process)
	}
	return all
}

// PipelineStatus separates desired settings, accepted inputs, operation status and displayed PDF provenance.
// MatchesLastRequest is not a live-source freshness guarantee.
type PipelineStatus struct {
	OperationStatus    string                   `json:"operation_status,omitempty"`
	Desired            *project.PipelineContext `json:"desired,omitempty"`
	DesiredRecipe      contract.RecipeID        `json:"desired_recipe,omitempty"`
	MatchesLastRequest bool                     `json:"matches_last_request"`
	Accepted           *workspace.ArtifactRef   `json:"accepted_fonts,omitempty"`
	Requirements       contract.ContentDigest   `json:"accepted_requirements,omitempty"`
	Render             *app.RenderStatus        `json:"render,omitempty"`
	Operation          *app.Operation           `json:"operation,omitempty"`
	Freshness          string                   `json:"external_freshness"`
}

func (i *invocation) pipelineStatus(d *project.Document, store *workspace.Store) (*PipelineStatus, error) {
	view := &PipelineStatus{Freshness: "not-rechecked"}
	if d.Settings().Pipeline != nil && d.Settings().Active.Proof != "" {
		c, recipe, err := d.ResolvePipeline(i.env)
		if err == nil {
			view.Desired = &c
			view.DesiredRecipe = recipe
		}
	}
	if store == nil {
		return view, nil
	}
	status, err := (app.Renderer{Store: store}).Status()
	if err != nil {
		return view, err
	}
	view.Render = &status
	view.MatchesLastRequest = view.DesiredRecipe != "" && view.DesiredRecipe == status.State.Recipe
	if status.State.Operation != nil {
		o, e := app.ReadOperation(store, *status.State.Operation)
		if e != nil {
			return view, e
		}
		view.Operation = &o
		view.OperationStatus = status.OperationStatus(o)
	}
	if view.Desired != nil {
		s := d.Settings()
		target := fontset.Target{Publication: s.Proofs[s.Active.Proof].Publication, Design: view.Desired.DesignName}
		a, _, err := (fontset.Service{Store: store}).Current(target)
		if err != nil {
			return view, err
		}
		if a != nil {
			ref := a.Reference()
			view.Accepted = &ref
			view.Requirements = a.Requirements()
		}
	}
	return view, nil
}
