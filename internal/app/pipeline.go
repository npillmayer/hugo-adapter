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

const CurrentPipeline = "current-pipeline"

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
}
type StageUpdate struct {
	Fonts, Prepared, Attempt, PDF *workspace.ArtifactRef
}

// Stages supplies storage transitions only. P9–P12 must qualify their inputs and
// outcomes before constructing records; no subprocess or PDF validator runs here.
type Stages struct{ Store *workspace.Store }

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
		return nil
	})
}

// Advance commits any completed stage selections together. A font candidate is
// never selectable as accepted fonts, and render success alone never selects PDF.
// Retain attempts/results first; a rejected stale commit still leaves that evidence.
func (s Stages) Advance(ctx context.Context, expected contract.FileRevision, request contract.GenerationID, u StageUpdate) (PipelineState, contract.FileRevision, error) {
	return s.change(ctx, expected, func(state *PipelineState) error {
		if state.Request != request || !pipeline.RequestID(request) {
			return ErrSuperseded
		}
		if u.Fonts == nil && u.Prepared == nil && u.Attempt == nil && u.PDF == nil {
			return fmt.Errorf("empty stage update")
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
			state.PDF = u.PDF
		}
		return nil
	})
}
func (s Stages) change(ctx context.Context, expected contract.FileRevision, edit func(*PipelineState) error) (PipelineState, contract.FileRevision, error) {
	var next PipelineState
	var revision contract.FileRevision
	err := s.Store.WithLock(func(tx *workspace.Transaction) error {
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
	})
	if err != nil {
		return PipelineState{}, "", err
	}
	return next, revision, nil
}
