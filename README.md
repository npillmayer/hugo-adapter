# hugo-adapter

TySE's Hugo integration is being implemented in phases. P0 qualified the
Hugo/OINK integration using disposable fixtures; P1 supplies settings,
contracts, and managed storage. P2 adds supervised external Hugo inspection;
P3 supplies the external OINK assembly package and member DOM normalization.
P4 adds verified overlay planning and application to adapter-owned storage.
P5 executes, validates, captures, and promotes one-shot assemblies.
P6 supplies the `tyse-hugo` CLI using **urfave/cli v3.14.0**, with disposable
end-to-end milestone tests. P7 qualifies the downstream chapter-2 handoff with
unwrapped preformatted content. P8 adds optional pipeline settings, shared byte
digests/process supervision, retained stage records and atomic pipeline-state
transitions. P9 resolves and captures pinned base and derived print designs,
including the qualified [book-a5 and my-book examples](print-designs/README.md).
P10 adds explicit font planning/application, isolated catalog refresh and
persistent reuse of accepted mappings and font bytes. P11 produces and validates
portable prepared projects with captured design inputs. P12 adds supervised
one-shot rendering and atomic PDF publication. P13 integrates design/font
configuration, explicit font acceptance, preparation, build, status and recovery
into the CLI. P14 adds a loopback browser preview of committed PDFs and build
status, with immutable PDF URLs and SSE updates from separate build processes. See the
[Hugo-to-PDF CLI workflow](doc/PIPELINE-CLI.md).

Use Go 1.25 or newer. The adapter's toolchain requirement is independent of
the example site's Go 1.27.4 requirement. Direct dependencies are
`gopkg.in/yaml.v3 v3.0.1`, `golang.org/x/mod v0.30.0` (module-file parsing),
`golang.org/x/net v0.49.0` (HTML parsing), and `github.com/urfave/cli/v3 v3.14.0`.
There are no Hugo-library or renderer dependencies.

```sh
GOTOOLCHAIN=local GOWORK=off go build ./...
GOTOOLCHAIN=local GOWORK=off go test -race ./...
GOTOOLCHAIN=local GOWORK=off go vet ./...
```

Ordinary tests use temporary directories and helper processes; they do not
launch Hugo or access the example site. Explicitly enabled integration tests
copy their inputs before invoking Hugo. Persistent project state is not created
by the build/test commands.

Build the executable outside the source tree:

```sh
GOTOOLCHAIN=local GOWORK=off go build -o /tmp/tyse-hugo ./cmd/tyse-hugo
/tmp/tyse-hugo --help
```

For a qualified disposable site and OINK copy at `/tmp/tyse-demo/site` and
`/tmp/tyse-demo/oink`, and the repository's absolute integration-package path:

```sh
export GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off
export HUGO_MODULE_WORKSPACE=off HUGO_MODULE_PROXY=off

/tmp/tyse-hugo --adapter-config /tmp/tyse-demo/adapter.yaml configure site \
  --source /tmp/tyse-demo/site --hugo-executable /absolute/path/to/hugo \
  --hugo-config hugo.yaml --environment development \
  --work-dir /tmp/tyse-demo/work \
  --integration-dir /absolute/path/to/hugo-adapter/integration/oink \
  --prepare-assembly --git-info=false \
  --clock 2026-12-04T12:00:00Z --base-url https://example.test/manual/ \
  --set-env 'HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> /tmp/tyse-demo/oink'

cd /tmp/tyse-demo
/tmp/tyse-hugo --adapter-config adapter.yaml configure publication starter-book \
  --root /book --language en --root-content include --page-template book-a5
/tmp/tyse-hugo --adapter-config adapter.yaml configure proof chapter-2 \
  --publication starter-book --include /book/02-structure \
  --root-content omit --toc=true
/tmp/tyse-hugo --adapter-config adapter.yaml configure use chapter-2
/tmp/tyse-hugo --adapter-config adapter.yaml inspect
/tmp/tyse-hugo --adapter-config adapter.yaml hugo plan --details
# Substitute the verified plan ID printed above:
/tmp/tyse-hugo --adapter-config adapter.yaml hugo apply PLAN_ID
/tmp/tyse-hugo --adapter-config adapter.yaml assemble
/tmp/tyse-hugo --adapter-config adapter.yaml status
```

