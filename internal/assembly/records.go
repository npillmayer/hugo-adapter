package assembly

import (
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"time"
)

// Launch binds one assembly generation to its verified plan, invocation and source context.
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

// InventoryFile records a captured assembly file using the adapter FileRevision scheme.
type InventoryFile struct {
	Path   string                `json:"path"`
	Size   int                   `json:"size"`
	Digest contract.FileRevision `json:"digest"`
}

// Result records validated assembly provenance, output mapping and resource/DOM checks.
// It makes no claim that the captured content can be typeset by a particular consumer.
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
