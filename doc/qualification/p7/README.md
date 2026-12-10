# Running downstream diagnostic controls

Use [probe.py](probe.py) to isolate consumer/DOM behavior and rejected presentation
choices. Its assertions are tied to the executable identities in
[report.json](report.json). A zero exit means expected diagnostic outcomes held,
not that the supported complete chapter rendered. For that, use the
[positive chapter probe](../p7-pre/README.md) or [CLI acceptance](../p13/README.md).

```sh
python3 doc/qualification/p7/probe.py --help
```

The harness needs Python 3, cached Go dependencies, qualified Hugo, qpdf and Poppler.
Supply read-only sources and fresh disposable output. Changed downstream behavior
requires reviewing expected outcomes and new raster proofs before qualification.

## Interpret the inputs

[Original HTML](chapter-original.html) and [manifest](chapter-manifest.json) are
assembly inputs. [Adapted HTML](chapter-toc-adapted.html) and [candidate CSS](candidate.css)
are diagnostic alternatives only. Do not copy their ToC `ul`/`li` → `div`/`p`
replacement into production: preparation preserves the markerless ToC list.

Likewise, `pre {white-space:normal}` is a negative control because it loses authored
line breaks/alignment. Inspect the [collapsed-listing raster](proofs/diagnostic-collapsed-whitespace-1.png)
when distinguishing structural qpdf success from visual correctness. Use unwrapped
`pre` in the qualified workflow.

[DOM probe data](dom-probe.json) and its [source listing](dom_probe.go.txt) exercise
public DOM/cascade behavior. Tool/build-info files identify their context. Preserve
raw evidence; write new probe output separately. Binary fonts and complete projects
are not supplied here.
