// Package preview serves committed PDF bytes and build status over loopback HTTP.
//
// Use Source with an existing owned workspace, New with an explicit polling
// interval, and Listen with a literal loopback address. Server.Run owns the listener
// until context cancellation and waits for streams/observation to stop.
//
// Preview never starts tools, schedules builds or recovers jobs. Only current or
// previously committed PDFs are eligible; retained candidates alone are not served.
// Snapshots omit filesystem paths, raw logs and process-environment values.
package preview

import (
	"fmt"

	"github.com/npillmayer/hugo-adapter/internal/app"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/render"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Snapshot is deliberately smaller than CLI status: no paths, environment,
// raw tool logs or arbitrary diagnostic text cross the HTTP boundary.
type Snapshot struct {
	SchemaVersion int                   `json:"schema_version"`
	Revision      contract.FileRevision `json:"revision,omitempty"`
	Request       contract.GenerationID `json:"request,omitempty"`
	Status        string                `json:"status"`
	Command       string                `json:"command,omitempty"`
	Phase         string                `json:"phase,omitempty"`
	Prepared      string                `json:"prepared,omitempty"`
	PDF           *PDF                  `json:"pdf,omitempty"`
	MatchesLatest bool                  `json:"pdf_matches_latest"`
	Freshness     string                `json:"external_freshness"`
}

// PDF exposes one committed PDF identity and its relative immutable URL, without filesystem paths.
type PDF struct {
	ID       string                `json:"id"`
	URL      string                `json:"url"`
	Request  contract.GenerationID `json:"request"`
	Prepared string                `json:"prepared"`
}

// Source only reads one owned workspace. The cheap revision check lets the
// server avoid repeatedly validating the entire captured input graph when idle.
type Source struct{ Store *workspace.Store }

// Revision reads the atomic pipeline-reference byte identity without loading its full dependency graph.
func (s Source) Revision() (contract.FileRevision, error) {
	_, rev, err := s.Store.Reference(app.CurrentPipeline)
	return rev, err
}

// Observe verifies selected state and derives public workflow/PDF status without running tools or reading live sources.
func (s Source) Observe() (Snapshot, error) {
	v := Snapshot{SchemaVersion: 1, Status: "idle", Freshness: "not-rechecked"}
	r, err := (app.Renderer{Store: s.Store}).Status()
	if err != nil {
		return v, err
	}
	v.Revision, v.Request = r.Revision, r.State.Request
	v.MatchesLatest = r.PDFMatchesLatest
	if r.State.Prepared != nil {
		v.Prepared = r.State.Prepared.ID
	}
	if r.Revision != "" {
		v.Status = "requested"
	}
	if r.State.Attempt != nil {
		v.Status, v.Phase = r.AttemptStatus, "render"
		if v.Status == "succeeded" {
			v.Status = "unpublished"
			if r.PDFMatchesLatest {
				v.Status = "published"
			}
		}
	}
	if r.State.Operation != nil {
		o, err := app.ReadOperation(s.Store, *r.State.Operation)
		if err != nil {
			return v, err
		}
		v.Status, v.Command, v.Phase = r.OperationStatus(o), o.Command, o.Phase
	}
	if r.State.PDF != nil {
		v.PDF = &PDF{ID: r.State.PDF.ID, URL: "/pdfs/" + r.State.PDF.ID + "/document.pdf", Request: r.PDFRequest, Prepared: r.PDFPrepared.ID}
	}
	return v, nil
}

// ReadPDF admits only the current or a previously committed selection, including
// after restart. A valid retained candidate alone is insufficient. Independent
// verified bytes keep every range request bound to one immutable artifact.
func (s Source) ReadPDF(id string) ([]byte, error) {
	ref := workspace.ArtifactRef{Kind: "pdfs", ID: id}
	if !pipeline.IsRef(ref, "pdfs") {
		return nil, fmt.Errorf("invalid PDF identity")
	}
	state, _, err := (app.Stages{Store: s.Store}).Current()
	if err != nil {
		return nil, err
	}
	allowed := state.PDF != nil && *state.PDF == ref
	for _, previous := range state.PreviousPDFs {
		allowed = allowed || previous == ref
	}
	if !allowed {
		return nil, fmt.Errorf("PDF has not been published")
	}
	_, b, err := render.ReadPDF(pipeline.Repository{Store: s.Store}, ref)
	return b, err
}