`--prepare-assembly` creates an owned immutable base JSON input next to the
external settings file (`adapter.yaml.inputs/`) and selects it before planning.
It sets the resource cache under `work/cache/hugo-resources`. `--git-info=false`
is an explicit policy for copies without Git history; it is not a build default.
Keep this settings file outside the source, integration package and `workDir`.
No manual Hugo overlay editing is needed. Changing `workDir` requires preparing
the cache input again. `--clock` and `--base-url` are saved context, not assembly
overrides. Keep the inherited environment stable between plan/apply/assemble.

`--adapter-config` defaults only to `./tyse.yaml`; parent directories are not
searched. Relative CLI filesystem paths use the invocation directory; saved
paths use the settings-file directory. Hugo config filenames/config directories
remain source-relative. Repeat `--include` for multiple chapters, or use `--all`
to replace that selection. Creating/editing a proof does not activate it.

`--format json` returns one schema-version-1 result with `exit_code`, operation
`data`, `diagnostics` and separate `hugo_processes` statuses. Progress/warnings
use stderr; environment values are redacted. Explicit help/version remain text.
`hugo plan show PLAN_ID --details` reads the exact retained overlay. `status`
launches no Hugo and labels external freshness as not rechecked. A changed
desired proof requires planning/application before bare `assemble` can run.
See section 13 of [the plan](doc/OINK-INTEGR-PLAN.md) for the exit-code contract.

To reproduce the entire workflow, including fixture copying, run:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P6_HUGO=/absolute/path/to/hugo \
  TYSE_P6_SITE=/absolute/path/to/tyse-docs \
  TYSE_P6_OINK=/absolute/path/to/oink \
  TYSE_P6_REPORT=/tmp/tyse-p6-acceptance.json \
  go test ./internal/cli -run '^TestRealCLIMilestone$' -v -count=1 -timeout=8m
