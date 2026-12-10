package cli

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/app"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	u "github.com/urfave/cli/v3"
)

// Status collects retained observations without invoking Hugo, discovery or rendering.
// Freshness explicitly qualifies what was not rechecked.
type Status struct {
	Pipeline   *PipelineStatus   `json:"pipeline,omitempty"`
	Desired    *contract.Request `json:"desired,omitempty"`
	Inspection *hugo.Report      `json:"last_inspection,omitempty"`
	Planned    *PlanView         `json:"last_planned,omitempty"`
	Applied    *PlanView         `json:"applied,omitempty"`
	Requested  *app.Launch       `json:"last_requested,omitempty"`
	Assembly   *app.Result       `json:"last_validated,omitempty"`
	Freshness  string            `json:"external_freshness"`
}

func (i *invocation) status(ctx context.Context, c *u.Command) error {
	if err := i.begin(c, "status", 0); err != nil {
		return err
	}
	d, err := i.document()
	if err != nil {
		return err
	}
	state := &Status{Freshness: "not-rechecked"}
	i.result.Data = state
	i.result.Status = "observed"
	if d.Settings().Active.Proof != "" {
		desired, err := d.Resolve(i.env)
		if err != nil {
			return err
		}
		state.Desired = &desired.Request
	}
	i.result.Next = "hugo plan checks current inputs and the desired proof."
	store, err := i.store(false)
	if os.IsNotExist(err) {
		if d.Settings().Pipeline != nil {
			state.Pipeline, _ = i.pipelineStatus(d, nil)
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer store.Close()
	read := func(name, file string, value any) (bool, error) {
		ref, rev, err := store.Reference(name)
		if err != nil || rev == "" {
			return false, err
		}
		files, err := store.Read(ref.Artifact)
		if err != nil {
			return false, err
		}
		b, ok := files[file]
		if !ok {
			return false, workspace.ErrCorrupt
		}
		err = json.Unmarshal(b, value)
		return err == nil, err
	}
	var inspection hugo.Report
	if ok, err := read("last-inspection", "report.json", &inspection); err != nil {
		return err
	} else if ok {
		state.Inspection = &inspection
	}
	var planned PlanView
	if ok, err := read("last-plan", "observation.json", &planned); err != nil {
		return err
	} else if ok {
		v, err := i.planView(planned.Plan, false, false)
		if err != nil {
			return err
		}
		v.ObservedAt = planned.ObservedAt
		state.Planned = &v
	}
	var applied plan.Plan
	if ok, err := read(plan.ActiveReference, "plan.json", &applied); err != nil {
		return err
	} else if ok {
		v, err := i.planView(applied, true, false)
		if err != nil {
			return err
		}
		// The active-plan reference records identity, not application time.
		// Do not manufacture one from a different observation.
		v.ObservedAt = time.Time{}
		state.Applied = &v
		if state.Planned != nil {
			state.Planned.Applied = state.Planned.Plan.ID == applied.ID
		}
	}
	var requested app.Launch
	if ok, err := read(app.RequestedAssembly, "launch.json", &requested); err != nil {
		return err
	} else if ok {
		state.Requested = &requested
	}
	var assembly app.Result
	if ok, err := read(app.CurrentAssembly, "result.json", &assembly); err != nil {
		return err
	} else if ok {
		state.Assembly = &assembly
	}
	if d.Settings().Pipeline != nil {
		state.Pipeline, err = i.pipelineStatus(d, store)
		if err != nil {
			return err
		}
	} else {
		_, rev, e := store.Reference(app.CurrentPipeline)
		if e != nil {
			return e
		}
		if rev != "" {
			state.Pipeline, err = i.pipelineStatus(d, store)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
