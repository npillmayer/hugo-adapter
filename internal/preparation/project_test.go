package preparation

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/assembly"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/testfixture"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func read(t *testing.T, p string) []byte {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func write(t *testing.T, p string, b []byte) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
}
func jsonBytes(t *testing.T, v any) []byte {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

type fixture struct {
	root   string
	store  *workspace.Store
	repo   pipeline.Repository
	in     Inputs
	calls  *testfixture.Collector
	shared *testfixture.Fixture
}

func newFixture(t *testing.T) *fixture {
	f := testfixture.New(t)
	return &fixture{f.Root, f.Store, f.Repo, Inputs{Assembly: f.Inputs.Assembly, Design: f.Inputs.Design, Fonts: f.Inputs.Fonts}, f.Calls, f}
}
func (f *fixture) design(t *testing.T, extra string) workspace.ArtifactRef {
	return f.shared.Design(t, extra)
}
func fixtureAssembly(t *testing.T, s *workspace.Store, css []byte) workspace.ArtifactRef {
	return testfixture.Assembly(t, s, css)
}
func (f *fixture) build(t *testing.T) *Snapshot {
	t.Helper()
	s, e := Build(context.Background(), f.repo, f.in)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func rehash(t *testing.T, files map[string][]byte) {
	t.Helper()
	var d contract.PreparedProject
	if e := json.Unmarshal(files["tyse-project.json"], &d); e != nil {
		t.Fatal(e)
	}
	payload := clone(files)
	delete(payload, "tyse-project.json")
	d.Files, _ = contract.Inventory(payload)
	files["tyse-project.json"] = jsonBytes(t, d)
}

func TestPortableProductionAndSourceIndependence(t *testing.T) {
	f := newFixture(t)
	before, e := f.store.Read(f.in.Assembly)
	if e != nil {
		t.Fatal(e)
	}
	s := f.build(t)
	if f.calls.Calls != 1 {
		t.Fatal("preparation invoked fontfind")
	}
	if len(s.Descriptor().Styles) != 2 {
		t.Fatal("lost CSS order")
	}
	for _, n := range []string{"manifest.json", "fonts.yaml", "evidence/preparation.json", "evidence/font-acceptance.json"} {
		if _, ok := s.Files()[n]; !ok {
			t.Fatal(n)
		}
	}
	fonts := 0
	for n := range s.Files() {
		if strings.HasPrefix(n, "fonts/") {
			fonts++
		}
	}
	if fonts != 3 {
		t.Fatal("unused fallback/rule omitted")
	}
	if !bytes.Equal(s.Files()["manifest.json"], before["publication/_tyse/manifest.json"]) {
		t.Fatal("rewrote manifest")
	}
	ref, e := s.Retain(context.Background(), f.repo)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Open(f.repo, ref); e != nil {
		t.Fatal(e)
	}
	after, _ := f.store.Read(f.in.Assembly)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("mutated assembly")
	}
	dest := filepath.Join(t.TempDir(), "bundle")
	if e := os.Mkdir(dest, 0700); e != nil {
		t.Fatal(e)
	}
	root, e := os.OpenRoot(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	b, e := s.Materialize(context.Background(), root)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Materialize(context.Background(), root); e == nil {
		t.Fatal("overwrote bundle")
	}
	if e := os.RemoveAll(f.root); e != nil {
		t.Fatal(e)
	} // all disposable inputs and managed dependencies
	loaded, b2, e := Load(root)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(b, b2) || !reflect.DeepEqual(loaded.Files(), s.Files()) {
		t.Fatal("relocation changed inputs")
	}
	var wire map[string]any
	if e := json.Unmarshal(s.Files()["tyse-project.json"], &wire); e != nil || len(wire) != 7 {
		t.Fatal("consumer descriptor extensions")
	}
}

func TestPortableMutationRejection(t *testing.T) {
	f := newFixture(t)
	s := f.build(t)
	for name, mutate := range map[string]func(map[string][]byte){
		"html-number": func(m map[string][]byte) {
			m["document.html"] = bytes.ReplaceAll(m["document.html"], []byte("2. Understand"), []byte("9. Understand"))
		},
		"pre-text": func(m map[string][]byte) {
			m["document.html"] = bytes.ReplaceAll(m["document.html"], []byte("hugo.yaml          "), []byte("hugo.yaml "))
		},
		"manifest":       func(m map[string][]byte) { m["manifest.json"] = []byte(`{}`) },
		"mapping-escape": func(m map[string][]byte) { m["fonts.yaml"] = []byte("default: ../outside.ttf\n") },
		"missing-unused": func(m map[string][]byte) {
			for n := range m {
				if strings.HasPrefix(n, "fonts/") {
					delete(m, n)
					break
				}
			}
		},
		"missing-resource": func(m map[string][]byte) { delete(m, "evidence/assembly/publication/tyse/print.css") },
		"extra-closure":    func(m map[string][]byte) { m["unknown.bin"] = []byte("hidden") },
		"late-collection-failure": func(m map[string][]byte) {
			var c fontset.Candidate
			_ = json.Unmarshal(m["evidence/font-candidate/plan.json"], &c)
			c.Process.Status = "failed"
			m["evidence/font-candidate/plan.json"] = jsonBytes(t, c)
		},
		"collection-identity": func(m map[string][]byte) {
			var c fontset.Candidate
			_ = json.Unmarshal(m["evidence/font-candidate/plan.json"], &c)
			c.Invocation.Identity = "unknown"
			m["evidence/font-candidate/plan.json"] = jsonBytes(t, c)
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := s.Files()
			mutate(m)
			rehash(t, m)
			if _, e := Verify(m); e == nil {
				t.Fatal("accepted inconsistent portable project")
			}
		})
	}
	for name, change := range map[string]func(*contract.PreparedProject){"style-order": func(d *contract.PreparedProject) { d.Styles[0], d.Styles[1] = d.Styles[1], d.Styles[0] }, "escape": func(d *contract.PreparedProject) { d.HTML = "../outside.html" }, "self-inventory": func(d *contract.PreparedProject) {
		d.Files = append(d.Files, contract.InventoryFile{Path: "tyse-project.json"})
	}} {
		t.Run(name, func(t *testing.T) {
			m := s.Files()
			d := s.Descriptor()
			change(&d)
			m["tyse-project.json"] = jsonBytes(t, d)
			if _, e := Verify(m); e == nil {
				t.Fatal("accepted descriptor mutation")
			}
		})
	}
	dest := t.TempDir()
	root, e := os.OpenRoot(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	if _, e = s.Materialize(context.Background(), root); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dest, "project", "fonts.yaml")
	if e := os.Rename(file, file+".original"); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink("fonts.yaml.original", file); e != nil {
		t.Fatal(e)
	}
	if _, _, e = Load(root); e == nil {
		t.Fatal("accepted symlink")
	}
}

func TestRejectUnsupportedPresentationBeforeRetention(t *testing.T) {
	f := newFixture(t)
	for _, css := range []string{"p {white-space:pre-wrap}", ".never {border-collapse:collapse}", "p {background:url(pic.png)}", "p {font-size:0}", "p {margin:1vh}", "p {hyphens:auto}", "pre code {white-space:normal}", "p:nth-child(2) {color:red}", ".tyse-toc {list-style:disc}"} {
		t.Run(css, func(t *testing.T) {
			if strings.Contains(css, "url(") {
				if _, _, _, e := contentCSS([]byte(css)); e == nil {
					t.Fatal("accepted URL")
				}
				return
			}
			in := f.in
			in.Design = f.design(t, css)
			if _, e := Build(context.Background(), f.repo, in); e == nil {
				t.Fatal("accepted unsupported CSS")
			}
		})
	}
	source, e := assembly.Open(f.store, f.in.Assembly)
	if e != nil {
		t.Fatal(e)
	}
	invalid := *source
	invalid.Publication = clone(source.Publication)
	invalid.Publication[invalid.Expectation.HTML] = append(invalid.Publication[invalid.Expectation.HTML], 0xff)
	if _, _, err := transform(&invalid); err == nil {
		t.Fatal("accepted invalid HTML encoding")
	}
	for _, tag := range []string{"img", "table", "ol", "ul", "br", "details"} {
		s := *source
		s.Publication = clone(source.Publication)
		s.Publication[s.Expectation.HTML] = bytes.Replace(s.Publication[s.Expectation.HTML], []byte("<p>"), []byte("<"+tag+">"), 1)
		if _, _, e := transform(&s); e == nil {
			t.Fatalf("accepted %s", tag)
		}
	}
	in := f.in
	in.Assembly = fixtureAssembly(t, f.store, []byte("p {color:red}"))
	if _, e := Build(context.Background(), f.repo, in); e == nil {
		t.Fatal("silently dropped unqualified assembly CSS")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Build(ctx, f.repo, f.in); e == nil {
		t.Fatal("cancelled build succeeded")
	}
}
