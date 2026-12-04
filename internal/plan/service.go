package plan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/integration"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

type gathered struct {
	plan            Plan
	doc             *project.Document
	base, candidate *hugo.Snapshot
}

func openSettings(name string, env []string, create bool) (*project.Document, *workspace.Store, error) {
	doc, err := project.Load(name)
	if err != nil {
		return nil, nil, err
	}
	c, _, err := doc.InspectionContext(env)
	if err != nil {
		return nil, nil, err
	}
	var store *workspace.Store
	if create {
		store, err = workspace.Open(c.WorkDir, doc.Path())
	} else {
		store, err = workspace.OpenExisting(c.WorkDir, doc.Path())
	}
	return doc, store, err
}
func load(store *workspace.Store, id contract.PlanID) (Plan, error) {
	var p Plan
	if !planID.MatchString(string(id)) {
		return p, fmt.Errorf("invalid plan ID")
	}
	files, err := store.Read(resultRef(id))
	field := "plan.json"
	if os.IsNotExist(err) {
		files, err = store.Read(blockedRef(id))
	}
	if os.IsNotExist(err) {
		files, err = store.Read(candidateRef(id))
		field = "draft.json"
	}
	if err != nil {
		return p, err
	}
	decoder := json.NewDecoder(bytes.NewReader(files[field]))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&p); err != nil {
		return p, err
	}
	if p.SchemaVersion != 1 || p.ID != id || (p.State != Verified && p.State != Blocked && p.State != Stale && p.State != Draft) {
		return p, workspace.ErrCorrupt
	}
	computed, err := identity(p)
	if err != nil || computed != id || p.Candidate != candidateRef(id) || p.Overlay != overlayPath(p.Basis.Context.WorkDir, p.Candidate) || len(p.Changes) != 4 {
		return p, workspace.ErrCorrupt
	}
	if err := p.Request.Validate(); err != nil {
		return p, workspace.ErrCorrupt
	}
	if p.State == Verified && (p.CandidateInspection == "" || len(p.Checks) != 6) {
		return p, workspace.ErrCorrupt
	}
	staged, err := store.Read(p.Candidate)
	if err != nil {
		return p, err
	}
	if contract.FileHash(staged[overlayName]) != p.Basis.OverlayDigest {
		return p, workspace.ErrCorrupt
	}
	if !same(p.Launch, launch(p)) {
		return p, workspace.ErrCorrupt
	}
	return p, nil
}
func active(store *workspace.Store) (*Plan, Precondition, error) {
	ref, rev, err := store.Reference(ActiveReference)
	pre := Precondition{ref, rev}
	if err != nil || rev == "" {
		return nil, pre, err
	}
	if ref.Artifact.Kind != "plans" {
		return nil, pre, workspace.ErrCorrupt
	}
	p, err := load(store, contract.PlanID(ref.Artifact.ID))
	if err != nil {
		return nil, pre, err
	}
	if p.State != Verified {
		return nil, pre, workspace.ErrCorrupt
	}
	return &p, pre, nil
}
func overlayPath(work string, ref workspace.ArtifactRef) string {
	return filepath.Join(work, ref.Kind, ref.ID, overlayName)
}
func canonical(name string) string {
	s, err := workspace.CanonicalPath(name)
	if err != nil {
		return ""
	}
	return s
}
func baseDocument(doc *project.Document, previous *Plan) (*project.Document, error) {
	s := doc.Settings()
	source := s.Hugo.Source
	if !filepath.IsAbs(source) {
		source = filepath.Join(filepath.Dir(doc.Path()), source)
	}
	work := s.WorkDir
	if !filepath.IsAbs(work) {
		work = filepath.Join(filepath.Dir(doc.Path()), work)
	}
	managed := canonical(filepath.Join(work, "plans"))
	inputs := []string{}
	for _, name := range s.Hugo.ConfigFiles {
		p := name
		if !filepath.IsAbs(p) {
			p = filepath.Join(source, p)
		}
		p = canonical(p)
		if previous != nil && p == canonical(previous.Overlay) {
			continue
		}
		if p == managed || strings.HasPrefix(p, managed+string(filepath.Separator)) {
			return nil, fmt.Errorf("unrecognized managed config input")
		}
		inputs = append(inputs, name)
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("explicit base config files are required")
	}
	s.Hugo.ConfigFiles = inputs
	return project.New(doc.Path(), s)
}

