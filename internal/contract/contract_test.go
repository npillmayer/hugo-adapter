package contract

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func request(t *testing.T) Request {
	t.Helper()
	r, err := (Request{SchemaVersion: 1, PublicationID: "starter-book", ProofID: "chapter-2", Root: "/book", Language: "en",
		Order: "navigation", Selection: Selection{Mode: "include", Paths: []string{"/book/02-structure"}},
		PageTemplate: "book-a5", ChapterNumbers: "authored", TOC: true, OmittedReferences: "website"}).WithRevision(map[string]string{"source": "/site"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestRevisionDomainsAndNoSelfHash(t *testing.T) {
	r := request(t)
	again, err := r.WithRevision(map[string]string{"source": "/site"})
	if err != nil {
		t.Fatal(err)
	}
	if again.ConfigRevision != r.ConfigRevision {
		t.Fatal("revision hashed itself")
	}
	r.TOC = false
	changed, err := r.WithRevision(map[string]string{"source": "/site"})
	if err != nil {
		t.Fatal(err)
	}
	if changed.ConfigRevision == r.ConfigRevision {
		t.Fatal("intent change not reflected")
	}
	a, _ := NewInspectionID(map[string]int{"b": 2, "a": 1})
	b, _ := NewInspectionID(map[string]int{"a": 1, "b": 2})
	p, _ := NewPlanID(map[string]int{"a": 1, "b": 2})
	if a != b || string(a) == string(p) || string(FileHash([]byte("x"))) == string(EnvironmentHash([]byte("x"))) {
		t.Fatal("unstable or conflated identities")
	}
}
func TestAnchorEncoding(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range []string{"/book/a-b", "/book/a/b", "/book/é", "/book/e", "/book/02-structure"} {
		for _, lang := range []string{"en", "fr"} {
			a, err := Anchor(lang, p)
			if err != nil || seen[a] {
				t.Fatal("anchor collision", err)
			}
			seen[a] = true
			if strings.Contains(a, "--") {
				t.Fatal("member encoder consumed heading separator")
			}
		}
	}
	for _, p := range []string{"book/x", "/book//x", "/book/../x", "/book/x/", "/book/x#map", "/book/x?y", "/book/\\x"} {
		if _, err := Anchor("en", p); err == nil {
			t.Fatalf("invalid logical path accepted: %q", p)
		}
	}
}
func TestManifestSchemaIncludesSourceURL(t *testing.T) {
	r := request(t)
	anchor, _ := Anchor("en", "/book/02-structure")
	m := Manifest{SchemaVersion: 1, Request: r, Resolution: Resolution{EligiblePaths: []string{"/book/02-structure"}}, HTML: "/manual/_tyse/document.html",
		Styles: []string{"/manual/tyse/print.css"}, Members: []Member{{Path: "/book/02-structure", Source: "book/02-structure.md", SourceURL: "/manual/book/02-structure/", Role: "chapter", Title: "Understand the Structure", Number: "2", Anchor: anchor}}}
	if err := m.ValidateShape(); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Manifest
	if err := DecodeStrict(b, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := decoded.ValidateShape(); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][]byte{
		"unknown":       bytes.Replace(b, []byte(`"schema_version":1`), []byte(`"schema_version":1,"typo":true`), 1),
		"duplicate":     bytes.Replace(b, []byte(`"schema_version":1`), []byte(`"schema_version":1,"schema_version":1`), 1),
		"trailing":      append(bytes.Clone(b), []byte(` {}`)...),
		"null":          bytes.Replace(b, []byte(`"toc":true`), []byte(`"toc":null`), 1),
		"missing false": bytes.Replace(b, []byte(`"include_root_content":false,`), nil, 1),
		"wrong case":    bytes.Replace(b, []byte(`"include_root_content"`), []byte(`"INCLUDE_ROOT_CONTENT"`), 1),
	} {
		t.Run(name, func(t *testing.T) {
			var v Manifest
			if err := DecodeStrict(bad, &v); err == nil {
				t.Fatal("ambiguous JSON accepted")
			}
		})
	}
	m.Members[0].SourceURL = ""
	if err := m.ValidateShape(); err == nil {
		t.Fatal("source URL inferred instead of required")
	}
}
