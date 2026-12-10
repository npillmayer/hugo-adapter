# Coordinating a build

Use `Workflow` for saved-settings orchestration. Before building, explicitly
configure a proof and print design, apply a verified Hugo plan, and accept a font
candidate. The [CLI guide](../../doc/PIPELINE-CLI.md) shows that setup.

## Build with current settings

```go
package example

import (
    "context"

    "github.com/npillmayer/hugo-adapter/internal/app"
    "github.com/npillmayer/hugo-adapter/internal/project"
    "github.com/npillmayer/hugo-adapter/internal/workspace"
)

func build(ctx context.Context, settings string, env []string) (app.WorkflowResult, error) {
    d, err := project.Load(settings)
    if err != nil {
        return app.WorkflowResult{}, err
    }
    desired, err := d.Resolve(env)
    if err != nil {
        return app.WorkflowResult{}, err
    }
    store, err := workspace.OpenExisting(desired.Context.WorkDir, d.Path())
    if err != nil {
        return app.WorkflowResult{}, err
    }
    defer store.Close()
    return (app.Workflow{Store: store}).Run(ctx, d.Path(), env, true)
}
```

`Run(..., true)` assembles, prepares, renders, validates and publishes.
`Run(..., false)` prepares from a current source-matching validated assembly and
runs no renderer. Neither mode applies overlays, plans fonts or repairs pins.
Keep the returned result even on failure: it reports the operation and selected
artifacts. `Published` tells whether this request replaced the PDF; a PDF path
can otherwise refer to the previous successful output.

## Use a narrower operation

| Need | Entry point |
| --- | --- |
| HTML/manifest/resource assembly only | `Assembler.Assemble`; empty plan ID uses the applied plan |
| Capture the selected pinned design | `CaptureDesign` |
| Discover/review a candidate | `Fonts.Plan`; empty refresh provider uses saved catalogs |
| Apply a reviewed candidate ID | `Fonts.Apply` |
| Reuse accepted bytes without discovery | `Fonts.Reuse` |
| Observe the displayed PDF and latest attempt | `Renderer.Status` |
| Explicitly recover abandoned work | `RecoverPipeline` |

## Coordinate captured stages directly

For lower-level integrations, read `Stages.Current`, register a new recipe with
`Stages.Begin`, then pass the returned request/revision to `Preparer.Prepare` and
`Renderer.Render`. Carry forward each returned revision. Retain validated artifacts
before calling `Advance`; nil `StageUpdate` fields preserve existing selections.

`CommitGuard` runs under the workspace lock. It may take the settings lock, must
check freshness before invoking the commit callback, and must never reacquire the
workspace lock. Prefer `Workflow` when using live saved settings so these checks
are not omitted. `ErrSuperseded` means older work must not publish.

Failure keeps the last committed PDF. Recovery refuses active leases and never
adopts orphan candidates. Status does not recheck live source files or launch tools.
