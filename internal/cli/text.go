package cli

import (
	"encoding/json"
	"fmt"
	"io"
)

func renderText(w io.Writer, r Result) error {
	if _, err := fmt.Fprintf(w, "%s: %s\nAdapter settings: %s\n", r.Command, r.Status, r.AdapterConfig); err != nil {
		return err
	}
	emit := func(v any) error {
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			return e
		}
		_, e = fmt.Fprintln(w, string(b))
		return e
	}
	planText := func(v PlanView) error {
		p := v.Plan
		if _, e := fmt.Fprintf(w, "Plan: %s (%s); applied: %t; matches desired: %t\nProof: %s (%s, %s)\nOverlay: %s\nExternal freshness: %s\n", p.ID, p.State, v.Applied, v.MatchesDesired, p.Request.ProofID, p.Request.PublicationID, p.Request.Language, p.Overlay, v.Freshness); e != nil {
			return e
		}
		if v.Overlay != "" {
			return emit(v)
		}
		_, e := fmt.Fprintf(w, "Selection: %s %v; root body: %t; TOC: %t\nPending: %v\n", p.Request.Selection.Mode, p.Request.Selection.Paths, p.Request.IncludeRootContent, p.Request.TOC, p.Pending)
		return e
	}
	var err error
	switch v := r.Data.(type) {
	case PlanView:
		err = planText(v)
	case AssemblyView:
		o := v.Outcome
		_, err = fmt.Fprintf(w, "Generation: %s; phase: %s; promoted: %t; superseded: %t\n", o.Generation, o.Phase, o.Promoted, o.Superseded)
		if err == nil && o.Result != nil {
			_, err = fmt.Fprintf(w, "Proof: %s; members: %d\nValidation: %v\nPending: %v\n", o.Result.Launch.Request.ProofID, len(o.Result.Manifest.Members), o.Result.Checks, o.Result.Pending)
		}
		if err == nil {
			err = emit(v.Artifacts)
		}
	case *Status:
		if v.Desired == nil {
			fmt.Fprintln(w, "Desired: no proof selected")
		} else {
			fmt.Fprintf(w, "Desired: %s (%s)\n", v.Desired.ProofID, v.Desired.ConfigRevision)
		}
		if v.Inspection == nil {
			fmt.Fprintln(w, "Inspection: none retained")
		} else {
			fmt.Fprintf(w, "Inspection: %s at %s\n", v.Inspection.ID, v.Inspection.ObservedAt)
		}
		for _, entry := range []struct {
			name string
			v    *PlanView
		}{{"Planned", v.Planned}, {"Applied", v.Applied}} {
			if entry.v == nil {
				fmt.Fprintf(w, "%s: none\n", entry.name)
			} else {
				fmt.Fprintf(w, "%s: %s for %s; matches desired: %t\n", entry.name, entry.v.Plan.ID, entry.v.Plan.Request.ProofID, entry.v.MatchesDesired)
			}
		}
		if v.Assembly == nil {
			fmt.Fprintln(w, "Assembly: none validated")
		} else {
			fmt.Fprintf(w, "Assembly: %s for %s (last validated)\n", v.Assembly.Launch.Generation, v.Assembly.Launch.Request.ProofID)
		}
		_, err = fmt.Fprintf(w, "External freshness: %s\n", v.Freshness)
		if err == nil && v.Pipeline != nil {
			fmt.Fprintln(w, "PDF pipeline (retained; external inputs not rechecked):")
			err = emit(v.Pipeline)
		}
	default:
		if r.Data != nil {
			err = emit(r.Data)
		}
	}
	if err != nil {
		return err
	}
	for _, d := range r.Diagnostics {
		if _, err = fmt.Fprintf(w, "%s: %s\n", d.Code, d.Message); err != nil {
			return err
		}
	}
	if r.Next != "" {
		_, err = fmt.Fprintln(w, "Next:", r.Next)
	}
	return err
}
