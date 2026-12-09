package printdesign

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func write(t *testing.T, name string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func fixtures(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "designs with spaces")
	if err := os.CopyFS(root, os.DirFS("../../print-designs")); err != nil {
		t.Fatal(err)
	}
	return root
}
func reference(t *testing.T, root, name string) Reference {
	t.Helper()
	file := filepath.Join(root, name, "design.json")
	return Reference{name, file, contract.DigestBytes(read(t, file))}
}
func resolve(t *testing.T, ref Reference) *Snapshot {
	t.Helper()
	s, err := Resolve(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPortableDesignReconstructsPinnedInputs(t *testing.T) {
	root := fixtures(t)
	s := resolve(t, reference(t, root, "my-book"))
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if got, err := FromFiles(s.Files()); err != nil || got.Revision() != s.Revision() {
		t.Fatalf("portable design: %v", err)
	}
	for _, mutation := range []string{"asset-pin", "style-order", "requirements", "extra-file"} {
		t.Run(mutation, func(t *testing.T) {
			files, e := s.Files(), s.Evidence()
			switch mutation {
			case "asset-pin":
				files[e.ContentStyles[0]] = []byte("body {hyphens:none}")
			case "style-order":
				e.ContentStyles[0], e.ContentStyles[1] = e.ContentStyles[1], e.ContentStyles[0]
			case "requirements":
				files[e.Requirements] = append(files[e.Requirements], '\n')
				e.RequirementsDigest = contract.DigestBytes(files[e.Requirements])
			case "extra-file":
				files["unexpected.css"] = []byte("p {color:red}")
			}
			delete(files, "resolved.json")
			e.Files, _ = contract.Inventory(files)
			files["resolved.json"], _ = json.Marshal(e)
			if _, err := FromFiles(files); err == nil {
				t.Fatal("accepted capture inconsistent with pinned source design")
			}
		})
	}
}
func edit(t *testing.T, root, name string, fn func(*Definition)) Reference {
	t.Helper()
	ref := reference(t, root, name)
	var d Definition
	if err := json.Unmarshal(read(t, ref.File), &d); err != nil {
		t.Fatal(err)
	}
	fn(&d)
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	write(t, ref.File, b)
	return reference(t, root, name)
}
func pin(t *testing.T, root, name, file, contents string) Reference {
	t.Helper()
	write(t, filepath.Join(root, name, file), []byte(contents))
	return edit(t, root, name, func(d *Definition) { d.Files[file] = contract.DigestBytes([]byte(contents)) })
}
func TestBaseDerivedDeterministicAndPortable(t *testing.T) {
	root := fixtures(t)
	base := resolve(t, reference(t, root, "book-a5"))
	derived := resolve(t, reference(t, root, "my-book"))
	b, d := base.Evidence(), derived.Evidence()
	if b.Settings["width"] != 559.370079 || d.Settings["margin_left"] != 44 || len(d.Sources) != 2 || len(d.ContentStyles) != 2 || len(d.TemplateStyles) != 3 {
		t.Fatalf("unexpected resolution: %+v", d)
	}
	for k, v := range b.Settings {
		if k != "margin_left" && d.Settings[k] != v {
			t.Fatalf("changed inherited %s", k)
		}
	}
	if b.RequirementsDigest != d.RequirementsDigest {
		t.Fatal("spacing change requires new fonts")
	}
	if string(derived.Files()[d.Template]) != string(base.Files()[b.Template]) {
		t.Fatal("template not inherited")
	}
	if resolve(t, reference(t, root, "my-book")).Revision() != derived.Revision() {
		t.Fatal("nondeterministic evidence")
	}
	moved := filepath.Join(t.TempDir(), "relocated")
	if err := os.CopyFS(moved, os.DirFS(root)); err != nil {
		t.Fatal(err)
	}
	if resolve(t, reference(t, moved, "my-book")).Revision() != derived.Revision() {
		t.Fatal("source-machine paths entered identity")
	}
	d.Settings["width"] = 9
	files := derived.Files()
	files["resolved.json"][0] = 'x'
	if derived.Evidence().Settings["width"] != b.Settings["width"] || derived.Files()["resolved.json"][0] != '{' {
		t.Fatal("snapshot can be mutated through accessors")
	}
}
func TestPinnedInputsAndDeliberateUpdates(t *testing.T) {
	root := fixtures(t)
	ref := reference(t, root, "my-book")
	old := resolve(t, ref)
	css := filepath.Join(root, "book-a5", "publication.css")
	original := read(t, css)
	write(t, css, append(original, []byte("p {margin-bottom:13px}\n")...))
	if _, err := Resolve(context.Background(), ref); err == nil || !strings.Contains(err.Error(), "asset revision mismatch") {
		t.Fatalf("unreviewed CSS edit: %v", err)
	}
	base := edit(t, root, "book-a5", func(d *Definition) { d.Files["publication.css"] = contract.DigestBytes(read(t, css)) })
	if _, err := Resolve(context.Background(), ref); err == nil || !strings.Contains(err.Error(), "design revision mismatch") {
		t.Fatalf("base floated: %v", err)
	}
	updated := edit(t, root, "my-book", func(d *Definition) { d.Base.Revision = base.Revision })
	next := resolve(t, updated)
	if next.Revision() == old.Revision() || next.Evidence().RequirementsDigest != old.Evidence().RequirementsDigest {
		t.Fatal("incorrect style-only drift identity")
	}
	if !bytes.Equal(old.Files()[old.Evidence().ContentStyles[0]], original) {
		t.Fatal("old capture changed")
	}
}
func TestInvalidDefinitionsAndReferences(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*testing.T, string, Reference) Reference
		want   string
	}{
		{"revision", func(t *testing.T, r string, x Reference) Reference {
			x.Revision = contract.DigestBytes([]byte("wrong"))
			return x
		}, "revision mismatch"},
		{"name", func(t *testing.T, r string, x Reference) Reference { x.Name = "other"; return x }, "name mismatch"},
		{"schema", func(t *testing.T, r string, x Reference) Reference {
			return edit(t, r, "my-book", func(d *Definition) { d.SchemaVersion = 9 })
		}, "unsupported"},
		{"profile", func(t *testing.T, r string, x Reference) Reference {
			return edit(t, r, "my-book", func(d *Definition) { d.Profile = "browser" })
		}, "unsupported"},
		{"setting", func(t *testing.T, r string, x Reference) Reference {
			return edit(t, r, "my-book", func(d *Definition) { d.Settings["magic"] = 2 })
		}, "setting"},
		{"margins", func(t *testing.T, r string, x Reference) Reference {
			return edit(t, r, "my-book", func(d *Definition) { d.Settings["margin_left"] = 999 })
		}, "receiving area"},
		{"missing", func(t *testing.T, r string, x Reference) Reference {
			return edit(t, r, "my-book", func(d *Definition) { d.Template = "missing.html" })
		}, "unlisted"},
		{"escape", func(t *testing.T, r string, x Reference) Reference {
			return edit(t, r, "my-book", func(d *Definition) { d.Files["../outside"] = contract.DigestBytes(nil) })
		}, "invalid pinned asset"},
		{"cycle", func(t *testing.T, r string, x Reference) Reference {
			return edit(t, r, "my-book", func(d *Definition) { d.Base = &Reference{"my-book", "design.json", x.Revision} })
		}, "cycle"},
		{"symlink", func(t *testing.T, r string, x Reference) Reference {
			p := filepath.Join(r, "my-book", "pages.css")
			if err := os.Rename(p, p+".original"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("pages.css.original", p); err != nil {
				t.Fatal(err)
			}
			return x
		}, "nonregular"},
		{"null", func(t *testing.T, r string, x Reference) Reference {
			b := bytes.Replace(read(t, x.File), []byte(`"settings": {`), []byte(`"template":null,"settings": {`), 1)
			write(t, x.File, b)
			return reference(t, r, "my-book")
		}, "null"},
		{"unknown", func(t *testing.T, r string, x Reference) Reference {
			b := append([]byte(`{"unknown":true,`), read(t, x.File)[1:]...)
			write(t, x.File, b)
			return reference(t, r, "my-book")
		}, "unknown"},
		{"duplicate", func(t *testing.T, r string, x Reference) Reference {
			b := append([]byte(`{"schema_version":1,`), read(t, x.File)[1:]...)
			write(t, x.File, b)
			return reference(t, r, "my-book")
		}, "duplicate"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := fixtures(t)
			ref := tc.mutate(t, root, reference(t, root, "my-book"))
			_, err := Resolve(context.Background(), ref)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}
func TestReplacementCaptureAndFontDependencyIdentity(t *testing.T) {
	root := fixtures(t)
	pin(t, root, "my-book", "fonts/body.ttf", "controlled font bytes")
	pin(t, root, "my-book", "fonts/req.yaml", "default: {path: body.ttf}\n")
	markup := `<html><body><template id="replacement" data-type="page"><div class="tyse-page"><div class="tyse-main"></div></div></template></body></html>`
	pin(t, root, "my-book", "replacement.html", markup)
	ref := edit(t, root, "my-book", func(d *Definition) { d.Template = "replacement.html"; d.Requirements = "fonts/req.yaml" })
	s := resolve(t, ref)
	e := s.Evidence()
	if string(s.Files()[e.Template]) != markup || !strings.Contains(string(s.Files()[e.Requirements]), "fonts/"+string(contract.DigestBytes([]byte("controlled font bytes")))) {
		t.Fatal("replacement/resource capture incorrect")
	}
	work := t.TempDir()
	store, err := workspace.Open(filepath.Join(work, "work"), filepath.Join(work, "adapter.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	repo := pipeline.Repository{Store: store}
	retained, err := s.Retain(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	next := resolve(t, pin(t, root, "my-book", "fonts/body.ttf", "different font bytes"))
	if next.Evidence().RequirementsDigest == e.RequirementsDigest {
		t.Fatal("font bytes not bound to requirements")
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	} // only the disposable source copy
	opened, err := Open(repo, retained)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(opened.Files(), s.Files()) {
		t.Fatal("capture depends on deleted source")
	}
	dest, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dest.Close()
	b, err := opened.Materialize(context.Background(), dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.TemplateArgs()) != 4 || !bytes.Equal(read(t, b.Template), []byte(markup)) {
		t.Fatal("concrete template binding failed")
	}
	if _, err = opened.Materialize(context.Background(), dest); err == nil {
		t.Fatal("replaced populated output")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	empty, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer empty.Close()
	if _, err = opened.Materialize(cancelled, empty); err == nil {
		t.Fatal("cancelled materialization succeeded")
	}
	if _, err = Resolve(cancelled, ref); err == nil {
		t.Fatal("cancelled resolution succeeded")
	}
}
func TestUnsupportedDependenciesFailClosed(t *testing.T) {
	for _, css := range []string{`@import "other.css";`, `.tyse-page {background-image:url(image.png)}`, `@charset "UTF-8";`, `p {font:local(body)}`, `p {color:var(--ink)}`} {
		t.Run(css, func(t *testing.T) {
			root := fixtures(t)
			ref := pin(t, root, "my-book", "pages.css", css)
			if _, err := Resolve(context.Background(), ref); err == nil {
				t.Fatal("accepted unqualified dependency")
			}
		})
	}
	for _, req := range []string{"default: {path: /outside.ttf}", "default: {path: ../../outside.ttf}", "default: {path: missing.ttf}", "default: &source {find: {name: [Body]}}\nfallbacks: [*source]"} {
		t.Run(req, func(t *testing.T) {
			root := fixtures(t)
			pin(t, root, "my-book", "req.yaml", req)
			ref := edit(t, root, "my-book", func(d *Definition) { d.Requirements = "req.yaml" })
			if _, err := Resolve(context.Background(), ref); err == nil {
				t.Fatal("accepted unpinned requirement dependency")
			}
		})
	}
	root := fixtures(t)
	pin(t, root, "my-book", "pages.html", `<template><div class="tyse-page"><img src="outside.png"><div class="tyse-main"></div></div></template>`)
	ref := edit(t, root, "my-book", func(d *Definition) { d.Template = "pages.html" })
	if _, err := Resolve(context.Background(), ref); err == nil {
		t.Fatal("accepted template resource")
	}
}
