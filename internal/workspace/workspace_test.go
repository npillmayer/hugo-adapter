package workspace

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

func store(t *testing.T) (*Store, string) {
	t.Helper()
	base := t.TempDir()
	dir := filepath.Join(base, "work")
	s, err := Open(dir, filepath.Join(base, "tyse.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dir
}

func TestGenerationOutputAndLogsRejectReplacedRoots(t *testing.T) {
	s, dir := store(t)
	id, dest, err := s.AllocateGeneration()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteBuild(id, "launch.json", []byte("launch")); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteBuild(id, "launch.json", []byte("overwrite")); err == nil {
		t.Fatal("overwrote launch record")
	}
	r, err := s.OpenBuildOutput(id)
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), dest); err != nil {
		t.Fatal(err)
	}
	if r, err := s.OpenBuildOutput(id); err == nil {
		r.Close()
		t.Fatal("followed replaced output root")
	}
	base := filepath.Join(dir, "builds", string(id))
	moved := base + "-moved"
	if err := os.Rename(base, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(moved, base); err != nil {
		t.Fatal(err)
	}
	if err := s.WriteBuild(id, "stdout.log", []byte("log")); err == nil {
		t.Fatal("wrote through replaced generation")
	}
}
func TestOwnershipAndPathBoundaries(t *testing.T) {
	base := t.TempDir()
	foreign := filepath.Join(base, "foreign")
	if err := os.Mkdir(foreign, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(foreign, "author.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(foreign, filepath.Join(base, "tyse.yaml")); !errors.Is(err, ErrUnowned) {
		t.Fatalf("adopted foreign directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(foreign, markerName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrote ownership into foreign directory")
	}
	s, dir := store(t)
	if _, err := Open(dir, filepath.Join(base, "other.yaml")); !errors.Is(err, ErrUnowned) {
		t.Fatalf("wrong owner accepted: %v", err)
	}
	for _, name := range []string{"../outside", "/absolute", "a/../../outside", "a\\b", artifactMarker, "a/./b"} {
		if err := s.Put(ArtifactRef{"plans", "p1"}, map[string][]byte{name: []byte("bad")}); err == nil {
			t.Fatalf("path accepted: %q", name)
		}
	}
	outside := filepath.Join(base, "outside")
	if err := os.Mkdir(outside, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "plans")); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ArtifactRef{"plans", "p1"}, map[string][]byte{"overlay.yaml": []byte("bad")}); err == nil {
		t.Fatal("symlink namespace accepted")
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 0 {
		t.Fatal("escaped managed root")
	}
}
func TestWorkspaceCanShareSettingsDirectory(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "tyse.yaml")
	if _, err := AtomicFile(settings, "", []byte("schemaVersion: 1\n")); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir, settings)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	second, err := Open(dir, settings)
	if err != nil {
		t.Fatal(err)
	}
	second.Close()
	if err := s.Put(ArtifactRef{"plans", "p1"}, map[string][]byte{"overlay.yaml": []byte("example")}); err != nil {
		t.Fatal(err)
	}
}
func TestImmutableArtifactsAndReferenceCAS(t *testing.T) {
	s, dir := store(t)
	p1 := ArtifactRef{"plans", "p1"}
	p2 := ArtifactRef{"plans", "p2"}
	files := map[string][]byte{"overlay.yaml": []byte("one"), "metadata/context.json": []byte("{}")}
	if err := s.Put(p1, files); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(p1, files); err != nil {
		t.Fatal("identical reuse failed", err)
	}
	if err := s.Put(p1, map[string][]byte{"overlay.yaml": []byte("different")}); !errors.Is(err, ErrConflict) {
		t.Fatal("rewrote immutable artifact", err)
	}
	files["overlay.yaml"][0] = 'X'
	read, err := s.Read(p1)
	if err != nil {
		t.Fatal(err)
	}
	if string(read["overlay.yaml"]) != "one" {
		t.Fatal("artifact aliases caller bytes")
	}
	if err := s.UpdateReference("active-plan", "", p1); err != nil {
		t.Fatal(err)
	}
	old, rev, err := s.Reference("active-plan")
	if err != nil || old.Artifact != p1 {
		t.Fatal("bad first reference", err)
	}
	if err := s.Put(p2, map[string][]byte{"overlay.yaml": []byte("two")}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateReference("active-plan", "", p2); !errors.Is(err, ErrConflict) {
		t.Fatal("stale reference accepted", err)
	}
	if err := s.UpdateReference("active-plan", rev, ArtifactRef{"plans", "absent"}); err == nil {
		t.Fatal("missing artifact accepted")
	}
	still, after, _ := s.Reference("active-plan")
	if still != old || after != rev {
		t.Fatal("failure replaced previous reference")
	}
	if err := s.UpdateReference("active-plan", rev, p2); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plans/p1/overlay.yaml"), []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(p1); !errors.Is(err, ErrCorrupt) {
		t.Fatal("modified artifact was accepted", err)
	}
	_, latest, _ := s.Reference("active-plan")
	if err := s.UpdateReference("active-plan", latest, p1); !errors.Is(err, ErrCorrupt) {
		t.Fatal("corrupt target was promoted", err)
	}
	if current, _, _ := s.Reference("active-plan"); current.Artifact != p2 {
		t.Fatal("failure lost last reference")
	}
}
func TestUnownedArtifactAndReferenceRefused(t *testing.T) {
	s, dir := store(t)
	if err := os.MkdirAll(filepath.Join(dir, "plans/p1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ArtifactRef{"plans", "p1"}, map[string][]byte{"x": []byte("y")}); !errors.Is(err, ErrUnowned) {
		t.Fatal("adopted unmarked directory", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "state"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state/active-plan.json"), []byte("author data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateReference("active-plan", "", ArtifactRef{"plans", "p1"}); !errors.Is(err, ErrUnowned) {
		t.Fatal("overwrote unowned reference", err)
	}
}
func TestAtomicWriteFailureAndSymlinkRefusal(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "settings.yaml")
	rev, err := AtomicFile(name, "", []byte("old"))
	if err != nil {
		t.Fatal(err)
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	want := errors.New("injected rename failure")
	if _, err := replace(r, "settings.yaml", rev, []byte("new"), func(string, string) error { return want }); !errors.Is(err, want) {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(name)
	if !bytes.Equal(b, []byte("old")) {
		t.Fatal("failed rename replaced old contents")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if len(e.Name()) >= 5 && e.Name()[:5] == ".tmp-" {
			t.Fatal("temporary file leaked")
		}
	}
	alias := filepath.Join(dir, "alias.yaml")
	if err := os.Symlink(name, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := AtomicFile(alias, rev, []byte("new")); !errors.Is(err, ErrUnowned) {
		t.Fatal("symlink settings destination accepted", err)
	}
}
func TestConcurrentWritersAndLockRelease(t *testing.T) {
	s, _ := store(t)
	p := ArtifactRef{"plans", "p1"}
	if err := s.Put(p, map[string][]byte{"x": []byte("data")}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; results <- s.UpdateReference("active-plan", "", p) }()
	}
	close(start)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else if !errors.Is(err, ErrBusy) && !errors.Is(err, ErrConflict) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("wanted one writer, got %d", success)
	}
	err := s.WithLock(func(*Transaction) error {
		if err := s.WithLock(func(*Transaction) error { return nil }); !errors.Is(err, ErrBusy) {
			t.Fatalf("nested writer not excluded: %v", err)
		}
		return errors.New("abort")
	})
	if err == nil {
		t.Fatal("callback error lost")
	}
	if err := s.WithLock(func(*Transaction) error { return nil }); err != nil {
		t.Fatal("lock retained after failure", err)
	}
	var expired *Transaction
	if err := s.WithLock(func(tx *Transaction) error { expired = tx; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := expired.UpdateReference("later", "", p); err == nil {
		t.Fatal("expired transaction wrote without a lock")
	}
}
func TestFreshGenerations(t *testing.T) {
	s, _ := store(t)
	seen := map[contract.GenerationID]bool{}
	for range 3 {
		id, dest, err := s.AllocateGeneration()
		if err != nil {
			t.Fatal(err)
		}
		if seen[id] || id == "" {
			t.Fatal("generation reused")
		}
		seen[id] = true
		entries, err := os.ReadDir(dest)
		if err != nil || len(entries) != 0 {
			t.Fatal("generation destination not empty", err)
		}
	}
}
