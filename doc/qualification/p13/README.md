# P13 qualification — CLI integration and one-shot acceptance

Qualified on 2026-12-09 using the compiled `tyse-hugo` CLI from an unrelated
working directory. All mutable site/theme/design/font/catalog inputs are disposable
copies. Original site/theme inventories and executable/source-font digests are
checked before/after. No Hugo or sibling source was edited and no Git command was
run by the implementation workflow.

## Repeatable executable entry point

Set absolute paths for these inputs, then run from the adapter module:

```text
TYSE_P13_HUGO          qualified Hugo executable
TYSE_P13_SITE          original site, read only and copied by the test
TYSE_P13_OINK          OINK theme, read only and copied by the test
TYSE_P13_TYSE          qualified TySE executable
TYSE_P13_FONTFIND      qualified fontfind executable
TYSE_P13_QPDF          qpdf executable
TYSE_P13_BODY_FONT     Gentium Plus Regular input, copied by the test
TYSE_P13_CODE_FONT     Inconsolata Regular input, copied by the test
TYSE_P13_OUTPUT        optional NEW absolute disposable output directory
```

```sh
go test ./internal/cli -run '^TestRealPDFCLIMilestone$' -count=1 -timeout=480s -v
go test ./internal/cli ./internal/app ./internal/process \
  -run 'Test(PipelineCLI|Workflow|RenderPublicationGuard|Lookup)' -count=1 -timeout=90s
go test -race ./... -count=1 -timeout=240s
go vet ./...
go build -buildvcs=false ./cmd/tyse-hugo
```

The test builds the CLI itself and invokes its real commands. No pre-exported P11
bundle or manually populated accepted-font registry is required. With the optional
output directory it retains base, rebuilt and derived PDFs, their launch/validation
records and a machine-readable command/result report. The output directory must
not already exist. Test site/cache/workspace directories are automatically cleaned
up; the explicit report/PDF directory remains available for review.

The full regression run additionally enables the existing P2–P6, P8, P9, P10,
P11 and P12 opt-ins. The race run omits those opt-ins; their real-tool coverage is
recorded separately. `report.json` distinguishes the full and final checks.

## Evidence and checks

- `cli-report.json`: commands, exit codes, stage identities, tool/source-font
  digests, PDF hashes/page counts, source invariants and ordinary website comparison.
- `integration-tests.txt`: full opt-in regression output, including P6 compatibility.
- `focused-tests.txt`: final P13 executable/settings/guard checks.
- `race-tests.txt`: final deterministic race suite.
- `report.json`: check commands/results, qualification limits and original-file
  inventories, including the original site's Git metadata.
- `chapter-*-launch.json`, `chapter-*-validation.json`: retained render provenance
  for the three successful CLI outputs.

The executable workflow configures the proof/design/tools/catalog, inspects the
resolved base and derived designs, explicitly plans/shows/applies font candidates,
prepares a validated assembly and publishes actual chapter PDFs. A content edit
rebuilds with the same accepted font reference after removing fontfind, the saved
catalog and original font source files from the available inputs.

Controls cover missing/stale Hugo plans, absent accepted fonts, stale assembly,
changed design pins and font requirements, unsupported authored lists, unavailable
validator, child exit 17, timeout 124 and SIGINT 130. A source change during rendering
and settings saves away/back to identical bytes both reject PDF publication.
The prior PDF remains selected with failure status. Text and JSON report consistent
stage IDs; known private environment values are absent from both stdout and stderr.

All 145 ordinary website output files match a direct baseline build. Original
site/theme inputs remain unchanged. The successful chapter PDFs and their ordered
provenance records are reviewable in the disposable output directory; their binary
PDF/font payloads are not checked into the repository.

Absolute diagnostic paths in checked-in reports are normalized to `$P13_WORK`,
`$FIXTURE`, `$TEST_TMP`, `$P7_RUN`, `$QUALIFIED_HUGO`, `$ORIGINAL_SITE`, `$OINK_CACHE`,
`$GO`, `$BODY_FONT` and `$ADAPTER` where applicable. Opaque identifiers and exact byte digests are
preserved. Repeated large `files` inventories are summarized by entry count and
SHA-256 of their normalized, sorted, compact JSON; enclosing artifact digests remain
unchanged. Full raw reports remain in the disposable output directory. These reports
are evidence subsets, not importable prepared projects.

Qualification remains the existing P7/P11 profile: isolated official Hugo 0.170.1,
OINK 1.7.0 and retained P7 TySE/fontfind binaries. Installed Hugo 0.172.0 is unchanged
and outside the gate. qpdf 12.4.3 validates structure/page count; P13 makes no new
visual, glyph coverage or general pagination claim. Unwrapped `pre`, generated
markerless ToC and the exclusion of authored lists remain in force.
