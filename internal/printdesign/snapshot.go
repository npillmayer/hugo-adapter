package printdesign

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	"reflect"
)

// Source identifies one pinned definition in the base-to-derived capture order.
type Source struct {
	Name       string                 `json:"name"`
	Revision   contract.ContentDigest `json:"revision"`
	Definition string                 `json:"definition"`
}

// Evidence describes resolved geometry, active files, inheritance provenance and captured byte inventory.
type Evidence struct {
	SchemaVersion      int                      `json:"schema_version"`
	Name               string                   `json:"name"`
	Profile            string                   `json:"profile"`
	Sources            []Source                 `json:"sources"`
	Settings           map[string]float64       `json:"settings"`
	Template           string                   `json:"template"`
	TemplateCSS        string                   `json:"template_css"`
	ContentStyles      []string                 `json:"content_styles"`
	TemplateStyles     []string                 `json:"template_styles"`
	Requirements       string                   `json:"requirements"`
	RequirementsDigest contract.ContentDigest   `json:"requirements_digest"`
	Files              []contract.InventoryFile `json:"files"`
}

// Snapshot owns immutable captured bytes, independent of source paths/proofs.
// Revision hashes the resolved.json evidence file (which inventories all inputs).
type Snapshot struct {
	evidence Evidence
	files    map[string][]byte
	revision contract.ContentDigest
}

// Revision returns the byte digest of resolved.json, distinct from the source definition pin.
func (s *Snapshot) Revision() contract.ContentDigest { return s.revision }

// Evidence returns an independent decoded copy of resolved.json.
func (s *Snapshot) Evidence() Evidence {
	var e Evidence
	_ = json.Unmarshal(s.files["resolved.json"], &e)
	return e
}

// Files returns independent copies of every captured and generated design file.
func (s *Snapshot) Files() map[string][]byte {
	f := map[string][]byte{}
	for n, b := range s.files {
		f[n] = bytes.Clone(b)
	}
	return f
}

// FromFiles verifies an exported capture without consulting its original paths.
func FromFiles(files map[string][]byte) (*Snapshot, error) {
	copy := map[string][]byte{}
	for n, b := range files {
		copy[n] = bytes.Clone(b)
	}
	s, err := snapshot(copy)
	if err != nil {
		return nil, err
	}
	layers := []layer{}
	total, count := 0, 0
	for i, src := range s.evidence.Sources {
		prefix := fmt.Sprintf("sources/%02d", i)
		if src.Definition != prefix+"/definition.json" {
			return nil, fmt.Errorf("invalid captured definition path")
		}
		raw := copy[src.Definition]
		if len(raw) > 1<<20 {
			return nil, fmt.Errorf("captured definition exceeds limit")
		}
		var d Definition
		if err := contract.DecodeStrict(raw, &d); err != nil {
			return nil, err
		}
		if err := d.validate(); err != nil {
			return nil, err
		}
		if d.Name != src.Name || i == 0 && d.Base != nil || i > 0 && (d.Base == nil || d.Base.Name != layers[i-1].definition.Name || d.Base.Revision != layers[i-1].revision) {
			return nil, fmt.Errorf("captured inheritance differs from pins")
		}
		l := layer{definition: d, raw: raw, files: map[string][]byte{}, revision: src.Revision}
		total += len(raw)
		count++
		for n, digest := range d.Files {
			b, ok := copy[prefix+"/assets/"+n]
			if !ok || contract.DigestBytes(b) != digest {
				return nil, fmt.Errorf("captured asset differs from definition pin: %s", n)
			}
			l.files[n] = b
			total += len(b)
			count++
		}
		layers = append(layers, l)
	}
	if total > maxBytes || count > maxFiles {
		return nil, fmt.Errorf("captured design exceeds limits")
	}
	resolved, err := resolveLayers(context.Background(), s.evidence.Name, layers)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(resolved.files, copy) {
		return nil, fmt.Errorf("captured design differs from resolved pinned inputs")
	}

	return s, nil
}
func snapshot(files map[string][]byte) (*Snapshot, error) {
	var e Evidence
	if err := contract.DecodeStrict(files["resolved.json"], &e); err != nil {
		return nil, err
	}
	if e.SchemaVersion != 1 || e.Profile != contract.PreProfileV1 || !contract.Name(e.Name) || len(e.Sources) == 0 || len(e.Sources) > 16 || e.Sources[len(e.Sources)-1].Name != e.Name || e.ContentStyles == nil || e.TemplateStyles == nil {
		return nil, fmt.Errorf("invalid resolved design evidence")
	}
	inputs := map[string][]byte{}
	total := 0
	for n, b := range files {
		if n != "resolved.json" {
			inputs[n] = b
		}
		total += len(b)
	}
	if len(inputs) > maxFiles*2 || total > maxBytes*2 {
		return nil, fmt.Errorf("resolved design exceeds capture limits")
	}
	if err := contract.VerifyInventory(e.Files, inputs); err != nil {
		return nil, err
	}
	for _, src := range e.Sources {
		raw, exists := inputs[src.Definition]
		if !exists || !contract.Name(src.Name) || !src.Revision.Valid() || contract.DigestBytes(raw) != src.Revision {
			return nil, fmt.Errorf("invalid design provenance")
		}
	}
	for _, n := range append(append([]string{e.Template, e.Requirements, e.TemplateCSS}, e.ContentStyles...), e.TemplateStyles...) {
		if _, ok := inputs[n]; !ok {
			return nil, fmt.Errorf("missing resolved input %s", n)
		}
	}
	if contract.DigestBytes(inputs[e.Requirements]) != e.RequirementsDigest {
		return nil, fmt.Errorf("requirements evidence mismatch")
	}
	var merged []byte
	for _, n := range e.TemplateStyles {
		merged = append(merged, inputs[n]...)
		merged = append(merged, '\n')
	}
	if !bytes.Equal(merged, inputs[e.TemplateCSS]) {
		return nil, fmt.Errorf("materialized template CSS differs from ordered styles")
	}
	return &Snapshot{e, files, contract.DigestBytes(files["resolved.json"])}, nil
}

