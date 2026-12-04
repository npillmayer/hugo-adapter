package plan

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/integration"
)

// Every physical project layout/static file is inventoried conservatively,
// including filtered-out files. We do not duplicate Hugo's glob/site matcher.
func projectFiles(source string, mounts []hugo.Object) ([]File, error) {
	files := []File{}
	for _, mount := range mounts {
		target := str(mount, "target")
		src := str(mount, "source")
		if !fs.ValidPath(target) || target == "." || strings.Contains(target, "\\") || src == "" {
			return nil, fmt.Errorf("unqualified mount path")
		}
		component := strings.Split(target, "/")[0]
		if !strings.Contains("|content|data|layouts|i18n|archetypes|assets|static|", "|"+component+"|") {
			return nil, fmt.Errorf("unqualified mount component")
		}
		if component != "layouts" && component != "static" {
			continue
		}
		if !filepath.IsAbs(src) {
			src = filepath.Join(source, src)
		}
		err := filepath.WalkDir(src, func(name string, e fs.DirEntry, err error) error {
			if os.IsNotExist(err) && name == src {
				return nil
			}
			if err != nil {
				return err
			}
			if e.Type()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlink in project mount")
			}
			if e.IsDir() {
				return nil
			}
			if !e.Type().IsRegular() {
				return fmt.Errorf("nonregular project mount input")
			}
			rel, err := filepath.Rel(src, name)
			if err != nil {
				return err
			}
			virtual := target
			if rel != "." {
				virtual = path.Join(target, filepath.ToSlash(rel))
			}
			f, err := os.Open(name)
			if err != nil {
				return err
			}
			digest, err := contract.FileHashReader(f)
			closeErr := f.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return closeErr
			}
			files = append(files, File{name, virtual, digest})
			if len(files) > 20000 {
				return fmt.Errorf("project collision inventory limit exceeded")
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].Virtual == files[j].Virtual {
			return files[i].Source < files[j].Source
		}
		return files[i].Virtual < files[j].Virtual
	})
	return files, nil
}
func routeCollision(virtual string) bool {
	return virtual == "static/_tyse" || strings.HasPrefix(virtual, "static/_tyse/") || virtual == "static/tyse" || strings.HasPrefix(virtual, "static/tyse/")
}

func routing(config hugo.Object) (string, error) {
	base := str(config, "baseurl")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || !strings.HasSuffix(u.Path, "/") || path.Clean(u.Path)+"/" != u.Path && u.Path != "/" {
		return "", fmt.Errorf("unqualified base URL")
	}
	for _, key := range []string{"relativeurls", "canonifyurls", "defaultcontentlanguageinsubdir"} {
		if string(config[key]) != "false" {
			return "", fmt.Errorf("unqualified URL policy")
		}
	}
	if !same(config["uglyurls"], json.RawMessage(`{}`)) {
		return "", fmt.Errorf("unqualified ugly URL policy")
	}
	if str(config, "defaultcontentlanguage") != "en" {
		return "", fmt.Errorf("default language must be English")
	}
	var disabled []string
	_ = json.Unmarshal(config["disablekinds"], &disabled)
	for _, kind := range disabled {
		if kind == "home" {
			return "", fmt.Errorf("home output is disabled")
		}
	}
	minify, _ := object(config["minify"])
	if string(minify["minifyoutput"]) == "true" {
		return "", fmt.Errorf("minified HTML is not qualified for member-dom-v1")
	}
	return base, nil
}
func fullMount(m integration.Mount) hugo.Object {
	return hugo.Object{"source": raw(m.Source), "target": raw(m.Target), "files": raw(nil), "disablewatch": raw(false), "sites": raw(map[string]any{"matrix": map[string]any{"languages": nil, "versions": nil, "roles": nil}, "complements": map[string]any{"languages": nil, "versions": nil, "roles": nil}})}
}
func fullFormat(f integration.Format) hugo.Object {
	return hugo.Object{"mediatype": raw(f.MediaType), "path": raw(f.Path), "basename": raw(f.BaseName), "rel": raw("alternate"), "protocol": raw(""), "isplaintext": raw(f.IsPlainText), "ishtml": raw(f.IsHTML), "nougly": raw(false), "ugly": raw(false), "notalternative": raw(f.NotAlternative), "root": raw(false), "permalinkable": raw(f.Permalinkable), "weight": raw(0)}
}

