package preparation

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/resources"
)

// Binding supplies absolute paths for a materialized portable project and its captured scaffold.
type Binding struct {
	Publication string
	Design      printdesign.Binding
}

// InputArgs returns literal --publication, --template and --template-css arguments.
// The caller must add an output destination outside the prepared inputs.
func (b Binding) InputArgs() []string {
	return append([]string{"--publication", b.Publication}, b.Design.TemplateArgs()...)
}
func (s *Snapshot) binding(root string) Binding {
	e := s.design.Evidence()
	base := filepath.Join(root, "project")
	join := func(n string) string { return filepath.Join(base, "design", filepath.FromSlash(n)) }
	d := printdesign.Binding{Template: join(e.Template), TemplateCSS: join(e.TemplateCSS), Requirements: join(e.Requirements), ContentStyles: []string{}}
	for _, n := range e.ContentStyles {
		d.ContentStyles = append(d.ContentStyles, join(n))
	}
	return Binding{base, d}
}

// Materialize writes regular private copies into an empty owned job/export root.
// The descriptor is written last. Failure leaves only unselected output; an
// existing destination is never replaced. Render outputs must live elsewhere.
func (s *Snapshot) Materialize(ctx context.Context, root *os.Root) (Binding, error) {
	if ctx == nil || root == nil || !filepath.IsAbs(root.Name()) {
		return Binding{}, fmt.Errorf("context and absolute destination root required")
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return Binding{}, err
	}
	if len(entries) != 0 {
		return Binding{}, fmt.Errorf("prepared destination must be empty")
	}
	names := []string{}
	for n := range s.files {
		if n != "tyse-project.json" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	names = append(names, "tyse-project.json")
	for _, n := range names {
		if err := ctx.Err(); err != nil {
			return Binding{}, err
		}
		file := path.Join("project", n)
		if err := root.MkdirAll(path.Dir(file), 0700); err != nil {
			return Binding{}, err
		}
		f, err := root.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return Binding{}, err
		}
		_, err = f.Write(s.files[n])
		closed := f.Close()
		if err != nil {
			return Binding{}, err
		}
		if closed != nil {
			return Binding{}, closed
		}
	}
	if err := ctx.Err(); err != nil {
		return Binding{}, err
	}
	return s.binding(root.Name()), nil
}

// Load verifies a relocated bundle using only its bytes and returns relocated
// template arguments. Even contained symlinks are refused by this producer.
func Load(root *os.Root) (*Snapshot, Binding, error) {
	if root == nil || !filepath.IsAbs(root.Name()) {
		return nil, Binding{}, fmt.Errorf("absolute bundle root required")
	}
	read := resources.DiskReader(root)
	raw, err := read("project/tyse-project.json")
	if err != nil {
		return nil, Binding{}, err
	}
	if len(raw) > 1<<20 {
		return nil, Binding{}, fmt.Errorf("descriptor exceeds limit")
	}
	var d contract.PreparedProject
	if err := contract.DecodeStrict(raw, &d); err != nil {
		return nil, Binding{}, err
	}
	if len(d.Files) == 0 || len(d.Files) > 4096 {
		return nil, Binding{}, fmt.Errorf("invalid project inventory size")
	}
	var total int64
	for _, f := range d.Files {
		if !contract.ProjectPath(f.Path) || f.Path == "tyse-project.json" || f.Size < 0 || f.Size > 64<<20 {
			return nil, Binding{}, fmt.Errorf("invalid project file")
		}
		total += f.Size
	}
	if total > 512<<20 {
		return nil, Binding{}, fmt.Errorf("project exceeds byte limit")
	}
	files := map[string][]byte{"tyse-project.json": raw}
	for _, f := range d.Files {
		if _, ok := files[f.Path]; ok {
			return nil, Binding{}, fmt.Errorf("duplicate project file")
		}
		b, err := read("project/" + f.Path)
		if err != nil {
			return nil, Binding{}, err
		}
		// Check each file before retaining it, so understated inventory sizes
		// cannot evade the aggregate allocation bound.
		if int64(len(b)) != f.Size || contract.DigestBytes(b) != f.SHA256 {
			return nil, Binding{}, fmt.Errorf("project file inventory mismatch: %s", f.Path)
		}
		files[f.Path] = b
	}
	s, err := Verify(files)
	if err != nil {
		return nil, Binding{}, err
	}
	return s, s.binding(root.Name()), nil
}
