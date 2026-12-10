package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/assembly"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/preparation"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/render"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Prerequisite contains public actionable advice; underlying tool/config data
// belongs in private evidence, never interpolated into CLI diagnostics.
type Prerequisite struct{ Code, Message, Next string }

// Error returns the public prerequisite message without private failure details.
func (e *Prerequisite) Error() string               { return e.Message }
func prerequisite(code, message, next string) error { return &Prerequisite{code, message, next} }

// Operation is a workflow receipt for one request. A terminal render record
// can supersede a receipt left running by an interrupted final status write.
type Operation struct {
	SchemaVersion int                    `json:"schema_version"`
	Request       contract.GenerationID  `json:"request"`
	Recipe        contract.RecipeID      `json:"recipe"`
	Command       string                 `json:"command"`
	Phase         string                 `json:"phase"`
	Status        string                 `json:"status"`
	Job           workspace.Job          `json:"job"`
	Settings      contract.FileRevision  `json:"settings_revision"`
	Started       time.Time              `json:"started"`
	Assembly      *workspace.ArtifactRef `json:"assembly,omitempty"`
	Prepared      *workspace.ArtifactRef `json:"prepared,omitempty"`
	Fonts         *workspace.ArtifactRef `json:"fonts,omitempty"`
	Diagnostics   []contract.Diagnostic  `json:"diagnostics"`
}

// ReadOperation verifies and decodes a retained workflow receipt without launching tools.
func ReadOperation(s *workspace.Store, ref workspace.ArtifactRef) (Operation, error) {
	var o Operation
	if !pipeline.IsRef(ref, "pipeline-operations") {
		return o, workspace.ErrCorrupt
	}
	files, err := s.Read(ref)
	if err != nil {
		return o, err
	}
	if len(files) != 1 {
		return o, workspace.ErrCorrupt
	}
	if err = contract.DecodeStrict(files["operation.json"], &o); err != nil {
		return o, err
	}
	if o.SchemaVersion != 1 || !pipeline.RequestID(o.Request) || !o.Recipe.Valid() || o.Job.Tool != "pipeline" || o.Diagnostics == nil || (o.Command != "prepare" && o.Command != "build") {
		return o, workspace.ErrCorrupt
	}
	switch o.Status {
	case "running", "prepared", "published", "failed", "cancelled", "timed_out", "interrupted":
	default:
		return o, workspace.ErrCorrupt
	}
	return o, nil
}
func saveOperation(ctx context.Context, s *workspace.Store, o Operation) (workspace.ArtifactRef, error) {
	if err := ctx.Err(); err != nil {
		return workspace.ArtifactRef{}, err
	}
	id, err := contract.NewGenerationID()
	if err != nil {
		return workspace.ArtifactRef{}, err
	}
	ref := workspace.ArtifactRef{Kind: "pipeline-operations", ID: string(id)}
	err = s.Put(ref, map[string][]byte{"operation.json": encoded(o)})
	return ref, err
}

// Workflow orchestrates saved settings, assembly, accepted-font reuse, preparation and rendering.
// Its Store must belong to the supplied settings path; it does not implicitly accept prerequisites.
type Workflow struct {
	Store     *workspace.Store
	Assembler Assembler
	Runner    process.Runner
}

// WorkflowResult reports selected state and artifact locations even when a build fails.
// Check Published before treating an artifacts PDF path as output from the latest request.
type WorkflowResult struct {
	Operation Operation             `json:"operation"`
	State     PipelineState         `json:"state"`
	Revision  contract.FileRevision `json:"revision"`
	Published bool                  `json:"published"`
	Artifacts map[string]string     `json:"artifacts"`
}

