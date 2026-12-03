package assembly

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"golang.org/x/net/html"
)

func sample(t *testing.T, bodies ...string) ([]byte, contract.Manifest) {
	t.Helper()
	paths := []string{}
	members := []contract.Member{}
	for i := range bodies {
		p := fmt.Sprintf("/book/chapter-%d", i+1)
		paths = append(paths, p)
		anchor, _ := contract.Anchor("en", p)
		members = append(members, contract.Member{Path: p, Source: fmt.Sprintf("book/chapter-%d.md", i+1), SourceURL: fmt.Sprintf("/manual/book/chapter-%d/", i+1), Role: "chapter", Title: fmt.Sprintf("Chapter %d", i+1), Number: fmt.Sprint(i + 1), Anchor: anchor})
	}
	r, err := (contract.Request{SchemaVersion: 1, PublicationID: "book", ProofID: "test", Root: "/book", Language: "en", Order: "navigation", Selection: contract.Selection{Mode: "include", Paths: paths}, PageTemplate: "book-a5", ChapterNumbers: "authored", TOC: true, OmittedReferences: "website"}).WithRevision("normalization-test")
	if err != nil {
		t.Fatal(err)
	}
	m := contract.Manifest{SchemaVersion: 1, Request: r, Resolution: contract.Resolution{EligiblePaths: paths}, HTML: "/manual/_tyse/document.html", Styles: []string{"/manual/tyse/print.css"}, Members: members}
	var b strings.Builder
	fmt.Fprintf(&b, `<!doctype html><html lang="en"><head><meta name="tyse-normalization" content="raw"><meta name="tyse-config-revision" content="%s"><link rel="stylesheet" href="/manual/tyse/print.css"></head><body><nav>`, r.ConfigRevision)
	for _, member := range members {
		fmt.Fprintf(&b, `<a href="#%s">%s</a>`, member.Anchor, member.Title)
	}
	b.WriteString("</nav><main>")
	for i, member := range members {
		fmt.Fprintf(&b, `<section id="%s" data-tyse-source="%s" data-tyse-source-file="%s" data-tyse-source-url="%s" data-tyse-role="chapter" data-tyse-number="%s"><h1>%s</h1>%s</section>`, member.Anchor, member.Path, member.Source, member.SourceURL, member.Number, member.Title, bodies[i])
	}
	b.WriteString("</main></body></html>")
	return []byte(b.String()), m
}
func TestNormalizeSourceContextAndCode(t *testing.T) {
	raw, m := sample(t, `<h2 id="map">First</h2><p aria-labelledby="map"><a href="#map">local</a> <a href="../chapter-2/#map">selected</a> <a href="../omitted/#map">omitted</a> <a href="mailto:editor@example.test">mail</a></p><img src="images/one.png" alt="one"><pre><code>id="map" href="#map" &lt;a href="#map"&gt;
 literal &amp; text</code></pre>`, `<h2 id="map">Second</h2><p aria-describedby="map">other</p>`)
	before := bytes.Clone(raw)
	result, err := NormalizeMembers(raw, m, "https://example.test/manual/")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, before) || result.RawDigest != contract.FileHash(raw) || result.Digest != contract.FileHash(result.HTML) || result.Digest == result.RawDigest {
		t.Fatal("raw/final identity incorrect")
	}
	doc, err := html.Parse(bytes.NewReader(result.HTML))
	if err != nil {
		t.Fatal(err)
	}
	hrefs := map[string]bool{}
	ids := map[string]bool{}
	code := ""
	src := ""
	var refs []string
	_ = walk(doc, func(n *html.Node) error {
		ids[attr(n, "id")] = true
		hrefs[attr(n, "href")] = true
		if n.Data == "code" {
			code = textContent(n)
		}
		if n.Data == "img" {
			src = attr(n, "src")
		}
		for _, key := range []string{"aria-labelledby", "aria-describedby"} {
			if s := attr(n, key); s != "" {
				refs = append(refs, s)
			}
		}
		return nil
	})
	a, b := m.Members[0].Anchor+"--map", m.Members[1].Anchor+"--map"
	if !ids[a] || !ids[b] || !hrefs["#"+a] || !hrefs["#"+b] || !hrefs["https://example.test/manual/book/omitted/#map"] || !hrefs["mailto:editor@example.test"] {
		t.Fatalf("links/IDs lost: %v %v", ids, hrefs)
	}
	if src != "https://example.test/manual/book/chapter-1/images/one.png" || strings.Join(refs, " ") != a+" "+b {
		t.Fatal("source-relative URL or ID references lost")
	}
	if code != "id=\"map\" href=\"#map\" <a href=\"#map\">\n literal & text" {
		t.Fatalf("literal code changed: %q", code)
	}
	if _, err := NormalizeMembers(result.HTML, m, "https://example.test/manual/"); err == nil {
		t.Fatal("normalized twice")
	}
}
func TestNormalizationRejectsUnsupportedAndAmbiguousInput(t *testing.T) {
	for name, body := range map[string]string{
		"duplicate-id":        `<p id="same">one</p><p id="same">two</p>`,
		"duplicate-attribute": `<p id="a" id="b">x</p>`,
		"broken-fragment":     `<a href="#missing">x</a>`,
		"broken-idref":        `<p aria-labelledby="missing">x</p>`,
		"script":              `<script>alert(1)</script>`,
		"svg":                 `<svg></svg>`,
		"srcset":              `<img src="a.png" srcset="a.png 1x">`,
		"style":               `<p style="background:url(x)">x</p>`,
		"event":               `<p onclick="x()">x</p>`,
		"unbalanced":          `<p><b>x</p>`,
		"parser-repair":       `<p>one<p>two</p></p>`,
		"javascript":          `<a href="javascript:alert(1)">x</a>`,
		"data-resource":       `<img src="data:image/png;base64,abc">`,
		"remote-resource":     `<img src="https://other.test/x.png">`,
		"encoded-traversal":   `<img src="/manual/%2e%2e/outside.png">`,
		"nested-member":       `<section data-tyse-source="/book/fake"></section>`,
	} {
		t.Run(name, func(t *testing.T) {
			raw, m := sample(t, body)
			if result, err := NormalizeMembers(raw, m, "https://example.test/manual/"); err == nil || result.HTML != nil {
				t.Fatal("unsupported input accepted")
			}
		})
	}
	for _, kind := range []string{"wrapper", "source-url", "missing-member", "unexpected-member", "outside-base", "wrong-base", "ambiguous-source"} {
		t.Run(kind, func(t *testing.T) {
			raw, m := sample(t, `<p id="x">one</p>`, `<p id="x">two</p>`)
			base := "https://example.test/manual/"
			switch kind {
			case "wrapper":
				raw = bytes.Replace(raw, []byte(`data-tyse-role="chapter"`), []byte(`data-tyse-role="root"`), 1)
			case "source-url":
				m.Members[0].SourceURL = "/manual/book/wrong/"
			case "missing-member":
				m.Members = m.Members[:1]
			case "unexpected-member":
				raw = bytes.Replace(raw, []byte("</main>"), []byte("<p>unowned</p></main>"), 1)
			case "outside-base":
				m.Members[0].SourceURL = "/outside/"
			case "wrong-base":
				base = "https://example.test/manual"
			case "ambiguous-source":
				m.Members[1].SourceURL = m.Members[0].SourceURL
			}
			if _, err := NormalizeMembers(raw, m, base); err == nil {
				t.Fatal("inconsistent metadata accepted")
			}
		})
	}
}
