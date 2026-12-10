package preparation

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/assembly"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Inputs selects retained assembly, design and explicitly accepted fonts; live source paths are not inputs.
type Inputs struct {
	Assembly workspace.ArtifactRef `json:"assembly"`
	Design   workspace.ArtifactRef `json:"design"`
	Fonts    workspace.ArtifactRef `json:"fonts"`
}

// Evidence binds the generated project to its producer profile, transform and captured input references.
type Evidence struct {
	SchemaVersion int                   `json:"schema_version"`
	Profile       string                `json:"profile"`
	Transform     string                `json:"transform"`
	Generation    contract.GenerationID `json:"generation"`
	Inputs        Inputs                `json:"inputs"`
}

// Snapshot owns a verified portable project and its captured design. Accessors return independent data.
type Snapshot struct {
	evidence   Evidence
	descriptor contract.PreparedProject
	files      map[string][]byte // project-relative bytes, including descriptor
	design     *printdesign.Snapshot
}

// Evidence returns the preparation generation, profile and captured input references.
func (s *Snapshot) Evidence() Evidence { return s.evidence }

// Descriptor returns an independent copy of the exact consumer wire descriptor.
func (s *Snapshot) Descriptor() contract.PreparedProject {
	d := s.descriptor
	d.Styles = append([]string{}, d.Styles...)
	d.Files = append([]contract.InventoryFile{}, d.Files...)
	return d
}

// Files returns independent project-relative bytes, including tyse-project.json.
func (s *Snapshot) Files() map[string][]byte { return clone(s.files) }
func clone(m map[string][]byte) map[string][]byte {
	c := map[string][]byte{}
	for n, b := range m {
		c[n] = bytes.Clone(b)
	}
	return c
}
func prefix(dst map[string][]byte, root string, src map[string][]byte) {
	for n, b := range src {
		dst[root+n] = bytes.Clone(b)
	}
}
func subtree(files map[string][]byte, prefix string) map[string][]byte {
	out := map[string][]byte{}
	for n, b := range files {
		if strings.HasPrefix(n, prefix) {
			out[strings.TrimPrefix(n, prefix)] = b
		}
	}
	return out
}
func marshal(v any) ([]byte, error) { return json.Marshal(v) }

// Build derives a new representation using only retained inputs. It changes no
// current reference and never launches Hugo, fontfind or TySE.
func Build(ctx context.Context, repo pipeline.Repository, in Inputs) (*Snapshot, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sourceFiles, err := repo.Store.Read(in.Assembly)
	if err != nil {
		return nil, err
	}
	source, err := assembly.VerifyRetained(in.Assembly, sourceFiles)
	if err != nil {
		return nil, err
	}
	d, err := printdesign.Open(repo, in.Design)
	if err != nil {
		return nil, err
	}
	fs := fontset.Service{Store: repo.Store}
	a, err := fs.OpenAccepted(in.Fonts)
	if err != nil {
		return nil, err
	}
	target := fontset.Target{Publication: source.Result.Manifest.Request.PublicationID, Design: d.Evidence().Name}
	if a.Target() != target || a.Requirements() != d.Evidence().RequirementsDigest {
		return nil, fmt.Errorf("accepted fonts do not match publication/design requirements")
	}
	accepted, acceptedFiles, err := repo.Read(in.Fonts)
	if err != nil {
		return nil, err
	}
	_, candidateFiles, err := repo.Read(accepted.Fonts.Candidate)
	if err != nil {
		return nil, err
	}
	files := a.Files()
	prefix(files, "design/", d.Files())
	prefix(files, "evidence/assembly/", sourceFiles)
	files["evidence/font-acceptance.json"] = acceptedFiles["accepted.json"]
	for n, b := range candidateFiles {
		if !strings.HasPrefix(n, "project/") {
			files["evidence/font-candidate/"+n] = b
		}
	}
	id, err := contract.NewGenerationID()
	if err != nil {
		return nil, err
	}
	e := Evidence{1, contract.PreProfileV1, Transform, id, in}
	files["evidence/preparation.json"], err = marshal(e)
	if err != nil {
		return nil, err
	}
	h, _, err := transform(source)
	if err != nil {
		return nil, err
	}
	files["document.html"] = h
	files["manifest.json"] = bytes.Clone(source.Publication[source.Expectation.Manifest])
	styles := []string{}
	for _, n := range d.Evidence().ContentStyles {
		styles = append(styles, "design/"+n)
	}
	inv, err := contract.Inventory(files)
	if err != nil {
		return nil, err
	}
	desc := contract.PreparedProject{SchemaVersion: 1, Generation: string(id), HTML: "document.html", Manifest: "manifest.json", Fonts: "fonts.yaml", Styles: styles, Files: inv}
	if err := desc.Validate(files); err != nil {
		return nil, err
	}
	files["tyse-project.json"], err = marshal(desc)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s, err := Verify(files)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s, nil
}

