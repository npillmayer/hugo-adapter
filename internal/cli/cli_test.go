package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/project"
)

type runnerFunc func(context.Context, hugo.Command) hugo.ProcessResult

func (f runnerFunc) Run(ctx context.Context, c hugo.Command) hugo.ProcessResult { return f(ctx, c) }
func invoke(t *testing.T, file string, args ...string) (Result, string, string) {
	t.Helper()
	var out, errout bytes.Buffer
	argv := append([]string{"tyse-hugo", "--adapter-config", file, "--format", "json"}, args...)
	code := Run(context.Background(), argv, []string{"PRIVATE_TOKEN=never-print-this,including-comma"}, &out, &errout)
	var result Result
	dec := json.NewDecoder(&out)
	if err := dec.Decode(&result); err != nil {
		t.Fatalf("invalid JSON: %v %s %s", err, out.String(), errout.String())
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		t.Fatal("extra stdout data")
	}
	if code != result.ExitCode {
		t.Fatalf("status mismatch: %d %+v", code, result)
	}
	b, _ := json.Marshal(result)
	return result, string(b), errout.String()
}
func configured(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	file := filepath.Join(root, "adapter.yaml")
	r, _, _ := invoke(t, file, "configure", "site", "--source", filepath.Join(root, "site"), "--environment", "development", "--work-dir", filepath.Join(root, "work"), "--hugo-config", "hugo.yaml", "--prepare-assembly", "--git-info=false", "--clock", "2026-12-04T12:00:00Z", "--base-url", "https://example.test/manual/")
	if r.ExitCode != 0 {
		t.Fatalf("configure: %+v", r)
	}
	return file, root
}
func TestConfigurationWorkflowAndRedaction(t *testing.T) {
	file, root := configured(t)
	for _, args := range [][]string{
		{"configure", "publication", "book", "--root", "/book", "--language", "en", "--root-content", "include"},
		{"configure", "proof", "chapter", "--publication", "book", "--include", "/book/02-structure", "--root-content", "omit", "--toc=false"},
	} {
		r, _, _ := invoke(t, file, args...)
		if r.ExitCode != 0 {
			t.Fatalf("%v: %+v", args, r)
		}
	}
	d, _ := project.Load(file)
	if d.Settings().Active.Proof != "" {
		t.Fatal("configuration activated proof")
	}
	r, _, _ := invoke(t, file, "configure", "use", "chapter")
	if r.ExitCode != 0 {
		t.Fatal(r)
	}
	r, b, stderr := invoke(t, file, "configure", "site", "--set-env", "PRIVATE_TOKEN=never-print-this,including-comma")
	if r.ExitCode != 0 || strings.Contains(b+stderr, "never-print-this") {
		t.Fatal("private value leaked or edit failed", r)
	}
	d, _ = project.Load(file)
	if d.Settings().Hugo.ProcessEnvironment.Set["PRIVATE_TOKEN"] != "never-print-this,including-comma" {
		t.Fatal("slice flag split environment value")
	}
	r, b, stderr = invoke(t, file, "configure", "show")
	if r.ExitCode != 0 || strings.Contains(b+stderr, "never-print-this") {
		t.Fatal("show leaked environment")
	}
	before, _ := os.ReadFile(file)
	for _, args := range [][]string{
		{"configure", "proof", "chapter", "--all", "--include", "/book/02-structure"},
		{"configure", "proof", "chapter", "--include", "/book/02-structure", "--include", "/book/02-structure"},
		{"configure", "site", "--set-env", "PRIVATE_TOKEN=x", "--unset-env", "PRIVATE_TOKEN"},
		{"configure", "site", "--hugo-config-auto", "--hugo-config", "hugo.yaml"},
		{"configure", "site", "--clock", "yesterday"},
		{"configure", "proof", "chapter", "--all=false"},
		{"configure", "use"},
		{"assemble", "--include", "/book/03-customize"},
	} {
		r, _, _ := invoke(t, file, args...)
		if r.ExitCode != 2 {
			t.Fatalf("expected usage failure %v: %+v", args, r)
		}
		after, _ := os.ReadFile(file)
		if !bytes.Equal(before, after) {
			t.Fatal("failed command changed settings")
		}
	}
	r, _, _ = invoke(t, file, "configure", "proof", "chapter", "--all", "--root-content", "inherit")
	if r.ExitCode != 0 {
		t.Fatal(r)
	}
	d, _ = project.Load(file)
	p := d.Settings().Proofs["chapter"]
	if p.Include != nil || p.IncludeRootContent != nil || p.All == nil || !*p.All || p.TOC == nil || *p.TOC {
		t.Fatal("replace/inherit/omitted semantics failed")
	}
	r, _, _ = invoke(t, file, "status")
	if r.ExitCode != 0 {
		t.Fatal(r)
	}
	if _, err := os.Stat(filepath.Join(root, "work")); !os.IsNotExist(err) {
		t.Fatal("status initialized work storage")
	}
	// Immutable base input is owned, reusable and not multiplied on reconfiguration.
	previous := d.Settings().Hugo.AssemblyConfig
	r, _, _ = invoke(t, file, "configure", "site", "--prepare-assembly")
	if r.ExitCode != 0 {
		t.Fatal(r)
	}
	d, _ = project.Load(file)
	if len(d.Settings().Hugo.ConfigFiles) != 2 || d.Settings().Hugo.AssemblyConfig != previous {
		t.Fatal("preparation not idempotent")
	}
}

