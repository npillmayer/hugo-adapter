# Checking shared digests and consumer handoff

Use `TestRealDigestHandoff` to compare independent ordinary SHA-256, adapter
inventory and fontfind filenames, then consume a relocated project with TySE.
Provide absolute read-only inputs matching [report.json](report.json):

```sh
export TYSE_P8_FONT=/absolute/path/to/opentype/testdata/fonts/GentiumPlus-R.ttf
export TYSE_P8_FONTFIND=/absolute/path/to/qualified/fontfind
export TYSE_P8_TYSE=/absolute/path/to/qualified/tyse
export TYSE_P8_TEMPLATE=/absolute/path/to/qualified/pages.html
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/pipeline -run '^TestRealDigestHandoff$' -count=1 -timeout=120s -v
```

The test copies fonts/template, collects into temporary storage, builds the
consumer descriptor, removes copied source fonts and relocates before rendering.
It performs no download and does not change originals. This synthetic PDF checks
handoff compatibility, not chapter layout or browser display.

Inspect [integration-tests.txt](integration-tests.txt) for expected checks and use
[report.json](report.json) for tool identities. `$P8_WORK`/`$P7_RUN` are evidence
path placeholders. Do not use the report as a portable project or overwrite it
with new runs. See the [index](../README.md) for ordinary and full-suite commands.
