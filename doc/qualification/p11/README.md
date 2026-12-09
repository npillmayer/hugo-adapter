# P11 prepared-project qualification — 2026-12-09

[Plan section 22](../../OINK-INTEGR-PLAN.md#22-p11-implementation-record--2026-12-09)
records the implementation and list-profile refinement. The
[package guide](../../../internal/preparation/README.md) defines the internal API.

## Evidence

- [report.json](report.json): commands, final outcomes, tool/font identities,
  before/after source inventories and qualification scope.
- [integration-tests.txt](integration-tests.txt): full adapter suite with
  P2–P6, P8, P9, P10 and P11 real-tool opt-ins; no skips.
- [focused-tests.txt](focused-tests.txt): final P11/P9 real consumer checks and
  strict portable design/encoding/invocation validation tests.
- [race-tests.txt](race-tests.txt): final ordinary suite with the race detector.
- [p6-report.json](p6-report.json): assembly CLI acceptance rerun.
- [renders.json](renders.json): page counts, file counts, descriptor/PDF digests,
  source deletion, zero preparation tool calls and byte-identical relocation.
- [base chapter descriptor](chapter-base/descriptor.json),
  [derived chapter descriptor](chapter-derived/descriptor.json) and
  [two-member control descriptor](control-base/descriptor.json): exact consumer
  wire shapes and inventories. Each folder also contains prepared HTML, original
  manifest, mapping, preparation evidence and resolved-design evidence.
- [list-probes.json](list-probes.json) and [list-failure.html](list-failure.html):
  the initial visible-list failure and four disposable reductions. The HTML is
  diagnostic input from before the final admission restriction; P11 now rejects it.

Every mutable site, design, catalog, font, assembly and export is disposable. The
positive tests start with real Markdown/Hugo assemblies, including chapter 2 and
a copied-site control member numbered 9. They prepare against accepted P10 sets
with an unused fallback/rule, then delete all copied sources, caches and the
adapter workspace before validating/rendering relocated bundles. qpdf validates
all PDFs; page counts are 2, 2 and 3. Each relocated PDF matches its first render
byte for byte. Preparation itself invokes no external tool.

The generated markerless ToC remains structurally unchanged, including its
two-entry control. A separate authored list with visible markers caused the
retained TySE executable's `pagination incomplete at span 3: outcome 2` failure.
Only removing that list fixed the control; removing its pre block or ToC did not.
The producer now fails authored-list admission instead of altering the assembly.
This evidence does not identify a root cause in a particular sibling module.

Final vet/build pass; an intermediate vet run identified two unkeyed literals
after moving the shared assembly schema, which were changed to keyed literals.
The full regression preceded the final portable reconstruction/encoding/invocation
checks; final focused consumer checks and the race suite include those changes.
Inventories were repeated after the final checks: 471 original site files
(including 33 Git metadata files), 1,303 cached OINK files and checked tool bytes
remain unchanged. No Git operation or sibling edit was performed.

Paths in reports/logs use `$P11_WORK`, `$TMPDIR`, `$P7_RUN`, `$QUALIFIED_HUGO`,
`$GO`, `$ORIGINAL_SITE`, `$OINK_CACHE` and `$ADAPTER`. Descriptor and project-file
evidence retains original bytes/digests. This is a presentation subset, not a
complete importable project: font binaries, catalog payloads and PDFs remain in
disposable evidence storage. Visible layout retains the P7/P9 qualification;
these checks do not promise arbitrary content pagination or PDF accessibility.

## Reproduce the producer checks

Ordinary tests require no Hugo, fontfind, TySE or site installation:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test ./... -count=1 -timeout=180s
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off go test -race ./... -count=1 -timeout=180s
GOTOOLCHAIN=local GOWORK=off go vet ./...
GOTOOLCHAIN=local GOWORK=off go build -buildvcs=false -o /tmp/tyse-hugo-p11 ./cmd/tyse-hugo
```

For `TestRealPortablePreparation`, set absolute read-only inputs:

```sh
export TYSE_P5_HUGO=/absolute/path/to/qualified/hugo-0.170.1
export TYSE_P5_SITE=/absolute/path/to/original/tyse-docs
export TYSE_P5_OINK=/absolute/path/to/cached/oink-v1.7.0
export TYSE_P11_FONTFIND=/absolute/path/to/qualified/fontfind
export TYSE_P11_TYSE=/absolute/path/to/qualified/tyse
export TYSE_P11_BODY_FONT=/absolute/path/to/GentiumPlus-R.ttf
export TYSE_P11_CODE_FONT=/absolute/path/to/qualified/static/Inconsolata-Regular.ttf
export TYSE_P11_QPDF=/absolute/path/to/qpdf
# Optional: must be a new directory in disposable storage.
export TYSE_P11_OUTPUT=/tmp/new-p11-evidence
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  go test ./internal/app -run '^TestRealPortablePreparation$' -count=1 -timeout=180s -v
```

Use the font/tool digests in the report. The output directory retains complete
portable bundles under `bundles/`, plus PDF/descriptor/manifest reports. The test
uses saved controlled catalogs, with no network download or implicit refresh.

For the full regression run, add the P2–P6/P8 variables in
[P8's guide](../p8/README.md#enable-external-fixture-checks), P9 variables in
[P9's guide](../p9/README.md#reproduce), and P10 variables in
[P10's guide](../p10/README.md#reproduce). Use new P9/P11 evidence directories and
run `go test ./... -count=1 -timeout=240s -v`. Tool qualification remains Hugo
0.170.1, OINK 1.7.0 and the retained P7 downstream binaries, not an implicit rebuild
or version upgrade.

## Reproduce the downstream list diagnosis

[probe-lists.py](probe-lists.py) takes a complete exported `control-base` bundle,
the qualified TySE executable and a **new disposable output directory**:

```sh
python3 doc/qualification/p11/probe-lists.py \
  /tmp/new-p11-evidence/bundles/control-base \
  /absolute/path/to/qualified/tyse /tmp/new-list-probes
```

It copies the project, substitutes the retained diagnostic HTML and updates only
that HTML inventory entry for each reduction. It invokes the consumer directly;
these deliberately changed projects bypass producer admission and are diagnostic
fixtures, not publishable P11 output. It does not modify the source bundle or any
sibling module. Its JSON report records each exit status and diagnostic.
