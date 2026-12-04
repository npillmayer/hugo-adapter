# hugo-adapter

TySE's Hugo integration is being implemented in phases. P0 qualified the
Hugo/OINK integration using disposable fixtures; P1 supplies settings,
contracts, and managed storage. P2 adds supervised external Hugo inspection;
P3 supplies the external OINK assembly package and member DOM normalization.
P4 adds verified overlay planning and application to adapter-owned storage.
P5 executes, validates, captures, and promotes one-shot assemblies.
There is no CLI yet; P6 will use **urfave/cli v3**.

Use Go 1.25 or newer. The adapter's toolchain requirement is independent of
the example site's Go 1.27.4 requirement. Direct dependencies are
`gopkg.in/yaml.v3 v3.0.1`, `golang.org/x/mod v0.30.0` (module-file parsing),
and `golang.org/x/net v0.49.0` (HTML parsing).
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

The internal packages provide these boundaries:

- `internal/project`: strict adapter YAML, comment-preserving typed edits,
  explicit proof activation, desired-request resolution, and optimistic saves.
- `internal/contract`: versioned request/manifest types, independent identity
  types, exact JSON contracts, and deterministic member anchors.
- `internal/workspace`: ownership checks, inventory-verified artifacts, fresh
  generations, atomic file/reference replacement, and writer locks.
- `internal/hugo`: source inventory, supervised processes, version-qualified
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
  results, and atomic promotion that respects the latest registered request.

Start settings with `project.New`, or read an existing file with `project.Load`.
`EditSite`, `EditPublication`, `EditProof`, and `Use` return new documents;
`Save` checks the loaded revision and returns the committed document. Retain
that returned document for subsequent saves. `Resolve` takes an explicit
environment snapshot and computes desired state without probing the site.
The [chapter-2 fixture](internal/project/testdata/chapter-2.yaml) illustrates
the schema; its paths are placeholders for tests, not an installed setup.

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
