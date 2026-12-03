package hugo

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/project"
)

// Opt in with an absolute Hugo executable and an already available OINK tree.
// Only copied inputs are passed to Hugo; no downloads or builds are performed.
func TestRealHugoInspection(t *testing.T) {
	exe, theme := os.Getenv("TYSE_P2_HUGO"), os.Getenv("TYSE_P2_OINK")
	if exe == "" || theme == "" {
		t.Skip("set TYSE_P2_HUGO and TYSE_P2_OINK for the disposable real-Hugo test")
	}
	if !filepath.IsAbs(exe) || !filepath.IsAbs(theme) {
		t.Fatal("absolute fixture inputs required")
	}
	root := t.TempDir()
	site := filepath.Join(root, "site")
	themeCopy := filepath.Join(root, "oink")
	work := filepath.Join(root, "work")
	if err := os.CopyFS(themeCopy, os.DirFS(theme)); err != nil {
		t.Fatal(err)
	}
	config := []byte(siteConfig)
	if name := os.Getenv("TYSE_P2_SITE_CONFIG"); name != "" {
		var err error
		config, err = os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
	}
	put(t, filepath.Join(site, "hugo.yaml"), config)
	put(t, filepath.Join(site, "go.mod"), []byte("module example.test/p2\n\ngo 1.27.4\n\nrequire github.com/pgsty/oink v1.7.0\n"))
	for _, name := range []string{"content", "data", "layouts", "i18n", "archetypes", "assets", "static"} {
		if err := os.MkdirAll(filepath.Join(site, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"tmp", "gocache", "gopath", "gomodcache"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + filepath.Join(root, "tmp"), "GOCACHE=" + filepath.Join(root, "gocache"), "GOPATH=" + filepath.Join(root, "gopath"), "GOMODCACHE=" + filepath.Join(root, "gomodcache"), "GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "HUGO_MODULE_WORKSPACE=off", "HUGO_MODULE_PROXY=off", "HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> " + themeCopy, "TZ=UTC"}
	doc, err := project.New(filepath.Join(root, "adapter.yaml"), project.Settings{Hugo: project.Hugo{Source: site, Executable: exe, ConfigFiles: []string{"hugo.yaml"}, Environment: "development"}, WorkDir: work})
	if err != nil {
		t.Fatal(err)
	}
	o := Options{Language: "en", Clock: "2026-12-03T12:00:00Z"}
	s, err := (Inspector{}).Inspect(context.Background(), doc, env, o)
	if err != nil {
		t.Fatalf("%v: report=%+v private-errors=%v", err, s.Report(), s.Evidence().Errors)
	}
	r := s.Report()
	if !r.Coverage.CanPlanOverlay || !reflect.DeepEqual(r.View.EnabledLanguages, []string{"en"}) || !reflect.DeepEqual(r.View.Outputs["home"], []string{"html", "rss", "markdown", "llms"}) {
		t.Fatalf("unexpected view: %+v", r)
	}
	if len(r.View.Modules) != 2 || r.View.Modules[1].DeclaredPath != "github.com/pgsty/oink" || r.View.Modules[1].DeclaredVersion != "v1.7.0" || canonical(r.View.Modules[1].Directory) != canonical(themeCopy) || r.View.Modules[1].ResolvedVersion != "" {
		t.Fatalf("unexpected resolution: %+v", r.View.Modules)
	}
	fresh, err := s.CheckFreshness(doc, env, o)
	if err != nil || !fresh.Unchanged {
		t.Fatalf("freshness: %+v %v", fresh, err)
	}
	// Retain a small, path-free result in test output, suitable for the plan's
	// qualification record; raw configs/logs stay in the temporary fixture.
	summary := struct {
		Version                         string
		Coverage                        Coverage
		Languages                       []string
		HomeOutputs                     []string
		DeclaredModule, DeclaredVersion string
		ProjectMounts, ImportedMounts   int
		ProbeStatuses                   []string
	}{Version: r.Tool.Version, Coverage: r.Coverage, Languages: r.View.EnabledLanguages, HomeOutputs: r.View.Outputs["home"], DeclaredModule: r.View.Modules[1].DeclaredPath, DeclaredVersion: r.View.Modules[1].DeclaredVersion}
	for _, m := range r.View.Mounts {
		if m.Owner == "project" {
			summary.ProjectMounts++
		} else {
			summary.ImportedMounts++
		}
	}
	for _, p := range r.Probes {
		summary.ProbeStatuses = append(summary.ProbeStatuses, p.Name+":"+p.Process.Status)
	}
	b, _ := json.Marshal(summary)
	t.Log(string(b))
}