func (s Service) gather(ctx context.Context, doc *project.Document, previous *Plan, env []string, o hugo.Options) (g *gathered, err error) {
	g = &gathered{plan: Plan{SchemaVersion: 1, State: Draft, Pending: []string{"Page existence, eligibility and canonical assembly membership", "Actual template lookup and rendered artifact/resource validation", "Typesetter page template, fonts, pagination and PDF"}}}
	p := &g.plan
	if o.SourceOnly || o.ManagedOverlay != nil {
		return g, diagnose(p, Blocked, "base_context_required", "Planning requires effective inspection of an unaugmented base.")
	}
	g.doc, err = baseDocument(doc, previous)
	if err != nil {
		return g, diagnose(p, Blocked, "base_ownership", err.Error())
	}
	resolved, err := g.doc.Resolve(env)
	if err != nil {
		return g, diagnose(p, Blocked, "invalid_desired_state", "An active valid proof is required.")
	}
	if o.Language == "" {
		o.Language = resolved.Request.Language
	}
	if o.Language != resolved.Request.Language {
		return g, diagnose(p, Blocked, "language_mismatch", "Inspection language must match the selected proof.")
	}
	o.SemanticFlags = append([]string{}, o.SemanticFlags...)
	g.base, err = s.Inspector.Inspect(ctx, g.doc, env, o)
	if err != nil || !g.base.Report().Coverage.CanPlanOverlay {
		return g, diagnose(p, Blocked, "base_not_plannable", "Base inspection lacks the required effective configuration/provenance; inspect the site diagnostics.")
	}
	br := g.base.Report()
	o = g.base.Evidence().Options
	pkg, err := integration.Load(resolved.Context.IntegrationDir)
	if resolved.Context.IntegrationDir == "" || err != nil {
		return g, diagnose(p, Blocked, "package_unavailable", "The configured integration package is missing or fails its inventory/compatibility checks.")
	}
	if len(br.View.Modules) != 2 {
		return g, diagnose(p, Blocked, "module_context_unqualified", "Planning currently requires one resolved OINK module and the project.")
	}
	m := br.View.Modules[1]
	binding, err := pkg.BindUpstream(m.Directory, strings.TrimPrefix(br.Tool.Version, "hugo v"), m.DeclaredPath, m.DeclaredVersion)
	if err != nil {
		return g, diagnose(p, Blocked, "upstream_unqualified", "The resolved OINK source fails package compatibility checks.")
	}
	request, err := resolved.Request.WithRevision(struct {
		Desired contract.ConfigRevision
		Package contract.FileRevision
		Options hugo.Options
	}{resolved.Request.ConfigRevision, pkg.Digest(), o})
	if err != nil {
		return g, err
	}
	p.Request = request
	data, changes, files, assembly, err := compose(g.base, pkg, binding, request)
	if err != nil {
		return g, diagnose(p, Blocked, "composition_conflict", err.Error())
	}
	p.Basis = Basis{doc.Path(), resolved.Request.ConfigRevision, br.ID, resolved.Context, o, br.Tool, pkg.Root(), pkg.Digest(), binding, files, contract.FileHash(data)}
	p.Changes = changes
	p.Assembly = assembly
	return g, nil
}

func overlayBytes(p Plan) []byte {
	value := map[string]any{"params": map[string]any{"tyse": map[string]any{"request": p.Request}}, "outputFormats": p.Changes[1].After, "outputs": map[string]any{"home": p.Changes[2].After}, "module": map[string]any{"mounts": p.Changes[3].After}}
	b, _ := json.MarshalIndent(value, "", "  ")
	return append(b, '\n')
}
func launch(p Plan) Launch {
	c := p.Basis.Context
	o := p.Basis.Options
	files := append(append([]string{}, c.ConfigFiles...), p.Overlay)
	args := []string{"--source", c.Source, "--config", strings.Join(files, ","), "--configDir", c.ConfigDir, "--environment", c.Environment, "--cacheDir", filepath.Join(c.WorkDir, "cache", "hugo")}
	if o.Clock != "" {
		args = append(args, "--clock", o.Clock)
	}
	if o.BaseURL != "" {
		args = append(args, "--baseURL", o.BaseURL)
	}
	return Launch{p.Basis.Tool.Path, c.Source, args, c.EnvironmentID, "fresh-owned-generation:append --destination <generation>/hugo"}
}

func (s Service) verify(ctx context.Context, g *gathered, env []string) error {
	o := g.plan.Basis.Options
	o.ManagedOverlay = &g.plan.Candidate
	c, err := s.Inspector.Inspect(ctx, g.doc, env, o)
	g.candidate = c
	if err != nil || !c.Report().Coverage.CanPlanOverlay {
		return diagnose(&g.plan, Blocked, "candidate_not_plannable", "Candidate probes failed or reported unsupported configuration/mount coverage.")
	}
	if err := compareCandidate(g.base, c, g.plan); err != nil {
		return diagnose(&g.plan, Blocked, "candidate_mismatch", err.Error())
	}
	g.plan.CandidateInspection = c.Report().ID
	g.plan.Checks = []string{"exact-request", "exact-managed-formats", "preserved-outputs", "preserved-project-and-imported-mounts", "unchanged-other-effective-settings", "bound-package-and-collision-inventory"}
	g.plan.State = Verified
	return nil
}