// Run assembles only for build. Prepare requires a current, source-matching
// validated assembly. Neither operation plans/applies Hugo overlays or fonts.
func (w Workflow) Run(ctx context.Context, settings string, env []string, build bool) (out WorkflowResult, err error) {
	d, err := project.Load(settings)
	if err != nil {
		return out, err
	}
	settingsStamp, err := os.Stat(d.Path())
	if err != nil {
		return out, err
	}
	c, recipe, resolveErr := d.ResolvePipeline(env)
	if resolveErr != nil {
		recipe, _ = contract.NewRecipeID(struct{ Settings contract.FileRevision }{d.Revision()})
	}
	cmd := "prepare"
	if build {
		cmd = "build"
	}
	job, _, err := w.Store.AllocateJob("pipeline")
	if err != nil {
		return out, err
	}
	out.Artifacts = map[string]string{}
	out.Operation = Operation{SchemaVersion: 1, Recipe: recipe, Command: cmd, Phase: "prerequisites", Status: "running", Job: job, Settings: d.Revision(), Started: time.Now().UTC(), Diagnostics: []contract.Diagnostic{}}
	stages := Stages{Store: w.Store}
	repo := pipeline.Repository{Store: w.Store}
	err = w.Store.WithJobLease(job, func() (runErr error) {
		_, rev, e := stages.Current()
		if e != nil {
			return e
		}
		out.State, out.Revision, e = stages.Begin(ctx, rev, recipe)
		if e != nil {
			return e
		}
		out.Operation.Request = out.State.Request
		update := func(c context.Context) error {
			ref, e := saveOperation(c, w.Store, out.Operation)
			if e != nil {
				return e
			}
			state, revision, e := stages.Advance(c, out.Revision, out.Operation.Request, StageUpdate{Operation: &ref})
			if e == nil {
				out.State, out.Revision = state, revision
			}
			return e
		}
		defer func() {
			if runErr != nil {
				out.Operation.Status = "failed"
				if errors.Is(runErr, context.Canceled) {
					out.Operation.Status = "cancelled"
				}
				if errors.Is(runErr, context.DeadlineExceeded) {
					out.Operation.Status = "timed_out"
				}
				diag := contract.Diagnostic{Code: "pipeline_" + out.Operation.Status, Phase: out.Operation.Phase, Message: "Pipeline operation failed; the prior PDF remains selected."}
				var p *Prerequisite
				if errors.As(runErr, &p) {
					diag.Code = p.Code
					diag.Message = p.Message
					diag.NextAction = p.Next
				}
				out.Operation.Diagnostics = append(out.Operation.Diagnostics, diag)
			}
			// Keep the last revision this operation itself selected. Borrowing
			// a newer revision could overwrite another same-request attempt.
			if e := update(context.WithoutCancel(ctx)); e != nil && runErr == nil && !out.Published {
				runErr = e
			}
			// Locations identify immutable artifacts, never a mutable latest.pdf path.
			if out.State.PDF != nil {
				out.Artifacts["pdf"] = filepath.Join(w.Store.Path(), out.State.PDF.Kind, out.State.PDF.ID, "document.pdf")
			}
			if out.Operation.Prepared != nil {
				out.Artifacts["prepared_project"] = filepath.Join(w.Store.Path(), out.Operation.Prepared.Kind, out.Operation.Prepared.ID, "project", "tyse-project.json")
			}
		}()
		if e = update(ctx); e != nil {
			return e
		}
		if resolveErr != nil {
			return prerequisite("pipeline_not_configured", "Configure the publication's print design and pipeline tools.", "configure design NAME --file FILE; configure publication NAME --print-design NAME")
		}
		out.Operation.Phase = "hugo-plan"
		var current plan.Current
		var sources sourceObservation
		e = w.Assembler.Plans.WithCurrent(ctx, settings, env, "", func(s *workspace.Store, _ *workspace.Transaction, v plan.Current) error {
			current = v
			var err error
			sources, err = observeSources(v)
			return err
		})
		if e != nil {
			return e
		}
		out.Operation.Phase = "design"
		design, e := CaptureDesign(ctx, c, repo)
		if e != nil {
			return prerequisite("design_unavailable", "The pinned print design is unavailable or changed.", "design inspect; configure design NAME --file FILE to explicitly accept a new pin")
		}
		captured, e := printdesign.Open(repo, design)
		if e != nil {
			return e
		}
		target := fontset.Target{Publication: current.Plan.Request.PublicationID, Design: c.DesignName}
		out.Operation.Phase = "fonts"
		accepted, e := (fontset.Service{Store: w.Store}).Reuse(target, design, c.AcceptancePolicy)
		if e != nil {
			return e
		}
		fonts := accepted.Reference()
		out.Operation.Fonts = &fonts
		opts := render.Options{TySE: c.TySE}
		if build {
			out.Operation.Phase = "tools"
			if c.QPDF == nil {
				return prerequisite("qpdf_required", "PDF validation requires a configured qpdf executable.", "configure tool qpdf --executable PATH")
			}
			opts.QPDF = *c.QPDF
			for _, tool := range []*project.ResolvedTool{&opts.TySE, &opts.QPDF} {
				tool.Executable, e = process.Lookup(tool.Executable, tool.Environment.Entries())
				if e != nil {
					return prerequisite("render_tool_unavailable", "A configured TySE or qpdf executable is unavailable.", "configure tool tyse|qpdf --executable PATH")
				}
			}
		}
		out.Operation.Phase = "assembly"
		var assembled workspace.ArtifactRef
		if build {
			result, e := w.Assembler.Assemble(ctx, settings, env, "")
			if e != nil {
				return e
			}
			if !result.Promoted {
				return ErrSuperseded
			}
			assembled = result.Artifact
		} else {
			ref, revision, e := w.Store.Reference(CurrentAssembly)
			if e != nil {
				return e
			}
			if revision == "" {
				return prerequisite("assembly_required", "Prepare requires a validated current assembly.", "assemble, or build to assemble and render")
			}
			assembled = ref.Artifact
		}
		a, e := assembly.Open(w.Store, assembled)
		if e != nil {
			return e
		}
		if a.Result.Launch.Plan != current.Plan.ID || a.Result.SourceDigest != sources.Digest {
			return prerequisite("assembly_stale", "Assembly does not match the current plan/source bytes.", "assemble, or build to regenerate it")
		}
		out.Operation.Assembly = &assembled
		// Guard positive selection/publication under the same settings/workspace
		// lock order as Hugo and font application. No external process runs here.
		guard := func(commit func() error) error {
			return workspace.WithFileLock(d.Path(), func() error {
				if e := ctx.Err(); e != nil {
					return e
				}
				stamp, e := os.Stat(d.Path())
				if e != nil || !os.SameFile(settingsStamp, stamp) || !stamp.ModTime().Equal(settingsStamp.ModTime()) {
					return ErrInvalidated
				}
				live, e := project.Load(d.Path())
				if e != nil || live.Revision() != d.Revision() {
					return ErrInvalidated
				}
				if e = current.CheckFresh(w.Store); e != nil {
					return e
				}
				now, e := observeSources(current)
				if e != nil || now.Digest != sources.Digest {
					return ErrInvalidated
				}
				selected, _, e := w.Store.Reference(CurrentAssembly)
				if e != nil || selected.Artifact != assembled {
					return ErrInvalidated
				}
				requested, _, e := w.Store.Reference(RequestedAssembly)
				if e != nil || requested.Artifact.ID != string(a.Result.Launch.Generation)+"-request" {
					return ErrInvalidated
				}
				ds, e := printdesign.Resolve(ctx, printdesign.Reference{Name: c.DesignName, File: c.DesignFile, Revision: c.DesignRevision})
				if e != nil || ds.Revision() != captured.Revision() {
					return ErrInvalidated
				}
				fs, _, e := (fontset.Service{Store: w.Store}).Current(target)
				if e != nil || fs == nil || fs.Reference() != fonts {
					return ErrInvalidated
				}
				return commit()
			})
		}
		out.Operation.Phase = "preparation"
		prepared, state, revision, e := (Preparer{Store: w.Store, Guard: guard}).Prepare(ctx, out.Revision, out.Operation.Request, preparation.Inputs{Assembly: assembled, Design: design, Fonts: fonts})
		if e != nil {
			return e
		}
		out.Operation.Prepared = &prepared
		out.State, out.Revision = state, revision
		if !build {
			out.Operation.Status = "prepared"
			out.Operation.Phase = "complete"
			return nil
		}
		out.Operation.Phase = "render"
		if e = update(ctx); e != nil {
			return e
		}
		rendered, e := (Renderer{Store: w.Store, Runner: w.Runner, Guard: guard}).Render(ctx, out.Revision, out.Operation.Request, opts)
		if rendered.Revision != "" {
			out.State, out.Revision = rendered.State, rendered.Revision
		}
		out.Published = rendered.Published
		if e != nil {
			return e
		}
		out.Operation.Status = "published"
		out.Operation.Phase = "complete"
		return nil
	})
	return
}

