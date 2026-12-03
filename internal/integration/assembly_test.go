package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/assembly"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"golang.org/x/net/html"
)

func write(t *testing.T, name string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func loadPackage(t *testing.T) *Package {
	t.Helper()
	p, err := Load(filepath.Join("..", "..", "integration", "oink"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func copyTree(t *testing.T, src, dst string, site bool) {
	t.Helper()
	err := filepath.WalkDir(src, func(name string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, name)
		if err != nil {
			return err
		}
		first := strings.Split(filepath.ToSlash(rel), "/")[0]
		if site && (first == ".git" || first == "public" || first == ".hugo_build.lock") {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if e.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("fixture input contains symlink")
		}
		target := filepath.Join(dst, rel)
		if e.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		if !e.Type().IsRegular() {
			return fmt.Errorf("nonregular input")
		}
		write(t, target, read(t, name))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func TestLocalPackage(t *testing.T) {
	p := loadPackage(t)
	if len(p.ClaimedPaths()) != 11 {
		t.Fatalf("unexpected claimed paths: %v", p.ClaimedPaths())
	}
	d := p.Descriptor()
	d.Files["README.md"] = "changed"
	if _, err := Load(p.Root()); err != nil {
		t.Fatal(err)
	}
	if p.Descriptor().Files["README.md"] == "changed" {
		t.Fatal("descriptor aliases caller")
	}
	for _, name := range []string{"layouts/home.tyse.html", "layouts/_markup/render-codeblock.html", "layouts/_partials/tyse/upstream/book-toc.html", "layouts/_partials/book/pages.html", "static/tyse/print.css", "layouts/_partials/tyse", "static/tyse/unknown.css"} {
		if p.CheckProjectClaims([]string{name}) == nil {
			t.Errorf("collision accepted: %s", name)
		}
	}
	if err := p.CheckProjectClaims([]string{"layouts/home.html", "static/example.png"}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"modified", "extra", "symlink", "descriptor"} {
		t.Run(kind, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "package")
			copyTree(t, p.Root(), root, false)
			switch kind {
			case "modified":
				write(t, filepath.Join(root, "static/tyse/print.css"), []byte("changed"))
			case "extra":
				write(t, filepath.Join(root, "unexpected"), []byte("x"))
			case "symlink":
				if err := os.Symlink(p.Root(), filepath.Join(root, "link")); err != nil {
					t.Fatal(err)
				}
			case "descriptor":
				b := read(t, filepath.Join(root, "package.json"))
				write(t, filepath.Join(root, "package.json"), bytes.Replace(b, []byte(`"schema_version": 1`), []byte(`"schema_version": 2`), 1))
			}
			if _, err := Load(root); err == nil {
				t.Fatal("invalid package accepted")
			}
		})
	}
}
func visit(n *html.Node, fn func(*html.Node)) {
	fn(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		visit(c, fn)
	}
}
func attribute(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func nodeText(n *html.Node) string {
	var b strings.Builder
	visit(n, func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
	})
	return b.String()
}
func request(t *testing.T, name string, paths []string, root, toc bool) contract.Request {
	t.Helper()
	s := contract.Selection{Mode: "all"}
	if paths != nil {
		s = contract.Selection{Mode: "include", Paths: paths}
	}
	r, err := (contract.Request{SchemaVersion: 1, PublicationID: "starter-book", ProofID: name, Root: "/book", Language: "en", Order: "navigation", IncludeRootContent: root, Selection: s, PageTemplate: "book-a5", ChapterNumbers: "authored", TOC: toc, OmittedReferences: "website"}).WithRevision("p3-fixture")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestRealOINKAssembly runs only when three explicit read-only input paths are
// provided. Every Hugo source, output, cache, lock and mutation is disposable.
func TestRealOINKAssembly(t *testing.T) {
	exe, source, theme := os.Getenv("TYSE_P3_HUGO"), os.Getenv("TYSE_P3_SITE"), os.Getenv("TYSE_P3_OINK")
	if exe == "" || source == "" || theme == "" {
		t.Skip("set TYSE_P3_HUGO, TYSE_P3_SITE, TYSE_P3_OINK for real fixture builds")
	}
	for _, p := range []string{exe, source, theme} {
		if !filepath.IsAbs(p) {
			t.Fatal("absolute fixture paths required")
		}
	}
	root := t.TempDir()
	site := filepath.Join(root, "site")
	upstream := filepath.Join(root, "oink")
	copyTree(t, source, site, true)
	copyTree(t, theme, upstream, false)
	p := loadPackage(t)
	binding, err := p.BindUpstream(upstream, "0.170.1", "github.com/pgsty/oink", "v1.7.0")
	if err != nil {
		t.Fatal(err)
	}
	var claims []string
	for _, component := range []string{"layouts", "static"} {
		_ = filepath.WalkDir(filepath.Join(site, component), func(name string, e fs.DirEntry, err error) error {
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				t.Fatal(err)
			}
			if !e.IsDir() {
				rel, _ := filepath.Rel(site, name)
				claims = append(claims, filepath.ToSlash(rel))
			}
			return nil
		})
	}
	if err := p.CheckProjectClaims(claims); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"tmp", "gocache", "gopath", "gomodcache", "cache"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + filepath.Join(root, "tmp"), "GOCACHE=" + filepath.Join(root, "gocache"), "GOPATH=" + filepath.Join(root, "gopath"), "GOMODCACHE=" + filepath.Join(root, "gomodcache"), "GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "HUGO_MODULE_WORKSPACE=off", "HUGO_MODULE_PROXY=off", "HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> " + upstream, "TZ=UTC"}
	runner := hugo.ProcessRunner{Timeout: 120 * time.Second, MaxStdout: 1 << 20, MaxStderr: 1 << 20}
	version := runner.Run(context.Background(), hugo.Command{Executable: exe, Dir: site, Env: env, Args: []string{"version"}})
	if !version.Success() || (!bytes.HasPrefix(version.Stdout(), []byte("hugo v0.170.1+")) && !bytes.HasPrefix(version.Stdout(), []byte("hugo v0.170.1 "))) {
		t.Fatal("unqualified fixture Hugo version", string(version.Stdout()))
	}
	run := func(name, overlay string) (string, hugo.ProcessResult) {
		dst := filepath.Join(root, "outputs", name)
		configs := "hugo.yaml"
		if overlay != "" {
			configs += "," + overlay
		}
		result := runner.Run(context.Background(), hugo.Command{Executable: exe, Dir: site, Env: env, Args: []string{"--source", site, "--config", configs, "--configDir", "config", "--environment", "development", "--baseURL", "https://example.test/manual/", "--clock", "2026-12-03T12:00:00Z", "--enableGitInfo=false", "--cacheDir", filepath.Join(root, "cache"), "--destination", dst}})
		if !result.Success() {
			t.Logf("%s: %s\n%s\n%s", name, result.Summary.Status, result.Stdout(), result.Stderr())
		}
		return dst, result
	}
	base, process := run("baseline", "")
	if !process.Success() {
		t.Fatal("baseline Hugo build failed")
	}
	baseline, err := inventory(base, false)
	if err != nil {
		t.Fatal(err)
	}
	makeOverlay := func(name string, req any) string {
		// Fixture-only composition. This is not a production overlay planner.
		mounts := []Mount{{"layouts", "layouts"}, {"static", "static"}}
		mounts = append(mounts, p.AdditionalMounts(binding)...)
		config := map[string]any{"module": map[string]any{"mounts": mounts}, "outputFormats": p.Descriptor().Formats, "outputs": map[string]any{"home": []string{"HTML", "RSS", "markdown", "LLMS", "tyse", "tysemanifest"}}, "params": map[string]any{"tyse": map[string]any{"request": req}}}
		b, _ := json.Marshal(config)
		name = filepath.Join(root, "overlays", name+".json")
		write(t, name, b)
		return name
	}
	eligible := []string{"/book/01-preview", "/book/02-structure", "/book/03-customize", "/book/04-deploy"}
	chapterSource := string(read(t, filepath.Join(site, "content/book/02-structure.md")))
	// Hugo's code-hook Inner omits the final fence-adjacent newline.
	code := strings.TrimSuffix(strings.Split(strings.Split(chapterSource, "```text\n")[1], "```")[0], "\n")
	for _, tc := range []struct {
		name      string
		paths     []string
		root, toc bool
		want      []string
	}{
		{"chapter-2", []string{eligible[1]}, false, true, []string{eligible[1]}},
		{"all", nil, true, true, append([]string{"/book"}, eligible...)},
		{"two", []string{eligible[2], eligible[1]}, false, true, []string{eligible[1], eligible[2]}},
		{"without-toc", []string{eligible[1]}, false, false, []string{eligible[1]}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := request(t, tc.name, tc.paths, tc.root, tc.toc)
			out, process := run(tc.name, makeOverlay(tc.name, req))
			if !process.Success() {
				t.Fatal("assembly Hugo build failed")
			}
			var m contract.Manifest
			if err := contract.DecodeStrict(read(t, filepath.Join(out, "_tyse/manifest.json")), &m); err != nil {
				t.Fatal(err)
			}
			if err := m.ValidateShape(); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(m.Request, req) || !reflect.DeepEqual(m.Resolution.EligiblePaths, eligible) {
				t.Fatalf("request/eligible sequence differs: %+v", m)
			}
			paths := []string{}
			for _, member := range m.Members {
				paths = append(paths, member.Path)
				if member.Path == eligible[1] && (member.Title != "Understand the Structure" || member.Number != "2") {
					t.Fatal("chapter-2 metadata changed")
				}
				if member.Path == eligible[2] && member.Number != "3" {
					t.Fatal("renumbered chapter 3")
				}
			}
			if !reflect.DeepEqual(paths, tc.want) {
				t.Fatalf("members %v want %v", paths, tc.want)
			}
			if m.HTML != "/manual/_tyse/document.html" || !reflect.DeepEqual(m.Styles, []string{"/manual/tyse/print.css"}) {
				t.Fatal("base-prefix URL mapping failed")
			}
			raw := read(t, filepath.Join(out, "_tyse/document.html"))
			normalized, err := assembly.NormalizeMembers(raw, m, "https://example.test/manual/")
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(root, "normalized", tc.name+".html"), normalized.HTML)
			doc, err := html.Parse(bytes.NewReader(normalized.HTML))
			if err != nil {
				t.Fatal(err)
			}
			var gotCode bool
			ids := map[string]bool{}
			tocLists, tocLinks, rootLists := 0, 0, 0
			var contentsHrefs []string
			visit(doc, func(n *html.Node) {
				ids[attribute(n, "id")] = true
				if n.Data == "code" && nodeText(n) == code {
					gotCode = true
				}
				if attribute(n, "data-tyse-toc") == "true" {
					tocLists++
					visit(n, func(a *html.Node) {
						if a.Data == "a" {
							tocLinks++
							contentsHrefs = append(contentsHrefs, attribute(a, "href"))
						}
					})
				}
				if strings.Contains(attribute(n, "class"), "book-toc") {
					rootLists++
				}
			})
			if !gotCode {
				t.Fatal("directory listing code text changed")
			}
			anchor, _ := contract.Anchor("en", eligible[1])
			for _, id := range []string{"map", "navigation", "translations"} {
				if !ids[anchor+"--"+id] {
					t.Fatal("missing normalized heading", id)
				}
			}
			wantToc, wantLinks := 0, 0
			if tc.toc {
				wantToc = 1
				wantLinks = len(tc.want)
			}
			if tocLists != wantToc || tocLinks != wantLinks || rootLists != 0 {
				t.Fatalf("contents lists=%d links=%d authored=%d", tocLists, tocLinks, rootLists)
			}
			if tc.toc {
				for i, member := range m.Members {
					if contentsHrefs[i] != "#"+member.Anchor {
						t.Fatal("contents link order/target differs")
					}
				}
			}
			bodies := map[string]string{"/book": "This short book explains the starter itself.", eligible[0]: "OINK Starter is a Hugo Module site.", eligible[1]: "The starter keeps each responsibility in one obvious place.", eligible[2]: "Most projects need only content changes and two configuration edits.", eligible[3]: "The generated public/ directory is a static site."}
			allText := nodeText(doc)
			for memberPath, phrase := range bodies {
				selected := false
				for _, p := range tc.want {
					if p == memberPath {
						selected = true
					}
				}
				if strings.Contains(allText, phrase) != selected {
					t.Fatalf("unexpected body inclusion for %s", memberPath)
				}
			}
			if !tc.root && strings.Contains(nodeText(doc), "This short book explains the starter itself.") {
				t.Fatal("root body included")
			}
			if !bytes.Equal(read(t, filepath.Join(out, "tyse/print.css")), read(t, filepath.Join(p.Root(), "static/tyse/print.css"))) {
				t.Fatal("package CSS differs")
			}
			current, err := inventory(out, false)
			if err != nil {
				t.Fatal(err)
			}
			for name, hash := range baseline {
				if current[name] != hash {
					t.Fatalf("ordinary website changed: %s", name)
				}
			}
			t.Logf("members=%d toc_links=%d ordinary_files_unchanged=%d raw=%s normalized=%s", len(m.Members), tocLinks, len(baseline), normalized.RawDigest, normalized.Digest)
		})
	}
	for _, path := range []string{"/book/absent", "/book", "/docs"} {
		name := strings.ReplaceAll(path, "/", "-")
		_, process := run(name, makeOverlay(name, request(t, "invalid", []string{path}, false, true)))
		if process.Success() || !bytes.Contains(append(process.Stdout(), process.Stderr()...), []byte("TYSE selection: ineligible")) {
			t.Fatal("ineligible selection did not fail", path)
		}
	}
	for _, kind := range []string{"duplicate", "missing-bool", "string-bool", "string-schema", "bad-revision", "unknown-field"} {
		valid := request(t, "invalid", []string{eligible[1]}, false, true)
		data, _ := json.Marshal(valid)
		var req map[string]any
		_ = json.Unmarshal(data, &req)
		switch kind {
		case "duplicate":
			req["selection"] = map[string]any{"mode": "include", "paths": []string{eligible[1], eligible[1]}}
		case "missing-bool":
			delete(req, "toc")
		case "string-bool":
			req["include_root_content"] = "false"
		case "string-schema":
			req["schema_version"] = "1"
		case "bad-revision":
			req["config_revision"] = "invalid"
		case "unknown-field":
			req["unknown"] = true
		}
		_, process := run(kind, makeOverlay(kind, req))
		if process.Success() || !bytes.Contains(append(process.Stdout(), process.Stderr()...), []byte("TYSE request:")) {
			t.Fatal("malformed request accepted", kind)
		}
	}
	// no_print and draft exclusions must come from the actual Hugo/OINK set.
	for _, flag := range []string{"no_print", "draft"} {
		name := filepath.Join(site, "content/book/02-structure.md")
		write(t, name, []byte(strings.Replace(chapterSource, "---\n", "---\n"+flag+": true\n", 1)))
		_, process := run(flag, makeOverlay(flag, request(t, "invalid", []string{eligible[1]}, false, true)))
		if process.Success() || !bytes.Contains(append(process.Stdout(), process.Stderr()...), []byte("TYSE selection: ineligible")) {
			t.Fatal("excluded member accepted", flag)
		}
		write(t, name, []byte(chapterSource))
	}
	// Package binding is not merely the declared version string.
	write(t, filepath.Join(upstream, "layouts/_shortcodes/book-toc.html"), []byte("changed"))
	if _, err := p.BindUpstream(upstream, "0.170.1", "github.com/pgsty/oink", "v1.7.0"); err == nil {
		t.Fatal("upstream drift accepted")
	}
	t.Logf("package=%s upstream=%s baseline_files=%d", p.Digest(), binding.Digest, len(baseline))
}