// checkFresh is called at the commit boundary under workspace + settings locks.
// The supplied snapshots were produced in this operation; old reports are never
// promoted back into live snapshots just by deserializing stored JSON.
func checkFresh(g *gathered, docPath string, env []string, previous *Plan, store *workspace.Store) error {
	p := g.plan
	doc, err := project.Load(docPath)
	if err != nil {
		return ErrStale
	}
	doc, err = baseDocument(doc, previous)
	if err != nil {
		return ErrStale
	}
	resolved, err := doc.Resolve(env)
	if err != nil || resolved.Request.ConfigRevision != p.Basis.Desired || !same(resolved.Context, p.Basis.Context) {
		return ErrStale
	}
	fresh, err := g.base.CheckFreshness(doc, env, p.Basis.Options)
	if err != nil || !fresh.Unchanged {
		return ErrStale
	}
	if g.candidate != nil {
		o := p.Basis.Options
		o.ManagedOverlay = &p.Candidate
		fresh, err = g.candidate.CheckFreshness(doc, env, o)
		if err != nil || !fresh.Unchanged {
			return ErrStale
		}
	}
	pkg, err := integration.Load(p.Basis.PackagePath)
	if err != nil || pkg.Digest() != p.Basis.PackageDigest {
		return ErrStale
	}
	u := p.Basis.Upstream
	binding, err := pkg.BindUpstream(u.Directory, strings.TrimPrefix(p.Basis.Tool.Version, "hugo v"), u.Owner, u.DeclaredVersion)
	if err != nil || !same(binding, u) {
		return ErrStale
	}
	v, err := hugo.DecodeConfig(raw(g.base.Evidence().Configs[p.Request.Language]))
	if err != nil {
		return ErrStale
	}
	files, err := projectFiles(p.Basis.Context.Source, v.ProjectMounts)
	if err != nil || !same(files, p.Basis.ProjectFiles) {
		return ErrStale
	}
	staged, err := store.Read(p.Candidate)
	if err != nil || contract.FileHash(staged[overlayName]) != p.Basis.OverlayDigest {
		return ErrStale
	}
	return nil
}

func evidence(g *gathered) []byte {
	v := map[string]any{}
	if g.base != nil {
		v["base_report"] = g.base.Report()
		v["base_private"] = g.base.Evidence()
	}
	if g.candidate != nil {
		v["candidate_report"] = g.candidate.Report()
		v["candidate_private"] = g.candidate.Evidence()
	}
	return raw(v)
}

// Create inspects the base and stages/verifies a candidate. It never applies
// it. Settings must already be saved; Apply reloads them independently.
func (s Service) Create(ctx context.Context, settingsFile string, env []string, o hugo.Options) (*Plan, error) {
	doc, store, err := openSettings(settingsFile, env, true)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	previous, parent, err := active(store)
	if err != nil {
		return nil, err
	}
	g, err := s.gather(ctx, doc, previous, env, o)
	if err != nil {
		if ctx.Err() != nil {
			return &g.plan, ctx.Err()
		}
		return &g.plan, err
	}
	p := &g.plan
	p.Parent = parent
	// An already applied equivalent plan keeps its original parent precondition
	// and ID. Adding its known overlay to configFiles never makes it a new base.
	if previous != nil && same(previous.Basis, p.Basis) {
		p.Parent = previous.Parent
	}
	p.ID, err = identity(*p)
	if err != nil {
		return p, err
	}
	p.Candidate = candidateRef(p.ID)
	p.Overlay = overlayPath(p.Basis.Context.WorkDir, p.Candidate)
	p.Launch = launch(*p)
	data := overlayBytes(*p)
	if contract.FileHash(data) != p.Basis.OverlayDigest {
		return p, fmt.Errorf("internal overlay serialization mismatch")
	}
	if err := store.Put(p.Candidate, map[string][]byte{overlayName: data, "draft.json": raw(*p)}); err != nil {
		return p, err
	}
	existing, readErr := load(store, p.ID)
	if readErr != nil && !os.IsNotExist(readErr) {
		return p, readErr
	}
	if err := s.verify(ctx, g, env); err != nil {
		if ctx.Err() != nil {
			return p, ctx.Err()
		}
		if readErr == nil && existing.State == Verified {
			return p, diagnose(p, Stale, "verification_changed", "Previously verified candidate no longer matches its bound inputs.")
		}
		// Keep the first blocked observation separately. A transient probe
		// failure must not permanently occupy the immutable verified record.
		if _, readErr := store.Read(blockedRef(p.ID)); os.IsNotExist(readErr) {
			if writeErr := store.Put(blockedRef(p.ID), map[string][]byte{"plan.json": raw(*p), "private-inspections.json": evidence(g)}); writeErr != nil {
				return p, writeErr
			}
		} else if readErr != nil {
			return p, readErr
		}
		return p, err
	}
	err = store.WithLock(func(tx *workspace.Transaction) error {
		return workspace.WithFileLock(doc.Path(), func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			_, current, err := active(store)
			if err != nil {
				return err
			}
			if !same(current, parent) {
				return ErrStale
			}
			if err := checkFresh(g, doc.Path(), env, previous, store); err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if readErr == nil && existing.State == Verified {
				if existing.CandidateInspection != p.CandidateInspection {
					return ErrStale
				}
				*p = existing
				return nil
			}
			return tx.Put(resultRef(p.ID), map[string][]byte{"plan.json": raw(*p), "private-inspections.json": evidence(g)})
		})
	})
	if staleError(err) {
		diagnose(p, Stale, "commit_precondition_changed", "Inputs or active-plan state changed before verification could be retained.")
	}
	return p, err
}

