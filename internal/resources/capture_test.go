package resources

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func pixels() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	return b.Bytes()
}
func font() []byte {
	b := make([]byte, 28)
	copy(b, []byte{0, 1, 0, 0})
	binary.BigEndian.PutUint16(b[4:6], 1)
	copy(b[12:], "test")
	binary.BigEndian.PutUint32(b[20:24], 28)
	return b
}

func TestCaptureNestedResourcesAndCycles(t *testing.T) {
	m := Mapping{"https://example.test/manual/"}
	files := map[string][]byte{
		"css/main.css":         []byte(`@import "nested/extra.css" screen; body { background: url(../img/a.png); } /* url(no.png) */ p:before { content: "url(also-no.png)"; }`),
		"css/nested/extra.css": []byte(`@import url("../main.css"); @font-face { font-family: Fixture; src: local("Fixture"), url(../../fonts/a.ttf) format("truetype"); }`),
		"img/a.png":            pixels(), "fonts/a.ttf": font(),
	}
	c, err := Collect(m, MemoryReader(files), []Reference{{"https://example.test/manual/_tyse/document.html", "../css/main.css", "css"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Files) != 4 || !c.LocalFonts {
		t.Fatalf("incomplete closure: %+v", c.Inventory)
	}
	files["img/a.png"][0] = 0
	if err := raster(c.Files["img/a.png"]); err != nil {
		t.Fatal("capture aliases mutable input", err)
	}
}
func TestUnsupportedDependenciesFail(t *testing.T) {
	for _, css := range []string{
		`@import "missing.css";`, `a{background:url(https://other.test/x.png)}`, `a{background:url(../../outside.png)}`, `a{background:url(data:image/png;base64,AAAA)}`,
		`a{background:url(x.svg)}`, `a{background:image-set("x.png" 1x)}`, `a{background:var(--image)}`, `a{background:u\72l(x.png)}`, `@unknown "x.css";`, `@import var(--sheet);`,
		`@charset "latin1";`, `a{background:url("x.png?v=1")}`, `a{background:url(x.png#x)}`, `a{background:url(%2e%2e/x.png)}`, `a{background:url("unterminated)}`, `/* unfinished`,
	} {
		t.Run(css, func(t *testing.T) {
			_, err := Collect(Mapping{"https://example.test/manual/"}, MemoryReader(map[string][]byte{"main.css": []byte(css)}), []Reference{{"", "main.css", "css"}})
			if err == nil {
				t.Fatal("accepted incomplete graph")
			}
		})
	}
}
func TestPublicationMapping(t *testing.T) {
	m := Mapping{"https://example.test/manual/"}
	for _, v := range []string{"/manual/img/a.png", "https://example.test/manual/img/a.png", "../img/a.png"} {
		loc, err := m.Resolve("https://example.test/manual/css/a.css", v)
		if err != nil || loc.Path != "img/a.png" {
			t.Fatal(v, loc, err)
		}
	}
	for _, v := range []string{"/outside.png", "//other.test/x.png", "/manual-other/x.png", "/manual/%2fetc", "/manual/%252e%252e/a", "/manual/x.png?", "file:///x.png", "/manual/x.png#id", "/manual/"} {
		if _, err := m.Resolve("", v); err == nil {
			t.Fatal("accepted", v)
		}
	}
}
func TestDiskReaderRejectsSymlinks(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "a.png"), pixels(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := DiskReader(root)("linked/a.png"); err == nil {
		t.Fatal("followed symlink")
	}
	if _, err := DiskReader(root)("../a.png"); err == nil {
		t.Fatal("escaped root")
	}
}

func TestTruncatedImageIsNotAValidResource(t *testing.T) {
	b := pixels()
	if err := raster(b[:len(b)-12]); err == nil {
		t.Fatal("accepted PNG missing its end chunk")
	}
}
