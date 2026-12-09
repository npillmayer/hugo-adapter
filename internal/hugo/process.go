// Package hugo inspects configuration through an unmodified external Hugo.
package hugo

import (
	"fmt"
	"github.com/npillmayer/hugo-adapter/internal/process"
)

// Keep the existing Hugo-facing types and wire summaries while sharing mechanics.
type Command = process.Command
type ProcessSummary = process.ProcessSummary
type ProcessResult = process.ProcessResult
type Runner = process.Runner
type ProcessRunner = process.ProcessRunner

func processError(r ProcessResult) error {
	if r.Success() {
		return nil
	}
	return fmt.Errorf("Hugo process %s", r.Summary.Status)
}
