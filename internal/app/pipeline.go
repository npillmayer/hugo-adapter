package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// CurrentPipeline names the atomic selection of workflow, prepared input, render attempt and PDF.
const CurrentPipeline = "current-pipeline"

// ErrSuperseded means the expected pipeline request or state revision is no longer current.
var ErrSuperseded = errors.New("pipeline request was superseded")

// PipelineState selects immutable records in one atomic reference replacement.
// Prepared input, latest attempt and displayed PDF can intentionally differ.
type PipelineState struct {
	SchemaVersion int                    `json:"schema_version"`
	Request       contract.GenerationID  `json:"request"`
	Recipe        contract.RecipeID      `json:"recipe"`
	Fonts         *workspace.ArtifactRef `json:"fonts,omitempty"`
	Prepared      *workspace.ArtifactRef `json:"prepared,omitempty"`
	Attempt       *workspace.ArtifactRef `json:"attempt,omitempty"`
	PDF           *workspace.ArtifactRef `json:"pdf,omitempty"`
	// Previously published PDFs remain eligible for immutable preview URLs after
	// replacement/restart. Unselected candidates never enter this list.
	PreviousPDFs []workspace.ArtifactRef `json:"previous_pdfs,omitempty"`
	Operation    *workspace.ArtifactRef  `json:"operation,omitempty"`
}

// StageUpdate replaces supplied stage references atomically; nil fields preserve their selections.
type StageUpdate struct {
	Fonts, Prepared, Attempt, PDF, Operation *workspace.ArtifactRef
}

// Stages supplies storage transitions only. Calling services must qualify inputs and
// outcomes before constructing records; no subprocess or PDF validator runs here.
type Stages struct{ Store *workspace.Store }

// Current reads selected stage references and their revision. With no selection,
// it returns schema version 1, empty stage references and an empty revision.
func (s Stages) Current() (PipelineState, contract.FileRevision, error) {
	ref, rev, err := s.Store.Reference(CurrentPipeline)
	if err != nil || rev == "" {
		return PipelineState{SchemaVersion: 1}, rev, err
	}
	if !pipeline.IsRef(ref.Artifact, "pipeline-states") {
		return PipelineState{}, rev, workspace.ErrCorrupt
	}
	files, err := s.Store.Read(ref.Artifact)
	if err != nil {
		return PipelineState{}, rev, err
	}
	var state PipelineState
	if len(files) != 1 {
		return state, rev, workspace.ErrCorrupt
	}
	if err = contract.DecodeStrict(files["state.json"], &state); err != nil {
		return state, rev, err
	}
	if state.SchemaVersion != 1 || !pipeline.RequestID(state.Request) || !state.Recipe.Valid() {
		return state, rev, workspace.ErrCorrupt
	}
	for kind, r := range map[string]*workspace.ArtifactRef{"font-sets": state.Fonts, "prepared-projects": state.Prepared, "render-attempts": state.Attempt, "pdfs": state.PDF} {
		if r == nil {
			continue
		}
		if !pipeline.IsRef(*r, kind) {
			return state, rev, workspace.ErrCorrupt
		}
		if _, _, err = (pipeline.Repository{Store: s.Store}).Read(*r); err != nil {
			return state, rev, err
		}
	}
	if state.Operation != nil {
		o, e := ReadOperation(s.Store, *state.Operation)
		if e != nil {
			return state, rev, e
		}
		if o.Request != state.Request {
			return state, rev, workspace.ErrCorrupt
		}
	}
	seen := map[workspace.ArtifactRef]bool{}
	if state.PDF != nil {
		seen[*state.PDF] = true
	}
	for _, ref := range state.PreviousPDFs {
		if !pipeline.IsRef(ref, "pdfs") || seen[ref] {
			return state, rev, workspace.ErrCorrupt
		}
		seen[ref] = true
	}
	return state, rev, nil
}

// Begin always allocates a fresh request token, including an A→B→A recipe change.
// Accepted inputs and the last published PDF remain selected until replaced.
func (s Stages) Begin(ctx context.Context, expected contract.FileRevision, recipe contract.RecipeID) (PipelineState, contract.FileRevision, error) {
	if !recipe.Valid() {
		return PipelineState{}, "", fmt.Errorf("invalid pipeline recipe")
	}
	return s.change(ctx, expected, func(state *PipelineState) error {
		id, err := contract.NewGenerationID()
		if err != nil {
			return err
		}
		state.Request = id
		state.Recipe = recipe
		state.Attempt = nil
		state.Operation = nil
		return nil
	})
}

// Advance commits any completed stage selections together. A font candidate is
// never selectable as accepted fonts, and render success alone never selects PDF.
// Retain attempts/results first; a rejected stale commit still leaves that evidence.
func (s Stages) Advance(ctx context.Context, expected contract.FileRevision, request contract.GenerationID, u StageUpdate) (PipelineState, contract.FileRevision, error) {
	return s.AdvanceGuarded(ctx, expected, request, u, nil)
}

