package plan

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/integration"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func p0(t *testing.T, name string) hugo.Object {
	t.Helper()
	v, err := hugo.DecodeConfig(read(t, filepath.Join("..", "..", "doc", "qualification", "p0", "raw", name)))
	if err != nil {
		t.Fatal(err)
	}
	return v.Raw
}
func TestQualifiedFormatDefaults(t *testing.T) {
	pkg, err := integration.Load(filepath.Join("..", "..", "integration", "oink"))
	if err != nil {
		t.Fatal(err)
	}
	config := p0(t, "config-candidate.json")
	formats, _ := object(config["outputformats"])
	for name, f := range pkg.Descriptor().Formats {
		if !same(fullFormat(f), formats[name]) {
			t.Fatalf("normalization differs from retained real Hugo output for %s", name)
		}
	}
	if same(raw(map[string]any{"large": json.Number("9007199254740993")}), raw(map[string]any{"large": json.Number("9007199254740992")})) {
		t.Fatal("large integer distinction lost")
	}
}
func TestProjectCollisionInventory(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "custom", "nested", "piece.html"), []byte("original"))
	put(t, filepath.Join(root, "public", "keep.txt"), []byte("keep"))
	put(t, filepath.Join(root, "public", "filtered.txt"), []byte("excluded"))
	mounts := []hugo.Object{{"source": raw("custom"), "target": raw("layouts")}, {"source": raw("public"), "target": raw("static"), "files": raw([]string{"keep.txt"})}, {"source": raw("absent"), "target": raw("layouts/missing")}}
	files, err := projectFiles(root, mounts)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].Virtual != "layouts/nested/piece.html" {
		t.Fatalf("incomplete collision evidence: %v", files)
	}
	put(t, filepath.Join(root, "custom", "nested", "piece.html"), []byte("changed"))
	after, err := projectFiles(root, mounts)
	if err != nil || same(files, after) {
		t.Fatal("layout drift not bound")
	}
	if err := os.Symlink(root, filepath.Join(root, "custom", "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := projectFiles(root, mounts); err == nil {
		t.Fatal("symlink traversal accepted")
	}
}
func TestRoutingScope(t *testing.T) {
	base := p0(t, "config-base.json")
	if _, err := routing(base); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"relativeurls", "canonifyurls", "defaultcontentlanguageinsubdir"} {
		c, _ := object(raw(base))
		c[key] = raw(true)
		if _, err := routing(c); err == nil {
			t.Fatal("unsupported routing accepted", key)
		}
	}
	for _, value := range []string{"relative/", "https://example.test/no-trailing", "https://user:password@example.test/"} {
		c, _ := object(raw(base))
		c["baseurl"] = raw(value)
		if _, err := routing(c); err == nil {
			t.Fatal("unsupported base URL accepted")
		}
	}
}
func TestSettingsLockSerializesSavedEdits(t *testing.T) {
	name := filepath.Join(t.TempDir(), "settings.yaml")
	put(t, name, []byte("original"))
	revision := contract.FileHash([]byte("original"))
	err := workspace.WithFileLock(name, func() error {
		_, err := workspace.AtomicFile(name, revision, []byte("changed"))
		if !errors.Is(err, workspace.ErrBusy) {
			t.Fatalf("settings lock not shared with Save: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(read(t, name)) != "original" {
		t.Fatal("locked setting changed")
	}
	if _, err := workspace.AtomicFile(name, revision, []byte("after")); err != nil {
		t.Fatal(err)
	}
}
