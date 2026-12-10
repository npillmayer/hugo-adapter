# Checking portable prepared projects

Use `TestRealPortablePreparation` for real Markdown/Hugo input, accepted fonts,
source deletion and relocated consumer rendering. Preparation itself must launch
no tools. Supply absolute read-only inputs:

```sh
export TYSE_P5_HUGO=/absolute/path/to/qualified/hugo-0.170.1
export TYSE_P5_SITE=/absolute/path/to/original/tyse-docs
export TYSE_P5_OINK=/absolute/path/to/cached/oink-v1.7.0
export TYSE_P11_FONTFIND=/absolute/path/to/qualified/fontfind
export TYSE_P11_TYSE=/absolute/path/to/qualified/tyse
export TYSE_P11_BODY_FONT=/absolute/path/to/GentiumPlus-R.ttf
export TYSE_P11_CODE_FONT=/absolute/path/to/static/Inconsolata-Regular.ttf
export TYSE_P11_QPDF=/absolute/path/to/qpdf
# Optional; this directory must not already exist.
export TYSE_P11_OUTPUT=/tmp/new-preparation-evidence
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/app -run '^TestRealPortablePreparation$' -count=1 -timeout=180s -v
```

Match tool/font identities in [report.json](report.json). With an output directory,
inspect complete portable projects under `bundles/`. Check original-source/cache/
workspace deletion, exact relocation bytes, unused fallback/rule preservation,
markerless ToC membership and qpdf results. Base/derived chapter and two-member
control fixtures expect 2, 2 and 3 pages; that is not a production page-count rule.

The checked-in [base descriptor](chapter-base/descriptor.json),
[derived descriptor](chapter-derived/descriptor.json) and
[control descriptor](control-base/descriptor.json) are evidence subsets without
font binaries/catalog payloads. Do not try to import them as complete projects.
Use [preparation usage](../../../internal/preparation/README.md) for the actual API.

## Diagnose authored-list rejection

The supported producer rejects authored lists. To investigate downstream behavior
without widening production admission, use a complete exported control bundle:

```sh
python3 doc/qualification/p11/probe-lists.py \
  /tmp/new-preparation-evidence/bundles/control-base \
  /absolute/path/to/qualified/tyse /tmp/new-list-probes
```

The destination must be new and disposable. The probe copies the bundle,
substitutes [diagnostic HTML](list-failure.html) and updates its HTML inventory
entry for controlled reductions. These projects deliberately bypass producer
admission and must not be published. Compare [list-probes.json](list-probes.json)
for expected diagnostics; the visible-list control fails with the recorded binary
while the markerless ToC control succeeds. This does not assign a root cause to
any sibling module. Keep source bundles and retained evidence unchanged.