// Read returns retained review data and application state, without claiming
// cached verification is fresh. Private probe/config evidence is not exported.
func (s Service) Read(settingsFile string, env []string, id contract.PlanID) (Review, error) {
	_, store, err := openSettings(settingsFile, env, false)
	if err != nil {
		return Review{}, err
	}
	defer store.Close()
	p, err := load(store, id)
	if err != nil {
		if p.ID == id {
			p.State = Stale
			ref, _, _ := store.Reference(ActiveReference)
			return Review{p, ref.Artifact == resultRef(id), "stale"}, fmt.Errorf("%w: %v", ErrStale, err)
		}
		return Review{}, err
	}
	ref, _, err := store.Reference(ActiveReference)
	return Review{p, ref.Artifact == resultRef(id), "not-checked"}, err
}

// Apply consumes an explicit retained verified ID. All checks precede the
// atomic reference rename; a failure leaves the prior active reference intact.
func (s Service) Apply(ctx context.Context, settingsFile string, env []string, id contract.PlanID) (Review, error) {
	doc, store, err := openSettings(settingsFile, env, false)
	if err != nil {
		return Review{}, err
	}
	defer store.Close()
	p, err := load(store, id)
	if err != nil {
		if p.ID == id {
			p.State = Stale
			ref, _, _ := store.Reference(ActiveReference)
			return Review{p, ref.Artifact == resultRef(id), "stale"}, fmt.Errorf("%w: %v", ErrStale, err)
		}
		return Review{}, err
	}
	result := Review{Plan: p, Freshness: "not-checked"}
	if p.State != Verified {
		return result, ErrBlocked
	}
	err = store.WithLock(func(tx *workspace.Transaction) error {
		return workspace.WithFileLock(doc.Path(), func() error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			current, parent, err := active(store)
			if err != nil {
				return err
			}
			result.Applied = current != nil && current.ID == id
			if !result.Applied && !same(parent, p.Parent) {
				return ErrStale
			}
			live, err := project.Load(doc.Path())
			if err != nil {
				return ErrStale
			}
			g, err := s.gather(ctx, live, current, env, p.Basis.Options)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return ErrStale
			}
			if !same(g.plan.Basis, p.Basis) || !same(g.plan.Request, p.Request) || !same(g.plan.Changes, p.Changes) || !same(g.plan.Assembly, p.Assembly) {
				return ErrStale
			}
			g.plan = p
			if err := s.verify(ctx, g, env); err != nil || g.plan.CandidateInspection != p.CandidateInspection {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return ErrStale
			}
			if err := checkFresh(g, doc.Path(), env, current, store); err != nil {
				return err
			}
			if _, err := load(store, id); err != nil {
				return ErrStale
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if !result.Applied {
				if err := tx.UpdateReference(ActiveReference, parent.Revision, resultRef(id)); err != nil {
					return err
				}
			}
			result.Applied = true
			result.Freshness = "observed-current"
			return nil
		})
	})
	if staleError(err) {
		result.Plan.State = Stale
		result.Freshness = "stale"
	}
	return result, err
}

func staleError(err error) bool {
	return errors.Is(err, ErrStale) || errors.Is(err, workspace.ErrCorrupt) || errors.Is(err, workspace.ErrConflict) || errors.Is(err, workspace.ErrUnowned)
}
