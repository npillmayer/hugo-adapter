# Accepted font sets

P10 supplies the internal font workflow. `fontset.Service` supervises the external
fontfind executable through `internal/process`; `app.Fonts` connects it to saved
adapter settings and captured P9 designs. No fontfind or renderer library is
linked into the adapter. CLI wiring remains P13.

## Operations

- `Plan(ctx, Options)` collects into a fresh owned job, validates the result and
  retains a candidate. It returns an initial/changed/unchanged review and never
  selects an accepted set.
- `ReadPlan(ref)` verifies the retained design, requirements, report, mapping,
  fonts and review without consulting their original paths.
- `Apply(ctx, target, currentDesign, policy, candidate, guard)` applies those
  exact retained bytes. It checks current requirements and policy, then updates
  one accepted reference under the workspace lock with an optimistic revision
  check. `app.Fonts.Apply` also checks the settings revision under its file lock.
- `Reuse(target, currentDesign, policy)` verifies and returns the complete accepted
  mapping and files. It takes no tool/catalog/environment input and invokes no
  discovery, collection, refresh, download or FontTools process.
- `Current(target)` reads the selected set; `OpenAccepted(ref)` opens an older
  retained set. `Accepted.Files()` and `Accepted.Review()` return copies.
- `Refresh(ctx, tool, "macos")` runs only the explicitly selected host provider
  into a fresh `font-catalogs` snapshot. Pass that snapshot explicitly to `Plan`.
  Refresh does not change author catalogs, settings or accepted fonts.

The target is a publication/design-name pair, independent of proof selection.
Content changes and spacing-only design edits reuse the accepted bytes when
effective requirements and policy agree. Requirements drift returns `ErrOutdated`;
absence returns `ErrNotAccepted`. Corruption and missing files fail without
substitution. Old candidates and accepted sets are retained; there is no pruning.

`app.Fonts` loads the active proof's publication and captures the currently pinned
design. Its optional refresh argument replaces exactly one configured provider's
catalog for that planning operation. Ambiguous or unconfigured refresh providers
are rejected. `RefreshCatalog` exposes a separate refresh operation. These calls
do not modify global render state or publish a PDF; P11/P12 select captured inputs
for a render independently.

## Explicit policy and qualified inputs

The initial named policy is `high-or-moderate-v1`. Every discovered match must be
HIGH or MODERATE; LOW, unknown confidence and no match reject the candidate.
Explicit paths have no match confidence. Both kinds require explicit application.
There is no default policy or invented numeric score. The complete raw collection
report preserves source provenance and explanations; the review preserves role
order, selected attributes, confidence, paths and ordinary file-byte SHA-256.

Within the existing `pipeline` settings, for example:

```yaml
fonts:
  acceptancePolicy: high-or-moderate-v1
  catalogs:
    - provider: fontconfig
      path: catalogs/project-fonts.txt
```

Saved `fontconfig` and `macos` catalogs are supported. Any `find` requirement
needs explicit catalogs; the adapter never falls back to fontfind's implicit
catalog location. Copied catalogs must reference absolute local font sources so
their meaning survives relocation into the job. Paths are read only while planning.
The macOS refresh command reports its provider as `macos-catalog`; the adapter
normalizes that wire distinction while settings use `macos`. Its explicit process
environment must include `/usr/sbin` in PATH for `system_profiler`.

The current consumer profile admits static, single-face TrueType. The gate checks
SFNT bounds, required tables and basic metrics/glyph extents; it rejects collection,
CFF, variable, color and bitmap representations. It is not a full font parser,
shaping test or content-coverage guarantee. P11/P12 still validate and render the
actual content. Face/axis preparation requests, downloads, cache use, pruning and
FontTools execution are not enabled. The adapter does not infer those capabilities
from a requirements file.

Every fallback and rule survives, even if the current chapter never uses it.
The adapter captures `fonts.yaml` and its entire referenced font closure; it does
not rely on fontfind ownership metadata. Font filenames must bind the captured
bytes through fontfind's ordinary SHA-256 convention. A successful process is
necessary but insufficient: a complete consistent report, mapping, policy and
font profile must all pass. A late collector error cannot activate published
partial output.

JSON reports have a separate strict decoder because fontfind deliberately emits
null matches/attributes; adapter contracts retain their stricter null rules.
Both reject duplicate/unknown fields and trailing documents. YAML requirements
and mappings reject aliases, duplicate keys and unknown fields. Reports/YAML are
bounded to 4 MiB, requirements to 256 roles, catalogs to 16, individual fonts to
32 MiB and the captured mapping/font payload to 128 MiB.

See [P10's implementation record](../../doc/OINK-INTEGR-PLAN.md#21-p10-implementation-record--2026-12-09)
and [qualification evidence](../../doc/qualification/p10/README.md).
