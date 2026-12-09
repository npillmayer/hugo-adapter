# P7 requalification: unwrapped pre — 2026-12-09

**Result:** chapter 2 renders faithfully through the real Hugo → fontfind → TySE
handoff with its original ToC list and six aligned code lines. P7 is qualified
within the explicit toolchain/profile below; P8–P14 remain unimplemented.
See [section 18 of the implementation plan](../../OINK-INTEGR-PLAN.md#18-p7-requalification-unwrapped-preformatted-content--2026-12-09).
The [2026-12-07 evidence](../p7/README.md) is historical and unchanged.

## Reproduce

Use Python 3, cached Go dependencies, qpdf, Poppler's `pdfinfo`/`pdftoppm`, the
original site and cached OINK sources, and the two exact local font files recorded
in the report. The probe copies inputs before launching Hugo. It never writes
to the source site, theme or sibling modules, and does not invoke Git.

```sh
python3 doc/qualification/p7-pre/probe.py \
  --site /Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs \
  --oink /Users/npi/Library/Caches/hugo_cache/modules/filecache/modules/pkg/mod/github.com/pgsty/oink@v1.7.0 \
  --modules /Users/npi/prg/go \
  --go /Users/npi/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.4.darwin-arm64/bin/go \
  --hugo /path/to/isolated/hugo-0.170.1 \
  --mono-font /path/to/Inconsolata-Regular.ttf \
  --allow-temporary-tyse-modfile
```

Omitting `--work` creates a fresh disposable directory. Inspect every raster page
before marking a new report qualified: the script deliberately leaves visual
review pending. Only the retained report includes the completed manual review.

The body font comes from `opentype/testdata/fonts/GentiumPlus-R.ttf`. The recorded
code face was the existing runtime file at
`/Users/npi/.cache/codex-runtimes/codex-primary-runtime/dependencies/native/poppler/poppler/fonts/Inconsolata-Regular.ttf`.
The saved catalog has two explicitly controlled static faces; no live system
scan, remote font acquisition, FontTools preparation or implicit fallback runs.
The accepted mapping is [fonts.yaml](fonts.yaml); font binaries are captured only
in disposable storage and are not redistributed in this evidence directory.

The installed Hugo is now 0.172.0 and is correctly refused by the current exact
version gate. The successful run used the official
[Hugo 0.170.1 withdeploy Darwin package](https://github.com/gohugoio/hugo/releases/download/v0.170.1/hugo_withdeploy_0.170.1_darwin-universal.pkg),
SHA-256 `7ea695a10c15d9997e73f07902a6e8d1cc18bb59368b0526a282afbf6ebf83aa`,
verified against the release API and checksum file. `pkgutil --expand-full`
extracted it into temporary storage; its `Payload/hugo` executable was invoked
directly without installing the package. The adapter now accepts the full commit
suffix in that official release banner, while retaining the exact 0.170.1 gate.

TySE's unchanged checkout currently refuses a `-mod=readonly` build because its
`uax` requirement is stale. The explicit probe flag permits a disposable modfile
only for that build failure, records the dependency delta, and keeps sibling
module files unchanged. Without the flag, that failure stops the run. The
[recorded delta](tyse-modfile.diff) updates `uax` to the version required by the
current sibling graph; no new renderer code or bypass is introduced.

## Inputs and checks

- [Original assembly HTML](chapter-original.html), [manifest](chapter-manifest.json),
  [prepared HTML](chapter-prepared.html), [publication CSS](publication.css) and
  [page template](pages.html) identify the exact tested representation. Only the
  linked-stylesheet element is removed from HTML; the list structure, preformatted
  text, IDs and fragment links remain unchanged.
- [probe.py](probe.py) runs the full configure/plan/apply/assemble sequence,
  controlled font matching/reuse, synthetic and actual-chapter relocation,
  strict descriptor/font failures, prior-PDF preservation, the public DOM probe,
  qpdf checks, page inspection and rasterization.
- [report.json](report.json) records commands, executable/source identities,
  original-input inventory checks, font/CSS diagnostics and visual-review results.
  `$WORK` denotes the successful run directory and `$RUN` its enclosing disposable
  tool/control directory. Build-info files and regression logs accompany it.
- The updated assembly CSS still contains `max-width:100%` and `border-collapse`,
  which TySE rejects even when their selectors do not match. The dedicated print
  CSS is therefore still necessary. `pre-wrap` remains a negative control.
- An earlier Courier New face collected successfully but was rejected by the PDF
  backend for its `EBDT` bitmap table. This is recorded separately from the
  successful Inconsolata run; discovery success alone does not qualify a font.

Installed Hugo, the original 438-file site, cached 1,303-file OINK tree, sibling
source/module files and the captured assembly remain unchanged. The integration
inventory is measured after the intentional stylesheet/digest update, and the
adapter source fingerprint after the official-banner repair.

## Inspected chapter

One page, 480 × 660 pt, 684 reported glyphs. The directory listing uses explicitly
pinned Inconsolata at 12 CSS px. Its six lines remain unwrapped, and all description
entries start in the same column. The ToC entry, heading hierarchy and remaining
prose are present without clipping. Clickable PDF links, search/copy text and
accessibility are outside this qualification.

![Chapter 2 with preserved, aligned preformatted content](proofs/chapter-qualified-1.png)

## Inspected relocation controls

The synthetic consumer control produces two pages at the same page size. Both
pass qpdf and visual review. The relocated actual chapter produces a PDF identical
to its pre-relocation PDF after the disposable font sources/catalog are removed.

![Synthetic relocated control, page 1](proofs/synthetic-relocated-1.png)

![Synthetic relocated control, page 2](proofs/synthetic-relocated-2.png)

PDF files remain in disposable storage. The script regenerates them; the inspected
rasters and input/evidence files are retained here.
