package app

import (
	"context"
	"fmt"

	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Fonts orchestrates explicit discovery/application and reuse from saved settings.
// Accepted references belong to publication/design pairs, independently of the
// currently rendered pipeline state and its last successful PDF.
type Fonts struct {
	Store  *workspace.Store
	Runner process.Runner
}

func (f Fonts) service() fontset.Service { return fontset.Service{Store: f.Store, Runner: f.Runner} }
func fontContext(settings string, env []string) (*project.Document, project.PipelineContext, fontset.Target, error) {
	d, err := project.Load(settings)
	if err != nil {
		return nil, project.PipelineContext{}, fontset.Target{}, err
	}
	c, _, err := d.ResolvePipeline(env)
	if err != nil {
		return nil, c, fontset.Target{}, err
	}
	s := d.Settings()
	return d, c, fontset.Target{Publication: s.Proofs[s.Active.Proof].Publication, Design: c.DesignName}, nil
}

// Plan captures a candidate using the active publication design. A nonempty
// refreshProvider explicitly refreshes one configured catalog; accepted fonts remain unchanged.
func (f Fonts) Plan(ctx context.Context, settings string, env []string, refreshProvider string) (fontset.Plan, error) {
	var zero fontset.Plan
	_, c, t, err := fontContext(settings, env)
	if err != nil {
		return zero, err
	}
	c.Fontfind.Executable, err = process.Lookup(c.Fontfind.Executable, c.Fontfind.Environment.Entries())
	if err != nil {
		return zero, prerequisite("fontfind_unavailable", "The configured fontfind executable is unavailable.", "configure tool fontfind --executable PATH")
	}
	if c.AcceptancePolicy != fontset.HighOrModerate {
		return zero, fmt.Errorf("choose a supported explicit font acceptance policy")
	}
	design, err := CaptureDesign(ctx, c, pipeline.Repository{Store: f.Store})
	if err != nil {
		return zero, err
	}
	catalogs := []fontset.Catalog{}
	selected := -1
	for i, cat := range c.Catalogs {
		catalogs = append(catalogs, fontset.Catalog{Provider: cat.Provider, Path: cat.Path})
		if cat.Provider == refreshProvider {
			if selected >= 0 {
				return zero, fmt.Errorf("refresh provider is ambiguous in configured catalogs")
			}
			selected = i
		}
	}
	if refreshProvider != "" {
		if selected < 0 {
			return zero, fmt.Errorf("refresh provider is not a configured catalog")
		}
		ref, err := f.service().Refresh(ctx, c.Fontfind, refreshProvider)
		if err != nil {
			return zero, err
		}
		catalogs[selected] = fontset.Catalog{Provider: refreshProvider, Snapshot: &ref}
	}
	return f.service().Plan(ctx, fontset.Options{Target: t, Design: design, Policy: c.AcceptancePolicy, Tool: c.Fontfind, Catalogs: catalogs})
}

// Apply accepts the specified candidate under current settings and workspace
// revision guards. It never reruns discovery or substitutes another candidate.
func (f Fonts) Apply(ctx context.Context, settings string, env []string, candidate workspace.ArtifactRef) (*fontset.Accepted, error) {
	d, c, t, err := fontContext(settings, env)
	if err != nil {
		return nil, err
	}
	design, err := CaptureDesign(ctx, c, pipeline.Repository{Store: f.Store})
	if err != nil {
		return nil, err
	}
	guard := func(commit func() error) error {
		return workspace.WithFileLock(d.Path(), func() error {
			current, err := project.Load(d.Path())
			if err != nil {
				return err
			}
			if current.Revision() != d.Revision() {
				return workspace.ErrConflict
			}
			return commit()
		})
	}
	return f.service().Apply(ctx, t, design, c.AcceptancePolicy, candidate, guard)
}

// Reuse verifies the active publication/design accepted set without invoking fontfind or reading catalogs.
func (f Fonts) Reuse(ctx context.Context, settings string, env []string) (*fontset.Accepted, error) {
	_, c, t, err := fontContext(settings, env)
	if err != nil {
		return nil, err
	}
	design, err := CaptureDesign(ctx, c, pipeline.Repository{Store: f.Store})
	if err != nil {
		return nil, err
	}
	return f.service().Reuse(t, design, c.AcceptancePolicy)
}

// RefreshCatalog captures one configured provider catalog without selecting fonts or changing author catalogs.
func (f Fonts) RefreshCatalog(ctx context.Context, settings string, env []string, provider string) (workspace.ArtifactRef, error) {
	_, c, _, err := fontContext(settings, env)
	if err != nil {
		return workspace.ArtifactRef{}, err
	}
	return f.service().Refresh(ctx, c.Fontfind, provider)
}
