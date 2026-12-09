# P8 foundation qualification — 2026-12-09

P8's implementation and limits are recorded in
[plan section 19](../../OINK-INTEGR-PLAN.md#19-p8-implementation-record--2026-12-09).
The new internal contracts and state transitions pass ordinary/race tests,
the existing real-Hugo P2–P6 controls, and an opt-in real fontfind/TySE digest
handoff. No new PDF workflow or preview command is implemented here.

## Evidence

- [report.json](report.json): commands, tool digests and before/after inventories.
- [integration-tests.txt](integration-tests.txt): all unit and enabled integration
  tests, including the independent SHA-256/collector/consumer agreement.
- [race-tests.txt](race-tests.txt): ordinary suite under the race detector.
- [p6-report.json](p6-report.json): the existing disposable CLI milestone rerun.

`$P8_WORK` denotes disposable storage from this check; `$P7_RUN` denotes the
retained tools qualified in P7. The original 438-file site, 1,303-file cached
theme and all inventoried executables are unchanged. The P7 TySE executable
was built with its documented temporary modfile; no sibling file was edited
in P8. The PDF made by the digest-handoff test is a temporary consumer control,
not an additional visual qualification or production PDF.

## Reproduce ordinary checks

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test ./... -count=1 -timeout=120s
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test -race ./... -count=1 -timeout=120s
GOTOOLCHAIN=local GOWORK=off go vet ./...
GOTOOLCHAIN=local GOWORK=off go build -buildvcs=false -o /tmp/tyse-hugo-p8 ./cmd/tyse-hugo
```

These need no Hugo, fontfind, TySE or site installation. Processes and workspace
fixtures use temporary directories. The recorded toolchain is Go 1.27.4 on
Darwin/arm64; the adapter module's minimum Go version remains 1.25.

## Enable external fixture checks

Use the isolated official Hugo 0.170.1 qualified in P7; installed 0.172.0 is
still outside the adapter's version gate. Set `TYSE_P2_HUGO` through
`TYSE_P6_HUGO` to that absolute executable path, and `TYSE_P2_OINK` through
`TYSE_P6_OINK` to the cached OINK 1.7.0 directory. Set `TYSE_P3_SITE` through
`TYSE_P6_SITE` to the read-only original `tyse-docs` source and
`TYSE_P2_SITE_CONFIG` to its `hugo.yaml`. Tests copy these inputs before invoking
Hugo. `TYSE_P6_REPORT` may name a JSON file in disposable storage.

For `TestRealDigestHandoff`, supply absolute read-only inputs:

```sh
export TYSE_P8_FONT=/absolute/path/to/opentype/testdata/fonts/GentiumPlus-R.ttf
export TYSE_P8_FONTFIND=/absolute/path/to/qualified/fontfind
export TYSE_P8_TYSE=/absolute/path/to/qualified/tyse
export TYSE_P8_TEMPLATE=/absolute/path/to/qualified/pages.html
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./... -count=1 -timeout=240s -v
```

The handoff copies the source font/template, collects to a temporary directory,
builds the descriptor using the new Go contract, removes the temporary source
font, relocates the package and invokes TySE. It compares independent standard
SHA-256, adapter inventory and the fontfind filename; consumer success verifies
that the unchanged TySE v1 reader accepts those digests. Nothing is downloaded,
and the original font/template are not changed.
