# hugo-adapter

TySE's Hugo integration is being implemented in phases. P0 qualified the
Hugo/OINK integration using disposable fixtures; P1 supplies settings,
contracts, and managed storage. There is no CLI or Hugo runner yet.

Use Go 1.25 or newer. The adapter's toolchain requirement is independent of
the example site's Go 1.27.4 requirement. Its only direct external dependency
at this stage is `gopkg.in/yaml.v3 v3.0.1`; there are no renderer dependencies.

```sh
GOTOOLCHAIN=local GOWORK=off go build ./...
GOTOOLCHAIN=local GOWORK=off go test -race ./...
GOTOOLCHAIN=local GOWORK=off go vet ./...
```

Tests use temporary directories and do not launch Hugo or access the example
site. Persistent project state is not created by the build/test commands.

The internal packages provide these boundaries:

- `internal/project`: strict adapter YAML, comment-preserving typed edits,
  explicit proof activation, desired-request resolution, and optimistic saves.
- `internal/contract`: versioned request/manifest types, independent identity
  types, exact JSON contracts, and deterministic member anchors.
- `internal/workspace`: ownership checks, inventory-verified artifacts, fresh
  generations, atomic file/reference replacement, and writer locks.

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

See [the phased plan](doc/OINK-INTEGR-PLAN.md), particularly section 8 for P1
decisions and limitations, and [the integration design](doc/OINK-INTEGRATION.md)
for the larger pipeline.
