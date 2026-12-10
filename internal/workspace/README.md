# Using managed storage

Open a dedicated directory with its owning adapter settings path. Never use a
site, theme or package directory as storage. `OpenExisting` verifies ownership
without creating/adopting a directory. Close the store and any returned `os.Root`.

## Retain bytes, then select them

```go
package example

import (
    "github.com/npillmayer/hugo-adapter/internal/contract"
    "github.com/npillmayer/hugo-adapter/internal/workspace"
)

func retainInspection(workDir, settings string, report []byte) error {
    store, err := workspace.Open(workDir, settings)
    if err != nil {
        return err
    }
    defer store.Close()
    id, err := contract.NewGenerationID()
    if err != nil {
        return err
    }
    ref := workspace.ArtifactRef{Kind: "inspections", ID: string(id)}
    return store.WithLock(func(tx *workspace.Transaction) error {
        _, revision, err := store.Reference("example-inspection")
        if err != nil {
            return err
        }
        if err := tx.Put(ref, map[string][]byte{"report.json": report}); err != nil {
            return err
        }
        return tx.UpdateReference("example-inspection", revision, ref)
    })
}
```

`Put` retains an exact inventory; identical retries are allowed, different bytes
cannot overwrite the artifact. `Read` rejects missing, extra, changed or symlinked
files. Storage verifies bytes, not domain semantics: validate payloads before
selecting them. `Reference` returns an empty revision with no error when absent.

## Locks and jobs

Inside `WithLock`, use transaction methods and do not call methods that reacquire
the workspace lock. Treat `ErrBusy` as an active owner and `ErrConflict` as a stale
revision. Do not bypass `ErrUnowned` or `ErrCorrupt` by rewriting ownership files.

Use `AllocateGeneration`/`OpenBuildOutput` for Hugo output and `AllocateJob`/
`OpenJobOutput` for downstream work. Mutable job output is not a retained artifact.
Hold `WithJobLease` across a complete downstream attempt, including publication,
so explicit recovery cannot interrupt an active owner. `WriteJob` stores new
private diagnostics beside output.

Managed writes require Darwin or Linux. Locks cooperate with adapter writers;
atomic reference replacement does not promise a filesystem snapshot or power-loss
durability. Use `AtomicFile` for revision-checked settings saves, not artifact edits.
