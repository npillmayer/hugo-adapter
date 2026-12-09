package hugo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

const siteConfig = `baseURL: https://example.test/
defaultContentLanguage: en
languages:
  en: {disabled: false}
  zh: {disabled: true}
  fr: {disabled: true}
outputs:
  home: [HTML, RSS, Markdown, LLMS]
params:
  PrivateKey: config-secret-value
module:
  imports:
    - path: github.com/pgsty/oink
`

func put(t *testing.T, name string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, b, 0600); err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	doc                          *project.Document
	root, site, theme, work, exe string
	env                          []string
	config, mounts               []byte
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{root: t.TempDir()}
	f.site = filepath.Join(f.root, "site")
	f.theme = filepath.Join(f.root, "theme")
	f.work = filepath.Join(f.root, "work")
	f.exe = filepath.Join(f.root, "hugo")
	put(t, filepath.Join(f.site, "hugo.yaml"), []byte(siteConfig))
	put(t, filepath.Join(f.site, "go.mod"), []byte("module example.test/site\n\ngo 1.27.4\n\nrequire github.com/pgsty/oink v1.7.0\n"))
	put(t, filepath.Join(f.theme, "hugo.yaml"), []byte("params: {ThemeKey: theme-secret-value}\n"))
	put(t, f.exe, []byte("fake-executable"))
	if err := os.Chmod(f.exe, 0700); err != nil {
		t.Fatal(err)
	}
	for _, base := range []string{f.site, f.theme} {
		for _, name := range []string{"content", "data", "layouts", "i18n", "archetypes", "assets", "static"} {
			if err := os.MkdirAll(filepath.Join(base, name), 0700); err != nil {
				t.Fatal(err)
			}
		}
	}
	s := project.Settings{SchemaVersion: 1, Hugo: project.Hugo{Source: f.site, Executable: f.exe, ConfigFiles: []string{"hugo.yaml"}, Environment: "development"}, WorkDir: f.work}
	var err error
	f.doc, err = project.New(filepath.Join(f.root, "adapter.yaml"), s)
	if err != nil {
		t.Fatal(err)
	}
	f.env = []string{"GOWORK=off", "HUGO_MODULE_WORKSPACE=off", "HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> " + f.theme, "ENV_SECRET=environment-secret-value"}
	f.config = p0(t, "config-base.json")
	v, err := DecodeConfig(f.config)
	if err != nil {
		t.Fatal(err)
	}
	v.Raw["params"] = json.RawMessage(`{"secret":"probe-secret-value"}`)
	f.config, _ = json.Marshal(v.Raw)
	groups, err := DecodeMounts(p0(t, "mounts-base.jsonstream"))
	if err != nil {
		t.Fatal(err)
	}
	for n := range groups {
		g := groups[n].Raw
		if n == 0 {
			g["dir"], _ = json.Marshal(f.site)
		} else {
			g["dir"], _ = json.Marshal(f.theme)
			g["path"], _ = json.Marshal(f.theme)
		}
		b, _ := json.Marshal(g)
		f.mounts = append(f.mounts, b...)
		f.mounts = append(f.mounts, '\n')
	}
	return f
}

type runnerFunc func(context.Context, Command) ProcessResult

