package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/project"
	u "github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"
)

func strptr(c *u.Command, name string) *string {
	if !c.IsSet(name) {
		return nil
	}
	v := c.String(name)
	return &v
}
func rootptr(c *u.Command) *project.RootContent {
	if !c.IsSet("root-content") {
		return nil
	}
	v := project.RootContent(c.String("root-content"))
	return &v
}
func (i *invocation) document() (*project.Document, error) {
	d, err := project.Load(i.result.AdapterConfig)
	if os.IsNotExist(err) {
		return nil, failure{3, "Adapter settings not found. Run configure site with --source, --environment and --work-dir."}
	}
	if err != nil {
		return nil, invalid("Invalid or unreadable adapter settings; check the selected settings file.")
	}
	return d, nil
}
func (i *invocation) save(d *project.Document, err error) error {
	if err != nil {
		return invalid("Invalid settings edit: " + err.Error())
	}
	d, err = d.Save()
	if err != nil {
		return err
	}
	return i.settings(d)
}
func (i *invocation) settings(d *project.Document) error {
	var values map[string]any
	if err := yaml.Unmarshal(d.Bytes(), &values); err != nil {
		return err
	}
	// Includes optional pipeline tool environments as well as Hugo. Never expose
	// newly supported settings through the pre-existing configure/show output.
	var redact func(map[string]any)
	redact = func(h map[string]any) {
		if overrides, ok := h["processEnvironment"].(map[string]any); ok {
			if set, ok := overrides["set"].(map[string]any); ok {
				for k := range set {
					set[k] = "<redacted>"
				}
			}
		}
		for _, v := range h {
			if child, ok := v.(map[string]any); ok {
				redact(child)
			}
		}
	}
	redact(values)
	i.result.Data = map[string]any{"settings": values, "file_revision": d.Revision()}
	i.result.Status = "saved"
	i.result.Next = "configure use NAME selects a proof; inspect checks the site; hugo plan reviews an overlay."
	return nil
}
func (i *invocation) site(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "configure site", 0); err != nil {
		return err
	}
	d, err := project.Load(i.result.AdapterConfig)
	if os.IsNotExist(err) {
		for _, name := range []string{"source", "environment", "work-dir"} {
			if !c.IsSet(name) || c.String(name) == "" {
				return invalid("First configure site requires --source, --environment and --work-dir.")
			}
		}
		absolute := func(p string) string {
			if filepath.IsAbs(p) {
				return p
			}
			return filepath.Join(i.cwd, p)
		}
		d, err = project.New(i.result.AdapterConfig, project.Settings{Hugo: project.Hugo{Source: absolute(c.String("source")), Environment: c.String("environment")}, WorkDir: absolute(c.String("work-dir"))})
	}
	if err != nil {
		return invalid("Invalid or unreadable adapter settings/site paths.")
	}
	if c.IsSet("git-info") && !c.Bool("prepare-assembly") {
		return invalid("--git-info requires --prepare-assembly")
	}
	edit := project.SiteEdit{Source: strptr(c, "source"), Environment: strptr(c, "environment"), WorkDir: strptr(c, "work-dir"), IntegrationDir: strptr(c, "integration-dir"), Executable: strptr(c, "hugo-executable"), ConfigDir: strptr(c, "hugo-config-dir"), Clock: strptr(c, "clock"), BaseURL: strptr(c, "base-url"), AutoConfig: c.Bool("hugo-config-auto")}
	if c.IsSet("hugo-config") {
		v := c.StringSlice("hugo-config")
		edit.ConfigFiles = &v
	}
	for _, arg := range c.StringSlice("set-env") {
		name, value, ok := strings.Cut(arg, "=")
		if !ok {
			return invalid("--set-env requires NAME=VALUE")
		}
		edit.ProcessEnvironment = append(edit.ProcessEnvironment, project.EnvironmentChange{Name: name, Action: "set", Value: value})
	}
	for _, action := range []string{"unset", "inherit"} {
		for _, name := range c.StringSlice(action + "-env") {
			edit.ProcessEnvironment = append(edit.ProcessEnvironment, project.EnvironmentChange{Name: name, Action: action})
		}
	}
	d, err = d.EditSite(edit, i.cwd)
	if err != nil {
		return invalid("Invalid site edit: " + err.Error())
	}
	if c.Bool("prepare-assembly") {
		var git *bool
		if c.IsSet("git-info") {
			v := c.Bool("git-info")
			git = &v
		}
		d, err = d.PrepareAssembly(git)
		if err != nil {
			return failure{3, "Assembly preparation failed: " + err.Error()}
		}
	}
	return i.save(d, nil)
}
func (i *invocation) publication(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "configure publication", 1); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	return i.save(d.EditPublication(c.Args().First(), project.PublicationEdit{Root: strptr(c, "root"), Language: strptr(c, "language"), Order: strptr(c, "order"), PageTemplate: strptr(c, "page-template"), PrintDesign: strptr(c, "print-design"), ChapterNumbers: strptr(c, "chapter-numbers"), RootContent: rootptr(c)}))
}
func (i *invocation) proof(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "configure proof", 1); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	e := project.ProofEdit{Publication: strptr(c, "publication"), RootContent: rootptr(c), OmittedReferences: strptr(c, "omitted-references"), All: c.Bool("all")}
	if c.IsSet("all") && !e.All {
		return invalid("--all must be true; use --include to select members")
	}
	if c.IsSet("include") {
		v := c.StringSlice("include")
		e.Include = &v
	}
	if c.IsSet("toc") {
		v := c.Bool("toc")
		e.TOC = &v
	}
	return i.save(d.EditProof(c.Args().First(), e))
}
func (i *invocation) use(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "configure use", 1); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	return i.save(d.Use(c.Args().First()))
}
func (i *invocation) show(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "configure show", 0); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	err = i.settings(d)
	i.result.Status = "observed"
	return err
}
