package assembly

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Retained contains a revalidated assembly and independent captured publication bytes.
type Retained struct {
	Result      Result
	Expectation Expectation
	Publication map[string][]byte
}

// Open verifies the workspace artifact and repeats retained assembly checks without reading the live site.
func Open(store *workspace.Store, ref workspace.ArtifactRef) (*Retained, error) {
	files, err := store.Read(ref)
	if err != nil {
		return nil, err
	}
	return VerifyRetained(ref, files)
}

// VerifyRetained repeats member/selection/DOM and complete resource checks on
// already normalized bytes. It never renormalizes or consults the live site.
func VerifyRetained(ref workspace.ArtifactRef, files map[string][]byte) (*Retained, error) {
	var r Result
	if ref.Kind != "assemblies" || !contract.Name(ref.ID) {
		return nil, fmt.Errorf("expected retained assembly")
	}
	if err := contract.DecodeStrict(files["result.json"], &r); err != nil {
		return nil, fmt.Errorf("assembly result: %w", err)
	}
	p := r.Process
	if r.SchemaVersion != 1 || r.Status != "validated" || string(r.Launch.Generation) != ref.ID || p.Status != "succeeded" || !p.Started || p.ExitCode == nil || *p.ExitCode != 0 || p.Truncated || !p.CleanupComplete || r.Validation != contract.StaticBasicV1 || r.Normalization != contract.MemberDOMV1 {
		return nil, fmt.Errorf("assembly lacks successful validation evidence")
	}
	var launch Launch
	if err := contract.DecodeStrict(files["launch.json"], &launch); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(launch, r.Launch) {
		return nil, fmt.Errorf("assembly launch differs from result")
	}
	var inventory struct {
		Files      []InventoryFile  `json:"files"`
		Resources  []resources.File `json:"resources"`
		LocalFonts bool             `json:"local_fonts_pending"`
	}
	if err := contract.DecodeStrict(files["inventory.json"], &inventory); err != nil {
		return nil, err
	}
	pub := map[string][]byte{}
	for n, b := range files {
		if strings.HasPrefix(n, "publication/") {
			pub[strings.TrimPrefix(n, "publication/")] = bytes.Clone(b)
		}
	}
	if len(pub) != len(inventory.Files) || len(files) != len(pub)+3 {
		return nil, fmt.Errorf("assembly inventory/closure mismatch")
	}
	seen := map[string]bool{}
	for _, f := range inventory.Files {
		b, ok := pub[f.Path]
		if !ok || seen[f.Path] || !contract.ProjectPath(f.Path) || len(b) != f.Size || contract.FileHash(b) != f.Digest {
			return nil, fmt.Errorf("assembly file mismatch: %s", f.Path)
		}
		seen[f.Path] = true
	}
	if contract.FileHash(pub[r.HTML]) != r.HTMLDigest {
		return nil, fmt.Errorf("assembly HTML digest mismatch")
	}
	e := Expectation{Request: r.Launch.Request, BaseURL: r.Mapping.BaseURL, HTML: r.HTML, Manifest: r.ManifestPath, Styles: []string{}, StyleDigests: map[string]contract.FileRevision{}, Validation: r.Validation, Normalization: r.Normalization}
	for _, url := range r.Manifest.Styles {
		loc, err := r.Mapping.Resolve("", url)
		if err != nil {
			return nil, err
		}
		e.Styles = append(e.Styles, loc.Path)
		e.StyleDigests[loc.Path] = contract.FileHash(pub[loc.Path])
	}
	m, err := validateManifest(pub[e.Manifest], e)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(m, r.Manifest) {
		return nil, fmt.Errorf("assembly manifest differs from result")
	}
	refs, links, err := validateHTML(pub[e.HTML], m, e)
	if err != nil {
		return nil, err
	}
	capture, err := resources.Collect(r.Mapping, resources.MemoryReader(pub), refs)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(capture.Inventory, inventory.Resources) || capture.LocalFonts != inventory.LocalFonts || !reflect.DeepEqual(links, r.Hyperlinks) || len(capture.Files)+2 != len(pub) {
		return nil, fmt.Errorf("assembly resource evidence/closure mismatch")
	}
	for n, b := range capture.Files {
		if !bytes.Equal(b, pub[n]) {
			return nil, fmt.Errorf("assembly resource differs")
		}
	}
	return &Retained{r, e, pub}, nil
}

// ValidatePreparedDOM rechecks the original selection, members, numbering, TOC,
// anchors and references after link removal. The original manifest stays opaque
// and byte-identical in the project; explicit print styles live in its descriptor.
func ValidatePreparedDOM(data []byte, source *Retained) error {
	m := source.Result.Manifest
	m.Styles = []string{}
	refs, _, err := validateHTML(data, m, source.Expectation)
	if err != nil {
		return err
	}
	if len(refs) != 0 {
		return fmt.Errorf("prepared content still has resource lookups")
	}
	return nil
}
