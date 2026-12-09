package printdesign

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/process"
)

// TestRealDesignRendering is opt-in. The small project builder below is fixture
// plumbing, not P11 preparation or P12 rendering/publication implementation.
func TestRealDesignRendering(t *testing.T) {
	keys := []string{"TYSE_P9_TYSE", "TYSE_P9_FONTFIND", "TYSE_P9_BODY_FONT", "TYSE_P9_CODE_FONT", "TYSE_P9_QPDF"}
	for _, k := range keys {
		if os.Getenv(k) == "" {
			t.Skip("set all TYSE_P9 tool/font variables to run disposable PDF controls")
		}
	}
	root := t.TempDir()
	designs := fixtures(t)
	base := resolve(t, reference(t, designs, "book-a5"))
	derived := resolve(t, reference(t, designs, "my-book"))
	run := func(t *testing.T, exe string, args ...string) []byte {
		t.Helper()
		r := (process.ProcessRunner{Timeout: 45 * time.Second, MaxStdout: 8 << 20}).Run(context.Background(), process.Command{Executable: exe, Dir: root, Env: []string{}, Args: args})
		if !r.Success() {
			t.Fatalf("fixture process failed: %s: %s", r, string(r.Stderr()))
		}
		return r.Stdout()
	}
	materialize := func(t *testing.T, s *Snapshot, dir string) Binding {
		t.Helper()
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		r, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		b, err := s.Materialize(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	baseBinding := materialize(t, base, filepath.Join(root, "base design"))
	for _, spec := range []struct{ name, key string }{{"body.ttf", "TYSE_P9_BODY_FONT"}, {"code.ttf", "TYSE_P9_CODE_FONT"}} {
		write(t, filepath.Join(root, spec.name), read(t, os.Getenv(spec.key)))
	}
	catalog := fmt.Sprintf("fontfind-fontconfig-v1\n%s\tGentium Plus\t80\t0\t0\tFalse\n%s\tInconsolata\t80\t0\t0\tFalse\n", filepath.Join(root, "body.ttf"), filepath.Join(root, "code.ttf"))
	write(t, filepath.Join(root, "catalog.txt"), []byte(catalog))
	collected := filepath.Join(root, "collected")
	report := run(t, os.Getenv("TYSE_P9_FONTFIND"), "collect", "--requirements", baseBinding.Requirements, "--catalog", "fontconfig:"+filepath.Join(root, "catalog.txt"), "--output", collected, "--json")
	for _, n := range []string{"body.ttf", "code.ttf", "catalog.txt"} {
		if err := os.Remove(filepath.Join(root, n)); err != nil {
			t.Fatal(err)
		}
	}
	// Sources are editable only in this copied fixture tree.
	newDerived := func(name string, parent Reference, css string, settings map[string]float64, template string) *Snapshot {
		t.Helper()
		parent.File = "../" + parent.Name + "/design.json"
		d := Definition{SchemaVersion: 1, Name: name, Profile: contract.PreProfileV1, Base: &parent, Settings: settings, Files: map[string]contract.ContentDigest{}}
		if css != "" {
			d.ContentStyles = []string{"extra.css"}
			d.Files["extra.css"] = contract.DigestBytes([]byte(css))
			write(t, filepath.Join(designs, name, "extra.css"), []byte(css))
		}
		if template != "" {
			d.Template = "pages.html"
			d.Files["pages.html"] = contract.DigestBytes([]byte(template))
			write(t, filepath.Join(designs, name, "pages.html"), []byte(template))
		}
		b, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(designs, name, "design.json"), b)
		return resolve(t, reference(t, designs, name))
	}
	compact := newDerived("compact", reference(t, designs, "my-book"), "main > section {break-before:auto}", nil, "")
	newDerived("cascade-base", reference(t, designs, "book-a5"), "p {color:#0000ff} #specific {color:#0000ff}", nil, "")
	cascade := newDerived("cascade", reference(t, designs, "cascade-base"), "p {color:#ff0000} p.force {color:#ff0000!important}", nil, "")
	replacement := newDerived("replacement", reference(t, designs, "book-a5"), "", map[string]float64{"width": 400, "height": 300}, `<!doctype html><html><body><template id="replacement" data-type="page"><div class="tyse-page"><div class="tyse-main"></div></div></template></body></html>`)
	// An explicit-path design captures both font resources and rebases them for
	// collection after its entire editable source directory has disappeared.
	portable := Definition{SchemaVersion: 1, Name: "portable-fonts", Profile: contract.PreProfileV1,
		Base:         &Reference{Name: "book-a5", File: "../book-a5/design.json", Revision: reference(t, designs, "book-a5").Revision},
		Requirements: "settings/requirements.yaml", Files: map[string]contract.ContentDigest{}}
	inputs := map[string][]byte{
		"resources/body.ttf":         read(t, os.Getenv("TYSE_P9_BODY_FONT")),
		"resources/code.ttf":         read(t, os.Getenv("TYSE_P9_CODE_FONT")),
		"settings/requirements.yaml": []byte("default: {path: ../resources/body.ttf}\nrules:\n  - family: monospace\n    path: ../resources/code.ttf\n"),
	}
	for n, b := range inputs {
		write(t, filepath.Join(designs, "portable-fonts", n), b)
		portable.Files[n] = contract.DigestBytes(b)
	}
	definition, err := json.Marshal(portable)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(designs, "portable-fonts", "design.json"), definition)
	portableSnapshot := resolve(t, reference(t, designs, "portable-fonts"))
	if err := os.RemoveAll(designs); err != nil {
		t.Fatal(err)
	} // only disposable originals
	portableBinding := materialize(t, portableSnapshot, filepath.Join(root, "portable font design"))
	portableOutput := filepath.Join(root, "portable collected fonts")
	run(t, os.Getenv("TYSE_P9_FONTFIND"), "collect", "--requirements", portableBinding.Requirements, "--output", portableOutput, "--json")
	if !bytes.Equal(read(t, filepath.Join(portableOutput, "fonts.yaml")), read(t, filepath.Join(collected, "fonts.yaml"))) {
		t.Fatal("captured path requirements changed the selected fonts")
	}
	control := []byte(`<html><body><p>Front matter.</p><main><section><p>First article.</p></section><section><p>Second article.</p></section></main></body></html>`)
	chapter := read(t, "../../doc/qualification/p7-pre/chapter-prepared.html")
	type result struct {
		Name          string `json:"name"`
		Pages         int    `json:"pages"`
		Width, Height float64
		Digest        contract.ContentDigest `json:"sha256"`
		Design        contract.ContentDigest `json:"design"`
	}
	results := []result{}
	keep := os.Getenv("TYSE_P9_OUTPUT")
	if keep != "" {
		if !filepath.IsAbs(keep) {
			t.Fatal("absolute TYSE_P9_OUTPUT required")
		}
		if err := os.Mkdir(keep, 0700); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(keep, "fontfind-report.json"), report)
	}
	var basePDF []byte
	for _, tc := range []struct {
		name  string
		s     *Snapshot
		html  []byte
		pages int
	}{
		{"base-chapter", base, chapter, 2},
		{"derived-chapter", derived, chapter, 2},
		{"base-control", base, control, 3},
		{"derived-control", derived, control, 3},
		{"compact-control", compact, control, 1},
		{"cascade", cascade, []byte(`<html><body><p>A</p><p id="specific">B</p><p style="color:#008000">C</p><p class="force" style="color:#008000">D</p></body></html>`), 1},
		{"replacement", replacement, []byte(`<html><body><p>Replacement scaffold.</p></body></html>`), 1},
		{"relocated-chapter", base, chapter, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := materialize(t, tc.s, filepath.Join(root, tc.name+" design"))
			project := filepath.Join(root, tc.name+" project")
			if err := os.CopyFS(project, os.DirFS(collected)); err != nil {
				t.Fatal(err)
			}
			files := map[string][]byte{"document.html": tc.html, "manifest.json": []byte(`{"purpose":"P9 disposable consumer fixture"}`)}
			styles := []string{}
			for i, p := range b.ContentStyles {
				n := fmt.Sprintf("styles/%02d.css", i)
				files[n] = read(t, p)
				styles = append(styles, n)
			}
			err := filepath.WalkDir(project, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if !d.IsDir() {
					n, err := filepath.Rel(project, p)
					if err != nil {
						return err
					}
					files[filepath.ToSlash(n)] = read(t, p)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			inv, err := contract.Inventory(files)
			if err != nil {
				t.Fatal(err)
			}
			desc := contract.PreparedProject{SchemaVersion: 1, Generation: "p9-control", HTML: "document.html", Manifest: "manifest.json", Fonts: "fonts.yaml", Styles: styles, Files: inv}
			if err := desc.Validate(files); err != nil {
				t.Fatal(err)
			}
			for n, data := range files {
				write(t, filepath.Join(project, n), data)
			}
			raw, err := json.Marshal(desc)
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(project, "tyse-project.json"), raw)
			pdf := filepath.Join(root, tc.name+".pdf")
			args := append([]string{"--publication", project}, b.TemplateArgs()...)
			args = append(args, "--output", pdf)
			run(t, os.Getenv("TYSE_P9_TYSE"), args...)
			run(t, os.Getenv("TYSE_P9_QPDF"), "--check", pdf)
			pages, err := strconv.Atoi(strings.TrimSpace(string(run(t, os.Getenv("TYSE_P9_QPDF"), "--show-npages", pdf))))
			if err != nil || pages != tc.pages {
				t.Fatalf("pages=%d want %d: %v", pages, tc.pages, err)
			}
			qdf := filepath.Join(root, tc.name+".qdf")
			run(t, os.Getenv("TYSE_P9_QPDF"), "--qdf", "--object-streams=disable", "--stream-data=uncompress", pdf, qdf)
			q := read(t, qdf)
			m := regexp.MustCompile(`/MediaBox\s*\[\s*0\s+0\s+([0-9.]+)\s+([0-9.]+)\s*\]`).FindSubmatch(q)
			if len(m) != 3 {
				t.Fatal("missing page geometry")
			}
			w, _ := strconv.ParseFloat(string(m[1]), 64)
			h, _ := strconv.ParseFloat(string(m[2]), 64)
			settings := tc.s.Evidence().Settings
			if math.Abs(w-settings["width"]*.75) > .002 || math.Abs(h-settings["height"]*.75) > .002 {
				t.Fatalf("geometry=%g x %g", w, h)
			}
			if tc.name == "cascade" {
				assertGlyphColors(t, q)
			}
			data := read(t, pdf)
			if tc.name == "base-chapter" {
				basePDF = data
			}
			if tc.name == "relocated-chapter" && !bytes.Equal(data, basePDF) {
				t.Fatal("relocated captured design changed PDF")
			}
			results = append(results, result{tc.name, pages, w, h, contract.DigestBytes(data), tc.s.Revision()})
			if keep != "" {
				write(t, filepath.Join(keep, tc.name+".pdf"), data)
				write(t, filepath.Join(keep, tc.name+"-resolved.json"), tc.s.Files()["resolved.json"])
			}
			t.Logf("%d pages, %.3f x %.3f pt, retained design %s", pages, w, h, tc.s.Revision())
		})
	}
	if keep != "" {
		b, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(keep, "renders.json"), b)
	}
}

