package render

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/preparation"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

var publicationChecks = []string{ValidationProfile, "positive-page-count", "captured-inputs-unchanged"}

// RetainPDF verifies a successful outcome against its retained terminal attempt
// and stores PDF bytes. It does not publish them; the application must select the reference.
func RetainPDF(ctx context.Context, repo pipeline.Repository, attempt workspace.ArtifactRef, o Outcome) (workspace.ArtifactRef, error) {
	if o.Attempt.Status != "succeeded" || len(o.PDF) == 0 {
		return workspace.ArtifactRef{}, fmt.Errorf("render has no validated PDF")
	}
	a, files, err := repo.Read(attempt)
	if err != nil {
		return workspace.ArtifactRef{}, err
	}
	if a.Attempt == nil || !reflect.DeepEqual(*a.Attempt, o.Attempt) {
		return workspace.ArtifactRef{}, fmt.Errorf("attempt mismatch")
	}
	if err = verifyPDF(repo, a, files, o.PDF); err != nil {
		return workspace.ArtifactRef{}, err
	}
	return repo.Retain(ctx, pipeline.Record{SchemaVersion: 1, Profile: contract.PreProfileV1, PDF: &pipeline.PDF{Attempt: attempt, File: "document.pdf", Checks: append([]string{}, publicationChecks...)}}, map[string][]byte{"document.pdf": o.PDF})
}

// ReadPDF verifies the published byte/evidence binding without rerunning tools.
// Managed hashes detect corruption; this is not authentication against a party
// able to replace every record and its ownership inventory.
func ReadPDF(repo pipeline.Repository, ref workspace.ArtifactRef) (pipeline.Record, []byte, error) {
	p, files, err := repo.Read(ref)
	if err != nil {
		return p, nil, err
	}
	if p.PDF == nil || p.PDF.File != "document.pdf" || len(files) != 1 || !reflect.DeepEqual(p.PDF.Checks, publicationChecks) {
		return p, nil, fmt.Errorf("unsupported PDF publication")
	}
	a, evidence, err := repo.Read(p.PDF.Attempt)
	if err != nil {
		return p, nil, err
	}
	b := files[p.PDF.File]
	if err = verifyPDF(repo, a, evidence, b); err != nil {
		return p, nil, err
	}
	return p, b, nil
}
func verifyPDF(repo pipeline.Repository, a pipeline.Record, files map[string][]byte, pdf []byte) error {
	if a.Attempt == nil || a.Attempt.Status != "succeeded" || !complete(a.Attempt.Process) {
		return fmt.Errorf("PDF requires successful rendering")
	}
	var launch Launch
	var v Validation
	if err := contract.DecodeStrict(files["launch.json"], &launch); err != nil {
		return err
	}
	if err := contract.DecodeStrict(files["validation.json"], &v); err != nil {
		return err
	}
	if launch.SchemaVersion != 1 || launch.Request != a.Attempt.Request || launch.Prepared != a.Attempt.Prepared || launch.Invocation != a.Attempt.Invocation || !launch.Descriptor.Valid() || launch.Job.Tool != "tyse" || v.Profile != ValidationProfile || v.Size != len(pdf) || v.PDF != contract.DigestBytes(pdf) || v.Pages <= 0 || len(v.Checks) != 2 {
		return fmt.Errorf("PDF provenance mismatch")
	}
	prepared, payload, err := repo.Read(a.Attempt.Prepared)
	if err != nil {
		return err
	}
	var input preparation.Evidence
	if err = contract.DecodeStrict(payload["project/evidence/preparation.json"], &input); err != nil {
		return err
	}
	if input != launch.Project || launch.Descriptor != contract.DigestBytes(payload[prepared.Prepared.Descriptor]) {
		return fmt.Errorf("render input evidence mismatch")
	}
	if v.Checks[0].Invocation != launch.Validator {
		return fmt.Errorf("validator invocation mismatch")
	}
	pageCount, err := strconv.Atoi(strings.TrimSpace(string(files["qpdf-1.stdout.log"])))
	if err != nil || pageCount != v.Pages {
		return fmt.Errorf("page-count evidence mismatch")
	}
	for i, c := range v.Checks {
		flag := []string{"--check", "--show-npages"}[i]
		if !complete(c.Process) || c.Invocation.Tool != launch.Validator.Tool || c.Invocation.Directory != launch.Validator.Directory || c.Invocation.Environment != launch.Validator.Environment || !c.Invocation.Identity.Valid() || len(c.Arguments) != 2 || c.Arguments[0] != flag || c.Arguments[1] != filepath.Join(launch.Invocation.Directory, "validation", "document.pdf") {
			return fmt.Errorf("PDF validation did not complete")
		}
	}
	return nil
}
