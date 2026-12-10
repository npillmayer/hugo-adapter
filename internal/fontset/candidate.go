package fontset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"reflect"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// HighOrModerate names the policy admitting HIGH/MODERATE discovery matches and
// explicit-path sources. Every candidate still requires explicit application.
const HighOrModerate = "high-or-moderate-v1"

// Target scopes acceptance to a publication and design name, independently of proof membership.
type Target struct {
	Publication string `json:"publication"`
	Design      string `json:"design"`
}

func (t Target) valid() bool { return contract.Name(t.Publication) && contract.Name(t.Design) }
func (t Target) reference() string {
	b, _ := json.Marshal(t)
	return "accepted-fonts-" + string(contract.DigestBytes(b))
}

// Face preserves role order and absent confidence for explicit-path sources.
// The raw report separately retains source/catalog provenance and explanations.
type Face struct {
	Role       string                 `json:"role"`
	Path       string                 `json:"path"`
	SHA256     contract.ContentDigest `json:"sha256"`
	Family     string                 `json:"family,omitempty"`
	Weight     float64                `json:"weight,omitempty"`
	Slant      string                 `json:"slant,omitempty"`
	Confidence string                 `json:"confidence,omitempty"`
	Face       *int                   `json:"face,omitempty"`
	Axes       []axis                 `json:"axes,omitempty"`
	Backend    string                 `json:"backend,omitempty"`
}

// Review captures mapping identity, complete byte inventory and ordered font-role choices.
type Review struct {
	Identity contract.RecipeID        `json:"identity"`
	Mapping  contract.ContentDigest   `json:"mapping"`
	Files    []contract.InventoryFile `json:"files"`
	Faces    []Face                   `json:"faces"`
}

// Change compares one role against accepted fonts; nil Before or After denotes addition or removal.
type Change struct {
	Role   string `json:"role"`
	Before *Face  `json:"before,omitempty"`
	After  *Face  `json:"after,omitempty"`
}

// Delta summarizes an initial, changed or unchanged candidate relative to the accepted set.
type Delta struct {
	Status         string   `json:"status"`
	MappingChanged bool     `json:"mapping_changed"`
	Changes        []Change `json:"changes"`
}

// CatalogEvidence identifies a copied catalog and, when supplied, its explicit refresh snapshot.
type CatalogEvidence struct {
	Provider string                 `json:"provider"`
	File     string                 `json:"file"`
	SHA256   contract.ContentDigest `json:"sha256"`
	Snapshot *workspace.ArtifactRef `json:"snapshot,omitempty"`
}

// Candidate retains collection evidence and the accepted-selection revision observed at planning.
// It is reviewable evidence, not permission to use fonts in a render.
type Candidate struct {
	SchemaVersion   int                    `json:"schema_version"`
	Target          Target                 `json:"target"`
	Design          workspace.ArtifactRef  `json:"design"`
	Requirements    contract.ContentDigest `json:"requirements"`
	Policy          string                 `json:"policy"`
	BaseRevision    contract.FileRevision  `json:"base_revision,omitempty"`
	OutputDirectory string                 `json:"output_directory"`
	Invocation      process.Invocation     `json:"invocation"`
	Process         process.ProcessSummary `json:"process"`
	Catalogs        []CatalogEvidence      `json:"catalogs"`
	Review          Review                 `json:"review"`
	Delta           Delta                  `json:"delta"`
}

// Plan pairs a retained candidate reference with its review and collection evidence.
type Plan struct {
	Reference workspace.ArtifactRef `json:"reference"`
	Candidate Candidate             `json:"candidate"`
}

func completed(p process.ProcessSummary) bool {
	return p.Status == "succeeded" && p.Started && p.ExitCode != nil && *p.ExitCode == 0 && !p.Truncated && p.CleanupComplete
}

