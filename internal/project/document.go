package project

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	"gopkg.in/yaml.v3"
)

const maxSettingsBytes = 1 << 20

// Document is immutable. Edits return a new document with the same expected
// file revision; Save returns a new document with the committed revision.
type Document struct {
	filename string
	revision contract.FileRevision
	raw      []byte
	node     *yaml.Node
}

// Path returns the absolute settings-file location used to resolve saved relative paths.
func (d *Document) Path() string { return d.filename }

// Revision returns the loaded byte revision used by Save; empty means create only.
func (d *Document) Revision() contract.FileRevision { return d.revision }

// Bytes returns an independent copy of the serialized YAML, including environment values.
func (d *Document) Bytes() []byte { return bytes.Clone(d.raw) }

// Settings returns an independent decoded settings value. It may contain private values.
func (d *Document) Settings() Settings {
	var s Settings
	// The node is private, immutable, and validated before a Document is returned.
	if err := d.node.Decode(&s); err != nil {
		panic("invalid internal settings node: " + err.Error())
	}
	return s
}

// Load reads and strictly validates YAML, retaining its exact byte revision for Save.
func Load(name string) (*Document, error) {
	info, err := os.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxSettingsBytes {
		return nil, fmt.Errorf("settings must be a regular file of at most 1 MiB")
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSettingsBytes+1))
	if err != nil {
		return nil, err
	}
	d, err := Parse(name, b)
	if err == nil {
		d.revision = contract.FileHash(b)
	}
	return d, err
}

// Parse describes bytes to be created at name. Only Load grants a revision
// permitting replacement of an existing file.
func Parse(name string, b []byte) (*Document, error) {
	if len(b) > maxSettingsBytes {
		return nil, fmt.Errorf("settings exceed 1 MiB")
	}
	filename, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	var n yaml.Node
	if err := dec.Decode(&n); err != nil {
		return nil, err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("expected one YAML document")
	}
	if len(n.Content) != 1 {
		return nil, fmt.Errorf("expected settings mapping")
	}
	if err := shape(n.Content[0], reflect.TypeFor[Settings](), "settings"); err != nil {
		return nil, err
	}
	var settings Settings
	if err := n.Decode(&settings); err != nil {
		return nil, err
	}
	if err := settings.Validate(); err != nil {
		return nil, err
	}
	d := &Document{filename: filename, raw: bytes.Clone(b), node: &n}
	if err := d.validatePaths(); err != nil {
		return nil, err
	}
	return d, nil
}

// New constructs validated YAML at name without saving it. Save will require the file to be absent.
func New(name string, s Settings) (*Document, error) {
	if s.SchemaVersion == 0 {
		s.SchemaVersion = contract.SchemaVersion
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return nil, err
	}
	return Parse(name, b)
}

// Save atomically writes the edited YAML only if the loaded revision still matches.
// Use the returned Document for subsequent edits; conflicts never overwrite newer settings.
func (d *Document) Save() (*Document, error) {
	if err := d.Settings().Validate(); err != nil {
		return nil, err
	}
	if err := d.validatePaths(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(d.filename), 0700); err != nil {
		return nil, err
	}
	rev, err := workspace.AtomicFile(d.filename, d.revision, d.raw)
	if err != nil {
		return nil, err
	}
	next := *d
	next.revision = rev
	return &next, nil
}

// Reject ambiguous/unsupported YAML edits instead of flattening aliases, merge
// keys, non-string keys, unknown fields, nulls, or implicitly coerced scalars.
func shape(n *yaml.Node, t reflect.Type, field string) error {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		return fmt.Errorf("%s: YAML aliases/anchors are unsupported", field)
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	errType := func() error { return fmt.Errorf("%s: expected %s at line %d", field, t.Kind(), n.Line) }
	switch t.Kind() {
	case reflect.Struct, reflect.Map:
		if n.Kind != yaml.MappingNode || n.Tag != "!!map" {
			return errType()
		}
		fields := map[string]reflect.Type{}
		if t.Kind() == reflect.Struct {
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				fields[strings.Split(f.Tag.Get("yaml"), ",")[0]] = f.Type
			}
		}
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || k.Anchor != "" || seen[k.Value] {
				return fmt.Errorf("%s: invalid/duplicate mapping key at line %d", field, k.Line)
			}
			seen[k.Value] = true
			var typ reflect.Type
			if t.Kind() == reflect.Map {
				typ = t.Elem()
			} else {
				typ = fields[k.Value]
				if typ == nil {
					return fmt.Errorf("%s: unknown field %s", field, k.Value)
				}
			}
			if err := shape(v, typ, field+"."+k.Value); err != nil {
				return err
			}
		}
	case reflect.Slice:
		if n.Kind != yaml.SequenceNode || n.Tag != "!!seq" {
			return errType()
		}
		for _, v := range n.Content {
			if err := shape(v, t.Elem(), field+"[]"); err != nil {
				return err
			}
		}
	case reflect.String:
		if n.Kind != yaml.ScalarNode || n.Tag != "!!str" {
			return errType()
		}
	case reflect.Bool:
		if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" {
			return errType()
		}
	case reflect.Int:
		if n.Kind != yaml.ScalarNode || n.Tag != "!!int" {
			return errType()
		}
	default:
		return errType()
	}
	return nil
}

func cloneNode(n *yaml.Node) *yaml.Node {
	c := *n
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, v := range n.Content {
		c.Content[i] = cloneNode(v)
	}
	return &c
}
func find(n *yaml.Node, key string) *yaml.Node {
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
func put(n *yaml.Node, key string, value any) {
	v := &yaml.Node{}
	if err := v.Encode(value); err != nil {
		panic(err)
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			old := n.Content[i+1]
			v.HeadComment = old.HeadComment
			v.LineComment = old.LineComment
			v.FootComment = old.FootComment
			if v.Kind == old.Kind {
				v.Style = old.Style
			}
			n.Content[i+1] = v
			return
		}
	}
	n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
}
func remove(n *yaml.Node, key string) {
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			n.Content = append(n.Content[:i], n.Content[i+2:]...)
			return
		}
	}
}
func mapping(n *yaml.Node, key string) *yaml.Node {
	if v := find(n, key); v != nil {
		return v
	}
	put(n, key, map[string]any{})
	return find(n, key)
}
func (d *Document) edited(fn func(*yaml.Node) error) (*Document, error) {
	n := cloneNode(d.node)
	if err := fn(n.Content[0]); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(n); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	next, err := Parse(d.filename, buf.Bytes())
	if err != nil {
		return nil, err
	}
	next.revision = d.revision
	return next, nil
}
