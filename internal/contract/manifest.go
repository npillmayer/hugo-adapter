package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"reflect"
	"strings"
)

// Member describes one ordered assembly member, its source website URL and namespaced anchor.
type Member struct {
	Path      string `json:"path"`
	Source    string `json:"source"`
	SourceURL string `json:"source_url"`
	Role      string `json:"role"`
	Title     string `json:"title"`
	Number    string `json:"number"`
	Anchor    string `json:"anchor"`
}

// Resolution records the eligible Hugo paths before the requested subset is applied.
type Resolution struct {
	EligiblePaths []string `json:"eligible_paths"`
}

// Manifest binds the request, eligibility and ordered members to published HTML/style URLs.
type Manifest struct {
	SchemaVersion int        `json:"schema_version"`
	Request       Request    `json:"request"`
	Resolution    Resolution `json:"resolution"`
	HTML          string     `json:"html"`
	Styles        []string   `json:"styles"`
	Members       []Member   `json:"members"`
}

// DecodeStrict rejects duplicate/unknown keys, nulls, missing required fields,
// incorrect key casing and trailing JSON. dst must be a non-nil pointer.
// Use Hugo's evidence decoder for its extensible configuration instead.
func DecodeStrict(data []byte, dst any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if err := uniqueJSON(d); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	if dst == nil || reflect.TypeOf(dst).Kind() != reflect.Pointer {
		return fmt.Errorf("JSON destination must be a pointer")
	}
	if err := fieldsJSON(data, reflect.TypeOf(dst).Elem()); err != nil {
		return err
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}

// Go's JSON decoder accepts case-insensitive field names and absent booleans.
// The wire contract requires exact keys and presence, even for false values.
func fieldsJSON(data []byte, typ reflect.Type) error {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	// Scalar wire types such as time.Time own their JSON shape. The outer
	// duplicate/null checks still apply; Decode calls their strict unmarshaler.
	if reflect.PointerTo(typ).Implements(reflect.TypeFor[json.Unmarshaler]()) {
		return nil
	}
	switch typ.Kind() {
	case reflect.Struct:
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil {
			return err
		}
		known := map[string]bool{}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")
			key := tag[0]
			if key == "-" {
				continue
			}
			if key == "" {
				key = f.Name
			}
			known[key] = true
			value, ok := obj[key]
			optional := false
			for _, flag := range tag[1:] {
				if flag == "omitempty" {
					optional = true
				}
			}
			if !ok {
				if !optional {
					return fmt.Errorf("missing JSON field: %s", key)
				}
				continue
			}
			if err := fieldsJSON(value, f.Type); err != nil {
				return fmt.Errorf("%s: %w", key, err)
			}
		}
		for key := range obj {
			if !known[key] {
				return fmt.Errorf("unknown JSON field: %s", key)
			}
		}
	case reflect.Slice:
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		for _, item := range items {
			if err := fieldsJSON(item, typ.Elem()); err != nil {
				return err
			}
		}
	case reflect.Map:
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil {
			return err
		}
		for _, item := range obj {
			if err := fieldsJSON(item, typ.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}
func uniqueJSON(d *json.Decoder) error {
	t, err := d.Token()
	if err != nil {
		return err
	}
	if t == nil {
		return fmt.Errorf("null is not supported in adapter contracts")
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
				return fmt.Errorf("invalid or duplicate JSON key")
			}
			seen[s] = true
			if err := uniqueJSON(d); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err := uniqueJSON(d); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter")
	}
	_, err = d.Token()
	return err
}

func publicationURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") &&
		u.Host == "" && u.Scheme == "" && u.RawQuery == "" && u.Fragment == "" &&
		!strings.Contains(s, "\\") && Text(s)
}

// ValidateShape checks the versioned data contract only. Agreement with a plan,
// canonical selection, source provenance, HTML and resources belongs to assembly validation.
func (m Manifest) ValidateShape() error {
	if m.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported manifest schema_version")
	}
	if err := m.Request.Validate(); err != nil {
		return err
	}
	if !publicationURL(m.HTML) || len(m.Styles) == 0 {
		return fmt.Errorf("missing/invalid HTML or styles")
	}
	for _, s := range m.Styles {
		if !publicationURL(s) {
			return fmt.Errorf("invalid stylesheet URL")
		}
	}
	if m.Resolution.EligiblePaths == nil || len(m.Members) == 0 {
		return fmt.Errorf("missing resolution/members")
	}
	for _, p := range m.Resolution.EligiblePaths {
		if err := LogicalPath(p); err != nil {
			return err
		}
	}
	for _, member := range m.Members {
		anchor, err := Anchor(m.Request.Language, member.Path)
		if err != nil {
			return err
		}
		if member.Anchor != anchor || !fs.ValidPath(member.Source) || !Text(member.Source) || member.Source == "." ||
			strings.Contains(member.Source, "\\") || !publicationURL(member.SourceURL) ||
			member.Title == "" || !Text(member.Title) || !Text(member.Number) ||
			(member.Role != "root" && member.Role != "chapter") {
			return fmt.Errorf("invalid member metadata: %s", member.Path)
		}
	}
	return nil
}
