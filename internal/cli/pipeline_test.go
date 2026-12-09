package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/project"
)

func TestPipelineCLIConfiguration(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "adapter.yaml")
	call := func(want int, args ...string) Result {
		t.Helper()
		var out, errout bytes.Buffer
		code := Run(context.Background(), append([]string{"tyse-hugo", "--adapter-config", file, "--format=json"}, args...), []string{"PATH=/bin:/usr/bin"}, &out, &errout)
		if code != want {
			t.Fatalf("%v: %d want %d %s %s", args, code, want, &out, &errout)
		}
		if strings.Contains(out.String()+errout.String(), "p13-secret-value") {
			t.Fatal("secret exposed")
		}
		var r Result
		if e := json.Unmarshal(out.Bytes(), &r); e != nil {
			t.Fatal(e)
		}
		return r
	}
	source := filepath.Join(root, "site")
	if e := os.Mkdir(source, 0700); e != nil {
		t.Fatal(e)
	}
	call(0, "configure", "site", "--source", source, "--environment", "development", "--work-dir", filepath.Join(root, "work"))
	call(2, "configure", "tool", "tyse", "--executable", "tyse")
	design, err := filepath.Abs("../../print-designs/book-a5/design.json")
	if err != nil {
		t.Fatal(err)
	}
	call(0, "configure", "design", "book-a5", "--file", design)
	call(0, "design", "inspect", "book-a5")
	call(0, "configure", "tool", "qpdf", "--executable", "not-installed", "--tool-timeout", "12s", "--set-env", "TOKEN=p13-secret-value")
	call(0, "configure", "fonts", "--catalog", "fontconfig="+filepath.Join(root, "saved catalog.txt"))
	call(0, "configure", "publication", "book", "--root", "/book", "--language", "en", "--page-template", "book-a5", "--print-design", "book-a5")
	call(0, "configure", "proof", "chapter", "--publication", "book", "--include", "/book/02-structure")
	call(0, "configure", "use", "chapter")
	call(0, "configure", "show")
	r := call(0, "status")
	s := decodeData[Status](t, r)
	if s.Pipeline == nil || s.Pipeline.Desired == nil || s.Pipeline.Desired.DesignName != "book-a5" || s.Pipeline.Accepted != nil || s.Pipeline.Render != nil {
		t.Fatal("configuration activated stages", s)
	}
	d, err := project.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings().Pipeline.Tools.QPDF.ProcessEnvironment.Set["TOKEN"] != "p13-secret-value" {
		t.Fatal("lost private override")
	}
	before := append([]byte(nil), d.Bytes()...)
	call(2, "configure", "fonts", "--policy", "low")
	call(2, "configure", "fonts", "--catalog", "macos=file", "--clear-catalogs")
	call(2, "fonts", "apply", "../../escape")
	call(2, "build", "--timeout", "0s")
	d, err = project.Load(file)
	if err != nil || !bytes.Equal(before, d.Bytes()) {
		t.Fatal("failed edit mutated settings", err)
	}
}
