# Reviewing and applying Hugo overlays

Save adapter settings and prepare the external resource-cache config before
planning. The site, integration package and qualified Hugo context must be
available. Planning and application leave original site files unchanged.

## Create a reviewable candidate

```go
package example

import (
    "context"

    "github.com/npillmayer/hugo-adapter/internal/hugo"
    "github.com/npillmayer/hugo-adapter/internal/plan"
)

func candidate(ctx context.Context, settings string, env []string) (*plan.Plan, error) {
    return (plan.Service{}).Create(ctx, settings, env, hugo.Options{})
}
```

Present `Changes`, `Checks`, `Diagnostics` and the returned full plan ID for review.
Create retains candidate bytes and probes them; it does not apply the overlay.
A returned plan can contain blocked evidence alongside an error. Accept only a
verified plan that the author has chosen explicitly.

After review, use `Service.Apply(ctx, settings, env, id)` with that exact ID.
Application rechecks inputs and atomically selects the plan. `Service.Read`
returns retained review/application state without asserting external freshness.
`MatchesDesired` compares saved intent/environment only.

## Use an applied plan

Normal callers should use [app.Assembler](../app/README.md). For custom coordination,
`WithCurrent` checks an explicit verified ID, or the active plan when ID is empty,
and holds workspace/settings locks through its callback. Write only through the
supplied transaction; never reacquire either lock. Reusing the observation later
requires `Current.CheckFresh` under the same lock order before positive selection.

Handle `ErrBlocked` by resolving diagnostics and creating a new plan. Handle
`ErrStale` by re-planning/reviewing rather than applying cached candidate bytes.
An application failure preserves the previous active plan. See the
[CLI workflow](../../doc/PIPELINE-CLI.md) for commands and required setup.
