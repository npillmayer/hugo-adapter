package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/integration"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func TestRealPublishedResourceClosure(t *testing.T) {
	f := realFixture(t)
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	// A synthetic sfnt directory exercises byte capture, not font rendering.
	font := make([]byte, 28)
	copy(font, []byte{0, 1, 0, 0})
	binary.BigEndian.PutUint16(font[4:6], 1)
	copy(font[12:], "test")
	binary.BigEndian.PutUint32(font[20:24], 28)
	put(t, filepath.Join(f.site, "static/fixture/pixel.png"), img.Bytes())
	put(t, filepath.Join(f.site, "static/fixture/font.ttf"), font)
	put(t, filepath.Join(f.site, "static/fixture/main.css"), []byte(`@import "nested/extra.css"; body {background-image:url(pixel.png)}`))
	put(t, filepath.Join(f.site, "static/fixture/nested/extra.css"), []byte(`@import "../main.css"; @font-face { font-family: Fixture; src: local("Fixture"), url(../font.ttf) format("truetype"); }`))
	// This disposable package variant binds its own CSS digest before planning.
	style := filepath.Join(f.pkg, "static/tyse/print.css")
	css := append([]byte("@import \"../fixture/main.css\";\n"), read(t, style)...)
	put(t, style, css)
	var descriptor integration.Descriptor
	_ = json.Unmarshal(read(t, filepath.Join(f.pkg, "package.json")), &descriptor)
	descriptor.Files["static/tyse/print.css"] = contract.FileHash(css)
	put(t, filepath.Join(f.pkg, "package.json"), encoded(descriptor))
	chapter := filepath.Join(f.site, "content/book/02-structure.md")
	put(t, chapter, append(read(t, chapter), []byte("\nInline image: ![fixture](/fixture/pixel.png).\n")...))
	p := makePlan(t, f)
	if _, err := (plan.Service{}).Apply(context.Background(), f.settings, f.env, p.ID); err != nil {
		t.Fatal(err)
	}
	out, err := (Assembler{}).Assemble(context.Background(), f.settings, f.env, "")
	if err != nil || !out.Promoted {
		t.Fatalf("resource assembly: %+v %v", out, err)
	}
	store, err := workspace.OpenExisting(f.work, f.settings)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	files, err := store.Read(out.Artifact)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"fixture/main.css", "fixture/nested/extra.css", "fixture/font.ttf", "fixture/pixel.png"} {
		if len(files["publication/"+name]) == 0 {
			t.Fatal("uncaptured dependency", name)
		}
	}
	if !bytes.Equal(files["publication/fixture/font.ttf"], font) || !bytes.Equal(files["publication/fixture/pixel.png"], img.Bytes()) {
		t.Fatal("published bytes changed")
	}
	if !bytes.Contains(files["publication/_tyse/document.html"], []byte("https://example.test/manual/fixture/pixel.png")) {
		t.Fatal("image source context lost")
	}
	if err := os.RemoveAll(out.Result.Launch.Destination); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(f.site, "static/fixture/font.ttf"), []byte("changed"))
	if _, err := store.Read(out.Artifact); err != nil {
		t.Fatal("captured dependencies changed with raw/source", err)
	}
}
