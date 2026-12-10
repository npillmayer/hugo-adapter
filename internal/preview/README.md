# Committed PDF preview

`Source` projects the current pipeline state, workflow operation and render
provenance into a small public snapshot. It uses P13's effective operation-status
rule and never exposes raw diagnostics, tool logs, environments or filesystem
paths. Reads verify managed artifact inventories and the P12 PDF evidence binding.

`Server` uses only the Go standard library and embedded HTML/CSS/JavaScript.
It observes the atomic pipeline reference at a configurable interval, loads a
complete snapshot when that reference changes, and broadcasts complete SSE state
events. Each new/reconnecting client receives the latest snapshot regardless of
its `Last-Event-ID`. Event IDs are hashes of public snapshot bytes. Per-client
mailboxes hold only the newest event; heartbeat/write deadlines and cancellation
bound disconnected clients. No workspace locks are acquired by preview.

Endpoints:

| Route | Meaning |
| --- | --- |
| `/preview` | Embedded native PDF viewer, fallback link, status and stage IDs |
| `/preview.js`, `/preview.css` | Embedded local UI assets |
| `/status` | Latest observed public snapshot, without cache |
| `/events` | Full `state` SSE events and comment heartbeats |
| `/pdfs/ID/document.pdf` | One committed PDF, supporting HEAD, range and ETag requests |

There is no arbitrary file server or mutable latest-PDF route. P14 adds optional
`previous_pdfs` to the atomically selected pipeline state. Replacing a PDF retains
the previously selected identity there; only selection makes a retained candidate
eligible. Failed/superseded publication never changes that list. This permits
historical range URLs after restart without scanning candidates or inferring
commit from a successful renderer exit. Old state without the field still serves
its current PDF; pre-P14 replaced artifacts are not retroactively made eligible.
No retention/garbage-collection policy is introduced; a future one must preserve
active viewer URL lifetimes.

Read requests copy and validate bytes before serving them. Subsequent ranges
repeat that validation against the same artifact identity. This is intentionally
simple for the qualified chapter profile; large-publication streaming/cache limits
are future work. Status observations are cached until a new reference; live source
or arbitrary managed-file edits are not watched. PDF requests always revalidate.
Unreadable state yields explicit unavailable status; the wrapper preserves its
last observed viewer and never treats it as fresh output.

Only literal loopback listeners and the exact printed HTTP origin are accepted.
Requests are GET/HEAD only, with no CORS, external frontend dependencies or build
controls. Host/origin checks prevent unrelated websites from reading a local
workspace through this service. This does not isolate documents from other local
processes under the same user account.

`serve` is read-only and stays attached to its initial workspace. Recovery remains
the explicit P13 command. Cancellation closes streams and the listener; it does
not cancel independent builds. The wrapper navigates its iframe only for a new
eligible PDF ID, preserving it on failures, duplicate events and reconnection.

See [qualification](../../doc/qualification/p14/README.md) and
[CLI usage](../../doc/PIPELINE-CLI.md#browser-preview).
