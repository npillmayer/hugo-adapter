// Package preparation produces portable TySE projects from retained assembly,
// design and explicitly accepted fonts.
//
// Build validates the captured graph and applies the qualified stylesheet-link
// transform without running tools. Retain stores the result without selecting it.
// Materialize writes private copies into an empty absolute root; Load verifies a
// relocated bundle using only its bytes and supplies relocated TySE arguments.
//
// Keep render output outside prepared inputs. Profile admission preserves chapter
// content but does not guarantee glyph coverage, fitting or successful pagination.
package preparation

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/npillmayer/hugo-adapter/internal/assembly"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"golang.org/x/net/html"
)

// Transform names the exact replacement of the qualified structural sheet
// with the captured design's content stream. Unknown source CSS is never dropped.
const Transform = "oink-print-design-v1"
const assemblyStyle = contract.ContentDigest("2b84b47c2961840e283379bfec725a933b41efead81772a2a4f44c38dc18cc05")

func attribute(t html.Token, key string) string {
	for _, a := range t.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func transform(source *assembly.Retained) ([]byte, bool, error) {
	e := source.Expectation
	if !utf8.Valid(source.Publication[e.HTML]) {
		return nil, false, fmt.Errorf("prepared HTML must be UTF-8")
	}
	if len(e.Styles) != 1 || contract.DigestBytes(source.Publication[e.Styles[0]]) != assemblyStyle {
		return nil, false, fmt.Errorf("%s requires the qualified structural assembly stylesheet", Transform)
	}
	// Retain raw tokens, including every pre/code byte. Parsing and reserializing
	// a second time is unnecessary and risks changing significant whitespace.
	z := html.NewTokenizer(bytes.NewReader(source.Publication[e.HTML]))
	var out bytes.Buffer
	removed, pre, inTOC := 0, false, false
	allowed := "|html|head|meta|title|body|nav|ul|li|main|section|article|h1|h2|h3|h4|h5|h6|p|pre|code|a|em|strong|b|i|span|div|blockquote|"
	for {
		k := z.Next()
		if k == html.ErrorToken {
			if z.Err() != io.EOF {
				return nil, false, z.Err()
			}
			break
		}
		raw := bytes.Clone(z.Raw())
		if k == html.StartTagToken || k == html.SelfClosingTagToken {
			t := z.Token()
			if t.Data == "link" {
				if len(t.Attr) != 2 || attribute(t, "rel") != "stylesheet" || attribute(t, "href") == "" {
					return nil, false, fmt.Errorf("unsupported stylesheet-link qualifiers")
				}
				removed++
				continue
			}
			if !strings.Contains(allowed, "|"+t.Data+"|") {
				return nil, false, fmt.Errorf("unsupported prepared HTML element <%s>", t.Data)
			}
			if t.Data == "nav" {
				if attribute(t, "data-tyse-toc") != "true" || inTOC {
					return nil, false, fmt.Errorf("unsupported authored navigation")
				}
				inTOC = true
			}
			if (t.Data == "ul" || t.Data == "li") && !inTOC {
				return nil, false, fmt.Errorf("unsupported authored list: initial profile qualifies only the generated markerless ToC")
			}
			pre = pre || t.Data == "pre"
			for _, a := range t.Attr {
				// No effective-style or browser behavior is silently discarded.
				if a.Namespace != "" || !(a.Key == "id" || a.Key == "class" || a.Key == "lang" || a.Key == "title" || a.Key == "href" && t.Data == "a" || a.Key == "charset" && t.Data == "meta" || (a.Key == "name" || a.Key == "content") && t.Data == "meta" || strings.HasPrefix(a.Key, "aria-") || strings.HasPrefix(a.Key, "data-tyse-")) {
					return nil, false, fmt.Errorf("unsupported prepared attribute %s on <%s>", a.Key, t.Data)
				}
			}
		} else if k == html.EndTagToken && z.Token().Data == "nav" {
			inTOC = false
		}
		out.Write(raw)
	}
	if removed != 1 {
		return nil, false, fmt.Errorf("expected exactly one stylesheet link")
	}
	if err := assembly.ValidatePreparedDOM(out.Bytes(), source); err != nil {
		return nil, false, err
	}
	return out.Bytes(), pre, nil
}

var selector = regexp.MustCompile(`^(?:\*|[A-Za-z_][A-Za-z0-9_-]*|[.#][A-Za-z_][A-Za-z0-9_-]*)(?:[.#][A-Za-z_][A-Za-z0-9_-]*)*(?:(?:\s+|\s*[>+~]\s*)(?:\*|[A-Za-z_][A-Za-z0-9_-]*|[.#][A-Za-z_][A-Za-z0-9_-]*)(?:[.#][A-Za-z_][A-Za-z0-9_-]*)*)*$`)
var length = regexp.MustCompile(`^(-?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+))(px|pt|em|rem)?$`)
var color = regexp.MustCompile(`^(?:#[0-9a-f]{3}|#[0-9a-f]{6}|black|white|red|green|blue|transparent|currentcolor)$`)
var family = regexp.MustCompile(`^(?:[A-Za-z][A-Za-z0-9 -]*|"[A-Za-z][A-Za-z0-9 -]*"|'[A-Za-z][A-Za-z0-9 -]*')$`)

func validLength(v string, positive, negative bool) bool {
	m := length.FindStringSubmatch(v)
	if m == nil {
		return false
	}
	n, err := strconv.ParseFloat(m[1], 64)
	return err == nil && n <= 10000 && n >= -10000 && (negative || n >= 0) && (!positive || n > 0) && (n == 0 || m[2] != "")
}

type cssRule struct{ selector, property, value string }

// A deliberately small grammar, not a second CSS engine. Preparation admits only
// resource-free rules used by this profile; even nonmatching declarations pass
// the same property/value checks. More CSS requires a new qualified profile.
func rules(data []byte) ([]cssRule, error) {
	if err := resources.StandaloneCSS(data); err != nil {
		return nil, err
	}
	s := string(data)
	// Strip comments without interpreting comment delimiters inside strings.
	var clean strings.Builder
	var quote byte
	for i := 0; i < len(s); i++ {
		if quote != 0 {
			clean.WriteByte(s[i])
			if s[i] == quote {
				quote = 0
			}
			continue
		}
		if s[i] == '\'' || s[i] == '"' {
			quote = s[i]
			clean.WriteByte(s[i])
			continue
		}
		if strings.HasPrefix(s[i:], "/*") {
			j := strings.Index(s[i+2:], "*/")
			if j < 0 {
				return nil, fmt.Errorf("unclosed CSS comment")
			}
			i += j + 3
			clean.WriteByte(' ')
			continue
		}
		clean.WriteByte(s[i])
	}
	s = strings.TrimSpace(clean.String())
	out := []cssRule{}
	for s != "" {
		open := strings.IndexByte(s, '{')
		close := strings.IndexByte(s, '}')
		if open < 1 || close < open || strings.Contains(s[open+1:close], "{") {
			return nil, fmt.Errorf("unsupported CSS rule shape")
		}
		selectors := strings.Split(s[:open], ",")
		for i, sel := range selectors {
			selectors[i] = strings.TrimSpace(sel)
			if !selector.MatchString(selectors[i]) {
				return nil, fmt.Errorf("unsupported CSS selector %q", sel)
			}
		}
		for _, d := range strings.Split(s[open+1:close], ";") {
			d = strings.TrimSpace(d)
			if d == "" {
				continue
			}
			key, v, ok := strings.Cut(d, ":")
			if !ok {
				return nil, fmt.Errorf("invalid CSS declaration")
			}
			key = strings.ToLower(strings.TrimSpace(key))
			v = strings.TrimSpace(v)
			if strings.HasSuffix(strings.ToLower(v), "!important") {
				v = strings.TrimSpace(v[:len(v)-10])
			}
			if strings.ContainsAny(v, "!{}();:@\\") {
				return nil, fmt.Errorf("unsupported CSS value")
			}
			for _, sel := range selectors {
				out = append(out, cssRule{sel, key, v})
			}
		}
		s = strings.TrimSpace(s[close+1:])
	}
	return out, nil
}

func contentCSS(data []byte) (hyphens, pre, markerless bool, err error) {
	r, err := rules(data)
	if err != nil {
		return false, false, false, err
	}
	for _, d := range r {
		v := strings.ToLower(d.value)
		valid := false
		switch d.property {
		case "color", "background", "background-color":
			valid = color.MatchString(v)
		case "font-family":
			valid = true
			for _, f := range strings.Split(d.value, ",") {
				valid = valid && family.MatchString(strings.TrimSpace(f))
			}
		case "font-size":
			valid = validLength(v, true, false)
		case "font-weight":
			n, e := strconv.Atoi(v)
			valid = v == "normal" || v == "bold" || e == nil && n >= 1 && n <= 1000
		case "font-style":
			valid = v == "normal" || v == "italic" || v == "oblique"
		case "hyphens":
			valid = v == "none"
			hyphens = hyphens || valid && d.selector == "body"
		case "white-space":
			valid = v == "pre" && d.selector == "pre"
			pre = pre || valid
		case "break-before":
			valid = strings.Contains("|auto|page|left|right|recto|verso|", "|"+v+"|")
		case "list-style", "list-style-type":
			valid = v == "none"
			markerless = markerless || valid && d.selector == ".tyse-toc"
		case "list-style-position":
			valid = v == "inside" || v == "outside"
		default:
			if d.property == "margin" || d.property == "padding" || strings.Contains("|margin-top|margin-right|margin-bottom|margin-left|padding-top|padding-right|padding-bottom|padding-left|", "|"+d.property+"|") {
				parts := strings.Fields(v)
				max := 1
				if d.property == "margin" || d.property == "padding" {
					max = 4
				}
				valid = len(parts) > 0 && len(parts) <= max
				for _, p := range parts {
					valid = valid && validLength(p, false, strings.HasPrefix(d.property, "margin"))
				}
			}
		}
		if !valid {
			return false, false, false, fmt.Errorf("unsupported content CSS %s:%s in %s", d.property, d.value, d.selector)
		}
	}
	return hyphens, pre, markerless, nil
}

func validateDesign(d *printdesign.Snapshot, needsPre, needsTOC bool) error {
	e, files := d.Evidence(), d.Files()
	hyphens, pre, markerless := false, false, false
	for _, n := range e.ContentStyles {
		h, p, m, err := contentCSS(files[n])
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		hyphens = hyphens || h
		pre = pre || p
		markerless = markerless || m
	}
	if !hyphens || needsPre && !pre {
		return fmt.Errorf("print content CSS requires body hyphens:none and unwrapped pre policy")
	}
	if needsTOC && !markerless {
		return fmt.Errorf("print content CSS requires a markerless generated ToC")
	}
	// Geometry comes from resolved design settings; author template sheets may
	// change page paint. Broader scaffold/flow behavior is not this milestone.
	for _, n := range e.TemplateStyles {
		if n == "geometry.css" {
			continue
		}
		r, err := rules(files[n])
		if err != nil {
			return err
		}
		for _, v := range r {
			if (v.selector != ".tyse-page" && v.selector != ".tyse-main") || (v.property != "background" && v.property != "background-color") || !color.MatchString(strings.ToLower(v.value)) {
				return fmt.Errorf("unsupported template CSS; use design settings for geometry")
			}
		}
	}
	z := html.NewTokenizer(bytes.NewReader(files[e.Template]))
	if !utf8.Valid(files[e.Template]) {
		return fmt.Errorf("page scaffold must be UTF-8")
	}
	stack := []string{}
	templates, pages, mains := 0, 0, 0
	for {
		k := z.Next()
		if k == html.ErrorToken {
			if z.Err() != io.EOF {
				return z.Err()
			}
			break
		}
		t := z.Token()
		if k == html.StartTagToken || k == html.SelfClosingTagToken {
			if !strings.Contains("|html|head|meta|title|body|template|div|", "|"+t.Data+"|") {
				return fmt.Errorf("unsupported scaffold element")
			}
			seen := map[string]bool{}
			for _, a := range t.Attr {
				if seen[a.Key] || a.Namespace != "" {
					return fmt.Errorf("duplicate/namespaced scaffold attribute")
				}
				seen[a.Key] = true
				if !strings.Contains("|id|class|data-type|charset|lang|", "|"+a.Key+"|") {
					return fmt.Errorf("unsupported scaffold attribute")
				}
			}
			if t.Data == "template" {
				templates++
				if attribute(t, "data-type") != "page" {
					return fmt.Errorf("unsupported scaffold type")
				}
			}
			if t.Data == "div" {
				parent := ""
				if len(stack) > 0 {
					parent = stack[len(stack)-1]
				}
				switch attribute(t, "class") {
				case "tyse-page":
					pages++
					if parent != "template" {
						return fmt.Errorf("invalid page scaffold")
					}
				case "tyse-main":
					mains++
					if parent != "tyse-page" {
						return fmt.Errorf("invalid main receiver")
					}
				default:
					return fmt.Errorf("unsupported scaffold receiver")
				}
			}
			if t.Data != "meta" {
				tag := t.Data
				if tag == "div" {
					tag = attribute(t, "class")
				}
				stack = append(stack, tag)
			}
		} else if k == html.EndTagToken {
			if len(stack) == 0 {
				return fmt.Errorf("unbalanced scaffold")
			}
			top := stack[len(stack)-1]
			if t.Data != top && !(t.Data == "div" && strings.HasPrefix(top, "tyse-")) {
				return fmt.Errorf("unbalanced scaffold")
			}
			stack = stack[:len(stack)-1]
		} else if k == html.TextToken && strings.TrimSpace(t.Data) != "" && (len(stack) == 0 || stack[len(stack)-1] != "title") {
			return fmt.Errorf("unsupported scaffold text")
		}
	}
	if len(stack) != 0 || templates != 1 || pages != 1 || mains != 1 {
		return fmt.Errorf("expected one page and one main receiver")
	}
	return nil
}
