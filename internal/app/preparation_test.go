package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/preparation"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/render"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func TestPreparationFailurePreservesProjectAndPDF(t *testing.T) {
	f := newStageFixture(t)
	ctx := context.Background()
	recipe, _ := contract.NewRecipeID("old PDF")
	state, rev, e := f.stages.Begin(ctx, "", recipe)
	if e != nil {
		t.Fatal(e)
	}
	state, rev, e = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Fonts: &f.fonts, Prepared: &f.prepared})
	if e != nil {
		t.Fatal(e)
	}
	attempt := f.attempt(t, state, "succeeded")
	pdf := f.retain(t, pipeline.Record{PDF: &pipeline.PDF{Attempt: attempt, File: "book.pdf", Checks: []string{"fixture-check"}}}, map[string][]byte{"book.pdf": []byte("%PDF-fixture unchanged")})
	state, rev, e = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Attempt: &attempt, PDF: &pdf})
	if e != nil {
		t.Fatal(e)
	}
	before, _ := f.store.Read(pdf)
	for _, cancelled := range []bool{false, true} {
		c, cancel := context.WithCancel(ctx)
		if cancelled {
			cancel()
		}
		_, _, _, err := (Preparer{Store: f.store}).Prepare(c, rev, state.Request, preparation.Inputs{Assembly: workspace.ArtifactRef{Kind: "assemblies", ID: "legacy-assembly"}, Fonts: f.fonts})
		cancel()
		if err == nil {
			t.Fatal("accepted incomplete prepared inputs")
		}
		got, next, err := f.stages.Current()
		if err != nil || next != rev || !reflect.DeepEqual(got, state) {
			t.Fatal("failed preparation changed selected state", err)
		}
		after, _ := f.store.Read(pdf)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("failed preparation changed PDF bytes")
		}
	}
}

// TestRealPortablePreparation starts with Markdown through the unchanged P5
// Hugo workflow. All sources, fonts, catalogs and export destinations are copies.
func TestRealPortablePreparation(t *testing.T) { realPortablePreparation(t, false) }

