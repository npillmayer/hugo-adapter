// Package integration verifies an explicitly located, versioned assembly
// package. It does not discover themes, compose overlays, or write site files.
package integration

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

type Format struct {
	MediaType      string `json:"mediaType"`
	BaseName       string `json:"baseName"`
	Path           string `json:"path"`
	IsHTML         bool   `json:"isHTML"`
	IsPlainText    bool   `json:"isPlainText"`
	NotAlternative bool   `json:"notAlternative"`
	Permalinkable  bool   `json:"permalinkable"`
}
type Locator struct {
	HTML     string   `json:"html"`
	Manifest string   `json:"manifest"`
	Styles   []string `json:"styles"`
}
type Upstream struct {
	Source string                `json:"source"`
	Alias  string                `json:"alias"` // empty for an unaliased dependency
	Digest contract.FileRevision `json:"digest"`
}
type Descriptor struct {
	SchemaVersion int                              `json:"schema_version"`
	Name          string                           `json:"name"`
	Version       string                           `json:"version"`
	HugoVersion   string                           `json:"hugo_version"`
	Module        string                           `json:"module"`
	ModuleVersion string                           `json:"module_version"`
	Validation    contract.ValidationProfile       `json:"validation_profile"`
	Normalization contract.NormalizationProfile    `json:"normalization_profile"`
	Formats       map[string]Format                `json:"formats"`
	Locator       Locator                          `json:"locator"`
	Files         map[string]contract.FileRevision `json:"files"`
	Upstream      []Upstream                       `json:"upstream"`
}
type Package struct {
	root       string
	descriptor Descriptor
	digest     contract.FileRevision
}

func (p *Package) Root() string                  { return p.root }
func (p *Package) Digest() contract.FileRevision { return p.digest }
func (p *Package) Descriptor() Descriptor {
	b, _ := json.Marshal(p.descriptor)
	var d Descriptor
	_ = json.Unmarshal(b, &d)
	return d
}

func localPath(s string) bool {
	return fs.ValidPath(s) && s != "." && !strings.Contains(s, "\\") && contract.Text(s)
}

// Inventory hashes regular files only and refuses symlinks. The descriptor
// itself is covered by Package.Digest, avoiding a self-referential file hash.
func inventory(root string, omitDescriptor bool) (map[string]contract.FileRevision, error) {
	files := map[string]contract.FileRevision{}
	err := filepath.WalkDir(root, func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in package input: %s", name)
		}
		if e.IsDir() {
			return nil
		}
		if !e.Type().IsRegular() {
			return fmt.Errorf("nonregular package input: %s", name)
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if omitDescriptor && rel == "package.json" {
			return nil
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		hash, readErr := contract.FileHashReader(f)
		closeErr := f.Close()
		if readErr != nil {
			return readErr
		}
		if closeErr != nil {
			return closeErr
		}
		files[rel] = hash
		return nil
	})
	return files, err
}
func Load(root string) (*Package, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(filepath.Join(root, "package.json"))
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return nil, fmt.Errorf("invalid package descriptor")
	}
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return nil, err
	}
	var d Descriptor
	if err := contract.DecodeStrict(data, &d); err != nil {
		return nil, err
	}
	if d.SchemaVersion != 1 || d.Name != "tyse-oink" || d.Version != "0.1.0" || d.HugoVersion != "0.170.1" || d.Module != "github.com/pgsty/oink" || d.ModuleVersion != "v1.7.0" || d.Validation != contract.StaticBasicV1 || d.Normalization != contract.MemberDOMV1 {
		return nil, fmt.Errorf("unsupported integration descriptor")
	}
	if d.Locator.HTML != "_tyse/document.html" || d.Locator.Manifest != "_tyse/manifest.json" || len(d.Locator.Styles) != 1 || d.Locator.Styles[0] != "tyse/print.css" {
		return nil, fmt.Errorf("unsupported artifact locator")
	}
	expected := map[string]Format{"tyse": {MediaType: "text/html", BaseName: "document", Path: "_tyse", IsHTML: true, NotAlternative: true}, "tysemanifest": {MediaType: "application/json", BaseName: "manifest", Path: "_tyse", IsPlainText: true, NotAlternative: true}}
	a, _ := json.Marshal(d.Formats)
	b, _ := json.Marshal(expected)
	if string(a) != string(b) {
		return nil, fmt.Errorf("unsupported format definitions")
	}
	files, err := inventory(root, true)
	if err != nil {
		return nil, err
	}
	if len(files) != len(d.Files) || len(files) == 0 {
		return nil, fmt.Errorf("package file inventory differs")
	}
	for name, digest := range d.Files {
		if !localPath(name) || digest == "" || files[name] != digest {
			return nil, fmt.Errorf("package file changed: %s", name)
		}
	}
	aliases := map[string]string{"layouts/_markup/render-codeblock.html": "layouts/_partials/tyse/upstream/render-codeblock.html", "layouts/_shortcodes/book-toc.html": "layouts/_partials/tyse/upstream/book-toc.html", "layouts/_partials/book/pages.html": ""}
	if len(d.Upstream) != len(aliases) {
		return nil, fmt.Errorf("incomplete upstream requirements")
	}
	for _, u := range d.Upstream {
		alias, ok := aliases[u.Source]
		if !ok || alias != u.Alias || u.Digest == "" {
			return nil, fmt.Errorf("invalid upstream requirement")
		}
		delete(aliases, u.Source)
	}
	return &Package{root: root, descriptor: d, digest: contract.FileHash(data)}, nil
}

