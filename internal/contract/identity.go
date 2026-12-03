// Package contract defines versioned values shared by the adapter stages.
// It neither launches Hugo nor resolves its configuration.
package contract

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
)

type FileRevision string
type ConfigRevision string
type InspectionID string
type PlanID string
type GenerationID string
type EnvironmentID string
type ValidationProfile string
type NormalizationProfile string

const StaticBasicV1 ValidationProfile = "static-basic-v1"
const MemberDOMV1 NormalizationProfile = "member-dom-v1"

// Empty FileRevision means that the file must not yet exist.
func FileHash(data []byte) FileRevision         { return FileRevision(hash("file", data)) }
func EnvironmentHash(data []byte) EnvironmentID { return EnvironmentID(hash("env", data)) }

// FileHashReader computes the same identity without retaining a large binary.
func FileHashReader(r io.Reader) (FileRevision, error) {
	h := sha256.New()
	h.Write([]byte("tyse-hugo/file/v1\x00"))
	if _, err := io.Copy(h, r); err != nil {
		return "", err
	}
	return FileRevision("file-" + hex.EncodeToString(h.Sum(nil))), nil
}

func hash(domain string, data []byte) string {
	h := sha256.New()
	h.Write([]byte("tyse-hugo/" + domain + "/v1\x00"))
	h.Write(data)
	return domain + "-" + hex.EncodeToString(h.Sum(nil))
}

func identity(domain string, value any) (string, error) {
	b, err := json.Marshal(value) // Map keys are sorted; sequence order is retained.
	if err != nil {
		return "", err
	}
	return hash(domain, b), nil
}

// Callers provide semantic inputs, excluding observation timestamps and IDs.
func NewInspectionID(inputs any) (InspectionID, error) {
	s, err := identity("inspection", inputs)
	return InspectionID(s), err
}
func NewPlanID(inputs any) (PlanID, error) {
	s, err := identity("plan", inputs)
	return PlanID(s), err
}
func NewGenerationID() (GenerationID, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return GenerationID("generation-" + hex.EncodeToString(b)), nil
}

var revisionPattern = regexp.MustCompile(`^config-[0-9a-f]{64}$`)

// WithRevision excludes the revision itself. context must describe the resolved
// relevant configuration, not the complete settings registry or an observation.
func (r Request) WithRevision(context any) (Request, error) {
	r.ConfigRevision = ""
	if err := r.ValidateIntent(); err != nil {
		return Request{}, err
	}
	s, err := identity("config", struct {
		Request Request `json:"request"`
		Context any     `json:"context"`
	}{r, context})
	if err != nil {
		return Request{}, err
	}
	r.ConfigRevision = ConfigRevision(s)
	return r, nil
}

// Anchor encodes bytes injectively rather than conflating '-' and '/'. Heading
// IDs may subsequently be prefixed with this member anchor followed by "--".
func Anchor(language, logicalPath string) (string, error) {
	if !Language(language) {
		return "", fmt.Errorf("invalid language")
	}
	if err := LogicalPath(logicalPath); err != nil {
		return "", err
	}
	return "tyse-" + hex.EncodeToString([]byte(language)) + "-" + hex.EncodeToString([]byte(logicalPath)), nil
}
