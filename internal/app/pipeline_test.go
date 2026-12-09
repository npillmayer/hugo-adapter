package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

type stageFixture struct {
	store           *workspace.Store
	stages          Stages
	repo            pipeline.Repository
	fonts, prepared workspace.ArtifactRef
	dir             string
}

func newStageFixture(t *testing.T) stageFixture {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "work")
	s, err := workspace.Open(dir, filepath.Join(root, "adapter.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	f := stageFixture{store: s, stages: Stages{s}, repo: pipeline.Repository{Store: s}, dir: dir}
	legacy := workspace.ArtifactRef{Kind: "assemblies", ID: "legacy-assembly"}
	if err = s.Put(legacy, map[string][]byte{"result.json": []byte(`{"schema_version":1,"status":"validated"}`), "publication/document.html": []byte("old assembly bytes")}); err != nil {
		t.Fatal(err)
	}
	requirements := []byte("default: {path: body.ttf}\n")
	design := f.retain(t, pipeline.Record{Design: &pipeline.Design{Name: "book", Revision: contract.DigestBytes([]byte("definition")), Requirements: "requirements.yaml", Template: "pages.html", ContentStyles: []string{"publication.css"}, TemplateStyles: []string{}}}, map[string][]byte{"requirements.yaml": requirements, "pages.html": []byte("template"), "publication.css": []byte("pre {white-space:pre}")})
	candidate := f.retain(t, pipeline.Record{Candidate: &pipeline.FontCandidate{Design: design, Requirements: contract.DigestBytes(requirements), Policy: "fixture-policy", Tool: process.ToolIdentity{Path: "/fixture/fontfind", SHA256: contract.DigestBytes([]byte("fontfind"))}, Mapping: "fonts.yaml", Report: "report.json"}}, map[string][]byte{"fonts.yaml": []byte("default: fonts/body.ttf"), "fonts/body.ttf": []byte("font fixture"), "report.json": []byte("{}")})
	f.fonts = f.retain(t, pipeline.Record{Fonts: &pipeline.FontSet{Candidate: candidate, Requirements: contract.DigestBytes(requirements), Policy: "fixture-policy"}}, nil)
	files := map[string][]byte{"document.html": []byte("<p>Text</p>"), "fonts.yaml": []byte("default: fonts/body.ttf"), "fonts/body.ttf": []byte("font fixture"), "manifest.json": []byte("{}")}
	inv, _ := contract.Inventory(files)
	desc := contract.PreparedProject{SchemaVersion: 1, Generation: "fixture-project", HTML: "document.html", Styles: []string{}, Manifest: "manifest.json", Fonts: "fonts.yaml", Files: inv}
	files["tyse-project.json"], _ = json.Marshal(desc)
	f.prepared = f.retain(t, pipeline.Record{Prepared: &pipeline.Prepared{Assembly: legacy, Design: design, Fonts: f.fonts, Descriptor: "tyse-project.json"}}, files)
	return f
}
func (f stageFixture) retain(t *testing.T, r pipeline.Record, files map[string][]byte) workspace.ArtifactRef {
	t.Helper()
	r.SchemaVersion = 1
	r.Profile = contract.PreProfileV1
	ref, err := f.repo.Retain(context.Background(), r, files)
	if err != nil {
		t.Fatal(err)
	}
	return ref
}
func (f stageFixture) attempt(t *testing.T, state PipelineState, status string) workspace.ArtifactRef {
	t.Helper()
	id, _ := contract.NewRecipeID("controlled invocation")
	code := 0
	proc := process.ProcessSummary{Status: "succeeded", Started: true, ExitCode: &code, CleanupComplete: true}
	if status == "failed" {
		code = 7
		proc.Status = "failed"
	}
	a := pipeline.Attempt{Request: state.Request, Prepared: *state.Prepared, Invocation: process.Invocation{SchemaVersion: 1, Identity: id, Tool: process.ToolIdentity{Path: "/fixture/tyse", SHA256: contract.DigestBytes([]byte("tyse"))}, Directory: "/fixture", Environment: contract.EnvironmentHash([]byte("[]"))}, Status: status, Process: proc, Diagnostics: []contract.Diagnostic{}}
	return f.retain(t, pipeline.Record{Attempt: &a}, map[string][]byte{"stderr.log": []byte("private diagnostic")})
}
func TestPipelinePublicationAndSupersession(t *testing.T) {
	f := newStageFixture(t)
	ctx := context.Background()
	recipeA, _ := contract.NewRecipeID("A")
	state, rev, err := f.stages.Begin(ctx, "", recipeA)
	if err != nil {
		t.Fatal(err)
	}
	firstRequest := state.Request
	state, rev, err = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Fonts: &f.fonts, Prepared: &f.prepared})
	if err != nil {
		t.Fatal(err)
	}
	attempt := f.attempt(t, state, "succeeded")
	pdf := f.retain(t, pipeline.Record{PDF: &pipeline.PDF{Attempt: attempt, File: "book.pdf", Checks: []string{"fixture-validator"}}}, map[string][]byte{"book.pdf": []byte("%PDF-fixture; tests exercise storage, not PDF validation")})
	state, rev, err = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Attempt: &attempt, PDF: &pdf})
	if err != nil {
		t.Fatal(err)
	}
	if *state.PDF != pdf {
		t.Fatal("PDF not selected")
	}
	oldRev := rev
	recipeB, _ := contract.NewRecipeID("B")
	state, rev, err = f.stages.Begin(ctx, rev, recipeB)
	if err != nil {
		t.Fatal(err)
	}
	// Prepared B remains valid even when rendering B fails. A remains displayed.
	r, files, err := f.repo.Read(f.prepared)
	if err != nil {
		t.Fatal(err)
	}
	preparedB := f.retain(t, r, files)
	state, rev, err = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Prepared: &preparedB})
	if err != nil {
		t.Fatal(err)
	}
	failed := f.attempt(t, state, "failed")
	state, rev, err = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Attempt: &failed})
	if err != nil {
		t.Fatal(err)
	}
	if *state.PDF != pdf || *state.Prepared != preparedB || *state.Attempt != failed {
		t.Fatal("failure replaced publication or discarded prepared input")
	}
	if _, _, err = f.stages.Advance(ctx, oldRev, firstRequest, StageUpdate{PDF: &pdf}); !errors.Is(err, workspace.ErrConflict) {
		t.Fatal("competing revision accepted", err)
	}
	state, rev, err = f.stages.Begin(ctx, rev, recipeA)
	if err != nil {
		t.Fatal(err)
	}
	if state.Request == firstRequest {
		t.Fatal("A-B-A reused request token")
	}
	if _, _, err = f.stages.Advance(ctx, rev, firstRequest, StageUpdate{Attempt: &attempt, PDF: &pdf}); !errors.Is(err, ErrSuperseded) {
		t.Fatal("superseded render became current", err)
	}
	if _, _, err = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Attempt: &attempt, PDF: &pdf}); !errors.Is(err, ErrSuperseded) {
		t.Fatal("old result rebound to new request", err)
	}
	if _, _, err = f.repo.Read(pdf); err != nil {
		t.Fatal("older PDF lost its retained input graph", err)
	}
	if _, err = f.store.Read(workspace.ArtifactRef{Kind: "assemblies", ID: "legacy-assembly"}); err != nil {
		t.Fatal("legacy assembly invalidated", err)
	}
}
func TestPipelineInterruptionAndCorruption(t *testing.T) {
	f := newStageFixture(t)
	ctx := context.Background()
	recipe, _ := contract.NewRecipeID("A")
	state, rev, err := f.stages.Begin(ctx, "", recipe)
	if err != nil {
		t.Fatal(err)
	}
	state, rev, err = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Fonts: &f.fonts, Prepared: &f.prepared})
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	_, _, err = f.stages.change(cancelled, rev, func(s *PipelineState) error { cancel(); s.Prepared = nil; return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	got, sameRev, err := f.stages.Current()
	if err != nil || sameRev != rev || *got.Prepared != f.prepared {
		t.Fatal("interrupted update published partial state", err)
	}
	// A completed artifact without a selected reference is harmless after a crash.
	if _, err = f.repo.Retain(cancelled, pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, Fonts: &pipeline.FontSet{}}, nil); err == nil {
		t.Fatal("incomplete stage accepted")
	}
	partial := workspace.ArtifactRef{Kind: "prepared-projects", ID: "partial-stage"}
	if err = f.store.Put(partial, map[string][]byte{"a": []byte("file"), "a/b": []byte("cannot create child of file")}); err == nil {
		t.Fatal("incomplete write unexpectedly succeeded")
	}
	if _, err = f.store.Read(partial); err == nil {
		t.Fatal("partial artifact exposed")
	}
	fonts, _, err := f.repo.Read(f.fonts)
	if err != nil {
		t.Fatal(err)
	}
	candidate := fonts.Fonts.Candidate
	file := filepath.Join(f.dir, candidate.Kind, candidate.ID, "fonts/body.ttf")
	if err = os.WriteFile(file, []byte("corruption"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.repo.Read(f.prepared); err == nil {
		t.Fatal("transitively corrupted accepted font was trusted")
	}
	if _, _, err = f.stages.Current(); err == nil {
		t.Fatal("corrupted input graph selected as usable")
	}
}
func TestPipelineRejectsUnacceptedAndFailedPublication(t *testing.T) {
	f := newStageFixture(t)
	ctx := context.Background()
	recipe, _ := contract.NewRecipeID("A")
	state, rev, err := f.stages.Begin(ctx, "", recipe)
	if err != nil {
		t.Fatal(err)
	}
	set, _, err := f.repo.Read(f.fonts)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Fonts: &set.Fonts.Candidate}); err == nil {
		t.Fatal("candidate treated as accepted")
	}
	state, _, err = f.stages.Advance(ctx, rev, state.Request, StageUpdate{Fonts: &f.fonts, Prepared: &f.prepared})
	if err != nil {
		t.Fatal(err)
	}
	failed := f.attempt(t, state, "failed")
	_, err = f.repo.Retain(ctx, pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, PDF: &pipeline.PDF{Attempt: failed, File: "bad.pdf", Checks: []string{"fixture-check"}}}, map[string][]byte{"bad.pdf": []byte("%PDF-fixture")})
	if err == nil {
		t.Fatal("failed render accepted as PDF publication")
	}
}

func TestPipelineCompetingRequests(t *testing.T) {
	f := newStageFixture(t)
	other, err := workspace.OpenExisting(f.dir, filepath.Join(filepath.Dir(f.dir), "adapter.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i, stages := range []Stages{f.stages, {Store: other}} {
		wg.Add(1)
		go func(i int, s Stages) {
			defer wg.Done()
			<-start
			recipe, _ := contract.NewRecipeID(i)
			_, _, err := s.Begin(context.Background(), "", recipe)
			results <- err
		}(i, stages)
	}
	close(start)
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		} else if !errors.Is(err, workspace.ErrBusy) && !errors.Is(err, workspace.ErrConflict) {
			t.Fatal(err)
		}
	}
	if winners != 1 {
		t.Fatal("competing requests both committed", winners)
	}
	if _, _, err = f.stages.Current(); err != nil {
		t.Fatal("committed state incomplete", err)
	}
}