func TestPipelineSettingsRedactedByExistingShow(t *testing.T) {
	file, _ := configured(t)
	d, err := project.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	tool := project.ToolSettings{Executable: "not-installed", ProcessEnvironment: project.Overrides{Set: map[string]string{"TOKEN": "private-pipeline-token"}}}
	d, err = d.SetPipeline(project.PipelineSettings{SchemaVersion: 1, ConsumerProfile: contract.PreProfileV1, Designs: map[string]project.DesignSource{"base": {File: "not-installed.yaml", Revision: contract.DigestBytes([]byte("design"))}}, Tools: project.PipelineTools{TySE: tool, Fontfind: tool, QPDF: &tool}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Save(); err != nil {
		t.Fatal(err)
	}
	r, out, stderr := invoke(t, file, "configure", "show")
	if r.ExitCode != 0 || strings.Contains(out+stderr, "private-pipeline-token") || !strings.Contains(out, "redacted") {
		t.Fatal("pipeline environment leaked through assembly CLI", out, stderr)
	}
}
func TestSettingsPathAndSourceOnlyAreExplicit(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	// A parent's tyse.yaml is not searched from a nested invocation directory.
	if err := os.WriteFile("tyse.yaml", []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir("child", 0700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(root, "child"))
	r, _, _ := invoke(t, "tyse.yaml", "status")
	if r.ExitCode != 3 {
		t.Fatal(r)
	}
	file, fixture := configured(t)
	if err := os.MkdirAll(filepath.Join(fixture, "site"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fixture, "site", "hugo.yaml"), []byte("baseURL: https://example.test/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	calls := 0
	code := run(context.Background(), []string{"tyse-hugo", "--adapter-config", file, "--format=json", "inspect", "--source-only"}, nil, &out, &stderr, runnerFunc(func(context.Context, hugo.Command) hugo.ProcessResult { calls++; return hugo.ProcessResult{} }))
	if code != 0 || calls != 0 {
		t.Fatalf("source only %d %d %s %s", code, calls, &out, &stderr)
	}
	if _, err := os.Stat(filepath.Join(fixture, "work")); !os.IsNotExist(err) {
		t.Fatal("source-only initialized workspace")
	}
}
func TestCLIProcessStatusAndBadArguments(t *testing.T) {
	for _, args := range [][]string{{"unknown"}, {"hugo", "apply"}, {"--format", "bogus", "status"}, {"configure", "proof", "--no-such-flag", "private-argument"}} {
		r, b, e := invoke(t, filepath.Join(t.TempDir(), "none"), args...)
		if r.ExitCode != 2 {
			t.Fatal(args, r)
		}
		if strings.Contains(b+e, "private-argument") {
			t.Fatal("parser echoed private argv")
		}
	}
	exit := 17
	for _, tc := range []struct {
		status string
		want   int
	}{{"failed", 4}, {"timed_out", 124}, {"cancelled", 130}} {
		if got := classify(context.Background(), hugo.ErrIncomplete, []hugo.ProcessSummary{{Status: tc.status, ExitCode: &exit}}); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	file, _ := configured(t)
	var text bytes.Buffer
	code := Run(context.Background(), []string{"tyse-hugo", "--adapter-config", file, "status"}, nil, &text, io.Discard)
	if code != 0 || !strings.Contains(text.String(), "Desired: no proof selected") || !strings.Contains(text.String(), "External freshness: not-rechecked") {
		t.Fatal(code, text.String())
	}
}
