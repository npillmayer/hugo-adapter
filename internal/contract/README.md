# Working with adapter contracts

Use this package for assembly requests, manifests, portable-project descriptors
and content identities. It performs syntax/inventory checks; page existence,
resource closure and renderer compatibility belong to the consuming services.

## Hash and verify captured bytes

```go
package example

import "github.com/npillmayer/hugo-adapter/internal/contract"

func checkFiles(files map[string][]byte) error {
    inventory, err := contract.Inventory(files)
    if err != nil {
        return err
    }
    return contract.VerifyInventory(inventory, files)
}
```

`DigestBytes` and `DigestReader` use ordinary SHA-256. Use them for portable
`sha256` fields and font-content pins. `FileHash` uses a domain-prefixed adapter
revision and cannot be converted to a content digest by removing `file-`.

## Validate a request or manifest

Use `Request.ValidateIntent` before context binding. `WithRevision(context)`
validates intent and includes the resolved context in the request identity;
`Request.Validate` also requires the bound revision. Include paths select members,
not their rendering order. `all` must omit paths; `include` must be nonempty and
unique. `Anchor(language, logicalPath)` produces the collision-free member anchor.

```go
package example

import "github.com/npillmayer/hugo-adapter/internal/contract"

func readManifest(raw []byte) (contract.Manifest, error) {
    var m contract.Manifest
    if err := contract.DecodeStrict(raw, &m); err != nil {
        return m, err
    }
    return m, m.ValidateShape()
}
```

`DecodeStrict` rejects unknown/duplicate keys, nulls, incorrect field casing,
missing required fields and trailing documents. Do not use it for extensible
Hugo config. A valid manifest shape still needs agreement with the verified plan
and actual HTML/resources; use [assembly](../assembly/README.md) for that check.
