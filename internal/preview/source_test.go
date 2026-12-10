package preview

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/app"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/preparation"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/render"
	"github.com/npillmayer/hugo-adapter/internal/testfixture"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

type runnerFunc func(context.Context, process.Command) process.ProcessResult

func (f runnerFunc) Run(ctx context.Context, c process.Command) process.ProcessResult {
	return f(ctx, c)
}

func TestSourceCommittedHistoryAndConfinement(t *testing.T) {
	f := testfixture.New(t)
	ctx := context.Background()
	stages := app.Stages{Store: f.Store}
	source := Source{Store: f.Store}
	initial, err := source.Observe()
	if err != nil || initial.Status != "idle" || initial.PDF != nil {
		t.Fatal(initial, err)
	}
	inputs := preparation.Inputs{Assembly: f.Inputs.Assembly, Design: f.Inputs.Design, Fonts: f.Inputs.Fonts}
	recipe, _ := contract.NewRecipeID(inputs)
	state, rev, err := stages.Begin(ctx, "", recipe)
	if err != nil {
		t.Fatal(err)
	}
	_, state, rev, err = (app.Preparer{Store: f.Store}).Prepare(ctx, rev, state.Request, inputs)
	if err != nil {
		t.Fatal(err)
	}
	mode := "failed"
	runner := runnerFunc(func(_ context.Context, c process.Command) process.ProcessResult {
		zero := 0
		p := process.ProcessSummary{Status: "succeeded", Started: true, ExitCode: &zero, CleanupComplete: true}
		out := ""
		if c.Args[0] == "--publication" {
			if err := os.WriteFile(c.Args[len(c.Args)-1], []byte("%PDF-1.7\n"+mode+"\n%%EOF\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if mode == "failed" {
				p.Status = "failed"
				zero = 17
			}
		} else if c.Args[0] == "--show-npages" {
			out = "2\n"
		}
		return process.Result(p, []byte(out), []byte("SECRET private log"), "")
	})
	r := app.Renderer{Store: f.Store, Runner: runner}
	opts := render.Options{TySE: project.ResolvedTool{Executable: "/bin/echo"}, QPDF: project.ResolvedTool{Executable: "/bin/echo"}}
	build := func(label string, guard app.CommitGuard) app.RenderResult {
		t.Helper()
		mode = label
		_, current, e := stages.Current()
		if e != nil {
			t.Fatal(e)
		}
		state, rev, e = stages.Begin(ctx, current, recipe)
		if e != nil {
			t.Fatal(e)
		}
		r.Guard = guard
		out, e := r.Render(ctx, rev, state.Request, opts)
		if label == "failed" || guard != nil {
			if e == nil {
				t.Fatal("expected failure")
			}
		} else if e != nil || !out.Published {
			t.Fatal(out, e)
		}
		return out
	}
	build("failed", nil)
	v, err := source.Observe()
	if err != nil || v.PDF != nil || v.Status != "failed" {
		t.Fatal(v, err)
	}
	a := build("A", nil)
	v, err = source.Observe()
	if err != nil || !v.MatchesLatest || v.PDF.ID != a.State.PDF.ID {
		t.Fatal(v, err)
	}
	oldID := v.PDF.ID
	oldBytes, err := source.ReadPDF(oldID)
	if err != nil {
		t.Fatal(err)
	}
	build("failed", nil)
	v, err = source.Observe()
	if err != nil || v.Status != "failed" || v.MatchesLatest || v.PDF.ID != oldID {
		t.Fatal(v, err)
	}
	build("C", nil)
	// Reopening/recreating the source retains eligibility for the old URL.
	store, err := workspace.OpenExisting(filepath.Join(f.Root, "work"), filepath.Join(f.Root, "adapter.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	other := Source{Store: store}
	b, err := other.ReadPDF(oldID)
	if err != nil || string(b) != string(oldBytes) {
		t.Fatal("historical bytes lost", err)
	}
	calls := 0
	candidate := build("unselected", func(commit func() error) error {
		calls++
		if calls == 2 {
			return app.ErrInvalidated
		}
		return commit()
	})
	if candidate.Candidate == nil {
		t.Fatal("candidate not retained")
	}
	if _, _, err = render.ReadPDF(pipeline.Repository{Store: store}, *candidate.Candidate); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{candidate.Candidate.ID, "../../adapter.yaml", "generation-missing"} {
		if _, err = other.ReadPDF(id); err == nil {
			t.Fatal("exposed uncommitted/arbitrary file", id)
		}
	}
	// A historical entry is not a license to serve mutated bytes or symlinks.
	p := filepath.Join(f.Root, "work", "pdfs", oldID, "document.pdf")
	if err = os.WriteFile(p, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = other.ReadPDF(oldID); err == nil {
		t.Fatal("served corrupt PDF")
	}
	if err = os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(filepath.Join(f.Root, "author-design/pages.html"), p); err != nil {
		t.Fatal(err)
	}
	if _, err = other.ReadPDF(oldID); err == nil {
		t.Fatal("served symlink")
	}
	if strings.Contains(string(oldBytes), "SECRET") {
		t.Fatal("log was PDF")
	}
}