func (s *Snapshot) design() *pipeline.Design {
	e := s.evidence
	return &pipeline.Design{Name: e.Name, Revision: s.revision, Requirements: e.Requirements, Template: e.Template, ContentStyles: append([]string{}, e.ContentStyles...), TemplateStyles: []string{e.TemplateCSS}}
}

// Retain stores the captured design and inventory without selecting it for any publication or request.
func (s *Snapshot) Retain(ctx context.Context, repo pipeline.Repository) (workspace.ArtifactRef, error) {
	return repo.Retain(ctx, pipeline.Record{SchemaVersion: 1, Profile: s.evidence.Profile, Design: s.design()}, s.files)
}

// Open verifies a retained design capture without consulting or repairing source files.
func Open(repo pipeline.Repository, ref workspace.ArtifactRef) (*Snapshot, error) {
	r, files, err := repo.Read(ref)
	if err != nil {
		return nil, err
	}
	if r.Design == nil {
		return nil, fmt.Errorf("not a captured design")
	}
	s, err := snapshot(files)
	if err != nil {
		return nil, err
	}
	want, _ := json.Marshal(s.design())
	got, _ := json.Marshal(r.Design)
	if !bytes.Equal(want, got) {
		return nil, fmt.Errorf("design stage differs from resolved evidence")
	}
	return s, nil
}

// Binding contains absolute materialized paths for the scaffold, requirements and ordered publication styles.
type Binding struct {
	Template      string
	TemplateCSS   string
	Requirements  string
	ContentStyles []string
}

// TemplateArgs returns literal TySE --template and --template-css arguments; it runs no process.
func (b Binding) TemplateArgs() []string {
	return []string{"--template", b.Template, "--template-css", b.TemplateCSS}
}

// Materialize copies a capture into an existing empty disposable job directory.
// It returns concrete TySE arguments only after every file is written. Failures
// may leave unselected job output; it never replaces files or selects a stage.
func (s *Snapshot) Materialize(ctx context.Context, root *os.Root) (Binding, error) {
	var zero Binding
	if ctx == nil || root == nil || !filepath.IsAbs(root.Name()) {
		return zero, fmt.Errorf("context and absolute destination root required")
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return zero, err
	}
	if len(entries) != 0 {
		return zero, fmt.Errorf("design destination must be empty")
	}
	names := make([]string, 0, len(s.files))
	for n := range s.files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		if err := root.MkdirAll(path.Dir(n), 0700); err != nil {
			return zero, err
		}
		f, err := root.OpenFile(n, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return zero, err
		}
		_, err = f.Write(s.files[n])
		closeErr := f.Close()
		if err != nil {
			return zero, err
		}
		if closeErr != nil {
			return zero, closeErr
		}
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	join := func(n string) string { return filepath.Join(root.Name(), filepath.FromSlash(n)) }
	e := s.evidence
	b := Binding{Template: join(e.Template), TemplateCSS: join(e.TemplateCSS), Requirements: join(e.Requirements), ContentStyles: []string{}}
	for _, n := range e.ContentStyles {
		b.ContentStyles = append(b.ContentStyles, join(n))
	}
	return b, nil
}
