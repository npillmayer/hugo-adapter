# TySE — Live PDF preview

P14 now implements the loopback browser workflow described in
[PIPELINE-CLI.md](PIPELINE-CLI.md#browser-preview). See implementation-plan
section 25 and [qualification evidence](qualification/p14/README.md). Historical
examples below are illustrative; the P14 endpoints use immutable publication IDs.

## Purpose and architectural context

TySE should support near-real-time PDF preview while authors edit Markdown in a Hugo project. Hugo generates the web representation and a separate print-oriented HTML/CSS representation; TySE consumes the latter, performs layout and pagination, and publishes a PDF. Preview is a peripheral consumer of the finished artifact, not part of the typesetting core.

The recommended default is a browser-based frontend using the browser's built-in PDF viewer. Native macOS viewers should be optional alternatives. A self-hosted PDF.js frontend remains a future extension for more sophisticated typographic diagnostics.

## 1. Architecture

```mermaid
flowchart TD
    A[Markdown and resources] --> B[Hugo development server]
    B --> C[Web HTML / Hugo LiveReload]
    B --> D[Print HTML and CSS]
    D --> E[TySE layout, pagination and PDF generation]
    E --> F[Atomic PDF publication]
    F --> G[PDFReady event]
    G --> H[SSE browser notification]
    G --> I[Optional external viewer command]
    H --> J[HTML wrapper and embedded PDF viewer]
    I --> K[Preview.app or Skim]
    F --> J
```

A successful render publishes a complete PDF and only then emits a notification. A failed render leaves the previous successful PDF available. The preview subsystem should not be required for standalone PDF generation.

## 2. Browser-based preview

An *embedded native PDF viewer* means the browser's built-in PDF viewing facility, not necessarily a native operating-system library. An HTML iframe whose source is served as `application/pdf` delegates display to that facility, if inline PDF viewing is supported and enabled.

The browser renders the already typeset PDF; it does not repeat TySE's line breaking, shaping or pagination. The surrounding HTML page remains under TySE's control, while the viewer itself is effectively opaque to application JavaScript.

### PDF implementations

| Browser | PDF technology | Notes |
|---|---|---|
| Chrome | PDFium | Open-source C++ PDF engine |
| Firefox | PDF.js | JavaScript renderer, typically using canvas plus text and annotation layers |
| Safari | Apple PDF infrastructure | WebKit integration with PDFKit; related to Preview.app |
| Edge | Adobe Acrobat PDF engine / Chromium PDF infrastructure | Engine availability can depend on release, platform and configuration; Microsoft has introduced Adobe technology |
| Brave, Opera | Chromium/PDFium | Typical Chromium-derived implementation; vendor behavior may vary |

Different implementations make useful interoperability targets for testing embedded fonts, glyph positioning, vectors, transparency and mathematical content. Antialiasing and color-management differences are normal; page geometry and typesetting decisions should remain consistent.

`navigator.pdfViewerEnabled` can indicate inline PDF support, but does not guarantee that a specific iframe works. User settings, mobile browsers and download preferences can affect behavior. Offer a direct PDF link as a fallback.

## 3. Automatic reload with Server-Sent Events

The implemented development server exposes:

| Endpoint | Responsibility |
|---|---|
| `/preview` | HTML wrapper with embedded viewer |
| `/pdfs/ID/document.pdf` | One immutable, committed PDF, including previously published IDs |
| `/status` | Latest observed public status snapshot |
| `/events` | Server-Sent Events (SSE) stream |

SSE is preferable to WebSockets because notifications are unidirectional. The browser's `EventSource` automatically reconnects. A server should immediately send its latest successful revision to each new or reconnecting subscriber, so missed updates do not leave a stale preview.

### Browser wrapper

The embedded [wrapper](../internal/preview/web/index.html) listens for complete
`state` events. Each snapshot separates latest operation status from the selected
PDF's ID, request and prepared input. It navigates the iframe only when the PDF ID
changes, while failure/status events preserve the viewer. An **Open PDF** link
provides the fallback; reconnection and **Refresh status** request a complete
snapshot. A disconnected wrapper marks status as potentially out of date.

Each PDF URL identifies immutable bytes. P14 atomically retains previous committed
PDF IDs alongside current state, so later range requests and server restarts do
not reinterpret an old URL as the newest output. A query parameter on a mutable
latest-file endpoint would not provide that guarantee and is not implemented.

### Go server

The standard library (`net/http`) is sufficient. An SSE response uses `Content-Type: text/event-stream`, disables caching, and flushes complete events. For example:

```go
func sendPDFReady(w http.ResponseWriter, revision string) error {
    if _, err := fmt.Fprintf(w, "event: pdf-ready\ndata: %s\n\n", revision); err != nil {
        return err
    }
    return http.NewResponseController(w).Flush()
}
```

This is only the event-writing helper, not a complete handler. The handler must register subscribers, send the initial state, handle request cancellation, and avoid blocking rendering on slow clients. Use periodic SSE comment heartbeats if appropriate. Revision identifiers should be unique across server restarts (e.g. session ID plus counter or content hash).

Serve PDFs with:

```http
Content-Type: application/pdf
Content-Disposition: inline
Cache-Control: no-store
```

P14 uses `http.ServeContent` with verified independent bytes, range support and an ETag. Reads are restricted to current or previously committed PDF IDs; candidate PDFs and arbitrary workspace paths are unavailable. Retention/garbage collection remains future work; it must respect existing viewer URLs.

### Simpler alternative: polling

A `/revision` endpoint can return the current successful revision. The wrapper polls every 500 ms and changes the iframe URL only when the revision changes. This eliminates persistent connections and event broadcasting. On localhost, the overhead is negligible, although background tabs may throttle timers. Avoid overlapping polling requests (schedule the next check after the current one completes).

SSE is a better long-term fit because additional notifications can report build progress and errors, while polling is an acceptable minimal prototype.

### Build status

Possible event types are `build-started`, `build-failed` and `pdf-ready`. Display status or diagnostics outside the iframe. A failed build must never replace a good PDF with an incomplete or invalid one. A new client should receive the current successful revision and, if implemented, the current build state.

## 4. Native macOS frontends

### Preview.app

Preview may detect changes to open PDF files, but reliable background reload and preservation of the viewing position are not guaranteed. There is no established documented interface for forcing a silent reload of an already-open PDF. Test on the target macOS release before relying on it.

```sh
cp first.pdf /tmp/tyse-preview.pdf
open -a Preview /tmp/tyse-preview.pdf
# Return focus to the editor or terminal, leaving Preview visible.
cp second.pdf /tmp/tyse-preview.pdf
open -g -a Preview /tmp/tyse-preview.pdf
# Separately test atomic replacement:
cp first.pdf /tmp/tyse-preview.new.pdf
mv -f /tmp/tyse-preview.new.pdf /tmp/tyse-preview.pdf
```

Observe whether changes become visible without focus switching, whether an open-document event forces refresh, and whether page and zoom are retained. The `-g` flag requests background opening but does not guarantee a reload. The experiment has not yet been performed.

### Skim

Skim is a native macOS PDF reader designed in part for scientific and TeX workflows. It supports checking for external file changes and automatic reload, and has an AppleScript interface with a `revert` operation. It is a particularly suitable optional frontend if Preview proves unreliable.

```sh
open -g -a Skim /tmp/tyse-preview.pdf
```

Test automatic reload with atomic file replacement. If necessary, use Skim's documented scripted reload mechanism after publication rather than relying on file watching. Do not enable both mechanisms simultaneously if they interfere; consult Skim's TeX integration guidance. macOS may require Automation permission for scripted control.

### Optional dedicated macOS application

Apple's PDFKit provides `PDFView` and `PDFDocument`, allowing a small Swift/AppKit application to display PDF documents and explicitly replace them while retaining page index, zoom and, with additional work, page-space scroll position. This is feasible but not required for initial integration.

## 5. Atomic publication and frontend notifications

Write the complete PDF into a temporary file in the same filesystem and rename it into place after successful rendering. In-place overwriting can expose partially written data. Atomic replacement changes file identity, however, so a viewer watching the old inode may miss changes. Preserve atomic publication and adapt the frontend rather than weakening the output guarantees.

A generic notification abstraction can support several frontends without platform-specific code in the rendering core:

```go
type PDFReady struct {
    DocumentID string
    Path       string
    Revision   uint64
}

type PreviewFrontend interface {
    Notify(ctx context.Context, event PDFReady) error
}
```

The type is illustrative; the externally visible revision may additionally require a session identifier. Notification failures should not invalidate a successfully published PDF. External commands should use explicit argument arrays rather than shell interpolation and should come from trusted local configuration.

```toml
[preview]
enabled = true
frontend = "command"
command = ["open", "-g", "-a", "Preview", "{pdf}"]
```

Possible future commands: `tyse dev --preview=browser`, `--preview=skim`, `--preview=macos`, or `--preview=none`. These are proposed interfaces, not existing commands.

## 6. Built-in viewer versus self-hosted PDF.js

| Capability | Built-in browser viewer | Self-hosted PDF.js |
|---|---|---|
| Display and reload PDF | Yes, subject to browser settings | Yes |
| Additional dependencies | None | PDF.js assets |
| Read/set current page | No standardized control; limited URL hints | Programmable |
| Preserve zoom and scroll position | Unreliable | Implementable |
| Consistent viewer UI across browsers | No | Yes |
| Typographic diagnostic overlays | Difficult | Implementable |
| Bidirectional source synchronization | Difficult | Implementable |
| Offline operation | Yes | Yes, with locally bundled assets |

Even Firefox's built-in PDF.js viewer is not automatically programmable by the surrounding web page. A self-hosted instance gives TySE control over the viewer and its state. It is not necessary to change the PDF generation or notification architecture when switching to this approach.

### Future: DevTools for typesetting

TySE could emit a separate JSON diagnostics resource associated with the same PDF revision. A controlled PDF.js viewer could overlay page frames, baseline grids, glyph or text bounding boxes, overfull lines, glue stretch/shrink, font substitutions, and pagination decisions. The PDF itself remains unmodified.

Bidirectional source synchronization would additionally require source-location mappings through Hugo's content transformation and TySE's layout and painting pipeline. Coordinate transforms, page rotations, zoom, and revision consistency must be accounted for. These are future design topics, not capabilities supplied automatically by PDF.js.

## 7. Effort and implementation sequence

Assuming the renderer and publication pipeline already exist, a minimal browser prototype is estimated at approximately 100–150 lines of Go, HTML and JavaScript, or fewer with polling. A basic SSE implementation might take a few hours of development; these are rough estimates, not measured results. Robust reconnection, multiple documents, immutable revision management, diagnostics and browser testing require additional work.

1. Implement the browser wrapper, PDF serving and SSE notifications. Bind to loopback by default. Keep the last valid PDF on errors.
2. Test Chrome, Firefox and Safari, and Edge where available, including reload and cache behavior. Test Preview.app on macOS and use Skim if necessary.
3. Add optional external command notifications without introducing macOS-specific dependencies into the core.
4. Adopt self-hosted PDF.js only when reliable viewing-state retention, source synchronization or interactive diagnostics justify the dependency.

The preview server can use its own port (e.g. `127.0.0.1:1314`) alongside Hugo (`127.0.0.1:1313`). No Node.js runtime or frontend framework is required for the initial approach.

## References and verification status

- [PDF.js](https://mozilla.github.io/pdf.js/)
- [PDFium source](https://pdfium.googlesource.com/pdfium/)
- [Apple PDFKit](https://developer.apple.com/documentation/pdfkit)
- [Skim](https://skim-app.sourceforge.io/)
- [Skim Wiki](https://sourceforge.net/p/skim-app/wiki/)
- [MDN: Server-sent events](https://developer.mozilla.org/en-US/docs/Web/API/Server-sent_events)
- [MDN: Navigator.pdfViewerEnabled](https://developer.mozilla.org/en-US/docs/Web/API/Navigator/pdfViewerEnabled)
- [Go net/http](https://pkg.go.dev/net/http)

This document consolidates the preceding architectural discussion. P14 implements and tests the wrapper, immutable PDF serving and complete-state SSE protocol; the remaining code fragments illustrate earlier design ideas rather than the exact implementation. Browser engine assignments and viewer behavior can vary by version and configuration; the macOS Preview experiment is still outstanding. The choice of SSE as the default and PDF.js as a deferred enhancement are architectural recommendations rather than binding implementation requirements.
