# Using hugo-adapter

Build selected Hugo content into a validated TySE PDF while keeping the same
Markdown sources for the website. Authors configure a proof, explicitly accept a
Hugo overlay and font set, then build and preview committed output.

## Build the command

Use Go 1.25 or newer. External Hugo, fontfind, TySE and qpdf executables are
configured separately; see the [qualified inputs](doc/OINK-INTEGR-PLAN.md#qualified-context).

```sh
GOTOOLCHAIN=local GOWORK=off go build -o /tmp/tyse-hugo ./cmd/tyse-hugo
/tmp/tyse-hugo --help
```

Follow the [first-use CLI example](doc/PIPELINE-CLI.md) to create settings, select
chapter 2, register a pinned print design, configure tools/catalogs, and explicitly
plan/review/apply the overlay and fonts. Keep settings, work storage and integration
assets outside authored site content. Qualification uses disposable site copies.

## Build, inspect and preview

After setup:

```sh
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml build
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml --format json status
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml serve --listen 127.0.0.1:0
```

Open the printed URL. Run another `build` in a separate terminal after edits.
Build reuses accepted font bytes; preview does not watch sources or schedule work.
Failures preserve the previous PDF and report that the latest request failed.
Native PDF display depends on the browser, and the desktop visual acceptance gate
remains open; see [preview usage and limits](doc/tyse-live-pdf-preview.md).

Use `assemble` for HTML/manifest/resources only, `prepare` for a portable project
without rendering, and explicit `recover` for abandoned work. To reevaluate fonts:

```sh
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan show CANDIDATE_ID
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml fonts apply CANDIDATE_ID
```

Always use the full reviewed ID. Configuring intent, applying an overlay and
accepting fonts are separate operations. Missing/stale prerequisites block a
build instead of being silently repaired.

`--adapter-config` defaults to `./tyse.yaml` without parent-directory search.
CLI paths are caller-relative; saved paths are settings-file-relative. JSON
operation results use stdout; progress and preview startup use stderr. Raw retained
logs/config may contain private values and should not be published.

## Find the right guide

| Task | Guide |
| --- | --- |
| Configure a complete workflow | [CLI examples](doc/PIPELINE-CLI.md) |
| Use the external OINK templates | [Assembly package](integration/oink/README.md) |
| Create or adapt a print design | [Print designs](print-designs/README.md) |
| Call the workflow from Go | [app](internal/app/README.md), [cli](internal/cli/README.md) |
| Edit settings or inspect/plan Hugo | [project](internal/project/README.md), [hugo](internal/hugo/README.md), [plan](internal/plan/README.md) |
| Capture package/output resources | [integration](internal/integration/README.md), [assembly](internal/assembly/README.md), [resources](internal/resources/README.md) |
| Capture fonts/design/project | [fontset](internal/fontset/README.md), [printdesign](internal/printdesign/README.md), [preparation](internal/preparation/README.md) |
| Render or serve committed PDFs | [render](internal/render/README.md), [preview](internal/preview/README.md) |
| Use contracts, storage or supervision | [contract](internal/contract/README.md), [workspace](internal/workspace/README.md), [pipeline](internal/pipeline/README.md), [process](internal/process/README.md) |
| Write isolated tests | [testfixture](internal/testfixture/README.md), [qualification](doc/qualification/README.md) |
| Review boundaries and open points | [Architecture](doc/OINK-INTEGRATION.md), [delivery status](doc/OINK-INTEGR-PLAN.md) |

Go examples importing `internal` packages must live within this module's import
boundary. Read API comments with `go doc ./internal/app` or the relevant package.

## Run checks

```sh
GOTOOLCHAIN=local GOWORK=off go test ./...
GOTOOLCHAIN=local GOWORK=off go test -race ./...
GOTOOLCHAIN=local GOWORK=off go vet ./...
```

Ordinary tests use temporary inputs and helper processes. HTTP tests need loopback
listener permission. Real-tool tests require explicit fixture variables and copy
original inputs before invoking tools. Offline runs need cached dependencies;
use the [qualification guide](doc/qualification/README.md) for opt-ins and examples.
