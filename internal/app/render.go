package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/render"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Renderer records attempts, runs captured inputs and publishes verified PDFs.
// Guard supplies live desired-state checks; nil Runner uses process supervision.
type Renderer struct {
	Store  *workspace.Store
	Runner process.Runner
	Guard  CommitGuard
}

// RenderResult separates a retained candidate from a published selection.
// Published is authoritative; Candidate may be present even when publication loses a race.
type RenderResult struct {
	Attempt   workspace.ArtifactRef  `json:"attempt"`
	Candidate *workspace.ArtifactRef `json:"candidate,omitempty"`
	Published bool                   `json:"published"`
	State     PipelineState          `json:"state"`
	Revision  contract.FileRevision  `json:"revision"`
}

// Render consumes the selected captured project for an already registered
// request. No discovery, source edits, Hugo rebuild or settings resolution runs
// here. Workflow orchestrates desired-state checks before registering work.
func (r Renderer) Render(ctx context.Context, revision contract.FileRevision, request contract.GenerationID, options render.Options) (out RenderResult, err error) {
	stages := Stages{Store: r.Store}
	repo := pipeline.Repository{Store: r.Store}
	current, rev, err := stages.Current()
	if err != nil {
		return out, err
	}
	if rev != revision {
		return out, workspace.ErrConflict
	}
	if current.Request != request || current.Prepared == nil {
		return out, ErrSuperseded
	}
	session, err := render.Start(ctx, repo, request, *current.Prepared, options, r.Runner)
	if err != nil {
		return out, err
	}
	defer session.Close()
	err = session.WithLease(func() error {
		attempt, files := session.Running()
		running, e := repo.Retain(ctx, pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, Attempt: &attempt}, files)
		if e != nil {
			return e
		}
		out.State, out.Revision, e = stages.AdvanceGuarded(ctx, revision, request, StageUpdate{Attempt: &running}, r.Guard)
		if e != nil {
			return e
		}
		out.Attempt = running
		outcome, runErr := session.Run(ctx)
		// Cancellation stops external work, but must not prevent retaining the failure
		// and updating its status. The unchanged request/revision still guards commit.
		durable := context.WithoutCancel(ctx)
		if runErr == nil && ctx.Err() != nil {
			runErr = ctx.Err()
			outcome.Fail("render_cancelled", runErr)
		}
		retain := func() error {
			var e error
			out.Attempt, e = repo.Retain(durable, pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, Attempt: &outcome.Attempt}, outcome.Files)
			return e
		}
		if e = retain(); e != nil {
			return e
		}
		if runErr == nil {
			candidate, e := render.RetainPDF(durable, repo, out.Attempt, outcome)
			if e == nil {
				out.Candidate = &candidate
			} else {
				runErr = e
				outcome.Fail("pdf_retention_failed", e)
				if e = retain(); e != nil {
					return e
				}
			}
		}
		commitCtx := durable
		if runErr == nil {
			commitCtx = ctx
		}
		update := StageUpdate{Attempt: &out.Attempt}
		if runErr == nil {
			update.PDF = out.Candidate
		}
		guard := r.Guard
		if runErr != nil {
			guard = nil
		}
		state, next, e := stages.AdvanceGuarded(commitCtx, out.Revision, request, update, guard)
		if e != nil {
			// Stale outcomes must not touch the new request, even if it failed. Other
			// failures may record publication failure against this exact running state.
			if !errors.Is(e, workspace.ErrConflict) && !errors.Is(e, ErrSuperseded) {
				outcome.Fail("pdf_publication_failed", e)
				if retainErr := retain(); retainErr == nil {
					if state, next, statusErr := stages.Advance(durable, out.Revision, request, StageUpdate{Attempt: &out.Attempt}); statusErr == nil {
						out.State, out.Revision = state, next
					}
				}
			}
			return e
		}
		out.State, out.Revision = state, next
		out.Published = runErr == nil
		return runErr
	})
	return
}

