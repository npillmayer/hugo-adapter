package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/preparation"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/render"
	"github.com/npillmayer/hugo-adapter/internal/testfixture"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

type renderFixture struct {
	*testfixture.Fixture
	state    PipelineState
	rev      contract.FileRevision
	prepared workspace.ArtifactRef
}

func newRenderFixture(t *testing.T) *renderFixture {
	f := &renderFixture{Fixture: testfixture.New(t)}
	in := preparation.Inputs{Assembly: f.Inputs.Assembly, Design: f.Inputs.Design, Fonts: f.Inputs.Fonts}
	recipe, _ := contract.NewRecipeID(in)
	var err error
	f.state, f.rev, err = (Stages{Store: f.Store}).Begin(context.Background(), "", recipe)
	if err != nil {
		t.Fatal(err)
	}
	f.prepared, f.state, f.rev, err = (Preparer{Store: f.Store}).Prepare(context.Background(), f.rev, f.state.Request, in)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func (f *renderFixture) begin(t *testing.T, recipe string) {
	t.Helper()
	id, _ := contract.NewRecipeID(recipe)
	var e error
	_, rev, e := (Stages{Store: f.Store}).Current()
	if e != nil {
		t.Fatal(e)
	}
	f.state, f.rev, e = (Stages{Store: f.Store}).Begin(context.Background(), rev, id)
	if e != nil {
		t.Fatal(e)
	}
}
func renderOptions() render.Options {
	return render.Options{TySE: project.ResolvedTool{Executable: "/bin/echo", Timeout: 30 * time.Second}, QPDF: project.ResolvedTool{Executable: "/bin/echo", Timeout: 30 * time.Second}}
}

type runFunc func(context.Context, process.Command) process.ProcessResult

func (f runFunc) Run(ctx context.Context, c process.Command) process.ProcessResult { return f(ctx, c) }
func success(stdout string) process.ProcessResult {
	code := 0
	return process.Result(process.ProcessSummary{Status: "succeeded", Started: true, ExitCode: &code, CleanupComplete: true}, []byte(stdout), nil, "")
}

var controlledPDF = []byte("%PDF-1.7\ncontrolled parser fixture; real qpdf cases run separately\n%%EOF\n")

func controlledRunner(t *testing.T, mode string, hook func(process.Command)) process.Runner {
	t.Helper()
	return runFunc(func(ctx context.Context, c process.Command) process.ProcessResult {
		if hook != nil {
			hook(c)
		}
		switch c.Args[0] {
		case "--publication":
			output := c.Args[len(c.Args)-1]
			switch mode {
			case "missing":
				return success("")
			case "truncated":
				put(t, output, []byte("%PDF-1.7\nunfinished"))
				return success("")
			case "symlink":
				if e := os.Symlink(filepath.Join(c.Args[1], "document.html"), output); e != nil {
					t.Fatal(e)
				}
				return success("")
			case "mutate-input":
				put(t, filepath.Join(c.Args[1], "document.html"), []byte("changed"))
			}
			put(t, output, controlledPDF)
			switch mode {
			case "failed", "later-page":
				code := 7
				return process.Result(process.ProcessSummary{Status: "failed", Started: true, ExitCode: &code, CleanupComplete: true}, nil, []byte("private SECRET later-page failure"), "")
			case "cancelled", "timed_out", "output_limit", "descendant_cleanup", "launch_failed":
				return process.Result(process.ProcessSummary{Status: mode, Started: mode != "launch_failed", CleanupComplete: mode != "descendant_cleanup"}, nil, nil, "")
			case "incomplete":
				return process.Result(process.ProcessSummary{Status: "succeeded", Started: true}, nil, nil, "")
			}
			return success("This text is deliberately not a TySE completion message.")
		case "--check":
			if mode == "invalid" || mode == "qpdf-warning" {
				code := 3
				return process.Result(process.ProcessSummary{Status: "failed", Started: true, ExitCode: &code, CleanupComplete: true}, nil, []byte("recoverable PDF warning"), "")
			}
			if mode == "validation-change" {
				put(t, c.Args[1], []byte("%PDF-changed\n%%EOF\n"))
			}
			return success("")
		case "--show-npages":
			if mode == "zero-pages" {
				return success("0\n")
			}
			if mode == "bad-count" {
				return success("pages: 2\n")
			}
			return success("2\n")
		}
		t.Fatalf("unexpected invocation: %v", c.Args)
		return process.ProcessResult{}
	})
}
func (f *renderFixture) render(t *testing.T, mode string) (RenderResult, error) {
	t.Helper()
	out, err := (Renderer{Store: f.Store, Runner: controlledRunner(t, mode, nil)}).Render(context.Background(), f.rev, f.state.Request, renderOptions())
	f.state, f.rev, _ = (Stages{Store: f.Store}).Current()
	return out, err
}
func TestRenderPublicationFailuresAndStatus(t *testing.T) {
	f := newRenderFixture(t)
	first, e := f.render(t, "failed")
	if e == nil || first.Published || f.state.PDF != nil {
		t.Fatal("fabricated PDF", e)
	}
	f.begin(t, "A")
	published, e := f.render(t, "")
	if e != nil || !published.Published {
		t.Fatal(e)
	}
	old := *f.state.PDF
	_, original, e := render.ReadPDF(f.Repo, old)
	if e != nil {
		t.Fatal(e)
	}
	for _, mode := range []string{"failed", "later-page", "cancelled", "timed_out", "output_limit", "descendant_cleanup", "launch_failed", "incomplete", "missing", "truncated", "invalid", "qpdf-warning", "zero-pages", "bad-count", "symlink", "mutate-input", "validation-change"} {
		t.Run(mode, func(t *testing.T) {
			f.begin(t, "B-"+mode)
			// B is independently retained, so status must keep its valid prepared input.
			rec, files, e := f.Repo.Read(f.prepared)
			if e != nil {
				t.Fatal(e)
			}
			next, e := f.Repo.Retain(context.Background(), rec, files)
			if e != nil {
				t.Fatal(e)
			}
			f.state, f.rev, e = (Stages{Store: f.Store}).Advance(context.Background(), f.rev, f.state.Request, StageUpdate{Prepared: &next})
			if e != nil {
				t.Fatal(e)
			}
			result, e := f.render(t, mode)
			if e == nil || result.Published || *f.state.PDF != old || *f.state.Prepared != next {
				t.Fatal("failed render altered selection", e)
			}
			status, e := (Renderer{Store: f.Store}).Status()
			if e != nil || status.PDFMatchesLatest || status.AttemptStatus == "running" || status.PDFPrepared == nil || *status.PDFPrepared != f.prepared {
				t.Fatal("untruthful status", status, e)
			}
			_, b, e := render.ReadPDF(f.Repo, old)
			if e != nil || !bytes.Equal(b, original) {
				t.Fatal("old PDF changed", e)
			}
		})
	}
}
func TestRenderCancellationAndPromotionFailure(t *testing.T) {
	for _, mode := range []string{"cancel-render", "cancel-validation", "pdf-storage"} {
		t.Run(mode, func(t *testing.T) {
			f := newRenderFixture(t)
			if _, e := f.render(t, ""); e != nil {
				t.Fatal(e)
			}
			old := *f.state.PDF
			f.begin(t, "B")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			hook := func(c process.Command) {
				if mode == "cancel-render" && c.Args[0] == "--publication" {
					cancel()
				}
				if mode == "cancel-validation" && c.Args[0] == "--show-npages" {
					cancel()
				}
				if mode == "pdf-storage" && c.Args[0] == "--show-npages" {
					// Existing PDF bytes remain under their old directory; the fresh write
					// must fail at the owned artifact-kind path.
					p := filepath.Join(f.Root, "work", "pdfs")
					if e := os.Rename(p, p+".saved"); e != nil {
						t.Fatal(e)
					}
					if e := os.Symlink("pdfs.saved", p); e != nil {
						t.Fatal(e)
					}
				}
			}
			out, e := (Renderer{Store: f.Store, Runner: controlledRunner(t, "", hook)}).Render(ctx, f.rev, f.state.Request, renderOptions())
			if mode == "pdf-storage" {
				p := filepath.Join(f.Root, "work", "pdfs")
				if e := os.Remove(p); e != nil {
					t.Fatal(e)
				}
				if e := os.Rename(p+".saved", p); e != nil {
					t.Fatal(e)
				}
			}
			if e == nil || out.Published {
				t.Fatal("failed publication accepted", e)
			}
			state, _, e := (Stages{Store: f.Store}).Current()
			if e != nil || *state.PDF != old {
				t.Fatal("old PDF replaced", e)
			}
			// When the whole current dependency graph is unavailable, recovery records
			// the interruption after storage returns; it cannot safely commit meanwhile.
			if mode == "pdf-storage" {
				_, rev, _ := (Stages{Store: f.Store}).Current()
				if _, _, e = (Renderer{Store: f.Store}).Recover(context.Background(), rev); e != nil {
					t.Fatal(e)
				}
			}
			status, e := (Renderer{Store: f.Store}).Status()
			if e != nil || status.PDFMatchesLatest || status.AttemptStatus == "running" {
				t.Fatal(status, e)
			}
		})
	}
}
func TestRenderOverlappingCompletionAndLateFailure(t *testing.T) {
	for _, oldMode := range []string{"", "failed"} {
		for _, newMode := range []string{"", "failed"} {
			t.Run(oldMode+"/"+newMode, func(t *testing.T) {
				f := newRenderFixture(t)
				if _, e := f.render(t, ""); e != nil {
					t.Fatal(e)
				}
				f.begin(t, "A")
				started, release := make(chan struct{}), make(chan struct{})
				done := make(chan struct {
					out RenderResult
					err error
				}, 1)
				runner := controlledRunner(t, oldMode, func(c process.Command) {
					if c.Args[0] == "--publication" {
						close(started)
						<-release
					}
				})
				oldRev, oldReq := f.rev, f.state.Request
				go func() {
					out, e := (Renderer{Store: f.Store, Runner: runner}).Render(context.Background(), oldRev, oldReq, renderOptions())
					done <- struct {
						out RenderResult
						err error
					}{out, e}
				}()
				<-started
				_, rev, e := (Stages{Store: f.Store}).Current()
				if e != nil {
					t.Fatal(e)
				}
				if _, _, e = (Renderer{Store: f.Store}).Recover(context.Background(), rev); !errors.Is(e, workspace.ErrBusy) {
					t.Fatal("recovered live owner", e)
				}
				f.begin(t, "B")
				f.begin(t, "A") // away and back still allocates a new request
				_, _ = f.render(t, newMode)
				selected, selectedRev, e := (Stages{Store: f.Store}).Current()
				if e != nil {
					t.Fatal(e)
				}
				close(release)
				finished := <-done
				e = finished.err
				if !errors.Is(e, workspace.ErrConflict) && !errors.Is(e, ErrSuperseded) {
					t.Fatal("stale completion accepted", e)
				}
				oldAttempt, _, e := f.Repo.Read(finished.out.Attempt)
				if e != nil {
					t.Fatal(e)
				}
				expected := "succeeded"
				if oldMode != "" {
					expected = "failed"
				}
				if oldAttempt.Attempt.Status != expected || finished.out.Published || (oldMode == "" && finished.out.Candidate == nil) {
					t.Fatal("wrong stale outcome", oldAttempt.Attempt, finished.out)
				}
				after, afterRev, e := (Stages{Store: f.Store}).Current()
				if e != nil || afterRev != selectedRev || !reflect.DeepEqual(after, selected) {
					t.Fatal("late outcome changed newer selection", e)
				}
			})
		}
	}
}
func TestRenderRecoveryAndCapturedInputs(t *testing.T) {
	f := newRenderFixture(t)
	s, e := render.Start(context.Background(), f.Repo, f.state.Request, f.prepared, renderOptions(), controlledRunner(t, "", nil))
	if e != nil {
		t.Fatal(e)
	}
	a, files := s.Running()
	ref, e := f.Repo.Retain(context.Background(), pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, Attempt: &a}, files)
	if e != nil {
		t.Fatal(e)
	}
	f.state, f.rev, e = (Stages{Store: f.Store}).Advance(context.Background(), f.rev, f.state.Request, StageUpdate{Attempt: &ref})
	if e != nil {
		t.Fatal(e)
	}
	s.Close() // simulate owner exit after registering work
	if _, _, e = (Renderer{Store: f.Store}).Recover(context.Background(), f.rev); e != nil {
		t.Fatal(e)
	}
	status, e := (Renderer{Store: f.Store}).Status()
	if e != nil || status.AttemptStatus != "failed" || status.State.PDF != nil {
		t.Fatal(status, e)
	}
	f.begin(t, "captured")
	hook := func(c process.Command) {
		if c.Args[0] == "--publication" {
			put(t, filepath.Join(f.Root, "author-design", "body.ttf"), []byte("changed live source"))
			put(t, filepath.Join(f.Root, "author-design", "pages.html"), []byte("changed live template"))
		}
	}
	out, e := (Renderer{Store: f.Store, Runner: controlledRunner(t, "", hook)}).Render(context.Background(), f.rev, f.state.Request, renderOptions())
	if e != nil || !out.Published {
		t.Fatal("live source changed captured rendering", e)
	}
	// Reopen storage to prove committed state survives restart.
	reopened, e := workspace.OpenExisting(filepath.Join(f.Root, "work"), filepath.Join(f.Root, "adapter.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	status, e = (Renderer{Store: reopened}).Status()
	if e != nil || !status.PDFMatchesLatest {
		t.Fatal(status, e)
	}
}

func TestRenderStorageFailureBeforeFirstPDF(t *testing.T) {
	f := newRenderFixture(t)
	hook := func(c process.Command) {
		if c.Args[0] == "--show-npages" {
			put(t, filepath.Join(f.Root, "work", "pdfs"), []byte("unowned blocker"))
		}
	}
	out, e := (Renderer{Store: f.Store, Runner: controlledRunner(t, "", hook)}).Render(context.Background(), f.rev, f.state.Request, renderOptions())
	if e == nil || out.Published {
		t.Fatal("published through storage failure", e)
	}
	status, e := (Renderer{Store: f.Store}).Status()
	if e != nil || status.State.PDF != nil || status.AttemptStatus != "failed" {
		t.Fatal(status, e)
	}
}
func TestRenderToolFreshnessAndEvidence(t *testing.T) {
	for _, which := range []string{"tyse", "qpdf"} {
		t.Run(which, func(t *testing.T) {
			f := newRenderFixture(t)
			o := renderOptions()
			file := filepath.Join(f.Root, "tool")
			put(t, file, read(t, "/bin/echo"))
			if e := os.Chmod(file, 0700); e != nil {
				t.Fatal(e)
			}
			if which == "tyse" {
				o.TySE.Executable = file
			} else {
				o.QPDF.Executable = file
			}
			hook := func(c process.Command) {
				if c.Args[0] == "--publication" {
					put(t, file, []byte("changed tool"))
				}
			}
			out, e := (Renderer{Store: f.Store, Runner: controlledRunner(t, "", hook)}).Render(context.Background(), f.rev, f.state.Request, o)
			if e == nil || out.Published {
				t.Fatal("changed tool accepted", e)
			}
		})
	}
	f := newRenderFixture(t)
	out, e := f.render(t, "")
	if e != nil {
		t.Fatal(e)
	}
	a, files, e := f.Repo.Read(out.Attempt)
	if e != nil {
		t.Fatal(e)
	}
	var launch render.Launch
	if e = contract.DecodeStrict(files["launch.json"], &launch); e != nil {
		t.Fatal(e)
	}
	if launch.Project.Inputs.Assembly != f.Inputs.Assembly || launch.Project.Inputs.Design != f.Inputs.Design || launch.Project.Inputs.Fonts != f.Inputs.Fonts || len(launch.Arguments) != 8 {
		t.Fatal("incomplete provenance", launch)
	}
	for _, change := range []string{"descriptor", "pages", "project"} {
		t.Run(change, func(t *testing.T) {
			copied := map[string][]byte{}
			for k, b := range files {
				copied[k] = append([]byte(nil), b...)
			}
			l := launch
			switch change {
			case "descriptor":
				l.Descriptor = contract.DigestBytes([]byte("other"))
				copied["launch.json"] = encoded(l)
			case "project":
				l.Project.Generation = "generation-other"
				copied["launch.json"] = encoded(l)
			case "pages":
				var v render.Validation
				if e = contract.DecodeStrict(copied["validation.json"], &v); e != nil {
					t.Fatal(e)
				}
				v.Pages++
				copied["validation.json"] = encoded(v)
			}
			attempt, e := f.Repo.Retain(context.Background(), a, copied)
			if e != nil {
				t.Fatal(e)
			}
			pdf, _, e := f.Repo.Read(*out.Candidate)
			if e != nil {
				t.Fatal(e)
			}
			pdf.PDF.Attempt = attempt
			ref, e := f.Repo.Retain(context.Background(), pdf, map[string][]byte{"document.pdf": controlledPDF})
			if e != nil {
				t.Fatal(e)
			}
			if _, _, e = render.ReadPDF(f.Repo, ref); e == nil {
				t.Fatal("accepted mismatched publication evidence")
			}
		})
	}
}

func TestRenderSameRequestCompetition(t *testing.T) {
	f := newRenderFixture(t)
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan struct {
		out RenderResult
		err error
	}, 1)
	runner := controlledRunner(t, "", func(c process.Command) {
		if c.Args[0] == "--publication" {
			close(started)
			<-release
		}
	})
	oldRev, req := f.rev, f.state.Request
	go func() {
		out, e := (Renderer{Store: f.Store, Runner: runner}).Render(context.Background(), oldRev, req, renderOptions())
		done <- struct {
			out RenderResult
			err error
		}{out, e}
	}()
	<-started
	var e error
	f.state, f.rev, e = (Stages{Store: f.Store}).Current()
	if e != nil {
		t.Fatal(e)
	}
	newer, e := f.render(t, "")
	if e != nil || !newer.Published {
		t.Fatal(e)
	}
	close(release)
	finished := <-done
	e = finished.err
	if !errors.Is(e, workspace.ErrConflict) {
		t.Fatal("same-request old attempt published", e)
	}
	if finished.out.Candidate == nil || finished.out.Published {
		t.Fatal("expected retained, unselected successful candidate")
	}
	state, _, e := (Stages{Store: f.Store}).Current()
	if e != nil || *state.Attempt != newer.Attempt || *state.PDF != *newer.Candidate {
		t.Fatal("newer result lost", e)
	}
}
