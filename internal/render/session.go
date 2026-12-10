// Package render runs TySE against captured inputs and validates candidate PDFs.
//
// Most callers should use app.Renderer for request selection and publication.
// For a lower-level session, Start captures private inputs, Running supplies launch
// evidence, and WithLease must cover selection, one Run, retention and publication.
// Close releases the input root after the attempt. RetainPDF stores a candidate;
// it never selects it as the displayed PDF.
//
// The structural policy requires orderly TySE success and strict qpdf checks on
// captured bytes. It does not certify visual correctness or general pagination.
package render

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/pipeline"
	"github.com/npillmayer/hugo-adapter/internal/preparation"
	"github.com/npillmayer/hugo-adapter/internal/process"
	"github.com/npillmayer/hugo-adapter/internal/project"
	"github.com/npillmayer/hugo-adapter/internal/resources"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// ValidationProfile names strict qpdf structure and positive-page-count checks, not visual acceptance.
const ValidationProfile = "qpdf-structural-v1"

// Options accepts resolved tool paths, time budgets and explicitly captured
// environments. Render arguments/output names are fixed by the producer.
type Options struct{ TySE, QPDF project.ResolvedTool }

// Launch records private captured invocation, prepared-project and validator provenance for one attempt.
type Launch struct {
	SchemaVersion     int                    `json:"schema_version"`
	Request           contract.GenerationID  `json:"request"`
	Prepared          workspace.ArtifactRef  `json:"prepared"`
	Project           preparation.Evidence   `json:"project"`
	Descriptor        contract.ContentDigest `json:"descriptor_sha256"`
	Job               workspace.Job          `json:"job"`
	Invocation        process.Invocation     `json:"invocation"`
	Arguments         []string               `json:"arguments"`
	Timeout           time.Duration          `json:"timeout_ns"`
	Validator         process.Invocation     `json:"validator"`
	ValidationTimeout time.Duration          `json:"validation_timeout_ns"`
	Started           time.Time              `json:"started"`
}

// Validation binds structural checks and positive page count to the exact candidate PDF bytes.
type Validation struct {
	Profile string                 `json:"profile"`
	PDF     contract.ContentDigest `json:"pdf_sha256"`
	Size    int                    `json:"size"`
	Pages   int                    `json:"pages"`
	Checks  []Check                `json:"checks"`
}

// Check records one validator invocation and its supervised process outcome.
type Check struct {
	Invocation process.Invocation     `json:"invocation"`
	Arguments  []string               `json:"arguments"`
	Process    process.ProcessSummary `json:"process"`
}

// Outcome contains a terminal attempt and private evidence. PDF is populated
// only after validation; publication still requires a guarded application commit.
type Outcome struct {
	Attempt    pipeline.Attempt
	Files      map[string][]byte
	PDF        []byte
	Validation Validation
}

// Session owns private inputs and one render attempt. Close it after completion
// and hold WithLease across recording Running, Run, retention and publication.
type Session struct {
	store     *workspace.Store
	launch    Launch
	command   process.Command
	validator process.Command
	runner    process.Runner
	root      *os.Root
	snapshot  *preparation.Snapshot
	ran       atomic.Bool
}

