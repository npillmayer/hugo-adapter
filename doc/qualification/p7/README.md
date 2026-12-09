# P7 downstream qualification — 2026-12-07

**Result:** the existing font collection and TySE prepared-project handoff work
for the controlled synthetic input. Full chapter-2 rendering remains blocked by
the consumer's preformatted-text profile. No required `w3c-dom` change was found
for this chapter. See section 17 of [the implementation plan](../../OINK-INTEGR-PLAN.md).

These are qualification fixtures and evidence, not production adapter preparation
code. The original Hugo executable, site, cached OINK source and integration package
were unchanged. All Hugo invocations used disposable copies. No sibling code or
Git state was edited.

## Reproduce

The probe needs Python 3, a compatible Go toolchain with cached dependencies,
Hugo, qpdf and Poppler's `pdfinfo`/`pdftoppm`. The recorded run used Go 1.27.4,
Hugo 0.170.1 and OINK 1.7.0. Pass the original inputs as read-only sources; the
script inventories and copies them before invoking Hugo:

```sh
python3 doc/qualification/p7/probe.py \
  --site /Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs \
  --oink /Users/npi/Library/Caches/hugo_cache/modules/filecache/modules/pkg/mod/github.com/pgsty/oink@v1.7.0 \
  --modules /Users/npi/prg/go \
  --go /Users/npi/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.4.darwin-arm64/bin/go \
  --hugo /opt/homebrew/bin/hugo
```

Use a fresh work directory for each run. Omitting `--work` creates one and prints
its report path. The default builds temporary binaries with `-mod=readonly` and
`-buildvcs=false`; Go proxy/sumdb access and workspaces are disabled. The recorded
run used `--use-built-binaries` with separately built binaries whose hashes and
build information are retained. The DOM probe gets its own temporary module and
Go files; its `-mod=mod` never edits sibling module files.

`probe.py` performs the adapter's real configure/plan/apply/assemble sequence,
font collection/reuse/no-match/MODERATE controls, relocation, strict consumer
failure cases, progressively isolated chapter inputs, direct DOM checks and PDF
structure/raster checks. Expected rejections are asserted; an upstream behavior
change may intentionally require revising the probe. A zero probe exit means
the recorded expectations held, **not** that the complete chapter rendered.
Inspect all new raster pages before accepting a new qualification run.

## Retained evidence

- [report.json](report.json): commands, outcomes, executable/source identities,
  original-input inventories, preservation checks and visual-review results.
  `$WORK` replaces the ephemeral fixture root; commands are historical evidence,
  while the script supplies the reproducible procedure.
- [dom-probe.json](dom-probe.json) and [dom_probe.go.txt](dom_probe.go.txt): public
  `w3c-dom` checks of the actual chapter and controlled inheritance/cascade cases.
- [chapter-original.html](chapter-original.html),
  [chapter-manifest.json](chapter-manifest.json),
  [chapter-toc-adapted.html](chapter-toc-adapted.html) and
  [candidate.css](candidate.css): retained assembly and the diagnostic candidate
  that preserves all chapter text, IDs, fragment links and six preformatted lines.
  The candidate still fails on effective `white-space:pre`.
- Tool version/build-info text records accompany the report. Source fingerprints
  cover `.go`, `go.mod` and `go.sum` files in the ten recorded modules, without Git.

The fixture-only transformation replaces the generated TOC's `ul`/`li` with
`div`/`p` and supplies explicit minimal CSS after removing the linked stylesheet.
It is a controlled probe, not a general-purpose HTML transformation algorithm or
an implemented print design. It does not claim clickable PDF-link support.

## Inspected control pages

The synthetic relocated project produces two pages, 480 × 660 pt. Both passed
qpdf and visual inspection. They prove the downstream handoff, not chapter-2
content compatibility:

![Synthetic control, page 1](proofs/synthetic-relocated-1.png)

![Synthetic control, page 2](proofs/synthetic-relocated-2.png)

The following **disqualified diagnostic** sets `pre { white-space: normal }`.
It produces one structurally valid PDF page but loses the directory listing's
authored line breaks and aligned spaces. It must not be used as a P7 success or
as a proposed workaround:

![Disqualified chapter: directory listing collapsed into prose](proofs/diagnostic-collapsed-whitespace-1.png)

PDF files remain in disposable storage; the inspected rasters and inputs are
retained here, and the script regenerates the PDFs. Final-run raster bytes were
identical to the inspected images.
