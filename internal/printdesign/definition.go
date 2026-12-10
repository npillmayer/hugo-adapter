// Package printdesign resolves pinned base/derived definitions into captured designs.
//
// Resolve accepts an absolute entry definition and its exact byte digest. Derived
// settings replace supplied keys; whole template/requirements files replace their
// inherited counterparts, and CSS appends in base-to-derived order. Pins must match;
// resolution never repairs them or finds a newer base.
//
// Retain and Open use managed storage; FromFiles verifies an exported capture.
// Materialize writes to an empty absolute root and returns local tool arguments.
// These operations do not select fonts or qualify arbitrary consumer HTML/CSS.
package printdesign

import (
	"fmt"
	"math"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

// Reference pins the exact definition bytes. A definition in turn pins every
// asset it owns. File is relative to the referring definition (absolute at entry).
type Reference struct {
	Name     string                 `json:"name"`
	File     string                 `json:"file"`
	Revision contract.ContentDigest `json:"revision"`
}

// Definition is strict JSON. Derived settings replace individual numeric keys;
// template/requirements replace whole files; each CSS list appends to its stream.
// Omitted fields inherit. A base must supply all six geometry keys and files.
type Definition struct {
	SchemaVersion  int                               `json:"schema_version"`
	Name           string                            `json:"name"`
	Profile        string                            `json:"profile"`
	Base           *Reference                        `json:"base,omitempty"`
	Settings       map[string]float64                `json:"settings,omitempty"`
	Template       string                            `json:"template,omitempty"`
	Requirements   string                            `json:"requirements,omitempty"`
	ContentStyles  []string                          `json:"content_styles,omitempty"`
	TemplateStyles []string                          `json:"template_styles,omitempty"`
	Files          map[string]contract.ContentDigest `json:"files,omitempty"`
}

var geometryKeys = []string{"width", "height", "margin_top", "margin_right", "margin_bottom", "margin_left"}

func (d Definition) validate() error {
	if d.SchemaVersion != 1 || !contract.Name(d.Name) || d.Profile != contract.PreProfileV1 {
		return fmt.Errorf("unsupported design schema, name or consumer profile")
	}
	if d.Base != nil && (!contract.Name(d.Base.Name) || !d.Base.Revision.Valid() || !contract.Text(d.Base.File) || strings.TrimSpace(d.Base.File) == "" || strings.ContainsAny(d.Base.File, "\\:\x00")) {
		return fmt.Errorf("invalid pinned base reference")
	}
	for k, v := range d.Settings {
		known := false
		for _, key := range geometryKeys {
			known = known || k == key
		}
		if !known || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 10000 {
			return fmt.Errorf("unsupported geometry setting %q", k)
		}
	}
	if d.Base == nil && (d.Template == "" || d.Requirements == "" || len(d.Settings) != len(geometryKeys)) {
		return fmt.Errorf("standalone design requires template, requirements and complete geometry")
	}
	for n, rev := range d.Files {
		if !contract.ProjectPath(n) || !rev.Valid() {
			return fmt.Errorf("invalid pinned asset %q", n)
		}
	}
	seen := map[string]bool{}
	for _, n := range append(append([]string{d.Template, d.Requirements}, d.ContentStyles...), d.TemplateStyles...) {
		if n == "" {
			continue
		}
		if _, ok := d.Files[n]; !ok || seen[n] {
			return fmt.Errorf("unlisted or overlapping design input %q", n)
		}
		seen[n] = true
	}
	for _, list := range [][]string{d.ContentStyles, d.TemplateStyles} {
		for _, n := range list {
			if n == "" {
				return fmt.Errorf("empty stylesheet path")
			}
		}
	}
	return nil
}

func geometry(settings map[string]float64) ([]byte, error) {
	if len(settings) != len(geometryKeys) {
		return nil, fmt.Errorf("incomplete resolved geometry")
	}
	w, h := settings["width"], settings["height"]
	l, r, t, b := settings["margin_left"], settings["margin_right"], settings["margin_top"], settings["margin_bottom"]
	if w <= l+r || h <= t+b {
		return nil, fmt.Errorf("page margins leave no receiving area")
	}
	return []byte(fmt.Sprintf("/* Resolved geometry in CSS px; author template CSS follows. */\n.tyse-page { width:%gpx; height:%gpx; }\n.tyse-main { position:fixed; left:%gpx; top:%gpx; width:%gpx; height:%gpx; flow-from:main; }\n", w, h, l, t, w-l-r, h-t-b)), nil
}
