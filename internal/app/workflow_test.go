package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/render"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func TestWorkflowEarlyFailureAndRecovery(t *testing.T) {
	f := newRenderFixture(t)
	ctx := context.Background()
	initial, e := f.render(t, "")
	if e != nil {
		t.Fatal(e)
	}
	old := *initial.State.PDF
	site := filepath.Join(f.Root, "site")
	if e = os.Mkdir(site, 0700); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(f.Root, "adapter.yaml")
	d, e := project.Parse(file, read(t, "../project/testdata/chapter-2.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	work := filepath.Join(f.Root, "work")
	d, e = d.EditSite(project.SiteEdit{Source: &site, WorkDir: &work}, f.Root)
	if e != nil {
		t.Fatal(e)
	}
	definition := filepath.Join(f.Root, "author-design/design.json")
	d, e = d.SetPipeline(project.PipelineSettings{SchemaVersion: 1, ConsumerProfile: contract.PreProfileV1, Designs: map[string]project.DesignSource{"book-a5": {File: definition, Revision: contract.DigestBytes(read(t, definition))}}, Tools: project.PipelineTools{TySE: project.ToolSettings{Executable: "not-installed"}, Fontfind: project.ToolSettings{Executable: "not-installed"}}, Fonts: project.FontSettings{AcceptancePolicy: fontset.HighOrModerate}})
	if e != nil {
		t.Fatal(e)
	}
	name := "book-a5"
	d, e = d.EditPublication("starter-book", project.PublicationEdit{PrintDesign: &name})
	if e != nil {
		t.Fatal(e)
	}
	d, e = d.Save()
	if e != nil {
		t.Fatal(e)
	}
	called := false
	runner := runFunc(func(context.Context, process.Command) process.ProcessResult {
		called = true
		return process.ProcessResult{}
	})
	out, e := (Workflow{Store: f.Store, Runner: runner}).Run(ctx, file, nil, true)
	if !errors.Is(e, plan.ErrBlocked) || called || out.Operation.Status != "failed" || out.Operation.Phase != "hugo-plan" || *out.State.PDF != old || out.State.Attempt != nil {
		t.Fatal("early failure lost state", out, e)
	}
	state, rev, e := (Stages{Store: f.Store}).Current()
	if e != nil {
		t.Fatal(e)
	}
	op, e := ReadOperation(f.Store, *state.Operation)
	if e != nil || op.Status != "failed" {
		t.Fatal("failure not durable", e)
	}
	// Interrupted workflow before a renderer exists can be recovered; live
	// owners are distinguished by a lease rather than a guessed timeout.
	recipe, _ := contract.NewRecipeID("abandoned workflow")
	state, rev, e = (Stages{Store: f.Store}).Begin(ctx, rev, recipe)
	if e != nil {
		t.Fatal(e)
	}
	job, _, e := f.Store.AllocateJob("pipeline")
	if e != nil {
		t.Fatal(e)
	}
	op.Request = state.Request
	op.Recipe = recipe
	op.Job = job
	op.Status = "running"
	ref, e := saveOperation(ctx, f.Store, op)
	if e != nil {
		t.Fatal(e)
	}
	state, rev, e = (Stages{Store: f.Store}).Advance(ctx, rev, state.Request, StageUpdate{Operation: &ref})
	if e != nil {
		t.Fatal(e)
	}
	if e = f.Store.WithJobLease(job, func() error {
		_, e := RecoverPipeline(ctx, f.Store)
		if !errors.Is(e, workspace.ErrBusy) {
			t.Fatal("recovered live workflow", e)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	status, e := RecoverPipeline(ctx, f.Store)
	if e != nil || *status.State.PDF != old {
		t.Fatal(status, e)
	}
	recovered, e := ReadOperation(f.Store, *status.State.Operation)
	if e != nil || recovered.Status != "interrupted" {
		t.Fatal(recovered, e)
	}
}
func TestRenderPublicationGuardFailure(t *testing.T) {
	f := newRenderFixture(t)
	if _, e := f.render(t, ""); e != nil {
		t.Fatal(e)
	}
	old := *f.state.PDF
	f.begin(t, "newer input")
	calls := 0
	guard := func(commit func() error) error {
		calls++
		if calls == 2 {
			return ErrInvalidated
		}
		return commit()
	}
	out, e := (Renderer{Store: f.Store, Runner: controlledRunner(t, "", nil), Guard: guard}).Render(context.Background(), f.rev, f.state.Request, renderOptions())
	if !errors.Is(e, ErrInvalidated) || out.Published || out.Candidate == nil {
		t.Fatal("unguarded PDF publication", out, e)
	}
	status, e := (Renderer{Store: f.Store}).Status()
	if e != nil || status.AttemptStatus != "failed" || *status.State.PDF != old || status.PDFMatchesLatest {
		t.Fatal(status, e)
	}
	if _, _, e = render.ReadPDF(f.Repo, old); e != nil {
		t.Fatal(e)
	}
}
