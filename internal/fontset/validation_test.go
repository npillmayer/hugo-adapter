package fontset

import (
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func TestExternalReportBoundary(t *testing.T) {
	valid := `{"actual":{"family":null,"weight":null,"slant":null},"confidence":"HIGH","explanation":"fixture"}`
	var match selection
	if err := decodeWire([]byte(valid), &match); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		strings.Replace(valid, `"confidence":"HIGH"`, `"confidence":"HIGH","confidence":"LOW"`, 1),
		strings.Replace(valid, `"family":null`, `"Family":null`, 1),
		strings.Replace(valid, `"family":null`, `"family":null,"future":true`, 1),
		strings.Replace(valid, `"confidence":"HIGH"`, `"confidence":null`, 1),
		strings.Replace(valid, `,"explanation":"fixture"`, ``, 1),
		valid + `{}`,
		`null`,
	} {
		if err := decodeWire([]byte(raw), &match); err == nil {
			t.Fatalf("accepted malformed/ambiguous report: %s", raw)
		}
	}
}

func TestRequirementsAndMappingBoundaries(t *testing.T) {
	for _, raw := range []string{
		"default: {path: a.ttf, path: b.ttf}\n",
		"default: &source {path: a.ttf}\nfallbacks: [*source]\n",
		"default: {path: a.ttf}\n---\ndefault: {path: b.ttf}\n",
		"default: {path: a.ttf, find: {name: [Body]}}\n",
		"default: {path: a.ttf, face: 0}\n",
		"default: {path: a.ttf, axes: {wght: 400}}\n",
		"default: {path: a.ttf, typo: true}\n",
		"default: null\n",
	} {
		if _, err := loadRequirements([]byte(raw)); err == nil {
			t.Fatalf("accepted ambiguous/unsupported requirements: %s", raw)
		}
	}
	roles, err := loadRequirements([]byte(findRequirements))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		"default: fonts/a.ttf\n",
		"default: fonts/a.ttf\nrules: [{family: fallback, path: fonts/b.ttf}, {family: unused, path: fonts/c.ttf}]\n",
		"default: fonts/a.ttf\nfallbacks: [fonts/b.ttf]\nrules: [{family: changed, path: fonts/c.ttf}]\n",
	} {
		if _, err := mappingPaths([]byte(raw), roles); err == nil {
			t.Fatalf("accepted incomplete or reordered mapping: %s", raw)
		}
	}
}

func TestFontProfileRejectsInvalidStructure(t *testing.T) {
	for name, mutate := range map[string]func([]byte){
		"collection": func(b []byte) { copy(b, "ttcf") },
		"cff":        func(b []byte) { copy(b, "OTTO") },
		"variable":   func(b []byte) { copy(b[12:], "fvar") },
		"bitmap":     func(b []byte) { copy(b[12:], "EBDT") },
		"duplicate":  func(b []byte) { copy(b[28:32], b[12:16]) },
		"overlap":    func(b []byte) { copy(b[36:40], b[20:24]) },
		"bounds":     func(b []byte) { binary.BigEndian.PutUint32(b[20:], uint32(len(b))) },
		"directory":  func(b []byte) { binary.BigEndian.PutUint16(b[4:], 65535) },
	} {
		t.Run(name, func(t *testing.T) {
			b := fixtureFont(1)
			mutate(b)
			if err := staticFont(b); err == nil {
				t.Fatal("accepted incompatible or malformed font")
			}
		})
	}
}

func TestApplyRechecksCancellationAndGuardAtCommit(t *testing.T) {
	f := newFixture(t)
	a := f.apply(f.plan())
	f.fake.seed++
	p := f.plan()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := f.service.Apply(ctx, f.options.Target, f.options.Design, f.options.Policy, p.Reference, func(commit func() error) error {
		cancel()
		return commit()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("commit cancellation: %v", err)
	}
	_, err = f.service.Apply(context.Background(), f.options.Target, f.options.Design, f.options.Policy, p.Reference, func(func() error) error {
		return workspace.ErrConflict
	})
	if !errors.Is(err, workspace.ErrConflict) {
		t.Fatalf("settings guard failure: %v", err)
	}
	current, _, err := f.service.Current(f.options.Target)
	if err != nil || current.Reference() != a.Reference() {
		t.Fatalf("guard failure changed accepted set: %v", err)
	}
}
