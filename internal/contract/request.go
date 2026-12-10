package contract

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// SchemaVersion is the supported adapter request and manifest wire version.
const SchemaVersion = 1

// Selection chooses all eligible members or a nonempty set of unique logical paths.
// Include paths filter membership; Hugo supplies their rendering order.
type Selection struct {
	Mode  string   `json:"mode"`
	Paths []string `json:"paths,omitempty"`
}

// Request is normalized assembly intent with an optional context-bound revision.
// Use ValidateIntent before binding context and Validate before sending it to Hugo.
type Request struct {
	SchemaVersion      int            `json:"schema_version"`
	ConfigRevision     ConfigRevision `json:"config_revision,omitempty"`
	PublicationID      string         `json:"publication_id"`
	ProofID            string         `json:"proof_id"`
	Root               string         `json:"root"`
	Language           string         `json:"language"`
	Order              string         `json:"order"`
	IncludeRootContent bool           `json:"include_root_content"`
	Selection          Selection      `json:"selection"`
	PageTemplate       string         `json:"page_template"`
	ChapterNumbers     string         `json:"chapter_numbers"`
	TOC                bool           `json:"toc"`
	OmittedReferences  string         `json:"omitted_references"`
}

// Diagnostic carries caller-visible advice. Callers must exclude secrets and raw tool output.
type Diagnostic struct {
	Code       string `json:"code"`
	Phase      string `json:"phase"`
	Message    string `json:"message"`
	Field      string `json:"field,omitempty"`
	Path       string `json:"path,omitempty"`
	NextAction string `json:"next_action,omitempty"`
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var languagePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]*$`)

// Name reports whether s is a supported bounded identifier for named settings or artifacts.
func Name(s string) bool { return namePattern.MatchString(s) && s != "." && s != ".." }

// Language checks the adapter language-name syntax, not membership in a language registry.
func Language(s string) bool { return languagePattern.MatchString(s) }

// Text reports whether s is valid UTF-8 without Unicode control characters.
func Text(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(s, unicode.IsControl)
}

// LogicalPath checks an absolute canonical Hugo page path, not a filesystem path or URL.
func LogicalPath(s string) error {
	if !Text(s) || !strings.HasPrefix(s, "/") || path.Clean(s) != s || strings.ContainsAny(s, `\?#`) {
		return fmt.Errorf("expected a canonical Hugo logical path")
	}
	return nil
}

// Validate checks the selection mode and unique canonical paths; it does not check page existence.
func (s Selection) Validate() error {
	switch s.Mode {
	case "all":
		if s.Paths != nil {
			return fmt.Errorf("all selection must omit paths")
		}
	case "include":
		if len(s.Paths) == 0 {
			return fmt.Errorf("include requires at least one path")
		}
		seen := map[string]bool{}
		for _, p := range s.Paths {
			if err := LogicalPath(p); err != nil {
				return err
			}
			if seen[p] {
				return fmt.Errorf("duplicate selection path: %s", p)
			}
			seen[p] = true
		}
	default:
		return fmt.Errorf("unsupported selection mode")
	}
	return nil
}

// ValidateIntent checks supported request policies and selection syntax without requiring a revision.
func (r Request) ValidateIntent() error {
	if r.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported request schema_version")
	}
	if !Name(r.PublicationID) || !Name(r.ProofID) {
		return fmt.Errorf("invalid publication/proof name")
	}
	if err := LogicalPath(r.Root); err != nil {
		return fmt.Errorf("root: %w", err)
	}
	if !Language(r.Language) {
		return fmt.Errorf("invalid language")
	}
	if r.Order != "navigation" || r.ChapterNumbers != "authored" || r.OmittedReferences != "website" {
		return fmt.Errorf("unsupported ordering, numbering, or omitted-reference policy")
	}
	if !Text(r.PageTemplate) {
		return fmt.Errorf("invalid page-template identifier")
	}
	return r.Selection.Validate()
}

// Validate checks intent and requires a well-formed bound configuration revision.
func (r Request) Validate() error {
	if err := r.ValidateIntent(); err != nil {
		return err
	}
	if !revisionPattern.MatchString(string(r.ConfigRevision)) {
		return fmt.Errorf("invalid config_revision")
	}
	return nil
}
