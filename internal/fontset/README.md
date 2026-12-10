# Planning and reusing fonts

Use `Service.Plan` to capture a candidate, `ReadPlan` to review it and `Apply` to
accept that exact reference. Acceptance belongs to a publication/design-name pair,
independently of the current proof. Normal builds use `Reuse`.

## Plan, review and apply

For authors, the CLI workflow is:

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan
tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan show CANDIDATE_ID
tyse-hugo --adapter-config /scratch/adapter.yaml fonts apply CANDIDATE_ID
```

Use the full returned candidate ID. Planning does not change accepted fonts;
application does not rediscover. At the Go boundary, `Options` requires a captured
design reference, target, `HighOrModerate` policy, resolved fontfind tool and any
saved catalogs needed by `find` requirements. Each `Catalog` supplies exactly one
of absolute `Path` or a retained refresh `Snapshot`.

HIGH/MODERATE matches require explicit application; LOW/unknown/no-match results
fail. Explicit paths have no confidence score and still require apply. The supported
font profile is static, single-face monochrome TrueType; collection success alone
is not glyph-coverage or renderer compatibility proof.

## Reuse without discovery

```go
package example

import (
    "github.com/npillmayer/hugo-adapter/internal/fontset"
    "github.com/npillmayer/hugo-adapter/internal/workspace"
)

func reuse(store *workspace.Store, design workspace.ArtifactRef) (*fontset.Accepted, error) {
    return (fontset.Service{Store: store}).Reuse(
        fontset.Target{Publication: "book", Design: "book-a5"},
        design, fontset.HighOrModerate,
    )
}
```

Reuse verifies effective requirements, policy and the complete accepted mapping,
including unused fallbacks/rules. It takes no tool/catalog input. Compatible
content/proof/spacing changes reuse the same bytes. Handle `ErrNotAccepted` or
`ErrOutdated` through explicit plan/review/apply; missing/corrupt bytes must not
trigger substitution. `Accepted.Files()` and `Review()` return copies.

## Re-evaluate deliberately

Run `fonts plan` again to compare a new candidate against the accepted set.
`fonts plan --refresh-catalog macos` explicitly refreshes one configured provider
for that plan. The API equivalent is `Service.Refresh`, then passing its reference
as a catalog snapshot. Refresh never overwrites author catalogs or accepts fonts.

Saved `fontconfig` and `macos` catalogs must reference absolute local font sources.
The macOS refresh environment needs `/usr/sbin` in PATH. Remote downloads,
implicit cache lookup, FontTools conversion and pruning are not enabled.
Use [app.Fonts](../app/README.md) for saved-settings and commit-guard orchestration.