// Inspect qpdf-decoded PDF operations, rather than assuming CSS file order wins.
// This controlled fixture contains one glyph per paragraph and no other text.
func assertGlyphColors(t *testing.T, qdf []byte) {
	t.Helper()
	// Restrict inspection to qpdf's decoded page streams; embedded font bytes
	// can happen to contain operator-like byte sequences too.
	streams := regexp.MustCompile(`(?s)%% Contents for page [0-9]+\n.*?\nstream\n(.*?)\nendstream`).FindAllSubmatch(qdf, -1)
	if len(streams) != 1 {
		t.Fatalf("expected one decoded page stream, got %d", len(streams))
	}
	ops := regexp.MustCompile(`([0-9.]+)\s+([0-9.]+)\s+([0-9.]+)\s+rg|\bTj\b`).FindAllSubmatch(streams[0][1], -1)
	var color [3]float64
	var colors [][3]float64
	for _, op := range ops {
		if string(op[0]) == "Tj" {
			colors = append(colors, color)
		} else {
			for i := range color {
				color[i], _ = strconv.ParseFloat(string(op[i+1]), 64)
			}
		}
	}
	want := [][3]float64{{1, 0, 0}, {0, 0, 1}, {0, 128.0 / 255, 0}, {1, 0, 0}}
	if len(colors) != len(want) {
		t.Fatalf("glyph colors: %v", colors)
	}
	for i := range want {
		for j := range want[i] {
			if math.Abs(colors[i][j]-want[i][j]) > .001 {
				t.Fatalf("cascade colors=%v want=%v", colors, want)
			}
		}
	}
}
