// Package pipeline retains typed downstream artifacts and their dependency graphs.
//
// Repository.Retain stores one Record payload and its exact file inventory without
// selecting it as current. Read revalidates the record and retained dependencies.
// Use the application layer to accept fonts or publish stage/PDF references.
//
// File inventories use ordinary content SHA-256; workspace ownership revisions use
// the separate adapter scheme. Inventory validity establishes byte consistency,
// not author acceptance, rendering compatibility or committed publication.
package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Design identifies the effective files and resolved revision inside a captured print design.
type Design struct {
	Name           string                 `json:"name"`
	Revision       contract.ContentDigest `json:"revision"`
	Requirements   string                 `json:"requirements"`
	Template       string                 `json:"template"`
	ContentStyles  []string               `json:"content_styles"`
	TemplateStyles []string               `json:"template_styles"`
}

// FontCandidate binds collected mapping/report bytes to a design, policy and collector executable.
type FontCandidate struct {
	Design       workspace.ArtifactRef  `json:"design"`
	Requirements contract.ContentDigest `json:"requirements"`
	Policy       string                 `json:"policy"`
	Tool         process.ToolIdentity   `json:"tool"`
	Mapping      string                 `json:"mapping"`
	Report       string                 `json:"report"`
}

// FontSet records explicit acceptance of a retained candidate for an effective requirements digest.
type FontSet struct {
	Candidate    workspace.ArtifactRef  `json:"candidate"`
	Requirements contract.ContentDigest `json:"requirements"`
	Policy       string                 `json:"policy"`
}

// Prepared binds a consumer descriptor to its retained assembly, design and accepted font set.
type Prepared struct {
	Assembly   workspace.ArtifactRef `json:"assembly"`
	Design     workspace.ArtifactRef `json:"design"`
	Fonts      workspace.ArtifactRef `json:"fonts"`
	Descriptor string                `json:"descriptor"`
}

// Attempt records one render invocation for a request and prepared project; diagnostics must be public-safe.
type Attempt struct {
	Request    contract.GenerationID  `json:"request"`
	Prepared   workspace.ArtifactRef  `json:"prepared"`
	Invocation process.Invocation     `json:"invocation"`
	Status     string                 `json:"status"`
	Process    process.ProcessSummary `json:"process"`
	// Raw stderr/stdout belong in private inventoried files, never diagnostics.
	Diagnostics []contract.Diagnostic `json:"diagnostics"`
}

// PDF binds retained output bytes to a successful attempt and structural checks.
// Retention alone does not make the PDF a committed preview selection.
type PDF struct {
	Attempt workspace.ArtifactRef `json:"attempt"`
	File    string                `json:"file"`
	// render supplies structural evidence; this storage layer checks record/byte consistency only.
	Checks []string `json:"checks"`
}

// Record contains exactly one stage payload and an ordinary SHA-256 file inventory.
// The enclosing workspace inventory uses separate domain-prefixed file revisions.
type Record struct {
	SchemaVersion int                      `json:"schema_version"`
	Profile       string                   `json:"profile"`
	Files         []contract.InventoryFile `json:"files"`
	Design        *Design                  `json:"design,omitempty"`
	Candidate     *FontCandidate           `json:"candidate,omitempty"`
	Fonts         *FontSet                 `json:"fonts,omitempty"`
	Prepared      *Prepared                `json:"prepared,omitempty"`
	Attempt       *Attempt                 `json:"attempt,omitempty"`
	PDF           *PDF                     `json:"pdf,omitempty"`
}

// Kind returns the artifact namespace when exactly one stage payload is set, or empty otherwise.
func (r Record) Kind() string {
	kinds := []string{}
	if r.Design != nil {
		kinds = append(kinds, "designs")
	}
	if r.Candidate != nil {
		kinds = append(kinds, "font-candidates")
	}
	if r.Fonts != nil {
		kinds = append(kinds, "font-sets")
	}
	if r.Prepared != nil {
		kinds = append(kinds, "prepared-projects")
	}
	if r.Attempt != nil {
		kinds = append(kinds, "render-attempts")
	}
	if r.PDF != nil {
		kinds = append(kinds, "pdfs")
	}
	if len(kinds) != 1 {
		return ""
	}
	return kinds[0]
}

// IsRef checks a reference namespace and identifier spelling without reading storage.
func IsRef(r workspace.ArtifactRef, kind string) bool { return r.Kind == kind && contract.Name(r.ID) }