func compose(base *hugo.Snapshot, pkg *integration.Package, binding integration.Binding, req contract.Request) ([]byte, []Change, []File, AssemblyContract, error) {
	e := base.Evidence()
	config := e.Configs[req.Language]
	v, err := hugo.DecodeConfig(raw(config))
	if err != nil {
		return nil, nil, nil, AssemblyContract{}, err
	}
	baseURL, err := routing(config)
	if err != nil {
		return nil, nil, nil, AssemblyContract{}, err
	}
	params, err := object(config["params"])
	if err != nil {
		return nil, nil, nil, AssemblyContract{}, err
	}
	if _, exists := params["tyse"]; exists {
		return nil, nil, nil, AssemblyContract{}, fmt.Errorf("unowned params.tyse namespace")
	}
	for name, encoded := range v.OutputFormats {
		if strings.EqualFold(name, "tyse") || strings.EqualFold(name, "tysemanifest") {
			return nil, nil, nil, AssemblyContract{}, fmt.Errorf("unowned managed output format")
		}
		f, err := object(encoded)
		if err != nil {
			return nil, nil, nil, AssemblyContract{}, err
		}
		if target := strings.Trim(str(f, "path"), "/"); target == "_tyse" || strings.HasPrefix(target, "_tyse/") {
			return nil, nil, nil, AssemblyContract{}, fmt.Errorf("existing output format claims assembly route")
		}
	}
	for _, formats := range v.Outputs {
		for _, f := range formats {
			if strings.EqualFold(f, "tyse") || strings.EqualFold(f, "tysemanifest") {
				return nil, nil, nil, AssemblyContract{}, fmt.Errorf("unowned managed output name")
			}
		}
	}
	files, err := projectFiles(e.Context.Source, v.ProjectMounts)
	if err != nil {
		return nil, nil, nil, AssemblyContract{}, err
	}
	claims := []string{}
	for _, f := range files {
		claims = append(claims, f.Virtual)
		if routeCollision(f.Virtual) {
			return nil, nil, nil, AssemblyContract{}, fmt.Errorf("project static file claims assembly route")
		}
	}
	if err := pkg.CheckProjectClaims(claims); err != nil {
		return nil, nil, nil, AssemblyContract{}, err
	}
	for name := range binding.Files {
		if routeCollision(name) {
			return nil, nil, nil, AssemblyContract{}, fmt.Errorf("upstream file claims assembly route")
		}
		if strings.HasPrefix(name, "layouts/_partials/tyse/") || name == "layouts/home.tyse.html" || name == "layouts/home.tysemanifest.json" {
			return nil, nil, nil, AssemblyContract{}, fmt.Errorf("upstream namespace collision")
		}
	}
	for _, m := range v.ProjectMounts {
		for key := range m {
			if key != "source" && key != "target" && key != "files" && key != "disablewatch" && key != "sites" {
				return nil, nil, nil, AssemblyContract{}, fmt.Errorf("unknown effective mount option")
			}
		}
	}
	mounts := append([]hugo.Object{}, v.ProjectMounts...)
	for _, m := range pkg.AdditionalMounts(binding) {
		mounts = append(mounts, fullMount(m))
	}
	home, ok := v.Outputs["home"]
	if !ok || len(home) == 0 {
		return nil, nil, nil, AssemblyContract{}, fmt.Errorf("missing home outputs")
	}
	home = append(append([]string{}, home...), "tyse", "tysemanifest")
	d := pkg.Descriptor()
	overlay := map[string]any{"params": map[string]any{"tyse": map[string]any{"request": req}}, "outputFormats": d.Formats, "outputs": map[string]any{"home": home}, "module": map[string]any{"mounts": mounts}}
	changes := []Change{
		{"params.tyse.request", raw(nil), raw(req), "Selected proof, fully resolved", "Exact request; other parameters unchanged"},
		{"outputFormats", raw(nil), raw(d.Formats), "Dedicated assembly formats", "Known Hugo defaults; existing definitions unchanged"},
		{"outputs.home", raw(v.Outputs["home"]), raw(home), "Preserve primary output and append assembly outputs", "Exact ordered list; other kinds unchanged"},
		{"module.mounts", raw(v.ProjectMounts), raw(mounts), "Preserve complete project mounts/defaults and append package aliases", "Exact options/order; imported ownership unchanged"},
	}
	data, err := json.MarshalIndent(overlay, "", "  ")
	return append(data, '\n'), changes, files, AssemblyContract{d.Locator, baseURL, d.Validation, d.Normalization}, err
}

// compareCandidate checks exact expected values over the entire effective
// config, rather than allowing all differences under selected top-level keys.
func compareCandidate(base, candidate *hugo.Snapshot, p Plan) error {
	b, c := base.Evidence(), candidate.Evidence()
	if len(b.Configs) != 1 || len(c.Configs) != 1 {
		return fmt.Errorf("unexpected language views")
	}
	expected, err := object(raw(b.Configs[p.Request.Language]))
	if err != nil {
		return err
	}
	params, _ := object(expected["params"])
	params["tyse"] = raw(map[string]any{"request": p.Request})
	expected["params"] = raw(params)
	formats, _ := object(expected["outputformats"])
	var declared map[string]integration.Format
	if err := json.Unmarshal(p.Changes[1].After, &declared); err != nil {
		return err
	}
	for name, f := range declared {
		formats[name] = raw(fullFormat(f))
	}
	expected["outputformats"] = raw(formats)
	outputs, _ := object(expected["outputs"])
	outputs["home"] = p.Changes[2].After
	expected["outputs"] = raw(outputs)
	module, _ := object(expected["module"])
	module["mounts"] = p.Changes[3].After
	expected["module"] = raw(module)
	actual := c.Configs[p.Request.Language]
	if !same(expected, actual) {
		keys := []string{}
		for key, value := range expected {
			if !same(value, actual[key]) {
				keys = append(keys, key)
			}
		}
		for key := range actual {
			if _, ok := expected[key]; !ok {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		return fmt.Errorf("effective configuration differs at: %s", strings.Join(keys, ", "))
	}
	if !same(base.Report().Tool, candidate.Report().Tool) {
		return fmt.Errorf("executable changed during verification")
	}
	if len(b.MountGroups) != len(c.MountGroups) {
		return fmt.Errorf("module ownership changed")
	}
	for i, g := range b.MountGroups {
		want, err := object(raw(g.Raw))
		if err != nil {
			return err
		}
		if i == 0 {
			var mounts []hugo.Object
			if err := json.Unmarshal(p.Changes[3].After, &mounts); err != nil {
				return err
			}
			stream, err := hugo.ProjectMountStream(b.Context.Source, mounts, func(hugo.Object) bool { return true })
			if err != nil {
				return err
			}
			want["mounts"] = raw(stream)
		}
		if !same(want, c.MountGroups[i].Raw) {
			return fmt.Errorf("mount ownership/sequence differs for group %d", i)
		}
	}
	return nil
}
