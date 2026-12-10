// Package plan creates, verifies and explicitly applies external Hugo overlays.
//
// Service.Create inspects saved settings and retains a candidate plus verification
// evidence. Read presents that review without a freshness claim. Apply rechecks
// an explicit verified ID and atomically selects it, leaving the site unchanged.
//
// WithCurrent supplies a freshly checked plan under workspace/settings locks.
// Its callback must use the supplied transaction and must not reacquire those locks.
// Callers using observations after the callback must repeat the documented freshness
// guard before positive selection.
package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/integration"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// ErrBlocked means the input context cannot produce or use a qualified verified overlay.
var ErrBlocked = errors.New("overlay plan blocked")

// ErrStale means a retained plan no longer matches required inputs or active-state preconditions.
var ErrStale = errors.New("overlay plan stale")

// State describes overlay verification status, not whether the plan is currently applied.
type State string

const (
	// Draft denotes a candidate whose verification has not completed.
	Draft State = "draft"
	// Blocked denotes a candidate rejected by capability, conflict or verification checks.
	Blocked State = "blocked"
	// Verified denotes a candidate whose recorded probes passed; Apply must still recheck freshness.
	Verified State = "verified"
	// Stale denotes a plan whose required input observations no longer match.
	Stale State = "stale"
)

// ActiveReference is the workspace selection name for the applied overlay plan.
const ActiveReference = "active-plan"
const overlayName = "hugo.tyse.json"

// File binds a physical project file to a virtual path and exact bytes for collision/freshness checks.
type File struct {
	Source  string                `json:"source"`
	Virtual string                `json:"virtual"`
	Digest  contract.FileRevision `json:"digest"`
}

// Basis records the settings, inspection, tool, package and source observations used to verify a plan.
type Basis struct {
	SettingsFile  string                  `json:"settings_file"`
	Desired       contract.ConfigRevision `json:"desired_revision"`
	Base          contract.InspectionID   `json:"base_inspection"`
	Context       project.Context         `json:"context"`
	Options       hugo.Options            `json:"options"`
	Tool          hugo.ToolIdentity       `json:"tool"`
	PackagePath   string                  `json:"package_path"`
	PackageDigest contract.FileRevision   `json:"package_digest"`
	Upstream      integration.Binding     `json:"upstream"`
	ProjectFiles  []File                  `json:"project_files"`
	OverlayDigest contract.FileRevision   `json:"overlay_digest"`
}

// Precondition binds an observed active reference and its compare-and-swap revision.
type Precondition struct {
	Reference workspace.Reference   `json:"reference"`
	Revision  contract.FileRevision `json:"revision"`
}

// Change presents an effective-config before/after pair and the condition used to verify it.
type Change struct {
	Target    string          `json:"target"`
	Before    json.RawMessage `json:"before"`
	After     json.RawMessage `json:"after"`
	Reason    string          `json:"reason"`
	Condition string          `json:"verification_condition"`
}

// Launch describes a reviewed Hugo invocation before assembly assigns an exclusive destination.
type Launch struct {
	Executable        string                 `json:"executable"`
	Directory         string                 `json:"directory"`
	Args              []string               `json:"args"` // destination is assigned only after allocating an assembly generation
	Environment       contract.EnvironmentID `json:"environment_id"`
	DestinationPolicy string                 `json:"destination_policy"`
}

// AssemblyContract binds physical output locations, website base URL and validation profiles.
type AssemblyContract struct {
	Locator       integration.Locator           `json:"locator"`
	BaseURL       string                        `json:"base_url"`
	Validation    contract.ValidationProfile    `json:"validation_profile"`
	Normalization contract.NormalizationProfile `json:"normalization_profile"`
}

// Plan is a retained candidate and verification record. Use Service.Apply to
// select it; reading a Verified state does not establish current input freshness.
type Plan struct {
	SchemaVersion       int                   `json:"schema_version"`
	ID                  contract.PlanID       `json:"plan_id"`
	State               State                 `json:"state"`
	Basis               Basis                 `json:"basis"`
	Parent              Precondition          `json:"active_precondition"`
	Request             contract.Request      `json:"request"`
	Candidate           workspace.ArtifactRef `json:"candidate"`
	Overlay             string                `json:"overlay_path"`
	Changes             []Change              `json:"changes"`
	Launch              Launch                `json:"launch"`
	Assembly            AssemblyContract      `json:"assembly_contract"`
	CandidateInspection contract.InspectionID `json:"candidate_inspection"`
	Checks              []string              `json:"checks"`
	Pending             []string              `json:"pending"`
	Diagnostics         []contract.Diagnostic `json:"diagnostics"`
}

// Review combines retained plan data with application state and an explicit freshness qualification.
type Review struct {
	Plan      Plan   `json:"plan"`
	Applied   bool   `json:"applied"`
	Freshness string `json:"freshness"`
}

// Service creates, reviews and applies overlays using its Inspector. It never rewrites site source files.
type Service struct{ Inspector hugo.Inspector }

func raw(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
func canonicalJSON(v any) []byte {
	d := json.NewDecoder(bytes.NewReader(raw(v)))
	d.UseNumber()
	var value any
	if err := d.Decode(&value); err != nil {
		panic(err)
	}
	return raw(value)
}
func same(a, b any) bool { return string(canonicalJSON(a)) == string(canonicalJSON(b)) }
func object(b json.RawMessage) (hugo.Object, error) {
	var o hugo.Object
	err := json.Unmarshal(b, &o)
	if err != nil || o == nil {
		return nil, fmt.Errorf("expected object")
	}
	return o, nil
}
func str(o hugo.Object, k string) string { var s string; _ = json.Unmarshal(o[k], &s); return s }
func identity(p Plan) (contract.PlanID, error) {
	return contract.NewPlanID(struct {
		Basis    Basis
		Parent   Precondition
		Request  contract.Request
		Changes  []Change
		Assembly AssemblyContract
	}{p.Basis, p.Parent, p.Request, p.Changes, p.Assembly})
}
func candidateRef(id contract.PlanID) workspace.ArtifactRef {
	return workspace.ArtifactRef{Kind: "plans", ID: string(id) + "-candidate"}
}
func resultRef(id contract.PlanID) workspace.ArtifactRef {
	return workspace.ArtifactRef{Kind: "plans", ID: string(id)}
}
func blockedRef(id contract.PlanID) workspace.ArtifactRef {
	return workspace.ArtifactRef{Kind: "plans", ID: string(id) + "-blocked"}
}

var planID = regexp.MustCompile(`^plan-[0-9a-f]{64}$`)

func diagnose(p *Plan, state State, code, message string) error {
	p.State = state
	p.Diagnostics = append(p.Diagnostics, contract.Diagnostic{Code: code, Phase: "planning", Message: message})
	if state == Stale {
		return ErrStale
	}
	return ErrBlocked
}
