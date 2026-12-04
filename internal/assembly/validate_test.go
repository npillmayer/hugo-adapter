package assembly

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/resources"
)

func validationSample(t *testing.T) (map[string][]byte, Expectation) {
	raw, m := sample(t, `<h2 id="map">Structure</h2><p><a href="#map">go</a><a href="https://other.test/">website</a></p><pre><code>&lt;p&gt; literal #map</code></pre>`)
	s := string(raw)
	s = strings.Replace(s, "<head>", `<head><meta charset="utf-8"><title>Fixture</title><meta name="tyse-page-template" content="book-a5">`, 1)
	s = strings.Replace(s, "<body>", `<body data-tyse-publication="book">`, 1)
	start, end := strings.Index(s, "<nav>"), strings.Index(s, "</nav>")+len("</nav>")
	s = s[:start] + fmt.Sprintf(`<nav data-tyse-toc="true"><ul class="tyse-toc"><li><a href="#%s">1. Chapter 1</a></li></ul></nav>`, m.Members[0].Anchor) + s[end:]
	s = strings.Replace(s, "<h1>Chapter 1</h1>", "<h1>1. Chapter 1</h1>", 1)
	css := []byte(`body { color: #000; }`)
	manifest, _ := json.Marshal(m)
	e := Expectation{Request: m.Request, BaseURL: "https://example.test/manual/", HTML: "_tyse/document.html", Manifest: "_tyse/manifest.json", Styles: []string{"tyse/print.css"}, StyleDigests: map[string]contract.FileRevision{"tyse/print.css": contract.FileHash(css)}, Validation: contract.StaticBasicV1, Normalization: contract.MemberDOMV1}
	return map[string][]byte{e.HTML: []byte(s), e.Manifest: manifest, e.Styles[0]: css}, e
}
func TestValidateCaptureAndSelection(t *testing.T) {
	files, e := validationSample(t)
	v, err := Validate(resources.MemoryReader(files), e)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Files) != 3 || v.Normalized.Digest == v.Normalized.RawDigest || len(v.Manifest.Members) != 1 || !strings.Contains(string(v.Normalized.HTML), "--map") {
		t.Fatal("wrong assembly")
	}
	files[e.HTML][0] = 0
	delete(files, e.Styles[0])
	if !bytes.HasPrefix(v.Files[e.HTML], []byte("<!DOCTYPE html>")) {
		t.Fatal("capture depends on mutable raw bytes")
	}
}
func TestRejectInvalidAssembly(t *testing.T) {
	for _, kind := range []string{"missing-manifest", "duplicate-key", "unknown-key", "wrong-request", "extra-member", "wrong-order", "root-member", "outside-catalog", "duplicate-catalog", "missing-style", "changed-style", "missing-html", "missing-marker", "duplicate-marker", "wrong-number", "wrong-toc", "extra-body", "extra-main", "nested-member", "wrong-wrapper", "broken-fragment", "duplicate-id", "script", "inline-style", "srcset", "missing-image"} {
		t.Run(kind, func(t *testing.T) {
			files, e := validationSample(t)
			s := string(files[e.HTML])
			var m contract.Manifest
			_ = json.Unmarshal(files[e.Manifest], &m)
			switch kind {
			case "missing-manifest":
				delete(files, e.Manifest)
			case "duplicate-key":
				files[e.Manifest] = append([]byte(`{"schema_version":1,`), files[e.Manifest][1:]...)
			case "unknown-key":
				files[e.Manifest] = append([]byte(`{"extra":true,`), files[e.Manifest][1:]...)
			case "wrong-request":
				m.Request.TOC = false
			case "extra-member":
				m.Members = append(m.Members, m.Members[0])
			case "wrong-order":
				m.Members[0].Path = "/book/other"
			case "root-member":
				m.Members[0].Role = "root"
			case "outside-catalog":
				m.Resolution.EligiblePaths = append(m.Resolution.EligiblePaths, "/book-other/x")
			case "duplicate-catalog":
				m.Resolution.EligiblePaths = append(m.Resolution.EligiblePaths, m.Resolution.EligiblePaths[0])
			case "missing-style":
				delete(files, e.Styles[0])
			case "changed-style":
				files[e.Styles[0]] = []byte("body {color:red}")
			case "missing-html":
				delete(files, e.HTML)
			case "missing-marker":
				s = strings.Replace(s, `<meta charset="utf-8">`, "", 1)
			case "duplicate-marker":
				s = strings.Replace(s, "<head>", `<head><meta charset="utf-8">`, 1)
			case "wrong-number":
				s = strings.Replace(s, "<h1>1.", "<h1>2.", 1)
			case "wrong-toc":
				s = strings.Replace(s, "<li><a href=\"#"+m.Members[0].Anchor, "<li><a href=\"#absent", 1)
			case "extra-body":
				s = strings.Replace(s, "</body>", "<p>extra</p></body>", 1)
			case "extra-main":
				s = strings.Replace(s, "</main>", "<p>extra</p></main>", 1)
			case "nested-member":
				s = strings.Replace(s, "</section>", `<section data-tyse-source="/book/nested"></section></section>`, 1)
			case "wrong-wrapper":
				s = strings.Replace(s, `data-tyse-number="1"`, `data-tyse-number="99"`, 1)
			case "broken-fragment":
				s = strings.Replace(s, `href="#map"`, `href="#absent"`, 1)
			case "duplicate-id":
				s = strings.Replace(s, "</section>", `<p id="map">extra</p></section>`, 1)
			case "script":
				s = strings.Replace(s, "</section>", "<script>dynamic()</script></section>", 1)
			case "inline-style":
				s = strings.Replace(s, "<h2 ", `<h2 style="background:url(x)" `, 1)
			case "srcset":
				s = strings.Replace(s, "</section>", `<img src="x.png" srcset="x.png 1x"></section>`, 1)
			case "missing-image":
				s = strings.Replace(s, "</section>", `<img src="missing.png"></section>`, 1)
			}
			if kind == "wrong-request" || kind == "extra-member" || kind == "wrong-order" || kind == "root-member" || kind == "outside-catalog" || kind == "duplicate-catalog" {
				files[e.Manifest], _ = json.Marshal(m)
			}
			if kind != "missing-html" {
				files[e.HTML] = []byte(s)
			}
			if _, err := Validate(resources.MemoryReader(files), e); err == nil {
				t.Fatal("invalid assembly accepted")
			}
		})
	}
}
