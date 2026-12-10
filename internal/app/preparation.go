package app

import (
	"context"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/preparation"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Preparer validates and selects a portable project for an existing request.
// Guard supplies additional desired-state checks at the commit boundary.
type Preparer struct {
	Store *workspace.Store
	Guard CommitGuard
}

// Prepare consumes captured references for a registered pipeline request. Saved
// settings/desired-state orchestration belongs to the build/CLI workflow. Failed
// validation or a superseded request leaves the previous prepared input/PDF selected.
func (p Preparer) Prepare(ctx context.Context, revision contract.FileRevision, request contract.GenerationID, in preparation.Inputs) (workspace.ArtifactRef, PipelineState, contract.FileRevision, error) {
	repo := pipeline.Repository{Store: p.Store}
	s, err := preparation.Build(ctx, repo, in)
	if err != nil {
		return workspace.ArtifactRef{}, PipelineState{}, "", err
	}
	ref, err := s.Retain(ctx, repo)
	if err != nil {
		return workspace.ArtifactRef{}, PipelineState{}, "", err
	}
	if _, err = preparation.Open(repo, ref); err != nil {
		return ref, PipelineState{}, "", err
	}
	state, next, err := (Stages{Store: p.Store}).AdvanceGuarded(ctx, revision, request, StageUpdate{Fonts: &in.Fonts, Prepared: &ref}, p.Guard)
	return ref, state, next, err
}
