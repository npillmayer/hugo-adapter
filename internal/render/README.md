# Rendering and validating a captured project

Use [app.Workflow or app.Renderer](../app/README.md) for normal publication. They
coordinate request registration, selected prepared inputs, leases and atomic PDF
selection. This package runs one captured project and retains validation evidence.

## Render an already selected project

The caller must supply the request/revision returned by preparation, resolved
absolute TySE/qpdf executables, explicit environments and an appropriate freshness
guard:

```go
package example

import (
    "context"

    "github.com/npillmayer/hugo-adapter/internal/app"
    "github.com/npillmayer/hugo-adapter/internal/contract"
    "github.com/npillmayer/hugo-adapter/internal/render"
    "github.com/npillmayer/hugo-adapter/internal/workspace"
)

func renderSelected(ctx context.Context, store *workspace.Store,
    revision contract.FileRevision, request contract.GenerationID,
    options render.Options, guard app.CommitGuard) (app.RenderResult, error) {
    return (app.Renderer{Store: store, Guard: guard}).Render(ctx, revision, request, options)
}
```

Inspect `Published`, not just `Candidate`. A valid retained candidate may lose a
freshness race and remain unselected. Failures preserve the previously selected
PDF and report the current attempt separately. A nil guard performs no extra live
source check; use `Workflow` for saved-settings orchestration.

`Options` contains separate TySE and qpdf settings. Zero API time budgets use two
minutes for TySE and 30 seconds per qpdf invocation. Configured positive budgets
override them. No ambient environment is inherited.

## Use a session directly

1. `Start` verifies retained inputs and allocates private copies; it runs no tool.
2. Hold `Session.WithLease` while retaining/selecting `Running()`, calling `Run`
   once, retaining its terminal attempt and handling publication.
3. For a successful outcome, `RetainPDF` checks its evidence and stores candidate
   bytes. It does not publish; select the result only under request/revision guards.
4. Close the session after the complete lifecycle.

`ReadPDF` verifies retained PDF/provenance bytes without rerunning tools. It does
not itself check preview eligibility; the caller must select a committed reference.
Raw launch/error/stdout/stderr evidence remains private.

## Handle validation and recovery

A candidate must be a stable regular PDF file (currently at most 32 MiB), have a
signature/final EOF marker, pass `qpdf --check` with exit 0, and produce a positive
numeric `--show-npages` result. Warnings/recovery exits fail. Input, validation-copy
and executable changes also reject the candidate. qpdf checks structure, not visual
fidelity, glyph coverage or successful layout of arbitrary content.

Use explicit `app.RecoverPipeline` or `tyse-hugo recover` after interrupted work.
Recovery refuses active leases and never publishes orphan output. Preview startup
does not recover jobs. See the [CLI guide](../../doc/PIPELINE-CLI.md) for tool setup.
