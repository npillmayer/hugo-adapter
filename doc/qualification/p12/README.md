# Checking PDF validation and publication

Set the [portable-project inputs](../p11/README.md), including real qpdf, plus a
disposable publication-report filename:

```sh
export TYSE_P12_REPORT=/tmp/new-publication-report.json
go test ./internal/app -run '^TestRealPDF(Publication|Validator)$' -count=1 -timeout=180s -v
go test ./internal/app -run '^TestRender' -count=1 -timeout=180s -v
```

`TYSE_P11_QPDF` alone enables parser controls. Full publication also needs the
Hugo/site/theme, TySE/fontfind and body/code-font variables from that guide.
Use exact qualified binary identities; the test does not rebuild siblings or
require a pre-exported bundle.

Inspect base/derived/control publication provenance and the deliberate tiny-frame
pagination failure. The failure must retain valid prepared input and the previous
PDF while marking the latest request failed. Concurrency controls must leave a
successful older candidate retained but unselected after newer work completes.

Parser controls include a valid one-page PDF, malformed bytes with signature/EOF,
a truncated PDF and a zero-page PDF. Strict qpdf exit 0 and positive page count are
required; prefix checks alone are insufficient. These tests do not establish
visual correctness or general content fitting.

Use [publication-report.json](publication-report.json) and [report.json](report.json)
for output shape, tool identities and expected checks. Private logs are evidence
subsets, not importable projects. `TYSE_P11_OUTPUT` controls a separate preparation
export; publication uses its report filename. Keep all mutable inputs/disposable
outputs separate from original sources and retained evidence. See
[render usage](../../../internal/render/README.md) and [ordinary checks](../README.md).
