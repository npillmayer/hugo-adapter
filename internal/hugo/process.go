// Package hugo inspects configuration through an unmodified external Hugo process.
//
// Inspector.Inspect returns an observation and capability coverage. Source-only
// inspection launches no tools; full inspection retains effective config and mount
// evidence. Check both the error and Report.Coverage before automatic planning.
// CheckFreshness rechecks observed inputs without rerunning Hugo and does not
// establish page-content freshness.
//
// Snapshot.Report is public; Snapshot.Evidence contains private config and logs.
// Build consumes an already verified finite invocation and an exclusive destination.
package hugo

import (
	"fmt"
	"github.com/npillmayer/hugo-adapter/internal/process"
)

// Command is an explicit Hugo invocation; Env is complete and never inherited implicitly.
type Command = process.Command

// ProcessSummary is the shared public supervision result for a Hugo invocation.
type ProcessSummary = process.ProcessSummary

// ProcessResult separates Hugo process status from private stdout, stderr and launch errors.
type ProcessResult = process.ProcessResult

// Runner is the injectable explicit-command process boundary used by inspection and builds.
type Runner = process.Runner

// ProcessRunner supplies the shared bounded external-process supervisor.
type ProcessRunner = process.ProcessRunner

func processError(r ProcessResult) error {
	if r.Success() {
		return nil
	}
	return fmt.Errorf("Hugo process %s", r.Summary.Status)
}
