package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func put(t *testing.T, name string, b []byte) {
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
func copyInput(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, name)
		if err != nil {
			return err
		}
		first := strings.Split(filepath.ToSlash(rel), "/")[0]
		if first == ".git" || first == "public" || first == ".hugo_build.lock" {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0700)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("nonregular fixture input")
		}
		put(t, filepath.Join(dst, rel), read(t, name))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	root, site, theme, pkg, work, settings string
	env                                    []string
	options                                hugo.Options
}

func realFixture(t *testing.T) fixture {
	t.Helper()
	exe, site, theme := os.Getenv("TYSE_P5_HUGO"), os.Getenv("TYSE_P5_SITE"), os.Getenv("TYSE_P5_OINK")
	if exe == "" || site == "" || theme == "" {
		t.Skip("set TYSE_P5_HUGO, TYSE_P5_SITE and TYSE_P5_OINK for disposable assembly tests")
	}
	for _, p := range []string{exe, site, theme} {
		if !filepath.IsAbs(p) {
			t.Fatal("absolute fixture paths required")
		}
	}
	f := fixture{root: t.TempDir()}
	f.site = filepath.Join(f.root, "site")
	f.theme = filepath.Join(f.root, "oink")
	f.pkg = filepath.Join(f.root, "integration")
	f.work = filepath.Join(f.root, "work")
	f.settings = filepath.Join(f.root, "adapter.yaml")
	copyInput(t, site, f.site)
	copyInput(t, theme, f.theme)
	copyInput(t, filepath.Join("..", "..", "integration", "oink"), f.pkg)
	for _, dir := range []string{"tmp", "gocache", "gopath", "gomodcache"} {
		if err := os.MkdirAll(filepath.Join(f.root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	f.env = []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + filepath.Join(f.root, "tmp"), "GOCACHE=" + filepath.Join(f.root, "gocache"), "GOPATH=" + filepath.Join(f.root, "gopath"), "GOMODCACHE=" + filepath.Join(f.root, "gomodcache"), "GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "HUGO_MODULE_WORKSPACE=off", "HUGO_MODULE_PROXY=off", "HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> " + f.theme, "TZ=UTC"}
	base := filepath.Join(f.root, "execution.json")
	put(t, base, encoded(map[string]any{"enableGitInfo": false, "resourceDir": filepath.Join(f.work, "cache", "hugo-resources")}))
	paths := []string{"/book/02-structure"}
	no := false
	d, err := project.New(f.settings, project.Settings{Hugo: project.Hugo{Source: f.site, Executable: exe, ConfigFiles: []string{"hugo.yaml", base}, Environment: "development"}, WorkDir: f.work, IntegrationDir: f.pkg, Publications: map[string]project.Publication{"starter-book": {Root: "/book", Language: "en", PageTemplate: "book-a5"}}, Proofs: map[string]project.Proof{"chapter-2": {Publication: "starter-book", Include: &paths, IncludeRootContent: &no}}, Active: project.Active{Proof: "chapter-2"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Save(); err != nil {
		t.Fatal(err)
	}
	f.options = hugo.Options{Clock: "2026-12-04T12:00:00Z", BaseURL: "https://example.test/manual/"}
	return f
}
func makePlan(t *testing.T, f fixture) *plan.Plan {
	t.Helper()
	p, err := (plan.Service{}).Create(context.Background(), f.settings, f.env, f.options)
	if err != nil {
		t.Fatalf("planning: %+v %v", p, err)
	}
	return p
}
func run(t *testing.T, f fixture, p *plan.Plan) Outcome {
	t.Helper()
	out, err := (Assembler{}).Assemble(context.Background(), f.settings, f.env, p.ID)
	if err != nil {
		b, _ := os.ReadFile(filepath.Join(f.work, "builds", string(out.Generation), "stderr.log"))
		probes, _ := os.ReadFile(filepath.Join(f.work, "builds", string(out.Generation), "private-probes.json"))
		var records []hugo.ProbeEvidence
		_ = json.Unmarshal(probes, &records)
		for _, p := range records {
			if p.Process.Status != "succeeded" {
				t.Logf("probe %s: %s %s", p.Name, p.Stderr, p.Error)
			}
		}
		t.Fatalf("assembly: %+v %v\nstderr=%s", out, err, b)
	}
	return out
}
func currentBytes(t *testing.T, f fixture) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.work, "state", CurrentAssembly+".json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func edit(t *testing.T, f fixture, e project.ProofEdit) {
	t.Helper()
	d, err := project.Load(f.settings)
	if err != nil {
		t.Fatal(err)
	}
	d, err = d.EditProof("chapter-2", e)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Save(); err != nil {
		t.Fatal(err)
	}
}

type runnerFunc func(context.Context, hugo.Command) hugo.ProcessResult

func (fn runnerFunc) Run(ctx context.Context, c hugo.Command) hugo.ProcessResult { return fn(ctx, c) }
func isBuild(c hugo.Command) bool {
	return len(c.Args) > 1 && c.Args[0] == "build" && c.Args[1] != "--help"
}
func destination(c hugo.Command) string {
	for i, a := range c.Args {
		if a == "--destination" && i+1 < len(c.Args) {
			return c.Args[i+1]
		}
	}
	return ""
}

func TestRealChapterAndControlAssemblies(t *testing.T) {
	f := realFixture(t)
	p := makePlan(t, f)
	first := run(t, f, p)
	if !first.Promoted || first.Status != "validated" || len(first.Result.Manifest.Members) != 1 || first.Result.Manifest.Members[0].Number != "2" {
		t.Fatalf("wrong chapter result: %+v", first)
	}
	store, err := workspace.OpenExisting(f.work, f.settings)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	files, err := store.Read(first.Artifact)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 6 {
		t.Fatalf("unexpected artifact inventory: %v", len(files))
	}
	entry := files["publication/_tyse/document.html"]
	if !bytes.Contains(entry, []byte("Understand the Structure")) || !bytes.Contains(entry, []byte("--map")) || !bytes.Contains(entry, []byte("<pre><code")) {
		t.Fatal("chapter content/normalization missing")
	}
	if err := os.RemoveAll(first.Result.Launch.Destination); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(first.Artifact); err != nil {
		t.Fatal("retained package depends on raw build", err)
	}
	for _, control := range []string{"all", "two", "no-toc", "chapter"} {
		t.Run(control, func(t *testing.T) {
			no, yes := false, true
			rootYes, rootNo := project.RootContent("include"), project.RootContent("omit")
			two, one := []string{"/book/03-customize", "/book/02-structure"}, []string{"/book/02-structure"}
			switch control {
			case "all":
				edit(t, f, project.ProofEdit{All: true, RootContent: &rootYes, TOC: &yes})
			case "two":
				edit(t, f, project.ProofEdit{Include: &two, RootContent: &rootNo, TOC: &yes})
			case "no-toc":
				edit(t, f, project.ProofEdit{Include: &one, TOC: &no})
			case "chapter":
				edit(t, f, project.ProofEdit{TOC: &yes})
			}
			p := makePlan(t, f)
			out := run(t, f, p)
			count := 1
			if control == "all" {
				count = 5
			}
			if control == "two" {
				count = 2
			}
			if !out.Promoted || len(out.Result.Manifest.Members) != count || out.Result.Launch.Destination == first.Result.Launch.Destination {
				t.Fatal("selection or generation reused")
			}
			if control == "two" && (out.Result.Manifest.Members[0].Number != "2" || out.Result.Manifest.Members[1].Number != "3") {
				t.Fatal("authored numbers lost")
			}
		})
	}
}

func TestRealZeroExitDoesNotBypassValidation(t *testing.T) {
	f := realFixture(t)
	p := makePlan(t, f)
	run(t, f, p)
	good := currentBytes(t, f)
	for _, kind := range []string{"missing-manifest", "malformed", "wrong-request", "extra-member", "wrong-heading", "wrong-toc", "missing-css", "changed-css", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			runner := runnerFunc(func(ctx context.Context, c hugo.Command) hugo.ProcessResult {
				r := (hugo.ProcessRunner{}).Run(ctx, c)
				if isBuild(c) && r.Success() {
					dest := destination(c)
					manifest := filepath.Join(dest, "_tyse", "manifest.json")
					html := filepath.Join(dest, "_tyse", "document.html")
					css := filepath.Join(dest, "tyse", "print.css")
					switch kind {
					case "missing-manifest":
						if err := os.Remove(manifest); err != nil {
							t.Fatal(err)
						}
					case "malformed":
						put(t, manifest, []byte("{"))
					case "wrong-request", "extra-member":
						var m contract.Manifest
						_ = json.Unmarshal(read(t, manifest), &m)
						if kind == "wrong-request" {
							m.Request.TOC = false
						} else {
							m.Members = append(m.Members, m.Members[0])
						}
						put(t, manifest, encoded(m))
					case "wrong-heading":
						put(t, html, bytes.Replace(read(t, html), []byte("2. Understand the Structure</h1>"), []byte("9. Wrong</h1>"), 1))
					case "wrong-toc":
						put(t, html, bytes.Replace(read(t, html), []byte(`href="#tyse-`), []byte(`href="#wrong-`), 1))
					case "missing-css":
						if err := os.Remove(css); err != nil {
							t.Fatal(err)
						}
					case "changed-css":
						put(t, css, []byte("body{color:red}"))
					case "symlink":
						if err := os.Remove(css); err != nil {
							t.Fatal(err)
						}
						if err := os.Symlink(filepath.Join(f.pkg, "static/tyse/print.css"), css); err != nil {
							t.Fatal(err)
						}
					}
				}
				return r
			})
			out, err := (Assembler{Runner: runner}).Assemble(context.Background(), f.settings, f.env, p.ID)
			if err == nil || out.Promoted || !bytes.Equal(good, currentBytes(t, f)) {
				t.Fatalf("bad output promoted: %+v %v", out, err)
			}
		})
	}
}

func TestRealSupersededAssemblyCannotReplaceNewerFailedRun(t *testing.T) {
	f := realFixture(t)
	p := makePlan(t, f)
	run(t, f, p)
	good := currentBytes(t, f)
	runner := runnerFunc(func(ctx context.Context, c hugo.Command) hugo.ProcessResult {
		r := (hugo.ProcessRunner{}).Run(ctx, c)
		if isBuild(c) && r.Success() {
			failed := runnerFunc(func(ctx context.Context, c hugo.Command) hugo.ProcessResult {
				if isBuild(c) {
					return hugo.ProcessResult{Summary: hugo.ProcessSummary{Status: "failed"}}
				}
				return (hugo.ProcessRunner{}).Run(ctx, c)
			})
			out, err := (Assembler{Runner: failed}).Assemble(ctx, f.settings, f.env, p.ID)
			if err == nil || out.Promoted {
				t.Fatal("newer failure accepted")
			}
		}
		return r
	})
	out, err := (Assembler{Runner: runner}).Assemble(context.Background(), f.settings, f.env, p.ID)
	if err != nil || !out.Superseded || out.Promoted || out.Status != "validated" || !bytes.Equal(good, currentBytes(t, f)) {
		t.Fatalf("superseded run replaced current: %+v %v", out, err)
	}
}

func TestRealSourceDriftAndCancellationPreventPromotion(t *testing.T) {
	for _, kind := range []string{"content", "settings", "package", "cancelled", "timed-out", "failed"} {
		t.Run(kind, func(t *testing.T) {
			f := realFixture(t)
			p := makePlan(t, f)
			run(t, f, p)
			good := currentBytes(t, f)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runner := runnerFunc(func(ctx context.Context, c hugo.Command) hugo.ProcessResult {
				r := (hugo.ProcessRunner{}).Run(ctx, c)
				if isBuild(c) && r.Success() {
					switch kind {
					case "content":
						name := filepath.Join(f.site, "content/book/02-structure.md")
						put(t, name, append(read(t, name), []byte("\nChanged during build.\n")...))
					case "settings":
						edit(t, f, project.ProofEdit{All: true})
					case "package":
						put(t, filepath.Join(f.pkg, "static/tyse/print.css"), []byte("changed"))
					case "cancelled":
						cancel()
					case "timed-out":
						return hugo.ProcessResult{Summary: hugo.ProcessSummary{Status: "timed_out"}}
					case "failed":
						return hugo.ProcessResult{Summary: hugo.ProcessSummary{Status: "failed"}}
					}
				}
				return r
			})
			out, err := (Assembler{Runner: runner}).Assemble(ctx, f.settings, f.env, p.ID)
			if err == nil || out.Promoted || !bytes.Equal(good, currentBytes(t, f)) {
				t.Fatal("failed/stale build promoted", out, err)
			}
			if kind == "content" && !errors.Is(err, ErrInvalidated) {
				t.Fatal("content change unobserved", err)
			}
			if kind == "cancelled" && !errors.Is(err, context.Canceled) {
				t.Fatal("cancellation lost", err)
			}
		})
	}
}
