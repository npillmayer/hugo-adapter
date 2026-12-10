# Hugo-to-PDF CLI workflow

`tyse-hugo` provides the one-shot PDF workflow through a urfave/cli v3 executable.
All commands take the global `--adapter-config FILE` and `--format text|json`
options. Relative settings paths are resolved from the caller's directory; there
is no parent-directory search. Path arguments to configuration commands are also
caller-relative, then saved as absolute paths. Ordinary saved relative paths
remain settings-file-relative. Running from the site directory is unnecessary.

The runtime tools are qualified Hugo, fontfind, TySE and qpdf. `build` needs Hugo,
TySE and qpdf. Fontfind, discovery catalogs and original font source files are
needed when planning a new font candidate; ordinary builds use accepted captured
bytes without consulting those discovery inputs. `prepare` needs the current
Hugo context and an existing validated assembly, but launches neither a Hugo
build nor downstream executables. `assemble` performs assembly only.

## Configure intent and review prerequisites

This example uses disposable site/theme copies and external adapter storage.
Substitute real paths to the qualified binaries and design definitions. Initial
Hugo configuration/inspection/overlay details remain documented in the repository
[README](../README.md) and [architecture](OINK-INTEGRATION.md).

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml configure site \
  --source /scratch/site --environment development \
  --hugo-executable /tools/hugo --hugo-config hugo.yaml \
  --work-dir /scratch/work --integration-dir /tools/hugo-adapter/integration/oink \
  --prepare-assembly --git-info=false \
  --set-env 'HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> /scratch/oink'
tyse-hugo --adapter-config /scratch/adapter.yaml configure publication book \
  --root /book --language en --page-template book-a5
tyse-hugo --adapter-config /scratch/adapter.yaml configure proof chapter-2 \
  --publication book --include /book/02-structure --root-content omit --toc=true
tyse-hugo --adapter-config /scratch/adapter.yaml configure use chapter-2

tyse-hugo --adapter-config /scratch/adapter.yaml configure design book-a5 \
  --file /tools/hugo-adapter/print-designs/book-a5/design.json
tyse-hugo --adapter-config /scratch/adapter.yaml configure publication book \
  --print-design book-a5
tyse-hugo --adapter-config /scratch/adapter.yaml design inspect

tyse-hugo --adapter-config /scratch/adapter.yaml configure tool tyse \
  --executable /tools/tyse --tool-timeout 45s
tyse-hugo --adapter-config /scratch/adapter.yaml configure tool fontfind \
  --executable /tools/fontfind --tool-timeout 45s
tyse-hugo --adapter-config /scratch/adapter.yaml configure tool qpdf \
  --executable /tools/qpdf --tool-timeout 30s
tyse-hugo --adapter-config /scratch/adapter.yaml configure fonts \
  --catalog fontconfig=/scratch/saved-font-catalog.txt

tyse-hugo --adapter-config /scratch/adapter.yaml inspect
tyse-hugo --adapter-config /scratch/adapter.yaml hugo plan
tyse-hugo --adapter-config /scratch/adapter.yaml hugo apply PLAN_ID

tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan
tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan show CANDIDATE_ID
tyse-hugo --adapter-config /scratch/adapter.yaml fonts apply CANDIDATE_ID
```

`PLAN_ID` and `CANDIDATE_ID` must be the full returned IDs. There is no implicit
"latest candidate" application. Configuring a proof/design does not select fonts
or apply a Hugo overlay. A print-design change by itself does not change Hugo's
assembly identity; changes to proof selection or Hugo context require an explicit
new verified overlay when the existing applied plan no longer matches.

`configure design NAME --file FILE` explicitly accepts the current definition's
byte pin after validating its base chain and asset pins. It does not repair pins
inside the author's definition. The first design registration initializes the
optional pipeline extension with executable names `tyse`, `fontfind`, `qpdf` and
the agreed `high-or-moderate-v1` policy. Registration never performs discovery or
accepts fonts. `configure publication NAME --print-design DESIGN` selects a
registered design for that publication. `design inspect [NAME]` resolves either
that named design or the active proof's design and reports inherited sources,
resolved geometry, ordered styles and effective requirements.

For a derived design, register its own definition and select its name. Font
acceptance is scoped to the publication/design pair. Switching to a derived name
therefore requires its own explicit font application even when its requirements
happen to match the base. Returning to a previously accepted compatible pair
reuses that set.

`configure tool NAME` accepts `--executable`, `--tool-timeout`, repeated
`--set-env NAME=VALUE`, `--unset-env NAME`, and `--inherit-env NAME`. Only explicitly
provided fields are changed. Bare executable names are resolved through absolute
entries in the captured tool environment's PATH; no ambient fallback is used.
Public settings/status output redacts environment values.

`configure fonts --catalog PROVIDER=PATH` replaces the ordered catalog list;
repeat the flag for multiple catalogs. `--clear-catalogs` supports designs whose
requirements use explicit paths. The current policy can be named explicitly with
`--policy high-or-moderate-v1`: HIGH/MODERATE matches still require explicit apply,
LOW is rejected, and explicit paths do not acquire an invented confidence score.

## Prepare, build and repeat

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml assemble
tyse-hugo --adapter-config /scratch/adapter.yaml prepare
tyse-hugo --adapter-config /scratch/adapter.yaml build --timeout 2m
tyse-hugo --adapter-config /scratch/adapter.yaml status
```

The separate `assemble`/`prepare` steps expose intermediate results for inspection.
Once the overlay and fonts are accepted, `build` performs all three steps itself:
a fresh Hugo assembly, portable preparation, and supervised TySE/qpdf publication.
It does not apply an overlay, discover fonts, refresh a catalog, accept a candidate
or repair a design pin. Missing/stale prerequisites produce actionable errors.

`prepare` rejects an assembly from a different plan or one whose observed source
bytes have changed. `build` regenerates that assembly. Content edits alone can
therefore be followed by another `build`, using exactly the accepted mapping and
font bytes. Outputs remain in immutable managed artifacts; the result's
`artifacts.pdf` is the published PDF location, not a mutable `latest.pdf` export.
On failure it can identify the previous successful PDF, while `published` is false.

To reevaluate font discovery deliberately:

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan
# Or explicitly refresh one configured provider before planning:
tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan --refresh-catalog macos
tyse-hugo --adapter-config /scratch/adapter.yaml fonts plan show CANDIDATE_ID
tyse-hugo --adapter-config /scratch/adapter.yaml fonts apply CANDIDATE_ID
```

Refresh uses the already-qualified provider API and requires an unambiguous
configured catalog for that provider. Planning preserves the accepted set.
Applying a reviewed ID retains those exact candidate bytes; it does not rediscover.

## Results, failures and recovery

The JSON result envelope uses schema version 1. `hugo_processes`
contains Hugo summaries; `tool_processes` contains
downstream executable locations and summaries without raw logs or environment
values. `data` is command-specific:

| Command | Data |
| --- | --- |
| `design inspect` | Definition pin, resolved revision and complete resolved design evidence |
| `fonts plan`, `fonts plan show` | Retained candidate reference, review, confidence and difference from accepted fonts |
| `fonts apply` | Accepted reference, target, requirements, policy and reviewed faces |
| `prepare`, `build` | Operation receipt, selected pipeline state/revision, publication result and artifact locations |
| `status` | Existing assembly observations plus desired pipeline, accepted fonts, prepared input, latest operation/render attempt and displayed PDF provenance |
| `recover` | Recovered retained render state; subsequent `status` shows the operation receipt |

Text output uses these same stage identities. Status performs no tool launches.
`matches_last_request` compares desired settings/environment with the last
registered pipeline recipe. The render's `pdf_matches_latest` compares the PDF to
that registered request/attempt. Neither certifies that live external files are
unchanged: `external_freshness` explicitly remains `not-rechecked`. A new build
rechecks those files. `operation_status` also accounts for a terminal renderer
record if a crash prevented the final advisory operation receipt from being saved.

Exit codes:

| Exit | Meaning |
| --- | --- |
| 0 | Completed operation/observation |
| 1 | Unclassified operation failure |
| 2 | Invalid command arguments/settings edit |
| 3 | Missing/stale prerequisites, supersession, ownership/integrity/revision conflict |
| 4 | Supervised child-process failure |
| 5 | Assembly/preparation/PDF pipeline validation failure |
| 6 | Other local I/O/reporting failure |
| 124 | Timeout |
| 130 | Cancellation |

Build/prepare/font-plan timeout and cancellation retain distinct result statuses.
The child exit/status remains in its process summary; raw stdout/stderr is private
retained evidence. The latest operation records failure even when it happens
before a renderer starts. A previously published PDF and valid prepared input
remain selected when later work fails. A failed operation before any success does
not fabricate a PDF.

Positive preparation/publication checks run under the workspace/settings locks.
They recheck the applied plan's live observation, source digest, selected assembly,
design pins and accepted font selection. Settings file identity/modification time
also detect CLI saves away and back to identical bytes. Another request or attempt
cannot supply a newer revision to an older completion. These are conservative
observations and cooperative locks, not an atomic filesystem snapshot or a defense
against arbitrary noncooperating edits between observations.

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml recover
```

