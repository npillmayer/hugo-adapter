package process

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLookupUsesExplicitAbsoluteSearchPaths(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "fixture-tool")
	if e := os.WriteFile(exe, []byte("fixture"), 0700); e != nil {
		t.Fatal(e)
	}
	if p, e := Lookup("fixture-tool", []string{"PATH=.:relative:" + root}); e != nil || p != exe {
		t.Fatal(p, e)
	}
	if _, e := Lookup("fixture-tool", nil); e == nil {
		t.Fatal("consulted ambient environment")
	}
	if _, e := Lookup("../fixture-tool", []string{"PATH=" + root}); e == nil {
		t.Fatal("relative tool path accepted")
	}
	if e := os.Chmod(exe, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := Lookup(exe, nil); e == nil {
		t.Fatal("nonexecutable tool accepted")
	}
}
