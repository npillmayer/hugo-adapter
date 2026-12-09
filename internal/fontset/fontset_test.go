package fontset

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Directory/metrics fixture only; real consumer tests use actual fixture fonts.
func fixtureFont(seed byte) []byte {
	tables := map[string][]byte{}
	for tag, n := range map[string]int{"head": 54, "hhea": 36, "hmtx": 4, "maxp": 32, "cmap": 4, "name": 6, "OS/2": 68, "post": 32, "glyf": 4, "loca": 4, "GSUB": 10, "GPOS": 10} {
		tables[tag] = make([]byte, n)
	}
	binary.BigEndian.PutUint32(tables["head"][12:], 0x5f0f3cf5)
	binary.BigEndian.PutUint16(tables["head"][18:], 1000)
	binary.BigEndian.PutUint16(tables["maxp"][4:], 1)
	binary.BigEndian.PutUint16(tables["hhea"][34:], 1)
	tables["name"][0] = seed
	tags := []string{}
	for tag := range tables {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	b := make([]byte, 12+16*len(tags))
	binary.BigEndian.PutUint32(b, 0x10000)
	binary.BigEndian.PutUint16(b[4:], uint16(len(tags)))
	for i, tag := range tags {
		e := b[12+i*16:]
		copy(e, tag)
		binary.BigEndian.PutUint32(e[8:], uint32(len(b)))
		binary.BigEndian.PutUint32(e[12:], uint32(len(tables[tag])))
		b = append(b, tables[tag]...)
	}
	return b
}
func diskWrite(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func diskRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type fakeCollector struct {
	t       *testing.T
	mode    string
	seed    byte
	calls   []process.Command
	changed func(process.Command)
}

func (f *fakeCollector) Run(ctx context.Context, c process.Command) process.ProcessResult {
	f.calls = append(f.calls, c)
	arg := func(key string) string {
		for i, a := range c.Args {
			if a == key && i+1 < len(c.Args) {
				return c.Args[i+1]
			}
		}
		return ""
	}
	summary := process.ProcessSummary{Status: "succeeded", Started: true, CleanupComplete: true}
	code := 0
	summary.ExitCode = &code
	var output []byte
	if c.Args[0] == "catalog" {
		if c.Args[1] == "refresh" {
			file := arg("--output")
			diskWrite(f.t, file, []byte(`{"SPFontsDataType":[]}`))
			output, _ = json.Marshal(refreshed{wireProvider(arg("--provider")), file, 0})
		} else {
			output, _ = json.Marshal(inspection{Provider: wireProvider(arg("--provider")), Path: arg("--input"), Entries: 0, Records: []catalogRecord{}})
		}
		if f.mode == "refresh-failed" {
			summary.Status = "failed"
			code = 2
		}
		if f.mode == "bad-catalog-report" {
			output = []byte(`{}`)
		}
	} else {
		if err := ctx.Err(); err != nil {
			summary.Status = "cancelled"
			code = 1
			return process.Result(summary, nil, nil, "")
		}
		req := arg("--requirements")
		roles, err := loadRequirements(diskRead(f.t, req))
		if err != nil {
			f.t.Fatal(err)
		}
		out := arg("--output")
		report := collectionReport{Publication: "published", MappingPath: filepath.Join(out, "fonts.yaml"), Entries: []entry{}, Created: []string{}}
		mapping := mapping{}
		seen := map[string]bool{}
		for i, r := range roles {
			data := fixtureFont(f.seed + byte(i))
			if r.Source.Path != "" {
				data = diskRead(f.t, filepath.Join(filepath.Dir(req), r.Source.Path))
			}
			if f.mode == "unsupported" {
				copy(data[12:16], "fvar")
			}
			n := "fonts/fontfind-" + string(contract.DigestBytes(data)) + ".ttf"
			diskWrite(f.t, filepath.Join(out, n), data)
			if !seen[n] {
				report.Created = append(report.Created, n)
			}
			seen[n] = true
			e := entry{Requirement: r.ID, Path: n, Source: resource{Path: "source.ttf", Provider: "fontconfig", Source: "filesystem", Origin: "source.ttf"}, Resource: resource{Path: n, Provider: "fontconfig", Source: "filesystem", Origin: "source.ttf"}}
			if r.Source.Find != nil {
				confidence := "HIGH"
				if f.mode == "moderate" {
					confidence = "MODERATE"
				}
				if f.mode == "low" {
					confidence = "LOW"
				}
				e.Match = &selection{Confidence: confidence, Explanation: "controlled match"}
			}
			if f.mode == "unexpected-preparation" {
				e.Preparation = &preparation{Face: 0, Backend: "unrequested"}
			}
			report.Entries = append(report.Entries, e)
			if r.ID == "default" {
				mapping.Default = n
			} else if strings.HasPrefix(r.ID, "fallbacks[") {
				mapping.Fallbacks = append(mapping.Fallbacks, n)
			} else {
				mapping.Rules = append(mapping.Rules, mappingRule{r.Source.Family, r.Source.Weight, r.Source.Slant, n})
			}
		}
		b := []byte("default: " + mapping.Default + "\n")
		if len(mapping.Fallbacks) > 0 {
			b = append(b, []byte("fallbacks:\n")...)
			for _, n := range mapping.Fallbacks {
				b = append(b, []byte("  - "+n+"\n")...)
			}
		}
		if len(mapping.Rules) > 0 {
			b = append(b, []byte("rules:\n")...)
			for _, r := range mapping.Rules {
				q, _ := json.Marshal(r.Family)
				b = append(b, []byte("  - family: "+string(q)+"\n    path: "+r.Path+"\n")...)
			}
		}
		diskWrite(f.t, filepath.Join(out, "fonts.yaml"), b)
		output, _ = json.Marshal(report)
		switch f.mode {
		case "late-error", "no-match", "preparation-failed":
			summary.Status = "failed"
			code = 2
		case "missing-report":
			output = nil
		case "truncated":
			summary.Truncated = true
		case "timeout":
			summary.Status = "timed_out"
			code = 1
		case "missing-font":
			_ = os.Remove(filepath.Join(out, report.Entries[len(report.Entries)-1].Path))
		case "symlink":
			n := filepath.Join(out, report.Entries[0].Path)
			_ = os.Rename(n, n+".original")
			if err := os.Symlink(n+".original", n); err != nil {
				f.t.Fatal(err)
			}
		case "input-change":
			diskWrite(f.t, req, []byte("changed"))
		}
	}
	if f.changed != nil {
		f.changed(c)
	}
	return process.Result(summary, output, []byte("private collector diagnostic"), "")
}

type fixture struct {
	t       *testing.T
	root    string
	service Service
	fake    *fakeCollector
	options Options
}

const findRequirements = "default:\n  find: {name: [Body]}\nfallbacks:\n  - find: {name: [Fallback]}\nrules:\n  - family: unused\n    find: {name: [Unused]}\n"

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	store, err := workspace.Open(filepath.Join(root, "work"), filepath.Join(root, "adapter.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	fake := &fakeCollector{t: t, seed: 1}
	f := &fixture{t: t, root: root, service: Service{store, fake}, fake: fake}
	f.options = Options{Target: Target{"publication", "book"}, Policy: HighOrModerate, Tool: project.ResolvedTool{Executable: "/bin/echo", Timeout: time.Second}, Catalogs: []Catalog{{Provider: "fontconfig", Path: filepath.Join(root, "saved.catalog")}}}
	diskWrite(t, f.options.Catalogs[0].Path, []byte("saved catalog"))
	f.options.Design = f.design(findRequirements, "p {margin:0}")
	return f
}
func (f *fixture) design(req, css string) workspace.ArtifactRef {
	t := f.t
	dir := filepath.Join(f.root, "editable-design")
	files := map[string][]byte{"requirements.yaml": []byte(req), "content.css": []byte(css), "pages.html": []byte(`<html><body><template data-type="page" id="book"><div class="tyse-page"><div class="tyse-main"></div></div></template></body></html>`), "body.ttf": fixtureFont(20)}
	d := printdesign.Definition{SchemaVersion: 1, Name: "book", Profile: contract.PreProfileV1, Settings: map[string]float64{"width": 600, "height": 800, "margin_top": 40, "margin_right": 40, "margin_bottom": 40, "margin_left": 40}, Template: "pages.html", Requirements: "requirements.yaml", ContentStyles: []string{"content.css"}, Files: map[string]contract.ContentDigest{}}
	for n, b := range files {
		diskWrite(t, filepath.Join(dir, n), b)
		d.Files[n] = contract.DigestBytes(b)
	}
	raw, _ := json.Marshal(d)
	file := filepath.Join(dir, "design.json")
	diskWrite(t, file, raw)
	s, err := printdesign.Resolve(context.Background(), printdesign.Reference{Name: "book", File: file, Revision: contract.DigestBytes(raw)})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.Retain(context.Background(), pipeline.Repository{Store: f.service.Store})
	if err != nil {
		t.Fatal(err)
	}
	return ref
}
func (f *fixture) plan() Plan {
	f.t.Helper()
	p, err := f.service.Plan(context.Background(), f.options)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}
func (f *fixture) apply(p Plan) *Accepted {
	f.t.Helper()
	a, err := f.service.Apply(context.Background(), f.options.Target, f.options.Design, f.options.Policy, p.Reference, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return a
}

func TestPlanApplyReuseAndReplacement(t *testing.T) {
	f := newFixture(t)
	p := f.plan()
	if p.Candidate.Delta.Status != "initial" || len(p.Candidate.Review.Faces) != 3 {
		t.Fatal("incomplete review")
	}
	if a, _, err := f.service.Current(f.options.Target); err != nil || a != nil {
		t.Fatal("plan accepted fonts")
	}
	diskWrite(t, f.options.Catalogs[0].Path, []byte("new catalog"))
	f.fake.seed = 50
	a := f.apply(p)
	count := len(f.fake.calls)
	if a.Review().Identity != p.Candidate.Review.Identity {
		t.Fatal("apply changed candidate")
	}
	if err := os.Remove(f.options.Catalogs[0].Path); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(f.root, "work", "jobs")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		same, err := f.service.Reuse(f.options.Target, f.options.Design, f.options.Policy)
		if err != nil || same.Reference() != a.Reference() {
			t.Fatalf("reuse: %v", err)
		}
	}
	if len(f.fake.calls) != count {
		t.Fatal("reuse invoked a tool")
	}
	style := f.design(findRequirements, "p {margin:8px}")
	if same, err := f.service.Reuse(f.options.Target, style, f.options.Policy); err != nil || same.Reference() != a.Reference() {
		t.Fatalf("spacing invalidated fonts: %v", err)
	}
	diskWrite(t, f.options.Catalogs[0].Path, []byte("updated catalog"))
	next := f.plan()
	if next.Candidate.Delta.Status != "changed" || len(next.Candidate.Delta.Changes) != 3 {
		t.Fatal("changed bytes not reported")
	}
	still, _, _ := f.service.Current(f.options.Target)
	if still.Reference() != a.Reference() {
		t.Fatal("reevaluation activated fonts")
	}
	b := f.apply(next)
	if b.Reference() == a.Reference() {
		t.Fatal("replacement not selected")
	}
	if old, err := f.service.OpenAccepted(a.Reference()); err != nil || old.Review().Identity != a.Review().Identity {
		t.Fatal("older accepted inputs pruned")
	}
	unchanged := f.plan()
	if unchanged.Candidate.Delta.Status != "unchanged" || f.apply(unchanged).Reference() != b.Reference() {
		t.Fatal("unchanged selection replaced accepted identity")
	}
	files := b.Files()
	if len(files) != 4 {
		t.Fatal("unused rules/fallbacks not captured")
	}
	delete(files, "fonts.yaml")
	if _, ok := b.Files()["fonts.yaml"]; !ok {
		t.Fatal("mutable accepted snapshot")
	}
}
func TestFailuresPreserveAcceptance(t *testing.T) {
	for _, mode := range []string{"no-match", "late-error", "preparation-failed", "missing-report", "unsupported", "low", "truncated", "timeout", "missing-font", "symlink", "input-change", "unexpected-preparation"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			a := f.apply(f.plan())
			f.fake.mode = mode
			if _, err := f.service.Plan(context.Background(), f.options); err == nil {
				t.Fatal("failed candidate accepted")
			}
			current, _, err := f.service.Current(f.options.Target)
			if err != nil || current.Reference() != a.Reference() {
				t.Fatalf("previous acceptance lost: %v", err)
			}
		})
	}
}
func TestModerateAndExplicitPaths(t *testing.T) {
	f := newFixture(t)
	f.fake.mode = "moderate"
	p := f.plan()
	for _, face := range p.Candidate.Review.Faces {
		if face.Confidence != "MODERATE" {
			t.Fatal("confidence hidden")
		}
	}
	f.apply(p)
	f.options.Design = f.design("default: {path: body.ttf}\n", "p {margin:0}")
	f.options.Catalogs = nil
	p = f.plan()
	if p.Candidate.Review.Faces[0].Confidence != "" {
		t.Fatal("invented explicit confidence")
	}
	f.apply(p)
}
func TestStalePlansRequirementsAndTampering(t *testing.T) {
	f := newFixture(t)
	p1, p2 := f.plan(), f.plan()
	a := f.apply(p1)
	if _, err := f.service.Apply(context.Background(), f.options.Target, f.options.Design, f.options.Policy, p2.Reference, nil); !errors.Is(err, workspace.ErrConflict) {
		t.Fatalf("stale plan: %v", err)
	}
	f.options.Design = f.design(strings.ReplaceAll(findRequirements, "Body", "Changed"), "p {margin:0}")
	if _, err := f.service.Reuse(f.options.Target, f.options.Design, f.options.Policy); !errors.Is(err, ErrOutdated) {
		t.Fatalf("requirements drift: %v", err)
	}
	if _, err := f.service.Apply(context.Background(), f.options.Target, f.options.Design, f.options.Policy, p1.Reference, nil); err == nil {
		t.Fatal("applied obsolete requirements")
	}
	p := f.plan()
	font := p.Candidate.Review.Faces[0].Path
	diskWrite(t, filepath.Join(f.root, "work", "font-candidates", p.Reference.ID, "project", font), []byte("tamper"))
	if _, err := f.service.Apply(context.Background(), f.options.Target, f.options.Design, f.options.Policy, p.Reference, nil); err == nil {
		t.Fatal("candidate tampering accepted")
	}
	current, _, err := f.service.Current(f.options.Target)
	if err != nil || current.Reference() != a.Reference() {
		t.Fatal("tampering changed acceptance")
	}
	diskWrite(t, filepath.Join(f.root, "work", "font-sets", a.Reference().ID, a.Review().Faces[0].Path), []byte("tamper"))
	count := len(f.fake.calls)
	if _, err := f.service.Reuse(f.options.Target, f.options.Design, f.options.Policy); err == nil {
		t.Fatal("corruption concealed")
	}
	if len(f.fake.calls) != count {
		t.Fatal("substituted corrupt font")
	}
}
func TestCancellationTargetAndRefreshIsolation(t *testing.T) {
	f := newFixture(t)
	p := f.plan()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.service.Apply(ctx, f.options.Target, f.options.Design, f.options.Policy, p.Reference, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	other := f.options.Target
	other.Publication = "other"
	if _, err := f.service.Apply(context.Background(), other, f.options.Design, f.options.Policy, p.Reference, nil); err == nil {
		t.Fatal("cross-target apply")
	}
	a := f.apply(p)
	before := len(f.fake.calls)
	ref, err := f.service.Refresh(context.Background(), f.options.Tool, "macos")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range f.fake.calls[before:] {
		if c.Args[0] != "catalog" {
			t.Fatal("refresh collected fonts")
		}
	}
	current, _, err := f.service.Current(f.options.Target)
	if err != nil || current.Reference() != a.Reference() {
		t.Fatal("refresh activated fonts")
	}
	f.options.Catalogs = []Catalog{{Provider: "macos", Snapshot: &ref}}
	f.plan()
	f.fake.mode = "refresh-failed"
	if _, err := f.service.Refresh(context.Background(), f.options.Tool, "macos"); err == nil {
		t.Fatal("refresh failure concealed")
	}
	if _, err := f.service.Refresh(context.Background(), f.options.Tool, "google"); err == nil {
		t.Fatal("unqualified provider executed")
	}
}
