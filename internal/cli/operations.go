package cli

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/app"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	u "github.com/urfave/cli/v3"
)

var planArgument = regexp.MustCompile(`^plan-[0-9a-f]{64}$`)

func (i *invocation) store(create bool) (*workspace.Store, error) {
	d, err := i.document()
	if err != nil {
		return nil, err
	}
	c, _, err := d.InspectionContext(i.env)
	if err != nil {
		return nil, err
	}
	if create {
		return workspace.Open(c.WorkDir, d.Path())
	}
	return workspace.OpenExisting(c.WorkDir, d.Path())
}

// Latest observations are advisory state, protected by workspace CAS. Verified
// plan and assembly records remain authoritative even if this receipt fails.
func (i *invocation) remember(name string, ref workspace.ArtifactRef) error {
	s, err := i.store(false)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.WithLock(func(tx *workspace.Transaction) error {
		_, rev, err := s.Reference(name)
		if err != nil {
			return err
		}
		return tx.UpdateReference(name, rev, ref)
	})
}
func (i *invocation) inspect(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "inspect", 0); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	ctx, cancel, runner, err := i.process(ctx, c)
	if err != nil {
		return err
	}
	defer cancel()
	snap, inspectErr := (hugo.Inspector{Runner: runner}).Inspect(ctx, d, i.env, hugo.Options{SourceOnly: c.Bool("source-only")})
	if snap != nil {
		report := snap.Report()
		i.result.Data = map[string]any{"inspection": report}
		i.result.Diagnostics = append(i.result.Diagnostics, report.Diagnostics...)
		if !c.Bool("source-only") {
			store, err := i.store(true)
			if err != nil {
				return err
			}
			ref, err := snap.Retain(store)
			store.Close()
			if err != nil {
				return err
			}
			if err = i.remember("last-inspection", ref); err != nil {
				return err
			}
		}
		i.result.Status = report.Mode
	}
	i.result.Next = "hugo plan constructs and verifies an overlay for the selected proof."
	return inspectErr
}

// PlanView presents retained plan/application state while keeping desired-state matching separate from external freshness.
type PlanView struct {
	Plan           plan.Plan `json:"plan"`
	Applied        bool      `json:"applied"`
	MatchesDesired bool      `json:"matches_desired"`
	Freshness      string    `json:"external_freshness"`
	Overlay        string    `json:"overlay,omitempty"`
	ObservedAt     time.Time `json:"observed_at,omitzero"`
}

