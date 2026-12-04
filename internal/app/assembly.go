// Package app coordinates adapter operations; it does not interpret Markdown
// or perform typesetting. Assembly success and current-result promotion differ.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"sort"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/assembly"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/integration"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

const RequestedAssembly = "requested-assembly"
const CurrentAssembly = "current-assembly"

var ErrInvalidated = errors.New("assembly inputs changed")
var ErrPrerequisite = errors.New("assembly context is not ready")

type Assembler struct {
	Plans  plan.Service
	Runner hugo.Runner
}
type Launch struct {
	Generation  contract.GenerationID  `json:"generation"`
	Plan        contract.PlanID        `json:"plan_id"`
	Request     contract.Request       `json:"request"`
	Executable  hugo.ToolIdentity      `json:"executable"`
	Directory   string                 `json:"directory"`
	Args        []string               `json:"args"`
	Environment contract.EnvironmentID `json:"environment_id"`
	Destination string                 `json:"destination"`
	Started     time.Time              `json:"started"`
	ClockPolicy string                 `json:"clock_policy"`
}
type InventoryFile struct {
	Path   string                `json:"path"`
	Size   int                   `json:"size"`
	Digest contract.FileRevision `json:"digest"`
}
type Result struct {
	SchemaVersion     int                           `json:"schema_version"`
	Status            string                        `json:"status"`
	Launch            Launch                        `json:"launch"`
	Process           hugo.ProcessSummary           `json:"process"`
	Manifest          contract.Manifest             `json:"manifest"`
	Mapping           resources.Mapping             `json:"mapping"`
	HTML              string                        `json:"html"`
	ManifestPath      string                        `json:"manifest_path"`
	RawHTMLDigest     contract.FileRevision         `json:"raw_html_digest"`
	HTMLDigest        contract.FileRevision         `json:"html_digest"`
	Validation        contract.ValidationProfile    `json:"validation_profile"`
	Normalization     contract.NormalizationProfile `json:"normalization_profile"`
	SourceDigest      contract.FileRevision         `json:"source_digest"`
	SourceConsistency string                        `json:"source_consistency"`
	Checks            []string                      `json:"checks"`
	Pending           []string                      `json:"pending"`
	Hyperlinks        []string                      `json:"hyperlinks"`
}
type Outcome struct {
	Generation  contract.GenerationID `json:"generation"`
	Status      string                `json:"status"`
	Phase       string                `json:"phase"`
	Promoted    bool                  `json:"promoted"`
	Superseded  bool                  `json:"superseded"`
	Artifact    workspace.ArtifactRef `json:"artifact"`
	Diagnostics []contract.Diagnostic `json:"diagnostics"`
	Result      *Result               `json:"result,omitempty"`
}

