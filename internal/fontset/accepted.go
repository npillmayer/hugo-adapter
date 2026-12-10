package fontset

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/printdesign"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// ErrOutdated means accepted requirements or policy do not match the requested design; plan and apply explicitly.
var ErrOutdated = errors.New("accepted font requirements are out of date; plan and apply a new candidate")

// ErrNotAccepted means no accepted reference exists for the publication/design pair.
var ErrNotAccepted = errors.New("no font set has been accepted for this publication/design")

type acceptedRecord struct {
	SchemaVersion int               `json:"schema_version"`
	Target        Target            `json:"target"`
	Review        contract.RecipeID `json:"review"`
}

// Accepted owns complete mapping/font bytes, including unused rules/fallbacks.
type Accepted struct {
	ref          workspace.ArtifactRef
	target       Target
	requirements contract.ContentDigest
	policy       string
	review       Review
	files        map[string][]byte
}

// Reference returns the retained accepted-set identity, not a candidate reference.
func (a *Accepted) Reference() workspace.ArtifactRef { return a.ref }

// Requirements returns the effective requirements byte digest used for reuse checks.
func (a *Accepted) Requirements() contract.ContentDigest { return a.requirements }

// Target returns the publication/design pair that owns this accepted selection.
func (a *Accepted) Target() Target { return a.target }

// Policy returns the named policy under which the candidate was accepted.
func (a *Accepted) Policy() string { return a.policy }

// Review returns an independent copy of the accepted mapping and ordered face evidence.
func (a *Accepted) Review() Review {
	b, _ := json.Marshal(a.review)
	var r Review
	_ = json.Unmarshal(b, &r)
	return r
}

// Files returns independent copies of the complete mapping/font closure, including unused fallbacks and rules.
func (a *Accepted) Files() map[string][]byte {
	m := map[string][]byte{}
	for n, b := range a.files {
		m[n] = bytes.Clone(b)
	}
	return m
}

// OpenAccepted verifies an explicit retained accepted set and its candidate/design evidence.
// It does not require that the reference is still the target's current selection.
func (s Service) OpenAccepted(ref workspace.ArtifactRef) (*Accepted, error) {
	r, files, err := s.repo().Read(ref)
	if err != nil {
		return nil, err
	}
	if r.Fonts == nil {
		return nil, fmt.Errorf("expected accepted font set")
	}
	var a acceptedRecord
	if err := contract.DecodeStrict(files["accepted.json"], &a); err != nil {
		return nil, err
	}
	p, payload, err := s.ReadPlan(r.Fonts.Candidate)
	if err != nil {
		return nil, err
	}
	if a.SchemaVersion != 1 || a.Target != p.Candidate.Target || a.Review != p.Candidate.Review.Identity || len(files) != len(payload)+1 {
		return nil, fmt.Errorf("acceptance evidence differs from candidate")
	}
	for n, b := range payload {
		if !bytes.Equal(b, files[n]) {
			return nil, fmt.Errorf("accepted bytes differ from reviewed candidate")
		}
	}
	return &Accepted{ref, a.Target, r.Fonts.Requirements, r.Fonts.Policy, p.Candidate.Review, payload}, nil
}

// Current reads and verifies the target's accepted set and selection revision.
// It returns ErrNotAccepted when no set has been selected.
func (s Service) Current(t Target) (*Accepted, contract.FileRevision, error) {
	if !t.valid() {
		return nil, "", fmt.Errorf("invalid font target")
	}
	r, rev, err := s.Store.Reference(t.reference())
	if err != nil || rev == "" {
		return nil, rev, err
	}
	a, err := s.OpenAccepted(r.Artifact)
	if err != nil {
		return nil, rev, err
	}
	if a.target != t {
		return nil, rev, fmt.Errorf("accepted font target mismatch")
	}
	return a, rev, nil
}

// Reuse has no process/tool/catalog/environment input. It never substitutes
// missing or corrupt bytes. Styling/content/proof changes with the same target
// and effective requirements reuse the exact accepted mapping and all files.
func (s Service) Reuse(t Target, design workspace.ArtifactRef, policy string) (*Accepted, error) {
	d, err := printdesign.Open(s.repo(), design)
	if err != nil {
		return nil, err
	}
	e := d.Evidence()
	if e.Name != t.Design {
		return nil, fmt.Errorf("wrong design target")
	}
	a, _, err := s.Current(t)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrNotAccepted
	}
	if a.requirements != e.RequirementsDigest {
		return nil, ErrOutdated
	}
	if a.policy != policy {
		return nil, fmt.Errorf("accepted font policy differs from current policy")
	}
	return a, nil
}

// CommitGuard lets app hold the settings lock while rechecking the loaded
// settings revision and committing. The workspace lock is already held.
type CommitGuard func(func() error) error

// Apply uses only retained bytes. The target/requirements/policy are the current
// desired inputs, and the plan's accepted-reference revision is an optimistic
// concurrency check. Catalog/source/tool changes cannot alter the chosen set.
func (s Service) Apply(ctx context.Context, t Target, design workspace.ArtifactRef, policy string, ref workspace.ArtifactRef, guard CommitGuard) (*Accepted, error) {
	if ctx == nil {
		return nil, fmt.Errorf("context required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p, payload, err := s.ReadPlan(ref)
	if err != nil {
		return nil, err
	}
	c := p.Candidate
	d, err := printdesign.Open(s.repo(), design)
	if err != nil {
		return nil, err
	}
	e := d.Evidence()
	if t != c.Target || e.Name != t.Design || e.RequirementsDigest != c.Requirements || policy != c.Policy {
		return nil, fmt.Errorf("candidate does not match current target, requirements or policy")
	}
	files := map[string][]byte{}
	for n, b := range payload {
		files[n] = b
	}
	files["accepted.json"], err = json.Marshal(acceptedRecord{1, t, c.Review.Identity})
	if err != nil {
		return nil, err
	}
	accepted, err := s.repo().Retain(ctx, pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, Fonts: &pipeline.FontSet{Candidate: ref, Requirements: c.Requirements, Policy: policy}}, files)
	if err != nil {
		return nil, err
	}
	// Validate and construct the return value before the atomic commit point.
	result, err := s.OpenAccepted(accepted)
	if err != nil {
		return nil, err
	}
	err = s.Store.WithLock(func(tx *workspace.Transaction) error {
		commit := func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			old, rev, err := s.Current(t)
			if err != nil {
				return err
			}
			if rev != c.BaseRevision {
				return workspace.ErrConflict
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if old != nil && old.review.Identity == c.Review.Identity && old.requirements == c.Requirements && old.policy == policy {
				result = old
				return nil
			}
			return tx.UpdateReference(t.reference(), c.BaseRevision, accepted)
		}
		if guard != nil {
			return guard(commit)
		}
		return commit()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