// Recover marks an abandoned running attempt as failed. An active owner retains
// its job lease and recovery returns ErrBusy. Orphan subprocess output stays
// isolated; recovery never trusts or publishes it and does not claim cleanup.
func (r Renderer) Recover(ctx context.Context, revision contract.FileRevision) (PipelineState, contract.FileRevision, error) {
	stages := Stages{Store: r.Store}
	repo := pipeline.Repository{Store: r.Store}
	state, rev, err := stages.Current()
	if err != nil {
		return state, rev, err
	}
	if rev != revision {
		return state, rev, workspace.ErrConflict
	}
	if state.Attempt == nil {
		return state, rev, nil
	}
	record, files, err := repo.Read(*state.Attempt)
	if err != nil {
		return state, rev, err
	}
	if record.Attempt.Status != "running" {
		return state, rev, nil
	}
	var launch render.Launch
	if err = contract.DecodeStrict(files["launch.json"], &launch); err != nil {
		return state, rev, err
	}
	if launch.Request != state.Request || launch.Prepared != record.Attempt.Prepared || launch.Invocation != record.Attempt.Invocation || launch.Job.Tool != "tyse" {
		return state, rev, fmt.Errorf("invalid running render provenance")
	}
	err = r.Store.WithJobLease(launch.Job, func() error {
		record.Attempt.Status = "failed"
		record.Attempt.Process = process.ProcessSummary{Status: "interrupted"}
		record.Attempt.Diagnostics = []contract.Diagnostic{{Code: "render_interrupted", Phase: "render", Message: "The render owner exited before publication; any candidate output is uncommitted."}}
		ref, e := repo.Retain(ctx, record, files)
		if e != nil {
			return e
		}
		state, rev, e = stages.Advance(ctx, revision, state.Request, StageUpdate{Attempt: &ref})
		return e
	})
	return state, rev, err
}

// RenderStatus distinguishes the latest request/attempt from the displayed PDF
// and its originating prepared input. It does not recheck live source freshness.
type RenderStatus struct {
	State            PipelineState          `json:"state"`
	Revision         contract.FileRevision  `json:"revision"`
	AttemptStatus    string                 `json:"attempt_status"`
	PDFRequest       contract.GenerationID  `json:"pdf_request,omitempty"`
	PDFPrepared      *workspace.ArtifactRef `json:"pdf_prepared,omitempty"`
	PDFMatchesLatest bool                   `json:"pdf_matches_latest"`
}

// OperationStatus derives terminal status from authoritative render publication
// if the final advisory workflow receipt was interrupted.
func (s RenderStatus) OperationStatus(o Operation) string {
	if o.Status == "running" && o.Phase == "render" {
		switch s.AttemptStatus {
		case "failed", "cancelled", "timed_out":
			return s.AttemptStatus
		case "succeeded":
			if s.PDFMatchesLatest {
				return "published"
			}
		}
	}
	return o.Status
}

// Status distinguishes the displayed PDF from the latest request and attempt.
// A last successful PDF is never labelled current merely because it exists.
func (r Renderer) Status() (s RenderStatus, err error) {
	s.State, s.Revision, err = (Stages{Store: r.Store}).Current()
	if err != nil {
		return
	}
	repo := pipeline.Repository{Store: r.Store}
	s.AttemptStatus = "none"
	if s.State.Attempt != nil {
		var a pipeline.Record
		a, _, err = repo.Read(*s.State.Attempt)
		if err != nil {
			return
		}
		s.AttemptStatus = a.Attempt.Status
	}
	if s.State.PDF != nil {
		var p pipeline.Record
		p, _, err = render.ReadPDF(repo, *s.State.PDF)
		if err != nil {
			return
		}
		var a pipeline.Record
		a, _, err = repo.Read(p.PDF.Attempt)
		if err != nil {
			return
		}
		s.PDFRequest = a.Attempt.Request
		s.PDFPrepared = &a.Attempt.Prepared
		s.PDFMatchesLatest = s.State.Attempt != nil && p.PDF.Attempt == *s.State.Attempt && a.Attempt.Request == s.State.Request && s.State.Prepared != nil && a.Attempt.Prepared == *s.State.Prepared && s.AttemptStatus == "succeeded"
	}
	return
}
