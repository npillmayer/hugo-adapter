package printdesign

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"golang.org/x/net/html"
	"gopkg.in/yaml.v3"
)

// checkTemplate checks capture boundaries, not the complete TySE template DSL.
// No external resources, script, inline URL lookups or implicit stylesheet I/O.
func checkTemplate(b []byte) error {
	if len(b) > 4<<20 {
		return fmt.Errorf("template exceeds 4 MiB")
	}
	doc, err := html.Parse(bytes.NewReader(b))
	if err != nil {
		return err
	}
	page, receiver, templates := false, false, 0
	var visit func(*html.Node) error
	visit = func(n *html.Node) error {
		if n.Type == html.ElementNode {
			switch n.Data {
			case "script", "link", "base", "img", "image", "iframe", "object", "embed", "audio", "video", "source", "svg", "math":
				return fmt.Errorf("unsupported template resource/element: %s", n.Data)
			case "template":
				templates++
			case "style":
				var css strings.Builder
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					css.WriteString(c.Data)
				}
				if err := resources.StandaloneCSS([]byte(css.String())); err != nil {
					return err
				}
			}
			for _, a := range n.Attr {
				if strings.HasPrefix(a.Key, "on") || a.Key == "src" || a.Key == "href" || a.Key == "srcset" || a.Key == "poster" || a.Key == "background" {
					return fmt.Errorf("unsupported template resource/behavior attribute: %s", a.Key)
				}
				if a.Key == "style" {
					if err := resources.StandaloneCSS([]byte("x {" + a.Val + "}")); err != nil {
						return err
					}
				}
				if a.Key == "class" {
					for _, c := range strings.Fields(a.Val) {
						page = page || c == "tyse-page"
						receiver = receiver || c == "tyse-main"
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if err := visit(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(doc); err != nil {
		return err
	}
	if templates == 0 || !page || !receiver {
		return fmt.Errorf("template requires a page template and tyse-page/tyse-main geometry classes")
	}
	return nil
}

// Requirements remain fontfind's schema. P9 checks YAML and local dependency
// closure, not font matching/acceptance semantics. P10 must use its strict reader.
// Path sources are rewritten to captured content-addressed files, so changing
// their bytes changes the effective requirements digest used by P8 stage guards.
func requirements(name string, source, captured map[string][]byte) ([]byte, error) {
	b, ok := source[name]
	if !ok || len(b) > 4<<20 {
		return nil, fmt.Errorf("missing/oversized font requirements")
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	var doc, extra yaml.Node
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("expected one requirements YAML document")
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected requirements mapping")
	}
	var walk func(*yaml.Node, int) error
	walk = func(n *yaml.Node, depth int) error {
		if depth > 64 || n.Kind == yaml.AliasNode || n.Anchor != "" || n.Tag == "!!null" {
			return fmt.Errorf("unsupported requirements YAML alias/null/depth")
		}
		if n.Kind == yaml.MappingNode {
			seen := map[string]bool{}
			for i := 0; i < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || seen[k.Value] {
					return fmt.Errorf("invalid/duplicate requirements key")
				}
				seen[k.Value] = true
				if k.Value == "path" {
					if v.Kind != yaml.ScalarNode || v.Tag != "!!str" {
						return fmt.Errorf("font path must be a string")
					}
					local, err := localPath(name, v.Value)
					if err != nil {
						return err
					}
					data, ok := source[local]
					if !ok {
						return fmt.Errorf("font path is not a pinned design asset: %s", local)
					}
					ext := strings.ToLower(path.Ext(local))
					if ext != ".ttf" && ext != ".otf" && ext != ".ttc" && ext != ".otc" {
						return fmt.Errorf("unsupported font resource extension")
					}
					v.Value = "fonts/" + string(contract.DigestBytes(data)) + ext
					captured[v.Value] = bytes.Clone(data)
				}
			}
		}
		for _, child := range n.Content {
			if err := walk(child, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(&doc, 0); err != nil {
		return nil, err
	}
	return yaml.Marshal(&doc)
}