// Verify validates a portable producer bundle. Inventories prove consistency,
// not authenticity or author approval. Workspace production additionally opens
// the original accepted set and all retained dependencies before constructing it.
func Verify(all map[string][]byte) (*Snapshot, error) {
	files := clone(all)
	var desc contract.PreparedProject
	if len(files["tyse-project.json"]) > 1<<20 {
		return nil, fmt.Errorf("descriptor exceeds limit")
	}
	if err := contract.DecodeStrict(files["tyse-project.json"], &desc); err != nil {
		return nil, err
	}
	payload := clone(files)
	delete(payload, "tyse-project.json")
	if err := desc.Validate(payload); err != nil {
		return nil, err
	}
	var e Evidence
	if err := contract.DecodeStrict(files["evidence/preparation.json"], &e); err != nil {
		return nil, err
	}
	if e.SchemaVersion != 1 || e.Profile != contract.PreProfileV1 || e.Transform != Transform || !pipeline.RequestID(e.Generation) || string(e.Generation) != desc.Generation || !pipeline.IsRef(e.Inputs.Assembly, "assemblies") || !pipeline.IsRef(e.Inputs.Design, "designs") || !pipeline.IsRef(e.Inputs.Fonts, "font-sets") {
		return nil, fmt.Errorf("unsupported preparation evidence")
	}
	sourceFiles := subtree(files, "evidence/assembly/")
	source, err := assembly.VerifyRetained(e.Inputs.Assembly, sourceFiles)
	if err != nil {
		return nil, err
	}
	designFiles := subtree(files, "design/")
	d, err := printdesign.FromFiles(designFiles)
	if err != nil {
		return nil, err
	}
	h, pre, err := transform(source)
	if err != nil {
		return nil, err
	}
	if err := validateDesign(d, pre, source.Result.Manifest.Request.TOC); err != nil {
		return nil, err
	}
	if desc.HTML != "document.html" || desc.Manifest != "manifest.json" || desc.Fonts != "fonts.yaml" || !bytes.Equal(h, files[desc.HTML]) || !bytes.Equal(source.Publication[source.Expectation.Manifest], files[desc.Manifest]) {
		return nil, fmt.Errorf("derived HTML/manifest differs from qualified transform")
	}
	styles := []string{}
	for _, n := range d.Evidence().ContentStyles {
		styles = append(styles, "design/"+n)
	}
	if !reflect.DeepEqual(styles, desc.Styles) {
		return nil, fmt.Errorf("print stylesheet order/binding mismatch")
	}
	var candidate fontset.Candidate
	candidateFiles := subtree(files, "evidence/font-candidate/")
	if err := contract.DecodeStrict(candidateFiles["plan.json"], &candidate); err != nil {
		return nil, err
	}
	target := fontset.Target{Publication: source.Result.Manifest.Request.PublicationID, Design: d.Evidence().Name}
	p := candidate.Process
	invocation := candidate.Invocation
	if invocation.SchemaVersion != 1 || !invocation.Identity.Valid() || !invocation.Tool.SHA256.Valid() || !filepath.IsAbs(invocation.Tool.Path) || !filepath.IsAbs(invocation.Directory) || invocation.Environment == "" || !filepath.IsAbs(candidate.OutputDirectory) {
		return nil, fmt.Errorf("invalid collection invocation evidence")
	}
	if candidate.SchemaVersion != 1 || candidate.Target != target || candidate.Requirements != d.Evidence().RequirementsDigest || !pipeline.IsRef(candidate.Design, "designs") || p.Status != "succeeded" || !p.Started || p.ExitCode == nil || *p.ExitCode != 0 || p.Truncated || !p.CleanupComplete {
		return nil, fmt.Errorf("ineligible font collection evidence")
	}
	var acceptance struct {
		SchemaVersion int               `json:"schema_version"`
		Target        fontset.Target    `json:"target"`
		Review        contract.RecipeID `json:"review"`
	}
	if err := contract.DecodeStrict(files["evidence/font-acceptance.json"], &acceptance); err != nil {
		return nil, err
	}
	if acceptance.SchemaVersion != 1 || acceptance.Target != target || acceptance.Review != candidate.Review.Identity {
		return nil, fmt.Errorf("font acceptance differs from collection")
	}
	fonts := map[string][]byte{}
	for _, f := range candidate.Review.Files {
		if b, ok := files[f.Path]; ok {
			fonts[f.Path] = b
		}
	}
	review, err := fontset.ValidateCollection(d, candidate.Policy, candidate.OutputDirectory, candidateFiles["collection.json"], fonts)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(review, candidate.Review) {
		return nil, fmt.Errorf("font review differs from project mapping/bytes")
	}
	catSeen := map[string]bool{}
	for _, c := range candidate.Catalogs {
		b, ok := candidateFiles[c.File]
		if !ok || !strings.HasPrefix(c.File, "catalogs/") || catSeen[c.File] || (c.Provider != "fontconfig" && c.Provider != "macos") || contract.DigestBytes(b) != c.SHA256 {
			return nil, fmt.Errorf("captured catalog evidence mismatch")
		}
		catSeen[c.File] = true
	}
	if len(candidateFiles) != len(catSeen)+2 {
		return nil, fmt.Errorf("unexpected font evidence files")
	}
	expected := clone(fonts)
	prefix(expected, "design/", designFiles)
	prefix(expected, "evidence/assembly/", sourceFiles)
	prefix(expected, "evidence/font-candidate/", candidateFiles)
	for _, n := range []string{"document.html", "manifest.json", "evidence/preparation.json", "evidence/font-acceptance.json"} {
		expected[n] = files[n]
	}
	if len(expected) != len(payload) {
		return nil, fmt.Errorf("unexpected or colliding project files")
	}
	return &Snapshot{e, desc, files, d}, nil
}

