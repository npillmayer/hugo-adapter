package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/app"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/render"
)

// Executable acceptance entry point: all site/theme/design/catalog/font inputs
// are copies; optional output retains reviewable PDFs and machine-readable receipts.
func TestRealPDFCLIMilestone(t *testing.T) {
	keys := []string{"TYSE_P13_HUGO", "TYSE_P13_SITE", "TYSE_P13_OINK", "TYSE_P13_TYSE", "TYSE_P13_FONTFIND", "TYSE_P13_QPDF", "TYSE_P13_BODY_FONT", "TYSE_P13_CODE_FONT"}
	for _, k := range keys {
		if os.Getenv(k) == "" {
			t.Skip("set all TYSE_P13 tool/site/theme/font inputs")
		}
		if !filepath.IsAbs(os.Getenv(k)) {
			t.Fatal("absolute fixture inputs required")
		}
	}
	site, theme := os.Getenv(keys[1]), os.Getenv(keys[2])
	beforeSite, beforeTheme := fixtureInventory(t, site), fixtureInventory(t, theme)
	toolDigests := map[string]contract.ContentDigest{}
	for _, k := range []string{keys[0], keys[3], keys[4], keys[5], keys[6], keys[7]} {
		toolDigests[os.Getenv(k)] = contract.DigestBytes(fixtureRead(t, os.Getenv(k)))
	}
	root := t.TempDir()
	// An explicit new disposable directory retains the live fixture for the P14
	// browser smoke test. Never use an existing directory or the original site.
	if retained := os.Getenv("TYSE_P14_FIXTURE"); retained != "" {
		if !filepath.IsAbs(retained) {
			t.Fatal("absolute new preview fixture directory required")
		}
		if err := os.Mkdir(retained, 0700); err != nil {
			t.Fatal(err)
		}
		root = retained
	}
	source, oink, work, file, binary, caller := filepath.Join(root, "site"), filepath.Join(root, "oink"), filepath.Join(root, "work"), filepath.Join(root, "adapter.yaml"), filepath.Join(root, "tyse-hugo"), filepath.Join(root, "caller")
	fixtureCopy(t, site, source)
	fixtureCopy(t, theme, oink)
	fixtureCopy(t, "../../integration/oink", filepath.Join(root, "integration"))
	fixtureCopy(t, "../../print-designs", filepath.Join(root, "designs"))
	build := exec.Command("go", "build", "-buildvcs=false", "-o", binary, "../../cmd/tyse-hugo")
	if b, e := build.CombinedOutput(); e != nil {
		t.Fatalf("build: %v %s", e, b)
	}
	for _, n := range []string{"caller", "tmp", "gocache", "gopath", "gomodcache"} {
		if e := os.Mkdir(filepath.Join(root, n), 0700); e != nil {
			t.Fatal(e)
		}
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "TMPDIR=" + filepath.Join(root, "tmp"), "GOCACHE=" + filepath.Join(root, "gocache"), "GOPATH=" + filepath.Join(root, "gopath"), "GOMODCACHE=" + filepath.Join(root, "gomodcache"), "GOENV=off", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "HUGO_MODULE_WORKSPACE=off", "HUGO_MODULE_PROXY=off", "TZ=UTC"}
	type receipt struct {
		Args   []string `json:"args"`
		Result Result   `json:"result"`
	}
	receipts := []receipt{}
	var previewProcess *cliPreview
	decode := func(want int, args []string, out, stderr []byte, err error) Result {
		t.Helper()
		code := 0
		if err != nil {
			exit, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		var r Result
		decoder := json.NewDecoder(bytes.NewReader(out))
		if e := decoder.Decode(&r); e != nil {
			t.Fatalf("%v JSON: %v %s %s", args, e, out, stderr)
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			t.Fatal("non-JSON stdout")
		}
		if code != want || r.ExitCode != want {
			t.Fatalf("%v: %d want %d\n%s\n%s", args, code, want, out, stderr)
		}
		if bytes.Contains(append(append([]byte{}, out...), stderr...), []byte("p13-secret-value")) {
			t.Fatal("private value leaked")
		}
		clean := append([]string{}, args...)
		for n, s := range clean {
			clean[n] = strings.ReplaceAll(s, "p13-secret-value", "<redacted>")
		}
		receipts = append(receipts, receipt{clean, r})
		return r
	}
	call := func(want int, args ...string) Result {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		c := exec.CommandContext(ctx, binary, append([]string{"--adapter-config", file, "--format=json"}, args...)...)
		c.Dir = caller
		c.Env = env
		var out, stderr bytes.Buffer
		c.Stdout = &out
		c.Stderr = &stderr
		err := c.Run()
		r := decode(want, args, out.Bytes(), stderr.Bytes(), err)
		if previewProcess != nil && (args[0] == "build" || args[0] == "prepare") {
			previewProcess.check(t, decodeData[app.WorkflowResult](t, r))
		}
		return r
	}
	call(0, "configure", "site", "--source", source, "--hugo-executable", os.Getenv(keys[0]), "--hugo-config", "hugo.yaml", "--environment", "development", "--work-dir", work, "--integration-dir", filepath.Join(root, "integration"), "--prepare-assembly", "--git-info=false", "--clock", "2026-12-09T12:00:00Z", "--base-url", "https://example.test/manual/", "--set-env", "HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> "+oink)
	call(0, "configure", "publication", "book", "--root", "/book", "--language", "en", "--page-template", "book-a5")
	call(0, "configure", "proof", "chapter-2", "--publication", "book", "--include", "/book/02-structure", "--root-content", "omit", "--toc=true")
	call(0, "configure", "use", "chapter-2")
	call(0, "configure", "design", "book-a5", "--file", filepath.Join(root, "designs/book-a5/design.json"))
	call(0, "configure", "publication", "book", "--print-design", "book-a5")
	for _, tool := range []struct{ name, key string }{{"tyse", keys[3]}, {"fontfind", keys[4]}, {"qpdf", keys[5]}} {
		call(0, "configure", "tool", tool.name, "--executable", os.Getenv(tool.key), "--tool-timeout", "45s", "--set-env", "PRIVATE_TOKEN=p13-secret-value")
	}
	catalog := filepath.Join(root, "saved-catalog.txt")
	restoreFonts := func() {
		body, code := filepath.Join(root, "font-sources/body.ttf"), filepath.Join(root, "font-sources/code.ttf")
		fixtureWrite(t, body, fixtureRead(t, os.Getenv(keys[6])))
		fixtureWrite(t, code, fixtureRead(t, os.Getenv(keys[7])))
		fixtureWrite(t, catalog, []byte(fmt.Sprintf("fontfind-fontconfig-v1\n%s\tGentium Plus\t80\t0\t0\tFalse\n%s\tInconsolata\t80\t0\t0\tFalse\n", body, code)))
	}
	restoreFonts()
	call(0, "configure", "fonts", "--catalog", "fontconfig="+catalog)
	call(0, "design", "inspect")
	firstFailure := call(3, "build") // an explicit applied Hugo plan is required
	if os.Getenv("TYSE_P14_PREVIEW") == "1" {
		previewProcess = startCLIPreview(t, binary, file, caller, env)
		previewProcess.check(t, decodeData[app.WorkflowResult](t, firstFailure))
	}
	p := decodeData[PlanView](t, call(0, "hugo", "plan"))
	call(0, "hugo", "apply", string(p.Plan.ID))
	call(3, "build") // planning never implicitly accepts fonts
	plan := decodeData[fontset.Plan](t, call(0, "fonts", "plan"))
	call(0, "fonts", "plan", "show", plan.Reference.ID)
	if decodeData[Status](t, call(0, "status")).Pipeline.Accepted != nil {
		t.Fatal("font plan implicitly applied")
	}
	call(0, "fonts", "apply", plan.Reference.ID)
	call(3, "prepare") // current assembly prerequisite
	assembled := decodeData[AssemblyView](t, call(0, "assemble"))
	prep := decodeData[app.WorkflowResult](t, call(0, "prepare"))
	if prep.Operation.Prepared == nil || prep.State.PDF != nil {
		t.Fatal("prepare rendered PDF")
	}
	base := decodeData[app.WorkflowResult](t, call(0, "build"))
	if !base.Published || base.Artifacts["pdf"] == "" {
		t.Fatal("base PDF not published")
	}
	firstFont := *base.Operation.Fonts
	basePDF := fixtureRead(t, base.Artifacts["pdf"])
	// Ordinary website output through the applied overlay matches a direct
	// baseline build using the same fixed clock/config, with the overlay removed.
	d, e := project.Load(file)
	if e != nil {
		t.Fatal(e)
	}
	resolved, e := d.Resolve(env)
	if e != nil {
		t.Fatal(e)
	}
	configs := []string{}
	for _, p := range resolved.Context.ConfigFiles {
		if filepath.Base(p) != "hugo.tyse.json" {
			configs = append(configs, p)
		}
	}
	baseline := filepath.Join(root, "website-baseline")
	hc := exec.Command(os.Getenv(keys[0]), "--source", source, "--config", strings.Join(configs, ","), "--configDir", "config", "--environment", "development", "--baseURL", "https://example.test/manual/", "--clock", "2026-12-09T12:00:00Z", "--cacheDir", filepath.Join(root, "baseline-cache"), "--destination", baseline)
	hc.Dir = caller
	hc.Env = resolved.ExecutionEnvironment.Entries()
	if b, e := hc.CombinedOutput(); e != nil {
		t.Fatalf("baseline: %v %s", e, b)
	}
	originalWeb := fixtureInventory(t, baseline)
	assembledWeb := fixtureInventory(t, assembled.Outcome.Result.Launch.Destination)
	for name, digest := range originalWeb {
		if assembledWeb[name] != digest {
			t.Fatal("ordinary website differs", name)
		}
	}
	// Source change makes prepare stale; build uses the same accepted bytes with
	// catalogs, original font files and fontfind all unavailable.
	content := filepath.Join(source, "content/book/02-structure.md")
	originalContent := fixtureRead(t, content)
	changedContent := append(append([]byte{}, originalContent...), []byte("\nP13 rebuild reuses the accepted font set.\n")...)
	fixtureWrite(t, content, changedContent)
	call(3, "prepare")
	if e := os.RemoveAll(filepath.Join(root, "font-sources")); e != nil {
		t.Fatal(e)
	}
	if e := os.Remove(catalog); e != nil {
		t.Fatal(e)
	}
	call(0, "configure", "tool", "fontfind", "--executable", filepath.Join(root, "missing-fontfind"))
	call(3, "fonts", "plan")
	rebuiltResult := call(0, "build")
	rebuilt := decodeData[app.WorkflowResult](t, rebuiltResult)
	if !rebuilt.Published || *rebuilt.Operation.Fonts != firstFont || bytes.Equal(basePDF, fixtureRead(t, rebuilt.Artifacts["pdf"])) {
		t.Fatal("content rebuild did not preserve fonts/change PDF")
	}
	for _, tool := range rebuiltResult.Tools {
		if strings.Contains(tool.Executable, "fontfind") {
			t.Fatal("build invoked discovery")
		}
	}
	// Named derived design gets its own explicit font acceptance.
	restoreFonts()
	call(0, "configure", "tool", "fontfind", "--executable", os.Getenv(keys[4]))
	call(0, "configure", "design", "my-book", "--file", filepath.Join(root, "designs/my-book/design.json"))
	call(0, "configure", "publication", "book", "--print-design", "my-book")
	call(0, "design", "inspect")
	call(3, "build")
	derivedPlan := decodeData[fontset.Plan](t, call(0, "fonts", "plan"))
	call(0, "fonts", "apply", derivedPlan.Reference.ID)
	derived := decodeData[app.WorkflowResult](t, call(0, "build"))
	if !derived.Published {
		t.Fatal("derived PDF not published")
	}
	good := fixtureRead(t, derived.Artifacts["pdf"])
	goodRef := *derived.State.PDF
	if previewProcess != nil {
		// Restart while multiple PDFs exist; historical range URLs must still work.
		observed := previewProcess.events
		previewProcess.stop()
		previewProcess = startCLIPreview(t, binary, file, caller, env)
		previewProcess.events = observed
		previewProcess.check(t, derived)
	}
	preserved := func() {
		t.Helper()
		s := decodeData[Status](t, call(0, "status"))
		if s.Pipeline.Render.State.PDF == nil || *s.Pipeline.Render.State.PDF != goodRef || !bytes.Equal(good, fixtureRead(t, derived.Artifacts["pdf"])) || s.Pipeline.Render.PDFMatchesLatest {
			t.Fatal("failed command replaced/mislabelled PDF", s.Pipeline)
		}
	}
	fixtureWrite(t, content, append(append([]byte{}, changedContent...), []byte("\n- Unsupported authored list\n")...))
	call(5, "build")
	preserved()
	fixtureWrite(t, content, changedContent)
	// Failed/timeout/cancelled children and mid-render source changes are driven
	// through the actual binary, with private diagnostics emitted by the helper.
	helper := filepath.Join(root, "controlled-tyse")
	setHelper := func(script string) {
		fixtureWrite(t, helper, []byte("#!/bin/sh\nprintf '%s\\n' \"$PRIVATE_TOKEN\" >&2\n"+script))
		if e := os.Chmod(helper, 0700); e != nil {
			t.Fatal(e)
		}
		call(0, "configure", "tool", "tyse", "--executable", helper)
	}
	setHelper("exit 17\n")
	failed := call(4, "build")
	if len(failed.Tools) != 1 || failed.Tools[0].Process.ExitCode == nil || *failed.Tools[0].Process.ExitCode != 17 {
		t.Fatal("child failure detail lost")
	}
	preserved()
	setHelper("exec /bin/sleep 20\n")
	call(0, "configure", "tool", "tyse", "--tool-timeout", "100ms")
	call(124, "build")
	preserved()
	ready := filepath.Join(root, "ready")
	setHelper("printf ready > \"$P13_READY\"\nexec /bin/sleep 20\n")
	call(0, "configure", "tool", "tyse", "--tool-timeout", "45s", "--set-env", "P13_READY="+ready)
	cc := exec.Command(binary, "--adapter-config", file, "--format=json", "build")
	cc.Dir = caller
	cc.Env = env
	var co, ce bytes.Buffer
	cc.Stdout = &co
	cc.Stderr = &ce
	if e = cc.Start(); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		if _, e = os.Stat(ready); e == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cc.Process.Kill()
			_ = cc.Wait()
			t.Fatalf("render helper not ready %s %s", &co, &ce)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e = cc.Process.Signal(os.Interrupt); e != nil {
		t.Fatal(e)
	}
	e = cc.Wait()
	cancelled := decode(130, []string{"build", "[SIGINT after render starts]"}, co.Bytes(), ce.Bytes(), e)
	if len(cancelled.Tools) != 1 || cancelled.Tools[0].Process.Status != "cancelled" || !cancelled.Tools[0].Process.CleanupComplete {
		t.Fatal("cancelled render not cleaned up")
	}
	preserved()
	setHelper("printf '\\nChanged during rendering.\\n' >> \"$P13_SOURCE\"\nexec \"$P13_REAL_TYSE\" \"$@\"\n")
	call(0, "configure", "tool", "tyse", "--set-env", "P13_SOURCE="+content, "--set-env", "P13_REAL_TYSE="+os.Getenv(keys[3]))
	call(3, "build")
	preserved()
	fixtureWrite(t, content, changedContent)
	// CLI saves use atomic replacement; returning to identical settings bytes
	// still invalidates the old render through the captured file identity.
	setHelper("set -e\n\"$P13_CLI\" --adapter-config \"$P13_SETTINGS\" configure proof chapter-2 --toc=false >/dev/null\n\"$P13_CLI\" --adapter-config \"$P13_SETTINGS\" configure proof chapter-2 --toc=true >/dev/null\nexec \"$P13_REAL_TYSE\" \"$@\"\n")
	call(0, "configure", "tool", "tyse", "--set-env", "P13_CLI="+binary, "--set-env", "P13_SETTINGS="+file)
	settingsBefore := fixtureRead(t, file)
	call(3, "build")
	preserved()
	if !bytes.Equal(settingsBefore, fixtureRead(t, file)) {
		t.Fatal("away-and-back fixture did not restore identical settings bytes")
	}
	call(0, "configure", "tool", "tyse", "--executable", os.Getenv(keys[3]))
	call(0, "configure", "tool", "qpdf", "--executable", filepath.Join(root, "missing-qpdf"))
	call(3, "build")
	preserved()
	call(0, "configure", "tool", "qpdf", "--executable", os.Getenv(keys[5]))
	// Missing design bytes and changed effective font requirements require
	// explicit author correction/review; neither is repaired by build.
	baseDefinition := filepath.Join(root, "designs/book-a5/design.json")
	baseRaw := fixtureRead(t, baseDefinition)
	fixtureWrite(t, baseDefinition, []byte("changed pin"))
	call(3, "build")
	preserved()
	fixtureWrite(t, baseDefinition, baseRaw)
	call(0, "configure", "publication", "book", "--print-design", "book-a5")
	reqFile := filepath.Join(root, "designs/book-a5/requirements.yaml")
	reqRaw := fixtureRead(t, reqFile)
	changedReq := bytes.Replace(reqRaw, []byte("Gentium Plus"), []byte("Gentium"), 1)
	fixtureWrite(t, reqFile, changedReq)
	var changedDesign printdesign.Definition
	if e = json.Unmarshal(baseRaw, &changedDesign); e != nil {
		t.Fatal(e)
	}
	changedDesign.Files["requirements.yaml"] = contract.DigestBytes(changedReq)
	changedRaw, e := json.Marshal(changedDesign)
	if e != nil {
		t.Fatal(e)
	}
	fixtureWrite(t, baseDefinition, changedRaw)
	call(0, "configure", "design", "book-a5", "--file", baseDefinition)
	call(3, "build")
	preserved()
	fixtureWrite(t, reqFile, reqRaw)
	fixtureWrite(t, baseDefinition, baseRaw)
	call(0, "configure", "design", "book-a5", "--file", baseDefinition)
	call(0, "configure", "publication", "book", "--print-design", "my-book")
	call(0, "configure", "proof", "chapter-2", "--toc=false")
	stale := call(3, "build")
	if len(stale.Processes) != 0 || len(stale.Tools) != 0 {
		t.Fatal("stale plan launched tools")
	}
	preserved()
	call(0, "configure", "proof", "chapter-2", "--toc=true")
	call(0, "recover")
	status := decodeData[Status](t, call(0, "status"))
	textCommand := exec.Command(binary, "--adapter-config", file, "status")
	textCommand.Dir = caller
	textCommand.Env = env
	textOutput, e := textCommand.CombinedOutput()
	if e != nil || !bytes.Contains(textOutput, []byte(goodRef.ID)) || bytes.Contains(textOutput, []byte("p13-secret-value")) {
		t.Fatal("text status disagrees/leaks", e)
	}
	// Restoring source bytes allows exact comparison of ordinary website outputs.
	fixtureWrite(t, content, originalContent)
	if !reflect.DeepEqual(beforeSite, fixtureInventory(t, site)) || !reflect.DeepEqual(beforeTheme, fixtureInventory(t, theme)) {
		t.Fatal("original inputs changed")
	}
	for name, digest := range toolDigests {
		if contract.DigestBytes(fixtureRead(t, name)) != digest {
			t.Fatal("tool/font source changed", name)
		}
	}
	output := os.Getenv("TYSE_P13_OUTPUT")
	if output != "" {
		if !filepath.IsAbs(output) {
			t.Fatal("absolute new output directory required")
		}
		if e = os.Mkdir(output, 0700); e != nil {
			t.Fatal(e)
		}
		pdfs := map[string][]byte{"chapter-base.pdf": basePDF, "chapter-rebuilt.pdf": fixtureRead(t, rebuilt.Artifacts["pdf"]), "chapter-derived.pdf": good}
		inventory := map[string]contract.ContentDigest{}
		validations := map[string]render.Validation{}
		for name, result := range map[string]app.WorkflowResult{"chapter-base": base, "chapter-rebuilt": rebuilt, "chapter-derived": derived} {
			attempt := result.State.Attempt
			if attempt == nil {
				t.Fatal("missing render attempt")
			}
			for _, kind := range []string{"launch", "validation"} {
				b := fixtureRead(t, filepath.Join(work, attempt.Kind, attempt.ID, kind+".json"))
				fixtureWrite(t, filepath.Join(output, name+"-"+kind+".json"), b)
				if kind == "validation" {
					var v render.Validation
					if e = json.Unmarshal(b, &v); e != nil {
						t.Fatal(e)
					}
					validations[name] = v
				}
			}
		}
		for name, b := range pdfs {
			fixtureWrite(t, filepath.Join(output, name), b)
			inventory[name] = contract.DigestBytes(b)
		}
		report := map[string]any{"schema_version": 1, "recorded_at": time.Now().UTC(), "go": runtime.Version(), "hugo": p.Plan.Basis.Tool, "upstream": p.Plan.Basis.Upstream, "commands": receipts, "pdfs": inventory, "pdf_validation": validations, "tool_and_font_digests": toolDigests, "status": status, "ordinary_website_files_unchanged": len(originalWeb), "original_site_unchanged": true, "original_theme_unchanged": true, "accepted_font_reused": firstFont, "checks": []string{"compiled CLI from unrelated cwd", "base/derived explicit font acceptance", "actual chapter PDF publication", "content edit with fontfind/catalog/font sources removed", "prepare rejects stale sources", "missing/stale Hugo plan", "unsupported preparation preserves PDF", "TySE exit17/timeout/SIGINT distinctions", "mid-render source edit rejects publication", "settings A-B-A rejects old render despite identical final bytes", "unavailable validator diagnosed", "changed design pin and font requirements rejected", "text/JSON stage identity agreement", "no private environment values exposed"}}
		b, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		fixtureWrite(t, filepath.Join(output, "report.json"), b)
		if previewProcess != nil {
			b, e = json.MarshalIndent(previewProcess.events, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			fixtureWrite(t, filepath.Join(output, "preview-observations.json"), b)
		}
	}
	if os.Getenv("TYSE_P14_FIXTURE") != "" {
		b, e := json.Marshal(env)
		if e != nil {
			t.Fatal(e)
		}
		fixtureWrite(t, filepath.Join(root, "fixture-environment.json"), b)
		t.Logf("Retained disposable preview fixture: %s", root)
	}
	t.Logf("CLI base/derived/rebuild PDFs; %d ordinary website files unchanged; pinned reuse and all failure controls passed", len(originalWeb))
}
