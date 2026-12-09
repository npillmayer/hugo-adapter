package plan

import (
	"context"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Current carries live observations from WithCurrent. Reuse after its callback
// requires CheckFresh under workspace/settings locks before positive selection.
// Config and Environment are private execution data, not public result fields.
type Current struct {
	Plan        Plan
	Environment project.Environment
	Config      hugo.Object
	Mounts      []hugo.MountView
	Active      Precondition
	// CheckFresh rechecks this live observation without launching Hugo. Call only
	// while holding the workspace and settings locks, including after the callback.
	CheckFresh func(*workspace.Store) error
}

// WithCurrent checks a verified plan without applying it, holding the workspace
// and settings locks through the callback. An empty ID selects the active plan.
// The callback must use tx for writes and must not acquire either lock again.
// Assembly launch/promotion use this boundary; cached plan JSON is insufficient.
func (s Service) WithCurrent(ctx context.Context, settings string, env []string, id contract.PlanID, fn func(*workspace.Store, *workspace.Transaction, Current) error) error {
	doc, store, err := openSettings(settings, env, false)
	if err != nil {
		return err
	}
	defer store.Close()
	return store.WithLock(func(tx *workspace.Transaction) error {
		return workspace.WithFileLock(doc.Path(), func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			previous, parent, err := active(store)
			if err != nil {
				return err
			}
			if id == "" {
				if previous == nil {
					return ErrBlocked
				}
				id = previous.ID
			}
			p, err := load(store, id)
			if err != nil {
				return err
			}
			if p.State != Verified {
				return ErrBlocked
			}
			if (previous == nil || previous.ID != id) && !same(parent, p.Parent) {
				return ErrStale
			}
			live, err := project.Load(doc.Path())
			if err != nil {
				return err
			}
			if !matchesDesired(live, previous, env, p) {
				return ErrStale
			}
			g, err := s.gather(ctx, live, previous, env, p.Basis.Options)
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
			if err := checkFresh(g, doc.Path(), env, previous, store); err != nil {
				return err
			}
			resolved, err := g.doc.Resolve(env)
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			recheck := func(s *workspace.Store) error {
				_, active, err := s.Reference(ActiveReference)
				if err != nil {
					return err
				}
				if active != parent.Revision {
					return ErrStale
				}
				return checkFresh(g, doc.Path(), env, previous, s)
			}
			return fn(store, tx, Current{Plan: p, Environment: resolved.ExecutionEnvironment, Config: g.candidate.Evidence().Configs[p.Request.Language], Mounts: g.base.Report().View.Mounts, Active: parent, CheckFresh: recheck})
		})
	})
}