func inspectCollection(policy, output string, roles []role, raw []byte, files map[string][]byte) (Review, error) {
	var zero Review
	if policy != HighOrModerate {
		return zero, fmt.Errorf("unknown font acceptance policy %q", policy)
	}
	var report collectionReport
	if err := decodeWire(raw, &report); err != nil {
		return zero, fmt.Errorf("collection report: %w", err)
	}
	if (report.Publication != "published" && report.Publication != "unchanged") || report.MappingPath != filepath.Join(output, "fonts.yaml") || len(report.Entries) != len(roles) || len(report.Pruned) != 0 {
		return zero, fmt.Errorf("incomplete/inconsistent collection report")
	}
	paths, err := mappingPaths(files["fonts.yaml"], roles)
	if err != nil {
		return zero, err
	}
	r := Review{Mapping: contract.DigestBytes(files["fonts.yaml"]), Faces: []Face{}}
	used := map[string]bool{"fonts.yaml": true}
	for i, p := range paths {
		e := report.Entries[i]
		source := roles[i].Source
		b, ok := files[p]
		if !contract.ProjectPath(p) || path.Dir(p) != "fonts" || !ok || e.Path != p || e.Requirement != roles[i].ID || e.CacheHit != nil || e.CachePath != "" {
			return zero, fmt.Errorf("mapping/report/font closure mismatch for %s", roles[i].ID)
		}
		digest := contract.DigestBytes(b)
		if p != "fonts/fontfind-"+string(digest)+".ttf" {
			return zero, fmt.Errorf("font filename does not bind captured TrueType bytes")
		}
		if !used[p] {
			if err := staticFont(b); err != nil {
				return zero, fmt.Errorf("%s: %w", roles[i].ID, err)
			}
		}
		used[p] = true
		if (source.Find == nil) != (e.Match == nil) {
			return zero, fmt.Errorf("match confidence disagrees with source kind")
		}
		if e.Preparation != nil {
			return zero, fmt.Errorf("unexpected preparation outside static-font capabilities")
		}
		f := Face{Role: e.Requirement, Path: p, SHA256: digest}
		if e.Match != nil {
			if e.Match.Confidence != "HIGH" && e.Match.Confidence != "MODERATE" {
				return zero, fmt.Errorf("%s: %s confidence rejected by %s", e.Requirement, e.Match.Confidence, policy)
			}
			f.Confidence = e.Match.Confidence
			if e.Match.Actual.Family != nil {
				f.Family = *e.Match.Actual.Family
			}
			if e.Match.Actual.Weight != nil {
				f.Weight = *e.Match.Actual.Weight
			}
			if e.Match.Actual.Slant != nil {
				f.Slant = *e.Match.Actual.Slant
			}
		}
		r.Faces = append(r.Faces, f)
	}
	if len(used) != len(files) {
		return zero, fmt.Errorf("unreferenced candidate payload file")
	}
	listed := map[string]bool{}
	for _, p := range append(append([]string{}, report.Created...), report.Reused...) {
		if !used[p] || p == "fonts.yaml" || listed[p] {
			return zero, fmt.Errorf("inconsistent collected file lists")
		}
		listed[p] = true
	}
	if len(listed) != len(used)-1 {
		return zero, fmt.Errorf("incomplete collected file lists")
	}
	r.Files, err = contract.Inventory(files)
	if err != nil {
		return zero, err
	}
	r.Identity, err = contract.NewRecipeID(struct {
		Mapping contract.ContentDigest
		Files   []contract.InventoryFile
		Faces   []Face
	}{r.Mapping, r.Files, r.Faces})
	return r, err
}

func compare(old *Review, next Review) Delta {
	d := Delta{Status: "initial", MappingChanged: true, Changes: []Change{}}
	before := map[string]Face{}
	if old != nil {
		d.Status = "changed"
		d.MappingChanged = old.Mapping != next.Mapping
		for _, f := range old.Faces {
			before[f.Role] = f
		}
		if old.Identity == next.Identity {
			d.Status = "unchanged"
		}
	}
	for _, f := range next.Faces {
		prev, ok := before[f.Role]
		if !ok {
			f := f
			d.Changes = append(d.Changes, Change{Role: f.Role, After: &f})
		} else if !reflect.DeepEqual(prev, f) {
			prev, f := prev, f
			d.Changes = append(d.Changes, Change{f.Role, &prev, &f})
		}
		delete(before, f.Role)
	}
	if old != nil {
		for _, f := range old.Faces {
			if _, ok := before[f.Role]; ok {
				f := f
				d.Changes = append(d.Changes, Change{Role: f.Role, Before: &f})
			}
		}
	}
	return d
}

