# Disposable pipeline fixtures for tests

Use `New(t)` from an internal package test. It supplies retained assembly, design
and accepted fonts under `t.TempDir`, registers workspace cleanup, and uses a fake
collector instead of Hugo/fontfind/TySE. Repository inputs are read via paths
relative to an `internal/<package>` test directory; do not change that cwd.

## Prepare a fixture without external tools

```go
package example

import (
    "context"
    "testing"

    "github.com/npillmayer/hugo-adapter/internal/preparation"
    "github.com/npillmayer/hugo-adapter/internal/testfixture"
)

func TestPreparedFixture(t *testing.T) {
    fixture := testfixture.New(t)
    calls := fixture.Calls.Calls
    snapshot, err := preparation.Build(context.Background(), fixture.Repo, preparation.Inputs{
        Assembly: fixture.Inputs.Assembly,
        Design: fixture.Inputs.Design,
        Fonts: fixture.Inputs.Fonts,
    })
    if err != nil {
        t.Fatal(err)
    }
    if len(snapshot.Files()) == 0 || fixture.Calls.Calls != calls {
        t.Fatal("preparation must capture bytes without collecting fonts again")
    }
}
```

`fixture.Design(t, extraCSS)` captures a disposable design with additional content
CSS. `Assembly(t, store, css)` supplies a retained chapter assembly with a chosen
structural stylesheet. Invalid variants can be used to exercise rejection paths;
do not assume an arbitrary CSS variant will pass preparation.

Use the `Collector` initialized by `New`; its private testing handle cannot be
constructed externally. It is synchronous and not safe for concurrent calls.
The synthetic fonts exercise inventory/profile contracts only. Use
[real-tool fixtures](../../doc/qualification/README.md) to verify actual font use,
shaping, pagination or PDF display. Never point mutations at original site sources.
