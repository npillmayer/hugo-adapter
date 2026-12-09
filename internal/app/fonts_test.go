package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

type fontSpy struct{ calls []process.Command }

func (s *fontSpy) Run(ctx context.Context, c process.Command) process.ProcessResult {
	s.calls = append(s.calls, c)
	return (process.ProcessRunner{Timeout: 45 * time.Second}).Run(ctx, c)
}

// Explicit opt-in; every author input and font source is copied first. Neither
// the original Hugo site nor any sibling checkout is written by this test.
func TestRealFontPlanningApplicationAndReuse(t *testing.T) {
	ff, body, code, tyse := os.Getenv("TYSE_P10_FONTFIND"), os.Getenv("TYSE_P10_BODY_FONT"), os.Getenv("TYSE_P10_CODE_FONT"), os.Getenv("TYSE_P10_TYSE")
	if ff == "" || body == "" || code == "" || tyse == "" {
		t.Skip("set TYSE_P10_FONTFIND, TYSE_P10_BODY_FONT, TYSE_P10_CODE_FONT and TYSE_P10_TYSE")
	}
	root := t.TempDir()
	read := func(p string) []byte {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	write := func(p string, b []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	designDir := filepath.Join(root, "design sources")
	if err := os.CopyFS(designDir, os.DirFS("../../print-designs")); err != nil {
		t.Fatal(err)
	}
	fontSources := filepath.Join(root, "font sources")
	bodyBytes, codeBytes := read(body), read(code)
	write(filepath.Join(fontSources, "body.ttf"), bodyBytes)
	write(filepath.Join(fontSources, "code.ttf"), codeBytes)
	catalog := filepath.Join(root, "saved catalog.txt")
	catalogBytes := []byte(fmt.Sprintf("fontfind-fontconfig-v1\n%s\tGentium Plus\t80\t0\t0\tFalse\n%s\tInconsolata\t80\t0\t0\tFalse\n", filepath.Join(fontSources, "body.ttf"), filepath.Join(fontSources, "code.ttf")))
	write(catalog, catalogBytes)
	definition := filepath.Join(designDir, "book-a5", "design.json")
	var design printdesign.Definition
	if err := json.Unmarshal(read(definition), &design); err != nil {
		t.Fatal(err)
	}
	requirements := `default:
  find: {name: ["Gentium Plus"], weight: [400], slant: [upright]}
fallbacks:
  - find: {name: ["Gentium Plus"], weight: [400], slant: [upright]}
rules:
  - family: monospace
    find: {name: [Inconsolata], weight: [400], slant: [upright]}
  - family: unused
    find: {name: ["Gentium Plus"], weight: [400], slant: [upright]}
`
	updateDesign := func(req string) {
		write(filepath.Join(designDir, "book-a5", "requirements.yaml"), []byte(req))
		design.Files["requirements.yaml"] = contract.DigestBytes([]byte(req))
		b, err := json.Marshal(design)
		if err != nil {
			t.Fatal(err)
		}
		write(definition, b)
	}
	updateDesign(requirements)
	doc, err := project.Parse(filepath.Join(root, "adapter.yaml"), read("../project/testdata/chapter-2.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	settings := project.PipelineSettings{SchemaVersion: 1, ConsumerProfile: contract.PreProfileV1, Designs: map[string]project.DesignSource{"book-a5": {File: definition, Revision: contract.DigestBytes(read(definition))}}, Tools: project.PipelineTools{Fontfind: project.ToolSettings{Executable: ff}, TySE: project.ToolSettings{Executable: tyse}}, Fonts: project.FontSettings{AcceptancePolicy: fontset.HighOrModerate, Catalogs: []project.CatalogSettings{{Provider: "fontconfig", Path: catalog}}}}
	doc, err = doc.SetPipeline(settings)
	if err != nil {
		t.Fatal(err)
	}
	name := "book-a5"
	doc, err = doc.EditPublication("starter-book", project.PublicationEdit{PrintDesign: &name})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = doc.Save()
	if err != nil {
		t.Fatal(err)
	}
	store, err := workspace.Open(filepath.Join(root, "managed"), doc.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	spy := &fontSpy{}
	app := Fonts{Store: store, Runner: spy}
	service := fontset.Service{Store: store, Runner: spy}
	ctx := context.Background()
	plan, err := app.Plan(ctx, doc.Path(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	count := len(spy.calls)
	if count != 2 || len(plan.Candidate.Review.Faces) != 4 {
		t.Fatalf("unexpected collection calls/review: %d %+v", count, plan.Candidate.Review)
	}
	if err := os.RemoveAll(fontSources); err != nil {
		t.Fatal(err)
	}
	write(catalog, []byte("changed after plan"))
	accepted, err := app.Apply(ctx, doc.Path(), nil, plan.Reference)
	if err != nil {
		t.Fatal(err)
	}
	if len(spy.calls) != count {
		t.Fatal("apply rediscovered")
	}
	if err := os.Remove(catalog); err != nil {
		t.Fatal(err)
	}
	settings.Tools.Fontfind.Executable = filepath.Join(root, "absent-fontfind")
	doc, err = doc.SetPipeline(settings)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = doc.Use("spare")
	if err != nil {
		t.Fatal(err)
	}
	doc, err = doc.Save()
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(root, "disposable-content.md"), []byte("New content in another proof."))
	reused, err := app.Reuse(ctx, doc.Path(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if reused.Reference() != accepted.Reference() || len(spy.calls) != count {
		t.Fatal("ordinary proof rebuild changed fonts or invoked a tool")
	}
	// Relocate only the accepted mapping/fonts, and exercise every mapping input
	// through the actual consumer. This is a fixture handoff, not P11/P12.
	projectDir := filepath.Join(root, "relocated accepted fonts")
	for n, b := range reused.Files() {
		write(filepath.Join(projectDir, n), b)
	}
	c, _, err := doc.ResolvePipeline(nil)
	if err != nil {
		t.Fatal(err)
	}
	dref, err := CaptureDesign(ctx, c, pipeline.Repository{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := printdesign.Open(pipeline.Repository{Store: store}, dref)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "captured design")
	if err := os.Mkdir(dest, 0700); err != nil {
		t.Fatal(err)
	}
	dr, err := os.OpenRoot(dest)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := snap.Materialize(ctx, dr)
	dr.Close()
	if err != nil {
		t.Fatal(err)
	}
	html := filepath.Join(root, "proof.html")
	write(html, []byte(`<html><body style="hyphens:none"><p>Persistent font reuse.</p><pre style="white-space:pre;font-family:monospace">code  stays  aligned</pre></body></html>`))
	pdf := filepath.Join(root, "proof.pdf")
	args := append([]string{"--html", html, "--fonts", filepath.Join(projectDir, "fonts.yaml")}, binding.TemplateArgs()...)
	args = append(args, "--output", pdf)
	r := (process.ProcessRunner{Timeout: 45 * time.Second}).Run(ctx, process.Command{Executable: tyse, Dir: root, Env: []string{}, Args: args})
	if !r.Success() {
		t.Fatalf("consumer rejected relocated fonts: %s %s", r, r.Stderr())
	}
	if !strings.HasPrefix(string(read(pdf)), "%PDF-") {
		t.Fatal("missing PDF")
	}
	// The actual collector's MODERATE report is acceptable, but still requires
	// the exact plan/apply action. It never replaces fonts during planning.
	write(filepath.Join(fontSources, "body.ttf"), bodyBytes)
	write(filepath.Join(fontSources, "code.ttf"), codeBytes)
	write(catalog, catalogBytes)
	settings.Tools.Fontfind.Executable = ff
	moderateReq := strings.Replace(requirements, `name: ["Gentium Plus"]`, `name: ["Gentium"]`, 1)
	updateDesign(moderateReq)
	settings.Designs["book-a5"] = project.DesignSource{File: definition, Revision: contract.DigestBytes(read(definition))}
	doc, err = doc.SetPipeline(settings)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = doc.Save()
	if err != nil {
		t.Fatal(err)
	}
	moderate, err := app.Plan(ctx, doc.Path(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if moderate.Candidate.Review.Faces[0].Confidence != "MODERATE" {
		t.Fatalf("moderate control: %+v", moderate.Candidate.Review.Faces[0])
	}
	current, _, err := service.Current(plan.Candidate.Target)
	if err != nil || current.Reference() != accepted.Reference() {
		t.Fatal("moderate plan activated fonts")
	}
	if _, err = app.Apply(ctx, doc.Path(), nil, moderate.Reference); err != nil {
		t.Fatal(err)
	}
	// Capture explicit paths in the design; discovery catalogs are unnecessary.
	write(filepath.Join(designDir, "book-a5", "body.ttf"), bodyBytes)
	design.Files["body.ttf"] = contract.DigestBytes(bodyBytes)
	updateDesign("default: {path: body.ttf}\n")
	settings.Designs["book-a5"] = project.DesignSource{File: definition, Revision: contract.DigestBytes(read(definition))}
	settings.Fonts.Catalogs = nil
	doc, err = doc.SetPipeline(settings)
	if err != nil {
		t.Fatal(err)
	}
	doc, err = doc.Save()
	if err != nil {
		t.Fatal(err)
	}
	before := len(spy.calls)
	direct, err := app.Plan(ctx, doc.Path(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(spy.calls) != before+1 || direct.Candidate.Review.Faces[0].Confidence != "" {
		t.Fatal("explicit path discovered or invented confidence")
	}
	if _, err = app.Apply(ctx, doc.Path(), nil, direct.Reference); err != nil {
		t.Fatal(err)
	}
	if _, err = service.OpenAccepted(accepted.Reference()); err != nil {
		t.Fatal("old accepted set lost")
	}
	if output := os.Getenv("TYSE_P10_REPORT"); output != "" {
		report := struct {
			High, Moderate, Explicit fontset.Plan
			ReuseToolCalls           int
			Consumer                 process.ProcessSummary
		}{plan, moderate, direct, 0, r.Summary}
		b, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		write(output, b)
	}
	t.Log("HIGH/MODERATE plans and explicit paths apply; proof/content changes reuse without fontfind; relocated mapping/fonts render; old sets retained")
}