type Mount struct {
	Source string `json:"source"`
	Target string `json:"target"`
}
type Binding struct {
	Owner           string                           `json:"owner"`
	Directory       string                           `json:"directory"`
	DeclaredVersion string                           `json:"declared_version"`
	Digest          contract.FileRevision            `json:"digest"`
	Files           map[string]contract.FileRevision `json:"files"`
	Aliases         []Mount                          `json:"aliases"`
}

// BindUpstream checks known compatibility files and records the complete local
// tree identity, including transitive navigation/rendering dependencies. A
// declared version is not substituted for this actual-source identity.
func (p *Package) BindUpstream(root, hugoVersion, owner, declaredVersion string) (Binding, error) {
	b := Binding{Owner: owner, DeclaredVersion: declaredVersion}
	if hugoVersion != p.descriptor.HugoVersion || owner != p.descriptor.Module || declaredVersion != p.descriptor.ModuleVersion {
		return b, fmt.Errorf("unqualified Hugo/OINK combination")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return b, err
	}
	b.Directory, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return b, err
	}
	b.Files, err = inventory(b.Directory, false)
	if err != nil {
		return b, err
	}
	for _, u := range p.descriptor.Upstream {
		if b.Files[u.Source] != u.Digest {
			return b, fmt.Errorf("upstream compatibility file changed: %s", u.Source)
		}
		if u.Alias != "" {
			b.Aliases = append(b.Aliases, Mount{filepath.Join(b.Directory, filepath.FromSlash(u.Source)), u.Alias})
		}
	}
	data, _ := json.Marshal(b.Files)
	b.Digest = contract.FileHash(data)
	return b, nil
}

// CheckProjectClaims consumes virtual FILE paths supplied by the mount planner.
// The planner must enumerate all project mounts, not just source/layouts.
// Imported OINK overrides are intentional; project overrides need a new,
// explicitly qualified compatibility arrangement and are refused here.
func (p *Package) CheckProjectClaims(projectFiles []string) error {
	claims := map[string]bool{}
	for name := range p.descriptor.Files {
		if strings.HasPrefix(name, "layouts/") || strings.HasPrefix(name, "static/") {
			claims[name] = true
		}
	}
	for _, u := range p.descriptor.Upstream {
		claims[u.Source] = true
		if u.Alias != "" {
			claims[u.Alias] = true
		}
	}
	for _, name := range projectFiles {
		if !localPath(name) {
			return fmt.Errorf("invalid project virtual path")
		}
		if claims[name] || strings.HasPrefix(name, "layouts/_partials/tyse/") || strings.HasPrefix(name, "static/tyse/") {
			return fmt.Errorf("project collision at %s", name)
		}
		for claim := range claims {
			if strings.HasPrefix(claim, name+"/") {
				return fmt.Errorf("project file shadows package directory %s", name)
			}
		}
	}
	return nil
}

// AdditionalMounts supplies only package/alias additions. P4 must preserve the
// site's existing mounts and verify the composed result through Hugo.
func (p *Package) AdditionalMounts(b Binding) []Mount {
	return append([]Mount{{filepath.Join(p.root, "layouts"), "layouts"}, {filepath.Join(p.root, "static", "tyse"), "static/tyse"}}, b.Aliases...)
}
func (p *Package) ClaimedPaths() []string {
	paths := []string{}
	for name := range p.descriptor.Files {
		if strings.HasPrefix(name, "layouts/") || strings.HasPrefix(name, "static/") {
			paths = append(paths, path.Clean(name))
		}
	}
	for _, u := range p.descriptor.Upstream {
		if u.Alias != "" {
			paths = append(paths, u.Alias)
		}
	}
	sort.Strings(paths)
	return paths
}