// RequestID checks the request-token spelling; it does not establish that the request is current.
func RequestID(id contract.GenerationID) bool {
	return strings.HasPrefix(string(id), "generation-") && contract.Name(string(id))
}

func (r Record) validate(files map[string][]byte) error {
	if r.SchemaVersion != 1 || r.Profile != contract.PreProfileV1 || r.Kind() == "" || r.Files == nil {
		return fmt.Errorf("unsupported pipeline record")
	}
	if _, ok := files["stage.json"]; ok {
		return fmt.Errorf("reserved stage record path")
	}
	if err := contract.VerifyInventory(r.Files, files); err != nil {
		return err
	}
	require := func(names ...string) error {
		seen := map[string]bool{}
		for _, n := range names {
			if _, ok := files[n]; !ok || seen[n] {
				return fmt.Errorf("missing or overlapping stage file: %s", n)
			}
			seen[n] = true
		}
		return nil
	}
	switch r.Kind() {
	case "designs":
		d := r.Design
		if !contract.Name(d.Name) || !d.Revision.Valid() || d.ContentStyles == nil || d.TemplateStyles == nil {
			return fmt.Errorf("invalid captured design")
		}
		return require(append(append([]string{d.Requirements, d.Template}, d.ContentStyles...), d.TemplateStyles...)...)
	case "font-candidates":
		f := r.Candidate
		if !IsRef(f.Design, "designs") || !f.Requirements.Valid() || !contract.Name(f.Policy) || !f.Tool.SHA256.Valid() || !filepath.IsAbs(f.Tool.Path) {
			return fmt.Errorf("invalid font candidate")
		}
		return require(f.Mapping, f.Report)
	case "font-sets":
		f := r.Fonts
		if !IsRef(f.Candidate, "font-candidates") || !f.Requirements.Valid() || !contract.Name(f.Policy) {
			return fmt.Errorf("invalid accepted font set")
		}
	case "prepared-projects":
		p := r.Prepared
		if !IsRef(p.Assembly, "assemblies") || !IsRef(p.Design, "designs") || !IsRef(p.Fonts, "font-sets") {
			return fmt.Errorf("invalid prepared inputs")
		}
		if err := require(p.Descriptor); err != nil {
			return err
		}
		if path.Base(p.Descriptor) != "tyse-project.json" || len(files[p.Descriptor]) > 1<<20 {
			return fmt.Errorf("invalid consumer descriptor location/size")
		}
		var desc contract.PreparedProject
		if err := contract.DecodeStrict(files[p.Descriptor], &desc); err != nil {
			return err
		}
		members := map[string][]byte{}
		for _, f := range desc.Files {
			if b, ok := files[path.Join(path.Dir(p.Descriptor), f.Path)]; ok {
				members[f.Path] = b
			}
		}
		return desc.Validate(members)
	case "render-attempts":
		a := r.Attempt
		if !RequestID(a.Request) || !IsRef(a.Prepared, "prepared-projects") || a.Diagnostics == nil || a.Invocation.SchemaVersion != 1 || !a.Invocation.Identity.Valid() || !a.Invocation.Tool.SHA256.Valid() || !filepath.IsAbs(a.Invocation.Tool.Path) || !filepath.IsAbs(a.Invocation.Directory) || a.Invocation.Environment == "" {
			return fmt.Errorf("invalid render attempt")
		}
		switch a.Status {
		case "running":
			if a.Process.Status != "" {
				return fmt.Errorf("running attempt already has a process outcome")
			}
		case "succeeded":
			if a.Process.Status != "succeeded" || !a.Process.Started || !a.Process.CleanupComplete || a.Process.Truncated || a.Process.ExitCode == nil || *a.Process.ExitCode != 0 {
				return fmt.Errorf("incomplete successful render")
			}
		case "failed", "cancelled", "timed_out":
		default:
			return fmt.Errorf("unsupported attempt status")
		}
	case "pdfs":
		p := r.PDF
		if !IsRef(p.Attempt, "render-attempts") || len(p.Checks) == 0 {
			return fmt.Errorf("PDF requires validation evidence and attempt")
		}
		for _, c := range p.Checks {
			if !contract.Name(c) {
				return fmt.Errorf("invalid PDF check identity")
			}
		}
		if err := require(p.File); err != nil {
			return err
		}
		if !strings.HasPrefix(string(files[p.File]), "%PDF-") {
			return fmt.Errorf("missing PDF signature")
		}
	}
	return nil
}

