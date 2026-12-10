# Validating and reopening assemblies

Use `Validate` with a reader confined to one completed Hugo generation and an
`Expectation` obtained from the verified plan. It captures the HTML, strict
manifest and supported resource closure, then validates the captured bytes again.

## Validate a completed destination

```go
package example

import (
    "os"

    "github.com/npillmayer/hugo-adapter/internal/assembly"
    "github.com/npillmayer/hugo-adapter/internal/resources"
)

func capture(destination string, expected assembly.Expectation) (assembly.Validated, error) {
    root, err := os.OpenRoot(destination)
    if err != nil {
        return assembly.Validated{}, err
    }
    defer root.Close()
    return assembly.Validate(resources.DiskReader(root), expected)
}
```

The expectation must include the complete request, canonical base URL, physical
HTML/manifest/style paths, exact stylesheet digests and package profiles. Do not
infer it from the candidate output being validated. Let
[app.Assembler](../app/README.md) handle launch, freshness checks and promotion.

`NormalizeMembers` is a lower-level transform for raw Hugo output. It namescopes
IDs and resolves links from each member's source website URL; it is not resource
validation or publication. Do not apply it repeatedly to already normalized HTML.

Use `Open(store, ref)` to verify retained assembly bytes without the live site,
or `VerifyRetained` when the complete managed payload is already available.
`ValidatePreparedDOM` checks preserved membership/anchors after preparation's
qualified stylesheet-link removal.

Assembly acceptance is not renderer acceptance. Authored content or resources
captured here may still be rejected by the narrower
[preparation profile](../../doc/OINK-INTEGRATION.md#portable-prepared-project-contract-and-digests).
