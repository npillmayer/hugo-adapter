package project

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

func TestPipelineExtensionPreservesAssemblyV1(t *testing.T) {
	root := t.TempDir()
	old := []byte(`# old assembly settings
schemaVersion: 1
hugo: {source: site, environment: development}
workDir: work
publications:
  book: {root: /book, language: en, pageTemplate: book-a5}
proofs:
  chapter: {publication: book, include: [/book/02-structure]}
active: {proof: chapter}
`)
	d, err := Parse(filepath.Join(root, "adapter.yaml"), old)
	if err != nil {
		t.Fatal(err)
	}
	before, err := d.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings().Pipeline != nil || string(d.Bytes()) != string(old) {
		t.Fatal("old settings migrated on read")
	}
	p := PipelineSettings{SchemaVersion: 1, ConsumerProfile: contract.PreProfileV1, Designs: map[string]DesignSource{"book-print": {File: "design/base.yaml", Revision: contract.DigestBytes([]byte("base"))}}, Tools: PipelineTools{TySE: ToolSettings{Executable: "bin/tyse", Timeout: "3m", ProcessEnvironment: Overrides{Set: map[string]string{"PRIVATE_TOKEN": "secret-value"}}}, Fontfind: ToolSettings{Executable: "fontfind"}}, Fonts: FontSettings{Catalogs: []CatalogSettings{{"fontconfig", "catalog.txt"}}}}
	next, err := d.SetPipeline(p)
	if err != nil {
		t.Fatal(err)
	}
	name := "book-print"
	next, err = next.EditPublication("book", PublicationEdit{PrintDesign: &name})
	if err != nil {
		t.Fatal(err)
	}
	after, err := next.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if before.Request.ConfigRevision != after.Request.ConfigRevision {
		t.Fatal("print setup changed Hugo assembly identity")
	}
	if next.Settings().SchemaVersion != 1 || !strings.Contains(string(next.Bytes()), "# old assembly settings") {
		t.Fatal("outer version or comments lost")
	}
	c, id, err := next.ResolvePipeline(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !id.Valid() || c.TySE.Executable != filepath.Join(root, "bin/tyse") || c.Fontfind.Executable != "fontfind" || c.Catalogs[0].Path != filepath.Join(root, "catalog.txt") {
		t.Fatal("pipeline path resolution", c)
	}
	b, _ := json.Marshal(c)
	if strings.Contains(string(b), "secret-value") || strings.Contains(fmt.Sprintf("%#v", c), "secret-value") {
		t.Fatal("execution environment leaked")
	}
	_, changed, err := next.ResolvePipeline([]string{"NEW_VALUE=changed"})
	if err != nil || changed == id {
		t.Fatal("environment not bound to pipeline recipe")
	}
	saved, err := next.Save()
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(saved.Path())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings().Publications["book"].PrintDesign != name {
		t.Fatal("pipeline settings not retained")
	}
	// qpdf is optional for existing assembly/font settings, but an explicitly
	// configured validator is resolved and included in the pipeline identity.
	p.Tools.QPDF = &ToolSettings{Executable: "bin/qpdf", Timeout: "20s"}
	withValidator, err := next.SetPipeline(p)
	if err != nil {
		t.Fatal(err)
	}
	resolved, validatorID, err := withValidator.ResolvePipeline(nil)
	if err != nil || resolved.QPDF == nil || resolved.QPDF.Executable != filepath.Join(root, "bin/qpdf") || validatorID == id {
		t.Fatal("validator settings not bound", err)
	}
	p.Tools.QPDF.Timeout = "invalid"
	if _, err = next.SetPipeline(p); err == nil {
		t.Fatal("invalid validator timeout accepted")
	}
	p.Tools.QPDF = nil
	p.Tools.TySE.Timeout = "invalid"
	if _, err = d.SetPipeline(p); err == nil {
		t.Fatal("invalid tool timeout accepted")
	}
	p.Tools.TySE.Timeout = "1m"
	p.ConsumerProfile = "pre-wrap"
	if _, err = d.SetPipeline(p); err == nil {
		t.Fatal("unsupported rendering profile accepted")
	}
	if _, _, err = d.ResolvePipeline(nil); err == nil {
		t.Fatal("assembly-only settings require no pipeline but cannot resolve one")
	}
}