```

This compiles a temporary executable, copies the site/theme/package, and records
commands, IDs and checks. No Hugo invocation targets the original site. The
disposable source copy may acquire Hugo's empty `.hugo_build.lock`; authored
inputs stay unchanged. Dependencies must already be available for offline runs.

The internal packages provide these boundaries:

- `internal/project`: strict adapter YAML, comment-preserving typed edits,
  explicit proof activation, desired-request resolution, and optimistic saves.
- `internal/contract`: versioned request/manifest types, independent identity
  types, exact JSON contracts, and deterministic member anchors.
- `internal/workspace`: ownership checks, inventory-verified artifacts, fresh
  generations/jobs, atomic file/reference replacement, and writer locks.
- `internal/process`: shared explicit command execution, cancellation/descendant
  cleanup, bounded private diagnostics and captured executable/invocation identities.
- `internal/hugo`: source inventory, shared process supervision, version-qualified
  config/mount probes, redacted reports, private evidence, and freshness checks.
- `internal/integration`: versioned local package inventory, compatibility,
  upstream bindings, claimed paths, and format/locator metadata.
- `internal/plan`: deterministic overlays, exact candidate verification,
  retained review data, freshness checks, and atomic plan application.
- `internal/assembly`: strict manifest/HTML agreement, member DOM normalization,
  and validation of captured publication bytes.
- `internal/resources`: publication URL mapping, bounded CSS dependency traversal,
  PNG/JPEG and font-file capture, with explicit unsupported-feature failures.
- `internal/app`: verified-plan launch, source observation, immutable assembly
  results, and atomic promotion that respects the latest registered request;
  separate PDF-stage state transitions preserve accepted inputs and prior PDFs.
- `internal/printdesign`: strict local design definitions, pinned inheritance and
  assets, explicit replacement/CSS order, portable immutable capture and concrete
  TySE template arguments. It performs no discovery or rendering.
- `internal/fontset`: explicit collection candidates, HIGH/MODERATE acceptance,
  static TrueType qualification, atomic application and complete font reuse;
  separate provider refresh. See the [font workflow](internal/fontset/README.md).
- `internal/preparation`: versioned assembly transformation, bounded HTML/CSS
  admission, complete portable projects and independent relocated validation.
  See the [preparation profile and API](internal/preparation/README.md).
- `internal/render`: supervised TySE invocation, structural qpdf validation and
  retained PDF provenance. Application orchestration publishes current results
  atomically and preserves the previous PDF on failure. See the
  [rendering API and policy](internal/render/README.md).
- `internal/pipeline`: typed, versioned captured-design/font/prepared/render/PDF
  records, byte inventories and verified retained dependency graphs.
- `internal/cli`: urfave command grammar, typed edits, service orchestration,
  safe result presentation, and read-only desired/retained-state reporting.

Start settings with `project.New`, or read an existing file with `project.Load`.
`EditSite`, `EditPublication`, `EditProof`, and `Use` return new documents;
`Save` checks the loaded revision and returns the committed document. Retain
that returned document for subsequent saves. `Resolve` takes an explicit
environment snapshot and computes desired state without probing the site.
The [chapter-2 fixture](internal/project/testdata/chapter-2.yaml) illustrates
the schema; its paths are placeholders for tests, not an installed setup.

The optional `pipeline.schemaVersion: 1` extension and publication `printDesign`
field are documented in [P8's implementation record](doc/OINK-INTEGR-PLAN.md#19-p8-implementation-record--2026-12-09).
They do not change the outer settings version or assembly request identity.
`SetPipeline` and `ResolvePipeline` expose the internal settings API; dedicated
CLI commands are documented in the [PDF workflow](doc/PIPELINE-CLI.md). `configure show` redacts all tool environment
overrides. Assembly-only settings need neither downstream tools nor design files.
New consumers read P1–P6 files unchanged; older binaries reject the new optional
fields rather than silently ignoring them.

`contract.ContentDigest` is ordinary file-byte SHA-256 (`tyse/file/v1` names the
scheme outside the hash). Existing `FileRevision`/`file-…` hashes and workspace
inventories retain their original domain-prefixed meaning. Pipeline payloads have
an additional byte inventory; the TySE v1 descriptor gets no new scheme field.

Storage is initially qualified on Darwin/arm64. Locking is implemented for
Darwin and Linux; other platforms return an unsupported-write error. References
only identify stored artifacts: they do not imply that a plan was verified or
an assembly passed validation. Writes provide atomic visibility with synced
new file contents; power-loss durability and recovery remain separate work.

`hugo.Inspector.Inspect` accepts a settings document, explicit inherited
environment, and inspection options. It works before configuring an active
proof. Source-only mode launches nothing and creates no storage. Full inspection
uses the captured environment for every probe and an owned workspace for its
Hugo cache. Inspect `Coverage` even after a nil error: resolved configuration
can still be unsuitable for automatic overlay planning. A partial failure
returns a snapshot plus `ErrIncomplete` or `ErrStale`.

Snapshot JSON and formatting expose the redacted report. `Evidence()` explicitly
returns private source/probe data; `Retain()` stores both in an owned workspace.
The captured environment map is not serialized; Hugo may echo environment
values into private config/log evidence. `CheckFreshness` compares configuration
inputs and context; it neither reruns Hugo nor certifies content/template bytes.

Full probes qualify Hugo 0.170.1, explicitly ordered YAML/JSON root configs,
and explicit local module replacements with Go/Hugo workspaces disabled.
P4 adds composition and verified managed overlay inputs; dependency selection
must remain in the first root config.
TOML, config-directory composition, ordinary Go module resolution, and arbitrary
build flags return partial evidence rather than triggering dependency repairs.
English-only planning matches the initial milestone. See section 9 of
[the phased plan](doc/OINK-INTEGR-PLAN.md) for precise limits and the opt-in
real-Hugo test; [the integration design](doc/OINK-INTEGRATION.md) describes the
larger pipeline.

The [OINK package](integration/oink/README.md) contains dedicated HTML/manifest
templates, a shared selection resolver, scoped compatibility dispatchers, and
minimal CSS. `integration.Load` verifies its descriptor and file inventory;
`BindUpstream` binds the actual local OINK source. After successful Hugo output,
`assembly.NormalizeMembers` namespaces IDs/references and resolves links from
each source page's URL, returning new HTML with separate raw/final hashes.
This operation does not certify resource closure or publish an assembly result.

`app.Assembler.Assemble` provides the full P5 operation. Supply saved settings,
the inherited environment, and an explicit verified plan ID; an empty ID uses
the applied plan. It rechecks the plan, allocates a fresh destination, executes
Hugo, validates/captures output, and promotes only a still-current result.
The outcome distinguishes validated, promoted, and superseded results. Failed
runs preserve the previous `state/current-assembly.json` reference. This is an
HTML/manifest/resource package, with typesetter/PDF checks still pending.

For assembly, configure `resourceDir` as the absolute
`<workDir>/cache/hugo-resources` path in an explicit external base JSON/YAML file
and include that file in the adapter's Hugo config list **before planning**.
Keep that base file outside `workDir`. The build does not silently change a
reviewed plan's cache or content policy. The fixture-only base also disables
Git metadata because fixtures exclude repository history.
The CLI's `configure site --prepare-assembly` automates this preparation.

P5's real build and mutation controls use disposable copies:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P5_HUGO=/absolute/path/to/hugo \
  TYSE_P5_SITE=/absolute/path/to/tyse-docs \
  TYSE_P5_OINK=/absolute/path/to/oink \
  go test ./internal/app -run '^TestReal' -v -count=1
```