// RecoverPipeline is explicit and refuses to interrupt a live workflow owner.
func RecoverPipeline(ctx context.Context, s *workspace.Store) (RenderStatus, error) {
	stages := Stages{Store: s}
	state, rev, err := stages.Current()
	if err != nil {
		return RenderStatus{}, err
	}
	recover := func() error {
		var e error
		state, rev, e = (Renderer{Store: s}).Recover(ctx, rev)
		if e != nil {
			return e
		}
		if state.Operation != nil {
			op, e := ReadOperation(s, *state.Operation)
			if e != nil {
				return e
			}
			if op.Status == "running" {
				op.Status = "interrupted"
				if state.Attempt != nil {
					a, _, e := (pipeline.Repository{Store: s}).Read(*state.Attempt)
					if e != nil {
						return e
					}
					if a.Attempt.Status == "succeeded" && state.PDF != nil {
						p, _, e := (pipeline.Repository{Store: s}).Read(*state.PDF)
						if e != nil {
							return e
						}
						if p.PDF.Attempt == *state.Attempt {
							op.Status = "published"
						}
					}
				}
				ref, e := saveOperation(ctx, s, op)
				if e != nil {
					return e
				}
				_, _, e = stages.Advance(ctx, rev, state.Request, StageUpdate{Operation: &ref})
				if e != nil {
					return e
				}
			}
		}
		return nil
	}
	if state.Operation != nil {
		op, e := ReadOperation(s, *state.Operation)
		if e != nil {
			return RenderStatus{}, e
		}
		err = s.WithJobLease(op.Job, recover)
	} else {
		err = recover()
	}
	if err != nil {
		return RenderStatus{}, err
	}
	return (Renderer{Store: s}).Status()
}
