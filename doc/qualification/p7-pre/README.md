# Qualifying unwrapped code and the chapter ToC

Use this standalone probe for chapter-2 whitespace, markerless ToC, font handoff
and relocation. Use the [CLI check](../p13/README.md) for complete production
orchestration. The probe's scaffold is 480 × 660 pt, distinct from the supplied
A5 book design.

## Run the probe

Provide Python 3, cached Go dependencies, qpdf, Poppler's `pdfinfo`/`pdftoppm`,
read-only site/theme sources and the static font bytes identified in
[report.json](report.json):

```sh
python3 doc/qualification/p7-pre/probe.py \
  --site /read-only/tyse-docs \
  --oink /read-only/oink-v1.7.0 \
  --modules /path/to/sibling-modules \
  --go /path/to/qualified/go \
  --hugo /path/to/qualified/hugo-0.170.1 \
  --mono-font /path/to/static/Inconsolata-Regular.ttf
```

Omitting `--work` creates fresh disposable storage. The body face comes from
`opentype/testdata/fonts/GentiumPlus-R.ttf`. Inputs are copied before mutation;
no live font scan, download, FontTools conversion or implicit fallback runs.

Verify the current TySE module graph before building. If readonly dependency
resolution fails, the explicit `--allow-temporary-tyse-modfile` option permits a
disposable modfile and records the delta; it never edits sibling files. Review any
delta and the resulting binary identity before accepting new qualification.

## Inspect the output

The script leaves visual review pending. Inspect every raster: all six listing
lines and aligned description columns must survive, with the original ToC,
headings/prose, IDs and fragment links. Compare the
[qualified chapter raster](proofs/chapter-qualified-1.png),
[prepared HTML](chapter-prepared.html), [publication CSS](publication.css),
[scaffold](pages.html) and [mapping](fonts.yaml) as reference inputs, not editable
production artifacts.

Only the qualified linked stylesheet is replaced. Do not hide unsupported input
by flattening lists or collapsing whitespace. `pre-wrap` and bitmap-bearing fonts
are rejection controls; a successful collection or qpdf check is insufficient.

Check relocation after copied font sources/catalogs are removed and compare exact
PDF bytes. Clickable links, text extraction, accessibility and native browser
pixels need separate checks. Keep new output separate; retain original evidence
and font digests unchanged. Fonts/PDF binaries are not included in this directory.
