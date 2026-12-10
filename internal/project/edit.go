package project

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"gopkg.in/yaml.v3"
)

// RootContent is an edit instruction for inclusion of a publication root body.
type RootContent string

const (
	// IncludeRoot explicitly includes the root body.
	IncludeRoot RootContent = "include"
	// OmitRoot explicitly excludes the root body.
	OmitRoot RootContent = "omit"
	// InheritRoot removes a proof override; publications cannot inherit this setting.
	InheritRoot RootContent = "inherit"
)

// PublicationEdit changes only non-nil fields of a named publication.
type PublicationEdit struct {
	PrintDesign                                         *string
	Root, Language, Order, PageTemplate, ChapterNumbers *string
	RootContent                                         *RootContent
}

// ProofEdit changes supplied proof fields. Include replaces the complete subset;
// All clears Include. Neither operation changes the active proof.
type ProofEdit struct {
	Publication       *string
	Include           *[]string
	All               bool
	RootContent       *RootContent
	TOC               *bool
	OmittedReferences *string
}

// SiteEdit changes supplied Hugo/storage fields. AutoConfig removes explicit
// ConfigFiles and is mutually exclusive with supplying them.
type SiteEdit struct {
	Clock, BaseURL                                                      *string
	Source, Executable, ConfigDir, Environment, WorkDir, IntegrationDir *string
	ConfigFiles                                                         *[]string
	AutoConfig                                                          bool
	ProcessEnvironment                                                  []EnvironmentChange
}

func rootEdit(n *yaml.Node, p *RootContent, inherit bool) error {
	if p == nil {
		return nil
	}
	switch *p {
	case IncludeRoot:
		put(n, "includeRootContent", true)
	case OmitRoot:
		put(n, "includeRootContent", false)
	case InheritRoot:
		if !inherit {
			return fmt.Errorf("publication root content cannot inherit")
		}
		remove(n, "includeRootContent")
	default:
		return fmt.Errorf("unsupported root-content instruction")
	}
	return nil
}
func stringEdit(n *yaml.Node, key string, value *string) {
	if value != nil {
		put(n, key, *value)
	}
}

// EditPublication returns a validated copy with the named publication fields changed; it does not save.
func (d *Document) EditPublication(name string, p PublicationEdit) (*Document, error) {
	if !contract.Name(name) {
		return nil, fmt.Errorf("invalid publication name")
	}
	return d.edited(func(root *yaml.Node) error {
		n := mapping(mapping(root, "publications"), name)
		stringEdit(n, "root", p.Root)
		stringEdit(n, "language", p.Language)
		stringEdit(n, "order", p.Order)
		stringEdit(n, "pageTemplate", p.PageTemplate)
		stringEdit(n, "printDesign", p.PrintDesign)
		stringEdit(n, "chapterNumbers", p.ChapterNumbers)
		return rootEdit(n, p.RootContent, false)
	})
}

// EditProof returns a validated copy with the named proof changed; it neither saves nor activates it.
func (d *Document) EditProof(name string, p ProofEdit) (*Document, error) {
	if !contract.Name(name) {
		return nil, fmt.Errorf("invalid proof name")
	}
	if p.All && p.Include != nil {
		return nil, fmt.Errorf("all and include are mutually exclusive")
	}
	return d.edited(func(root *yaml.Node) error {
		n := mapping(mapping(root, "proofs"), name)
		stringEdit(n, "publication", p.Publication)
		stringEdit(n, "omittedReferences", p.OmittedReferences)
		if p.Include != nil {
			put(n, "include", *p.Include)
			remove(n, "all")
		}
		if p.All {
			put(n, "all", true)
			remove(n, "include")
		}
		if p.TOC != nil {
			put(n, "toc", *p.TOC)
		}
		return rootEdit(n, p.RootContent, true)
	})
}

// Use returns a copy selecting an existing proof. Call Save to persist the selection.
func (d *Document) Use(name string) (*Document, error) {
	if _, ok := d.Settings().Proofs[name]; !ok {
		return nil, fmt.Errorf("unknown proof")
	}
	return d.edited(func(root *yaml.Node) error { put(mapping(root, "active"), "proof", name); return nil })
}

// EditSite returns a validated copy using cwd as the base for path arguments.
// It does not save. Hugo config file and
// config-directory spellings remain source-relative; executable names without
// a slash are left for PATH resolution during inspection.
func (d *Document) EditSite(p SiteEdit, cwd string) (*Document, error) {
	if p.AutoConfig && p.ConfigFiles != nil {
		return nil, fmt.Errorf("automatic and explicit config selection conflict")
	}
	if !filepath.IsAbs(cwd) {
		return nil, fmt.Errorf("absolute command working directory is required")
	}
	return d.edited(func(root *yaml.Node) error {
		h := mapping(root, "hugo")
		stringEdit(h, "clock", p.Clock)
		stringEdit(h, "baseURL", p.BaseURL)
		if p.Source != nil {
			if *p.Source == "" {
				return fmt.Errorf("source must not be empty")
			}
			put(h, "source", resolvePath(cwd, *p.Source))
		}
		if p.WorkDir != nil {
			if *p.WorkDir == "" {
				return fmt.Errorf("workDir must not be empty")
			}
			put(root, "workDir", resolvePath(cwd, *p.WorkDir))
		}
		if p.IntegrationDir != nil {
			if *p.IntegrationDir == "" {
				remove(root, "integrationDir")
			} else {
				put(root, "integrationDir", resolvePath(cwd, *p.IntegrationDir))
			}
		}
		if p.Executable != nil {
			v := *p.Executable
			if strings.ContainsAny(v, `/\`) {
				v = resolvePath(cwd, v)
			}
			put(h, "executable", v)
		}
		stringEdit(h, "configDir", p.ConfigDir)
		stringEdit(h, "environment", p.Environment)
		if p.ConfigFiles != nil {
			put(h, "configFiles", *p.ConfigFiles)
		}
		if p.AutoConfig {
			remove(h, "configFiles")
		}
		if len(p.ProcessEnvironment) > 0 {
			next, err := editEnvironment(d.Settings().Hugo.ProcessEnvironment, p.ProcessEnvironment)
			if err != nil {
				return err
			}
			e := mapping(h, "processEnvironment")
			// Update individual set keys so unrelated comments survive.
			if len(next.Set) == 0 {
				remove(e, "set")
			} else {
				set := mapping(e, "set")
				for k := range d.Settings().Hugo.ProcessEnvironment.Set {
					if _, ok := next.Set[k]; !ok {
						remove(set, k)
					}
				}
				for _, k := range sortedKeys(next.Set) {
					put(set, k, next.Set[k])
				}
			}
			if len(next.Unset) == 0 {
				remove(e, "unset")
			} else {
				put(e, "unset", next.Unset)
			}
			if len(e.Content) == 0 {
				remove(h, "processEnvironment")
			}
		}
		return nil
	})
}