Recovery is explicit. It refuses to interrupt a live workflow or renderer holding
its job lease, marks abandoned work interrupted, and preserves committed PDFs.
It never adopts leftover candidate output. A terminal PDF remains authoritative
if a crash occurred before its final operation receipt.

## Browser preview

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml serve
# In another terminal, after edits:
tyse-hugo --adapter-config /scratch/adapter.yaml build
```

`serve` opens a loopback HTTP listener at `127.0.0.1:1314` and prints its
`http://127.0.0.1:1314/preview` URL to stderr. Open that URL in your browser.
Use `--listen 127.0.0.1:0` for an available port, or an explicit IPv6 loopback
address such as `[::1]:1314`. Use the printed origin exactly. Non-loopback
addresses and DNS names are rejected. The workspace must already exist and be
owned by these adapter settings; serving never initializes or adopts storage.

The wrapper embeds the browser's PDF viewer and offers an **Open PDF** link.
It observes committed state every 500 ms (`--poll-interval`, 50 ms–1 minute),
then sends complete status snapshots over SSE. A separate CLI process can publish
updates. Failure/status changes preserve the displayed PDF; only a new committed
PDF identity navigates the viewer. First-run failure shows no PDF. Reconnection,
the **Refresh status** button and server restart reconstruct last success and
latest recorded attempt. Browser zoom/scroll retention across PDF replacements
is not guaranteed.

Preview reports retained build status, not whether live source files are current.
It stays attached to the workspace selected when it started; restart `serve` if
you change `workDir`. It does not watch Hugo output, run tools, discover fonts,
schedule builds or recover interrupted jobs. Use `recover` explicitly when needed.
If committed state cannot be read, it reports unavailable status and leaves the
last observed viewer in place. A disconnected browser clearly marks its status
as potentially out of date.

PDF URLs are `/pdfs/GENERATION_ID/document.pdf`. Each URL and every subsequent
range request identify the same verified retained bytes, including after a later
publication or server restart. Historical PDFs become eligible only through
committed selections; arbitrary workspace files and unselected candidates are
not HTTP resources. No mutable `document.pdf` endpoint is provided.

Ctrl-C/SIGTERM closes streams and the listener. The final CLI result is written
once to stdout (JSON when requested), with the existing cancellation exit 130.
Startup notification stays on stderr, keeping stdout machine-readable. HTTP
status exposes only stage IDs and safe status fields, not settings, process
environments, filesystem paths or raw tool logs. See the
[preview qualification](qualification/p14/README.md) for repeatable tests and
the browser smoke result. Native PDF visual display remains an open acceptance
check; the in-app browser showed a blank PDF area, including a minimal HTTP control.

## Qualification

The executable acceptance entry point is `TestRealPDFCLIMilestone`; see
[the CLI qualification guide](qualification/p13/README.md) for opt-in fixture
paths, commands, tool identities and retained PDF evidence. The rendering
profile and qpdf validation policy are deliberately bounded: authored lists are
excluded, `pre` does not wrap, and structural PDF validation is not visual proof.
