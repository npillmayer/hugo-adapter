# Inspecting Hugo configuration

Use an adapter `project.Document` and an explicit base environment. Source-only
inspection works without a configured proof and launches no Hugo process.
Full inspection requires a qualified executable and supported local module setup;
see the [configuration profile](../../doc/OINK-INTEGRATION.md#configuration-inspection).

## Inspect before planning

```go
package example

import (
    "context"
    "fmt"

    "github.com/npillmayer/hugo-adapter/internal/hugo"
    "github.com/npillmayer/hugo-adapter/internal/project"
)

func inspect(ctx context.Context, settings string, env []string) (hugo.Report, error) {
    d, err := project.Load(settings)
    if err != nil {
        return hugo.Report{}, err
    }
    snapshot, err := (hugo.Inspector{}).Inspect(ctx, d, env, hugo.Options{})
    if err != nil {
        return hugo.Report{}, err
    }
    report := snapshot.Report()
    if !report.Coverage.CanPlanOverlay {
        return report, fmt.Errorf("inspection cannot support an overlay plan")
    }
    return report, nil
}
```

Use `hugo.Options{SourceOnly: true}` for source-only checks. On an inspection
error, a non-nil snapshot can still provide diagnostics. A successful process or
an observation ID alone does not establish sufficient planning coverage.

`Report()` is for public output. `Evidence()` contains complete private config,
source bytes and logs, which may contain secrets echoed by Hugo. `Retain` stores
an immutable observation. `CheckFreshness` rechecks observed configuration inputs
without launching Hugo; it does not upgrade coverage or verify page content.

`DecodeConfig` retains unknown JSON fields. `DecodeMounts` reads consecutive JSON
objects, preserving owners/order. Do not reconstruct full overlay mount options
from that abbreviated stream; use inspected effective project mounts.

For normal builds, use [app.Assembler](../app/README.md). The lower-level `Build`
requires a verified command, exclusive destination and exact expected effective
configuration; it does not invent an invocation from site files.