// Retain stores the complete project with its dependency graph without selecting a current stage.
func (s *Snapshot) Retain(ctx context.Context, repo pipeline.Repository) (workspace.ArtifactRef, error) {
	files := map[string][]byte{}
	prefix(files, "project/", s.files)
	in := s.evidence.Inputs
	return repo.Retain(ctx, pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, Prepared: &pipeline.Prepared{Assembly: in.Assembly, Design: in.Design, Fonts: in.Fonts, Descriptor: "project/tyse-project.json"}}, files)
}

// Open verifies a retained prepared stage, its dependency graph and the exact reconstruction from captured originals.
func Open(repo pipeline.Repository, ref workspace.ArtifactRef) (*Snapshot, error) {
	r, files, err := repo.Read(ref)
	if err != nil {
		return nil, err
	}
	if r.Prepared == nil || r.Prepared.Descriptor != "project/tyse-project.json" {
		return nil, fmt.Errorf("expected P11 prepared project")
	}
	pub := subtree(files, "project/")
	if len(pub) != len(files) {
		return nil, fmt.Errorf("unexpected prepared stage file")
	}
	s, err := Verify(pub)
	if err != nil {
		return nil, err
	}
	if s.evidence.Inputs != (Inputs{r.Prepared.Assembly, r.Prepared.Design, r.Prepared.Fonts}) {
		return nil, fmt.Errorf("prepared references differ from evidence")
	}
	// Retained source records are authoritative; portable provenance may not
	// invent a different assembly, design or accepted set under those references.
	for ref, prefixName := range map[workspace.ArtifactRef]string{r.Prepared.Assembly: "evidence/assembly/", r.Prepared.Design: "design/"} {
		var original map[string][]byte
		if ref.Kind == "assemblies" {
			original, err = repo.Store.Read(ref)
		} else {
			_, original, err = repo.Read(ref)
		}
		if err != nil {
			return nil, err
		}
		if !reflect.DeepEqual(original, subtree(pub, prefixName)) {
			return nil, fmt.Errorf("prepared source differs from retained input")
		}
	}
	fonts, err := (fontset.Service{Store: repo.Store}).OpenAccepted(r.Prepared.Fonts)
	if err != nil {
		return nil, err
	}
	for n, b := range fonts.Files() {
		if !bytes.Equal(b, pub[n]) {
			return nil, fmt.Errorf("prepared fonts differ from accepted bytes")
		}
	}
	fr, ff, err := repo.Read(r.Prepared.Fonts)
	if err != nil {
		return nil, err
	}
	_, cf, err := repo.Read(fr.Fonts.Candidate)
	if err != nil {
		return nil, err
	}
	for n := range cf {
		if strings.HasPrefix(n, "project/") {
			delete(cf, n)
		}
	}
	if !bytes.Equal(ff["accepted.json"], pub["evidence/font-acceptance.json"]) || !reflect.DeepEqual(cf, subtree(pub, "evidence/font-candidate/")) {
		return nil, fmt.Errorf("prepared font evidence differs from accepted candidate")
	}
	return s, nil
}
