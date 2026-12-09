package printdesign

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/resources"
)

const maxBytes = 128 << 20
const maxFiles = 512

type layer struct {
	definition Definition
	raw        []byte
	files      map[string][]byte
	revision   contract.ContentDigest
}

// Resolve reads only local pinned bytes. Nothing is written and no tool runs.
// Source root directories may be symlink aliases; asset components may not.
func Resolve(ctx context.Context, ref Reference) (*Snapshot, error) {
	if ctx == nil || !filepath.IsAbs(ref.File) {
		return nil, fmt.Errorf("context and absolute design file required")
	}
	var layers []layer
	visiting := map[string]bool{}
	total, count := 0, 0
	var load func(Reference) error
	load = func(ref Reference) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !contract.Name(ref.Name) || !ref.Revision.Valid() {
			return fmt.Errorf("invalid design reference")
		}
		dir, err := filepath.EvalSymlinks(filepath.Dir(ref.File))
		if err != nil {
			return err
		}
		filename := filepath.Join(dir, filepath.Base(ref.File))
		if visiting[filename] {
			return fmt.Errorf("design inheritance cycle: %s", ref.Name)
		}
		if len(visiting) >= 16 {
			return fmt.Errorf("design inheritance exceeds 16 layers")
		}
		visiting[filename] = true
		defer delete(visiting, filename)
		root, err := os.OpenRoot(dir)
		if err != nil {
			return err
		}
		defer root.Close()
		read := resources.DiskReader(root)
		raw, err := read(filepath.Base(filename))
		if err != nil {
			return err
		}
		if len(raw) > 1<<20 {
			return fmt.Errorf("design definition exceeds 1 MiB")
		}
		if contract.DigestBytes(raw) != ref.Revision {
			return fmt.Errorf("design revision mismatch: %s", ref.Name)
		}
		var d Definition
		if err := contract.DecodeStrict(raw, &d); err != nil {
			return fmt.Errorf("design %s: %w", ref.Name, err)
		}
		if err := d.validate(); err != nil {
			return fmt.Errorf("design %s: %w", ref.Name, err)
		}
		if d.Name != ref.Name {
			return fmt.Errorf("design name mismatch: %s", ref.Name)
		}
		if d.Base != nil {
			base := *d.Base
			if !filepath.IsAbs(base.File) {
				base.File = filepath.Join(dir, base.File)
			}
			if err := load(base); err != nil {
				return err
			}
		}
		l := layer{d, raw, map[string][]byte{}, ref.Revision}
		names := make([]string, 0, len(d.Files))
		for n := range d.Files {
			names = append(names, n)
		}
		sort.Strings(names)
		total += len(raw)
		count++
		for _, n := range names {
			if err := ctx.Err(); err != nil {
				return err
			}
			if count >= maxFiles || total > maxBytes {
				return fmt.Errorf("design capture limit exceeded")
			}
			b, err := read(n)
			if err != nil {
				return fmt.Errorf("asset %s: %w", n, err)
			}
			if contract.DigestBytes(b) != d.Files[n] {
				return fmt.Errorf("asset revision mismatch: %s", n)
			}
			l.files[n] = b
			total += len(b)
			count++
		}
		layers = append(layers, l)
		return nil
	}
	if err := load(ref); err != nil {
		return nil, err
	}
	if total > maxBytes || count > maxFiles {
		return nil, fmt.Errorf("design capture limit exceeded")
	}
	return resolveLayers(ctx, ref.Name, layers)
}

// resolveLayers is shared by source resolution and portable capture verification.
func resolveLayers(ctx context.Context, name string, layers []layer) (*Snapshot, error) {
	files := map[string][]byte{}
	e := Evidence{SchemaVersion: 1, Name: name, Profile: contract.PreProfileV1, Settings: map[string]float64{}, Sources: []Source{}, ContentStyles: []string{}, TemplateStyles: []string{"geometry.css"}}
	var reqLayer layer
	for i, l := range layers {
		prefix := fmt.Sprintf("sources/%02d", i)
		definition := prefix + "/definition.json"
		files[definition] = l.raw
		e.Sources = append(e.Sources, Source{l.definition.Name, l.revision, definition})
		for n, b := range l.files {
			files[prefix+"/assets/"+n] = b
		}
		for k, v := range l.definition.Settings {
			e.Settings[k] = v
		}
		if l.definition.Template != "" {
			e.Template = prefix + "/assets/" + l.definition.Template
		}
		if l.definition.Requirements != "" {
			reqLayer = l
		}
		for _, n := range l.definition.ContentStyles {
			e.ContentStyles = append(e.ContentStyles, prefix+"/assets/"+n)
		}
		for _, n := range l.definition.TemplateStyles {
			e.TemplateStyles = append(e.TemplateStyles, prefix+"/assets/"+n)
		}
	}
	var err error
	files["geometry.css"], err = geometry(e.Settings)
	if err != nil {
		return nil, err
	}
	if err = checkTemplate(files[e.Template]); err != nil {
		return nil, err
	}
	for _, n := range append(append([]string{}, e.ContentStyles...), e.TemplateStyles...) {
		if err = resources.StandaloneCSS(files[n]); err != nil {
			return nil, fmt.Errorf("stylesheet %s: %w", n, err)
		}
	}
	e.Requirements = "requirements.yaml"
	files[e.Requirements], err = requirements(reqLayer.definition.Requirements, reqLayer.files, files)
	if err != nil {
		return nil, err
	}
	e.RequirementsDigest = contract.DigestBytes(files[e.Requirements])
	e.TemplateCSS = "template.css"
	var css strings.Builder
	for _, n := range e.TemplateStyles {
		// Paths are recorded in Evidence, not interpolated into CSS comments.
		css.Write(files[n])
		css.WriteString("\n")
	}
	files[e.TemplateCSS] = []byte(css.String())
	if err = resources.StandaloneCSS(files[e.TemplateCSS]); err != nil {
		return nil, fmt.Errorf("materialized template CSS: %w", err)
	}
	e.Files, err = contract.Inventory(files)
	if err != nil {
		return nil, err
	}
	files["resolved.json"], err = json.Marshal(e)
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return snapshot(files)
}

// localPath resolves a requirements resource inside its owning definition root.
func localPath(from, name string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\:%?#") || strings.HasPrefix(name, "/") || !contract.Text(name) {
		return "", fmt.Errorf("unsupported local requirements path %q", name)
	}
	n := path.Join(path.Dir(from), name)
	if !contract.ProjectPath(n) {
		return "", fmt.Errorf("requirements path escapes design: %q", name)
	}
	return n, nil
}
