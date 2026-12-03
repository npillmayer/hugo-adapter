package project

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func ptr[T any](v T) *T { return &v }
func fixture(t *testing.T) *Document {
	t.Helper()
	b, err := os.ReadFile("testdata/chapter-2.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse(filepath.Join(t.TempDir(), "config", "tyse.yaml"), b)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func resolve(t *testing.T, d *Document) Resolved {
	t.Helper()
	r, err := d.Resolve([]string{"PATH=/usr/bin", "PRIVATE_TOKEN=never-print-me"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestChapter2Resolution(t *testing.T) {
	d := fixture(t)
	r := resolve(t, d)
	if r.Request.PublicationID != "starter-book" || r.Request.ProofID != "chapter-2" || r.Request.Language != "en" ||
		r.Request.IncludeRootContent || !r.Request.TOC || r.Request.ChapterNumbers != "authored" ||
		r.Request.Order != "navigation" || r.Request.OmittedReferences != "website" || r.Request.PageTemplate != "book-a5" ||
		len(r.Request.Selection.Paths) != 1 || r.Request.Selection.Paths[0] != "/book/02-structure" {
		t.Fatalf("wrong resolved proof: %+v", r.Request)
	}
	if err := r.Request.Validate(); err != nil {
		t.Fatal(err)
	}
	if r.Context.Source != filepath.Join(filepath.Dir(filepath.Dir(d.Path())), "site") || r.Context.Executable != "hugo" || r.Context.ConfigDir != "config" {
		t.Fatalf("wrong context: %+v", r.Context)
	}
	if _, err := os.Stat(r.Context.Source); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("fixture unexpectedly needs a real site")
	}
	if !strings.Contains(strings.Join(r.ExecutionEnvironment.Entries(), "\n"), "HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> /external/oink") {
		t.Fatal("replacement not explicit")
	}
	data, _ := json.Marshal(r)
	if bytes.Contains(data, []byte("never-print-me")) {
		t.Fatal("resolved report leaked inherited environment")
	}
}
func TestSelectionReplacementAndRootInheritance(t *testing.T) {
	d := fixture(t)
	next, err := d.EditProof("chapter-2", ProofEdit{Include: ptr([]string{"/book/03-customize", "/book/02-structure"})})
	if err != nil {
		t.Fatal(err)
	}
	r := resolve(t, next)
	if strings.Join(r.Request.Selection.Paths, ",") != "/book/02-structure,/book/03-customize" {
		t.Fatal("selection is not a normalized filter")
	}
	next, err = next.EditProof("chapter-2", ProofEdit{All: true, RootContent: ptr(InheritRoot)})
	if err != nil {
		t.Fatal(err)
	}
	r = resolve(t, next)
	if r.Request.Selection.Mode != "all" || r.Request.Selection.Paths != nil || !r.Request.IncludeRootContent || next.Settings().Proofs["chapter-2"].Include != nil {
		t.Fatal("all/inherit retained stale selection")
	}
	next, err = next.EditProof("chapter-2", ProofEdit{Include: ptr([]string{"/book/03-customize"}), TOC: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if next.Settings().Proofs["chapter-2"].All != nil || resolve(t, next).Request.TOC {
		t.Fatal("include did not replace all or false was lost")
	}
}
func TestRelevantRevisionOnly(t *testing.T) {
	d := fixture(t)
	base := resolve(t, d).Request.ConfigRevision
	unused, err := d.EditProof("spare", ProofEdit{TOC: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if resolve(t, unused).Request.ConfigRevision != base || unused.Settings().Active.Proof != "chapter-2" {
		t.Fatal("unrelated edit changed desired proof")
	}
	comment, err := Parse(d.Path(), append([]byte("# Another comment\n"), d.Bytes()...))
	if err != nil {
		t.Fatal(err)
	}
	if resolve(t, comment).Request.ConfigRevision != base {
		t.Fatal("comments changed semantic identity")
	}
	changed, err := d.EditPublication("starter-book", PublicationEdit{PageTemplate: ptr("book-b5")})
	if err != nil {
		t.Fatal(err)
	}
	if resolve(t, changed).Request.ConfigRevision == base {
		t.Fatal("publication edit did not change revision")
	}
	changed, err = d.EditSite(SiteEdit{ProcessEnvironment: []EnvironmentChange{{Name: "HUGO_MODULE_REPLACEMENTS", Action: "unset"}}}, filepath.Dir(d.Path()))
	if err != nil {
		t.Fatal(err)
	}
	if resolve(t, changed).Request.ConfigRevision == base {
		t.Fatal("context edit did not change revision")
	}
	other, err := d.Resolve([]string{"PATH=/usr/bin", "PRIVATE_TOKEN=changed"})
	if err != nil {
		t.Fatal(err)
	}
	if other.Request.ConfigRevision == base {
		t.Fatal("changed inherited context went undetected")
	}
}
func TestEnvironmentEditsAndRedaction(t *testing.T) {
	d := fixture(t)
	changes := []EnvironmentChange{{"GOWORK", "unset", ""}, {"HUGO_MODULE_WORKSPACE", "inherit", ""}, {"EMPTY", "set", ""}}
	next, err := d.EditSite(SiteEdit{ProcessEnvironment: changes}, filepath.Dir(d.Path()))
	if err != nil {
		t.Fatal(err)
	}
	env, err := next.Settings().Hugo.ProcessEnvironment.Apply([]string{"GOWORK=old", "HUGO_MODULE_WORKSPACE=inherited", "SECRET=hide-this"})
	if err != nil {
		t.Fatal(err)
	}
	entries := strings.Join(env.Entries(), "\n")
	if strings.Contains(entries, "GOWORK=") || !strings.Contains(entries, "HUGO_MODULE_WORKSPACE=inherited") || !strings.Contains(entries, "EMPTY=") {
		t.Fatal("set/unset/inherit mismatch")
	}
	b, _ := json.Marshal(env)
	for _, s := range []string{string(b), fmt.Sprint(env), fmt.Sprintf("%#v", env)} {
		if strings.Contains(s, "hide-this") {
			t.Fatal("environment leaked")
		}
	}
	if _, err := d.EditSite(SiteEdit{ProcessEnvironment: []EnvironmentChange{{"X", "set", "a"}, {"X", "unset", ""}}}, filepath.Dir(d.Path())); err == nil {
		t.Fatal("conflicting edits accepted")
	}
	reordered, err := next.Settings().Hugo.ProcessEnvironment.Apply([]string{"SECRET=hide-this", "HUGO_MODULE_WORKSPACE=inherited", "GOWORK=old"})
	if err != nil {
		t.Fatal(err)
	}
	if env.Identity() != reordered.Identity() {
		t.Fatal("environment ordering changed identity")
	}
}
func TestInvalidHandAndTypedEditsLeaveFileIntact(t *testing.T) {
	d := fixture(t)
	saved, err := d.Save()
	if err != nil {
		t.Fatal(err)
	}
	original := saved.Bytes()
	bad := []ProofEdit{{Include: ptr([]string{})}, {Include: ptr([]string{"/book/a", "/book/a"})},
		{All: true, Include: ptr([]string{"/book/a"})}, {Include: ptr([]string{"/book/../a"})}, {Publication: ptr("absent")}}
	for _, edit := range bad {
		if _, err := saved.EditProof("chapter-2", edit); err == nil {
			t.Fatal("invalid typed edit accepted")
		}
	}
	for name, b := range map[string][]byte{
		"schema":           bytes.Replace(original, []byte("schemaVersion: 1"), []byte("schemaVersion: 99"), 1),
		"duplicate":        append(bytes.Clone(original), []byte("schemaVersion: 1\n")...),
		"unknown":          append(bytes.Clone(original), []byte("typo: yes\n")...),
		"null":             bytes.Replace(original, []byte("includeRootContent: false"), []byte("includeRootContent: null"), 1),
		"coercion":         bytes.Replace(original, []byte("language: en"), []byte("language: 42"), 1),
		"bad bool":         bytes.Replace(original, []byte("includeRootContent: false"), []byte("includeRootContent: !!bool invalid"), 1),
		"integer overflow": bytes.Replace(original, []byte("schemaVersion: 1"), []byte("schemaVersion: !!int 999999999999999999999999999999"), 1),
		"alias":            bytes.Replace(original, []byte("root: /book"), []byte("root: &r /book"), 1),
		"multi":            append(bytes.Clone(original), []byte("---\nschemaVersion: 1\n")...),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(saved.Path(), b); err == nil {
				t.Fatal("invalid hand edit accepted")
			}
		})
	}
	current, _ := os.ReadFile(saved.Path())
	if !bytes.Equal(current, original) {
		t.Fatal("failed validation modified saved settings")
	}
}
func TestSaveConflictsAndComments(t *testing.T) {
	d, err := fixture(t).Save()
	if err != nil {
		t.Fatal(err)
	}
	a, err := Load(d.Path())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Load(d.Path())
	if err != nil {
		t.Fatal(err)
	}
	a, err = a.EditProof("chapter-2", ProofEdit{TOC: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	a, err = a.Save()
	if err != nil {
		t.Fatal(err)
	}
	if a.Revision() == d.Revision() || !bytes.Contains(a.Bytes(), []byte("Editing this profile must not select it.")) || !bytes.Contains(a.Bytes(), []byte("Omit the book's introductory body.")) {
		t.Fatal("revision/comments lost")
	}
	b, err = b.Use("spare")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = b.Save(); !errors.Is(err, workspace.ErrConflict) {
		t.Fatalf("stale save: %v", err)
	}
	if err := os.WriteFile(a.Path(), append(a.Bytes(), []byte("# external edit\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Save(); !errors.Is(err, workspace.ErrConflict) {
		t.Fatalf("manual conflict: %v", err)
	}
	if _, err := d.Save(); !errors.Is(err, workspace.ErrConflict) {
		t.Fatalf("old snapshot accepted: %v", err)
	}
}

func TestConcurrentSettingsSaves(t *testing.T) {
	d, err := fixture(t).Save()
	if err != nil {
		t.Fatal(err)
	}
	a, err := d.EditProof("chapter-2", ProofEdit{TOC: ptr(false)})
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Use("spare")
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, candidate := range []*Document{a, b} {
		wg.Add(1)
		go func(d *Document) { defer wg.Done(); <-start; _, err := d.Save(); results <- err }(candidate)
	}
	close(start)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, workspace.ErrBusy) && !errors.Is(err, workspace.ErrConflict) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("expected one committed edit, got %d", success)
	}
	loaded, err := Load(d.Path())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision() != contract.FileHash(a.Bytes()) && loaded.Revision() != contract.FileHash(b.Bytes()) {
		t.Fatal("save produced neither candidate")
	}
}
func TestSiteOnlySetupAndPathRules(t *testing.T) {
	base := t.TempDir()
	d, err := New(filepath.Join(base, "proof", "tyse.yaml"), Settings{Hugo: Hugo{Source: "../site", Environment: "development"}, WorkDir: "."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Resolve(nil); err == nil {
		t.Fatal("site-only settings pretended to have a proof")
	}
	d, err = d.EditPublication("book", PublicationEdit{Root: ptr("/book"), Language: ptr("en")})
	if err != nil {
		t.Fatal(err)
	}
	d, err = d.EditProof("all", ProofEdit{Publication: ptr("book"), All: true})
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings().Active.Proof != "" {
		t.Fatal("creation implicitly selected profile")
	}
	d, err = d.Use("all")
	if err != nil {
		t.Fatal(err)
	}
	d, err = d.EditSite(SiteEdit{Source: ptr("another-site"), Executable: ptr("bin/hugo"), ConfigFiles: ptr([]string{"a.yaml", "b.toml"})}, base)
	if err != nil {
		t.Fatal(err)
	}
	r := resolve(t, d)
	if r.Context.Source != filepath.Join(base, "another-site") || r.Context.Executable != filepath.Join(base, "bin/hugo") || strings.Join(r.Context.ConfigFiles, ",") != "a.yaml,b.toml" {
		t.Fatal("path/config order changed")
	}
	d, err = d.EditSite(SiteEdit{AutoConfig: true}, base)
	if err != nil {
		t.Fatal(err)
	}
	if len(resolve(t, d).Context.ConfigFiles) != 0 {
		t.Fatal("auto retained explicit files")
	}
	if _, err := d.EditSite(SiteEdit{WorkDir: ptr("another-site/output")}, base); err == nil {
		t.Fatal("managed output inside site accepted")
	}
	if err := os.Mkdir(filepath.Join(base, "another-site"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "another-site"), filepath.Join(base, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := d.EditSite(SiteEdit{WorkDir: ptr("alias/output")}, base); err == nil {
		t.Fatal("symlink overlap accepted")
	}
}
