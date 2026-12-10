# Running CLI end-to-end acceptance

Use `TestRealPDFCLIMilestone` to build the executable and drive real commands from
an unrelated working directory. Supply absolute read-only inputs; the test copies
site/theme/design/font/catalog data before mutation:

```text
TYSE_P13_HUGO          qualified Hugo executable
TYSE_P13_SITE          original site, read only and copied by the test
TYSE_P13_OINK          OINK theme, read only and copied by the test
TYSE_P13_TYSE          qualified TySE executable
TYSE_P13_FONTFIND      qualified fontfind executable
TYSE_P13_QPDF          qpdf executable
TYSE_P13_BODY_FONT     Gentium Plus Regular input
TYSE_P13_CODE_FONT     static Inconsolata Regular input
TYSE_P13_OUTPUT        optional NEW absolute disposable output directory
```

```sh
go test ./internal/cli -run '^TestRealPDFCLIMilestone$' -count=1 -timeout=480s -v
go test ./internal/cli ./internal/app ./internal/process \
  -run 'Test(PipelineCLI|Workflow|RenderPublicationGuard|Lookup)' -count=1 -timeout=90s
```

No manually accepted fonts or pre-exported projects are required. The executable
configures intent/tools, plans/applies overlays and fonts, then prepares/builds.
With an output directory, inspect base/rebuilt/derived PDFs, launch/validation
records and the command/result report. Test sources/workspaces are cleaned up;
explicit evidence output remains available for review.

## Check success and rejection paths

Confirm rebuild reuse after removing copied source fonts, catalogs and fontfind.
Check missing/stale plans, absent accepted fonts, stale assembly/design pins,
requirements changes, authored-list rejection and unavailable validator. Child
exit, timeout, cancellation, source edits during render and settings saves away/
back must fail without replacing the prior PDF. Text/JSON stage IDs must agree,
and known private values must not appear in stdout/stderr.

Compare ordinary website output against the direct baseline and verify original
site/theme/tool/font inventories. qpdf validates structure/page count; inspect
layout separately. Use the [preview opt-in](../p14/README.md) for separate-process
serving and browser checks.

[cli-report.json](cli-report.json) and [report.json](report.json) identify exact
inputs and reference output shapes. Presentation copies normalize paths and
summarize repeated inventories; opaque identities/digests remain exact. They are
not complete importable projects. Preserve raw evidence and use fresh output
locations. See the [index](../README.md) for all fixture variables and ordinary checks.
