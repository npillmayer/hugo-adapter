# Running qualification checks

This directory holds immutable measurements, regression inputs and reproduction
guides. Product behavior is described in the [architecture](../OINK-INTEGRATION.md);
the [delivery status and open work](../OINK-INTEGR-PLAN.md) tracks remaining scope.
The numbered directory names and `TYSE_P…` environment variables are stable fixture
identifiers, not outstanding implementation phases. Reports describe their exact
recorded tools and inputs; they do not automatically qualify a different build.

## Choose inputs and acceptance checks

Use the exact tool/font identities in each topic report. The supported fixture
context is listed in [delivery status](../OINK-INTEGR-PLAN.md#qualified-context);
a fresh sibling build needs renewed qualification. Verify the TySE dependency
graph before rebuilding and review any explicitly permitted disposable modfile.

Use the complete CLI test for normal author commands, package fixtures for boundary
checks and raster/browser review for visible layout. Structural PDF validation
does not certify glyph coverage, fitting, accessibility or native viewer display.
Native desktop PDF visual acceptance remains open; follow the
[preview checks](p14/README.md) to address it.

## Choose a fixture

| Subject | Guide or record | Main executable check |
| --- | --- | --- |
| Hugo effective configuration, mounts and negative decoder fixtures | [Hugo protocol fixtures](p0/README.md) | `TestRealHugoInspection` |
| External OINK outputs and normalization | [Package guide](../../integration/oink/README.md) | `TestRealOINKAssembly` |
| Verified overlay planning/application | [Architecture](../OINK-INTEGRATION.md) | `TestRealPlanApplyLifecycle` and its conflict/staleness controls |
| Assembly, resources and promotion | [Architecture](../OINK-INTEGRATION.md) | `TestRealChapterAndControlAssemblies`, `TestRealPublishedResourceClosure` |
| Assembly CLI | [CLI report](p6/report.json) | `TestRealCLIMilestone` |
| DOM and unsupported-content diagnostics | [Diagnostic inputs](p7/README.md) | Standalone negative-control probe |
| Whitespace, ToC and downstream layout | [Chapter rendering profile](p7-pre/README.md) | Standalone chapter probe |
| Shared byte digests and consumer handoff | [Digest handoff](p8/README.md) | `TestRealDigestHandoff` |
| Base/derived design capture and relocation | [Print designs](p9/README.md) | `TestRealDesignRendering` |
| Font planning, acceptance and reuse | [Font workflow](p10/README.md) | `TestRealFontPlanningApplicationAndReuse`, `TestRealMacOSCatalogRefresh` |
| Portable projects and admission limits | [Prepared projects](p11/README.md) | `TestRealPortablePreparation` |
| PDF validation and atomic publication | [Publication](p12/README.md) | `TestRealPDFPublication`, `TestRealPDFValidator` |
| One-shot CLI and unchanged website controls | [CLI acceptance](p13/README.md) | `TestRealPDFCLIMilestone` |
| Committed PDF serving and status | [Browser preview](p14/README.md) | Same CLI test with `TYSE_P14_PREVIEW=1`, plus HTTP/state tests |

## Ordinary checks

With dependencies already available locally:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test ./... -count=1 -timeout=240s
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test -race ./... -count=1 -timeout=240s
GOTOOLCHAIN=local GOWORK=off go vet ./...
GOTOOLCHAIN=local GOWORK=off go build -buildvcs=false -o /tmp/tyse-hugo-check ./cmd/tyse-hugo
```

These checks need no installed Hugo, fontfind, TySE or site. Real-tool tests skip
unless their explicit variables are set. Preview/process tests need loopback
listener permission; they use ephemeral local ports, not external network services.

## Enable external fixture checks

Use absolute read-only inputs. Tests copy site/theme/font inputs before mutation,
use private destinations/caches, and retain reports only in explicitly selected
disposable locations. Do not point optional outputs at existing directories or
original source trees. Never treat a skipped opt-in test as a passing qualification.

| Fixture | Required variables |
| --- | --- |
| Hugo inspection | `TYSE_P2_HUGO`, `TYSE_P2_OINK`; optional `TYSE_P2_SITE_CONFIG` for the starter `hugo.yaml` |
| OINK assembly | `TYSE_P3_HUGO`, `TYSE_P3_SITE`, `TYSE_P3_OINK` |
| Overlay planner | `TYSE_P4_HUGO`, `TYSE_P4_SITE`, `TYSE_P4_OINK` |
| Assembly application | `TYSE_P5_HUGO`, `TYSE_P5_SITE`, `TYSE_P5_OINK` |
| Assembly CLI | `TYSE_P6_HUGO`, `TYSE_P6_SITE`, `TYSE_P6_OINK`; optional `TYSE_P6_REPORT` |
| Downstream checks | Variables in each linked topic guide above |

For a full real-tool run, combine all topic variables, use fresh optional output
directories, enable the explicit macOS refresh control only on macOS, and run
`go test ./... -count=1 -timeout=480s -v`. Inspect skips and tool identities in
addition to the exit code. The compiled CLI test with preview enabled is the
smallest complete user-workflow check; other fixtures add boundary coverage.

Raw reports, JSON/HTML/CSS inputs, logs and rasters stay unchanged so their hashes
and regression uses remain meaningful. Path placeholders in presentation copies
are documented by each guide. These subsets omit font binaries, complete copied
sites and most PDFs, and are not importable prepared projects. Reproduction writes
new evidence; it does not overwrite these records. Changes to package metadata
can legitimately produce different plan/artifact IDs without changing layout.
