package fontset

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

func TestRealMacOSCatalogRefresh(t *testing.T) {
	if os.Getenv("TYSE_P10_REFRESH_MACOS") != "1" || os.Getenv("TYSE_P10_FONTFIND") == "" {
		t.Skip("set TYSE_P10_REFRESH_MACOS=1 and TYSE_P10_FONTFIND for explicit host qualification")
	}
	root := t.TempDir()
	store, err := workspace.Open(filepath.Join(root, "work"), filepath.Join(root, "adapter.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	env, err := (project.Overrides{}).Apply([]string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin"})
	if err != nil {
		t.Fatal(err)
	}
	s := Service{Store: store}
	ref, err := s.Refresh(context.Background(), project.ResolvedTool{Executable: os.Getenv("TYSE_P10_FONTFIND"), Timeout: 60 * time.Second, Environment: env}, "macos")
	if err != nil {
		t.Fatal(err)
	}
	files, err := store.Read(ref)
	if err != nil {
		t.Fatal(err)
	}
	var result refreshed
	if err := decodeWire(files["refresh.json"], &result); err != nil {
		t.Fatal(err)
	}
	if current, _, err := s.Current(Target{"publication", "book"}); err != nil || current != nil {
		t.Fatal("catalog refresh activated fonts")
	}
	if p := os.Getenv("TYSE_P10_REFRESH_REPORT"); p != "" {
		var snapshot catalogSnapshot
		if err := contract.DecodeStrict(files["snapshot.json"], &snapshot); err != nil {
			t.Fatal(err)
		}
		b, err := json.MarshalIndent(struct {
			Provider string
			Entries  int
			Snapshot catalogSnapshot
		}{Provider: "macos", Entries: result.Entries, Snapshot: snapshot}, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		diskWrite(t, p, b)
	}
	t.Logf("macOS provider refreshed and inspected %d records into disposable adapter storage; no fonts activated", result.Entries)
}
