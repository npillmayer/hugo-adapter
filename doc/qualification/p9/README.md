# Checking print-design rendering

Use `TestRealDesignRendering` to exercise base/derived CSS order, pinned capture,
source-independent materialization and real consumer output. Supply read-only
fonts/tools matching [report.json](report.json):

```sh
export TYSE_P9_TYSE=/absolute/path/to/qualified/tyse
export TYSE_P9_FONTFIND=/absolute/path/to/qualified/fontfind
export TYSE_P9_BODY_FONT=/absolute/path/to/GentiumPlus-R.ttf
export TYSE_P9_CODE_FONT=/absolute/path/to/static/Inconsolata-Regular.ttf
export TYSE_P9_QPDF=/absolute/path/to/qpdf
# Optional; this directory must not already exist.
export TYSE_P9_OUTPUT=/tmp/new-design-evidence
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/printdesign -run '^TestRealDesignRendering$' -count=1 -timeout=180s -v
```

The test uses copied controlled catalogs/fonts and performs no download or refresh.
It removes copied definition/font/catalog sources before render controls. Use the
[font workflow check](../p10/README.md) to test acceptance separately.

Inspect `renders.json` in retained output for page counts, boxes and byte identities.
Compare the [base chapter](base-chapter-2.png), [derived chapter](derived-chapter-2.png)
and [other controls](controls.png) for listing alignment, cascade colors, page
background and article starts. Two A5 chapter pages are intentional: contents,
then chapter, due to the first-article page break. Do not impose that page count
on arbitrary production input.

Use [resolved base](base-chapter-resolved.json) and
[resolved derived](derived-chapter-resolved.json) evidence to inspect inheritance
and style order. Keep new reports separate and match exact tool/font identities;
a newly built sibling binary requires renewed qualification. See the
[design authoring guide](../../../print-designs/README.md) and [check index](../README.md).
