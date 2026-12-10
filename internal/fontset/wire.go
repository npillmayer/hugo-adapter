// Package fontset plans explicit font collection and persists accepted font bytes.
//
// Use Service.Plan to capture a candidate, ReadPlan to review it, and Apply to
// accept that exact reference. Reuse verifies an accepted publication/design pair
// without discovery, catalog access or substitution. Refresh is a separate explicit
// provider operation; neither refresh nor planning accepts a set.
//
// Candidates require a captured design, an explicit policy and configured sources.
// The supported profile uses static monochrome TrueType; a successful collector
// exit alone does not establish profile compatibility or glyph coverage.
package fontset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

// fontfind JSON intentionally contains null actual attributes and null matches
// for explicit paths. Keep this decoder separate from adapter contracts, which
// reject null. Both reject duplicate/unknown fields and trailing documents.
func decodeWire(b []byte, dst any) error {
	if len(b) > 4<<20 {
		return fmt.Errorf("fontfind report exceeds limit")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	var unique func(int) error
	unique = func(depth int) error {
		if depth > 64 {
			return fmt.Errorf("report nesting exceeds limit")
		}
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
				k, err := d.Token()
				if err != nil {
					return err
				}
				s, ok := k.(string)
				if !ok || seen[s] {
					return fmt.Errorf("duplicate report key")
				}
				seen[s] = true
				if err := unique(depth + 1); err != nil {
					return err
				}
			}
		case '[':
			for d.More() {
				if err := unique(depth + 1); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("invalid report delimiter")
		}
		_, err = d.Token()
		return err
	}
	if err := unique(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing report data")
	}
	var fields func(json.RawMessage, reflect.Type) error
	fields = func(raw json.RawMessage, t reflect.Type) error {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			if t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
				return nil
			}
			return fmt.Errorf("unexpected null report field")
		}
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		switch t.Kind() {
		case reflect.Struct:
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(raw, &obj); err != nil {
				return err
			}
			known := map[string]bool{}
			for i := 0; i < t.NumField(); i++ {
				f := t.Field(i)
				tag := strings.Split(f.Tag.Get("json"), ",")
				key := tag[0]
				known[key] = true
				v, ok := obj[key]
				optional := len(tag) > 1 && tag[1] == "omitempty"
				if !ok {
					if !optional {
						return fmt.Errorf("missing report field %s", key)
					}
					continue
				}
				if err := fields(v, f.Type); err != nil {
					return fmt.Errorf("%s: %w", key, err)
				}
			}
			for k := range obj {
				if !known[k] {
					return fmt.Errorf("unknown report field %s", k)
				}
			}
		case reflect.Slice:
			var items []json.RawMessage
			if err := json.Unmarshal(raw, &items); err != nil {
				return err
			}
			for _, v := range items {
				if err := fields(v, t.Elem()); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := fields(b, reflect.TypeOf(dst).Elem()); err != nil {
		return err
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}

func yamlDocument(b []byte, dst any) error {
	if len(b) > 4<<20 {
		return fmt.Errorf("font YAML exceeds limit")
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	var n, extra yaml.Node
	if err := d.Decode(&n); err != nil {
		return err
	}
	if err := d.Decode(&extra); err != io.EOF {
		return fmt.Errorf("expected one font YAML document")
	}
	var visit func(*yaml.Node, int) error
	visit = func(n *yaml.Node, depth int) error {
		if depth > 64 || n.Kind == yaml.AliasNode || n.Anchor != "" || n.Tag == "!!null" {
			return fmt.Errorf("unsupported font YAML alias/null/depth")
		}
		if n.Kind == yaml.MappingNode {
			seen := map[string]bool{}
			for i := 0; i < len(n.Content); i += 2 {
				k := n.Content[i]
				if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || seen[k.Value] {
					return fmt.Errorf("invalid/duplicate font YAML key")
				}
				seen[k.Value] = true
			}
		}
		for _, v := range n.Content {
			if err := visit(v, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(&n, 0); err != nil {
		return err
	}
	d = yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	return d.Decode(dst)
}

type actual struct {
	Family *string  `json:"family"`
	Weight *float64 `json:"weight"`
	Slant  *string  `json:"slant"`
}
type selection struct {
	Actual      actual `json:"actual"`
	Confidence  string `json:"confidence"`
	Explanation string `json:"explanation"`
}
type resource struct {
	Path      string `json:"path"`
	LocalPath string `json:"local_path,omitempty"`
	Provider  string `json:"provider"`
	Source    string `json:"source"`
	Origin    string `json:"origin"`
	Scope     int    `json:"scope,omitempty"`
}
type axis struct {
	Tag   string  `json:"tag"`
	Value float64 `json:"value"`
}
type preparation struct {
	Actual  actual `json:"actual"`
	Face    int    `json:"face"`
	Axes    []axis `json:"axes,omitempty"`
	Backend string `json:"backend"`
}
type entry struct {
	Requirement string       `json:"requirement"`
	Path        string       `json:"path"`
	Source      resource     `json:"source"`
	Resource    resource     `json:"resource"`
	Match       *selection   `json:"match"`
	Preparation *preparation `json:"preparation,omitempty"`
	CachePath   string       `json:"cache_path,omitempty"`
	CacheHit    *bool        `json:"cache_hit,omitempty"`
}
type collectionReport struct {
	Publication string   `json:"publication"`
	MappingPath string   `json:"mapping_path"`
	Entries     []entry  `json:"entries"`
	Created     []string `json:"created"`
	Reused      []string `json:"reused"`
	Pruned      []string `json:"pruned"`
}

type findRequest struct {
	Name   []any    `yaml:"name"`
	Weight []any    `yaml:"weight"`
	Slant  []string `yaml:"slant"`
}
type source struct {
	Path   string             `yaml:"path"`
	Find   *findRequest       `yaml:"find"`
	Face   *int               `yaml:"face"`
	Axes   map[string]float64 `yaml:"axes"`
	Family string             `yaml:"family"`
	Weight int                `yaml:"weight"`
	Slant  string             `yaml:"slant"`
}
type requirements struct {
	Default   source   `yaml:"default"`
	Fallbacks []source `yaml:"fallbacks"`
	Rules     []source `yaml:"rules"`
}
type role struct {
	ID     string
	Source source
}

func loadRequirements(b []byte) ([]role, error) {
	var req requirements
	if err := yamlDocument(b, &req); err != nil {
		return nil, err
	}
	roles := []role{{"default", req.Default}}
	for i, s := range req.Fallbacks {
		roles = append(roles, role{fmt.Sprintf("fallbacks[%d]", i), s})
	}
	for i, s := range req.Rules {
		roles = append(roles, role{fmt.Sprintf("rules[%d]", i), s})
	}
	if len(roles) > 256 {
		return nil, fmt.Errorf("too many font requirements")
	}
	for _, r := range roles {
		s := r.Source
		if (s.Path == "") == (s.Find == nil) {
			return nil, fmt.Errorf("%s requires exactly one path/find source", r.ID)
		}
		if s.Face != nil || len(s.Axes) > 0 {
			return nil, fmt.Errorf("%s: preparation is outside the static-font profile", r.ID)
		}
		if s.Weight < 0 || s.Weight > 1000 || (s.Slant != "" && s.Slant != "normal" && s.Slant != "italic" && s.Slant != "oblique") {
			return nil, fmt.Errorf("invalid rule selector")
		}
		if !strings.HasPrefix(r.ID, "rules[") && (s.Family != "" || s.Weight != 0 || s.Slant != "") {
			return nil, fmt.Errorf("selectors require a rule")
		}
		if s.Find != nil {
			if len(s.Find.Name) == 0 {
				return nil, fmt.Errorf("find requires family preferences")
			}
			for _, n := range s.Find.Name {
				switch v := n.(type) {
				case string:
					if strings.TrimSpace(v) == "" {
						return nil, fmt.Errorf("empty family")
					}
				case map[string]any:
					if len(v) != 1 {
						return nil, fmt.Errorf("invalid literal family")
					}
					if x, ok := v["family"].(string); !ok || strings.TrimSpace(x) == "" {
						return nil, fmt.Errorf("invalid literal family")
					}
				default:
					return nil, fmt.Errorf("invalid family preference")
				}
			}
			for _, w := range s.Find.Weight {
				switch v := w.(type) {
				case int:
					if v < 1 || v > 1000 {
						return nil, fmt.Errorf("invalid weight")
					}
				case float64:
					if v < 1 || v > 1000 {
						return nil, fmt.Errorf("invalid weight")
					}
				case string:
					if v == "" {
						return nil, fmt.Errorf("empty weight")
					}
				default:
					return nil, fmt.Errorf("invalid weight preference")
				}
			}
			for _, slant := range s.Find.Slant {
				if slant != "upright" && slant != "italic" && slant != "oblique" {
					return nil, fmt.Errorf("invalid find slant")
				}
			}
		}
	}
	return roles, nil
}

type mappingRule struct {
	Family string `yaml:"family"`
	Weight int    `yaml:"weight"`
	Slant  string `yaml:"slant"`
	Path   string `yaml:"path"`
}
type mapping struct {
	Default   string        `yaml:"default"`
	Fallbacks []string      `yaml:"fallbacks"`
	Rules     []mappingRule `yaml:"rules"`
}

func mappingPaths(b []byte, roles []role) ([]string, error) {
	var m mapping
	if err := yamlDocument(b, &m); err != nil {
		return nil, err
	}
	paths := []string{m.Default}
	paths = append(paths, m.Fallbacks...)
	for _, r := range m.Rules {
		paths = append(paths, r.Path)
	}
	if len(paths) != len(roles) {
		return nil, fmt.Errorf("mapping does not cover every requirement")
	}
	for i, r := range roles {
		if i > 0 && i <= len(m.Fallbacks) && r.ID != fmt.Sprintf("fallbacks[%d]", i-1) {
			return nil, fmt.Errorf("fallback order mismatch")
		}
		if i > len(m.Fallbacks) {
			j := i - 1 - len(m.Fallbacks)
			mr := m.Rules[j]
			if r.ID != fmt.Sprintf("rules[%d]", j) || mr.Family != r.Source.Family || mr.Weight != r.Source.Weight || mr.Slant != r.Source.Slant {
				return nil, fmt.Errorf("rule selector/order mismatch")
			}
		}
	}
	return paths, nil
}