// Repository retains and verifies stage dependency graphs in an owned workspace.
// It does not select current state, discover fonts or execute renderers.
type Repository struct{ Store *workspace.Store }

// Retain captures a complete record and its byte inventory. It changes no current
// reference and never deletes old inputs. An interrupted writer may leave only
// an unselected artifact. Caller-owned bytes must not change during this call.
func (repo Repository) Retain(ctx context.Context, r Record, files map[string][]byte) (workspace.ArtifactRef, error) {
	var ref workspace.ArtifactRef
	var err error
	r.Files, err = contract.Inventory(files)
	if err != nil {
		return ref, err
	}
	if err = r.validate(files); err != nil {
		return ref, err
	}
	err = repo.Store.WithLock(func(tx *workspace.Transaction) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := repo.dependencies(r, map[workspace.ArtifactRef]bool{}); err != nil {
			return err
		}
		id, err := contract.NewGenerationID()
		if err != nil {
			return err
		}
		ref = workspace.ArtifactRef{Kind: r.Kind(), ID: string(id)}
		all := map[string][]byte{}
		for n, b := range files {
			all[n] = b
		}
		all["stage.json"], err = json.Marshal(r)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return tx.Put(ref, all)
	})
	if err != nil {
		return workspace.ArtifactRef{}, err
	}
	return ref, nil
}

// Read verifies the record, inventory and retained dependency graph, returning independent payload bytes.
func (repo Repository) Read(ref workspace.ArtifactRef) (Record, map[string][]byte, error) {
	return repo.read(ref, map[workspace.ArtifactRef]bool{})
}
func (repo Repository) read(ref workspace.ArtifactRef, visited map[workspace.ArtifactRef]bool) (Record, map[string][]byte, error) {
	var r Record
	if visited[ref] || len(visited) > 64 {
		return r, nil, fmt.Errorf("cyclic or excessive stage dependency graph")
	}
	visited[ref] = true
	defer delete(visited, ref)
	files, err := repo.Store.Read(ref)
	if err != nil {
		return r, nil, err
	}
	if err = contract.DecodeStrict(files["stage.json"], &r); err != nil {
		return r, nil, err
	}
	delete(files, "stage.json")
	if r.Kind() != ref.Kind {
		return r, nil, fmt.Errorf("stage kind mismatch")
	}
	if err = r.validate(files); err != nil {
		return r, nil, err
	}
	if err = repo.dependencies(r, visited); err != nil {
		return r, nil, err
	}
	return r, files, nil
}
func (repo Repository) dependencies(r Record, visited map[workspace.ArtifactRef]bool) error {
	read := func(ref workspace.ArtifactRef) (Record, map[string][]byte, error) { return repo.read(ref, visited) }
	switch r.Kind() {
	case "font-candidates":
		d, f, err := read(r.Candidate.Design)
		if err != nil {
			return err
		}
		if contract.DigestBytes(f[d.Design.Requirements]) != r.Candidate.Requirements {
			return fmt.Errorf("candidate requirements differ from captured design")
		}
	case "font-sets":
		c, _, err := read(r.Fonts.Candidate)
		if err != nil {
			return err
		}
		if c.Candidate.Requirements != r.Fonts.Requirements || c.Candidate.Policy != r.Fonts.Policy {
			return fmt.Errorf("acceptance differs from captured candidate")
		}
	case "prepared-projects":
		a, err := repo.Store.Read(r.Prepared.Assembly)
		if err != nil {
			return err
		}
		var result struct {
			SchemaVersion int    `json:"schema_version"`
			Status        string `json:"status"`
		}
		if json.Unmarshal(a["result.json"], &result) != nil || result.SchemaVersion != 1 || result.Status != "validated" {
			return fmt.Errorf("prepared input is not a validated assembly")
		}
		d, f, err := read(r.Prepared.Design)
		if err != nil {
			return err
		}
		fonts, _, err := read(r.Prepared.Fonts)
		if err != nil {
			return err
		}
		if fonts.Fonts.Requirements != contract.DigestBytes(f[d.Design.Requirements]) {
			return fmt.Errorf("accepted fonts do not match design requirements")
		}
	case "render-attempts":
		_, _, err := read(r.Attempt.Prepared)
		return err
	case "pdfs":
		a, _, err := read(r.PDF.Attempt)
		if err != nil {
			return err
		}
		if a.Attempt.Status != "succeeded" {
			return fmt.Errorf("PDF refers to unsuccessful render")
		}
	}
	return nil
}
