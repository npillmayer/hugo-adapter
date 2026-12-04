package hugo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"
)

var configNames = []string{"hugo.toml", "hugo.yaml", "hugo.yml", "hugo.json", "config.toml", "config.yaml", "config.yml", "config.json"}

const sourceLimit = 4 << 20

type sourceInventory struct {
	Records          []SourceRecord
	Raw              map[string][]byte
	Declarations     []Declaration
	Issues           []string
	Errors           []string
	Documents        map[string]*yaml.Node
	ModuleRoots      map[string]string
	DeclaredVersions map[string]string
	ProjectConfig    string
	ProjectConfigs   []string
}

func (i sourceInventory) fingerprint() contract.FileRevision {
	b, _ := json.Marshal(i.Records)
	return contract.FileHash(b)
}
func (i *sourceInventory) issue(s string) {
	for _, old := range i.Issues {
		if old == s {
			return
		}
	}
	i.Issues = append(i.Issues, s)
}

func readStable(name string) ([]byte, string, error) {
	real, err := filepath.EvalSymlinks(name)
	if err != nil {
		return nil, "", err
	}
	f, err := os.Open(real)
	if err != nil {
		return nil, real, err
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return nil, real, err
	}
	if !before.Mode().IsRegular() || before.Size() > sourceLimit {
		return nil, real, fmt.Errorf("unsupported source type/size")
	}
	b, err := io.ReadAll(io.LimitReader(f, sourceLimit+1))
	if err != nil {
		return nil, real, err
	}
	after, err := os.Stat(real)
	if err != nil {
		return nil, real, err
	}
	if len(b) > sourceLimit || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		return nil, real, fmt.Errorf("source changed while reading")
	}
	return b, real, nil
}
func (i *sourceInventory) file(name, owner, role string, parse bool) {
	name = filepath.Clean(name)
	for _, r := range i.Records {
		if r.Path == name {
			return
		}
	}
	r := SourceRecord{Path: name, Owner: owner, Role: role, Kind: "file"}
	b, real, err := readStable(name)
	if errors.Is(err, fs.ErrNotExist) {
		i.Records = append(i.Records, r)
		return
	}
	if err != nil {
		i.issue("source_unreadable")
		i.Errors = append(i.Errors, err.Error())
		i.Records = append(i.Records, r)
		return
	}
	r.Exists = true
	r.RealPath = real
	r.Digest = contract.FileHash(b)
	i.Records = append(i.Records, r)
	i.Raw[name] = b
	if parse {
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".yaml" && ext != ".yml" && ext != ".json" {
			i.issue("unsupported_source_format")
			return
		}
		dec := yaml.NewDecoder(bytes.NewReader(b))
		var n yaml.Node
		if err := dec.Decode(&n); err != nil || len(n.Content) != 1 || n.Content[0].Kind != yaml.MappingNode {
			i.issue("source_parse_failed")
			return
		}
		var extra yaml.Node
		if dec.Decode(&extra) != io.EOF {
			i.issue("source_parse_failed")
			return
		}
		i.Documents[name] = n.Content[0]
		i.walk(n.Content[0], name, "")
	}
}
func (i *sourceInventory) walk(n *yaml.Node, name, field string) {
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		i.issue("source_alias_or_merge")
		return
	}
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for p := 0; p < len(n.Content); p += 2 {
			k, v := n.Content[p], n.Content[p+1]
			key := k.Value
			comparison := key
			underParams := false
			for _, part := range strings.Split(field, ".") {
				if strings.EqualFold(part, "params") {
					underParams = true
					break
				}
			}
			if !underParams {
				comparison = strings.ToLower(key)
			}
			if k.Tag != "!!str" || seen[comparison] || key == "<<" {
				i.issue("source_alias_or_merge")
				continue
			}
			seen[comparison] = true
			full := key
			if field != "" {
				full = field + "." + key
			}
			i.Declarations = append(i.Declarations, Declaration{Field: full, Path: name, Line: k.Line, Column: k.Column, Certainty: "candidate"})
			if strings.Contains(strings.ToLower(full), "module.mounts") && (strings.EqualFold(key, "includefiles") || strings.EqualFold(key, "excludefiles") || strings.EqualFold(key, "lang")) {
				i.issue("removed_mount_field")
			}
			i.walk(v, name, full)
		}
	} else if n.Kind == yaml.SequenceNode {
		for _, v := range n.Content {
			i.walk(v, name, field+"[]")
		}
	}
}
func field(n *yaml.Node, keys ...string) *yaml.Node {
	for _, key := range keys {
		if n == nil || n.Kind != yaml.MappingNode {
			return nil
		}
		var found *yaml.Node
		for p := 0; p < len(n.Content); p += 2 {
			if strings.EqualFold(n.Content[p].Value, key) {
				found = n.Content[p+1]
				break
			}
		}
		n = found
	}
	return n
}
func scalar(n *yaml.Node) string {
	if n != nil && n.Kind == yaml.ScalarNode {
		return n.Value
	}
	return ""
}
func (i *sourceInventory) presence(name, owner, role string) {
	for _, r := range i.Records {
		if r.Path == filepath.Clean(name) {
			return
		}
	}
	r := SourceRecord{Path: filepath.Clean(name), Owner: owner, Role: role, Kind: "path"}
	info, err := os.Stat(name)
	if err == nil {
		r.Exists = true
		r.RealPath, _ = filepath.EvalSymlinks(name)
		if info.IsDir() {
			r.Kind = "directory"
		} else {
			r.Kind = "file"
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		i.issue("source_unreadable")
	}
	i.Records = append(i.Records, r)
}
func (i *sourceInventory) mountInputs(base, owner string, doc *yaml.Node) {
	for _, component := range []string{"content", "data", "layouts", "i18n", "archetypes", "assets", "static"} {
		i.presence(filepath.Join(base, component), owner, "mount-source")
	}
	mounts := field(doc, "module", "mounts")
	if mounts == nil {
		return
	}
	if mounts.Kind != yaml.SequenceNode {
		i.issue("mount_declarations_unqualified")
		return
	}
	for _, mount := range mounts.Content {
		source := scalar(field(mount, "source"))
		target := scalar(field(mount, "target"))
		if source == "" || target == "" {
			i.issue("mount_declarations_unqualified")
			continue
		}
		if !filepath.IsAbs(source) {
			source = filepath.Join(base, source)
		}
		i.presence(source, owner, "mount-source")
	}
}
func (i *sourceInventory) dir(name, owner, role string, configs bool) {
	r := SourceRecord{Path: filepath.Clean(name), Owner: owner, Role: role, Kind: "directory"}
	info, err := os.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		i.Records = append(i.Records, r)
		return
	}
	if err != nil || !info.IsDir() {
		i.issue("unsupported_directory")
		i.Records = append(i.Records, r)
		return
	}
	r.Exists = true
	r.RealPath, _ = filepath.EvalSymlinks(name)
	var listing []string
	count := 0
	err = filepath.WalkDir(name, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		count++
		if count > 4096 {
			return fmt.Errorf("directory inventory limit exceeded")
		}
		rel, _ := filepath.Rel(name, p)
		listing = append(listing, rel+":"+d.Type().String())
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink in configuration directory")
		}
		if configs && !d.IsDir() {
			ext := strings.ToLower(filepath.Ext(p))
			if ext == ".toml" || ext == ".yaml" || ext == ".yml" || ext == ".json" {
				i.file(p, owner, role, true)
			}
		}
		return nil
	})
	if err != nil {
		i.issue("source_unreadable")
		i.Errors = append(i.Errors, err.Error())
	}
	sort.Strings(listing)
	b, _ := json.Marshal(listing)
	r.Digest = contract.FileHash(b)
	i.Records = append(i.Records, r)
}
func envValues(env project.Environment) map[string]string {
	v := map[string]string{}
	for _, e := range env.Entries() {
		k, value, _ := strings.Cut(e, "=")
		v[k] = value
	}
	return v
}