func (fn runnerFunc) Run(ctx context.Context, c Command) ProcessResult { return fn(ctx, c) }
func success(b []byte) ProcessResult {
	code := 0
	return process.Result(ProcessSummary{Status: "succeeded", Started: true, ExitCode: &code, CleanupComplete: true}, b, nil, "")
}
func (f fixture) runner(t *testing.T) runnerFunc {
	return func(_ context.Context, c Command) ProcessResult {
		if canonical(c.Dir) != canonical(f.site) || c.Executable != canonical(f.exe) || !reflect.DeepEqual(c.Env, sortedEnvironment(t, f.env)) {
			t.Fatal("invocation context drift")
		}
		if reflect.DeepEqual(c.Args, []string{"version"}) {
			return success([]byte("hugo v0.170.1+withdeploy darwin/arm64\nprivate-banner-token"))
		}
		if contains(c.Args, "--help") {
			return success([]byte("--format --printZero --lang --source --config --configDir --environment --cacheDir --destination --clock --baseURL"))
		}
		if c.Args[0] != "config" || !contains(c.Args, "--config") || !contains(c.Args, "--source") || !contains(c.Args, "--cacheDir") {
			t.Fatal("unexpected probe arguments")
		}
		if c.Args[1] == "mounts" {
			if contains(c.Args, "--format") || contains(c.Args, "--lang") {
				t.Fatal("unsupported mount option")
			}
			return success(f.mounts)
		}
		if !contains(c.Args, "--printZero") || !contains(c.Args, "--format") {
			t.Fatal("config omitted zeros/format")
		}
		return success(f.config)
	}
}
func sortedEnvironment(t *testing.T, entries []string) []string {
	t.Helper()
	e, err := (project.Overrides{}).Apply(entries)
	if err != nil {
		t.Fatal(err)
	}
	return e.Entries()
}
func TestInspectionQualifiedViewAndPrivateEvidence(t *testing.T) {
	f := newFixture(t)
	in := Inspector{Runner: f.runner(t)}
	s, err := in.Inspect(context.Background(), f.doc, f.env, Options{})
	if err != nil {
		t.Fatalf("%v: %+v", err, s.Report())
	}
	r := s.Report()
	if !r.Coverage.CanPlanOverlay || !r.Coverage.EffectiveResolution || !r.Coverage.SourceInventory || r.Coverage.InputConsistency != "observed-stable" {
		t.Fatalf("%+v", r)
	}
	if r.Language != "en" || !reflect.DeepEqual(r.View.Outputs["home"], []string{"html", "rss", "markdown", "llms"}) || r.View.Modules[1].DeclaredVersion != "v1.7.0" || r.View.Modules[1].ResolvedVersion != "" || r.View.Modules[1].Directory != f.theme {
		t.Fatalf("%+v", r.View)
	}
	for _, m := range r.View.Mounts {
		if m.Owner == "project" && m.Origin != "qualified-default" {
			t.Fatal("invented declaration provenance")
		}
	}
	b, _ := json.Marshal(s)
	for _, secret := range []string{"config-secret-value", "theme-secret-value", "probe-secret-value", "environment-secret-value", "private-banner-token"} {
		if strings.Contains(string(b), secret) || strings.Contains(fmt.Sprintf("%#v", s), secret) {
			t.Fatalf("export leaked %s", secret)
		}
	}
	e := s.Evidence()
	if !strings.Contains(string(e.Sources[filepath.Join(f.site, "hugo.yaml")]), "config-secret-value") {
		t.Fatal("private source evidence missing")
	}
	private, _ := json.Marshal(e)
	if strings.Contains(string(private), "environment-secret-value") {
		t.Fatal("environment serialized")
	}
	r.View.Outputs["home"][0] = "changed"
	e.Configs["en"]["params"] = nil
	if s.Report().View.Outputs["home"][0] != "html" || s.Evidence().Configs["en"]["params"] == nil {
		t.Fatal("snapshot aliases callers")
	}
	again, err := in.Inspect(context.Background(), f.doc, f.env, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if again.Report().ID != s.Report().ID || again.Report().Observation == s.Report().Observation {
		t.Fatal("semantic identity depends on observation")
	}
	store, err := workspace.Open(f.work, f.doc.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	a, err := s.Retain(store)
	if err != nil {
		t.Fatal(err)
	}
	bref, err := again.Retain(store)
	if err != nil || a == bref {
		t.Fatal("observation retention collision", err)
	}
	fresh, err := s.CheckFreshness(f.doc, f.env, Options{})
	if err != nil || !fresh.Unchanged {
		t.Fatalf("%+v %v", fresh, err)
	}
}
func TestInspectionReleaseBanners(t *testing.T) {
	for _, tc := range []struct {
		name, banner string
		qualified    bool
	}{
		{"homebrew", "hugo v0.170.1+withdeploy darwin/arm64", true},
		{"official", "hugo v0.170.1-c8b03de9564cf846a3986e879727d638bb96ab33+withdeploy darwin/arm64", true},
		{"newer-release", "hugo v0.172.0+withdeploy darwin/arm64", false},
		{"prerelease", "hugo v0.170.1-rc.1 darwin/arm64", false},
		{"commit-prerelease", "hugo v0.170.1-c8b03de9564cf846a3986e879727d638bb96ab33-DEV darwin/arm64", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			normal := f.runner(t)
			runner := runnerFunc(func(ctx context.Context, c Command) ProcessResult {
				if reflect.DeepEqual(c.Args, []string{"version"}) {
					return success([]byte(tc.banner))
				}
				if !tc.qualified {
					t.Fatal("unqualified version reached configuration probes")
				}
				return normal(ctx, c)
			})
			s, err := (Inspector{Runner: runner}).Inspect(context.Background(), f.doc, f.env, Options{})
			if tc.qualified {
				if err != nil || !s.Report().Coverage.CanPlanOverlay || s.Report().Tool.Version != "hugo v0.170.1" {
					t.Fatalf("qualified release rejected: %v %+v", err, s.Report())
				}
			} else if !errors.Is(err, ErrIncomplete) || s.Report().Coverage.CanPlanOverlay {
				t.Fatalf("unqualified release accepted: %v %+v", err, s.Report())
			}
		})
	}
}

func TestSourceOnlyAndMissingDependencies(t *testing.T) {
	for _, sourceOnly := range []bool{false, true} {
		t.Run(fmt.Sprint(sourceOnly), func(t *testing.T) {
			f := newFixture(t)
			env := f.env[:2]
			called := false
			s, err := (Inspector{Runner: runnerFunc(func(context.Context, Command) ProcessResult { called = true; return ProcessResult{} })}).Inspect(context.Background(), f.doc, env, Options{SourceOnly: sourceOnly})
			if called || s.Report().Coverage.EffectiveResolution || s.Report().Coverage.CanPlanOverlay || len(s.Evidence().Sources) == 0 {
				t.Fatal("partial evidence mistaken for resolution")
			}
			if sourceOnly && err != nil || !sourceOnly && !errors.Is(err, ErrIncomplete) {
				t.Fatal(err)
			}
			if _, err := os.Stat(f.work); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("partial inspection created storage")
			}
		})
	}
}
func TestInspectionRefusesUnqualifiedInputs(t *testing.T) {
	for _, kind := range []string{"removed-mount-field", "semantic-flag", "config-directory", "toml", "environment-override", "missing-module"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			o := Options{}
			switch kind {
			case "removed-mount-field":
				put(t, filepath.Join(f.site, "hugo.yaml"), []byte("module:\n  mounts:\n    - {source: layouts, target: layouts, includeFiles: '*.html'}\n"))
			case "semantic-flag":
				o.SemanticFlags = []string{"--buildDrafts"}
			case "config-directory":
				put(t, filepath.Join(f.site, "config", "development", "params.yaml"), []byte("private: value\n"))
			case "toml":
				put(t, filepath.Join(f.theme, "hugo.toml"), []byte("title='unqualified'\n"))
			case "environment-override":
				f.env = append(f.env, "HUGO_MODULE_IMPORTS=unknown")
			case "missing-module":
				f.env[2] += "-missing"
			}
			called := false
			s, err := (Inspector{Runner: runnerFunc(func(context.Context, Command) ProcessResult { called = true; return ProcessResult{} })}).Inspect(context.Background(), f.doc, f.env, o)
			if !errors.Is(err, ErrIncomplete) || called || s.Report().Coverage.CanPlanOverlay {
				t.Fatalf("%v %+v", err, s.Report())
			}
		})
	}
}
func TestInspectionFailuresAndDrift(t *testing.T) {
	for _, kind := range []string{"config-failure", "mount-shape", "unknown-version", "changed-during-probes", "unknown-module"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			normal := f.runner(t)
			r := runnerFunc(func(ctx context.Context, c Command) ProcessResult {
				if kind == "unknown-version" && c.Args[0] == "version" {
					return success([]byte("hugo v9.0.0 platform"))
				}
				if c.Args[0] == "config" && !contains(c.Args, "--help") {
					if kind == "config-failure" {
						return process.Result(ProcessSummary{Status: "failed"}, nil, []byte("private-failure"), "")
					}
					if c.Args[1] == "mounts" {
						switch kind {
						case "mount-shape":
							return success([]byte("[]"))
						case "changed-during-probes":
							put(t, filepath.Join(f.theme, "hugo.yaml"), []byte("params: {changed: true}\n"))
						case "unknown-module":
							return success([]byte(strings.ReplaceAll(string(f.mounts), f.theme, f.theme+"-unknown")))
						}
					}
				}
				return normal(ctx, c)
			})
			s, err := (Inspector{Runner: r}).Inspect(context.Background(), f.doc, f.env, Options{})
			if kind == "unknown-module" {
				if err != nil || !s.Report().Coverage.EffectiveResolution {
					t.Fatal(err)
				}
			} else if kind == "changed-during-probes" {
				if !errors.Is(err, ErrStale) {
					t.Fatal(err)
				}
			} else if !errors.Is(err, ErrIncomplete) {
				t.Fatal(err)
			}
			if s.Report().Coverage.CanPlanOverlay {
				t.Fatal("failed/unsupported evidence allowed planning")
			}
		})
	}
}
func TestFreshnessBindsContextAndAbsentInputs(t *testing.T) {
	for _, kind := range []string{"env", "replacement", "config", "module", "late-config", "mount-presence", "executable"} {
		t.Run(kind, func(t *testing.T) {
			f := newFixture(t)
			s, err := (Inspector{Runner: f.runner(t)}).Inspect(context.Background(), f.doc, f.env, Options{})
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "env":
				f.env = append(f.env, "NEW_CONTEXT=1")
			case "replacement":
				f.env[2] += "-new"
			case "config":
				put(t, filepath.Join(f.site, "hugo.yaml"), []byte(siteConfig+"title: changed\n"))
			case "module":
				put(t, filepath.Join(f.theme, "hugo.yaml"), []byte("params: {changed: true}\n"))
			case "late-config":
				put(t, filepath.Join(f.site, "config", "_default", "params.yaml"), []byte("new: true\n"))
			case "mount-presence":
				if err := os.Remove(filepath.Join(f.site, "layouts")); err != nil {
					t.Fatal(err)
				}
			case "executable":
				put(t, f.exe, []byte("different executable"))
			}
			fresh, err := s.CheckFreshness(f.doc, f.env, Options{})
			if err != nil || fresh.Unchanged {
				t.Fatalf("%+v %v", fresh, err)
			}
		})
	}
}
func TestCacheSymlinkRefused(t *testing.T) {
	f := newFixture(t)
	store, err := workspace.Open(f.work, f.doc.Path())
	if err != nil {
		t.Fatal(err)
	}
	store.Close()
	if err := os.Symlink(f.theme, filepath.Join(f.work, "cache")); err != nil {
		t.Fatal(err)
	}
	s, err := (Inspector{Runner: f.runner(t)}).Inspect(context.Background(), f.doc, f.env, Options{})
	if !errors.Is(err, ErrIncomplete) || s.Report().Coverage.EffectiveResolution {
		t.Fatal(err)
	}
}
func TestStreamingFileHash(t *testing.T) {
	for _, value := range []string{"", strings.Repeat("arbitrary bytes\x00", 10000)} {
		got, err := contract.FileHashReader(strings.NewReader(value))
		if err != nil || got != contract.FileHash([]byte(value)) {
			t.Fatal("stream hash differs", err)
		}
	}
}

