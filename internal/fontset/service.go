package fontset

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Service supervises explicit collection/refresh and manages accepted font references in Store.
// A nil Runner selects the shared process supervisor.
type Service struct {
	Store  *workspace.Store
	Runner process.Runner
}

// Catalog supplies a saved provider Path or a retained refresh Snapshot for one plan.
// Supply exactly one of Path or Snapshot; planning does not refresh implicitly.
type Catalog struct {
	Provider string
	Path     string
	Snapshot *workspace.ArtifactRef
}

// Options binds collection to an explicit target, captured design, policy, tool and catalog list.
type Options struct {
	Target   Target
	Design   workspace.ArtifactRef
	Policy   string
	Tool     project.ResolvedTool
	Catalogs []Catalog
}

// Failure reports a supervised font operation failure without exposing private output.
// Job identifies where private diagnostic files were retained.
type Failure struct {
	Job       workspace.Job
	Process   process.ProcessSummary
	Operation string
}

// Error returns a public operation/status description, excluding tool output.
func (f *Failure) Error() string {
	return fmt.Sprintf("fontfind %s failed (%s); private diagnostics retained in %s", f.Operation, f.Process.Status, f.Job.Generation)
}

func provider(p string) bool { return p == "fontconfig" || p == "macos" }
func write(root *os.Root, n string, b []byte) error {
	if !contract.ProjectPath(n) {
		return fmt.Errorf("invalid job path")
	}
	if err := root.MkdirAll(path.Dir(n), 0700); err != nil {
		return err
	}
	f, err := root.OpenFile(n, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	closed := f.Close()
	if err != nil {
		return err
	}
	return closed
}
func readLocal(name string) ([]byte, error) {
	if !filepath.IsAbs(name) {
		return nil, fmt.Errorf("absolute input path required")
	}
	root, err := os.OpenRoot(filepath.Dir(name))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return resources.DiskReader(root)(filepath.Base(name))
}
func executable(t project.ResolvedTool) (string, error) {
	if filepath.IsAbs(t.Executable) {
		return t.Executable, nil
	}
	if t.Executable == "" || strings.ContainsAny(t.Executable, `/\`) {
		return "", fmt.Errorf("invalid fontfind executable")
	}
	var search string
	for _, e := range t.Environment.Entries() {
		if strings.HasPrefix(e, "PATH=") {
			search = strings.TrimPrefix(e, "PATH=")
		}
	}
	for _, dir := range filepath.SplitList(search) {
		if !filepath.IsAbs(dir) {
			continue
		}
		p := filepath.Join(dir, t.Executable)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("fontfind executable not found in explicit environment")
}
func (s Service) run(ctx context.Context, job workspace.Job, tool project.ResolvedTool, dir, label string, args ...string) (process.Invocation, process.ProcessResult, error) {
	var in process.Invocation
	var result process.ProcessResult
	if tool.Timeout <= 0 {
		return in, result, fmt.Errorf("positive fontfind timeout required")
	}
	exe, err := executable(tool)
	if err != nil {
		return in, result, err
	}
	c := process.Command{Executable: exe, Dir: dir, Env: tool.Environment.Entries(), Args: args}
	in, err = process.Capture(c)
	if err != nil {
		return in, result, err
	}
	runner := s.Runner
	if runner == nil {
		runner = process.ProcessRunner{Timeout: tool.Timeout}
	}
	deadline, cancel := context.WithTimeout(ctx, tool.Timeout)
	defer cancel()
	result = runner.Run(deadline, c)
	for n, b := range map[string][]byte{label + "-stdout.json": result.Stdout(), label + "-stderr.log": result.Stderr()} {
		if err := s.Store.WriteJob(job, n, b); err != nil {
			return in, result, err
		}
	}
	if !completed(result.Summary) {
		return in, result, &Failure{job, result.Summary, label}
	}
	if err := deadline.Err(); err != nil {
		return in, result, err
	}
	after, err := process.Capture(c)
	if err != nil {
		return in, result, err
	}
	if after != in {
		return in, result, fmt.Errorf("fontfind executable/environment changed during invocation")
	}
	return in, result, nil
}

// Plan is the only font operation that collects. Catalogs and design bytes are
// copied first; every output and the report are captured before returning a plan.
// It neither changes an accepted reference nor grants refresh/download/FontTools.
func (s Service) Plan(ctx context.Context, o Options) (Plan, error) {
	var zero Plan
	if ctx == nil || !o.Target.valid() || o.Policy != HighOrModerate {
		return zero, fmt.Errorf("explicit target and supported acceptance policy required")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	design, err := printdesign.Open(s.repo(), o.Design)
	if err != nil {
		return zero, err
	}
	e := design.Evidence()
	if e.Name != o.Target.Design {
		return zero, fmt.Errorf("target does not name captured design")
	}
	inputs := design.Files()
	roles, err := loadRequirements(inputs[e.Requirements])
	if err != nil {
		return zero, err
	}
	find := false
	for _, r := range roles {
		find = find || r.Source.Find != nil
	}
	if find && len(o.Catalogs) == 0 {
		return zero, fmt.Errorf("discovery requires explicit saved catalogs")
	}
	if len(o.Catalogs) > 16 {
		return zero, fmt.Errorf("too many saved catalogs")
	}
	current, base, err := s.Current(o.Target)
	if err != nil {
		return zero, err
	}
	job, dir, err := s.Store.AllocateJob("fontfind")
	if err != nil {
		return zero, err
	}
	root, err := s.Store.OpenJobOutput(job)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	if err := root.Mkdir("design", 0700); err != nil {
		return zero, err
	}
	dr, err := root.OpenRoot("design")
	if err != nil {
		return zero, err
	}
	_, err = design.Materialize(ctx, dr)
	dr.Close()
	if err != nil {
		return zero, err
	}
	files := map[string][]byte{}
	catalogs := []CatalogEvidence{}
	args := []string{"collect", "--requirements", filepath.Join(dir, "design", e.Requirements), "--output", filepath.Join(dir, "project"), "--json"}
	for i, cat := range o.Catalogs {
		if !provider(cat.Provider) || (cat.Path == "") == (cat.Snapshot == nil) {
			return zero, fmt.Errorf("choose a supported saved catalog path or snapshot")
		}
		var data []byte
		if cat.Snapshot != nil {
			data, err = s.catalogBytes(*cat.Snapshot, cat.Provider)
		} else {
			data, err = readLocal(cat.Path)
		}
		if err != nil {
			return zero, err
		}
		n := fmt.Sprintf("catalogs/%02d.catalog", i)
		if err := write(root, n, data); err != nil {
			return zero, err
		}
		if _, err := s.inspectCatalog(ctx, job, o.Tool, dir, fmt.Sprintf("inspect-%02d", i), cat.Provider, filepath.Join(dir, n)); err != nil {
			return zero, err
		}
		files[n] = data
		catalogs = append(catalogs, CatalogEvidence{cat.Provider, n, contract.DigestBytes(data), cat.Snapshot})
		args = append(args, "--catalog", cat.Provider+":"+filepath.Join(dir, n))
	}
	in, result, err := s.run(ctx, job, o.Tool, dir, "collect", args...)
	if err != nil {
		return zero, err
	}
	// Verify the same owned output and all captured inputs after the child exits.
	verified, err := s.Store.OpenJobOutput(job)
	if err != nil {
		return zero, err
	}
	defer verified.Close()
	read := resources.DiskReader(verified)
	for n, want := range inputs {
		b, err := read("design/" + n)
		if err != nil || contract.DigestBytes(b) != contract.DigestBytes(want) {
			return zero, fmt.Errorf("design input changed during collection")
		}
	}
	for n, want := range files {
		b, err := read(n)
		if err != nil || contract.DigestBytes(b) != contract.DigestBytes(want) {
			return zero, fmt.Errorf("saved catalog changed during collection")
		}
	}
	mapping, err := read("project/fonts.yaml")
	if err != nil {
		return zero, err
	}
	paths, err := mappingPaths(mapping, roles)
	if err != nil {
		return zero, err
	}
	payload := map[string][]byte{"fonts.yaml": mapping}
	total := len(mapping)
	for _, n := range paths {
		if !contract.ProjectPath(n) || path.Dir(n) != "fonts" {
			return zero, fmt.Errorf("font mapping path escapes project")
		}
		if _, ok := payload[n]; ok {
			continue
		}
		b, err := read("project/" + n)
		if err != nil {
			return zero, err
		}
		total += len(b)
		if total > 128<<20 {
			return zero, fmt.Errorf("font set exceeds byte limit")
		}
		payload[n] = b
	}
	review, err := inspectCollection(o.Policy, filepath.Join(dir, "project"), roles, result.Stdout(), payload)
	if err != nil {
		return zero, err
	}
	if err := explicitBytes(roles, paths, inputs, payload); err != nil {
		return zero, err
	}
	var old *Review
	if current != nil {
		old = &current.review
	}
	c := Candidate{SchemaVersion: 1, Target: o.Target, Design: o.Design, Requirements: e.RequirementsDigest, Policy: o.Policy, BaseRevision: base, OutputDirectory: filepath.Join(dir, "project"), Invocation: in, Process: result.Summary, Catalogs: catalogs, Review: review, Delta: compare(old, review)}
	for n, b := range payload {
		files["project/"+n] = b
	}
	files["collection.json"] = result.Stdout()
	files["plan.json"], err = json.Marshal(c)
	if err != nil {
		return zero, err
	}
	ref, err := s.repo().Retain(ctx, pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, Candidate: &pipeline.FontCandidate{Design: o.Design, Requirements: c.Requirements, Policy: o.Policy, Tool: in.Tool, Mapping: "project/fonts.yaml", Report: "collection.json"}}, files)
	if err != nil {
		return zero, err
	}
	return Plan{ref, c}, nil
}

func explicitBytes(roles []role, paths []string, inputs, payload map[string][]byte) error {
	for i, r := range roles {
		if r.Source.Path == "" {
			continue
		}
		b, ok := inputs[r.Source.Path]
		if !contract.ProjectPath(r.Source.Path) || !ok || contract.DigestBytes(b) != contract.DigestBytes(payload[paths[i]]) {
			return fmt.Errorf("explicit source bytes differ from collected font: %s", r.ID)
		}
	}
	return nil
}