func inventory(c project.Context, env project.Environment, overlays ...*workspace.ArtifactRef) sourceInventory {
	i := sourceInventory{Raw: map[string][]byte{}, Documents: map[string]*yaml.Node{}, ModuleRoots: map[string]string{}, DeclaredVersions: map[string]string{}}
	selected := map[string]bool{}
	for _, name := range c.ConfigFiles {
		p := name
		if !filepath.IsAbs(p) {
			p = filepath.Join(c.Source, p)
		}
		selected[filepath.Clean(p)] = true
		i.file(p, "project", "selected", true)
	}
	for _, name := range configNames {
		p := filepath.Join(c.Source, name)
		role := "excluded"
		if len(selected) == 0 {
			role = "candidate"
		}
		if selected[p] {
			role = "selected"
		}
		i.file(p, "project", role, len(selected) == 0)
	}
	if len(c.ConfigFiles) == 0 {
		i.issue("explicit_config_required")
	}
	for _, name := range c.ConfigFiles {
		if !filepath.IsAbs(name) {
			name = filepath.Join(c.Source, name)
		}
		name = filepath.Clean(name)
		i.ProjectConfigs = append(i.ProjectConfigs, name)
		if i.Documents[name] == nil {
			i.issue("selected_config_unavailable")
		}
	}
	if len(i.ProjectConfigs) > 0 {
		i.ProjectConfig = i.ProjectConfigs[0]
	}
	configDir := c.ConfigDir
	if !filepath.IsAbs(configDir) {
		configDir = filepath.Join(c.Source, configDir)
	}
	i.dir(configDir, "project", "config-directory", true)
	for _, r := range i.Records {
		if r.Role == "config-directory" && r.Kind == "file" && r.Exists {
			i.issue("config_directory_composition_unqualified")
		}
	}
	for _, name := range []string{"go.mod", "go.sum", "go.work", "go.work.sum"} {
		i.file(filepath.Join(c.Source, name), "project", "module-input", false)
	}
	i.dir(filepath.Join(c.Source, "_vendor"), "project", "vendor", false)
	if info, err := os.Stat(filepath.Join(c.Source, "_vendor")); err == nil && info.IsDir() {
		i.issue("vendoring_unqualified")
	}
	if data, ok := i.Raw[filepath.Join(c.Source, "go.mod")]; ok {
		f, err := modfile.Parse("go.mod", data, nil)
		if err != nil {
			i.issue("module_manifest_invalid")
			i.Errors = append(i.Errors, err.Error())
		} else {
			for _, r := range f.Require {
				i.DeclaredVersions[r.Mod.Path] = r.Mod.Version
			}
			if len(f.Replace) > 0 {
				i.issue("go_module_replacements_unqualified")
			}
		}
	}
	e := envValues(env)
	if e["GOWORK"] != "off" || e["HUGO_MODULE_WORKSPACE"] != "off" {
		i.issue("workspaces_must_be_explicitly_disabled")
	}
	if e["GOFLAGS"] != "" {
		i.issue("go_flags_unqualified")
	}
	for name := range e {
		if !strings.HasPrefix(name, "HUGO") || len(name) < 6 {
			continue
		}
		delim := name[4:5]
		parts := strings.Split(strings.ToLower(name[5:]), delim)
		key := strings.Join(parts, ".")
		allowed := strings.HasPrefix(key, "params.") || key == "builddrafts" || key == "buildfuture" || key == "buildexpired" || key == "module.replacements" || key == "module.workspace" || key == "module.proxy"
		if !allowed || ((strings.HasPrefix(key, "module.")) && delim != "_") {
			i.issue("environment_override_unqualified")
		}
	}
	replacements := map[string]string{}
	if raw := e["HUGO_MODULE_REPLACEMENTS"]; raw != "" {
		for _, entry := range strings.Split(raw, ",") {
			from, to, ok := strings.Cut(entry, "->")
			from = strings.TrimSpace(from)
			to = strings.TrimSpace(to)
			if !ok || from == "" || !filepath.IsAbs(to) || replacements[from] != "" {
				i.issue("replacement_syntax_unqualified")
				continue
			}
			replacements[from] = to
		}
	}
	visited := map[string]bool{}
	var modules func(string, *yaml.Node)
	modules = func(owner string, doc *yaml.Node) {
		languages := field(doc, "languages")
		if languages != nil && languages.Kind == yaml.MappingNode {
			for p := 1; p < len(languages.Content); p += 2 {
				if field(languages.Content[p], "module") != nil {
					i.issue("language_module_selection_unqualified")
				}
			}
		}
		if field(doc, "theme") != nil {
			i.issue("legacy_theme_selection_unqualified")
		}
		if field(doc, "caches") != nil {
			i.issue("cache_config_unqualified")
		}
		for _, key := range []string{"layoutDir", "staticDir", "contentDir", "assetDir", "dataDir", "i18nDir", "themesDir"} {
			if field(doc, key) != nil {
				i.issue("legacy_directory_unqualified")
			}
		}
		m := field(doc, "module")
		if field(m, "replacements") != nil || field(m, "workspace") != nil {
			i.issue("module_config_selection_unqualified")
		}
		imports := field(m, "imports")
		if imports == nil {
			return
		}
		if imports.Kind != yaml.SequenceNode {
			i.issue("imports_shape_unqualified")
			return
		}
		for _, entry := range imports.Content {
			if entry.Kind != yaml.MappingNode || len(entry.Content) != 2 || field(entry, "path") == nil {
				i.issue("import_options_unqualified")
				continue
			}
			name := scalar(field(entry, "path"))
			location := replacements[name]
			if filepath.IsAbs(name) {
				location = name
			}
			if location == "" {
				i.issue("dependency_requires_unqualified_resolution")
				continue
			}
			real, err := workspace.CanonicalPath(location)
			if err != nil {
				i.issue("module_unavailable")
				continue
			}
			i.ModuleRoots[name] = real
			i.presence(real, name, "module-root")
			if visited[real] {
				continue
			}
			visited[real] = true
			if len(visited) > 32 {
				i.issue("module_inventory_limit")
				continue
			}
			info, err := os.Stat(real)
			if err != nil || !info.IsDir() {
				i.issue("module_unavailable")
				i.file(filepath.Join(real, "hugo.yaml"), name, "module-config", true)
				continue
			}
			var candidates []*yaml.Node
			for _, config := range configNames {
				p := filepath.Join(real, config)
				i.file(p, name, "module-config", true)
				if n := i.Documents[p]; n != nil {
					candidates = append(candidates, n)
				}
			}
			for _, f := range []string{"go.mod", "go.sum", "theme.toml"} {
				i.file(filepath.Join(real, f), name, "module-input", false)
			}
			i.dir(filepath.Join(real, "config"), name, "module-config-directory", true)
			for _, r := range i.Records {
				if r.Owner == name && r.Role == "module-config-directory" && r.Kind == "file" && r.Exists {
					i.issue("module_config_directory_unqualified")
				}
			}
			if len(candidates) > 1 {
				i.issue("module_config_discovery_ambiguous")
			}
			if len(candidates) == 0 {
				i.mountInputs(real, name, nil)
			} else {
				i.mountInputs(real, name, candidates[0])
			}
			for _, n := range candidates {
				modules(name, n)
			}
		}
	}
	for n, name := range i.ProjectConfigs {
		// Additional root configs may compose values/mounts, but dependency
		// selection must remain in the first file until separately qualified.
		if n > 0 && field(i.Documents[name], "module", "imports") != nil {
			i.issue("composed_import_selection_unqualified")
		}
		modules("project", i.Documents[name])
		i.mountInputs(c.Source, "project", i.Documents[name])
	}
	if len(i.ProjectConfigs) == 0 {
		i.mountInputs(c.Source, "project", nil)
	}
	// An external mount or local module may overlap the otherwise separate
	// workspace. Do not initialize a probe cache inside those source inputs.
	work, _ := workspace.CanonicalPath(c.WorkDir)
	managed := ""
	if len(overlays) > 0 && overlays[0] != nil {
		ref := overlays[0]
		managed, _ = workspace.CanonicalPath(filepath.Join(c.WorkDir, ref.Kind, ref.ID, "hugo.tyse.json"))
	}
	for _, r := range i.Records {
		input, _ := workspace.CanonicalPath(r.Path)
		if input == managed && r.Role == "selected" && r.Kind == "file" {
			continue
		}
		if input == "" || work == "" {
			i.issue("input_path_unavailable")
			continue
		}
		relA, _ := filepath.Rel(work, input)
		relB, _ := filepath.Rel(input, work)
		inside := func(p string) bool {
			return p == "." || (p != ".." && !strings.HasPrefix(p, ".."+string(filepath.Separator)) && !filepath.IsAbs(p))
		}
		if inside(relA) || inside(relB) {
			i.issue("workspace_overlaps_source_input")
		}
	}
	sort.Slice(i.Records, func(a, b int) bool { return i.Records[a].Path < i.Records[b].Path })
	sort.Strings(i.Issues)
	return i
}
