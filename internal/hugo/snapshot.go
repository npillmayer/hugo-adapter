package hugo

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Coverage states which observations are complete and whether automatic overlay planning is supported.
type Coverage struct {
	SourceInventory     bool     `json:"source_inventory"`
	EffectiveResolution bool     `json:"effective_resolution"`
	CanPlanOverlay      bool     `json:"can_plan_overlay"`
	InputConsistency    string   `json:"input_consistency"`
	Limitations         []string `json:"limitations"`
}

// ToolIdentity binds the inspected Hugo executable, version and qualified capabilities.
type ToolIdentity struct {
	Path         string                `json:"path"`
	Version      string                `json:"version"`
	Digest       contract.FileRevision `json:"digest"`
	Capabilities []string              `json:"capabilities"`
}

// SourceRecord inventories an observed configuration input, including absent files and ownership.
type SourceRecord struct {
	Path     string                `json:"path"`
	RealPath string                `json:"real_path,omitempty"`
	Owner    string                `json:"owner"`
	Role     string                `json:"role"`
	Kind     string                `json:"kind"`
	Exists   bool                  `json:"exists"`
	Digest   contract.FileRevision `json:"digest,omitempty"`
}

// Declaration records a source location and certainty for an observed configuration field.
type Declaration struct {
	Field     string `json:"field"`
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	Certainty string `json:"certainty"`
}

// ModuleView distinguishes a declared dependency from the directory/version Hugo actually resolved.
type ModuleView struct {
	DeclaredPath    string `json:"declared_path,omitempty"`
	DeclaredVersion string `json:"declared_version,omitempty"`
	ResolvedPath    string `json:"resolved_path"`
	ResolvedVersion string `json:"resolved_version"`
	Directory       string `json:"directory"`
	Owner           string `json:"owner"`
}

// MountView identifies mount ownership, virtual target and any observed full-config options.
type MountView struct {
	Owner  string `json:"owner"`
	Source string `json:"source"`
	Target string `json:"target"`
	Origin string `json:"origin"`
	// Options contains qualified project-mount fields from full config. Missing
	// means unobserved, distinct from an observed null or false. Imported mount
	// options remain source evidence, since the mount stream omits them.
	Options Object `json:"options,omitempty"`
}

// View is the planning-oriented public projection of effective languages, outputs, modules and mounts.
type View struct {
	DefaultLanguage  string              `json:"default_language"`
	EnabledLanguages []string            `json:"enabled_languages"`
	Outputs          map[string][]string `json:"outputs"`
	Modules          []ModuleView        `json:"modules"`
	Mounts           []MountView         `json:"mounts"`
}

// ProbeReport names a probe and exposes its process summary without raw output.
type ProbeReport struct {
	Name    string         `json:"name"`
	Process ProcessSummary `json:"process"`
}

// Report is the public inspection result. Check Coverage and Diagnostics before planning;
// an observation ID alone does not certify complete or fresh configuration.
type Report struct {
	SchemaVersion int                    `json:"schema_version"`
	ID            contract.InspectionID  `json:"inspection_id"`
	Observation   contract.GenerationID  `json:"observation_id"`
	ObservedAt    time.Time              `json:"observed_at"`
	Mode          string                 `json:"mode"`
	Site          string                 `json:"site"`
	Environment   string                 `json:"environment"`
	EnvironmentID contract.EnvironmentID `json:"environment_id"`
	Language      string                 `json:"language"`
	Tool          ToolIdentity           `json:"tool"`
	Sources       []SourceRecord         `json:"sources"`
	Provenance    []Declaration          `json:"provenance"`
	View          View                   `json:"view"`
	Coverage      Coverage               `json:"coverage"`
	Probes        []ProbeReport          `json:"probes"`
	Diagnostics   []contract.Diagnostic  `json:"diagnostics"`
}

// ProbeEvidence retains raw private probe output and arguments; it may contain echoed secrets.
type ProbeEvidence struct {
	Name       string         `json:"name"`
	Executable string         `json:"executable"`
	Args       []string       `json:"args"`
	Directory  string         `json:"directory"`
	Process    ProcessSummary `json:"process"`
	Stdout     []byte         `json:"stdout"`
	Stderr     []byte         `json:"stderr"`
	Error      string         `json:"error,omitempty"`
}

// PrivateEvidence can contain parameters/secrets. It is an explicit opt-in
// export for private storage and must never be used as the CLI's JSON result.
type PrivateEvidence struct {
	Context     project.Context   `json:"context"`
	Options     Options           `json:"options"`
	Sources     map[string][]byte `json:"sources"`
	Configs     map[string]Object `json:"configs"`
	MountGroups []MountGroup      `json:"mount_groups"`
	Probes      []ProbeEvidence   `json:"probes"`
	Errors      []string          `json:"errors"`
}

// Snapshot owns an inspection report, private evidence and the context needed for freshness checks.
// Use Report for public output and Evidence only for private storage.
type Snapshot struct {
	report      Report
	evidence    PrivateEvidence
	fingerprint contract.FileRevision
	input       binding
}

func clone[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var c T
	if err := json.Unmarshal(b, &c); err != nil {
		panic(err)
	}
	return c
}

// Report returns an independent copy of the public inspection projection.
func (s *Snapshot) Report() Report { return clone(s.report) }

// Evidence returns an independent copy of private sources, config and logs; it may contain secrets.
func (s *Snapshot) Evidence() PrivateEvidence { return clone(s.evidence) }

// MarshalJSON emits only the public report, excluding private probe/config evidence.
func (s *Snapshot) MarshalJSON() ([]byte, error) { return json.Marshal(s.report) }

// String formats the public report only.
func (s *Snapshot) String() string { b, _ := s.MarshalJSON(); return string(b) }

// GoString keeps Go-syntax formatting limited to the public report.
func (s *Snapshot) GoString() string { return s.String() }
func (s *Snapshot) diagnostic(code, message string) {
	s.report.Diagnostics = append(s.report.Diagnostics, contract.Diagnostic{Code: code, Phase: "inspection", Message: message})
}

// Retain preserves a private immutable observation, separate from its semantic
// inspection ID. The captured execution-environment map is not serialized;
// values echoed by Hugo can still appear in private config/log evidence.
// Reading a report never restores a freshly verified execution context.
func (s *Snapshot) Retain(store *workspace.Store) (workspace.ArtifactRef, error) {
	if s == nil || s.report.ID == "" || !strings.HasPrefix(string(s.report.Observation), "generation-") {
		return workspace.ArtifactRef{}, fmt.Errorf("uninitialized snapshot")
	}
	report, err := json.MarshalIndent(s.report, "", "  ")
	if err != nil {
		return workspace.ArtifactRef{}, err
	}
	private, err := json.MarshalIndent(s.evidence, "", "  ")
	if err != nil {
		return workspace.ArtifactRef{}, err
	}
	id := fmt.Sprintf("%s-%s", s.report.ID, string(s.report.Observation)[len("generation-"):])
	ref := workspace.ArtifactRef{Kind: "inspections", ID: id}
	err = store.Put(ref, map[string][]byte{"report.json": report, "private-evidence.json": private})
	return ref, err
}
