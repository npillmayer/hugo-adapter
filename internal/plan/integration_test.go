package plan

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/hugo"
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
func copyInput(t *testing.T, source, dest string) {
	t.Helper()
	err := filepath.WalkDir(source, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, p)
		if err != nil {
			return err
		}
		first := strings.Split(filepath.ToSlash(rel), "/")[0]
		if first == ".git" || first == "public" || first == ".hugo_build.lock" {
			if e.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if e.Type()&os.ModeSymlink != 0 {
			return errors.New("symlink in fixture input")
		}
		target := filepath.Join(dest, rel)
		if e.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		if !e.Type().IsRegular() {
			return errors.New("nonregular input")
		}
		put(t, target, read(t, p))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	root, site, theme, pkg, settings, work string
	env                                    []string
	options                                hugo.Options
}

func realFixture(t *testing.T) fixture {
	t.Helper()
	exe, site, theme := os.Getenv("TYSE_P4_HUGO"), os.Getenv("TYSE_P4_SITE"), os.Getenv("TYSE_P4_OINK")
	if exe == "" || site == "" || theme == "" {
		t.Skip("set TYSE_P4_HUGO, TYSE_P4_SITE and TYSE_P4_OINK for disposable real-Hugo planning tests")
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
	paths := []string{"/book/02-structure"}
	no := false
	all := true
	doc, err := project.New(f.settings, project.Settings{Hugo: project.Hugo{Source: f.site, Executable: exe, ConfigFiles: []string{"hugo.yaml"}, Environment: "development"}, WorkDir: f.work, IntegrationDir: f.pkg, Publications: map[string]project.Publication{"starter-book": {Root: "/book", Language: "en", PageTemplate: "book-a5"}}, Proofs: map[string]project.Proof{"chapter-2": {Publication: "starter-book", Include: &paths, IncludeRootContent: &no}, "spare": {Publication: "starter-book", All: &all}}, Active: project.Active{Proof: "chapter-2"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	f.options = hugo.Options{Clock: "2026-12-04T12:00:00Z", BaseURL: "https://example.test/manual/"}
	return f
}
func makePlan(t *testing.T, f fixture) *Plan {
	t.Helper()
	p, err := (Service{}).Create(context.Background(), f.settings, f.env, f.options)
	if err != nil {
		if p != nil {
			t.Logf("state=%s diagnostics=%+v", p.State, p.Diagnostics)
			if data, readErr := os.ReadFile(filepath.Join(f.work, "plans", blockedRef(p.ID).ID, "private-inspections.json")); readErr == nil {
				var e struct {
					Report   hugo.Report          `json:"candidate_report"`
					Evidence hugo.PrivateEvidence `json:"candidate_private"`
				}
				_ = json.Unmarshal(data, &e)
				t.Logf("candidate diagnostics=%+v errors=%v", e.Report.Diagnostics, e.Evidence.Errors)
				if config, ok := e.Evidence.Configs["en"]; ok {
					v, _ := hugo.DecodeConfig(raw(config))
					for _, m := range v.ProjectMounts {
						t.Logf("full mount %s -> %s", str(m, "source"), str(m, "target"))
					}
					if len(e.Evidence.MountGroups) > 0 {
						for _, m := range e.Evidence.MountGroups[0].Mounts {
							t.Logf("stream mount %s -> %s", str(m, "source"), str(m, "target"))
						}
					}
				}
				for _, probe := range e.Evidence.Probes {
					if probe.Process.Status != "succeeded" {
						t.Logf("%s: %s %s", probe.Name, probe.Stdout, probe.Stderr)
					}
				}
			}
		}
		t.Fatal(err)
	}
	if p.State != Verified {
		t.Fatalf("unexpected state %s", p.State)
	}
	return p
}
func edit(t *testing.T, f fixture, fn func(*project.Document) (*project.Document, error)) {
	t.Helper()
	d, err := project.Load(f.settings)
	if err != nil {
		t.Fatal(err)
	}
	d, err = fn(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Save(); err != nil {
		t.Fatal(err)
	}
}
func activeBytes(t *testing.T, f fixture) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.work, "state", "active-plan.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRealPlanApplyLifecycle(t *testing.T) {
	f := realFixture(t)
	s := Service{}
	p := makePlan(t, f)
	if len(activeBytes(t, f)) != 0 {
		t.Fatal("planning applied its candidate")
	}
	if p.Request.Selection.Mode != "include" || p.Request.IncludeRootContent || !same(p.Request.Selection.Paths, []string{"/book/02-structure"}) {
		t.Fatal("wrong proof")
	}
	var home []string
	_ = json.Unmarshal(p.Changes[2].After, &home)
	if !same(home, []string{"html", "rss", "markdown", "llms", "tyse", "tysemanifest"}) {
		t.Fatalf("home outputs %v", home)
	}
	before := read(t, p.Overlay)
	q := makePlan(t, f)
	if q.ID != p.ID || string(before) != string(read(t, q.Overlay)) {
		t.Fatal("repeated planning changed artifacts")
	}
	review, err := s.Apply(context.Background(), f.settings, f.env, p.ID)
	if err != nil || !review.Applied || review.Freshness != "observed-current" {
		t.Fatalf("apply: %+v %v", review, err)
	}
	state := activeBytes(t, f)
	if _, err := s.Apply(context.Background(), f.settings, f.env, p.ID); err != nil {
		t.Fatal(err)
	}
	if string(state) != string(activeBytes(t, f)) {
		t.Fatal("idempotent apply rewrote state")
	}
	q = makePlan(t, f)
	if q.ID != p.ID {
		t.Fatal("applied equivalent plan not reused")
	}
	// An explicitly known prior overlay is removed before base inspection.
	edit(t, f, func(d *project.Document) (*project.Document, error) {
		files := []string{"hugo.yaml", p.Overlay}
		return d.EditSite(project.SiteEdit{ConfigFiles: &files}, filepath.Dir(f.settings))
	})
	q = makePlan(t, f)
	if q.ID != p.ID {
		t.Fatal("known applied overlay contaminated base")
	}
	// Editing an unused proof must not stale a reviewed active intent.
	edit(t, f, func(d *project.Document) (*project.Document, error) {
		toc := false
		return d.EditProof("spare", project.ProofEdit{TOC: &toc})
	})
	if _, err := s.Apply(context.Background(), f.settings, f.env, p.ID); err != nil {
		t.Fatal("unused proof invalidated plan", err)
	}
	edit(t, f, func(d *project.Document) (*project.Document, error) {
		return d.EditProof("chapter-2", project.ProofEdit{All: true})
	})
	state = activeBytes(t, f)
	if _, err := s.Apply(context.Background(), f.settings, f.env, p.ID); !errors.Is(err, ErrStale) {
		t.Fatal("changed proof accepted", err)
	}
	if string(state) != string(activeBytes(t, f)) {
		t.Fatal("stale apply changed active reference")
	}
	allPlan := makePlan(t, f)
	if allPlan.ID == p.ID || allPlan.Request.Selection.Mode != "all" || allPlan.Request.Selection.Paths != nil {
		t.Fatal("stale include paths survived")
	}
	if strings.Contains(string(read(t, allPlan.Overlay)), `"paths"`) {
		t.Fatal("overlay contains old selection paths")
	}
	if _, err := s.Apply(context.Background(), f.settings, f.env, allPlan.ID); err != nil {
		t.Fatal(err)
	}
	r, err := s.Read(f.settings, f.env, allPlan.ID)
	if err != nil || !r.Applied || r.Freshness != "not-checked" {
		t.Fatal("stored review claims freshness", err)
	}
	t.Logf("chapter=%s all=%s outputs=%v", p.ID, allPlan.ID, home)
}

func TestRealPreservedCustomMountsAndBaseAdditions(t *testing.T) {
	f := realFixture(t)
	put(t, filepath.Join(f.site, "site-layouts", "_partials", "unrelated.html"), []byte("unrelated"))
	put(t, filepath.Join(f.site, "public-files", "keep.txt"), []byte("keep"))
	put(t, filepath.Join(f.root, "figures", "image.txt"), []byte("figure"))
	config := read(t, filepath.Join(f.site, "hugo.yaml"))
	config = append(config, []byte("\n  mounts:\n    - {source: site-layouts, target: layouts, disableWatch: true}\n    - {source: public-files, target: static, files: [keep.txt]}\n    - {source: ../figures, target: static/figures, disableWatch: true}\n")...)
	put(t, filepath.Join(f.site, "hugo.yaml"), config)
	p := makePlan(t, f)
	var before, after []hugo.Object
	_ = json.Unmarshal(p.Changes[3].Before, &before)
	_ = json.Unmarshal(p.Changes[3].After, &after)
	if len(after) != len(before)+4 || !same(before, after[:len(before)]) {
		t.Fatal("base mounts not preserved")
	}
	if str(before[0], "source") != "site-layouts" || string(before[0]["disablewatch"]) != "true" || !same(before[1]["files"], raw([]string{"keep.txt"})) {
		t.Fatal("custom options lost")
	}
	for _, m := range after {
		if str(m, "source") == "layouts" || str(m, "source") == "static" {
			t.Fatal("inactive default restored")
		}
	}
	put(t, filepath.Join(f.site, "extra.json"), []byte(`{"outputs":{"home":["HTML","RSS","markdown","LLMS","NAVJSON"]},"params":{"author_addition":true}}`))
	edit(t, f, func(d *project.Document) (*project.Document, error) {
		files := []string{"hugo.yaml", "extra.json"}
		return d.EditSite(project.SiteEdit{ConfigFiles: &files}, filepath.Dir(f.settings))
	})
	q := makePlan(t, f)
	if q.ID == p.ID || !same(q.Changes[2].After, raw([]string{"html", "rss", "markdown", "llms", "navjson", "tyse", "tysemanifest"})) {
		t.Fatal("legitimate base addition lost")
	}
	if _, err := (Service{}).Apply(context.Background(), f.settings, f.env, q.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRealPlanConflicts(t *testing.T) {
	for _, kind := range []string{"format", "namespace", "template", "static", "format-route", "environment", "config-scope", "unknown-managed"} {
		t.Run(kind, func(t *testing.T) {
			f := realFixture(t)
			switch kind {
			case "format":
				put(t, filepath.Join(f.site, "conflict.json"), []byte(`{"outputFormats":{"tyse":{"mediaType":"text/plain"}}}`))
			case "namespace":
				put(t, filepath.Join(f.site, "conflict.json"), []byte(`{"params":{"tyse":{"user_owned":true}}}`))
			case "format-route":
				put(t, filepath.Join(f.site, "conflict.json"), []byte(`{"outputFormats":{"occupied":{"mediaType":"text/html","baseName":"document","path":"_tyse"}}}`))
			case "template":
				put(t, filepath.Join(f.site, "layouts", "_markup", "render-codeblock.html"), []byte("project override"))
			case "static":
				put(t, filepath.Join(f.site, "static", "_tyse", "manifest.json"), []byte("user file"))
			case "environment":
				f.env = append(f.env, "HUGO_PARAMS_TYSE_REQUEST_PROOF_ID=unowned-env-proof")
			case "config-scope":
				put(t, filepath.Join(f.site, "config", "development", "params.json"), []byte(`{"tyse":{"request":{"proof_id":"scope-override"}}}`))
			case "unknown-managed":
				put(t, filepath.Join(f.work, "plans", "unowned", "hugo.tyse.json"), []byte("{}"))
				edit(t, f, func(d *project.Document) (*project.Document, error) {
					files := []string{"hugo.yaml", filepath.Join(f.work, "plans", "unowned", "hugo.tyse.json")}
					return d.EditSite(project.SiteEdit{ConfigFiles: &files}, filepath.Dir(f.settings))
				})
			}
			if kind == "format" || kind == "namespace" || kind == "format-route" {
				edit(t, f, func(d *project.Document) (*project.Document, error) {
					files := []string{"hugo.yaml", "conflict.json"}
					return d.EditSite(project.SiteEdit{ConfigFiles: &files}, filepath.Dir(f.settings))
				})
			}
			p, err := (Service{}).Create(context.Background(), f.settings, f.env, f.options)
			if err == nil {
				t.Fatal("conflict accepted")
			}
			if p != nil && p.State != Blocked {
				t.Fatalf("wrong conflict state: %s %v", p.State, err)
			}
			if len(activeBytes(t, f)) != 0 {
				t.Fatal("conflict applied state")
			}
		})
	}
}

func TestRealStalePlansPreserveActiveReference(t *testing.T) {
	for _, kind := range []string{"package", "project-layout", "upstream", "overlay", "base", "environment", "competing-plan"} {
		t.Run(kind, func(t *testing.T) {
			f := realFixture(t)
			s := Service{}
			p := makePlan(t, f)
			if _, err := s.Apply(context.Background(), f.settings, f.env, p.ID); err != nil {
				t.Fatal(err)
			}
			// Create a distinct reviewed plan against p, but do not apply it yet.
			edit(t, f, func(d *project.Document) (*project.Document, error) {
				toc := false
				return d.EditProof("chapter-2", project.ProofEdit{TOC: &toc})
			})
			q := makePlan(t, f)
			switch kind {
			case "package":
				put(t, filepath.Join(f.pkg, "static/tyse/print.css"), []byte("changed"))
			case "project-layout":
				put(t, filepath.Join(f.site, "layouts", "home.html"), []byte("changed project layout"))
			case "upstream":
				put(t, filepath.Join(f.theme, "README.md"), []byte("changed upstream"))
			case "overlay":
				put(t, q.Overlay, []byte("{}"))
			case "base":
				put(t, filepath.Join(f.site, "hugo.yaml"), append(read(t, filepath.Join(f.site, "hugo.yaml")), []byte("\n# base changed\n")...))
			case "environment":
				f.env = append(f.env, "ADAPTER_TEST_CONTEXT=changed")
			case "competing-plan":
				edit(t, f, func(d *project.Document) (*project.Document, error) {
					return d.EditProof("chapter-2", project.ProofEdit{All: true})
				})
				r := makePlan(t, f)
				if _, err := s.Apply(context.Background(), f.settings, f.env, r.ID); err != nil {
					t.Fatal(err)
				}
			}
			state := activeBytes(t, f)
			if r, err := s.Apply(context.Background(), f.settings, f.env, q.ID); !errors.Is(err, ErrStale) || r.Plan.State != Stale {
				t.Fatal("stale plan not reported", r.Plan.State, err)
			}
			if string(state) != string(activeBytes(t, f)) {
				t.Fatal("stale apply changed reference")
			}
		})
	}
}

func TestExistingWorkspaceDoesNotInitialize(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "absent")
	if store, err := workspace.OpenExisting(dir, filepath.Join(root, "settings.yaml")); err == nil {
		store.Close()
		t.Fatal("missing workspace adopted")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("read initialized workspace")
	}
}

type runnerFunc func(context.Context, hugo.Command) hugo.ProcessResult

func (fn runnerFunc) Run(ctx context.Context, c hugo.Command) hugo.ProcessResult { return fn(ctx, c) }
func candidateCommand(c hugo.Command) bool {
	return strings.Contains(strings.Join(c.Args, " "), "-candidate/hugo.tyse.json")
}

func TestRealCandidateFailureCanBeRetried(t *testing.T) {
	f := realFixture(t)
	s := Service{Inspector: hugo.Inspector{Runner: runnerFunc(func(ctx context.Context, c hugo.Command) hugo.ProcessResult {
		if candidateCommand(c) {
			return hugo.ProcessResult{Summary: hugo.ProcessSummary{Status: "failed"}}
		}
		return (hugo.ProcessRunner{}).Run(ctx, c)
	})}}
	p, err := s.Create(context.Background(), f.settings, f.env, f.options)
	if !errors.Is(err, ErrBlocked) || p == nil || p.State != Blocked || p.ID == "" {
		t.Fatalf("failed probe not retained as blocked: %+v %v", p, err)
	}
	staged := read(t, p.Overlay)
	r, err := s.Read(f.settings, f.env, p.ID)
	if err != nil || r.Plan.State != Blocked || r.Applied {
		t.Fatal("blocked review lost", err)
	}
	if _, err := s.Apply(context.Background(), f.settings, f.env, p.ID); !errors.Is(err, ErrBlocked) {
		t.Fatal("blocked plan applied", err)
	}
	q := makePlan(t, f)
	if q.ID != p.ID || string(read(t, q.Overlay)) != string(staged) {
		t.Fatal("retry changed candidate bytes or identity")
	}
	if _, err := (Service{}).Apply(context.Background(), f.settings, f.env, q.ID); err != nil {
		t.Fatal("retry cannot be applied", err)
	}
}

func TestRealCandidateMismatchPreservesActive(t *testing.T) {
	for _, setting := range []string{"HUGO_PARAMS_TYSE_REQUEST_PROOF_ID", "HUGO_PARAMS_AUTHOR"} {
		t.Run(setting, func(t *testing.T) {
			f := realFixture(t)
			p := makePlan(t, f)
			if _, err := (Service{}).Apply(context.Background(), f.settings, f.env, p.ID); err != nil {
				t.Fatal(err)
			}
			before := activeBytes(t, f)
			edit(t, f, func(d *project.Document) (*project.Document, error) {
				no := false
				return d.EditProof("chapter-2", project.ProofEdit{TOC: &no})
			})
			const hidden = "candidate-only-probe-value"
			s := Service{Inspector: hugo.Inspector{Runner: runnerFunc(func(ctx context.Context, c hugo.Command) hugo.ProcessResult {
				if candidateCommand(c) {
					// Simulate a probe that resolves different effective values than
					// requested, without altering the captured environment or site.
					c.Env = append(append([]string{}, c.Env...), setting+"="+hidden)
				}
				return (hugo.ProcessRunner{}).Run(ctx, c)
			})}}
			q, err := s.Create(context.Background(), f.settings, f.env, f.options)
			if !errors.Is(err, ErrBlocked) || q == nil || q.State != Blocked {
				t.Fatal("candidate override accepted", err)
			}
			if len(q.Diagnostics) != 1 || q.Diagnostics[0].Code != "candidate_mismatch" {
				t.Fatalf("failure did not reach exact candidate comparison: %+v", q.Diagnostics)
			}
			if strings.Contains(string(raw(q)), hidden) {
				t.Fatal("public report exposed private effective values")
			}
			if string(before) != string(activeBytes(t, f)) {
				t.Fatal("failed verification changed active reference")
			}
		})
	}
}

func TestRealCommitRechecksInputsAfterCandidateProbes(t *testing.T) {
	f := realFixture(t)
	p := makePlan(t, f)
	if _, err := (Service{}).Apply(context.Background(), f.settings, f.env, p.ID); err != nil {
		t.Fatal(err)
	}
	before := activeBytes(t, f)
	changed := false
	s := Service{Inspector: hugo.Inspector{Runner: runnerFunc(func(ctx context.Context, c hugo.Command) hugo.ProcessResult {
		result := (hugo.ProcessRunner{}).Run(ctx, c)
		if candidateCommand(c) && len(c.Args) > 1 && c.Args[0] == "config" && c.Args[1] == "mounts" {
			put(t, filepath.Join(f.pkg, "static", "tyse", "print.css"), []byte("changed after probes"))
			changed = true
		}
		return result
	})}}
	r, err := s.Apply(context.Background(), f.settings, f.env, p.ID)
	if !changed || !errors.Is(err, ErrStale) || r.Plan.State != Stale {
		t.Fatal("commit failed to recheck external package", changed, err)
	}
	if string(before) != string(activeBytes(t, f)) {
		t.Fatal("commit drift changed active reference")
	}
}

func TestRealCancelledApplyPreservesState(t *testing.T) {
	f := realFixture(t)
	p := makePlan(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Service{}).Apply(ctx, f.settings, f.env, p.ID); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
	if len(activeBytes(t, f)) != 0 {
		t.Fatal("cancelled apply selected a plan")
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	s := Service{Inspector: hugo.Inspector{Runner: runnerFunc(func(ctx context.Context, c hugo.Command) hugo.ProcessResult {
		result := (hugo.ProcessRunner{}).Run(ctx, c)
		if candidateCommand(c) && len(c.Args) > 1 && c.Args[0] == "config" && c.Args[1] == "mounts" {
			cancel()
		}
		return result
	})}}
	if _, err := s.Apply(ctx, f.settings, f.env, p.ID); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation after probes lost", err)
	}
	if len(activeBytes(t, f)) != 0 {
		t.Fatal("late cancellation selected a plan")
	}
}
