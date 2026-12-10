# Retaining typed pipeline artifacts

Use `Repository` with an open owned workspace. A `Record` must contain exactly
one payload: design, font candidate, accepted font set, prepared project, render
attempt or PDF. Use the owning service to construct validated payloads.

## Reopen a retained stage

```go
package example

import (
    "fmt"

    "github.com/npillmayer/hugo-adapter/internal/pipeline"
    "github.com/npillmayer/hugo-adapter/internal/workspace"
)

func readPrepared(store *workspace.Store, ref workspace.ArtifactRef) (map[string][]byte, error) {
    record, files, err := (pipeline.Repository{Store: store}).Read(ref)
    if err != nil {
        return nil, err
    }
    if record.Prepared == nil {
        return nil, fmt.Errorf("expected a prepared-project reference")
    }
    return files, nil
}
```

`Retain(ctx, record, files)` builds the content inventory, checks required retained
dependencies and allocates an immutable artifact. It changes no current reference.
Caller-owned maps/bytes must not change during the call. `Read` verifies the
record, inventory and retained dependency graph and returns independent bytes.

Use [app.Stages](../app/README.md) for guarded selection, [fontset](../fontset/README.md)
for explicit acceptance, and [render](../render/README.md) for PDF evidence checks.
`IsRef` and `RequestID` check spelling only; they do not establish existence,
integrity, author acceptance or publication.

The inventory uses ordinary content SHA-256. Workspace ownership hashes are a
separate scheme; neither proves authenticity against an actor who can rewrite
all stored records. Raw logs and candidate reports are private payloads, not
public status responses.
