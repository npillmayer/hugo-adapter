# P0 qualification evidence

Recorded on 2026-12-03. See [the plan's P0 record](../../OINK-INTEGR-PLAN.md#7-p0-qualification-record--2026-12-03)
for conclusions, limitations, and the changes required in later phases.

This directory contains small text evidence from disposable experiments. It is
not an integration package, test runner, or implementation of the adapter.
Complete sites, dependency caches, generated websites, and executables were
kept in `/tmp/tyse-p0-qomy0ugb` and are not included here.

| Record | Purpose |
| --- | --- |
| `report.json` | Named checks, outcomes, comparison counts, and input/tool identities |
| `commands.json` | Exact Hugo argument vectors, working directories, explicit child environments, and exit statuses, including expected failures |
| `raw/config-base.json` | Real English effective config with `--printZero`, using the qualified local replacement |
| `raw/config-candidate.json` | Equivalent probe with the external YAML overlay |
| `raw/config-custom-mounts.json` | Effective candidate with explicit project mounts, filters, and watch options |
| `raw/mounts-*.jsonstream` | Unmodified mount stdout: consecutive JSON objects, not a JSON array or line-delimited JSON |
| `raw/chapter-2-manifest.json` | Experimental Hugo output before the planned `source_url` schema addition |
| `raw/*-error.txt` | Go-version failure and removed-mount-setting build failure |
| `raw/css-tokens.json` | Lexical CSS probe; does not demonstrate dependency capture |
| `prototype/` | Archived prototype inputs/source listings, not production components |

Paths in the raw evidence deliberately retain the actual invocation's spelling,
including `/tmp` versus `/private/tmp`. They are observations, not portable
configuration. The child environment was constructed explicitly and contains
no inherited credential values. The recorded `PATH` and tool locations are
specific to this machine.

The source listings use `.txt` so they cannot be mistaken for an executable
test suite or Go package. They show how templates, scope dispatch, probes, and
assertions were constructed. Their deliberately limited resolver and DOM pass
must not be adopted as finished validation code. In particular, selection/schema
validation, anchor encoding, URL safety, and resource coverage remain later work.

To reproduce the experiments, prepare a **new disposable workspace** and adapt
the archived inputs to it:

1. Copy the site, excluding `public/` and its lock file; keep its `.git` for the
   complete-site control. Hash the original inputs before and after the run.
2. Copy the cached `github.com/pgsty/oink@v1.7.0` tree and cached download records
   into the workspace. Keep original caches read-only. Verify copied theme bytes
   against the cached ZIP and record the selected source identity.
3. Use the context in `commands.json`: private caches and destination, fixed
   clock, workspaces off, local Go toolchain, proxies off, and the explicit OINK
   replacement. First retain the no-replacement Go-version failure separately.
4. Generate the external prototype templates/overlay from the archived listings;
   update all paths. Run base and candidate config/mount probes, then finite
   builds into separate empty destinations. The exact commands are recorded.
5. Construct the reduced-book and custom-mount copies before their mutation
   controls. The legacy `includeFiles` run is intentionally a failure. Repeat
   with `files: [keep.txt]` for the successful custom-mount control; do not repair
   any original site configuration.
6. Compile the DOM probe in a temporary module using the recorded local parser
   sources and a private build cache. Compare raw/normalized DOM facts and code
   text. The CSS scanner experiment only tokenizes the supplied literal syntax.
7. Recreate the normalization/CSS control inputs and adapt the verification
   listing's paths and before/after inventories. Capture a new report instead
   of overwriting this historical evidence.

The listings are an experiment record, not a one-command replay facility.
P1/P2 should turn the retained real outputs into decoder fixtures; P3/P5 should
turn the demonstrated behaviors into maintained integration tests. A later
qualified toolchain run is required for ordinary, unreplaced module resolution.
