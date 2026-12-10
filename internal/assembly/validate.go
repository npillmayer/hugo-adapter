package assembly

import (
	"bytes"
	"fmt"
	"net/url"
	"reflect"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"golang.org/x/net/html"
)

// Expectation binds validation to a verified plan: exact request, locations, style pins and profiles.
type Expectation struct {
	Request        contract.Request
	BaseURL        string
	HTML, Manifest string
	Styles         []string
	StyleDigests   map[string]contract.FileRevision
	Validation     contract.ValidationProfile
	Normalization  contract.NormalizationProfile
}

// Validated contains normalized HTML and captured dependency bytes ready for guarded retention.
// The caller still owns input-freshness checks and selection of the current assembly.
type Validated struct {
	Manifest   contract.Manifest
	Normalized Normalized
	Files      map[string][]byte
	Resources  []resources.File
	Hyperlinks []string
	LocalFonts bool
}

func validateManifest(data []byte, e Expectation) (contract.Manifest, error) {
	var m contract.Manifest
	if err := contract.DecodeStrict(data, &m); err != nil {
		return m, err
	}
	if err := m.ValidateShape(); err != nil {
		return m, err
	}
	if !reflect.DeepEqual(m.Request, e.Request) {
		return m, fmt.Errorf("manifest request differs from verified plan")
	}
	mapping := resources.Mapping{BaseURL: e.BaseURL}
	loc, err := mapping.Resolve("", m.HTML)
	if err != nil || loc.Path != e.HTML {
		return m, fmt.Errorf("manifest HTML differs from locator")
	}
	if len(m.Styles) != len(e.Styles) {
		return m, fmt.Errorf("manifest styles differ from locator")
	}
	for i, s := range m.Styles {
		loc, err := mapping.Resolve("", s)
		if err != nil || loc.Path != e.Styles[i] {
			return m, fmt.Errorf("manifest style differs from locator")
		}
	}
	eligible := map[string]bool{}
	for _, p := range m.Resolution.EligiblePaths {
		if eligible[p] || p == e.Request.Root || !strings.HasPrefix(p, strings.TrimSuffix(e.Request.Root, "/")+"/") {
			return m, fmt.Errorf("invalid eligible catalog")
		}
		eligible[p] = true
	}
	requested := map[string]bool{}
	for _, p := range e.Request.Selection.Paths {
		if !eligible[p] {
			return m, fmt.Errorf("requested member is ineligible: %s", p)
		}
		requested[p] = true
	}
	expected := []string{}
	if e.Request.IncludeRootContent {
		expected = append(expected, e.Request.Root)
	}
	for _, p := range m.Resolution.EligiblePaths {
		if e.Request.Selection.Mode == "all" || requested[p] {
			expected = append(expected, p)
		}
	}
	if len(expected) == 0 || len(m.Members) != len(expected) {
		return m, fmt.Errorf("unexpected manifest member count")
	}
	urls, sources := map[string]bool{}, map[string]bool{}
	base, _ := url.Parse(e.BaseURL)
	for i, member := range m.Members {
		role := "chapter"
		if member.Path == e.Request.Root {
			role = "root"
		}
		if member.Path != expected[i] || member.Role != role || sources[member.Source] {
			return m, fmt.Errorf("manifest member sequence/metadata mismatch")
		}
		sources[member.Source] = true
		u, err := parseURL(member.SourceURL)
		if err != nil || u.ForceQuery || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
			return m, fmt.Errorf("unsupported member URL")
		}
		u = base.ResolveReference(u)
		if u.Scheme != base.Scheme || u.Host != base.Host || !strings.HasPrefix(u.Path, base.Path) || urls[u.String()] {
			return m, fmt.Errorf("ambiguous/outside member URL")
		}
		urls[u.String()] = true
	}
	return m, nil
}
func elements(n *html.Node) ([]*html.Node, error) {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.CommentNode || c.Type == html.TextNode && strings.TrimSpace(c.Data) == "" {
			continue
		}
		if c.Type != html.ElementNode {
			return nil, fmt.Errorf("unowned assembly text")
		}
		out = append(out, c)
	}
	return out, nil
}
func label(m contract.Member) string {
	if m.Number != "" {
		return m.Number + ". " + m.Title
	}
	return m.Title
}
func normalizedText(n *html.Node) string { return strings.Join(strings.Fields(textContent(n)), " ") }

