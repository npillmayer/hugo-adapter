// Package contract defines request, manifest and prepared-project wire values.
//
// DecodeStrict is for closed adapter contracts; it rejects unknown, duplicate,
// mis-cased and missing required keys. Hugo's extensible configuration uses its
// own decoder. Shape validation does not replace selection, resource or renderer
// profile checks performed by the consuming services.
//
// DigestBytes and DigestReader compute ordinary SHA-256 for shared file-content
// inventories. FileHash and structured identities use adapter-specific domains;
// removing a textual prefix cannot convert one scheme to another.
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

// FileRevision is a domain-separated identity for adapter-owned bytes.
// An empty revision is the precondition that a settings file or reference is absent.
// Use ContentDigest, not FileRevision, in portable TySE inventories.
type FileRevision string

// ConfigRevision binds a normalized assembly request to its resolved Hugo context.
type ConfigRevision string

// InspectionID identifies semantic inspection inputs, independently of observation time.
type InspectionID string

// PlanID identifies a retained overlay plan and its verification basis.
type PlanID string

// GenerationID identifies one allocated request, job or artifact; it is not a content hash.
type GenerationID string

// EnvironmentID binds captured environment entries without disclosing their values.
type EnvironmentID string

// ValidationProfile names the static assembly checks required by a package.
type ValidationProfile string

// NormalizationProfile names the member-ID and link transformation contract.
type NormalizationProfile string

// StaticBasicV1 selects the bounded static HTML/resource validation profile.
const StaticBasicV1 ValidationProfile = "static-basic-v1"

// MemberDOMV1 selects member-scoped anchors and source-relative link normalization.
const MemberDOMV1 NormalizationProfile = "member-dom-v1"

// FileHash computes the adapter file revision using a domain prefix and NUL.
// Use DigestBytes for portable consumer inventories.
func FileHash(data []byte) FileRevision { return FileRevision(hash("file", data)) }

// EnvironmentHash hashes an encoded environment with its own identity domain.
// Callers must supply a deterministic encoding of complete captured entries.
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

// NewInspectionID hashes JSON-encodable semantic inputs. Callers must exclude
// observation timestamps and allocated IDs so repeated observations remain comparable.
func NewInspectionID(inputs any) (InspectionID, error) {
	s, err := identity("inspection", inputs)
	return InspectionID(s), err
}

// NewPlanID hashes JSON-encodable semantic inputs; map keys are sorted and list order matters.
func NewPlanID(inputs any) (PlanID, error) {
	s, err := identity("plan", inputs)
	return PlanID(s), err
}

// NewGenerationID allocates a cryptographically random identifier, not a byte digest.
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
