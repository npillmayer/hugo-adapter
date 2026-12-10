# Serving committed PDFs and status

Use an existing owned workspace. Preview reads retained selections, launches no
tools and schedules no builds. Authors can run `tyse-hugo serve` and issue `build`
from another terminal; see the [CLI guide](../../doc/PIPELINE-CLI.md#browser-preview).

## Start a loopback server

```go
package example

import (
    "context"
    "fmt"
    "time"

    "github.com/npillmayer/hugo-adapter/internal/preview"
    "github.com/npillmayer/hugo-adapter/internal/workspace"
)

func serve(ctx context.Context, workDir, settings string) error {
    store, err := workspace.OpenExisting(workDir, settings)
    if err != nil {
        return err
    }
    defer store.Close()
    server, err := preview.New(preview.Source{Store: store}, 500*time.Millisecond)
    if err != nil {
        return err
    }
    listener, err := preview.Listen("127.0.0.1:0")
    if err != nil {
        return err
    }
    fmt.Printf("http://%s/preview\n", listener.Addr())
    return server.Run(ctx, listener)
}
```

Use the exact printed origin. `Listen` accepts literal loopback IPs, not DNS names
or wildcard binds. `New` requires a polling interval from 50 ms through one minute.
`Run` owns the listener, closes it on cancellation and waits for streams/observation
to stop; keep the store open until it returns.

| Endpoint | Use |
| --- | --- |
| `/preview` | Native PDF iframe, direct link and build status |
| `/status` | Latest public snapshot |
| `/events` | Full-state SSE, including initial/reconnect snapshot |
| `/pdfs/ID/document.pdf` | One committed PDF; HEAD, ranges and ETags supported |

Only GET/HEAD and the exact loopback Host/Origin are accepted. Status exposes no
filesystem paths, environment values or raw logs. Current and previously committed
PDF IDs remain eligible after restart; arbitrary files and unselected candidates
do not. Each PDF request revalidates captured bytes.

The wrapper replaces its iframe only for a new committed PDF ID. Failed builds,
duplicate events and reconnects preserve the prior viewer. Unavailable/disconnected
status is explicit. Live source freshness and process liveness are not rechecked;
use explicit `recover` when appropriate.

Native browser display depends on the viewer/settings; the desktop visual gate is
still open. **Open PDF** provides a direct link. Zoom/scroll preservation across
replacement is not guaranteed. See [viewer limits](../../doc/tyse-live-pdf-preview.md)
for supported behavior and [qualification](../../doc/qualification/p14/README.md)
for reproduction steps.