func TestProjectMountOptionsJoinAndDisagreement(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.site, "hugo.yaml"), []byte(siteConfig+"  mounts:\n    - {source: static, target: static, files: ['keep.txt'], disableWatch: true}\n"))
	v, err := DecodeConfig(f.config)
	if err != nil {
		t.Fatal(err)
	}
	v.ProjectMounts[6]["files"] = json.RawMessage(`["keep.txt"]`)
	v.ProjectMounts[6]["disablewatch"] = json.RawMessage(`true`)
	module, _ := required[Object](v.Raw, "module")
	module["mounts"], _ = json.Marshal(v.ProjectMounts)
	v.Raw["module"], _ = json.Marshal(module)
	f.config, _ = json.Marshal(v.Raw)
	s, err := (Inspector{Runner: f.runner(t)}).Inspect(context.Background(), f.doc, f.env, Options{})
	if err != nil || !s.Report().Coverage.CanPlanOverlay {
		t.Fatalf("%v %+v", err, s.Report())
	}
	found := false
	for _, m := range s.Report().View.Mounts {
		if m.Owner == "project" && m.Source == "static" {
			found = true
			if m.Origin != "declared" || string(m.Options["files"]) != `["keep.txt"]` || string(m.Options["disablewatch"]) != "true" {
				t.Fatalf("lost full-config options: %+v", m)
			}
		}
	}
	if !found {
		t.Fatal("missing static mount")
	}
	f.mounts = []byte(strings.Replace(string(f.mounts), `"source":"content"`, `"source":"unexpected"`, 1))
	s, err = (Inspector{Runner: f.runner(t)}).Inspect(context.Background(), f.doc, f.env, Options{})
	if err != nil || s.Report().Coverage.CanPlanOverlay {
		t.Fatal("contradictory probes accepted", err)
	}
}
func TestSourceProvenancePreservesParameterCase(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.site, "hugo.yaml"), []byte("Params: {MixedCase: 1, mixedcase: 2}\n"))
	s, err := (Inspector{}).Inspect(context.Background(), f.doc, f.env, Options{SourceOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	fields := []string{}
	for _, d := range s.Report().Provenance {
		fields = append(fields, d.Field)
		if d.Certainty != "candidate" {
			t.Fatal("invented winning provenance")
		}
	}
	if !contains(fields, "Params.MixedCase") || !contains(fields, "Params.mixedcase") {
		t.Fatal("source casing lost", fields)
	}
}
func TestExternalInputWorkspaceOverlap(t *testing.T) {
	f := newFixture(t)
	put(t, filepath.Join(f.site, "hugo.yaml"), []byte(fmt.Sprintf("module:\n  mounts:\n    - source: %q\n      target: static\n", f.work)))
	s, err := (Inspector{}).Inspect(context.Background(), f.doc, f.env, Options{})
	if !errors.Is(err, ErrIncomplete) || s.Report().Coverage.CanPlanOverlay {
		t.Fatal("overlapping input accepted", err)
	}
	if _, err := os.Stat(f.work); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("initialized workspace inside external source")
	}
}
