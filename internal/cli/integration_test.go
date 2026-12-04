package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func fixtureWrite(t *testing.T, name string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, b, 0600); err != nil {
		t.Fatal(err)
	}
}
func fixtureRead(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func fixtureCopy(t *testing.T, src, dst string) {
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
			return fmt.Errorf("nonregular fixture input: %s", rel)
		}
		fixtureWrite(t, filepath.Join(dst, rel), fixtureRead(t, name))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
func fixtureInventory(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("nonregular fixture input")
		}
		sum := sha256.Sum256(fixtureRead(t, name))
		files[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
func decodeData[T any](t *testing.T, r Result) T {
	t.Helper()
	b, err := json.Marshal(r.Data)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err = json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// TestRealCLIMilestone invokes the installed-shape executable from an unrelated
// directory. All mutable dependencies, configurations and outputs are copies.
// The optional report records the commands, IDs and checks from this run.
func TestRealCLIMilestone(t *testing.T) {
	exe, site, theme := os.Getenv("TYSE_P6_HUGO"), os.Getenv("TYSE_P6_SITE"), os.Getenv("TYSE_P6_OINK")
	if exe == "" || site == "" || theme == "" {
		t.Skip("set TYSE_P6_HUGO, TYSE_P6_SITE and TYSE_P6_OINK for the disposable CLI milestone")
	}
	for _, name := range []string{exe, site, theme} {
		if !filepath.IsAbs(name) {
			t.Fatal("absolute fixture paths required")
		}
	}
	originalSite, originalTheme := fixtureInventory(t, site), fixtureInventory(t, theme)
	root := t.TempDir()
	source := filepath.Join(root, "site")
	oink := filepath.Join(root, "oink")
	pkg := filepath.Join(root, "integration")
	work := filepath.Join(root, "work")
	file := filepath.Join(root, "adapter.yaml")
	binary := filepath.Join(root, "tyse-hugo")
	fixtureCopy(t, site, source)
	fixtureCopy(t, theme, oink)
	fixtureCopy(t, filepath.Join("..", "..", "integration", "oink"), pkg)
	copiedSite, copiedTheme := fixtureInventory(t, source), fixtureInventory(t, oink)
	build := exec.Command("go", "build", "-o", binary, "../../cmd/tyse-hugo")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("CLI build: %v %s", err, b)
	}
	for _, dir := range []string{"caller", "tmp", "gocache", "gopath", "gomodcache"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + filepath.Join(root, "tmp"), "GOCACHE=" + filepath.Join(root, "gocache"), "GOPATH=" + filepath.Join(root, "gopath"), "GOMODCACHE=" + filepath.Join(root, "gomodcache"), "GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "HUGO_MODULE_WORKSPACE=off", "HUGO_MODULE_PROXY=off", "TZ=UTC"}
	type receipt struct {
		Args       []string              `json:"args"`
		Exit       int                   `json:"exit_code"`
		Status     string                `json:"status"`
		Plan       contract.PlanID       `json:"plan_id,omitempty"`
		Generation contract.GenerationID `json:"generation,omitempty"`
	}
	receipts := []receipt{}
	call := func(want int, args ...string) Result {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		argv := append([]string{"--adapter-config", file, "--format=json"}, args...)
		cmd := exec.CommandContext(ctx, binary, argv...)
		cmd.Dir = filepath.Join(root, "caller")
		cmd.Env = env
		var out, stderr bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &stderr
		err := cmd.Run()
		code := 0
		if err != nil {
			var exit *exec.ExitError
			if !errorsAsExit(err, &exit) {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		raw := out.String()
		var r Result
		decoder := json.NewDecoder(&out)
		if err = decoder.Decode(&r); err != nil {
			t.Fatalf("%v JSON: %v stdout=%s stderr=%s", args, err, raw, &stderr)
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			t.Fatal("non-JSON stdout", raw)
		}
		if code != want || r.ExitCode != want {
			t.Fatalf("%v: status %d want %d\n%s\nstderr=%s", args, code, want, raw, &stderr)
		}
		if strings.Contains(raw+stderr.String(), "private-p6-token") {
			t.Fatal("private environment value leaked")
		}
		item := receipt{Args: argv, Exit: code, Status: r.Status}
		if r.Command == "hugo plan" && r.Status == "verified" {
			item.Plan = decodeData[PlanView](t, r).Plan.ID
		}
		if r.Command == "assemble" {
			item.Generation = decodeData[AssemblyView](t, r).Outcome.Generation
		}
		receipts = append(receipts, item)
		return r
	}
	call(0, "configure", "site", "--source", source, "--hugo-executable", exe, "--hugo-config", "hugo.yaml", "--environment", "development", "--work-dir", work, "--integration-dir", pkg, "--prepare-assembly", "--git-info=false", "--clock", "2026-12-04T12:00:00Z", "--base-url", "https://example.test/manual/", "--set-env", "HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> "+oink, "--set-env", "PRIVATE_TOKEN=private-p6-token")
	// Do not retain the secret test token in the acceptance report either.
	receipts[0].Args[len(receipts[0].Args)-1] = "PRIVATE_TOKEN=<redacted>"
	call(0, "configure", "publication", "starter-book", "--root", "/book", "--language", "en", "--order", "navigation", "--chapter-numbers", "authored", "--root-content", "include", "--page-template", "book-a5")
	call(0, "configure", "proof", "chapter-2", "--publication", "starter-book", "--include", "/book/02-structure", "--root-content", "omit", "--toc=true")
	if s := decodeData[Status](t, call(0, "status")); s.Desired != nil || s.Applied != nil {
		t.Fatal("implicit activation")
	}
	call(0, "configure", "use", "chapter-2")
	call(0, "inspect", "--source-only")
	call(0, "inspect")
	first := decodeData[PlanView](t, call(0, "hugo", "plan", "--details"))
	if first.Plan.State != "verified" || first.Overlay == "" || !first.MatchesDesired || first.Applied {
		t.Fatal("incomplete review")
	}
	if !bytes.Equal([]byte(first.Overlay), fixtureRead(t, first.Plan.Overlay)) {
		t.Fatal("review differs from candidate")
	}
	if s := decodeData[Status](t, call(0, "status")); s.Applied != nil || s.Assembly != nil || s.Inspection == nil || s.Planned == nil {
		t.Fatal("planning applied/built or lost records")
	}
	call(0, "hugo", "plan", "show", string(first.Plan.ID), "--details")
	call(2, "hugo", "apply")
	call(0, "hugo", "apply", string(first.Plan.ID))
	chapter := decodeData[AssemblyView](t, call(0, "assemble"))
	if !chapter.Outcome.Promoted || chapter.Outcome.Result == nil || len(chapter.Outcome.Result.Manifest.Members) != 1 || chapter.Outcome.Result.Manifest.Members[0].Number != "2" {
		t.Fatal("chapter assembly incorrect")
	}
	html := fixtureRead(t, chapter.Artifacts["html"])
	for _, text := range []string{"Understand the Structure", "--map", "navigation", "translations", "<pre><code"} {
		if !bytes.Contains(html, []byte(text)) {
			t.Fatalf("missing chapter content %s", text)
		}
	}
	current := func() []byte { return fixtureRead(t, filepath.Join(work, "state", "current-assembly.json")) }
	good := current()
	// A zero Hugo exit with a missing resource must still fail validation.
	content := filepath.Join(source, "content", "book", "02-structure.md")
	original := fixtureRead(t, content)
	fixtureWrite(t, content, append(append([]byte{}, original...), []byte("\n![Missing fixture image](/p6-missing.png)\n")...))
	failed := call(5, "assemble")
	if len(failed.Processes) == 0 || !bytes.Equal(good, current()) {
		t.Fatal("validation failure promoted")
	}
	fixtureWrite(t, content, original)
	call(0, "configure", "proof", "whole-book", "--publication", "starter-book", "--all", "--root-content", "inherit")
	if s := decodeData[Status](t, call(0, "status")); s.Desired.ProofID != "chapter-2" || !s.Applied.MatchesDesired {
		t.Fatal("unused proof invalidated active plan")
	}
	call(0, "configure", "use", "whole-book")
	stale := call(3, "assemble")
	if len(stale.Processes) != 0 || !bytes.Equal(good, current()) {
		t.Fatal("stale proof launched Hugo or promoted")
	}
	staleApply := decodeData[PlanView](t, call(3, "hugo", "apply", string(first.Plan.ID)))
	if staleApply.MatchesDesired || staleApply.Freshness != "stale" {
		t.Fatal("failed re-apply conflated applied and desired state")
	}
	s := decodeData[Status](t, call(0, "status"))
	if s.Desired.ProofID != "whole-book" || s.Applied.MatchesDesired || s.Assembly.Launch.Request.ProofID != "chapter-2" || s.Freshness != "not-rechecked" {
		t.Fatal("status conflated states")
	}
	// Text and JSON expose the same saved/applied/last-validated distinction.
	cmd := exec.Command(binary, "--adapter-config", file, "status")
	cmd.Dir = filepath.Join(root, "caller")
	cmd.Env = env
	text, err := cmd.CombinedOutput()
	if err != nil || !bytes.Contains(text, []byte("Desired: whole-book")) || !bytes.Contains(text, []byte("matches desired: false")) || !bytes.Contains(text, []byte(string(chapter.Outcome.Generation))) {
		t.Fatalf("text status %v %s", err, text)
	}
	for _, selection := range []string{"all", "two", "no-toc", "chapter"} {
		if selection != "all" {
			args := []string{"configure", "proof", "chapter-2", "--include", "/book/02-structure", "--root-content", "omit", "--toc=true"}
			if selection == "two" {
				args = append(args, "--include", "/book/03-customize")
			}
			if selection == "no-toc" {
				args[len(args)-1] = "--toc=false"
			}
			call(0, args...)
			call(0, "configure", "use", "chapter-2")
		}
		p := decodeData[PlanView](t, call(0, "hugo", "plan"))
		call(0, "hugo", "apply", string(p.Plan.ID))
		a := decodeData[AssemblyView](t, call(0, "assemble"))
		want := 1
		if selection == "all" {
			want = 5
		}
		if selection == "two" {
			want = 2
		}
		if !a.Outcome.Promoted || len(a.Outcome.Result.Manifest.Members) != want {
			t.Fatal(selection, "membership failed")
		}
		if selection == "two" && (a.Outcome.Result.Manifest.Members[0].Number != "2" || a.Outcome.Result.Manifest.Members[1].Number != "3") {
			t.Fatal("numbering changed")
		}
	}
	store, err := workspace.OpenExisting(work, file)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = os.RemoveAll(chapter.Outcome.Result.Launch.Destination); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Read(chapter.Outcome.Artifact); err != nil {
		t.Fatal("retained result depends on raw build", err)
	}
	// A missing member is diagnosed by the real selection-aware Hugo templates.
	good = current()
	call(0, "configure", "proof", "missing", "--publication", "starter-book", "--include", "/book/not-a-chapter")
	call(0, "configure", "use", "missing")
	missing := decodeData[PlanView](t, call(0, "hugo", "plan"))
	call(0, "hugo", "apply", string(missing.Plan.ID))
	failed = call(4, "assemble")
	nonzero := false
	for _, p := range failed.Processes {
		if p.ExitCode != nil && *p.ExitCode != 0 {
			nonzero = true
		}
	}
	if !nonzero || !bytes.Equal(good, current()) {
		t.Fatal("missing member failure lost exit status/current result")
	}
	call(0, "configure", "site", "--hugo-config", "hugo.yaml")
	unprepared := decodeData[PlanView](t, call(0, "hugo", "plan"))
	call(0, "hugo", "apply", string(unprepared.Plan.ID))
	missingCache := decodeData[AssemblyView](t, call(3, "assemble"))
	if missingCache.Outcome.Generation != "" || !bytes.Equal(good, current()) {
		t.Fatal("unprepared resource cache launched a build or promoted")
	}
	// Process controls exercise the actual executable's error/signal boundary,
	// separately from the real Hugo semantic checks above.
	helper := filepath.Join(root, "probe-helper")
	fixtureWrite(t, helper, []byte("#!/bin/sh\nprintf '%s\\n' \"$PRIVATE_TOKEN\" >&2\nexit 17\n"))
	if err = os.Chmod(helper, 0700); err != nil {
		t.Fatal(err)
	}
	call(0, "configure", "site", "--hugo-executable", helper)
	failed = call(4, "inspect")
	if len(failed.Processes) != 1 || failed.Processes[0].ExitCode == nil || *failed.Processes[0].ExitCode != 17 {
		t.Fatal("Hugo status 17 not preserved")
	}
	fixtureWrite(t, helper, []byte("#!/bin/sh\nif [ -n \"$P6_READY\" ]; then : > \"$P6_READY\"; fi\nsleep 30\n"))
	call(124, "inspect", "--timeout", "100ms")
	ready := filepath.Join(root, "ready")
	cancelCmd := exec.Command(binary, "--adapter-config", file, "--format=json", "inspect")
	cancelCmd.Dir = filepath.Join(root, "caller")
	cancelCmd.Env = append(append([]string{}, env...), "P6_READY="+ready)
	var cancelledOutput, cancelledStderr bytes.Buffer
	cancelCmd.Stdout = &cancelledOutput
	cancelCmd.Stderr = &cancelledStderr
	if err = cancelCmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, e := os.Stat(ready); e == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cancelCmd.Process.Kill()
			_ = cancelCmd.Wait()
			t.Fatal("helper did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err = cancelCmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	err = cancelCmd.Wait()
	exit, ok := err.(*exec.ExitError)
	var cancelled Result
	if !ok || exit.ExitCode() != 130 || json.Unmarshal(cancelledOutput.Bytes(), &cancelled) != nil || cancelled.ExitCode != 130 {
		t.Fatalf("cancel status: %v %s %s", err, &cancelledOutput, &cancelledStderr)
	}
	if len(cancelled.Processes) != 1 || cancelled.Processes[0].Status != "cancelled" || !cancelled.Processes[0].CleanupComplete {
		t.Fatal("cancelled child not cleaned up")
	}
	receipts = append(receipts, receipt{Args: []string{"inspect", "[SIGINT after probe start]"}, Exit: 130, Status: cancelled.Status})
	if !bytes.Equal(good, current()) {
		t.Fatal("failed probes changed current assembly")
	}
	for _, pair := range []struct {
		root   string
		before map[string]string
	}{{source, copiedSite}, {oink, copiedTheme}} {
		after := fixtureInventory(t, pair.root)
		for p, h := range after {
			// P5 retains Hugo's source lock during a build. Only an empty
			// lock file is permitted in this disposable source copy.
			if pair.root == source && p == ".hugo_build.lock" && len(fixtureRead(t, filepath.Join(source, p))) == 0 {
				continue
			}
			if pair.before[p] != h {
				t.Errorf("fixture changed/added: %s (%s -> %s)", filepath.Join(pair.root, p), pair.before[p], h)
			}
		}
		for p := range pair.before {
			if _, ok := after[p]; !ok {
				t.Errorf("fixture removed: %s", filepath.Join(pair.root, p))
			}
		}
	}
	if t.Failed() {
		t.FailNow()
	}
	if !reflect.DeepEqual(originalSite, fixtureInventory(t, site)) || !reflect.DeepEqual(originalTheme, fixtureInventory(t, theme)) {
		t.Fatal("original inputs changed")
	}
	report := map[string]any{"schema_version": 1, "recorded_at": time.Now().UTC(), "go": runtime.Version(), "platform": runtime.GOOS + "/" + runtime.GOARCH, "hugo": first.Plan.Basis.Tool, "package_digest": first.Plan.Basis.PackageDigest, "upstream": map[string]any{"owner": first.Plan.Basis.Upstream.Owner, "declared_version": first.Plan.Basis.Upstream.DeclaredVersion, "digest": first.Plan.Basis.Upstream.Digest}, "chapter_plan": first.Plan.ID, "chapter_generation": chapter.Outcome.Generation, "chapter_html_digest": chapter.Outcome.Result.HTMLDigest, "commands": receipts, "checks": []string{"CLI first-use chapter 2", "no implicit use/apply/build", "exact overlay review", "JSON and text state distinction", "changed proof rejected before Hugo", "Hugo nonzero status preserved", "zero-exit resource validation failure preserves current", "all/two/no-TOC/chapter controls", "authored numbering and prose/code/headings", "immutable artifact independent of raw build", "copied authored inputs/theme unchanged (empty Hugo build lock allowed)", "original site/theme inventories unchanged", "helper exit 17, timeout 124 and SIGINT 130", "failed re-apply does not claim desired compatibility"}, "deferred": []string{"typesetting", "fonts and pagination", "PDF and preview"}}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	reportPath := os.Getenv("TYSE_P6_REPORT")
	if reportPath == "" {
		reportPath = filepath.Join(root, "acceptance.json")
	}
	fixtureWrite(t, reportPath, append(b, '\n'))
	t.Logf("P6 acceptance report: %s; chapter plan %s; generation %s", reportPath, first.Plan.ID, chapter.Outcome.Generation)
}

func errorsAsExit(err error, target **exec.ExitError) bool {
	e, ok := err.(*exec.ExitError)
	*target = e
	return ok
}
