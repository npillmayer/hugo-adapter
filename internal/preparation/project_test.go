package preparation

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/assembly"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	"golang.org/x/net/html"
	"gopkg.in/yaml.v3"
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

// Directory/metrics only; the opt-in integration uses actual consumer fonts.
func testFont(seed byte) []byte {
	tables := map[string][]byte{}
	for tag, n := range map[string]int{"head": 54, "hhea": 36, "hmtx": 4, "maxp": 32, "cmap": 4, "name": 6, "OS/2": 68, "post": 32, "glyf": 4, "loca": 4, "GSUB": 10, "GPOS": 10} {
		tables[tag] = make([]byte, n)
	}
	binary.BigEndian.PutUint32(tables["head"][12:], 0x5f0f3cf5)
	binary.BigEndian.PutUint16(tables["head"][18:], 1000)
	binary.BigEndian.PutUint16(tables["maxp"][4:], 1)
	binary.BigEndian.PutUint16(tables["hhea"][34:], 1)
	tables["name"][0] = seed
	tags := []string{}
	for k := range tables {
		tags = append(tags, k)
	}
	sort.Strings(tags)
	b := make([]byte, 12+16*len(tags))
	binary.BigEndian.PutUint32(b, 0x10000)
	binary.BigEndian.PutUint16(b[4:], uint16(len(tags)))
	for i, tag := range tags {
		e := b[12+i*16:]
		copy(e, tag)
		binary.BigEndian.PutUint32(e[8:], uint32(len(b)))
		binary.BigEndian.PutUint32(e[12:], uint32(len(tables[tag])))
		b = append(b, tables[tag]...)
	}
	return b
}

type collector struct {
	t     *testing.T
	calls int
}

func (f *collector) Run(_ context.Context, c process.Command) process.ProcessResult {
	f.calls++
	arg := func(key string) string {
		for i, a := range c.Args {
			if a == key {
				return c.Args[i+1]
			}
		}
		return ""
	}
	req, out := arg("--requirements"), arg("--output")
	var r struct {
		Default   struct{ Path string }
		Fallbacks []struct{ Path string }
		Rules     []struct {
			Family string
			Path   string
		}
	}
	if e := yaml.Unmarshal(read(f.t, req), &r); e != nil {
		f.t.Fatal(e)
	}
	paths := []string{}
	roles := []string{"default"}
	sources := []string{r.Default.Path}
	for i, s := range r.Fallbacks {
		roles = append(roles, "fallbacks["+string(rune('0'+i))+"]")
		sources = append(sources, s.Path)
	}
	for i, s := range r.Rules {
		roles = append(roles, "rules["+string(rune('0'+i))+"]")
		sources = append(sources, s.Path)
	}
	entries := []any{}
	created := []string{}
	for i, src := range sources {
		b := read(f.t, filepath.Join(filepath.Dir(req), src))
		n := "fonts/fontfind-" + string(contract.DigestBytes(b)) + ".ttf"
		write(f.t, filepath.Join(out, n), b)
		paths = append(paths, n)
		created = append(created, n)
		res := map[string]any{"path": src, "provider": "filesystem", "source": "filesystem", "origin": src}
		entries = append(entries, map[string]any{"requirement": roles[i], "path": n, "source": res, "resource": res, "match": nil})
	}
	m := "default: " + paths[0] + "\nfallbacks:\n  - " + paths[1] + "\nrules:\n  - family: unused\n    path: " + paths[2] + "\n"
	write(f.t, filepath.Join(out, "fonts.yaml"), []byte(m))
	report := map[string]any{"publication": "published", "mapping_path": filepath.Join(out, "fonts.yaml"), "entries": entries, "created": created, "reused": []string{}, "pruned": []string{}}
	zero := 0
	return process.Result(process.ProcessSummary{Status: "succeeded", Started: true, ExitCode: &zero, CleanupComplete: true}, jsonBytes(f.t, report), nil, "")
}

type fixture struct {
	root  string
	store *workspace.Store
	repo  pipeline.Repository
	in    Inputs
	calls *collector
}