// Start validates the full retained input graph and allocates private copies.
// Neither executable is run until the caller has retained/selected Running().
func Start(ctx context.Context, repo pipeline.Repository, request contract.GenerationID, prepared workspace.ArtifactRef, o Options, runner process.Runner) (*Session, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !pipeline.RequestID(request) {
		return nil, fmt.Errorf("invalid render request")
	}
	snap, err := preparation.Open(repo, prepared)
	if err != nil {
		return nil, err
	}
	for _, tool := range []project.ResolvedTool{o.TySE, o.QPDF} {
		if !filepath.IsAbs(tool.Executable) || tool.Timeout < 0 {
			return nil, fmt.Errorf("resolved absolute TySE and qpdf paths and valid timeouts are required")
		}
	}
	if o.TySE.Timeout == 0 {
		o.TySE.Timeout = 2 * time.Minute
	}
	if o.QPDF.Timeout == 0 {
		o.QPDF.Timeout = 30 * time.Second
	}
	job, dir, err := repo.Store.AllocateJob("tyse")
	if err != nil {
		return nil, err
	}
	root, err := repo.Store.OpenJobOutput(job)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			root.Close()
		}
	}()
	binding, err := snap.Materialize(ctx, root)
	if err != nil {
		return nil, err
	}
	if err = root.Mkdir("candidate", 0700); err != nil {
		return nil, err
	}
	if err = root.Mkdir("validation", 0700); err != nil {
		return nil, err
	}
	args := append(binding.InputArgs(), "--output", filepath.Join(dir, "candidate", "document.pdf"))
	cmd := process.Command{Executable: o.TySE.Executable, Args: args, Dir: dir, Env: o.TySE.Environment.Entries()}
	inv, err := process.Capture(cmd)
	if err != nil {
		return nil, err
	}
	validator := process.Command{Executable: o.QPDF.Executable, Args: []string{"--check", filepath.Join(dir, "validation", "document.pdf")}, Dir: dir, Env: o.QPDF.Environment.Entries()}
	v, err := process.Capture(validator)
	if err != nil {
		return nil, err
	}
	launch := Launch{SchemaVersion: 1, Request: request, Prepared: prepared, Project: snap.Evidence(), Descriptor: contract.DigestBytes(snap.Files()["tyse-project.json"]), Job: job, Invocation: inv, Arguments: append([]string{}, args...), Timeout: o.TySE.Timeout, Validator: v, ValidationTimeout: o.QPDF.Timeout, Started: time.Now().UTC()}
	if err = repo.Store.WriteJob(job, "launch.json", encoded(launch)); err != nil {
		return nil, err
	}
	ok = true
	return &Session{store: repo.Store, launch: launch, command: cmd, validator: validator, runner: runner, root: root, snapshot: snap}, nil
}

// Close releases the private input root; it does not delete jobs, publish output or cancel a running process.
func (s *Session) Close() error { return s.root.Close() }

// WithLease excludes recovery while fn records, runs and commits this attempt.
// It must cover the complete attempt lifecycle, not only the child process.
func (s *Session) WithLease(fn func() error) error { return s.store.WithJobLease(s.launch.Job, fn) }