// CommitGuard runs with the workspace lock held; it may hold the settings lock
// and must call commit only after freshness checks. Never reacquire workspace.
type CommitGuard func(commit func() error) error

// AdvanceGuarded checks request/revision and invokes guard before selecting retained stages.
// A nil guard adds no live-source checks; callers must supply any required freshness policy.
func (s Stages) AdvanceGuarded(ctx context.Context, expected contract.FileRevision, request contract.GenerationID, u StageUpdate, guard CommitGuard) (PipelineState, contract.FileRevision, error) {
	return s.changeGuarded(ctx, expected, guard, func(state *PipelineState) error {
		if state.Request != request || !pipeline.RequestID(request) {
			return ErrSuperseded
		}
		if u.Fonts == nil && u.Prepared == nil && u.Attempt == nil && u.PDF == nil && u.Operation == nil {
			return fmt.Errorf("empty stage update")
		}
		if u.Operation != nil {
			o, err := ReadOperation(s.Store, *u.Operation)
			if err != nil {
				return err
			}
			if o.Request != request {
				return ErrSuperseded
			}
			state.Operation = u.Operation
		}
		repo := pipeline.Repository{Store: s.Store}
		read := func(r *workspace.ArtifactRef, kind string) (pipeline.Record, error) {
			if r == nil || !pipeline.IsRef(*r, kind) {
				return pipeline.Record{}, fmt.Errorf("invalid %s selection", kind)
			}
			v, _, err := repo.Read(*r)
			return v, err
		}
		if u.Fonts != nil {
			if _, err := read(u.Fonts, "font-sets"); err != nil {
				return err
			}
			state.Fonts = u.Fonts
		}
		if u.Prepared != nil {
			p, err := read(u.Prepared, "prepared-projects")
			if err != nil {
				return err
			}
			if state.Fonts == nil || p.Prepared.Fonts != *state.Fonts {
				return fmt.Errorf("prepared project uses a different accepted font set")
			}
			state.Prepared = u.Prepared
		}
		if u.Attempt != nil {
			a, err := read(u.Attempt, "render-attempts")
			if err != nil {
				return err
			}
			if state.Prepared == nil || a.Attempt.Prepared != *state.Prepared || a.Attempt.Request != request {
				return ErrSuperseded
			}
			state.Attempt = u.Attempt
		}
		if u.PDF != nil {
			p, err := read(u.PDF, "pdfs")
			if err != nil {
				return err
			}
			a, err := read(state.Attempt, "render-attempts")
			if err != nil {
				return err
			}
			if p.PDF.Attempt != *state.Attempt || a.Attempt.Request != request || state.Prepared == nil || a.Attempt.Prepared != *state.Prepared || a.Attempt.Status != "succeeded" {
				return ErrSuperseded
			}
			if state.PDF != nil && *state.PDF != *u.PDF {
				state.PreviousPDFs = append(state.PreviousPDFs, *state.PDF)
			}
			// Reselecting a historical artifact still keeps the list unique.
			for n, ref := range state.PreviousPDFs {
				if ref == *u.PDF {
					state.PreviousPDFs = append(state.PreviousPDFs[:n], state.PreviousPDFs[n+1:]...)
					break
				}
			}
			state.PDF = u.PDF
		}
		return nil
	})
}
func (s Stages) change(ctx context.Context, expected contract.FileRevision, edit func(*PipelineState) error) (PipelineState, contract.FileRevision, error) {
	return s.changeGuarded(ctx, expected, nil, edit)
}
func (s Stages) changeGuarded(ctx context.Context, expected contract.FileRevision, guard CommitGuard, edit func(*PipelineState) error) (PipelineState, contract.FileRevision, error) {
	var next PipelineState
	var revision contract.FileRevision
	err := s.Store.WithLock(func(tx *workspace.Transaction) error {
		commit := func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			current, rev, err := s.Current()
			if err != nil {
				return err
			}
			if rev != expected {
				return workspace.ErrConflict
			}
			if err = edit(&current); err != nil {
				return err
			}
			id, err := contract.NewGenerationID()
			if err != nil {
				return err
			}
			ref := workspace.ArtifactRef{Kind: "pipeline-states", ID: string(id)}
			b, err := json.Marshal(current)
			if err != nil {
				return err
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			if err = tx.Put(ref, map[string][]byte{"state.json": b}); err != nil {
				return err
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			// Decode the return snapshot before the reference commit; after that commit
			// there must be no fallible read that reports a published update as failed.
			if err = json.Unmarshal(b, &next); err != nil {
				return err
			}
			if err = tx.UpdateReference(CurrentPipeline, expected, ref); err != nil {
				return err
			}
			referenceBytes, _ := json.Marshal(workspace.Reference{SchemaVersion: 1, Artifact: ref})
			revision = contract.FileHash(referenceBytes)
			return nil
		}
		if guard != nil {
			return guard(commit)
		}
		return commit()
	})
	if err != nil {
		return PipelineState{}, "", err
	}
	return next, revision, nil
}
