package contract

import (
	"fmt"
	"strings"
)

// PreProfileV1 identifies the bounded prepared-project profile, not arbitrary HTML/CSS or
// fonts: normal/pre, explicit CSS, captured static TrueType faces, project v1.
const PreProfileV1 = "tyse-pre-v1"

// PreparedProject is the existing consumer's exact version-1 wire shape.
// Producer provenance belongs in separately inventoried files.
type PreparedProject struct {
	SchemaVersion int             `json:"schema_version"`
	Generation    string          `json:"generation"`
	HTML          string          `json:"html"`
	Styles        []string        `json:"styles"`
	Manifest      string          `json:"manifest"`
	Fonts         string          `json:"fonts"`
	Files         []InventoryFile `json:"files"`
}

// Validate checks descriptor shape and captured bytes. Resource closure, member
// agreement, CSS admission and consumer font compatibility belong to preparation.
func (p PreparedProject) Validate(files map[string][]byte) error {
	if p.SchemaVersion != 1 || strings.TrimSpace(p.Generation) == "" || p.Styles == nil || len(p.Files) == 0 || len(p.Files) > 4096 {
		return fmt.Errorf("invalid prepared-project v1 descriptor")
	}
	if err := VerifyInventory(p.Files, files); err != nil {
		return err
	}
	var total int64
	for _, f := range p.Files {
		if f.Path == "tyse-project.json" || f.Size > 64<<20 {
			return fmt.Errorf("reserved or oversized project file")
		}
		total += f.Size
	}
	if total > 512<<20 {
		return fmt.Errorf("prepared project exceeds consumer limit")
	}
	seen := map[string]bool{}
	for _, name := range append([]string{p.HTML, p.Manifest, p.Fonts}, p.Styles...) {
		if _, ok := files[name]; !ok || seen[name] {
			return fmt.Errorf("missing or overlapping designated project file")
		}
		seen[name] = true
	}
	return nil
}
