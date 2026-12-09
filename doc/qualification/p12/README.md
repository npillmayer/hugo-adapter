# P12 qualification — one-shot rendering and PDF publication

Qualified on 2026-12-09 using disposable copies. The original `tyse-docs` site,
cached OINK theme, Hugo installation and sibling sources were not edited.
No Git commands were run.

The full regression run enables every P2–P6, P8, P9, P10, P11 and P12 real-tool
fixture. Final focused checks exercise the completed P12 implementation, validator
settings/redaction and strengthened overlap assertions; race tests exercise the
non-opt-in suite. Vet and CLI build are also recorded. See `report.json` for exact
commands, exit results, tools, source inventories and qualification limits.

## Evidence

- `publication-report.json`: real base/derived/control publication provenance,
  page counts, validator invocations and the actual pagination-failure status.
- `integration-tests.txt`: full opt-in regression output.
- `focused-tests.txt`: final P12/settings/redaction checks, including actual TySE
  publication and qpdf parser controls.
- `race-tests.txt`: final race checks; real-tool fixtures have their own opt-in run.
- `report.json`: combined check results and unchanged-input evidence.
- `qpdf-help.txt`: installed version, `--check`, `--show-npages` and exit-status help
  used to define the structural validation policy.

Successful real cases publish 2, 2 and 3 pages and match direct qualified renders
byte-for-byte. The tiny-frame control fails in actual TySE at span 1; valid prepared
input remains selected, the previous PDF remains displayed, and status does not
label it as the latest source. P11 source-removal/relocation checks also pass.

The parser controls use a structurally valid synthetic one-page PDF, a malformed
PDF carrying both signature and EOF markers, a truncated PDF, and a valid zero-page
PDF. This distinguishes structural/page-count validation from filename or prefix
checks. Deterministic concurrency tests explicitly inspect an older successful
candidate: it is retained and unselected after a newer attempt has completed.

Absolute diagnostic paths are normalized to `$P12_WORK`, `$TEST_TMP`, `$P7_RUN`,
`$QUALIFIED_HUGO`, `$ORIGINAL_SITE`, `$OINK_CACHE`, `$GO` and `$ADAPTER` where
applicable. Opaque identifiers/digests are preserved. These files are a diagnostic
subset, not an importable prepared project. PDFs, font payloads, copied sites,
catalogs and binaries remain disposable and are not checked into the repository.

## Reproduction

Use the existing P5 and P11 inputs documented in
[the P11 qualification record](../p11/README.md):

```text
TYSE_P5_HUGO          qualified Hugo executable
TYSE_P5_SITE          original site, read only and copied by the test
TYSE_P5_OINK          cached OINK theme, read only and copied by the test
TYSE_P11_FONTFIND     qualified fontfind executable
TYSE_P11_TYSE         qualified TySE executable
TYSE_P11_BODY_FONT    Gentium Plus Regular input, copied by the test
TYSE_P11_CODE_FONT    Inconsolata Regular input, copied by the test
TYSE_P11_QPDF         qpdf executable (qualified: 12.4.3)
TYSE_P12_REPORT       absolute disposable report filename
```

Run from the adapter module with its normal Go module environment:

```sh
go test ./internal/app -run '^TestRealPDF(Publication|Validator)$' -count=1 -timeout=180s -v
go test ./internal/app -run '^TestRender' -count=1 -timeout=180s -v
go test -race ./... -count=1 -timeout=240s
go vet ./...
go build -buildvcs=false ./cmd/tyse-hugo
```

The production-render test shares the P11 disposable setup but calls the P12
application API. It does not depend on an already-existing exported bundle.
`TYSE_P11_OUTPUT` remains the separate P11 export option; P12 uses only its report
filename. No original site overlay/configuration change is needed.

Qualification remains limited to the recorded P7/P11 toolchain and profile.
Installed Hugo 0.172.0 is outside the current gate; the isolated official 0.170.1
binary is used. Retained P7 TySE/fontfind binaries are used without rebuilding
siblings. Authored lists remain excluded from prepared-project admission. qpdf
validation establishes structural integrity and positive page count, not visual
correctness or a general guarantee of pagination success.