func (i *invocation) planView(p plan.Plan, applied, details bool) (PlanView, error) {
	v := PlanView{Plan: p, Applied: applied, Freshness: "not-rechecked"}
	if p.State == plan.Verified {
		matches, err := (plan.Service{}).MatchesDesired(i.result.AdapterConfig, i.env, p.ID)
		if err != nil {
			return v, err
		}
		v.MatchesDesired = matches
	}
	if details && p.Candidate.ID != "" {
		store, err := i.store(false)
		if err != nil {
			return v, err
		}
		defer store.Close()
		files, err := store.Read(p.Candidate)
		if err != nil {
			return v, err
		}
		v.Overlay = string(files["hugo.tyse.json"])
	}
	return v, nil
}
func (i *invocation) createPlan(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "hugo plan", 0); err != nil {
		return err
	}
	if _, err := i.document(); err != nil {
		return err
	}
	ctx, cancel, runner, err := i.process(ctx, c)
	if err != nil {
		return err
	}
	defer cancel()
	p, planErr := (plan.Service{Inspector: hugo.Inspector{Runner: runner}}).Create(ctx, i.result.AdapterConfig, i.env, hugo.Options{})
	if p != nil {
		i.result.Diagnostics = append(i.result.Diagnostics, p.Diagnostics...)
		i.result.Status = string(p.State)
		v, err := i.planView(*p, false, c.Bool("details"))
		v.ObservedAt = time.Now().UTC()
		i.result.Data = v
		if err != nil && planErr == nil {
			return err
		}
		if planErr == nil {
			s, err := i.store(false)
			if err != nil {
				return err
			}
			b, err := json.Marshal(v)
			if err != nil {
				s.Close()
				return err
			}
			generation, err := contract.NewGenerationID()
			if err != nil {
				s.Close()
				return err
			}
			ref := workspace.ArtifactRef{Kind: "plans", ID: string(generation) + "-observation"}
			err = s.Put(ref, map[string][]byte{"observation.json": b})
			s.Close()
			if err != nil {
				return err
			}
			if err = i.remember("last-plan", ref); err != nil {
				return err
			}
			i.result.Next = "hugo apply " + string(p.ID)
		}
	}
	return planErr
}
func (i *invocation) showPlan(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "hugo plan show", 1); err != nil {
		return err
	}
	if !planArgument.MatchString(c.Args().First()) {
		return invalid("Expected a complete plan ID returned by hugo plan.")
	}
	if _, err := i.document(); err != nil {
		return err
	}
	review, err := (plan.Service{}).Read(i.result.AdapterConfig, i.env, contract.PlanID(c.Args().First()))
	if err != nil {
		return err
	}
	v, err := i.planView(review.Plan, review.Applied, c.Bool("details"))
	i.result.Data = v
	i.result.Status = string(review.Plan.State)
	i.result.Next = "hugo apply " + string(review.Plan.ID)
	return err
}
func (i *invocation) applyPlan(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "hugo apply", 1); err != nil {
		return err
	}
	if !planArgument.MatchString(c.Args().First()) {
		return invalid("Expected a complete plan ID returned by hugo plan.")
	}
	if _, err := i.document(); err != nil {
		return err
	}
	ctx, cancel, runner, err := i.process(ctx, c)
	if err != nil {
		return err
	}
	defer cancel()
	review, err := (plan.Service{Inspector: hugo.Inspector{Runner: runner}}).Apply(ctx, i.result.AdapterConfig, i.env, contract.PlanID(c.Args().First()))
	v, viewErr := i.planView(review.Plan, review.Applied, false)
	v.Freshness = review.Freshness
	i.result.Data = v
	i.result.Status = "applied"
	if err == nil && viewErr != nil {
		return viewErr
	}
	if err == nil {
		i.result.Next = "assemble"
	} else {
		i.result.Next = "hugo plan rechecks inputs and prepares a replacement plan."
	}
	return err
}

// AssemblyView pairs assembly promotion status with retained artifact locations.
type AssemblyView struct {
	Outcome   app.Outcome       `json:"outcome"`
	Artifacts map[string]string `json:"artifacts"`
}

func (i *invocation) assemble(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "assemble", 0); err != nil {
		return err
	}
	if _, err := i.document(); err != nil {
		return err
	}
	ctx, cancel, runner, err := i.process(ctx, c)
	if err != nil {
		return err
	}
	defer cancel()
	outcome, err := (app.Assembler{Plans: plan.Service{Inspector: hugo.Inspector{Runner: runner}}, Runner: runner}).Assemble(ctx, i.result.AdapterConfig, i.env, "")
	v := AssemblyView{Outcome: outcome, Artifacts: map[string]string{}}
	if d, e := i.document(); e == nil {
		pc, _, e := d.InspectionContext(i.env)
		if e == nil && outcome.Generation != "" {
			v.Artifacts["build_log_directory"] = filepath.Join(pc.WorkDir, "builds", string(outcome.Generation))
			if outcome.Result != nil {
				base := filepath.Join(pc.WorkDir, outcome.Artifact.Kind, outcome.Artifact.ID)
				v.Artifacts["html"] = filepath.Join(base, "publication", filepath.FromSlash(outcome.Result.HTML))
				v.Artifacts["manifest"] = filepath.Join(base, "publication", filepath.FromSlash(outcome.Result.ManifestPath))
				v.Artifacts["inventory"] = filepath.Join(base, "inventory.json")
				v.Artifacts["result"] = filepath.Join(base, "result.json")
			}
		}
	}
	i.result.Data = v
	i.result.Status = outcome.Status
	i.result.Diagnostics = append(i.result.Diagnostics, outcome.Diagnostics...)
	i.result.Next = "status; configure a print design and accept fonts before build"
	if err != nil && outcome.Phase == "validation" && !errors.Is(err, app.ErrInvalidated) && ctx.Err() == nil {
		return failure{5, "Assembly validation failed; inspect the retained build and diagnostics."}
	}
	return err
}
