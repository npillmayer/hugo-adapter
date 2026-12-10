# Checking font planning, application and reuse

Provide read-only inputs matching [report.json](report.json) and run the real
saved-catalog workflow:

```sh
export TYSE_P10_FONTFIND=/absolute/path/to/qualified/fontfind
export TYSE_P10_TYSE=/absolute/path/to/qualified/tyse
export TYSE_P10_BODY_FONT=/absolute/path/to/GentiumPlus-R.ttf
export TYSE_P10_CODE_FONT=/absolute/path/to/static/Inconsolata-Regular.ttf
# Optional report in disposable storage:
export TYSE_P10_REPORT=/tmp/new-font-workflow.json
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/app -run '^TestRealFontPlanningApplicationAndReuse$' -count=1 -timeout=90s -v
```

Check HIGH, MODERATE and explicit-path candidates, exact application after copied
source changes, and reuse after catalog/source removal with fontfind unavailable.
The report should show unchanged accepted mapping and zero discovery calls during
reuse. The `Gentium` family-prefix control supplies MODERATE confidence; an
unavailable exact weight is a no-match control.

## Explicit macOS refresh

With `TYSE_P10_FONTFIND` set, opt in separately:

```sh
TYSE_P10_REFRESH_MACOS=1 GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/fontset -run '^TestRealMacOSCatalogRefresh$' -count=1 -timeout=90s -v
```

Refresh needs macOS and `/usr/sbin` in the child PATH. Inspect provider identity,
process outcome and new catalog digest; refresh must not accept a font set or
overwrite the author's saved catalog. The wire report names the provider
`macos-catalog`, while adapter settings use `macos`.

Use [font-workflow.json](font-workflow.json) and [macos-refresh.json](macos-refresh.json)
as reference output shapes, preserving their bytes. They are evidence subsets,
not importable artifacts or host catalogs. See [API usage](../../../internal/fontset/README.md)
and the [qualification index](../README.md) for ordinary/full-suite checks.
