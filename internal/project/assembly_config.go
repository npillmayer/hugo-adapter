package project

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	"gopkg.in/yaml.v3"
)

// PrepareAssembly retains a small, immutable base configuration outside both
// the source and build workspace. Save remains the settings commit point; an
// interrupted edit may leave an unreferenced input, never a partial config.
// gitInfo is an explicit author decision, not a hidden build-time override.
func (d *Document) PrepareAssembly(gitInfo *bool) (*Document, error) {
	c, _, err := d.InspectionContext(nil)
	if err != nil {
		return nil, err
	}
	s := d.Settings()
	if len(s.Hugo.ConfigFiles) == 0 {
		return nil, fmt.Errorf("assembly preparation requires explicit Hugo config files")
	}
	root, err := workspace.CanonicalPath(d.Path() + ".inputs")
	if err != nil {
		return nil, err
	}
	for _, p := range []string{c.Source, c.WorkDir, c.IntegrationDir} {
		if p == "" {
			continue
		}
		p, err = workspace.CanonicalPath(p)
		if err != nil {
			return nil, err
		}
		if overlap(root, p) {
			return nil, fmt.Errorf("assembly inputs must be outside source, workDir and integrationDir; choose an external adapter settings file")
		}
	}
	store, err := workspace.Open(root, d.Path())
	if err != nil {
		return nil, err
	}
	defer store.Close()
	values := map[string]any{}
	if old := s.Hugo.AssemblyConfig; old != "" {
		if filepath.Dir(filepath.Dir(filepath.Dir(old))) != root || filepath.Base(old) != "hugo.execution.json" {
			return nil, fmt.Errorf("unrecognized assembly config ownership")
		}
		files, err := store.Read(workspace.ArtifactRef{Kind: "inputs", ID: filepath.Base(filepath.Dir(old))})
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(files["hugo.execution.json"], &values); err != nil {
			return nil, err
		}
	}
	values["resourceDir"] = filepath.Join(c.WorkDir, "cache", "hugo-resources")
	if gitInfo != nil {
		values["enableGitInfo"] = *gitInfo
	}
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return nil, err
	}
	ref := workspace.ArtifactRef{Kind: "inputs", ID: string(contract.FileHash(data))}
	if err := store.Put(ref, map[string][]byte{"hugo.execution.json": data}); err != nil {
		return nil, err
	}
	name := filepath.Join(root, ref.Kind, ref.ID, "hugo.execution.json")
	configs := []string{}
	for _, item := range s.Hugo.ConfigFiles {
		if item != s.Hugo.AssemblyConfig {
			configs = append(configs, item)
		}
	}
	configs = append(configs, name)
	return d.edited(func(root *yaml.Node) error {
		h := mapping(root, "hugo")
		put(h, "configFiles", configs)
		put(h, "assemblyConfig", name)
		return nil
	})
}
