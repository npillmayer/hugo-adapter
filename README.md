# hugo-adapter

TySE's Hugo integration is being implemented in phases. P0 qualified the
Hugo/OINK integration using disposable fixtures; P1 supplies settings,
contracts, and managed storage. P2 adds supervised external Hugo inspection.
There is no CLI yet; P6 will use **urfave/cli v3**.

Use Go 1.25 or newer. The adapter's toolchain requirement is independent of
the example site's Go 1.27.4 requirement. Direct dependencies are
`gopkg.in/yaml.v3 v3.0.1` and `golang.org/x/mod v0.30.0` (module-file parsing).
There are no Hugo-library or renderer dependencies.

```sh
GOTOOLCHAIN=local GOWORK=off go build ./...
GOTOOLCHAIN=local GOWORK=off go test -race ./...
GOTOOLCHAIN=local GOWORK=off go vet ./...
```

Ordinary tests use temporary directories and helper processes; they do not
launch Hugo or access the example site. An explicitly enabled integration test
copies its inputs before invoking Hugo. Persistent project state is not created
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

P2's full probes currently qualify Hugo 0.170.1, one explicit YAML/JSON config,
and explicit local module replacements with Go/Hugo workspaces disabled.
TOML, config-directory composition, ordinary Go module resolution, and arbitrary
build flags return partial evidence rather than triggering dependency repairs.
English-only planning matches the initial milestone. See section 9 of
[the phased plan](doc/OINK-INTEGR-PLAN.md) for precise limits and the opt-in
real-Hugo test; [the integration design](doc/OINK-INTEGRATION.md) describes the
larger pipeline.