See section 12 of [the plan](doc/OINK-INTEGR-PLAN.md) for the qualified resource
grammar, launch restrictions, source-consistency limits, and acceptance results.

P3's opt-in real build test uses only disposable copies:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P3_HUGO=/absolute/path/to/hugo \
  TYSE_P3_SITE=/absolute/path/to/tyse-docs \
  TYSE_P3_OINK=/absolute/path/to/oink \
  go test ./internal/integration -run '^TestRealOINKAssembly$' -v -count=1
```

See section 10 of [the plan](doc/OINK-INTEGR-PLAN.md) for the controls and scope.
The test's overlay composition is fixture code, not a production planner.

`plan.Service.Create` takes a saved settings-file path, explicit inherited
environment, and inspection options. It inspects an unaugmented base, stages
immutable overlay bytes, and verifies those exact bytes through Hugo.
`Read` returns retained review data plus applied/unapplied state, without
claiming cached evidence is fresh. `Apply` takes an explicit verified plan ID,
reloads settings, reprobes the candidate, rechecks inputs under writer locks,
and atomically selects `state/active-plan.json`. It does not edit site files
or launch an assembly. An environment snapshot must be supplied again; raw
private probe evidence may contain sensitive values and is not public output.

P4's opt-in tests copy the site, OINK, and integration package into temporary
directories before probing or mutating inputs:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P4_HUGO=/absolute/path/to/hugo \
  TYSE_P4_SITE=/absolute/path/to/tyse-docs \
  TYSE_P4_OINK=/absolute/path/to/oink \
  go test ./internal/plan -run '^TestReal' -v -count=1
```

Section 11 of [the plan](doc/OINK-INTEGR-PLAN.md) records preservation,
collision, retry, and stale-application controls; section 12 records P5 assembly.
