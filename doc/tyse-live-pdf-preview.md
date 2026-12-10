# Committed PDF browser preview

`tyse-hugo serve` provides a loopback browser wrapper and read-only access to
committed PDF/status records. It is independent of typesetting: opening preview
never starts Hugo, discovery, rendering, job recovery or a source watcher.
Run `build` separately after edits.

The implementation and automated HTTP/SSE checks are complete. Wrapper behavior
is observed in browser testing; native PDF visual display remains an open
acceptance gate. See [delivery status](OINK-INTEGR-PLAN.md) and
[preview qualification](qualification/p14/README.md).

## Operation and routes

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml serve
# Separate terminal:
tyse-hugo --adapter-config /scratch/adapter.yaml build
```

The default listener is `127.0.0.1:1314`. `--listen 127.0.0.1:0` chooses an available
port; literal IPv6 loopback is supported. Open the exact URL printed to stderr.
The workspace must already exist and belong to the adapter settings. The server
stays attached to that workspace until restarted. Ctrl-C/SIGTERM closes streams
and the listener without cancelling independent builds; the final CLI result
uses the existing cancellation exit 130.

| Endpoint | Responsibility |
| --- | --- |
| `/preview` | HTML wrapper with native PDF iframe, direct link, status and provenance |
| `/preview.js`, `/preview.css` | Embedded local UI assets |
| `/status` | Latest observed public snapshot |
| `/events` | Full-state SSE stream with immediate initial/reconnect snapshot |
| `/pdfs/ID/document.pdf` | One committed immutable PDF, including eligible previous publications |

Only GET/HEAD requests are accepted. Host/origin checks restrict access to the
printed loopback origin. There is no CORS, arbitrary workspace file server,
HTTP build endpoint or remote frontend dependency. Status contains safe stage
identities, not settings, process environments, local paths or raw tool logs.
The service does not isolate documents from other local processes under the same
user account.

## Immutable publication and ranges

A complete validated render becomes visible only after the adapter atomically
selects it for the current request. A successful retained candidate can still
lose a freshness race and remain unselected; preview must not serve it.

The selected pipeline state retains the current PDF and a `previous_pdfs` list
of formerly committed PDFs. This durable eligibility permits historical viewer
URLs after restart without scanning candidates or inferring commit from exit
status. State without a history field still admits its current PDF; unavailable
historical selections are not retroactively reconstructed.

Every PDF request checks committed eligibility, verifies the retained byte/evidence
binding, and serves independent captured bytes with `application/pdf`, inline
disposition, no-store caching, ETag and range/HEAD support. A later publication
cannot change the bytes behind an old URL. There is no mutable latest-file endpoint
with a cosmetic revision query parameter.

## Status and browser behavior

The server polls the atomic pipeline reference, by default every 500 ms. A changed
reference triggers a complete verified snapshot. It takes no workspace writer lock
and does not rescan live source content. The registered workflow/attempt, prepared
input and displayed PDF can intentionally differ.

| State | Visible behavior |
| --- | --- |
| No successful PDF | Empty viewer and current recorded status |
| New committed PDF | Navigate the iframe to its immutable URL |
| Failed/cancelled/timed-out build | Keep the prior viewer and clearly report that the latest build did not replace it |
| Preparation only | Report prepared input without implying a new PDF |
| Duplicate event or reconnect | Reconstruct full status; keep the iframe if PDF ID is unchanged |
| Disconnection | Keep the viewer and mark status as potentially out of date |
| Unreadable committed state | Report unavailable status; preserve the last observed viewer |

SSE event IDs hash the public snapshot. Each subscription receives the latest full
snapshot regardless of an obsolete `Last-Event-ID`; no event-history replay is
required. A one-element mailbox keeps only the newest event per client.
Heartbeats, write deadlines and cancellation bound slow/disconnected clients.
Notification failure cannot invalidate a published PDF.

**Refresh status** reconnects without navigating an unchanged PDF. Page refresh
and server restart reconstruct last success and latest recorded operation.
`external_freshness: not-rechecked` is deliberate: this display does not certify
live source freshness or a recorded running process's liveness. Use `recover`
explicitly after an interrupted build.

## Viewer scope and open points

The iframe delegates PDF display to the browser. The browser does not repeat
TySE layout. **Open PDF** supplies a direct link when inline display is unavailable;
PDF support depends on the actual browser and its settings. The wrapper does not
control native viewer page, zoom or scroll position, and does not promise to retain
them when replacing a PDF.

The remaining visual gate is to verify real chapter pixels, successful replacement,
failed-build preservation and reconnect/restart in a supported desktop browser.
Recorded in-app checks verified wrapper behavior but showed a blank PDF area,
including a control served without preview headers. That result is not native
viewer qualification.

Large-document streaming/cache limits and garbage collection are separate work;
current PDF requests validate bytes in memory, and retained publication IDs do not
expire. Any future retention policy must preserve active viewer URL lifetimes.
A browser compatibility matrix, controlled PDF.js frontend, optional native viewers,
source synchronization and typographic diagnostic overlays are possible extensions.
None is an implemented mode or a prerequisite for one-shot PDF generation.

[Package/API details](../internal/preview/README.md) and
[CLI reference](PIPELINE-CLI.md#browser-preview) document the implementation.