// Running returns the running attempt and launch evidence to retain/select before Run.
func (s *Session) Running() (pipeline.Attempt, map[string][]byte) {
	return pipeline.Attempt{Request: s.launch.Request, Prepared: s.launch.Prepared, Invocation: s.launch.Invocation, Status: "running", Diagnostics: []contract.Diagnostic{}}, map[string][]byte{"launch.json": encoded(s.launch)}
}
func encoded(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
func complete(p process.ProcessSummary) bool {
	return p.Status == "succeeded" && p.Started && p.CleanupComplete && !p.Truncated && p.ExitCode != nil && *p.ExitCode == 0
}
func (s *Session) invoke(ctx context.Context, c process.Command, expected process.Invocation, timeout time.Duration) (process.ProcessResult, error) {
	before, err := process.Capture(c)
	if err != nil || before != expected {
		return process.ProcessResult{}, fmt.Errorf("executable or invocation changed before launch")
	}
	runner := s.runner
	if runner == nil {
		runner = process.ProcessRunner{Timeout: timeout}
	}
	bounded, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	r := runner.Run(bounded, c)
	if err := bounded.Err(); err != nil {
		return r, err
	}
	after, err := process.Capture(c)
	if err != nil || after != expected {
		return r, fmt.Errorf("executable changed during execution")
	}
	if !complete(r.Summary) {
		return r, fmt.Errorf("process did not complete successfully")
	}
	return r, nil
}

// Fail converts an outcome to failed, clears candidate PDF bytes and records
// a public code with private error evidence. Use it when post-render retention or commit fails.
func (o *Outcome) Fail(code string, err error) {
	if o.Files == nil {
		o.Files = map[string][]byte{}
	}
	if err != nil {
		o.Files["failure.log"] = append(o.Files["failure.log"], []byte(code+": "+err.Error()+"\n")...)
	}
	o.PDF = nil
	o.Attempt.Status = "failed"
	if errors.Is(err, context.Canceled) || o.Attempt.Process.Status == "cancelled" {
		o.Attempt.Status = "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) || o.Attempt.Process.Status == "timed_out" {
		o.Attempt.Status = "timed_out"
	}
	o.Attempt.Diagnostics = append(o.Attempt.Diagnostics, contract.Diagnostic{Code: code, Phase: "render", Message: "Render did not publish a PDF; retained private evidence describes this attempt."})
}
func (s *Session) unchanged() error {
	fresh, err := s.store.OpenJobOutput(s.launch.Job)
	if err != nil {
		return err
	}
	defer fresh.Close()
	snap, _, err := preparation.Load(fresh)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(snap.Files(), s.snapshot.Files()) {
		return fmt.Errorf("prepared job inputs changed")
	}
	return nil
}

// Run never parses TySE's human-readable completion message. Only an orderly
// zero exit followed by strict qpdf checks can yield candidate bytes.
func (s *Session) Run(ctx context.Context) (o Outcome, err error) {
	o.Attempt, o.Files = s.Running()
	if !s.ran.CompareAndSwap(false, true) {
		err = fmt.Errorf("render session already consumed")
		o.Fail("render_repeated", err)
		return
	}
	defer func() {
		if err != nil {
			o.Fail("render_failed", err)
		}
		o.Files["validation.json"] = encoded(o.Validation)
	}()
	if err = s.unchanged(); err != nil {
		return
	}
	var result process.ProcessResult
	result, err = s.invoke(ctx, s.command, s.launch.Invocation, s.launch.Timeout)
	o.Attempt.Process = result.Summary
	o.Files["tyse.stdout.log"] = result.Stdout()
	o.Files["tyse.stderr.log"] = result.Stderr()
	o.Files["tyse.error.log"] = []byte(result.PrivateError())
	if err != nil {
		return
	}
	if err = s.unchanged(); err != nil {
		return
	}
	// Capture once, then validate a private regular copy of those exact bytes.
	// No caller-supplied output path can alias the immutable project.
	var pdf []byte
	pdf, err = resources.DiskReader(s.root)("candidate/document.pdf")
	if err != nil {
		return
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.HasSuffix(bytes.TrimSpace(pdf), []byte("%%EOF")) {
		err = fmt.Errorf("PDF signature or final EOF marker missing")
		return
	}
	var file *os.File
	file, err = s.root.OpenFile("validation/document.pdf", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return
	}
	_, err = file.Write(pdf)
	closed := file.Close()
	if err == nil {
		err = closed
	}
	if err != nil {
		return
	}
	o.Validation = Validation{Profile: ValidationProfile, PDF: contract.DigestBytes(pdf), Size: len(pdf), Checks: []Check{}}
	for i, flag := range []string{"--check", "--show-npages"} {
		c := s.validator
		c.Args = []string{flag, s.validator.Args[1]}
		var inv process.Invocation
		inv, err = process.Capture(c)
		if err != nil {
			return
		}
		if inv.Tool != s.launch.Validator.Tool || inv.Environment != s.launch.Validator.Environment {
			err = fmt.Errorf("validator changed")
			return
		}
		result, err = s.invoke(ctx, c, inv, s.launch.ValidationTimeout)
		o.Validation.Checks = append(o.Validation.Checks, Check{inv, append([]string{}, c.Args...), result.Summary})
		o.Files[fmt.Sprintf("qpdf-%d.stdout.log", i)] = result.Stdout()
		o.Files[fmt.Sprintf("qpdf-%d.stderr.log", i)] = result.Stderr()
		o.Files[fmt.Sprintf("qpdf-%d.error.log", i)] = []byte(result.PrivateError())
		if err != nil {
			return
		}
		if i == 1 {
			value := strings.TrimSpace(string(result.Stdout()))
			if value == "" || strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
				err = fmt.Errorf("invalid PDF page count")
				return
			}
			o.Validation.Pages, err = strconv.Atoi(value)
			if err != nil {
				return
			}
			if o.Validation.Pages <= 0 {
				err = fmt.Errorf("PDF has no pages")
				return
			}
		}
	}
	var after []byte
	after, err = resources.DiskReader(s.root)("validation/document.pdf")
	if err != nil {
		return
	}
	if !bytes.Equal(after, pdf) {
		err = fmt.Errorf("PDF changed during validation")
		return
	}
	if err = s.unchanged(); err != nil {
		return
	}
	if err = ctx.Err(); err != nil {
		return
	}
	o.PDF = pdf
	o.Attempt.Status = "succeeded"
	return
}
