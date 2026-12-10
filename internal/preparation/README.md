# Producing a portable TySE project

Supply retained references for a validated assembly, captured print design and
explicitly accepted font set. Preparation reads those captured inputs only and
runs no Hugo, fontfind or TySE process.

## Export to an empty directory

```go
package example

import (
    "context"
    "os"

    "github.com/npillmayer/hugo-adapter/internal/pipeline"
    "github.com/npillmayer/hugo-adapter/internal/preparation"
)

func export(ctx context.Context, repo pipeline.Repository, in preparation.Inputs,
    emptyDir string) (preparation.Binding, error) {
    snapshot, err := preparation.Build(ctx, repo, in)
    if err != nil {
        return preparation.Binding{}, err
    }
    root, err := os.OpenRoot(emptyDir)
    if err != nil {
        return preparation.Binding{}, err
    }
    defer root.Close()
    return snapshot.Materialize(ctx, root)
}
```

`emptyDir` must already exist, be empty and have an absolute path. Materialization
writes private regular copies and the descriptor last. A failed operation may
leave unselected files; retry with a fresh destination. Put render output outside
the project inputs.

The returned `Binding.InputArgs()` supplies `--publication`, `--template` and
`--template-css`. Reopen a relocated export with `Load(root)` to verify bytes and
obtain arguments under the new root. Original site/design/font/catalog paths in
provenance are not runtime dependencies.

## Retain or select a project

`Snapshot.Retain(ctx, repo)` stores the bundle without selecting it. `Open(repo, ref)`
revalidates the retained graph. `Verify(files)` validates an exported in-memory
bundle; it proves consistency, not a new act of font acceptance. `Files()` and
`Descriptor()` return copies. Use [app.Preparer](../app/README.md) or `Workflow` to
select a prepared stage under request/freshness guards.

The output root contains `project/tyse-project.json`, document, manifest, mapping,
fonts, design and captured evidence. Every project file except the descriptor is
inventoried with its byte size and ordinary SHA-256. Do not edit the exported HTML
or discard evidence files after validation.

## Choose admitted content and styles

The profile admits chapter prose, headings, pre/code and the generated markerless
ToC. It rejects authored lists, images, tables, line-break elements, inline styles,
embedded resources and unsupported CSS, including declarations in nonmatching rules.
Use resource-free styles, `body {hyphens:none}`, `pre {white-space:pre}` for listings,
and markerless ToC styling. Scaffold geometry must match resolved design settings;
author template CSS may change page/receiver background paint.

The transform removes only the single qualified assembly stylesheet-link token;
other HTML and the original manifest remain unchanged. Unknown structural CSS or
link qualifiers fail rather than being discarded. Descriptor limits are 1 MiB,
4096 files, 64 MiB per file and 512 MiB total; materialized reads further limit each
file to 32 MiB. Symlinks and missing/extra/tampered bytes fail.

For exact profile boundaries and transform identity, see the
[architecture](../../doc/OINK-INTEGRATION.md#portable-prepared-project-contract-and-digests).
Admission does not guarantee glyph coverage, fitting or successful pagination.
