// Package assembly validates and captures static Hugo output against a verified request.
//
// Validate consumes a bounded publication-relative reader and an Expectation from
// the overlay plan. It normalizes member IDs/links, checks the manifest and captures
// resources. Open and VerifyRetained recheck captured bytes without the live site.
// Callers must still guard source freshness and select the current assembly.
//
// Assembly acceptance is broader than the prepared renderer profile; captured
// images or font resources are not automatically admitted to typesetting.
package assembly

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"path"
	"strings"
	"unicode"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"golang.org/x/net/html"
)

// Normalized owns transformed HTML and distinct raw/normalized adapter byte revisions.
type Normalized struct {
	Profile   contract.NormalizationProfile
	RawDigest contract.FileRevision
	Digest    contract.FileRevision
	HTML      []byte
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func set(n *html.Node, key, value string) {
	for i := range n.Attr {
		if n.Attr[i].Key == key {
			n.Attr[i].Val = value
			return
		}
	}
	n.Attr = append(n.Attr, html.Attribute{Key: key, Val: value})
}
func walk(n *html.Node, fn func(*html.Node) error) error {
	if err := fn(n); err != nil {
		return err
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if err := walk(c, fn); err != nil {
			return err
		}
	}
	return nil
}
func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var allowedTags = words("html head meta title link body nav ul ol li main section article h1 h2 h3 h4 h5 h6 p pre code a em strong del s b i u blockquote span div hr br table caption colgroup col thead tbody tfoot tr th td dl dt dd img sub sup small abbr cite q kbd samp var time details summary")
var voidTags = words("meta link hr br col img")
var idReferences = words("aria-labelledby aria-describedby aria-controls aria-owns aria-flowto aria-details aria-errormessage aria-activedescendant headers for")

// HTML's parser recovers malformed markup. Require explicitly balanced tags
// and unique attributes first so recovery cannot silently move member content.
func checkSyntax(raw []byte) error {
	if len(raw) > 64<<20 {
		return fmt.Errorf("HTML exceeds normalization limit")
	}
	z := html.NewTokenizer(bytes.NewReader(raw))
	stack := []string{}
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return z.Err()
			}
			if len(stack) > 0 {
				return fmt.Errorf("unclosed HTML element")
			}
			return nil
		}
		switch kind {
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if !allowedTags[t.Data] {
				return fmt.Errorf("unsupported element: %s", t.Data)
			}
			seen := map[string]bool{}
			for _, a := range t.Attr {
				if seen[a.Key] {
					return fmt.Errorf("duplicate attribute: %s", a.Key)
				}
				seen[a.Key] = true
				if strings.HasPrefix(a.Key, "on") || a.Key == "style" || a.Key == "srcset" || a.Key == "ping" || a.Key == "srcdoc" || a.Key == "background" || a.Key == "http-equiv" || strings.Contains(a.Key, ":") {
					return fmt.Errorf("unsupported attribute: %s", a.Key)
				}
				if a.Key == "href" && t.Data != "a" && t.Data != "link" || a.Key == "src" && t.Data != "img" {
					return fmt.Errorf("unsupported URL attribute")
				}
			}
			if !voidTags[t.Data] {
				if kind == html.SelfClosingTagToken {
					return fmt.Errorf("self-closing non-void element")
				}
				stack = append(stack, t.Data)
			}
		case html.EndTagToken:
			t := z.Token()
			if len(stack) == 0 || stack[len(stack)-1] != t.Data {
				return fmt.Errorf("unbalanced element: %s", t.Data)
			}
			stack = stack[:len(stack)-1]
		}
	}
}

