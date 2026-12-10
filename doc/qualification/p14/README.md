# P14 qualification — committed PDF browser preview

Qualification uses disposable fixtures. The original `tyse-docs` site, cached
OINK theme, Hugo and downstream executables/source fonts are read only.

## Repeatable checks

```sh
go test ./internal/preview ./internal/cli \
  -run 'Test(Source|HTTP|Loopback|PreviewCLI)' -count=1 -timeout=90s
go test -race ./... -count=1 -timeout=240s
go vet ./...
go build -buildvcs=false ./cmd/tyse-hugo
```

Tests require permission to bind loopback TCP listeners. They use ephemeral ports
and close all listeners and streams. No external network service is needed.

The compiled real-tool entry point extends P13's `TestRealPDFCLIMilestone`:

1. Set P13's absolute fixture/tool variables as documented in
   [P13 qualification](../p13/README.md).
2. Set `TYSE_P14_PREVIEW=1`. This starts `serve` as a separate CLI process and
   checks its observed status/PDF against build/prepare results, including
   initial failure, base/rebuilt/derived publication and later failures. The
   server is restarted during the run.
3. Optionally set `TYSE_P14_FIXTURE` to a **new absolute disposable directory**.
   This retains the complete test workspace and executable for manual browser
   inspection. Never point it at the original site or an existing directory.
   `fixture-environment.json` records the isolated caller environment for repeat
   fixture builds; it is local fixture data, not an HTTP resource.
4. Set `TYSE_P13_OUTPUT` to a new disposable output directory to retain PDF
   evidence and `preview-observations.json` alongside P13's reports.
5. Run `go test ./internal/cli -run '^TestRealPDFCLIMilestone$' -count=1 -timeout=480s -v`.

The deterministic suite separately verifies initial/no-PDF status, immutable
ranges/HEAD/ETags, failed-build preservation, full initial/reconnect snapshots,
restart reconstruction, bounded slow-client mailboxes, unavailable-state recovery,
loopback/host/origin/method restrictions, arbitrary-file/candidate rejection,
historical corruption/symlinks and orderly shutdown. `serve` leaves a disposable
workspace byte-for-byte unchanged and launches no subprocesses.

Browser smoke testing uses the retained fixture with the installed browser, actual
published chapter PDFs and a separate CLI build process. Observe success, source
edit/republication, a deliberate renderer failure, refresh, SSE disconnect and
server restart. The browser's native viewer remains opaque; preserving zoom or
scroll position across a new PDF is not claimed. A direct PDF link remains
available if inline viewing is disabled.

The qualification report records actual results and host/browser scope. No
browser matrix, generic pagination or new HTML/CSS profile is implied. P7/P11's
unwrapped `pre`, generated markerless ToC and authored-list exclusion remain in
force. Large-document memory/retention tuning and Hugo watching/build scheduling
remain later work.

## Results — 2026-12-10

The full real-tool regression suite passed with zero skipped tests; the final
race suite, vet and build passed. The separate preview process produced **19**
checked status/PDF observations. The base, edited-source and derived-design PDFs
all contain two validated pages. All 145 ordinary website files matched their
baseline. Inventories confirm 471 original site files (including 33 Git metadata
files), 1,303 cached theme files and all recorded tool/source-font bytes unchanged.

The in-app browser wrapper visibly updated from failure to a new real publication,
then retained that PDF ID on controlled renderer failure. Refresh, page reload,
disconnection warning and restart reconnection were observed. **Native PDF visual
display remains unqualified:** the in-app browser showed a blank dark PDF area,
including a control served without preview headers. Firefox automation did not
provide reliable display evidence, and Safari computer use was not approved.
PDF14's full visual gate remains open. See `browser-smoke.json` for the precise
observations and limitations; no successful native pixel display is claimed.

Evidence files:

- `report.json`: check commands/results, exact tool/font hashes, original-file
  inventories, PDF hashes/page counts and qualification limits.
- `integration-tests.txt`, `race-tests.txt`: real-tool and final race results.
- `preview-observations.json`: 19 separate-process HTTP observations.
- `browser-smoke.json`: observed wrapper states and the remaining visual gate.
- `browser-build.json`, `browser-failed-build.json`: real build/publication and
  controlled renderer failure used during the wrapper smoke test.

Absolute paths in these evidence subsets use `$P14_WORK`, `$TEST_TMP`, `$ADAPTER`,
`$GO`, `$P7_RUN`, `$QUALIFIED_HUGO`, `$ORIGINAL_SITE`, `$OINK_CACHE` and `$BODY_FONT`.
Exact opaque identifiers and digests are preserved. No binary PDFs/fonts are
checked in. All disposable HTTP listeners were stopped after qualification.
