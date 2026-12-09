package fontset

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

type catalogProblem struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}
type catalogRecord struct {
	Resource string          `json:"resource"`
	Actual   actual          `json:"actual"`
	Scope    int             `json:"scope,omitempty"`
	Typeface string          `json:"typeface_name,omitempty"`
	Problem  *catalogProblem `json:"problem,omitempty"`
}
type inspection struct {
	Provider string          `json:"provider"`
	Path     string          `json:"path"`
	Entries  int             `json:"entries"`
	Records  []catalogRecord `json:"records"`
}
type refreshed struct {
	Provider string `json:"provider"`
	Path     string `json:"path"`
	Entries  int    `json:"entries"`
}
type catalogSnapshot struct {
	SchemaVersion int                    `json:"schema_version"`
	Provider      string                 `json:"provider"`
	SHA256        contract.ContentDigest `json:"sha256"`
	Invocation    process.Invocation     `json:"invocation"`
	Process       process.ProcessSummary `json:"process"`
}

func wireProvider(provider string) string {
	if provider == "macos" {
		return "macos-catalog"
	}
	return provider
}

func (s Service) inspectCatalog(ctx context.Context, j workspace.Job, t project.ResolvedTool, dir, label, provider, file string) (int, error) {
	_, r, err := s.run(ctx, j, t, dir, label, "catalog", "inspect", "--provider", provider, "--input", file, "--json")
	if err != nil {
		return 0, err
	}
	var in inspection
	if err := decodeWire(r.Stdout(), &in); err != nil {
		return 0, err
	}
	if in.Provider != wireProvider(provider) || in.Path != file || in.Entries != len(in.Records) {
		return 0, fmt.Errorf("catalog inspection report mismatch")
	}
	// Copying a catalog must not change its resource bases. Only absolute local
	// font paths are admitted in these two saved-provider profiles.
	for _, r := range in.Records {
		if !filepath.IsAbs(r.Resource) {
			return 0, fmt.Errorf("catalog contains a nonabsolute font resource")
		}
	}
	return in.Entries, nil
}

// Refresh runs only the explicitly selected macOS provider. It writes a new
// adapter-owned snapshot, never the saved source catalog, settings or font set.
// The returned catalog can be selected explicitly for a later Plan operation.
func (s Service) Refresh(ctx context.Context, t project.ResolvedTool, provider string) (workspace.ArtifactRef, error) {
	var zero workspace.ArtifactRef
	if ctx == nil || provider != "macos" {
		return zero, fmt.Errorf("explicit macos refresh is the initial qualified host provider")
	}
	job, dir, err := s.Store.AllocateJob("fontfind")
	if err != nil {
		return zero, err
	}
	file := filepath.Join(dir, "catalog.json")
	in, r, err := s.run(ctx, job, t, dir, "refresh", "catalog", "refresh", "--provider", provider, "--output", file, "--json")
	if err != nil {
		return zero, err
	}
	var report refreshed
	if err := decodeWire(r.Stdout(), &report); err != nil {
		return zero, err
	}
	if report.Provider != wireProvider(provider) || report.Path != file || report.Entries < 0 {
		return zero, fmt.Errorf("refresh report mismatch")
	}
	entries, err := s.inspectCatalog(ctx, job, t, dir, "inspect-refresh", provider, file)
	if err != nil {
		return zero, err
	}
	if entries != report.Entries {
		return zero, fmt.Errorf("refresh/inspection count mismatch")
	}
	root, err := s.Store.OpenJobOutput(job)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	b, err := resources.DiskReader(root)("catalog.json")
	if err != nil {
		return zero, err
	}
	meta := catalogSnapshot{1, provider, contract.DigestBytes(b), in, r.Summary}
	raw, err := json.Marshal(meta)
	if err != nil {
		return zero, err
	}
	id, err := contract.NewGenerationID()
	if err != nil {
		return zero, err
	}
	ref := workspace.ArtifactRef{Kind: "font-catalogs", ID: string(id)}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	err = s.Store.Put(ref, map[string][]byte{"catalog.json": b, "snapshot.json": raw, "refresh.json": r.Stdout()})
	if err != nil {
		return zero, err
	}
	return ref, nil
}
func (s Service) catalogBytes(ref workspace.ArtifactRef, provider string) ([]byte, error) {
	if ref.Kind != "font-catalogs" {
		return nil, fmt.Errorf("expected catalog snapshot")
	}
	files, err := s.Store.Read(ref)
	if err != nil {
		return nil, err
	}
	var m catalogSnapshot
	if err := contract.DecodeStrict(files["snapshot.json"], &m); err != nil {
		return nil, err
	}
	if m.SchemaVersion != 1 || m.Provider != provider || !completed(m.Process) || contract.DigestBytes(files["catalog.json"]) != m.SHA256 {
		return nil, fmt.Errorf("invalid catalog snapshot")
	}
	return files["catalog.json"], nil
}