// ReadPlan verifies retained candidate inputs, mapping, report and fonts without
// consulting their original paths; returned payload bytes are private evidence.
func (s Service) ReadPlan(ref workspace.ArtifactRef) (Plan, map[string][]byte, error) {
	var p Plan
	r, files, err := s.repo().Read(ref)
	if err != nil {
		return p, nil, err
	}
	if r.Candidate == nil {
		return p, nil, fmt.Errorf("expected font candidate")
	}
	var c Candidate
	if err := contract.DecodeStrict(files["plan.json"], &c); err != nil {
		return p, nil, err
	}
	if c.SchemaVersion != 1 || !c.Target.valid() || c.Policy != HighOrModerate || !completed(c.Process) || c.Catalogs == nil || !filepath.IsAbs(c.OutputDirectory) || c.Design != r.Candidate.Design || c.Requirements != r.Candidate.Requirements || c.Policy != r.Candidate.Policy || c.Invocation.Tool != r.Candidate.Tool || !c.Invocation.Identity.Valid() {
		return p, nil, fmt.Errorf("invalid candidate evidence")
	}
	design, err := printdesign.Open(s.repo(), c.Design)
	if err != nil {
		return p, nil, err
	}
	e := design.Evidence()
	if e.Name != c.Target.Design || e.RequirementsDigest != c.Requirements {
		return p, nil, fmt.Errorf("candidate design/requirements mismatch")
	}
	roles, err := loadRequirements(design.Files()[e.Requirements])
	if err != nil {
		return p, nil, err
	}
	payload := map[string][]byte{}
	for _, f := range c.Review.Files {
		if b, ok := files["project/"+f.Path]; ok {
			payload[f.Path] = b
		}
	}
	if err := contract.VerifyInventory(c.Review.Files, payload); err != nil {
		return p, nil, err
	}
	actual, err := inspectCollection(c.Policy, c.OutputDirectory, roles, files[r.Candidate.Report], payload)
	if err != nil {
		return p, nil, err
	}
	paths, err := mappingPaths(payload["fonts.yaml"], roles)
	if err != nil {
		return p, nil, err
	}
	if err := explicitBytes(roles, paths, design.Files(), payload); err != nil {
		return p, nil, err
	}
	a, _ := json.Marshal(actual)
	b, _ := json.Marshal(c.Review)
	if !bytes.Equal(a, b) || r.Candidate.Mapping != "project/fonts.yaml" {
		return p, nil, fmt.Errorf("candidate review differs from collected bytes")
	}
	for _, cat := range c.Catalogs {
		data, ok := files[cat.File]
		if !ok || !provider(cat.Provider) || contract.DigestBytes(data) != cat.SHA256 {
			return p, nil, fmt.Errorf("catalog evidence mismatch")
		}
	}
	return Plan{ref, c}, payload, nil
}

func (s Service) repo() pipeline.Repository { return pipeline.Repository{Store: s.Store} }

// ValidateCollection rechecks portable collected bytes and their original report
// against a captured design. It does not assert that a user accepted the result.
func ValidateCollection(design *printdesign.Snapshot, policy, output string, report []byte, files map[string][]byte) (Review, error) {
	e := design.Evidence()
	inputs := design.Files()
	roles, err := loadRequirements(inputs[e.Requirements])
	if err != nil {
		return Review{}, err
	}
	r, err := inspectCollection(policy, output, roles, report, files)
	if err != nil {
		return r, err
	}
	paths, err := mappingPaths(files["fonts.yaml"], roles)
	if err != nil {
		return r, err
	}
	return r, explicitBytes(roles, paths, inputs, files)
}
