// Package testfixture builds disposable retained inputs for internal package tests.
//
// New provides assembly, captured design and accepted fonts using a synchronous
// fake collector. It registers workspace cleanup with testing.T. The helpers read
// repository fixtures relative to an internal package test directory, so callers
// must preserve that working-directory convention.
//
// Synthetic font tables exercise contracts and storage, not shaping or PDF painting.
// Use opt-in real-tool fixtures for consumer/font compatibility qualification.
package testfixture

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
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

// Collector is a synchronous fake fontfind collector initialized by New.
// Its synthetic font bytes test contracts and inventories, not real shaping or PDF output.
type Collector struct {
	t     *testing.T
	Calls int
}

// Run writes deterministic mapping/report output and counts invocations; it does not launch a tool.
// Use only serially with the fixture's controlled requirements.
func (f *Collector) Run(_ context.Context, c process.Command) process.ProcessResult {
	f.Calls++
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

// Fixture owns disposable retained assembly, design and accepted fonts.
// New registers workspace cleanup with the supplied testing.T.
type Fixture struct {
	Root   string
	Store  *workspace.Store
	Repo   pipeline.Repository
	Inputs Inputs
	Calls  *Collector
}

// Assembly retains the checked-in chapter input with supplied structural CSS.
// It expects a working directory two levels below the module root, as used by internal package tests.
func Assembly(t *testing.T, s *workspace.Store, css []byte) workspace.ArtifactRef {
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
	for n, b := range pub {
		files["publication/"+n] = b
	}
	if e := s.Put(ref, files); e != nil {
		t.Fatal(e)
	}
	return ref
}

// Design captures a disposable book-a5 definition with extra appended content CSS.
// The additional CSS must satisfy the design profile; font bytes remain synthetic.
func (f *Fixture) Design(t *testing.T, extra string) workspace.ArtifactRef {
	dir := filepath.Join(f.Root, "author-design")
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
	ref, e := s.Retain(context.Background(), f.Repo)
	if e != nil {
		t.Fatal(e)
	}
	return ref
}

// New builds a self-contained fixture using repository inputs and a fake collector.
// Call from an internal package test; all mutable files live under t.TempDir.
func New(t *testing.T) *Fixture {
	f := &Fixture{Root: t.TempDir()}
	s, e := workspace.Open(filepath.Join(f.Root, "work"), filepath.Join(f.Root, "adapter.yaml"))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	f.Store = s
	f.Repo = pipeline.Repository{Store: s}
	f.Calls = &Collector{t: t}
	f.Inputs.Assembly = Assembly(t, s, read(t, "../../integration/oink/static/tyse/print.css"))
	f.Inputs.Design = f.Design(t, "p {margin-bottom:11px}")
	service := fontset.Service{Store: s, Runner: f.Calls}
	opts := fontset.Options{Target: fontset.Target{Publication: "starter-book", Design: "book-a5"}, Design: f.Inputs.Design, Policy: fontset.HighOrModerate, Tool: project.ResolvedTool{Executable: "/bin/echo", Timeout: time.Second}}
	p, e := service.Plan(context.Background(), opts)
	if e != nil {
		t.Fatal(e)
	}
	a, e := service.Apply(context.Background(), opts.Target, opts.Design, opts.Policy, p.Reference, nil)
	if e != nil {
		t.Fatal(e)
	}
	f.Inputs.Fonts = a.Reference()
	return f
}

// Inputs holds the three retained references needed to construct a preparation.Inputs value.
type Inputs struct{ Assembly, Design, Fonts workspace.ArtifactRef }
