package app

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/plan"
)

type sourceFile struct {
	Path   string                `json:"path"`
	Kind   string                `json:"kind"`
	Digest contract.FileRevision `json:"digest,omitempty"`
}
type sourceObservation struct {
	Digest contract.FileRevision `json:"digest"`
	Files  []sourceFile          `json:"files"`
}

// Observe the complete physical trees of all resolved mounts, conservatively
// ignoring filters. Missing sources and directory membership are represented.
// This observes bytes before/after a live build, not an atomic source snapshot.
func observeSources(c plan.Current) (sourceObservation, error) {
	seen := map[string]bool{}
	files := []sourceFile{}
	var total int64
	for _, m := range c.Mounts {
		base := c.Plan.Basis.Context.Source
		if m.Owner != "project" {
			base = c.Plan.Basis.Upstream.Directory
		}
		source := m.Source
		if !filepath.IsAbs(source) {
			source = filepath.Join(base, source)
		}
		err := filepath.WalkDir(source, func(p string, d fs.DirEntry, err error) error {
			if seen[p] {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			seen[p] = true
			if os.IsNotExist(err) && p == source {
				files = append(files, sourceFile{Path: p, Kind: "absent"})
				return nil
			}
			if err != nil {
				return err
			}
			if len(files) > 20000 {
				return fmt.Errorf("source inventory limit exceeded")
			}
			if d.IsDir() {
				files = append(files, sourceFile{Path: p, Kind: "directory"})
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("unsupported nonregular source: %s", p)
			}
			f, err := os.Open(p)
			if err != nil {
				return err
			}
			defer f.Close()
			before, err := f.Stat()
			if err != nil {
				return err
			}
			total += before.Size()
			if before.Size() > 64<<20 || total > 512<<20 {
				return fmt.Errorf("source byte limit exceeded")
			}
			digest, err := contract.FileHashReader(f)
			if err != nil {
				return err
			}
			after, err := os.Stat(p)
			if err != nil {
				return err
			}
			if !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
				return fmt.Errorf("source changed while observing")
			}
			files = append(files, sourceFile{p, "file", digest})
			return nil
		})
		if err != nil {
			return sourceObservation{}, err
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	b, _ := json.Marshal(files)
	return sourceObservation{contract.FileHash(b), files}, nil
}

func launchStorage(c plan.Current) error {
	var resourceDir string
	if err := json.Unmarshal(c.Config["resourcedir"], &resourceDir); err != nil {
		return err
	}
	want := filepath.Join(c.Plan.Basis.Context.WorkDir, "cache", "hugo-resources")
	if !filepath.IsAbs(resourceDir) || filepath.Clean(resourceDir) != want {
		return fmt.Errorf("%w: configure resourceDir as %s in an explicit external base config and replan", ErrPrerequisite, want)
	}
	// Avoid build-time source generators beyond the retained Hugo lock. Their
	// outputs/inputs need separate qualification before enabling these features.
	var build struct {
		Stats struct {
			Enable bool `json:"enable"`
		} `json:"buildstats"`
	}
	if err := json.Unmarshal(c.Config["build"], &build); err != nil {
		return err
	}
	if build.Stats.Enable {
		return fmt.Errorf("%w: buildStats source writes are not qualified", ErrPrerequisite)
	}
	for _, key := range []string{"watch", "rendertomemory"} {
		if strings.TrimSpace(string(c.Config[key])) == "true" {
			return fmt.Errorf("%w: finite disk output required", ErrPrerequisite)
		}
	}
	return nil
}