func fixtureAssembly(t *testing.T, s *workspace.Store, css []byte) workspace.ArtifactRef {
	h := read(t, "../../doc/qualification/p7-pre/chapter-original.html")
	mbytes := read(t, "../../doc/qualification/p7-pre/chapter-manifest.json")
	var m contract.Manifest
	if e := contract.DecodeStrict(mbytes, &m); e != nil {
		t.Fatal(e)
	}
	id, _ := contract.NewGenerationID()
	ref := workspace.ArtifactRef{Kind: "assemblies", ID: string(id)}
	mapping := resources.Mapping{BaseURL: "https://example.test/manual/"}
	entry, _ := mapping.URL("_tyse/document.html")
	cap, e := resources.Collect(mapping, resources.MemoryReader(map[string][]byte{"tyse/print.css": css}), []resources.Reference{{From: entry, URL: m.Styles[0], Kind: "css"}})
	if e != nil {
		t.Fatal(e)
	}
	links := []string{}
	z := html.NewTokenizer(bytes.NewReader(h))
	for z.Next() != html.ErrorToken {
		tok := z.Token()
		if tok.Data == "a" {
			for _, a := range tok.Attr {
				if a.Key == "href" {
					links = append(links, a.Val)
				}
			}
		}
	}
	launch := assembly.Launch{Generation: id, Request: m.Request, Args: []string{}, Started: time.Now().UTC()}
	launch.Executable.Capabilities = []string{}
	zero := 0
	r := assembly.Result{SchemaVersion: 1, Status: "validated", Launch: launch, Process: process.ProcessSummary{Status: "succeeded", Started: true, ExitCode: &zero, CleanupComplete: true}, Manifest: m, Mapping: mapping, HTML: "_tyse/document.html", ManifestPath: "_tyse/manifest.json", RawHTMLDigest: contract.FileHash(h), HTMLDigest: contract.FileHash(h), Validation: contract.StaticBasicV1, Normalization: contract.MemberDOMV1, Checks: []string{}, Pending: []string{}, Hyperlinks: links}
	pub := map[string][]byte{"_tyse/document.html": h, "_tyse/manifest.json": mbytes, "tyse/print.css": css}
	inv := []assembly.InventoryFile{}
	for n, b := range pub {
		inv = append(inv, assembly.InventoryFile{Path: n, Size: len(b), Digest: contract.FileHash(b)})
	}
	files := map[string][]byte{"result.json": jsonBytes(t, r), "launch.json": jsonBytes(t, launch), "inventory.json": jsonBytes(t, struct {
		Files     []assembly.InventoryFile `json:"files"`
		Resources []resources.File         `json:"resources"`
		Local     bool                     `json:"local_fonts_pending"`
	}{inv, cap.Inventory, false})}
	prefix(files, "publication/", pub)
	if e := s.Put(ref, files); e != nil {
		t.Fatal(e)
	}
	return ref
}
func (f *fixture) design(t *testing.T, extra string) workspace.ArtifactRef {
	dir := filepath.Join(f.root, "author-design")
	files := map[string][]byte{"pages.html": read(t, "../../print-designs/book-a5/pages.html"), "publication.css": read(t, "../../print-designs/book-a5/publication.css"), "extra.css": []byte(extra), "requirements.yaml": []byte("default: {path: body.ttf}\nfallbacks: [{path: fallback.ttf}]\nrules: [{family: unused, path: unused.ttf}]\n"), "body.ttf": testFont(1), "fallback.ttf": testFont(2), "unused.ttf": testFont(3)}
	d := printdesign.Definition{SchemaVersion: 1, Name: "book-a5", Profile: contract.PreProfileV1, Settings: map[string]float64{"width": 600, "height": 800, "margin_top": 40, "margin_right": 40, "margin_bottom": 40, "margin_left": 40}, Template: "pages.html", Requirements: "requirements.yaml", ContentStyles: []string{"publication.css", "extra.css"}, Files: map[string]contract.ContentDigest{}}
	for n, b := range files {
		write(t, filepath.Join(dir, n), b)
		d.Files[n] = contract.DigestBytes(b)
	}
	raw := jsonBytes(t, d)
	file := filepath.Join(dir, "design.json")
	write(t, file, raw)
	s, e := printdesign.Resolve(context.Background(), printdesign.Reference{Name: d.Name, File: file, Revision: contract.DigestBytes(raw)})
	if e != nil {
		t.Fatal(e)
	}
	ref, e := s.Retain(context.Background(), f.repo)
	if e != nil {
		t.Fatal(e)
	}
	return ref
}
func newFixture(t *testing.T) *fixture {
	f := &fixture{root: t.TempDir()}
	s, e := workspace.Open(filepath.Join(f.root, "work"), filepath.Join(f.root, "adapter.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	f.store = s
	f.repo = pipeline.Repository{Store: s}
	f.calls = &collector{t: t}
	f.in.Assembly = fixtureAssembly(t, s, read(t, "../../integration/oink/static/tyse/print.css"))
	f.in.Design = f.design(t, "p {margin-bottom:11px}")
	service := fontset.Service{Store: s, Runner: f.calls}
	opts := fontset.Options{Target: fontset.Target{Publication: "starter-book", Design: "book-a5"}, Design: f.in.Design, Policy: fontset.HighOrModerate, Tool: project.ResolvedTool{Executable: "/bin/echo", Timeout: time.Second}}
	p, e := service.Plan(context.Background(), opts)
	if e != nil {
		t.Fatal(e)
	}
	a, e := service.Apply(context.Background(), opts.Target, opts.Design, opts.Policy, p.Reference, nil)
	if e != nil {
		t.Fatal(e)
	}
	f.in.Fonts = a.Reference()
	return f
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
	if f.calls.calls != 1 {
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
