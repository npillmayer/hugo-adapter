# P10 font workflow qualification — 2026-12-09

[Plan section 21](../../OINK-INTEGR-PLAN.md#21-p10-implementation-record--2026-12-09)
records the implementation and refinements. The
[package guide](../../../internal/fontset/README.md) documents the internal API.

## Evidence

- [report.json](report.json): commands, outcomes, qualified tools, font byte
  identities, before/after source inventories and scope.
- [integration-tests.txt](integration-tests.txt): full adapter suite with
  P2–P6 Hugo, P8/P9 and P10 real-tool opt-ins; no skipped tests.
- [font-tests.txt](font-tests.txt): focused P10 run including final strict
  report/YAML/font-format and application-guard checks.
- [race-tests.txt](race-tests.txt): ordinary suite with the race detector.
- [font-workflow.json](font-workflow.json): real HIGH, MODERATE and explicit-path
  plans, ordered reviews/deltas, zero reuse tool calls and TySE consumer outcome.
- [macos-refresh.json](macos-refresh.json): explicit provider refresh, 2,683
  inspected records, catalog byte digest and process identity/outcome. The raw
  host font inventory is not included.
- [p6-report.json](p6-report.json): assembly CLI acceptance rerun.

Every mutable site, design, catalog, font source, candidate and project in the
tests is disposable. The real workflow deletes copied original fonts and changes
the catalog before application. It then removes the catalog, points configured
fontfind at an absent executable, changes proof/content, and reuses the same
accepted set without fontfind calls. Accepted mapping/fonts relocate together and
the real TySE executable produces a PDF using a captured print design. This tests
consumer compatibility; it does not implement preparation/render orchestration or
broaden P7/P9 visual-layout qualification.

The host refresh is separate from collection or acceptance and invokes only
`catalog refresh` and `catalog inspect` for `macos`. Its explicit environment needs
`/usr/sbin` in PATH. fontfind reports `macos-catalog` in JSON. The real MODERATE
control uses `Gentium` as a family prefix; an unavailable exact weight instead
produces no match. These findings corrected initial probes before the passing runs.

Full integration checks passed before the final boundary tests/deadline-context
check were added. Focused P10 checks and the race suite include those final changes.
Vet and the CLI build passed. Before/after inventories confirm 471 original site
files (438 site files and 33 Git metadata files), 1,303 cached OINK files and all
checked tool binaries are unchanged. No Git operation or sibling modification was
performed.

Paths in evidence use `$P10_WORK`, `$TMPDIR`, `$P7_RUN`, `$QUALIFIED_HUGO`, `$GO`,
`$ORIGINAL_SITE`, `$OINK_CACHE` and `$ADAPTER` for readability; source fonts use
`$BODY_FONT` and `$CODE_FONT`. Byte digests and opaque artifact identities are
preserved. These presentation copies are not importable managed artifacts.

## Reproduce

Ordinary tests need no Hugo, fontfind, TySE or site installation:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test ./... -count=1 -timeout=180s
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test -race ./... -count=1 -timeout=180s
GOTOOLCHAIN=local GOWORK=off go vet ./...
GOTOOLCHAIN=local GOWORK=off go build -buildvcs=false -o /tmp/tyse-hugo-p10 ./cmd/tyse-hugo
```

For the real font workflow, provide absolute read-only inputs matching the
digests in the report:

```sh
export TYSE_P10_FONTFIND=/absolute/path/to/qualified/fontfind
export TYSE_P10_TYSE=/absolute/path/to/qualified/tyse
export TYSE_P10_BODY_FONT=/absolute/path/to/GentiumPlus-R.ttf
export TYSE_P10_CODE_FONT=/absolute/path/to/qualified/static/Inconsolata-Regular.ttf
# Optional report path within disposable storage:
export TYSE_P10_REPORT=/tmp/p10-font-workflow.json
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/app -run '^TestRealFontPlanningApplicationAndReuse$' -count=1 -timeout=90s -v
```

The saved-catalog workflow performs no provider refresh or network download.
To separately qualify explicit host refresh on macOS, with `TYSE_P10_FONTFIND`
already set:

```sh
TYSE_P10_REFRESH_MACOS=1 GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/fontset -run '^TestRealMacOSCatalogRefresh$' -count=1 -timeout=90s -v
```

For the full regression run, add the P2–P6/P8 variables in
[P8's evidence guide](../p8/README.md#enable-external-fixture-checks) and P9 variables
in [P9's evidence guide](../p9/README.md#reproduce), plus the P10 variables above
and `TYSE_P10_REFRESH_MACOS=1`. P9's optional output path must be a new disposable
directory. Run `go test ./... -count=1 -timeout=240s -v`. Use the qualified
Hugo 0.170.1, OINK 1.7.0 and retained P7 tools; installed Hugo 0.172.0 remains
outside the gate and no sibling rebuild is implied.