func validateHTML(data []byte, m contract.Manifest, e Expectation) ([]resources.Reference, []string, error) {
	if err := checkSyntax(data); err != nil {
		return nil, nil, err
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	if err := checkParsedStructure(data, doc); err != nil {
		return nil, nil, err
	}
	var root, head, body, main, toc *html.Node
	doctypes := 0
	var sections []*html.Node
	ids := map[string]bool{}
	markers := map[string]int{}
	styles, links := []string{}, []string{}
	refs := []resources.Reference{}
	entry, err := (resources.Mapping{BaseURL: e.BaseURL}).URL(e.HTML)
	if err != nil {
		return nil, nil, err
	}
	err = walk(doc, func(n *html.Node) error {
		if n.Type == html.DoctypeNode {
			if n.Data != "html" || n.Parent != doc || len(n.Attr) != 0 {
				return fmt.Errorf("unsupported document type")
			}
			doctypes++
		}
		if n.Type != html.ElementNode {
			return nil
		}
		if n.Namespace != "" {
			return fmt.Errorf("unsupported namespace")
		}
		if id := attr(n, "id"); id != "" {
			if ids[id] {
				return fmt.Errorf("duplicate ID")
			}
			ids[id] = true
		}
		var slot **html.Node
		switch n.Data {
		case "html":
			slot = &root
		case "head":
			slot = &head
		case "body":
			slot = &body
		case "main":
			slot = &main
		}
		if slot != nil {
			if *slot != nil {
				return fmt.Errorf("duplicate envelope element")
			}
			*slot = n
		}
		if attr(n, "data-tyse-source") != "" {
			sections = append(sections, n)
		}
		for _, a := range n.Attr {
			if strings.HasPrefix(a.Key, "data-tyse-") {
				valid := a.Key == "data-tyse-publication" && n.Data == "body" || a.Key == "data-tyse-toc" && n.Data == "nav" || contains([]string{"data-tyse-source", "data-tyse-source-file", "data-tyse-source-url", "data-tyse-role", "data-tyse-number"}, a.Key) && n.Data == "section" && attr(n, "data-tyse-source") != ""
				if !valid {
					return fmt.Errorf("unexpected reserved marker")
				}
			}
		}
		if attr(n, "data-tyse-toc") != "" {
			if toc != nil || n.Data != "nav" || attr(n, "data-tyse-toc") != "true" {
				return fmt.Errorf("invalid contents marker")
			}
			toc = n
		}
		if n.Data == "meta" {
			if n.Parent != head {
				return fmt.Errorf("metadata outside document head")
			}
			key := attr(n, "name")
			value := attr(n, "content")
			if attr(n, "charset") != "" {
				key = "charset"
				value = strings.ToLower(attr(n, "charset"))
			}
			want := map[string]string{"charset": "utf-8", "tyse-config-revision": string(e.Request.ConfigRevision), "tyse-page-template": e.Request.PageTemplate, "tyse-normalization": string(e.Normalization)}
			if key == "generator" {
				if value != "Hugo 0.170.1" || markers[key] != 0 {
					return fmt.Errorf("unqualified generator marker")
				}
				markers[key]++
				return nil
			}
			if expected, ok := want[key]; !ok || value != expected {
				return fmt.Errorf("invalid document marker: %s", key)
			}
			markers[key]++
		}
		if n.Data == "link" {
			if n.Parent != head || attr(n, "rel") != "stylesheet" || attr(n, "href") == "" {
				return fmt.Errorf("unsupported link")
			}
			styles = append(styles, attr(n, "href"))
			refs = append(refs, resources.Reference{From: entry, URL: attr(n, "href"), Kind: "css"})
		}
		if n.Data == "img" {
			if attr(n, "src") == "" || attr(n, "longdesc") != "" || attr(n, "usemap") != "" {
				return fmt.Errorf("unsupported image reference")
			}
			refs = append(refs, resources.Reference{From: entry, URL: attr(n, "src"), Kind: "image"})
		}
		if n.Data == "a" && attr(n, "href") != "" {
			links = append(links, attr(n, "href"))
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if doctypes != 1 || root == nil || head == nil || body == nil || main == nil || head.Parent != root || body.Parent != root || main.Parent != body || attr(root, "lang") != e.Request.Language || attr(body, "data-tyse-publication") != e.Request.PublicationID {
		return nil, nil, fmt.Errorf("invalid document envelope")
	}
	for _, key := range []string{"charset", "tyse-config-revision", "tyse-page-template", "tyse-normalization"} {
		if markers[key] != 1 {
			return nil, nil, fmt.Errorf("missing/duplicate document marker: %s", key)
		}
	}
	hc, err := elements(head)
	if err != nil {
		return nil, nil, err
	}
	titles := 0
	for _, n := range hc {
		if n.Data == "title" {
			titles++
			if strings.TrimSpace(textContent(n)) == "" {
				return nil, nil, fmt.Errorf("empty title")
			}
		} else if n.Data != "meta" && n.Data != "link" {
			return nil, nil, fmt.Errorf("unowned head content")
		}
	}
	if titles != 1 || !reflect.DeepEqual(styles, m.Styles) {
		return nil, nil, fmt.Errorf("title/styles mismatch")
	}
	bc, err := elements(body)
	if err != nil {
		return nil, nil, err
	}
	if e.Request.TOC {
		if len(bc) != 2 || bc[0] != toc || bc[1] != main {
			return nil, nil, fmt.Errorf("contents/body mismatch")
		}
	} else if toc != nil || len(bc) != 1 || bc[0] != main {
		return nil, nil, fmt.Errorf("unexpected body content")
	}
	children, err := elements(main)
	if err != nil {
		return nil, nil, err
	}
	if len(children) != len(m.Members) || len(sections) != len(m.Members) {
		return nil, nil, fmt.Errorf("member count mismatch")
	}
	for i, n := range children {
		member := m.Members[i]
		if n != sections[i] || n.Data != "section" || attr(n, "id") != member.Anchor || attr(n, "data-tyse-source") != member.Path || attr(n, "data-tyse-source-file") != member.Source || attr(n, "data-tyse-source-url") != member.SourceURL || attr(n, "data-tyse-role") != member.Role || attr(n, "data-tyse-number") != member.Number {
			return nil, nil, fmt.Errorf("member wrapper mismatch")
		}
		var heading *html.Node
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode {
				heading = c
				break
			}
			if c.Type == html.TextNode && strings.TrimSpace(c.Data) != "" {
				return nil, nil, fmt.Errorf("text before member title")
			}
		}
		if heading == nil || heading.Data != "h1" || normalizedText(heading) != strings.Join(strings.Fields(label(member)), " ") {
			return nil, nil, fmt.Errorf("member title/number mismatch")
		}
	}
	if toc != nil {
		lists, err := elements(toc)
		if err != nil || len(lists) != 1 || lists[0].Data != "ul" || attr(lists[0], "class") != "tyse-toc" {
			return nil, nil, fmt.Errorf("invalid contents list")
		}
		items, err := elements(lists[0])
		if err != nil || len(items) != len(m.Members) {
			return nil, nil, fmt.Errorf("contents membership mismatch")
		}
		for i, li := range items {
			a, err := elements(li)
			if err != nil || li.Data != "li" || len(a) != 1 || a[0].Data != "a" || attr(a[0], "href") != "#"+m.Members[i].Anchor || normalizedText(a[0]) != strings.Join(strings.Fields(label(m.Members[i])), " ") {
				return nil, nil, fmt.Errorf("contents target/title mismatch")
			}
		}
	}
	err = walk(doc, func(n *html.Node) error {
		for _, a := range n.Attr {
			if idReferences[a.Key] {
				for _, id := range strings.Fields(a.Val) {
					if !ids[id] {
						return fmt.Errorf("unresolved ID reference")
					}
				}
			}
			if n.Data == "a" && a.Key == "href" {
				u, err := parseURL(a.Val)
				if err != nil {
					return err
				}
				if u.Scheme == "" && u.Host == "" && u.Path == "" {
					if u.RawQuery != "" || !ids[u.Fragment] {
						return fmt.Errorf("unresolved fragment")
					}
				}
			}
		}
		return nil
	})
	return refs, links, err
}

// Validate copies only the entry/manifest and the enumerated resource closure.
// It then repeats structural/resource checks against those captured bytes.
func Validate(read resources.Reader, e Expectation) (Validated, error) {
	var v Validated
	if e.Validation != contract.StaticBasicV1 || e.Normalization != contract.MemberDOMV1 {
		return v, fmt.Errorf("unsupported assembly profile")
	}
	manifest, err := read(e.Manifest)
	if err != nil {
		return v, fmt.Errorf("manifest: %w", err)
	}
	m, err := validateManifest(manifest, e)
	if err != nil {
		return v, fmt.Errorf("manifest: %w", err)
	}
	raw, err := read(e.HTML)
	if err != nil {
		return v, fmt.Errorf("HTML: %w", err)
	}
	n, err := NormalizeMembers(raw, m, e.BaseURL)
	if err != nil {
		return v, fmt.Errorf("normalization: %w", err)
	}
	refs, links, err := validateHTML(n.HTML, m, e)
	if err != nil {
		return v, fmt.Errorf("HTML: %w", err)
	}
	capture, err := resources.Collect(resources.Mapping{BaseURL: e.BaseURL}, read, refs)
	if err != nil {
		return v, err
	}
	for _, s := range e.Styles {
		digest, ok := e.StyleDigests[s]
		if !ok || contract.FileHash(capture.Files[s]) != digest {
			return v, fmt.Errorf("package stylesheet differs: %s", s)
		}
	}
	if _, ok := capture.Files[e.HTML]; ok {
		return v, fmt.Errorf("resource collides with HTML")
	}
	capture.Files[e.HTML] = append([]byte(nil), n.HTML...)
	capture.Files[e.Manifest] = append([]byte(nil), manifest...)
	copyReader := resources.MemoryReader(capture.Files)
	if _, err := validateManifest(capture.Files[e.Manifest], e); err != nil {
		return v, err
	}
	if _, _, err := validateHTML(capture.Files[e.HTML], m, e); err != nil {
		return v, err
	}
	check, err := resources.Collect(resources.Mapping{BaseURL: e.BaseURL}, copyReader, refs)
	if err != nil || !reflect.DeepEqual(check.Inventory, capture.Inventory) {
		return v, fmt.Errorf("captured resource validation failed: %v", err)
	}
	return Validated{m, n, capture.Files, capture.Inventory, links, capture.LocalFonts}, nil
}