// Even balanced tags can trigger HTML recovery (nested p/a, foster parenting
// in tables). Refuse a changed element tree instead of transforming that repair.
func checkParsedStructure(raw []byte, doc *html.Node) error {
	type element struct {
		tag   string
		depth int
	}
	var expected, actual []element
	z := html.NewTokenizer(bytes.NewReader(raw))
	depth := 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			tag := z.Token().Data
			expected = append(expected, element{tag, depth})
			if !voidTags[tag] {
				depth++
			}
		} else if kind == html.EndTagToken {
			depth--
		}
	}
	var visit func(*html.Node, int)
	visit = func(n *html.Node, depth int) {
		if n.Type == html.ElementNode {
			actual = append(actual, element{n.Data, depth})
			depth++
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			visit(c, depth)
		}
	}
	visit(doc, 0)
	if len(actual) != len(expected) {
		return fmt.Errorf("HTML parser repaired element structure")
	}
	for i := range actual {
		if actual[i] != expected[i] {
			return fmt.Errorf("HTML parser moved element structure")
		}
	}
	return nil
}
func absoluteBase(base string) (*url.URL, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasSuffix(u.Path, "/") {
		return nil, fmt.Errorf("expected an absolute HTTP(S) publication base ending in /")
	}
	if path.Clean(u.Path)+"/" != u.Path && u.Path != "/" {
		return nil, fmt.Errorf("noncanonical publication base path")
	}
	return u, nil
}
func parseURL(value string) (*url.URL, error) {
	if strings.ContainsAny(value, "\\\x00\r\n\t") || strings.TrimSpace(value) != value {
		return nil, fmt.Errorf("unsupported URL spelling")
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || (u.Opaque != "" && u.Scheme != "mailto" && u.Scheme != "tel") {
		return nil, fmt.Errorf("invalid URL")
	}
	if u.Scheme != "" && u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "mailto" && u.Scheme != "tel" {
		return nil, fmt.Errorf("unsupported URL scheme")
	}
	// Avoid browser/server disagreement about encoded path separators or dot
	// segments; ordinary literal ../ references are resolved in source context.
	if u.RawPath != "" {
		escaped := strings.ToLower(u.RawPath)
		if strings.Contains(escaped, "%2f") || strings.Contains(escaped, "%5c") {
			return nil, fmt.Errorf("encoded URL separator")
		}
		for _, part := range strings.Split(u.Path, "/") {
			if part == "." || part == ".." {
				return nil, fmt.Errorf("encoded dot segment")
			}
		}
	}
	return u, nil
}
func urlKey(u *url.URL) string  { c := *u; c.Fragment = ""; c.RawFragment = ""; return c.String() }
func fragment(id string) string { return (&url.URL{Fragment: id}).String() }
func textContent(n *html.Node) string {
	var b strings.Builder
	_ = walk(n, func(n *html.Node) error {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		return nil
	})
	return b.String()
}

// NormalizeMembers trusts no source URL reconstructed from a logical path:
// wrappers must agree with the manifest, which the caller must bind to a verified plan.
// It returns new bytes only. Raw output is never modified, and this result is
// neither a validated resource closure nor a publishable assembly record.
func NormalizeMembers(raw []byte, m contract.Manifest, base string) (Normalized, error) {
	result := Normalized{Profile: contract.MemberDOMV1, RawDigest: contract.FileHash(raw)}
	if err := m.ValidateShape(); err != nil {
		return result, err
	}
	if err := checkSyntax(raw); err != nil {
		return result, err
	}
	origin, err := absoluteBase(base)
	if err != nil {
		return result, err
	}
	doc, err := html.Parse(bytes.NewReader(raw))
	if err != nil {
		return result, err
	}
	if err := checkParsedStructure(raw, doc); err != nil {
		return result, err
	}
	var sections []*html.Node
	var main, marker *html.Node
	var codeBefore []string
	seenPaths := map[string]bool{}
	byURL := map[string]int{}
	sources := make([]*url.URL, len(m.Members))
	for i, member := range m.Members {
		if seenPaths[member.Path] {
			return result, fmt.Errorf("duplicate manifest member")
		}
		seenPaths[member.Path] = true
		u, err := parseURL(member.SourceURL)
		if err != nil {
			return result, err
		}
		u = origin.ResolveReference(u)
		if !strings.HasPrefix(u.Path, origin.Path) {
			return result, fmt.Errorf("member URL outside publication base")
		}
		key := urlKey(u)
		if _, exists := byURL[key]; exists {
			return result, fmt.Errorf("ambiguous member source URL")
		}
		byURL[key] = i
		sources[i] = u
	}
	err = walk(doc, func(n *html.Node) error {
		if n.Type != html.ElementNode {
			return nil
		}
		if n.Namespace != "" {
			return fmt.Errorf("unsupported element namespace")
		}
		if n.Data == "main" {
			if main != nil {
				return fmt.Errorf("duplicate main")
			}
			main = n
		}
		if n.Data == "html" && attr(n, "lang") != m.Request.Language {
			return fmt.Errorf("HTML language differs from manifest")
		}
		if n.Data == "meta" && attr(n, "name") == "tyse-normalization" {
			if marker != nil || attr(n, "content") != "raw" {
				return fmt.Errorf("expected one raw normalization marker")
			}
			marker = n
		}
		if n.Data == "meta" && attr(n, "name") == "tyse-config-revision" && attr(n, "content") != string(m.Request.ConfigRevision) {
			return fmt.Errorf("HTML revision differs from manifest")
		}
		if attr(n, "data-tyse-source") != "" {
			sections = append(sections, n)
		}
		if n.Data == "code" {
			codeBefore = append(codeBefore, textContent(n))
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	if main == nil || marker == nil || len(sections) != len(m.Members) {
		return result, fmt.Errorf("missing or extra assembly structure")
	}
	for c := main.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.TextNode && strings.TrimSpace(c.Data) == "" || c.Type == html.CommentNode {
			continue
		}
		if c.Type != html.ElementNode || c.Data != "section" || attr(c, "data-tyse-source") == "" {
			return result, fmt.Errorf("unowned main content")
		}
	}
	ids := make([]map[string]string, len(sections))
	owners := map[*html.Node]int{}
	global := map[string]bool{}
	for i, section := range sections {
		member := m.Members[i]
		if section.Parent != main || section.Data != "section" || attr(section, "id") != member.Anchor || attr(section, "data-tyse-source") != member.Path || attr(section, "data-tyse-source-file") != member.Source || attr(section, "data-tyse-source-url") != member.SourceURL || attr(section, "data-tyse-role") != member.Role || attr(section, "data-tyse-number") != member.Number {
			return result, fmt.Errorf("member wrapper differs from manifest: %s", member.Path)
		}
		ids[i] = map[string]string{}
		err = walk(section, func(n *html.Node) error {
			owners[n] = i
			if n == section {
				return nil
			}
			id := attr(n, "id")
			if id == "" {
				return nil
			}
			if strings.ContainsFunc(id, unicode.IsSpace) || !contract.Text(id) {
				return fmt.Errorf("unsupported ID")
			}
			if _, exists := ids[i][id]; exists {
				return fmt.Errorf("duplicate member ID: %s", id)
			}
			newID := member.Anchor + "--" + id
			ids[i][id] = newID
			set(n, "id", newID)
			return nil
		})
		if err != nil {
			return result, err
		}
	}
	if err := walk(doc, func(n *html.Node) error {
		if id := attr(n, "id"); id != "" {
			if global[id] {
				return fmt.Errorf("duplicate normalized ID: %s", id)
			}
			global[id] = true
		}
		return nil
	}); err != nil {
		return result, err
	}
	err = walk(doc, func(n *html.Node) error {
		if n.Type != html.ElementNode {
			return nil
		}
		owner, inside := owners[n]
		for i, a := range n.Attr {
			if idReferences[a.Key] {
				refs := strings.Fields(a.Val)
				if len(refs) == 0 {
					return fmt.Errorf("empty ID reference")
				}
				for j, id := range refs {
					if inside {
						target, ok := ids[owner][id]
						if !ok {
							return fmt.Errorf("unresolved member ID reference: %s", id)
						}
						refs[j] = target
					} else if !global[id] {
						return fmt.Errorf("unresolved assembly ID reference")
					}
				}
				n.Attr[i].Val = strings.Join(refs, " ")
				continue
			}
			if a.Key != "href" && a.Key != "src" {
				continue
			}
			u, err := parseURL(a.Val)
			if err != nil {
				return err
			}
			if !inside {
				if n.Data == "link" {
					if attr(n, "rel") != "stylesheet" || !contains(m.Styles, a.Val) {
						return fmt.Errorf("unreported stylesheet")
					}
					continue
				}
				if a.Key == "href" && u.Path == "" && u.Scheme == "" && u.Host == "" && u.RawQuery == "" && global[u.Fragment] {
					continue
				}
				return fmt.Errorf("unowned assembly URL")
			}
			if n.Data == "link" {
				return fmt.Errorf("member-local stylesheet unsupported")
			}
			if u.Scheme == "mailto" || u.Scheme == "tel" {
				if a.Key != "href" {
					return fmt.Errorf("invalid resource scheme")
				}
				continue
			}
			resolved := sources[owner].ResolveReference(u)
			if resolved.Scheme != "http" && resolved.Scheme != "https" {
				return fmt.Errorf("invalid resolved URL")
			}
			if a.Key == "href" {
				if target, ok := byURL[urlKey(resolved)]; ok {
					id := m.Members[target].Anchor
					if resolved.Fragment != "" {
						var exists bool
						id, exists = ids[target][resolved.Fragment]
						if !exists {
							return fmt.Errorf("unresolved selected-member fragment: %s", resolved.Fragment)
						}
					}
					n.Attr[i].Val = fragment(id)
					continue
				}
			} else if resolved.Scheme != origin.Scheme || resolved.Host != origin.Host || !strings.HasPrefix(resolved.Path, origin.Path) || resolved.RawQuery != "" || resolved.Fragment != "" {
				return fmt.Errorf("resource URL outside static publication")
			}
			n.Attr[i].Val = resolved.String()
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	set(marker, "content", string(contract.MemberDOMV1))
	var out bytes.Buffer
	if err := html.Render(&out, doc); err != nil {
		return result, err
	}
	// Assert text preservation through serialization, not byte-for-byte HTML
	// equality: entity/attribute serialization is allowed to change.
	check, err := html.Parse(bytes.NewReader(out.Bytes()))
	if err != nil {
		return result, err
	}
	var codeAfter []string
	_ = walk(check, func(n *html.Node) error {
		if n.Type == html.ElementNode && n.Data == "code" {
			codeAfter = append(codeAfter, textContent(n))
		}
		return nil
	})
	if len(codeBefore) != len(codeAfter) {
		return result, fmt.Errorf("code element count changed")
	}
	for i := range codeBefore {
		if codeBefore[i] != codeAfter[i] {
			return result, fmt.Errorf("code text changed")
		}
	}
	result.HTML = out.Bytes()
	result.Digest = contract.FileHash(result.HTML)
	return result, nil
}
func contains(xs []string, value string) bool {
	for _, x := range xs {
		if x == value {
			return true
		}
	}
	return false
}
