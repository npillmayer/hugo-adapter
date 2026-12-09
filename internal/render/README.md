# One-shot rendering and PDF publication

P12 consumes a retained P11 project. `render` materializes private inputs, runs
TySE, captures a candidate and validates its bytes. `app.Renderer` registers and
finishes attempts against the selected request. Neither package discovers fonts,
runs Hugo, reads live author designs, edits source files or serves a preview.

## Calling the API

1. Register a request with `app.Stages.Begin`, then select its captured project
   using `app.Preparer.Prepare` (or explicitly select an existing retained project).
2. Call `app.Renderer.Render(ctx, revision, request, render.Options{...})` with
   resolved absolute TySE and qpdf executable paths, positive time budgets and
   explicitly captured environments. Zero budgets default to two minutes for
   TySE and 30 seconds for each qpdf operation. No ambient environment is inherited.
3. Use `Renderer.Status` to distinguish the latest request/prepared project/attempt
   from the displayed PDF and its originating request/prepared project.
4. Read the selected PDF with `render.ReadPDF`, which verifies its retained
   provenance and byte digest. A candidate reference returned by `Render` is not
   evidence that publication succeeded: check `Published` or the committed state.

`pipeline.tools.qpdf` is an optional settings entry with the same executable,
timeout and process-environment fields as TySE/fontfind. Omission preserves old
assembly/font workflows; rendering requires a concrete validator. P13 wires
settings resolution, executable lookup and CLI commands to this API. These APIs consume
an explicitly registered request; P13 also owns saved-settings/desired-state
freshness and choosing the intended captured project before starting it.

Configuration/input/tool-capture errors detected before registration return to
the caller without selecting an attempt. The caller should register the new
request first and surface those synchronous errors; it must not describe a
preflight failure as a completed render. Once registered, launched attempts have
a durable running/terminal status as described below.

`render.Start` is the lower-level allocation boundary. `Session.Running` supplies
an immutable launch record. Hold `Session.WithLease` across selecting the running
attempt, its single `Run` call, retaining its outcome and publication. Close the
session afterwards. `app.Renderer` performs that protocol.

## Inputs, process supervision and evidence

Each attempt gets an owned `jobs/generation-…/output/` directory:

```text
project/                  private copies of the complete P11 bundle
candidate/document.pdf    TySE output, outside its inputs
validation/document.pdf   exact captured bytes checked by qpdf
```

The immutable stage graph is never passed as a process output destination. The
adapter constructs all input/output arguments; arbitrary extra render flags and
external output paths are not accepted. The portable input graph is checked before
launch and after rendering/validation. Editing live font/design sources cannot
change those captured bytes; modifying job input copies rejects the result.

Launch evidence binds the request, prepared reference, project generation,
assembly/design/accepted-font references, descriptor SHA-256, tool hashes,
argument order, working directory, environment identities and time budgets.
Environment values are not serialized. Raw stdout, stderr, launch errors and
validation/publication error details stay in private inventoried files. Public
status contains sanitized diagnostics. Tool hashes are rechecked before and after
each invocation. They identify executable bytes, not the entire OS/interpreter/
dynamic-library environment or a cryptographically authenticated tool distribution.

The existing process supervisor runs explicit commands without a shell, enforces
per-command timeouts and bounded logs (4 MiB stdout, 256 KiB stderr), and cleans up
the process group. Success requires a started process, exit zero, complete cleanup
and no truncated logs. TySE's human-readable completion message is never parsed.
The separately qualified P7/P11 consumer profile still applies; P12 does not qualify
an arbitrary newly built TySE binary or expand the authored-list profile.

## PDF validation

Runtime dependency: **qpdf**, qualified here at **12.4.3**. The
`qpdf-structural-v1` policy requires:

- A stable regular candidate file, currently bounded to 32 MiB by the shared
  resource reader; symlink components are rejected.
- A PDF signature and final `%%EOF` marker, followed by full structural checks.
- `qpdf --check` on the captured validation copy, with exit **0** and complete
  supervision. Warnings/recovery (including exit 3) are failures.
- `qpdf --show-npages` on the same bytes, with exit 0 and a strictly numeric,
  positive page count. No expected chapter page count is hardcoded in production.
- An unchanged validation-copy digest and unchanged prepared inputs afterwards.

qpdf checks PDF syntax/structure; its own help explicitly excludes page-content
semantics. This policy does not prove visual correctness, glyph coverage,
accessibility or successful layout of every future document. Those remain separate
qualification/typesetter concerns. There is no prefix-only fallback if qpdf is
missing or fails. PDF records retain the digest, page count, process summaries,
validator invocations and logs; readback checks their relationship to the exact
prepared project and output bytes without executing tools again.

## Publication, failure and recovery

The running attempt is selected before launching TySE. A terminal attempt and any
validated candidate PDF are retained first. One compare-and-swap of the existing
pipeline-state reference then selects both attempt and PDF. Readers see either the
old complete selection or the new complete selection. This is atomic visibility,
not a promise of directory-entry durability through power loss.

Failure keeps the previously published PDF and the selected prepared input. A
request without a successful PDF continues to have none. Cancellation stops
external work but does not suppress recording its terminal failure: short storage
operations use a detached context, guarded by the same request and revision.
A newer request, a same-request competing attempt, or an away-and-back request
change prevents an old completion/failure from changing the current selection.
Retained successful candidates that lose this race remain unselected evidence.

A PDF-retention/publication failure records a failed attempt if storage remains
usable. If storage itself prevents that status write, the API reports the error;
it cannot claim a durable update. Once storage is available, `Renderer.Recover`
can mark the still-running record as interrupted. Its OS job lease prevents it
from recovering an active adapter owner. Recovery never adopts an orphan candidate
or claims that an orphan process was cleaned up. Any remaining child output stays
inside that uncommitted job. A successful PDF from an earlier request remains
selected. The CLI exposes explicit `recover`; future preview startup can use the same API;
P12 does not start a daemon, watcher or automatic job scheduler.

## Tests

Deterministic tests share disposable P11 inputs and inject bounded process results
for failure/publication/concurrency controls. Separate tests exercise real process
launch failure, timeout and cancellation. `TestRealPDFValidator` uses real qpdf on
valid, malformed, truncated and zero-page PDF fixtures. `TestRealPDFPublication`
runs the copied Markdown → Hugo → preparation → TySE → qpdf → publication workflow
for base, derived and control cases and an actual pagination failure. See the
[qualification record](../../doc/qualification/p12/README.md) for opt-in inputs.
