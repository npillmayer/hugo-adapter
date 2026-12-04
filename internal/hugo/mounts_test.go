package hugo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMissingExplicitMountProjection(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"content", "data", "i18n", "assets", "static", "external-layouts"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	mount := func(source, target string) Object {
		a, _ := json.Marshal(source)
		b, _ := json.Marshal(target)
		return Object{"source": a, "target": b}
	}
	full := []Object{}
	for _, name := range []string{"content", "data", "layouts", "i18n", "archetypes", "assets", "static"} {
		full = append(full, mount(name, name))
	}
	full = append(full, mount("external-layouts", "layouts"))
	stream, err := ProjectMountStream(root, full, func(Object) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, m := range stream {
		s, _ := required[string](m, "source")
		got = append(got, s)
	}
	// This ordering was observed on real Hugo 0.170.1 in the P4 site fixture:
	// missing layouts is replaced by the package; archetypes gets a fallback.
	want := []string{"content", "data", "i18n", "assets", "static", "external-layouts", "archetypes"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v want %v", got, want)
	}
	implicit, err := ProjectMountStream(root, full[:7], func(Object) bool { return false })
	if err != nil || len(implicit) != 7 {
		t.Fatal("implicit defaults were dropped", err)
	}
}
