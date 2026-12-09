package app

import (
	"context"
	"fmt"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// CaptureDesign resolves the publication's explicit printDesign binding. Proof
// selection is intentionally absent from resolution. Retention selects no state.
func CaptureDesign(ctx context.Context, c project.PipelineContext, repo pipeline.Repository) (workspace.ArtifactRef, error) {
	if c.ConsumerProfile != contract.PreProfileV1 {
		return workspace.ArtifactRef{}, fmt.Errorf("unsupported design consumer profile")
	}
	s, err := printdesign.Resolve(ctx, printdesign.Reference{Name: c.DesignName, File: c.DesignFile, Revision: c.DesignRevision})
	if err != nil {
		return workspace.ArtifactRef{}, err
	}
	return s.Retain(ctx, repo)
}
