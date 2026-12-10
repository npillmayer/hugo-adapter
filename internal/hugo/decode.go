package hugo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
)

// Object preserves the full Hugo JSON object, including fields unknown to this adapter.
type Object map[string]json.RawMessage

// JSON evidence deliberately permits unknown fields and null/zero values.
// Object values retain raw bytes, avoiding float64 conversion of large numbers.
func decodeObject(data []byte) (Object, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := uniqueValue(d); err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("trailing probe data")
	}
	var o Object
	if err := json.Unmarshal(data, &o); err != nil || o == nil {
		return nil, fmt.Errorf("expected JSON object")
	}
	return o, nil
}
func uniqueValue(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := t.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return err
			}
			s, ok := key.(string)
			if !ok || seen[s] {
				return fmt.Errorf("duplicate/invalid probe key")
			}
			seen[s] = true
			if err := uniqueValue(d); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := uniqueValue(d); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected delimiter")
	}
	_, err = d.Token()
	return err
}
func required[T any](o Object, key string) (T, error) {
	var v T
	b, ok := o[key]
	if !ok || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		return v, fmt.Errorf("missing/invalid probe field: %s", key)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		return v, fmt.Errorf("invalid probe field: %s", key)
	}
	return v, nil
}

// Effective pairs the complete config tree with the subset needed for overlay planning.
// ProjectMounts preserves full options; mount-stream records alone are insufficient.
type Effective struct {
	Raw              Object
	DefaultLanguage  string
	EnabledLanguages []string
	Outputs          map[string][]string
	OutputFormats    Object
	ProjectMounts    []Object
}

// DecodeConfig decodes qualified Hugo config JSON, retaining unknown fields.
// It does not prove that the invocation or source inputs are qualified for planning.
func DecodeConfig(data []byte) (Effective, error) {
	o, err := decodeObject(data)
	if err != nil {
		return Effective{}, err
	}
	v := Effective{Raw: o}
	v.DefaultLanguage, err = required[string](o, "defaultcontentlanguage")
	if err != nil || v.DefaultLanguage == "" {
		return v, fmt.Errorf("missing default language")
	}
	languages, err := required[Object](o, "languages")
	if err != nil {
		return v, err
	}
	for name, raw := range languages {
		lang, err := decodeObject(raw)
		if err != nil {
			return v, err
		}
		disabled, err := required[bool](lang, "disabled")
		if err != nil {
			return v, err
		}
		if !disabled {
			v.EnabledLanguages = append(v.EnabledLanguages, name)
		}
	}
	sort.Strings(v.EnabledLanguages)
	if len(v.EnabledLanguages) == 0 {
		return v, fmt.Errorf("no enabled languages")
	}
	v.Outputs, err = required[map[string][]string](o, "outputs")
	if err != nil {
		return v, err
	}
	for _, formats := range v.Outputs {
		if formats == nil {
			return v, fmt.Errorf("null output list")
		}
		for _, name := range formats {
			if name == "" {
				return v, fmt.Errorf("empty output name")
			}
		}
	}
	v.OutputFormats, err = required[Object](o, "outputformats")
	if err != nil {
		return v, err
	}
	module, err := required[Object](o, "module")
	if err != nil {
		return v, err
	}
	v.ProjectMounts, err = required[[]Object](module, "mounts")
	if err != nil {
		return v, err
	}
	for _, m := range v.ProjectMounts {
		if err := mountShape(m); err != nil {
			return v, err
		}
	}
	return v, nil
}
func mountShape(o Object) error {
	for _, k := range []string{"source", "target"} {
		s, err := required[string](o, k)
		if err != nil || s == "" {
			return fmt.Errorf("invalid mount %s", k)
		}
	}
	return nil
}

// MountGroup retains one module owner and its ordered mount records from Hugo stdout.
type MountGroup struct {
	Path    string
	Version string
	Owner   string
	Dir     string
	Mounts  []Object
	Raw     Object
}

// DecodeMounts reads successive JSON objects, not an array or JSONL. It keeps
// owner grouping, full records and sequence order, including unknown fields.
func DecodeMounts(data []byte) ([]MountGroup, error) {
	d := json.NewDecoder(bytes.NewReader(data))
	var groups []MountGroup
	seen := map[string]bool{}
	for {
		var raw json.RawMessage
		err := d.Decode(&raw)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		o, err := decodeObject(raw)
		if err != nil {
			return nil, err
		}
		g := MountGroup{Raw: o}
		g.Path, err = required[string](o, "path")
		if err != nil || g.Path == "" || seen[g.Path] {
			return nil, fmt.Errorf("invalid/duplicate module group")
		}
		seen[g.Path] = true
		g.Version, err = required[string](o, "version")
		if err != nil {
			return nil, err
		}
		g.Owner, err = required[string](o, "owner")
		if err != nil {
			return nil, err
		}
		g.Dir, err = required[string](o, "dir")
		if err != nil || g.Dir == "" {
			return nil, fmt.Errorf("missing module directory")
		}
		g.Mounts, err = required[[]Object](o, "mounts")
		if err != nil {
			return nil, err
		}
		for _, m := range g.Mounts {
			if err := mountShape(m); err != nil {
				return nil, err
			}
		}
		groups = append(groups, g)
	}
	if len(groups) == 0 || groups[0].Path != "project" || groups[0].Owner != "" {
		return nil, fmt.Errorf("missing first project mount group")
	}
	return groups, nil
}
