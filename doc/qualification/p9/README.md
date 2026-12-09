# P9 print-design qualification — 2026-12-09

[Plan section 20](../../OINK-INTEGR-PLAN.md#20-p9-implementation-record--2026-12-09)
records the implementation. The [design format](../../../print-designs/README.md)
defines inheritance, pins, replacement, CSS order, capture and consumer limits.

## Evidence

- [report.json](report.json): commands, tool identities, source/font identities,
  before/after inventories and the qualification scope.
- [integration-tests.txt](integration-tests.txt): the full adapter suite with
  P2–P6 Hugo, P8 digest and P9 rendering opt-ins enabled; no test skipped.
- [race-tests.txt](race-tests.txt): the ordinary suite with the race detector.
- [p6-report.json](p6-report.json): assembly CLI acceptance rerun.
- [renders.json](renders.json): eight render controls, page counts/boxes and
  PDF/captured-design digests. Relocation reproduces the base chapter PDF bytes.
- [base evidence](base-chapter-resolved.json) and
  [derived evidence](derived-chapter-resolved.json): effective settings,
  provenance, ordered sheets, requirements identity and captured byte inventories.
- [base chapter page](base-chapter-2.png),
  [derived chapter page](derived-chapter-2.png) and
  [remaining page controls](controls.png): Poppler raster proofs inspected for
  text, listing alignment, cascade colors, background and article starts.

The chapter input is the unchanged P7 prepared HTML. Each executable test builds
its own disposable project; that helper does not implement P11 preparation or
P12 rendering/publication. The definition roots, source font copies and saved
catalog are removed before the main render controls. A separate fontfind collect
from content-addressed, captured local-path requirements succeeds after source
deletion and yields the same font mapping. All PDFs pass qpdf checks. A decoded
four-glyph page asserts red/blue/green/red, testing actual cascade results.

The chapter's two A5 pages are intentional: the agreed first-article page break
leaves the contents on page 1 and starts chapter 2 on page 2. The A5 page is
approximately 419.528 × 595.276 pt. The six-line listing remains unwrapped.

`$P9_WORK` denotes disposable evidence storage; `$P7_RUN` denotes the retained
P7 tools. PDFs remain in disposable storage, not checked into this source tree.
Rasters shown here are from byte-identical PDFs compared with the final full-suite
run. The original site inventory includes 438 site files and 33 Git metadata
files; all 471 are unchanged, as are 1,303 cached theme files and tool binaries.
The report explains an initial inventory-wrapper filter mismatch, corrected by
comparing the same file set. No source changes resulted from that check.

## Reproduce

Ordinary tests require no Hugo, fontfind, TySE or site installation:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test ./... -count=1 -timeout=120s
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test -race ./... -count=1 -timeout=120s
GOTOOLCHAIN=local GOWORK=off go vet ./...
GOTOOLCHAIN=local GOWORK=off go build -buildvcs=false -o /tmp/tyse-hugo-p9 ./cmd/tyse-hugo
```

For `TestRealDesignRendering`, set these absolute read-only inputs:

```sh
export TYSE_P9_TYSE=/absolute/path/to/qualified/tyse
export TYSE_P9_FONTFIND=/absolute/path/to/qualified/fontfind
export TYSE_P9_BODY_FONT=/absolute/path/to/GentiumPlus-R.ttf
export TYSE_P9_CODE_FONT=/absolute/path/to/qualified/static/Inconsolata-Regular.ttf
export TYSE_P9_QPDF=/absolute/path/to/qpdf
# Optional: must name a new directory within disposable storage.
export TYSE_P9_OUTPUT=/tmp/new-p9-evidence-directory
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/printdesign -run TestRealDesignRendering -count=1 -timeout=180s -v
```

Use the exact font digests in the report. The test copies fonts into a controlled
saved catalog and uses the actual supplied base requirements; it performs no
download or catalog refresh. P10's acceptance policy remains separate.

To enable the full regression run, add the P2–P6 and P8 variables documented in
[P8's evidence guide](../p8/README.md#enable-external-fixture-checks), then run
`go test ./... -count=1 -timeout=240s -v`. The qualified tool context is unchanged:
isolated official Hugo 0.170.1, OINK 1.7.0, Go 1.27.4 and the P7 fontfind/TySE
binaries. P7's temporary-modfile qualification still applies to that TySE binary;
this test does not update or rebuild sibling modules implicitly.
