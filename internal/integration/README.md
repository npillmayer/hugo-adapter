# Loading an OINK assembly package

Use this package to verify external templates/styles and bind them to the OINK
directory actually resolved by Hugo. For author setup, see the
[assembly package guide](../../integration/oink/README.md).

## Verify and obtain additional mounts

```go
package example

import "github.com/npillmayer/hugo-adapter/internal/integration"

func extraMounts(packageDir, themeDir string) ([]integration.Mount, error) {
    pkg, err := integration.Load(packageDir)
    if err != nil {
        return nil, err
    }
    bound, err := pkg.BindUpstream(
        themeDir, "0.170.1", "github.com/pgsty/oink", "v1.7.0",
    )
    if err != nil {
        return nil, err
    }
    return pkg.AdditionalMounts(bound), nil
}
```

The version/owner values above are the qualified fixture context; production must
use inspected values. `Load` checks exact package files, including its README.
`BindUpstream` checks compatibility files and captures the whole upstream tree
identity. It does not discover/download a theme or trust a version name in place
of actual bytes.

Before composing an overlay, call `CheckProjectClaims` with virtual file paths
from **all** project mounts, including custom sources. Conflicting project
shortcodes/hooks/static files are rejected. `AdditionalMounts` returns additions
only; append them to the preserved inspected mounts and verify through Hugo.
Use [plan.Service](../plan/README.md) for that complete workflow.

Intentional package edits require refreshed inventory hashes. Existing plans bind
the previous package identity and must be planned and applied again.