func encoded(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// Assemble executes a verified explicit plan, or the applied plan when id is
// empty. New launches supersede older ones at registration, even if they fail.
func (a Assembler) Assemble(ctx context.Context, settings string, env []string, id contract.PlanID) (out Outcome, err error) {
	out = Outcome{Status: "failed", Phase: "launch", Diagnostics: []contract.Diagnostic{}}
	var current plan.Current
	var launch Launch
	var before sourceObservation
	var requested workspace.ArtifactRef
	var store *workspace.Store
	var work string
	defer func() {
		if err != nil {
			if ctx.Err() != nil {
				out.Status = "cancelled"
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					out.Status = "timed-out"
				}
				err = ctx.Err()
			} else if errors.Is(err, plan.ErrStale) || errors.Is(err, ErrInvalidated) {
				out.Status = "invalidated"
			}
			out.Diagnostics = append(out.Diagnostics, contract.Diagnostic{Code: "assembly_" + out.Status, Phase: out.Phase, Message: err.Error()})
		}
		if store != nil {
			if writeErr := store.WriteBuild(out.Generation, "outcome.json", encoded(out)); writeErr != nil {
				// Publication is already committed. A diagnostic-write failure
				// must not turn a successfully selected result into a failed run.
				out.Diagnostics = append(out.Diagnostics, contract.Diagnostic{Code: "outcome_log_unavailable", Phase: "retention", Message: "Could not retain the run outcome log."})
				if err == nil && !out.Promoted && out.Status != "validated" {
					err = writeErr
				}
			}
			store.Close()
		}
	}()
	err = a.Plans.WithCurrent(ctx, settings, env, id, func(s *workspace.Store, tx *workspace.Transaction, c plan.Current) error {
		if err := launchStorage(c); err != nil {
			return err
		}
		if err := tx.PrepareDirectory("cache/hugo-resources"); err != nil {
			return err
		}
		var err error
		before, err = observeSources(c)
		if err != nil {
			return err
		}
		generation, destination, err := tx.AllocateGeneration()
		if err != nil {
			return err
		}
		out.Generation = generation
		args := append(append([]string{}, c.Plan.Launch.Args...), "--destination", destination, "--watch=false", "--renderToMemory=false")
		clock := "Hugo live clock"
		if c.Plan.Basis.Options.Clock != "" {
			clock = "fixed: " + c.Plan.Basis.Options.Clock
		}
		launch = Launch{generation, c.Plan.ID, c.Plan.Request, c.Plan.Basis.Tool, c.Plan.Launch.Directory, args, c.Environment.Identity(), destination, time.Now().UTC(), clock}
		if err := s.WriteBuild(generation, "launch.json", encoded(launch)); err != nil {
			return err
		}
		if err := s.WriteBuild(generation, "sources-before.json", encoded(before)); err != nil {
			return err
		}
		requested = workspace.ArtifactRef{Kind: "assemblies", ID: string(generation) + "-request"}
		if err := tx.Put(requested, map[string][]byte{"launch.json": encoded(launch)}); err != nil {
			return err
		}
		_, revision, err := s.Reference(RequestedAssembly)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := tx.UpdateReference(RequestedAssembly, revision, requested); err != nil {
			return err
		}
		current = c
		work = c.Plan.Basis.Context.WorkDir
		return nil
	})
	if err != nil {
		return out, err
	}
	store, err = workspace.OpenExisting(work, settings)
	if err != nil {
		return out, err
	}
	out.Phase = "hugo"
	command := hugo.Command{Executable: launch.Executable.Path, Args: launch.Args, Dir: launch.Directory, Env: current.Environment.Entries()}
	expected := current.Config
	expected["publishdir"] = encoded(launch.Destination)
	build, buildErr := hugo.Build(ctx, a.Runner, command, launch.Request.Language, expected)
	for name, data := range map[string][]byte{"stdout.log": build.Process.Stdout(), "stderr.log": build.Process.Stderr(), "process.json": encoded(build.Process.Summary), "private-probes.json": encoded(build.Probes)} {
		if e := store.WriteBuild(out.Generation, name, data); e != nil {
			return out, e
		}
	}
	if buildErr != nil {
		if build.Process.Summary.Status == "timed_out" {
			out.Status = "timed-out"
		}
		return out, buildErr
	}
	out.Phase = "validation"
	root, err := store.OpenBuildOutput(out.Generation)
	if err != nil {
		return out, err
	}
	defer root.Close()
	p := current.Plan
	pkg, err := integration.Load(p.Basis.PackagePath)
	if err != nil || pkg.Digest() != p.Basis.PackageDigest {
		return out, ErrInvalidated
	}
	d := pkg.Descriptor()
	digests := map[string]contract.FileRevision{}
	for _, style := range d.Locator.Styles {
		digests[style] = d.Files["static/"+style]
	}
	expect := assembly.Expectation{Request: p.Request, BaseURL: p.Assembly.BaseURL, HTML: d.Locator.HTML, Manifest: d.Locator.Manifest, Styles: d.Locator.Styles, StyleDigests: digests, Validation: d.Validation, Normalization: d.Normalization}
	validated, err := assembly.Validate(resources.DiskReader(root), expect)
	if err != nil {
		return out, err
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	out.Phase = "promotion"
	// Retain the package and select it while settings/plan/application state is
	// freshly checked under the same locks used to register launches.
	err = a.Plans.WithCurrent(ctx, settings, env, p.ID, func(s *workspace.Store, tx *workspace.Transaction, c plan.Current) error {
		if !reflect.DeepEqual(c.Active, current.Active) {
			return ErrInvalidated
		}
		after, err := observeSources(c)
		if err != nil {
			return err
		}
		if err := s.WriteBuild(out.Generation, "sources-after.json", encoded(after)); err != nil {
			return err
		}
		if before.Digest != after.Digest {
			return ErrInvalidated
		}
		result := Result{SchemaVersion: 1, Status: "validated", Launch: launch, Process: build.Process.Summary, Manifest: validated.Manifest, Mapping: resources.Mapping{BaseURL: expect.BaseURL}, HTML: expect.HTML, ManifestPath: expect.Manifest, RawHTMLDigest: validated.Normalized.RawDigest, HTMLDigest: validated.Normalized.Digest, Validation: expect.Validation, Normalization: expect.Normalization, SourceDigest: after.Digest, SourceConsistency: "observed-stable; not an atomic source snapshot", Checks: []string{"finite-process-completed", "manifest-request-and-selection", "normalized-member-dom", "captured-resource-closure", "package-stylesheet-digests", "captured-bytes-revalidated", "plan-and-source-freshness"}, Pending: []string{"Typesetter page template and font selection (including system/local fonts)", "Glyph coverage, shaping, CSS layout support, pagination and PDF"}, Hyperlinks: validated.Hyperlinks}
		files := map[string][]byte{"result.json": encoded(result), "launch.json": encoded(launch)}
		inventory := []InventoryFile{}
		for name, data := range validated.Files {
			files["publication/"+name] = data
			inventory = append(inventory, InventoryFile{name, len(data), contract.FileHash(data)})
		}
		sort.Slice(inventory, func(i, j int) bool { return inventory[i].Path < inventory[j].Path })
		files["inventory.json"] = encoded(struct {
			Files      []InventoryFile  `json:"files"`
			Resources  []resources.File `json:"resources"`
			LocalFonts bool             `json:"local_fonts_pending"`
		}{inventory, validated.Resources, validated.LocalFonts})
		ref := workspace.ArtifactRef{Kind: "assemblies", ID: string(out.Generation)}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := tx.Put(ref, files); err != nil {
			return err
		}
		// Store verifies copied bytes before any reference can select them.
		retained, err := s.Read(ref)
		if err != nil {
			return err
		}
		for _, f := range inventory {
			if contract.FileHash(retained["publication/"+f.Path]) != f.Digest {
				return workspace.ErrCorrupt
			}
		}
		latest, _, err := s.Reference(RequestedAssembly)
		if err != nil {
			return err
		}
		out.Artifact = ref
		out.Result = &result
		out.Status = "validated"
		if latest.Artifact != requested {
			out.Superseded = true
			return nil
		}
		_, revision, err := s.Reference(CurrentAssembly)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := tx.UpdateReference(CurrentAssembly, revision, ref); err != nil {
			return err
		}
		out.Promoted = true
		return nil
	})
	if err != nil {
		out.Status = "failed"
		return out, err
	}
	out.Phase = "complete"
	return out, nil
}

// ArtifactPath is only a location helper; reading it does not certify freshness.
func ArtifactPath(work string, ref workspace.ArtifactRef) string {
	return filepath.Join(work, ref.Kind, ref.ID)
}
