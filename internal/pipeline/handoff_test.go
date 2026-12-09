package pipeline_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/process"
)

// Explicit opt-in; ordinary assembly tests need no downstream tools or fonts.
// Inputs are read/captured; all collection/render output stays in t.TempDir.
func TestRealDigestHandoff(t *testing.T) {
	font, ff, tyse, template := os.Getenv("TYSE_P8_FONT"), os.Getenv("TYSE_P8_FONTFIND"), os.Getenv("TYSE_P8_TYSE"), os.Getenv("TYSE_P8_TEMPLATE")
	if font == "" || ff == "" || tyse == "" || template == "" {
		t.Skip("set TYSE_P8_FONT, TYSE_P8_FONTFIND, TYSE_P8_TYSE, TYSE_P8_TEMPLATE for disposable handoff")
	}
	root := filepath.Join(t.TempDir(), "working directory with spaces")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	read := func(p string) []byte {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	write := func(p string, b []byte) {
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	source := read(font)
	expectedSum := sha256.Sum256(source)
	expected := hex.EncodeToString(expectedSum[:])
	if string(contract.DigestBytes(source)) != expected {
		t.Fatal("ordinary SHA-256 disagrees")
	}
	write(filepath.Join(root, "body.ttf"), source)
	write(filepath.Join(root, "requirements.yaml"), []byte("default:\n  path: body.ttf\n"))
	project := filepath.Join(root, "project")
	run := func(exe string, args ...string) {
		t.Helper()
		r := (process.ProcessRunner{Timeout: 30 * time.Second}).Run(context.Background(), process.Command{Executable: exe, Dir: root, Env: []string{}, Args: args})
		if !r.Success() {
			t.Fatalf("controlled tool failed: %s: %s", r, string(r.Stderr()))
		}
	}
	run(ff, "collect", "--requirements", filepath.Join(root, "requirements.yaml"), "--output", project, "--json")
	fontname := "fonts/fontfind-" + expected + ".ttf"
	if got := read(filepath.Join(project, fontname)); string(got) != string(source) {
		t.Fatal("fontfind filename/bytes disagree with standard digest")
	}
	write(filepath.Join(project, "document.html"), []byte("<!doctype html><html><body><p>Digest handoff fixture.</p></body></html>"))
	write(filepath.Join(project, "publication.css"), []byte("body {font-size:16px;hyphens:none;}"))
	write(filepath.Join(project, "manifest.json"), []byte(`{"purpose":"P8 digest interoperability fixture"}`))
	files := map[string][]byte{}
	err := filepath.WalkDir(project, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(project, p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = read(p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	inv, err := contract.Inventory(files)
	if err != nil {
		t.Fatal(err)
	}
	desc := contract.PreparedProject{SchemaVersion: 1, Generation: "p8-digest-fixture", HTML: "document.html", Styles: []string{"publication.css"}, Manifest: "manifest.json", Fonts: "fonts.yaml", Files: inv}
	if err = desc.Validate(files); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(desc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "digest_scheme") {
		t.Fatal("consumer schema extended")
	}
	write(filepath.Join(project, "tyse-project.json"), b)
	write(filepath.Join(root, "pages.html"), read(template))
	relocated := filepath.Join(root, "relocated proof")
	if err = os.Rename(project, relocated); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(root, "body.ttf")); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "proof.pdf")
	run(tyse, "--publication", relocated, "--template", filepath.Join(root, "pages.html"), "--output", output)
	if !strings.HasPrefix(string(read(output)), "%PDF-") {
		t.Fatal("consumer did not publish PDF")
	}
	t.Log("Independent SHA-256, adapter inventory, fontfind filename and TySE v1 consumer agree:", expected)
}
