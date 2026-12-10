# Resolving and capturing print designs

Pass the selected name, an absolute definition path and its accepted byte pin to
`Resolve`. Definitions and their assets must already be correctly pinned; resolution
does not update pins or select a different base. See the
[authoring guide](../../print-designs/README.md) for the JSON format.

## Capture a pinned definition

```go
package example

import (
    "context"

    "github.com/npillmayer/hugo-adapter/internal/contract"
    "github.com/npillmayer/hugo-adapter/internal/pipeline"
    "github.com/npillmayer/hugo-adapter/internal/printdesign"
    "github.com/npillmayer/hugo-adapter/internal/workspace"
)

func captureDesign(ctx context.Context, repo pipeline.Repository,
    name, file string, pin contract.ContentDigest) (workspace.ArtifactRef, error) {
    snapshot, err := printdesign.Resolve(ctx, printdesign.Reference{
        Name: name, File: file, Revision: pin,
    })
    if err != nil {
        return workspace.ArtifactRef{}, err
    }
    return snapshot.Retain(ctx, repo)
}
```

`Snapshot.Revision()` hashes resolved capture evidence; it differs from the source
definition pin. `Evidence()` and `Files()` return independent copies. Capturing or
retaining a design does not select fonts or change current render state.

## Reopen and materialize

Use `Open(repo, ref)` for managed storage or `FromFiles(files)` for an exported
capture. Neither reads original source paths. `Materialize(ctx, root)` requires an
existing empty absolute `os.Root` and writes private regular copies. Close the root
when finished. Failure can leave unselected files; use a fresh destination to retry.

The returned `Binding.TemplateArgs()` supplies `--template` and `--template-css`.
`Binding.Requirements` is for font planning; `ContentStyles` is ordered publication
CSS. A captured design is not by itself a complete TySE project: use
[preparation](../preparation/README.md) with an assembly and accepted font set.