func TestRealPDFPublication(t *testing.T) {
	if os.Getenv("TYSE_P12_REPORT") == "" {
		t.Skip("set TYSE_P12_REPORT and P11/P5 fixture inputs")
	}
	realPortablePreparation(t, true)
}
func realPortablePreparation(t *testing.T, publish bool) {
	for _, k := range []string{"TYSE_P11_FONTFIND", "TYSE_P11_TYSE", "TYSE_P11_BODY_FONT", "TYSE_P11_CODE_FONT", "TYSE_P11_QPDF"} {
		if os.Getenv(k) == "" {
			t.Skip("set all TYSE_P11 tool/font inputs and P5 Hugo/site/OINK inputs")
		}
	}
	f := realFixture(t)
	ctx := context.Background()
	keep := os.Getenv("TYSE_P11_OUTPUT")
	if publish {
		keep = ""
	}
	if keep != "" {
		if !filepath.IsAbs(keep) {
			t.Fatal("absolute output required")
		}
		if e := os.Mkdir(keep, 0700); e != nil {
			t.Fatal(e)
		}
	}
	chapter := run(t, f, makePlan(t, f))
	put(t, filepath.Join(f.site, "content/book/p11-control.md"), []byte("---\ntitle: Portable control\nbook_kind: chapter\nbook_number: 9\nweight: 25\n---\n\n## Shared heading {#map}\n\nSee [chapter two](../02-structure/#map).\n\n- First list item\n- Second list item\n\n```text\nfirst  column\nsecond column\n```\n"))
	doc, e := project.Load(f.settings)
	if e != nil {
		t.Fatal(e)
	}
	paths := []string{"/book/p11-control", "/book/02-structure"}
	doc, e = doc.EditProof("chapter-2", project.ProofEdit{Include: &paths})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = doc.Save(); e != nil {
		t.Fatal(e)
	}
	listed := run(t, f, makePlan(t, f))
	controlSource := filepath.Join(f.site, "content/book/p11-control.md")
	put(t, controlSource, bytes.Replace(read(t, controlSource), []byte("- First list item\n- Second list item"), []byte("A second member with its own heading and code block."), 1))
	control := run(t, f, makePlan(t, f))
	if len(control.Result.Manifest.Members) != 2 || control.Result.Manifest.Members[0].Number != "2" || control.Result.Manifest.Members[1].Number != "9" {
		t.Fatal("control order/authored numbering")
	}
	store, e := workspace.OpenExisting(f.work, f.settings)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	repo := pipeline.Repository{Store: store}
	designDir := filepath.Join(f.root, "author designs")
	copyInput(t, "../../print-designs", designDir)
	baseFile := filepath.Join(designDir, "book-a5/design.json")
	var definition printdesign.Definition
	if e := json.Unmarshal(read(t, baseFile), &definition); e != nil {
		t.Fatal(e)
	}
	req := []byte("default:\n  find: {name: [Gentium Plus], weight: [400], slant: [upright]}\nfallbacks:\n  - find: {name: [Gentium Plus], weight: [400], slant: [upright]}\nrules:\n  - family: monospace\n    find: {name: [Inconsolata], weight: [400], slant: [upright]}\n  - family: unused\n    find: {name: [Gentium Plus], weight: [400], slant: [upright]}\n")
	put(t, filepath.Join(designDir, "book-a5/requirements.yaml"), req)
	definition.Files["requirements.yaml"] = contract.DigestBytes(req)
	baseRaw := encoded(definition)
	put(t, baseFile, baseRaw)
	derivedFile := filepath.Join(designDir, "my-book/design.json")
	var derived printdesign.Definition
	if e := json.Unmarshal(read(t, derivedFile), &derived); e != nil {
		t.Fatal(e)
	}
	derived.Base.Revision = contract.DigestBytes(baseRaw)
	put(t, derivedFile, encoded(derived))
	fontSources := filepath.Join(f.root, "font sources")
	put(t, filepath.Join(fontSources, "body.ttf"), read(t, os.Getenv("TYSE_P11_BODY_FONT")))
	put(t, filepath.Join(fontSources, "code.ttf"), read(t, os.Getenv("TYSE_P11_CODE_FONT")))
	catalog := filepath.Join(f.root, "saved-catalog.txt")
	put(t, catalog, []byte(fmt.Sprintf("fontfind-fontconfig-v1\n%s\tGentium Plus\t80\t0\t0\tFalse\n%s\tInconsolata\t80\t0\t0\tFalse\n", filepath.Join(fontSources, "body.ttf"), filepath.Join(fontSources, "code.ttf"))))
	spy := &fontSpy{}
	fontService := fontset.Service{Store: store, Runner: spy}
	designs, fonts := map[string]workspace.ArtifactRef{}, map[string]workspace.ArtifactRef{}
	for _, name := range []string{"book-a5", "my-book"} {
		file := filepath.Join(designDir, name, "design.json")
		s, err := printdesign.Resolve(ctx, printdesign.Reference{Name: name, File: file, Revision: contract.DigestBytes(read(t, file))})
		if err != nil {
			t.Fatal(err)
		}
		designs[name], err = s.Retain(ctx, repo)
		if err != nil {
			t.Fatal(err)
		}
		o := fontset.Options{Target: fontset.Target{Publication: "starter-book", Design: name}, Design: designs[name], Policy: fontset.HighOrModerate, Tool: project.ResolvedTool{Executable: os.Getenv("TYSE_P11_FONTFIND"), Timeout: 45 * time.Second}, Catalogs: []fontset.Catalog{{Provider: "fontconfig", Path: catalog}}}
		plan, err := fontService.Plan(ctx, o)
		if err != nil {
			t.Fatal(err)
		}
		a, err := fontService.Apply(ctx, o.Target, o.Design, o.Policy, plan.Reference, nil)
		if err != nil {
			t.Fatal(err)
		}
		fonts[name] = a.Reference()
	}
	calls := len(spy.calls)
	runTool := func(exe, dir string, args ...string) []byte {
		t.Helper()
		r := (process.ProcessRunner{Timeout: 45 * time.Second, MaxStdout: 8 << 20}).Run(ctx, process.Command{Executable: exe, Dir: dir, Env: []string{}, Args: args})
		if !r.Success() {
			t.Fatalf("consumer check: %s %s", r, r.Stderr())
		}
		return r.Stdout()
	}
	type result struct {
		Name       string                 `json:"name"`
		Pages      int                    `json:"pages"`
		Files      int                    `json:"files"`
		PDF        contract.ContentDigest `json:"pdf_sha256"`
		Descriptor contract.ContentDigest `json:"descriptor_sha256"`
		Relocated  bool                   `json:"relocated_identically"`
	}
	results := []result{}
	snapshots := map[string]*preparation.Snapshot{}
	pdfs := map[string][]byte{}
	stage := Stages{Store: store}
	_, revision, e := stage.Current()
	if e != nil {
		t.Fatal(e)
	}
	var lastRef workspace.ArtifactRef
	var state PipelineState
	publicationResults := []any{}
	var selectedPDF workspace.ArtifactRef
	for _, tc := range []struct {
		name, design string
		assembly     workspace.ArtifactRef
		pages        int
	}{{"chapter-base", "book-a5", chapter.Artifact, 2}, {"chapter-derived", "my-book", chapter.Artifact, 2}, {"control-base", "book-a5", control.Artifact, 3}} {
		in := preparation.Inputs{Assembly: tc.assembly, Design: designs[tc.design], Fonts: fonts[tc.design]}
		recipe, _ := contract.NewRecipeID(in)
		state, revision, e = stage.Begin(ctx, revision, recipe)
		if e != nil {
			t.Fatal(e)
		}
		ref, next, rev, err := (Preparer{Store: store}).Prepare(ctx, revision, state.Request, in)
		if err != nil {
			t.Fatal(err)
		}
		state, revision, lastRef = next, rev, ref
		s, err := preparation.Open(repo, ref)
		if err != nil {
			t.Fatal(err)
		}
		snapshots[tc.name] = s
		if keep != "" {
			dir := filepath.Join(keep, "bundles", tc.name)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			r, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.Materialize(ctx, r)
			r.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		dir := filepath.Join(f.root, "export "+tc.name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		binding, err := s.Materialize(ctx, root)
		root.Close()
		if err != nil {
			t.Fatal(err)
		}
		pdf := filepath.Join(f.root, tc.name+".pdf")
		t.Logf("rendering %s", tc.name)
		args := append(binding.InputArgs(), "--output", pdf)
		runTool(os.Getenv("TYSE_P11_TYSE"), f.root, args...)
		runTool(os.Getenv("TYSE_P11_QPDF"), f.root, "--check", pdf)
		pages, err := strconv.Atoi(strings.TrimSpace(string(runTool(os.Getenv("TYSE_P11_QPDF"), f.root, "--show-npages", pdf))))
		if err != nil || pages != tc.pages {
			t.Fatalf("%s pages=%d: %v", tc.name, pages, err)
		}
		pdfs[tc.name] = read(t, pdf)
		if publish {
			renderer := Renderer{Store: store}
			out, err := renderer.Render(ctx, revision, state.Request, render.Options{TySE: project.ResolvedTool{Executable: os.Getenv("TYSE_P11_TYSE"), Timeout: 45 * time.Second}, QPDF: project.ResolvedTool{Executable: os.Getenv("TYSE_P11_QPDF"), Timeout: 30 * time.Second}})
			if err != nil || !out.Published {
				t.Fatalf("production publication: %v", err)
			}
			state, revision = out.State, out.Revision
			selectedPDF = *state.PDF
			_, published, err := render.ReadPDF(repo, selectedPDF)
			if err != nil || !bytes.Equal(published, pdfs[tc.name]) {
				t.Fatal("production PDF differs from direct qualified render", err)
			}
			status, err := renderer.Status()
			if err != nil || !status.PDFMatchesLatest {
				t.Fatal(status, err)
			}
			_, af, err := repo.Read(out.Attempt)
			if err != nil {
				t.Fatal(err)
			}
			var launch render.Launch
			var validation render.Validation
			if err = contract.DecodeStrict(af["launch.json"], &launch); err != nil {
				t.Fatal(err)
			}
			if err = contract.DecodeStrict(af["validation.json"], &validation); err != nil {
				t.Fatal(err)
			}
			publicationResults = append(publicationResults, struct {
				Name       string
				Launch     render.Launch
				Validation render.Validation
				Published  bool
			}{tc.name, launch, validation, true})
		}

		results = append(results, result{Name: tc.name, Pages: pages, Files: len(s.Descriptor().Files), PDF: contract.DigestBytes(pdfs[tc.name]), Descriptor: contract.DigestBytes(s.Files()["tyse-project.json"])})
	}
	if len(spy.calls) != calls {
		t.Fatal("preparation rediscovered fonts")
	}
	_, _, _, e = (Preparer{Store: store}).Prepare(ctx, revision, state.Request, preparation.Inputs{Assembly: listed.Artifact, Design: designs["book-a5"], Fonts: fonts["book-a5"]})
	if e == nil || !strings.Contains(e.Error(), "unsupported authored list") {
		t.Fatalf("authored-list profile gate: %v", e)
	}
	afterFailure, afterRevision, e := stage.Current()
	if e != nil || afterRevision != revision || !reflect.DeepEqual(afterFailure, state) {
		t.Fatal("rejected presentation changed current project", e)
	}
	if publish {
		// Valid captured geometry can still fail downstream pagination. Retain B,
		// run the actual consumer, and preserve the last successfully published A.
		tiny := definition
		tiny.Settings = map[string]float64{"width": 559.370079, "height": 100, "margin_top": 40, "margin_bottom": 40, "margin_left": 40, "margin_right": 40}
		raw := encoded(tiny)
		put(t, baseFile, raw)
		ds, err := printdesign.Resolve(ctx, printdesign.Reference{Name: "book-a5", File: baseFile, Revision: contract.DigestBytes(raw)})
		if err != nil {
			t.Fatal(err)
		}
		dref, err := ds.Retain(ctx, repo)
		if err != nil {
			t.Fatal(err)
		}
		recipe, _ := contract.NewRecipeID("actual pagination failure")
		state, revision, err = stage.Begin(ctx, revision, recipe)
		if err != nil {
			t.Fatal(err)
		}
		var pref workspace.ArtifactRef
		pref, state, revision, err = (Preparer{Store: store}).Prepare(ctx, revision, state.Request, preparation.Inputs{Assembly: chapter.Artifact, Design: dref, Fonts: fonts["book-a5"]})
		if err != nil {
			t.Fatal(err)
		}
		renderer := Renderer{Store: store}
		out, renderErr := renderer.Render(ctx, revision, state.Request, render.Options{TySE: project.ResolvedTool{Executable: os.Getenv("TYSE_P11_TYSE"), Timeout: 45 * time.Second}, QPDF: project.ResolvedTool{Executable: os.Getenv("TYSE_P11_QPDF"), Timeout: 30 * time.Second}})
		if renderErr == nil || out.Published {
			t.Fatal("tiny receiving frame unexpectedly published")
		}
		state, revision, err = stage.Current()
		if err != nil || *state.Prepared != pref || *state.PDF != selectedPDF {
			t.Fatal("actual failure lost inputs/PDF", err)
		}
		lastRef = pref
		status, err := renderer.Status()
		if err != nil || status.PDFMatchesLatest || status.AttemptStatus != "failed" {
			t.Fatal(status, err)
		}
		attempt, evidence, err := repo.Read(out.Attempt)
		if err != nil {
			t.Fatal(err)
		}
		publicationResults = append(publicationResults, struct {
			Status  RenderStatus
			Process process.ProcessSummary
			Stderr  string
		}{status, attempt.Attempt.Process, string(evidence["tyse.stderr.log"])})
		put(t, os.Getenv("TYSE_P12_REPORT"), encoded(publicationResults))
	}
	// An older completion cannot select a project after a newer request begins.
	oldState, oldRevision := state, revision
	recipe, _ := contract.NewRecipeID("newer request")
	state, revision, e = stage.Begin(ctx, revision, recipe)
	if e != nil {
		t.Fatal(e)
	}
	_, _, _, e = (Preparer{Store: store}).Prepare(ctx, oldRevision, oldState.Request, snapshots["chapter-base"].Evidence().Inputs)
	if !errors.Is(e, workspace.ErrConflict) && !errors.Is(e, ErrSuperseded) {
		t.Fatalf("supersession: %v", e)
	}
	current, rev, e := stage.Current()
	if e != nil || rev != revision || *current.Prepared != lastRef {
		t.Fatal("superseded preparation replaced project", e)
	}
	// Snapshot the original assembly again before removing all disposable source,
	// catalog, font, design, cache and adapter-workspace paths.
	for _, a := range []Outcome{chapter, control} {
		if _, e := store.Read(a.Artifact); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.RemoveAll(f.root); e != nil {
		t.Fatal(e)
	}
	for i := range results {
		r := &results[i]
		s := snapshots[r.Name]
		dir := t.TempDir()
		root, e := os.OpenRoot(dir)
		if e != nil {
			t.Fatal(e)
		}
		if _, e := s.Materialize(ctx, root); e != nil {
			t.Fatal(e)
		}
		_, binding, e := preparation.Load(root)
		root.Close()
		if e != nil {
			t.Fatal(e)
		}
		pdf := filepath.Join(dir, "relocated.pdf")
		runTool(os.Getenv("TYSE_P11_TYSE"), dir, append(binding.InputArgs(), "--output", pdf)...)
		runTool(os.Getenv("TYSE_P11_QPDF"), dir, "--check", pdf)
		if !bytes.Equal(read(t, pdf), pdfs[r.Name]) {
			t.Fatal("relocation changed PDF")
		}
		r.Relocated = true
		if keep != "" {
			put(t, filepath.Join(keep, r.Name+".pdf"), pdfs[r.Name])
			for _, n := range []string{"tyse-project.json", "document.html", "manifest.json", "fonts.yaml", "evidence/preparation.json", "design/resolved.json"} {
				put(t, filepath.Join(keep, r.Name, n), s.Files()[n])
			}
		}
	}
	if keep != "" {
		put(t, filepath.Join(keep, "report.json"), encoded(struct {
			Results              []result `json:"results"`
			PreparationToolCalls int      `json:"preparation_tool_calls"`
			SourcesRemoved       bool     `json:"sources_removed"`
		}{results, len(spy.calls) - calls, true}))
	}
	t.Log("chapter/base, chapter/derived and two-member control descriptors render; all relocate byte-identically after source/workspace removal; preparation calls no external tools")
}
