# OINK integration implementation plan: chapter-2 assembly to PDF

**Status:** P0 qualified for the explicit local-replacement context in section 7.
P1–P6 are implemented and checked as recorded in sections 8–13.
The chapter-2 assembly milestone is complete within the qualified context.
The CLI uses **urfave/cli v3.14.0**. P7–P14 below cover the next milestone:
chapter-2 preparation, PDF publication, and browser preview. **P7 is qualified
for the explicit toolchain and unwrapped `pre` profile in section 18:** the actual
chapter renders with its original ToC and aligned six-line listing. The installed
Hugo 0.172.0 is still unqualified, and TySE needs a module-graph synchronization;
the successful run used isolated Hugo 0.170.1 and a disposable TySE modfile.
Section 17 retains the earlier blocked result. **P8 is implemented and checked**
as recorded in section 19. **P9 implements print-design resolution and capture**
as recorded in section 20. **P10 implements font planning, application and
persistent reuse**, as recorded in section 21. **P11 implements portable prepared
projects**, as recorded in section 22. **P12 implements supervised one-shot
rendering and PDF publication**, as recorded in section 23. **P13 implements CLI
integration and executable end-to-end acceptance**, as recorded in section 24.
**P14 implements browser preview and committed build status**, as recorded in
section 25. HTTP/SSE, separate-process CLI and wrapper behavior pass; the native
PDF visual smoke gate remains open because PDF pixels could not be verified in
the available browser automation session.

**Updated:** 2026-12-10. P6's completion record is dated 2026-12-04.

**Design basis:** [OINK-INTEGRATION.md](OINK-INTEGRATION.md), especially sections
9.6–9.7 (inspection/planning), 10 (chapter-2 templates), 11.3–11.4
(assembly/CLI), and section 16 (pipeline qualification and agreed decisions).
That document remains the detailed design discussion; this plan orders the work
and defines the exit gates for each milestone.

**Reading this plan:** sections 1–13 retain the completed assembly milestone and
its historical scope and evidence. Their PDF/preview exclusions and statements
about a future typesetter CLI describe that milestone. [Section 14](#14-hugo-to-pdf-milestone)
starts the new plan, based on the now-available TySE and fontfind CLIs. Sections
17–18 record P7 work using disposable fixtures. Section 18 changes the external
assembly stylesheet and its digest, and narrowly fixes the adapter's recognition
of official release banners. Sibling code, installed Hugo and the original site
remain unchanged.

P0 has experimental evidence from disposable fixtures; P1 now supplies the
adapter foundation, P2 supplies configuration inspection, and P3 supplies the
versioned external package under `integration/oink/`. P4 now plans, verifies,
and applies exact external overlays. P5 now executes, validates, captures and
promotes one-shot assemblies. The retained P0 prototype listings remain
historical documentation. P6 now exposes the author workflow and records
executable-level milestone acceptance.
Neither Hugo nor the original example site was changed.

## 1. Milestone and scope

An author can configure the English `starter-book` publication, select the
`chapter-2` proof, inspect the Hugo setup, verify and apply an external overlay,
and run `tyse-hugo assemble`. The result is a validated, retained HTML/manifest/
resource package containing **Understand the Structure**, authored chapter 2.
It omits the book root's body and the other chapter bodies, and includes exactly
one generated contents entry.

The milestone is an assembled document. PDF output, pagination, typesetter
invocation, and preview are deferred. `book-a5` remains requested metadata;
its existence, fonts, and layout behavior are not acceptance claims.

### Starting point

At the start of P0 this checkout contained only a README and design documents.
P1 has since added the Go module and the `contract`, `project`, and `workspace`
internal packages; P2 adds `hugo`, P3 adds `integration` plus the normalization
part of `assembly`, P4 adds `plan`, and P5 adds `app`, `resources`, and assembly
validation. P6 adds `cmd/tyse-hugo` and `internal/cli`.
The external integration assets now exist in this module;
none are installed in the original site. P0 exercised Hugo `v0.170.1+withdeploy` against a private copy of the
cached OINK `v1.7.0` source, selected through an explicit local replacement.
The declared module-resolution path is not yet qualified: the site's Go
`1.27.4` requirement exceeds the installed Go `1.25.6`. Section 7 records the
tested context and this limitation separately.

The reference site is:

```text
/Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs
```

Its English chapter source is `content/book/02-structure.md`, logical path
`/book/02-structure`, authored number `2`, weight `20`. It contains prose, a
directory-listing code block, and headings with IDs `map`, `navigation`, and
`translations`. The book root contains a `book-toc` shortcode, which matters
for the full-book control described below.

### Supported first slice

| Area | Milestone boundary |
| --- | --- |
| Authoring | Existing Markdown and front matter; Hugo performs content interpretation |
| Site | The example's single enabled English language, explicit `hugo.yaml` invocation, and qualified OINK source/context; P0 qualifies an explicit local replacement, not ordinary module resolution |
| Adapter settings | One YAML file, named publications/proofs, one active desired proof, explicit process-environment overrides |
| Selection | `include` and `all`, canonical book order, explicit root-body policy, authored chapter numbers |
| Integration | Dedicated home outputs `tyse` and `tysemanifest`, external templates/styles, preserved website outputs and mounts |
| Configuration preservation | Active defaults and explicit project mounts with demonstrable ownership; preserve full records and imported-module ownership |
| Assembly | Finite Hugo process, fresh disk destination, strict manifest/HTML checks, captured local resources |
| CLI | Configuration, inspection, plan/show/apply, assembly, status, and text/JSON results from design section 11.4 |

The full book and a two-chapter selection are mandatory controls for selection
and stale-output handling, not commitments to arbitrary documentation/blog
assembly. The control includes root-body and `book-toc` behavior. Additional
enabled languages, complex config-directory composition, legacy-directory
conversion, arbitrary collections, and unsupported mount arrangements can
produce explicit unsupported results in this milestone.

The resource profile must cover the static HTML/CSS emitted by the supplied
package, local CSS imports/URLs, ordinary local raster images, and CSS font-file
URLs captured as bytes. Embedded data, responsive-image syntax, SVG, or dynamic
features can be excluded initially only if they are detected and rejected when
encountered. Missing dependency coverage must never become silent success.

### Constraints throughout implementation

- Use unmodified Hugo as an external executable; do not import its internal
  configuration/build machinery or patch its source.
- Keep generated artifacts external to the authored site. Do not swap Markdown,
  front matter, layouts, styles, or the site's ordinary configuration.
- Run exploratory builds and mutation tests on disposable fixtures/copies of
  the site. Keep the original `tyse-docs` inputs and existing user edits intact.
  Account for Hugo cache, lock, and dependency-file writes in the test setup.
- Do not require changes in `khipu`, `opentype`, `docrender`, `typography`,
  `pagelayout`, `w3c-dom`, or `css-box-layout` to complete this milestone.
- Do not add a watcher, server, TUI, page-range extraction, automatic dependency
  updater, or renderer-ready record. `current-assembly.json` has assembly scope.

## 2. Module and package boundaries

Implement this as **one Go module, `hugo-adapter`**, with a thin CLI and internal
operations. The following are responsibility boundaries, not instructions to
create a separate module or framework for every row. Related internals may
start together where that keeps the implementation simpler.

| Proposed location | Responsibility | Boundary |
| --- | --- | --- |
| `cmd/tyse-hugo` | Parse arguments; render text/JSON, progress, and exit statuses | Calls application operations; contains no merge, selection, or validation algorithm |
| `internal/app` | Configure/inspect/plan/apply/assemble/status use cases and state transitions | Coordinates services; owns neither Hugo semantics nor HTML rendering |
| `internal/project` | Load/edit adapter YAML, resolve publication/profile settings, track desired state | Edits adapter-owned settings only; does not parse Markdown or activate plans |
| `internal/contract` | Shared IDs, normalized proof request, assembly-manifest schema, validation-profile identifiers, diagnostics | Keep small and versioned; no process or filesystem behavior |
| `internal/hugo` | Executable capability checks, invocation context, supervised process execution, source inventory, config/mount probes, `InspectionSnapshot` | Sole caller of the Hugo executable; resolves effective values through Hugo, not a second merge implementation |
| `internal/integration` | Local package descriptor, file inventory/digests, compatibility, output names, locator, and resource-profile requirements | Supplies package facts; does not install/update themes or change site files |
| `internal/plan` | `OverlayPlan`, exact overlay serialization, intended differences, candidate verification, applicability checks | Uses inspection evidence and package metadata; does not build HTML or regenerate a plan during application |
| `internal/assembly` | Launch from a plan, manifest/DOM validation, `AssemblyResult`, and promotion eligibility | Consumes Hugo output; does not lay out pages or reinterpret source Markdown |
| `internal/resources` | Publication URL mapping, dependency discovery, capture, and inventory | No implicit network fetch or font/layout selection; unsupported coverage is explicit |
| `internal/workspace` | Managed paths, generations, immutable artifacts, atomic references, and locking primitives | Enforces storage/ownership mechanics; callers decide request freshness and eligibility |
| `integration/oink/` | Hugo templates/partials and minimal static assembly stylesheet, with package metadata | Executes inside Hugo; namespaces selection logic and preserves ordinary theme behavior |

The CLI calls Go operations directly, never its own subcommands through a shell.
`internal/app` coordinates `project`, `hugo`, `plan`, and `assembly`; planning
uses Hugo probes, while assembly uses the same process runner and the resource
collector. Lower-level packages must not import `app` or `cmd`.

Keep `InspectionSnapshot`, `OverlayPlan`, and `AssemblyResult` owned by their
respective stages. Shared request/manifest contracts connect them; avoid one
mutable global “project state” object passed through every phase. Start with
internal APIs, preserving the option of a small public facade after the
operation boundaries have been exercised by the CLI.

Hugo owns page discovery, eligibility, navigation order, shortcodes, and source
rendering. The adapter verifies its reported selection and emitted artifacts.
TySE will later consume HTML/CSS/resources across that artifact boundary; it
should not need Hugo-specific configuration types.

Existing HTML/CSS parsing code in sibling modules may be evaluated for reuse in
Phase 0. Reuse only if it can support static validation without pulling in the
typesetter, font system, or pagination. Parser reuse is an implementation choice,
not a requirement to redesign those modules.

## 3. Phase order and gates

| Phase | Deliverable | Prerequisite | Exit gate |
| --- | --- | --- | --- |
| P0 | Qualified Hugo/OINK contract and disposable fixtures | Existing design | Risky integration assumptions demonstrated or revised explicitly |
| P1 | Go foundation, adapter settings, contracts, workspace primitives | P0 decisions | Desired requests resolve deterministically and save safely |
| P2 | Hugo runner and configuration inspection | P1 | Resolved values, provenance limits, and context are inspectable |
| P3 | External OINK assembly package | P0–P2 | Real Hugo emits correct chapter-2 and control assemblies |
| P4 | Overlay planning, candidate verification, application | P1–P3 | Exact verified artifacts can be applied without site edits |
| P5 | One-shot validation and retained assembly package | P2–P4 | Only a current validated generation can be promoted |
| P6 | Complete CLI and milestone acceptance run | P1–P5 | Author workflow passes the acceptance matrix below |

**P0 is complete within the qualified context in section 7; P1–P6 are
complete within the implementation scopes in sections 8–13.** P6 acceptance
includes the real-Hugo regressions from earlier phases. P0's experimental
builds alone do not satisfy the production implementation gates.

### P0 — Qualify the integration before building the coordinator

**Outcome:** Qualified with the scope revision and evidence in section 7.

**Work and deliverables:**

- Record the actual Hugo executable/version, selected OINK version/location,
  environment, module replacement policy, and supported command options.
- Create disposable fixtures from the sample's relevant config and English
  book, retaining language declarations and the root's authored contents list.
  Keep an identified copy of the complete sample site for final regression.
- Probe config and mount output shapes, zero-valued settings, language views,
  and command/build option equivalence. Capture real probe fixtures for P2.
- Exercise external mounts and dedicated home outputs with minimal temporary
  templates. Verify template lookup and the manifest/HTML locator, including
  publication URL-to-file mapping.
- Demonstrate a print rendering context that keeps normal OINK output intact.
  Choose one owner for fragment/ID normalization: an adapter Hugo helper or a
  defined DOM-processing stage. Record how HTML and manifest stay consistent.
- Select the required parsers and first resource-validation profile. Confirm
  the main milestone needs no typesetter dependency.

**Acceptance:**

1. A recorded finite Hugo invocation produces the intended dedicated HTML and
   JSON routes from external templates without editing the original site/theme.
2. The chapter's prose, explicit heading IDs, and code block can be rendered in
   the intended context; normal website rendering is still available.
3. Default/custom project mount preservation and imported ownership can be
   observed through the supported probes. Unavailable provenance is identified.
4. No unimplemented helper such as `normalize-fragment` is treated as an
   existing Hugo facility. The normalization choice, package requirements,
   schema/locator, probe decoder shape, and process-environment policy are
   recorded before P1/P3 depend on them.

If the proposed templates or markup scope fail, revise that specific contract
and its fixtures. Do not solve the failure by patching Hugo or changing the
author's content. The probe artifacts are qualification evidence, not the
finished planner or validator.

### P1 — Establish settings, contracts, and managed storage

**Outcome:** Implemented; see section 8 for contracts, acceptance evidence,
storage guarantees, and the boundary with P2–P6.

**Work and deliverables:**

- Initialize the Go module and minimal build/test entry points; add no renderer
  dependencies. Establish the package boundaries needed by the first operations.
- Define versioned settings and normalized request/manifest contracts, including
  `resolution.eligible_paths`, source identity, anchors, and explicit `all` mode.
  Include the member's Hugo-derived `source_url` for normalization; this is a
  P0 contract revision, not a URL to infer from its Markdown filename.
- Implement publication/proof resolution and typed configuration edits. Keep
  profile creation/editing separate from selecting the active proof.
- Distinguish settings-file revision, resolved request/configuration revision,
  inspection identity, plan identity, and build generation. Prevent self-hashing
  revisions and exclude observation timestamps from semantic identity.
- Establish managed path ownership, write-once artifacts, atomic settings saves,
  and reference-update primitives. These do not yet publish a valid assembly.

**Acceptance:**

1. The chapter-2 settings resolve to English `/book/02-structure`, root body
   omitted, contents enabled, authored numbering, and the declared policies.
2. Repeated include options replace the selection; `all` removes stale includes;
   root-content inheritance and environment set/unset/inherit are unambiguous.
3. Invalid/duplicate selections, incompatible schema, and concurrent edit
   conflicts leave the prior settings intact. Hand edits and CLI edits use the
   same validation rules.
4. Editing an unrelated unused proof does not change the resolved active
   request; changing a relevant publication/profile/context input does.
5. Managed storage refuses unowned destinations and supports failure without
   replacing a previously valid reference.

### P2 — Inspect Hugo through a supervised external process

**Outcome:** Implemented for the qualified base context; see section 9 for
acceptance evidence, coverage limits, and the P4 composition prerequisite.

**Work and deliverables:**

- Implement explicit argument-vector launches, bounded stdout/stderr handling,
  cancellation/timeouts, and waiting for writers to terminate. Preserve Hugo's
  own lock behavior and record underlying process results.
- Implement source inventory and a separate effective view using the qualified
  config/mount probes. Preserve raw evidence, zero/missing distinctions, unknown
  fields, array order, language scope, and project/imported mount ownership.
  Decode mount output as a stream of JSON objects. Its records omit options
  such as `files` and `disableWatch`; join them with source/full-config evidence.
  Recognize removed mount fields even when a config probe exits successfully.
- Capture invocation context and environment identity; distinguish the sample's
  declared OINK dependency from its local-development replacement.
- Implement snapshot freshness/capability reporting and deliberate source-only
  inspection. Redact private values in report exports.

**Acceptance:**

1. On the qualified fixture, inspection reports English enabled, the four
   existing home outputs, resolved OINK identity, and the relevant mount facts
   without inventing edit provenance.
2. Source-only inspection works without launching Hugo and cannot be mistaken
   for effective resolution or a plannable snapshot.
3. Environment/module replacement changes and input changes between probes are
   detected; unsupported semantic flags or probe shapes are not silently ignored.
4. Missing dependencies yield useful partial evidence; inspection performs no
   automatic repair/update of the original site's dependencies.
5. Failure, timeout, and cancellation retain useful diagnostics and do not leave
   an operation falsely marked successful.

### P3 — Supply the external OINK assembly package

**Outcome:** Implemented and exercised through disposable real builds; see
section 10 for package boundaries and acceptance evidence; sections 11–12
record the subsequent P4/P5 implementation.

**Work and deliverables:**

- Supply the dedicated HTML/manifest templates, shared selection resolver,
  contents/member rendering, chosen normalization mechanism, and minimal CSS.
  Use the qualified named scope and explicit code-block/`book-toc` dispatch.
  Record upstream alias file mounts, ownership, and source digests as package
  requirements; ordinary output must delegate to the resolved OINK originals.
- Add a local package descriptor with version/schema, inventory/digests,
  compatibility, claimed virtual paths, locator, and validation profile.
  Distribution starts as an explicit local directory, not an automatic download.
- Obtain canonical eligible members from Hugo/OINK, excluding the root from
  `eligible_paths`; filter selections in canonical order and handle root content
  separately. Emit request and resolution evidence in the manifest.
- Preserve source context, authored numbering, stable anchors, code text, and
  selection-aware contents. Handle the root's `book-toc` in the all-content
  control without adding a duplicate or unfiltered contents list.

**Acceptance:**

1. A real Hugo fixture build emits one chapter-2 member and one contents link,
   title `Understand the Structure`, number `2`, and no root/other chapter body.
2. The three chapter headings survive; IDs/local links follow the chosen
   deterministic namespacing contract, while code text is preserved literally.
3. The manifest contains the canonical four-chapter eligible sequence, the
   exact request, and only the selected member. HTML and JSON use the same
   deterministic resolver contract.
4. The full-book control emits the root and all four chapters in canonical
   order with consistent contents; the two-chapter control retains numbers 2/3.
5. Missing/ineligible selections fail explicitly. Ordinary website membership
   and navigation remain unchanged; the shared OINK navigation partial is not
   globally replaced with a filtered version.

P3 proves generated artifacts against fixtures. It does not yet claim the
production adapter has validated, captured, or published an assembly result.

If P0 chooses a DOM normalization pass, P3 must exercise that same pass and
distinguish raw Hugo output from normalized HTML. Integrate it into P5 before
validation/capture; do not describe an external transformation as a built-in
Hugo template function or create a second normalization implementation.

### P4 — Plan, verify, and apply exact external artifacts

**Work and deliverables:**

- Construct a plan from the base snapshot, resolved proof, package descriptor,
  and ownership state. Reinspect without a known prior managed overlay rather
  than reverse-engineering the base from already augmented effective settings.
- Generate only the complete request, two format definitions, composed home
  output list, and preserved-plus-added project mounts. Store exact bytes,
  intended differences, preconditions, locator/profile, and launch specification.
- Stage the immutable candidate outside the site and ask Hugo for its effective
  settings/mounts. Compare against specific expected changes and preservation
  conditions, including active language and module identity.
- Apply by checking freshness and atomically selecting the verified plan's
  artifact reference. Preserve separate draft/blocked/verified/stale and
  applied/unapplied state.

**Acceptance:**

1. The candidate's normalized request equals the chapter-2 request. Home outputs
   retain `HTML`, `RSS`, `markdown`, `LLMS` in order and add the two managed
   formats once. Other kinds/definitions retain their effective behavior.
2. Defaults required by the added mounts survive, explicit project mount records
   retain all options/order, and imported mounts are not promoted to project
   ownership. The original theme selection remains unchanged.
3. Candidate probes confirm the intended values; an environment/config-scope
   override, unowned name/path collision, or insufficient provenance blocks
   application without altering the conflicting input.
4. Repetition adds no duplicate outputs/mounts. A changed base incorporates
   legitimate user additions; changing `include` to `all` leaves no stale
   selection keys.
5. Apply consumes the verified bytes and explicit plan ID. Changed relevant settings,
   package contents, staged artifacts, or active-plan preconditions make the
   plan stale; failed/stale application preserves the previous active reference.
   Reapplying the same still-valid plan succeeds without changing its artifacts.

**Outcome:** implemented for the qualified context; section 11 records the
API, immutable artifacts, verification and application checks, disposable
fixture results, and remaining scope limits.

### P5 — Run, validate, capture, and publish one assembly

**Work and deliverables:**

- Bind a verified plan to a unique launch/generation and empty private disk
  destination, using the P2 runner. Do not patch runtime IDs into the overlay or
  alter content policy during launch.
- Locate the expected manifest by the supported package contract. Strictly
  validate schema, exact request, eligible catalog, selected sequence, root
  policy, and member metadata. Do not search for an arbitrary fallback file.
- Run the chosen DOM normalization before final DOM/resource validation, checking
  member source URLs against the manifest. Retain raw/final hashes and the
  normalization-profile version; final HTML is a derived artifact.
- Validate the emitted/normalized DOM: envelope and identity markers, member
  wrappers, headings/numbers, contents links, unique IDs, local fragments, and
  declared styles. Keep actual source rendering checks in integration fixtures.
- Resolve the declared static resource graph with correct HTML/CSS URL bases;
  capture/hash exact bytes, preserve publication-relative paths, and validate
  the copies. Compare untransformed package CSS with its expected digest.
- Finalize a generation package, inventory, and `AssemblyResult`. Promote via
  an atomic `current-assembly.json` reference only after validation and a
  serialized current-request check. Record source-consistency limitations and
  deferred typesetter checks explicitly.

**Acceptance:**

1. A real chapter-2 build yields the package described in section 4 below, with
   correct HTML/manifest agreement and an inventory covering its dependencies.
2. A zero Hugo exit with a missing/malformed manifest, wrong request, extra
   chapter, bad anchor/contents link, or missing stylesheet fails validation.
3. Nested CSS URLs and local resource fixtures resolve to this output's bytes;
   missing files, root escapes, mismatched package CSS, and unsupported required
   dependencies fail. Hyperlinks are not fetched as rendering resources.
4. Captured bytes remain valid after raw-output changes/removal. No accepted
   package depends on mutable hard links/symlinks or guessed source-file copies.
5. A failed, cancelled, timed-out, or invalidated run cannot publish a success.
   A validated superseded run cannot replace newer requested work, even if the
   newer run failed. The previous good result retains its original identity.
6. Bound configuration/package drift invalidates the run. Observed content
   changes prevent promotion; the result never claims an atomic source snapshot
   when it only observed live inputs.

**Outcome:** implemented for the qualified context and static resource profile;
section 12 records launch requirements, validation/capture limits, promotion
semantics, and disposable acceptance evidence. A typesetter is not required.

### P6 — Complete the CLI and run milestone acceptance

**Work and deliverables:**

- Use [urfave/cli v3](https://github.com/urfave/cli), selected by the user on
  2026-12-03. Add the dependency with the CLI; keep semantic operations in the
  internal packages. No CLI framework dependency is needed for P2.
- Expose the operations through the commands in design section 11.4, including
  `configure site/publication/proof/use/show`, `inspect`, `hugo plan`,
  `hugo plan show PLAN_ID`, `hugo apply PLAN_ID`, `assemble`, and `status`.
- Implement explicit adapter-file selection/path rules, context options,
  source-only inspection, complete plan review, and matching-plan requirements.
- Provide concise text, versioned JSON on stdout, diagnostics/progress on
  stderr, and the proposed command/child-process status distinction.
- Provide a reproducible fixture/demo procedure and retained acceptance report
  recording toolchain, package digest, commands, result IDs, and check outcomes.

**Acceptance:**

1. From an external workspace, the documented first-use commands configure the
   proof, inspect, return a verified plan ID, apply it, and assemble chapter 2.
   No manual overlay edits or hidden setup steps are needed once dependencies
   and the local package are available.
2. Selecting another proof without applying its plan makes bare `assemble`
   fail before Hugo starts. `status` explains desired versus applied versus
   last validated result, without claiming cached evidence proves freshness.
3. Apply requires a specific verified ID and no extra confirmation dialog;
   planning never implicitly applies/builds. Configuring a proof does not select
   it unless requested, and configuring a selection never changes authored files.
4. Text and JSON describe the same outcome. Hugo logs cannot corrupt JSON;
   failures preserve phase/diagnostic evidence and underlying Hugo exit status.
   Zero assembly status means validated; the promotion field distinguishes a
   current result from a superseded one.
5. All milestone acceptance criteria and failure controls below pass with the
   qualified real Hugo/OINK combination, not only mocked process output.

An early diagnostic CLI may be introduced during P2/P4 to exercise operations.
That does not move semantic logic into command handlers or satisfy P6 before
the complete author workflow and failure cases pass.

## 4. Final artifact and acceptance criteria

The expected retained package uses the locator qualified in P0:

```text
<workDir>/assemblies/<generation>/
    publication/
        _tyse/document.html
        _tyse/manifest.json
        tyse/print.css
        ...required local dependencies...
    inventory.json
    result.json
<workDir>/state/current-assembly.json
```

Launch records/logs/raw Hugo output remain separately available for diagnosis.
They may contain ordinary website pages and unselected chapters; the selected
assembly package is defined by its manifest and resource graph. Do not confuse
the contents of Hugo's whole destination with publication membership.

| ID | Required outcome | Evidence / principal phase |
| --- | --- | --- |
| A01 | The saved request selects `starter-book`, English, only `/book/02-structure`, omits root body, and retains authored numbering | Resolved settings and request tests; P1/P6 |
| A02 | Effective settings and module/mount ownership match the recorded invocation; unknown provenance is not invented | Real probe fixtures and snapshot report; P0/P2 |
| A03 | Exact candidate bytes take effect while original website outputs, primary output order, languages, and required mounts are preserved | Base/candidate effective comparison and ownership checks; P4 |
| A04 | Manifest request/revision match the plan; canonical eligible paths filter to exactly one selected member | Manifest validation and known book fixture; P3/P5 |
| A05 | HTML contains one member, one contents entry, title `Understand the Structure`, and number 2; root and other chapter bodies are absent | DOM checks; P3/P5 |
| A06 | Prose, directory code block, and the `map`, `navigation`, `translations` headings survive; IDs/local links follow the declared normalization | Content/rendering fixture assertions; P0/P3/P6 |
| A07 | Full book → chapter 2 → chapters 2/3 → chapter 2 produces correct membership/order/numbering without stale files or duplicate contents | Sequential real-Hugo regression; P3–P6 |
| A08 | Required CSS/resources resolve through the publication mapping and are captured with verified bytes; missing/unsupported requirements fail | Resource graph fixtures and package inventory; P5 |
| A09 | Failed, partial, cancelled, stale, and superseded work never replaces the current validated result | Process and state-transition failure controls; P2/P4/P5 |
| A10 | The CLI demonstrates distinct saved, verified, applied, and assembled states, with consistent text/JSON outcomes | Author workflow and machine-output tests; P6 |
| A11 | Finalized copies are independent of later raw-output mutation and retain enough identity/diagnostics to explain what produced them | Inventory recheck and raw-output removal/mutation test; P5/P6 |
| A12 | Hugo/theme source and original `tyse-docs` authored inputs are unchanged; no typesetter dependency or PDF-ready claim is introduced | Original-input comparison, dependency/artifact review, and explicit deferred checks; all phases |

“All tests pass” is not a substitute for this evidence: each criterion needs a
recorded fixture/check or review outcome. Unimplemented functionality must be
reported as unavailable, not represented by a success-shaped placeholder.

## 5. Validation strategy

### Fixtures and levels

- **Request/configuration fixtures:** small explicit cases for inheritance,
  include/all transitions, environment overrides, and edit conflicts.
- **Real probe fixtures:** output captured from the qualified Hugo version,
  preserving language/default/mount distinctions; use these for decoder tests.
- **Process failure helpers:** controlled executables for cancellation, timeout,
  nonzero exit after writes, and mixed stdout/stderr. These test supervision,
  not Hugo semantics.
- **Minimal Hugo/OINK site:** the relevant book/config, disabled language peers,
  and controlled resources; mutate copies for missing/no-print members,
  collisions, config drift, and unsupported cases.
- **Complete example-site copy:** final before/after website and CLI regression
  with the real theme. Record source/config/package identities so the result is
  reproducible within the stated live-source limitations.

Use fast Go tests for pure rules, decoding, validation, and state transitions,
plus a separately identifiable real-Hugo integration suite. Establish the exact
test entry points during P1. CI/test setup should state its dependency/cache
requirements and fail clearly when qualification is unavailable; a skipped
real-Hugo suite cannot count as completed milestone acceptance.

Assertions should test behavior and evidence, not internal struct layouts or
unimportant serialized whitespace. Compare stable website content/navigation
under the same context and clock policy; document any volatile fields excluded
from comparison. Do not mask meaningful website changes as normalization.

### Required failure controls

| Injected condition | Required observation |
| --- | --- |
| Unknown, duplicate, or excluded selected member | Clear failure; no empty/partial success |
| Overlay overridden or namespace/path already owned elsewhere | Blocked plan with intended/actual evidence; no silent takeover |
| Config, package, request, or staged bytes change after verification | Stale/ineligible plan or invalidated run; replan required |
| Hugo fails after writing a plausible manifest | No accepted assembly regardless of file appearance |
| Manifest/HTML disagree on request, order, counts, contents, or IDs | Validation failure linked to the affected field/member |
| CSS/image/font URL missing, outside allowed roots, or unsupported | Closure failure; no network/source-file fallback |
| Artifact finalization/state update fails | Previous active/current reference intact; partial artifacts not promoted |
| Older run finishes after a newer request, including a failed newer run | Older result retained only under its own identity, never promoted as current |

The existing design's section 14 supplies broader validation candidates. This
milestone does not require implementing every future configuration, resource,
multilingual, or listener case; unsupported cases must be detected honestly.

## 6. Decisions to close and completion rule

| Decision | Must be closed by | Required record |
| --- | --- | --- |
| Supported executable/theme pair, probe output shape, and invocation equivalence | P0 | Qualification evidence and explicit supported capabilities |
| Fragment normalization owner and OINK print-context compatibility | P0 | Working probe and raw/normalized artifact contract |
| Settings/manifest schemas, identity rules, and environment persistence policy | P1 | Versioned contracts and precise revision/freshness semantics |
| Local package descriptor, locator, inventory, and static validation profile | P3 | Package metadata sufficient for planning and validation |
| Effective-difference normalization and ownership/application rules | P4 | Specific allowed differences and blocking cases, with real probes |
| Resource parser coverage, process cancellation behavior, and finalization semantics | P5 | Supported/rejected cases and demonstrated failure handling on the initial platform |
| Final command grammar, report schemas, and reproducible acceptance entry point | P6 | User workflow and machine-readable acceptance report |

No phase requires a public stable Go API, a new sibling module, or an audit of
the whole typesetter. Full source snapshots, broader platform qualification,
additional Hugo configurations/themes, remote-resource capture, and automatic
package distribution can follow after the first milestone.

The milestone is complete when P0–P6 exit gates and A01–A12 pass, the complete
CLI sequence is repeatable against the qualified example-site copy, and a
reviewer can inspect the retained chapter-2 artifact and its evidence. A raw
Hugo build, a generated overlay, or a CLI scaffold alone does not meet that bar.

## 7. P0 qualification record — 2026-12-03

### 7.1 Outcome and qualified context

**P0 passes for Hugo 0.170.1 and the copied OINK 1.7.0 sources selected by an
explicit local replacement.** External templates/mounts, finite assembly,
named markup scopes, ordinary website preservation, and an external DOM
normalization step were demonstrated. This is permission to proceed to P1
within those boundaries, not completion of chapter-2 milestone acceptance.

| Item | Observed value |
| --- | --- |
| Hugo | `/opt/homebrew/bin/hugo`; `v0.170.1+withdeploy darwin/arm64`, Homebrew, build date `2026-11-17T16:38:13Z` |
| Default Go | `/usr/local/go/bin/go`; `go1.25.6 darwin/arm64` |
| Site declaration | `github.com/pgsty/oink v1.7.0`; site `go.mod` requires Go `1.27.4` |
| Qualified theme selection | `HUGO_MODULE_REPLACEMENTS=github.com/pgsty/oink -> <run>/cache/modules/filecache/modules/pkg/mod/github.com/pgsty/oink@v1.7.0` |
| Source verification | All 1,303 files in the cached module ZIP matched the copied theme files |
| ZIP SHA-256 | `86c204b906e6065be3d764f2c84aa0415b8480b578856369dd7cc6006a2dac2f` |
| Hugo context | Explicit `hugo.yaml`, `config` directory, `development`, English, clock `2026-12-03T12:00:00Z`, disk output |
| Process policy | Explicit environment; workspaces disabled, Go environment-file loading disabled, automatic toolchain download disabled, module proxies disabled |
| Disposable workspace | `/tmp/tyse-p0-qomy0ugb` (also reachable as `/private/tmp/tyse-p0-qomy0ugb`) |

The first probe used the copied site and copied module cache **without** a
replacement. It failed before effective resolution: Go 1.25.6 rejected the
site's Go 1.27.4 requirement. No version directive was lowered and no toolchain
was downloaded. The subsequent local-replacement context succeeded with those
same site declarations. Hugo reports that imported module by local path with
an empty version field; the `v1.7.0` association comes from the cached-source
evidence, not a version returned by the module probe.

**Plan revision:** support this explicit local context as the first qualified
path. Normal module resolution remains unavailable in this environment until
a compatible Go toolchain is installed and that path is tested separately.
The future adapter must diagnose the mismatch; it must not silently switch to
a replacement or edit `go.mod`. P1 must also choose the adapter's own Go
requirement explicitly rather than inheriting the site's requirement by accident.

### 7.2 Isolation and evidence

Three disposable site fixtures were used:

- `site-full`: the complete site, including its Git metadata, with existing
  `public/` and the lock file excluded from the copy. Hugo generated into fresh
  external destinations, retaining the site's Git-information setting.
- `site-book`: a copy with Blog/Docs content removed, retaining the book and its
  translation declarations. A fixture-only override disabled Git information
  because this smaller fixture omitted `.git`. Draft/config-directory mutations
  were confined to this copy.
- `site-custom`: a full copy with explicitly mounted layouts, filtered static
  files, and a shared figures directory. It tested preservation of existing
  project choices and imported ownership.

The original site and cached theme were only read. All Hugo working directories,
overlays, output, cache, lock, and dependency activity belonged to the disposable
workspace. The Go normalization probe also used a private build cache. No Make
target or Hugo server was run; warnings remained enabled and `panicOnWarning`
was not used.

The before/after inventory matched all **438 original site files** outside
`.git`, including the existing `public/` files and lock file. The original OINK
cache inventory also matched. The user's preexisting `hugo.yaml` modification
was preserved. The qualified binary's identity and inventory digests are in the
[evidence report](qualification/p0/report.json).

The [P0 evidence directory](qualification/p0/README.md) retains raw config/mount
fixtures for P2, exact Hugo argument/environment/status records, the chapter-2
manifest, and prototype source listings. Builds, the theme copy, compiled
executables, and complete site copies remain outside the repository. The
disposable workspace is useful for inspection but is not a permanent artifact
store; the retained evidence remains available if it is removed.

### 7.3 Configuration and mount findings

| Probe | Result and implementation consequence |
| --- | --- |
| `config --lang en --format json --printZero` | One JSON object, lowercase known keys and output names. English enabled; declared Chinese/French disabled. Preserve raw values and normalize only known identifiers for comparison. |
| Same probe without `--printZero` | `builddrafts: false` is omitted. Absence and explicit effective zero must not be conflated. Neither form establishes authorship/provenance. |
| `config --lang zh` / `--lang xx` | Declared disabled Chinese can be inspected; unknown `xx` fails. Successful language inspection does not mean that language is enabled for output. |
| `config mounts` | Consecutive pretty-printed JSON objects, **not an array and not one JSON object per line**. Decode until EOF, retaining grouping/order and rejecting trailing non-JSON data. |
| Mount ownership | First object is `path: project`; the OINK object has `owner: project`, its own `dir`, and separate mounts. Do not copy imported mount records into the project list. |
| Mount option coverage | Mount-stream records omit `files`, `disableWatch`, and richer fields that appear in full config. The stream also lacks explicit/default provenance. Source declarations plus the full config remain required. |
| Default mounts | Preserving the conventional `layouts`/`static` entries and adding external mounts kept untouched component defaults and OINK mounts. An explicitly declared nonexistent `layouts` directory was absent from the mount stream while still present in full config. These are different views. |
| Custom mounts | Source/target order, `disableWatch: true`, and `files: [keep.txt]` survived composition. `keep.txt` and the shared sentinel published; excluded files and the replaced project favicon did not reappear. |
| Legacy `includeFiles` | Config and mount probes returned success, but the finite build exited 1 with a removed-setting error. That failed build nevertheless left an assembly manifest. Detect unsupported source fields and always require successful build completion. |
| Candidate differences | Only `module`, `outputformats`, `outputs`, `params`, and the intentionally different per-probe `publishdir` changed. Existing output definitions, non-home output lists, and language settings matched. |
| Environment overrides | Both `HUGO_PARAMS_TYSE_REQUEST_LANGUAGE` and alternate-delimiter `HUGOxPARAMSxTYSExREQUESTxPROOF_ID` overrode the overlay request. Candidate verification must check actual values. |
| Config-directory precedence | A fixture's `config/development/params.json` overrode the appended overlay's proof ID. Appending a config file is insufficient proof of precedence. |
| Content-policy equivalence | `HUGO_BUILDDRAFTS=true` appeared in config and included a fixture draft in the actual eligible member sequence; without it the draft was absent. |
| Flag boundaries | `hugo config --buildDrafts` and `hugo config mounts --format json` failed as unsupported flags. The shared context must be mapped per subcommand, never copied indiscriminately. |

The custom mount control was corrected **only in its fixture** from removed
`includeFiles` to supported `files`, then both base and candidate builds passed.
The [current module documentation](https://gohugo.io/configuration/module/#files)
describes `files` and the deprecations. P2/P4 should report unsupported legacy
declarations rather than silently translate them. Configuration verification
establishes effective settings; it cannot certify that Hugo can render the site.

P0 used a deliberately small, explicit environment to make these probes
repeatable. This does not revise the production design to discard arbitrary
inherited variables. The future inspection/build operations must share a
captured environment with explicit set/unset policy, a private execution-state
representation, and redacted reports. That persistence schema remains P1 work.

### 7.4 External templates, output paths, and scope compatibility

Both JSON and YAML overlays worked outside the site. Hugo selected standalone
`layouts/home.tyse.html` and `layouts/home.tysemanifest.json`, rather than the
ordinary OINK page shell. The generated artifacts were:

```text
<destination>/_tyse/document.html
<destination>/_tyse/manifest.json
<destination>/tyse/print.css
```

With `baseURL=https://example.org/manual/`, the manifest instead reported
`/manual/_tyse/document.html` and `/manual/tyse/print.css`; the physical files
stayed at the same destination-relative locations above. P5 must remove the
qualified publication prefix when mapping local URLs to files, not prepend it
to the destination. Normal website pages retained their ordinary URLs: the
new formats did not become the primary page output.

Rendering `(.page.Markup $scope).Render.Content` worked with scope
`tyse:starter-book:en:p0-chapter-2`. The first unadapted rendering still emitted
OINK's code component; choosing a scope alone did not choose print behavior.
The scope contract follows Hugo's [Markup API](https://gohugo.io/methods/page/markup/).
Two compatibility dispatchers were then exercised:

| Template | Inside `tyse:` scope | Other scopes |
| --- | --- | --- |
| `_markup/render-codeblock.html` | Static escaped `pre`/`code`, using the source page's code content | Delegate to the resolved OINK original |
| `_shortcodes/book-toc.html` | Suppress the authored list because the assembly supplies its selected contents | Delegate to the resolved OINK original |

The originals were made callable through **file mounts**, for example:

```yaml
# Additional records after preserved project mounts and integration mounts.
- source: <resolved-oink>/layouts/_markup/render-codeblock.html
  target: layouts/_partials/tyse/upstream/render-codeblock.html
- source: <resolved-oink>/layouts/_shortcodes/book-toc.html
  target: layouts/_partials/tyse/upstream/book-toc.html
```

The dispatch condition was `strings.HasPrefix hugo.Context.MarkupScope "tyse:"`.
The wrappers did not set OINK Page Store flags. Normal scopes passed the
original context to the aliased partials. P3/P4 must inventory these intentional
overrides and alias paths, reject project collisions, and bind the actual OINK
source digests. This is a version-specific compatibility arrangement, not a
generic ability to invoke whichever template was overridden.

The qualified book also exercised ordinary headings, links, inline code, and
the final chapter's tip callout. It did not qualify arbitrary OINK shortcodes,
specialized diagram code fences, footnotes, embedded widgets, or images.

### 7.5 Normalization and parser decisions

**Choose a separate Go DOM pass after Hugo exits successfully.** Keep raw Hugo
HTML for diagnosis; derive normalized HTML, then validate/capture that result.
Do not implement general fragment rewriting with regular expressions in a
Hugo partial or describe `normalize-fragment` as a built-in Hugo function.

A temporary Go probe using `golang.org/x/net/html` **v0.49.0** parsed and
serialized the actual single-, two-, and full-book documents. It prefixed local
IDs with the member anchor, updated fragment references, and retained code
text. For chapter 2 this produced, for example,
`tyse-en-book-02-structure--map`. An additional controlled HTML fixture showed
that two members may each have `id="map"`, selected links can become internal
links, an omitted-page link can remain a website URL, and a relative image URL
can resolve against the originating page. Literal `id="map"`, `href="#map"`,
and escaped HTML inside code were unchanged.

**Contract revision:** add `source_url` to each manifest member and its matching
HTML wrapper, populated from Hugo's page URL. The prototype carried that value
only in `data-tyse-source-url`; it must become checked manifest evidence in P1/P3
before production normalization trusts it. Do not reconstruct source URLs from
logical paths. Record the normalization version and raw/final hashes with the
assembly result; request revision and member membership remain unchanged.

The probe establishes feasibility, not a finished normalizer. P1 must specify
a collision-safe member-anchor encoder; the prototype's readable slash-to-dash
mapping is only suitable for this known flat fixture. P3/P5 still need duplicate
ID, ID-reference attribute, malformed-structure, URL-policy, unsupported-feature,
and transformation-validation rules.

Use the direct HTML parser dependency rather than pulling in a renderer. For
CSS discovery, `github.com/gorilla/css/scanner` **v1.0.0**, already used in the
sibling DOM module, exposed quoted `@import` strings and literal image/font
`url(...)` tokens in a separate probe. This selects a small lexical dependency,
not an already implemented CSS resource collector. A temporary module wrapper
was needed to use its pre-module cached sources via a local Go replacement;
the library source was unchanged. No sibling Go module was modified/imported.

The initial resource profile should cover static HTML, local stylesheets,
literal CSS imports/URLs, ordinary raster-image URLs, and font URLs captured as
bytes. P5 must supply syntax/context handling, CSS escape handling or explicit
rejection, recursive traversal, URL containment, and copy validation. Until
covered, `<base>`, `srcset`, SVG, `data:` resources, dynamic URL functions,
scripts, iframes, and unsupported embedded features must fail explicitly.
CSS tokenization alone is not closure validation; no image/font capture or
typesetter/CSS-layout compatibility claim was made in P0.

### 7.6 Measured results and remaining work

The retained [report](qualification/p0/report.json) records **45 passing P0
checks**, including expected failures. These are qualification assertions,
not the twelve milestone acceptance criteria and not production Go tests.

| Control | Observed outcome |
| --- | --- |
| Chapter 2 | One manifest member, authored number `2`, expected prose/code/headings, one generated contents list; no root/other chapter body |
| Full book | Root plus four chapters in canonical order, with one assembly contents list and suppressed root shortcode list |
| Chapters 2/3 | Canonical 2/3 order even when the requested filter listed 3 before 2; authored numbers retained |
| Missing chapter | Hugo exited 1 with an ineligible-selection error; not a successful empty assembly |
| Ordinary website | All 145 baseline files byte-identical across the raw/scoped chapter-2, whole-book, two-chapter, and YAML-overlay controls |
| Reduced book fixture | All 82 existing baseline files byte-identical after enabling chapter-2 assembly |
| Custom-mount fixture | All 146 existing baseline files byte-identical after adding assembly; filters and shared files preserved |
| Static stylesheet | Published CSS bytes matched the external package input |
| Original inputs | Original site and cached OINK inventories unchanged |

The four P0 gates are satisfied as follows: dedicated outputs were emitted by
real finite Hugo builds; source rendering and web/scope separation were
demonstrated; mount ownership/preservation and probe coverage gaps were
observed; and normalization, locator/schema changes, parser choices, and the
qualified process context are now explicit.

At the end of P0, P1–P6 remained open. P0 itself supplied no adapter CLI, settings editor,
inspection snapshot implementation, verified-plan state machine, production
template package, strict manifest validator, resource collector, atomic
promotion, or PDF output. Requalify before changing Hugo/OINK versions, using
normal module resolution, adding enabled languages, or expanding rendering
features beyond the recorded controls.

## 8. P1 implementation record — 2026-12-03

### 8.1 Delivered boundaries

The module is `github.com/npillmayer/hugo-adapter`, with a minimum Go version of
**1.25.0**. Validation used Go 1.25.6 on Darwin/arm64. This is the adapter's own
requirement; it neither changes nor satisfies the example site's Go 1.27.4
module-resolution requirement. The sole direct third-party dependency is
`gopkg.in/yaml.v3 v3.0.1`, pinned with checksums. No Hugo internals, sibling
module, typesetter, DOM parser, or CSS parser is imported in P1.

| Package | Implemented operations | Explicit boundary |
| --- | --- | --- |
| `internal/contract` | Request/manifest schema v1, selection/policy checks, `source_url`, diagnostics, typed identities, strict JSON decoding, member-anchor encoding | Checks data shape, not an actual Hugo selection, HTML document, or resource closure |
| `internal/project` | Load/create adapter YAML; typed site/publication/proof edits; `Use`; resolve desired proof/context; environment overrides; revision-checked `Save` | Does not read Hugo config contents, execute Hugo, check chapter existence, or choose a replacement automatically |
| `internal/workspace` | Owned workspace initialization, write-once artifact directories/inventories, reference compare-and-swap, exclusive generations, rooted file access, writer locks | Implements storage mechanics; verification, applicability, and promotion decisions remain stage/application responsibilities |

The build/check entry points are standard `go build ./...`, `go test -race ./...`,
and `go vet ./...`, documented in the repository README. No placeholder CLI or
successful inspection/assembly operation was added. Tests use temporary
directories and an adapter settings fixture; they do not need a Hugo executable
or the original example site.

### 8.2 Settings and identity decisions

The adapter retains the combined schema-v1 YAML design. It accepts a configured
site before any publications/proofs exist, so future `inspect` need not require
an active proof. An active proof is required only for desired-request resolution.
Missing settings paths are not guessed by these APIs; the CLI's eventual
`./tyse.yaml` convenience remains P6 work.

Documents are immutable snapshots. Typed edits return a new document and do not
save or activate it implicitly. `Use` changes desired activation explicitly;
`Save` compares the original exact-byte file revision, commits, and returns a
document carrying the new revision. A stale caller must reload. `Parse`/`New`
have an absent-file precondition; they cannot adopt an existing file accidentally.

The implemented defaults are navigation order, authored numbering, included
root content at publication level, inherited root policy at proof level,
contents enabled, and website links for omitted references. False overrides
remain distinct from omission. A proof must supply exactly one of `all: true`
or a nonempty `include` sequence. An edit replaces the entire selection and
removes the previous mode's keys. Editing a publication or proof does not select
it. Page existence and membership remain unverified until Hugo supplies them.

Settings-relative site/work/package paths resolve against the adapter file.
Path-valued site edits use an explicitly supplied absolute command directory;
Hugo config-file order and source-relative config-directory spelling are retained.
Managed work paths must not overlap the configured source/package trees, also
checking existing symlink ancestors. Later stages must repeat path/freshness
checks and account for external mounts discovered by inspection.

The YAML editor preserves unrelated keys, order, and comments in supported
documents; it may normalize formatting. Duplicate keys, unknown fields,
multi-document input, nulls, scalar type coercion, aliases/anchors, and merge
keys are rejected instead of silently rewritten. The input limit is 1 MiB.
This strict schema applies to **adapter settings**. P2 now uses a separate,
extensible representation retaining Hugo source and raw probe evidence (section 9).

Identity roles are now explicit:

| Identity | Inputs/meaning |
| --- | --- |
| `FileRevision` | Exact file bytes; protects editing even if a change is only a comment |
| `ConfigRevision` | Resolved active request and relevant context, including effective environment identity; excludes its own revision field |
| `InspectionID` / `PlanID` | Separate hash domains/types; future stages supply semantic input projections, excluding observation metadata |
| `GenerationID` | Random 128-bit identifier for a distinct run/allocation; not a configuration revision or timestamp |
| `EnvironmentID` | Canonical effective environment values; distinguishes actual execution contexts without displaying values |

Hashing uses SHA-256 with domain/version separation and deterministic JSON.
Requested include paths are sorted as a set for desired identity; their YAML
spelling/order remains authored, and **Hugo still determines publication order**.
Editing an unused proof or a comment does not change the resolved active request.
Changing active intent, its publication, its configured context, or inherited
environment values does. P1 identities do not certify executable/package bytes
or external-input freshness; P2/P4 add that evidence.

Process environment changes support explicit set, unset, and inherit. Empty
assigned strings are values, not unset instructions. Conflicting instructions
for a name are errors. The caller supplies the inherited environment snapshot;
resolution never silently reads a different `os.Environ()` later. Captured values
stay in memory, and environment JSON/formatting is redacted. Explicit overrides
are intentionally saved in YAML; inherited credentials are not. P2's explicit
environment rebinding and private-evidence policy are recorded in section 9.3.

### 8.3 Manifest/normalization contract carried forward from P0

The schema includes `resolution.eligible_paths` and requires each member's
`source_url`, alongside logical path, source filename, role, title, number, and
anchor. Schema decoding rejects unknown, duplicate, incorrectly cased, missing
required, null, and trailing JSON data. Required booleans cannot silently become
false by omission. The shape check is deliberately separate from P5's comparison
against a plan, canonical sequence, DOM, and resource inventory.

The member anchor is now defined as:

```text
tyse-<lowercase hex of language UTF-8 bytes>-<lowercase hex of logical-path UTF-8 bytes>
```

This distinguishes `/book/a-b` from `/book/a/b` and preserves language identity.
The member encoding cannot contain `--`, reserving that separator for P3/P5's
heading-ID normalization. The readable P0 slug was experimental and must not
become the general encoder. P0's archived manifests remain unchanged historical
evidence; they predate this finalized draft contract and are not valid production
manifest fixtures. `static-basic-v1` and `member-dom-v1` name the intended
validation/normalization profiles without claiming their implementation.

### 8.4 Storage guarantees and limits

An owned workspace has a schema-v1 marker tied to the canonical adapter-settings
path. Initialization accepts a new/empty directory, or one containing only that
explicit settings file and its empty adapter lock. Foreign contents, ownership
mismatches, and managed symlink destinations are refused. `os.Root` confines
managed filesystem operations; files use private permissions.

Artifact directories under `inspections/`, `plans/`, and `assemblies/` are staged
privately, indexed by exact-byte file digests, and renamed into place. Reusing an
ID with identical verified bytes succeeds; different bytes conflict. Missing,
extra, symlinked, or modified files invalidate inventory checks. Stored bytes
do not alias the caller's buffers or mutable source-file links.

References under `state/` are versioned artifact pointers. Updates require both
the expected reference-file revision and an intact target artifact. A failed
precondition or pre-commit I/O error leaves the previous reference intact. A
stored artifact or reference alone makes no claim that a plan is verified or an
assembly is valid. `AllocateGeneration` creates a unique owned build directory
and an empty `hugo/` destination; it does not launch a build.

Adapter writers use nonblocking OS file locks. Contention returns a distinct
busy error; locks release when the file/process closes. Locking is implemented
on Darwin/Linux and qualified here on Darwin/arm64. Other platforms report
unsupported writes. `WithLock` supports a later application's serialized
freshness-check/reference-update sequence. Its callback performs operations
serially, and its transaction cannot be used after the callback returns; it is
not a multi-operation rollback transaction.

New file contents are synced before atomic replacement. The rename is the
commit point; this provides **atomic visibility**, not a power-loss durability
or crash-recovery protocol. A noncooperating editor can still race the final
revision check and rename; observed prior manual changes are rejected, but an
ordinary filesystem offers no universal compare-and-swap against arbitrary
editors. P4/P5 must coordinate desired-state edits and promotion under the same
workspace lock; the storage layer does not decide which proof is current.
Failed generation/staging remnants are never promoted automatically. Recovery
and garbage collection remain later work.

### 8.5 Acceptance evidence and next phase

| P1 gate | Evidence |
| --- | --- |
| Chapter-2 intent resolves correctly | Fixture resolves English, `/book/02-structure`, root omitted, contents enabled, authored number policy, `book-a5`, and the explicit replacement; no site/executable is needed |
| Selection, inheritance, environment semantics are explicit | Include replacement, include/all transitions, false/inherited root and contents values, config-list reset, and set/unset/inherit tests |
| Invalid/conflicting edits preserve saved settings | Invalid hand/typed edits, schemas, duplicates, unknown fields, aliases, stale snapshots, manual changes, and simultaneous settings writers tested; comments survive valid edits |
| Relevant revisions are stable | Unused-proof/comment edits preserve desired revision; publication/context/inherited-environment changes alter it; request self-hashing and hash-domain conflation tested |
| Storage refuses unsafe/unowned changes | Foreign directories, mismatched owners, traversal, symlink namespaces/files, unmarked artifact directories, corrupt bytes, absent targets, stale references, concurrent writers, expired transactions, and injected rename failure tested |

Validation commands used Go 1.25.6 with `GOTOOLCHAIN=local`, `GOWORK=off`, an
external temporary build cache, and dependency downloads disabled. Build,
race-enabled tests, and vet passed. The original site's 438-file inventory was
rechecked against the P1 baseline; no Hugo, original-site, or theme changes were
made. The only build products are temporary Go cache/test files.

At P1 completion, P2 remained to implement inspection on these contracts and storage
primitives. It needed its own `InspectionSnapshot`, supervised Hugo runner,
capability and source inventory, mount-stream decoder, provenance/freshness
rules, and private execution-context policy. None of those operations is
represented as implemented or successful by P1.

## 9. P2 implementation record — external Hugo inspection

Implemented on 2026-12-03 in `internal/hugo`. P2 inspects configuration; it
does not render a publication, generate/apply an overlay, or provide a CLI.
The API works before an active publication/proof has been configured, through
`project.Document.InspectionContext`. The user's choice of **urfave/cli v3**
is recorded for P6; the dependency has not been added prematurely.

### 9.1 Process and invocation boundary

`ProcessRunner` launches an explicit executable, argument vector, working
directory, and captured environment with no shell and no implicit environment
inheritance. It bounds retained stdout and stderr independently, records total
byte counts and truncation, and preserves private output and underlying exit
status. Launch failure, nonzero exit, timeout, cancellation, excess output, and
incomplete descendant cleanup are distinct unsuccessful results.

On Darwin/Linux the child runs in a new process group. Cancellation or timeout
signals the group, escalates to killing it after a grace period, and reaps the
leader. Even a zero-exit leader is unsuccessful if it leaves same-group
descendants or inherited pipes behind. Tests exercise both pipe-holding and
disk-writing descendants. This supervises ordinary Hugo/Go children; it is not
an OS sandbox or a guarantee against processes deliberately escaping their
group. Other platforms currently refuse process launch. Source-only inspection
does not need the runner.

The inspector resolves the executable from the **captured** PATH (or explicit
path), hashes its bytes with a streaming file hash, and checks its release and
required command capabilities. Full probes are qualified for Hugo **0.170.1**:

```text
hugo version
hugo config --help
hugo config mounts --help
hugo config <common context> --format json --printZero [--lang LANGUAGE]
hugo config mounts <common context>
```

The common context explicitly supplies source, ordered config filenames,
config directory, Hugo environment, adapter-owned cache, and an external
destination; optional fixed clock and base URL are shared. Mount probes do not
receive unsupported format/language flags. Enabled language views are queried
separately. Arbitrary semantic/build flags are rejected until their inspection
mapping is qualified; they are never silently dropped. Environment overrides
are checked separately and captured unchanged for every child.

Full inspection initializes/opens the owned workspace and uses `cache/hugo`
there. Existing cache symlinks and workspace overlap with observed external
mount/module inputs are refused. Hugo's own lock behavior is retained. The
adapter runs no dependency repair, download, or update command. It does not
silently replace the user's environment to force success.

### 9.2 Source evidence, effective values, and provenance

Source inventory records selected files, excluded/default discovery candidates,
missing candidate paths, configuration-directory membership, Go module/workspace
inputs, vendor presence, explicit local module roots/configurations, and mount
source existence/canonical paths. YAML/JSON source bytes and declaration
line/column locations are retained separately from effective values. Source
spelling, including arbitrary parameter-key casing, is preserved. Locations
are **candidate declarations**, not claims about which declaration won.

`golang.org/x/mod v0.30.0` parses `go.mod` without launching Go, so the site's
newer declared Go version does not force a toolchain download merely to inspect
its dependency declaration. The declared module path/version remains separate
from Hugo's resolved path/version/directory/owner. A local OINK replacement has
an empty resolved version; that is not rewritten into a claimed resolved
`v1.7.0` identity. Future package verification must bind actual package bytes.

Hugo config is decoded as an object, and mount output as a **stream of objects**,
not an array or JSONL. Raw object values retain unknown fields, large integers,
array order, and absent/null/zero distinctions. Required known fields and
duplicate keys are checked. Unsupported output shapes fail effective inspection.

The report projects enabled languages, selected-language outputs, module
ownership, and project/imported mounts. For project mounts, `files`,
`disablewatch`, and `sites` come from full config because the stream omits them.
Membership/order must agree between the two probes before planning is allowed.
Imported mount options remain in their source evidence; the adapter does not
invent effective defaults absent from the stream. Project origins distinguish
matching declarations, P0-qualified component defaults, and unknown origins.
Unknown/untracked ownership, missing module resolution, or contradictory mount
views prevents planning. Removed `includeFiles`, `excludeFiles`, and `lang`
mount fields are detected from source before launch, even though a Hugo config
probe alone can accept them.

### 9.3 Coverage, freshness, and private storage

The snapshot separates `source_inventory`, `effective_resolution`,
`can_plan_overlay`, and `input_consistency`. `Inspect` returns useful partial
evidence plus `ErrIncomplete` on full-inspection failure. Source-only inspection
launches nothing and creates no workspace; it cannot report effective values
or planning capability. A fully resolved but unsupported planning context may
return nil error with `can_plan_overlay: false`.

Successful full inspection rechecks source inventories and executable bytes
after the probes. Changes invalidate effective resolution with `ErrStale`.
`CheckFreshness` subsequently rebinds the caller's document/environment/options
and rechecks observed configuration/module inputs, absent-path membership,
mount-source presence, and executable identity. It does not rerun Hugo or
upgrade coverage. Failed probes retain `not-rechecked` consistency rather than
claiming a verified stable result.

This is an observed configuration check, **not an atomic source snapshot**.
Markdown bytes, all template/asset bytes, page membership, template lookup,
and resources are outside P2's freshness claim. P3/P4/P5 still own package
digests, candidate verification, and assembly input/output validation.

`Report()`, JSON, and formatting expose a safe projection: environment identity,
source paths/digests, capability facts, and generic diagnostics. Parameter
values, raw process messages, full config, and source bytes are available only
through the explicit `Evidence()` API/private retention. Raw version banners
are private too; the report exports the recognized numeric release. The captured
environment **map is never serialized**. Values which Hugo echoes into config
or process output can still occur in private evidence; that evidence must not
be treated as a sanitized export. Paths and configuration key names remain
visible in reports.

`Retain` writes `report.json` and `private-evidence.json` into an immutable,
private-permission inspection artifact. A semantic inspection ID excludes
observation time and process duration. A separate random observation ID makes
repeated observations retainable without immutable-file collisions. Loading a
report does not restore authority to execute: callers must provide the
environment again and pass freshness/capability gates. Private source/config
evidence can contain secrets and is not the eventual CLI's public JSON output.

### 9.4 Qualified scope and plan refinements

The first full-inspection path deliberately qualifies **one explicitly named
YAML/JSON root config**, local module imports/replacements, and explicitly
disabled Go/Hugo workspaces. This covers the chapter-2 base context. English
as the only enabled language is required for automatic planning. Other enabled
language views can be observed without extending that planning claim.

At P2 completion, TOML, automatic/ambiguous config discovery, multiple config-file composition,
nonempty config-directory composition, source aliases/merge keys, vendoring,
legacy theme/directory selection, unqualified environment overrides/import
options, and ordinary remote/module-cache resolution yielded partial
evidence with diagnostics. Missing local modules do likewise. Existing source
bytes are still retained; no failure is repaired automatically. File/directory
inventory sizes and process output are bounded.

**P4 prerequisite (now completed in section 11):** extend the inventory/capability gate to the ordered
base-plus-overlay config list and qualify its candidate mount composition before
using this inspector to certify generated overlays. The P0 multiple-file and
config-directory precedence experiments remain the evidence to test against.
Do not bypass the P2 gate or copy source-only observations into a verified plan.
Broader TOML/config-directory/ordinary module-resolution support can be added
without changing the snapshot's distinction between observation and capability.

No diagnostic CLI was needed for P2. The opt-in Go integration test exercises
the production inspector directly; P6 remains responsible for command syntax,
JSON schema policy, exit codes, and urfave/cli v3 wiring.

### 9.5 Acceptance evidence

| P2 gate | Evidence |
| --- | --- |
| Qualified Hugo/OINK inspection | Real Hugo 0.170.1, copied site config, copied OINK source: English; home `html`, `rss`, `markdown`, `llms`; seven project mounts; five imported mounts; declared `github.com/pgsty/oink v1.7.0` separated from the local replacement |
| Deliberate source-only mode | Tests use an unavailable dependency and a runner that must never be called; no workspace created; only source coverage reported |
| Bound context and freshness | Tests change inherited environment, replacement, project/module config, executable, mount-source presence, and previously absent config-directory files; changes between probes return `ErrStale` |
| Conservative capability handling | Unknown release, malformed mount stream, removed fields, semantic flags, untracked module ownership, contradictory mounts, and unqualified input composition cannot permit planning |
| Supervised failures | Real helper processes test exact argv/cwd/environment, launch/nonzero failures, timeout, cancellation, bounded output, and descendant writers/pipes |
| Private/immutable evidence | Report redaction, explicit private evidence, no captured environment-map persistence, defensive copies, stable semantic IDs, distinct observation retention, and symlink/overlap refusal tested |

The real test is opt-in. Set absolute paths to the installed Hugo executable
and an **already available** OINK directory; optionally provide the example
site's `hugo.yaml` as a read-only input:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P2_HUGO=/absolute/path/to/hugo \
  TYSE_P2_OINK=/absolute/path/to/oink \
  TYSE_P2_SITE_CONFIG=/absolute/path/to/tyse-docs/hugo.yaml \
  go test ./internal/hugo -run '^TestRealHugoInspection$' -v -count=1
```

The test copies the config and theme to a temporary directory, creates a fixture
module declaration and private Go/Hugo caches, and invokes configuration probes
only against that copy. It does not copy/render the original content or launch
Hugo with the original site as its source. Its child environment disables
dependency downloads and uses the explicit copied-theme replacement, matching
P0's qualified route. This is inspection acceptance, not chapter-2 assembly.

Validation used Go 1.25.6: build, race-enabled tests, vet, and the opt-in real
Hugo test passed. The original site's 438-file inventory was rechecked without
changes. No Git operations were performed; Git remains the user's responsibility.
P3 was the next implementation phase at P2 completion; its record follows.

## 10. P3 implementation record — external OINK assembly package

Implemented on 2026-12-03. P3 supplies a versioned external Hugo package and the
shared `member-dom-v1` normalization pass. The real-build tests construct their
own disposable overlays. There is still no production planner, apply operation,
assembly coordinator, resource collector, CLI, or PDF output.

### 10.1 Package and module boundaries

`integration/oink/` is the explicit local package directory. Its schema-v1
`package.json` identifies **tyse-oink 0.1.0**, Hugo **0.170.1**, and the declared
OINK dependency **github.com/pgsty/oink v1.7.0**. It records ten package files
with domain-separated file hashes, the two complete output-format definitions,
the physical artifact locator, `static-basic-v1`, `member-dom-v1`, and three
upstream compatibility requirements. The descriptor's own bytes determine the
package ID; it does not include itself in its inventory.

`internal/integration.Load` checks descriptor/schema/compatibility, exact file
membership and bytes, and refuses symlink/nonregular entries. `BindUpstream`
checks the actual resolved OINK files for the code-block hook, `book-toc`
shortcode, and `book/pages.html` navigation entry point. It also inventories
and hashes the entire local upstream tree, covering transitive navigation and
rendering dependencies. The declared version, actual directory, and source
digest remain distinct facts. Nothing installs, downloads, or updates a theme.

Two additional file mounts expose the resolved original hook/shortcode at
`layouts/_partials/tyse/upstream/…`. `AdditionalMounts` returns the external
layout/style mounts and these aliases; it does **not** compose or replace the
site's existing mounts. Package virtual paths are derived from the verified
inventory and alias requirements. `CheckProjectClaims` rejects project files
colliding with those paths, upstream compatibility entry points, or reserved
TySE namespaces. P4 must supply the complete project virtual-file inventory,
including nonstandard mounts, and verify precedence through Hugo.

`internal/assembly.NormalizeMembers` is the production transformation used by
the P3 tests and intended for reuse by P5. It reads no source Markdown, launches
no process, writes no files, and returns no validated/promotable assembly state.
Its direct parser dependency is `golang.org/x/net/html v0.49.0`, as qualified in
P0, with no sibling renderer-module dependencies.

### 10.2 Selection, source rendering, and ordinary output

The standalone home HTML/JSON templates share `tyse/resolve.html`. The resolver
validates required request fields, revision/policies, selection shape, and
matching language/root. It obtains the navigation sequence from OINK's existing
`book/pages.html`, removes the root from `eligible_paths`, excludes `no_print`
members, and filters in canonical order. Root content is a separate choice.
Missing, ineligible, duplicate, or empty selections fail with Hugo errors.
The assembly does not redefine the shared OINK navigation partial.

The qualified eligible sequence is:

```text
/book/01-preview
/book/02-structure
/book/03-customize
/book/04-deploy
```

The manifest includes the exact request, complete eligible sequence, selected
member sequence, authored numbers, source filenames and URLs, roles/titles,
contract anchors, and HTML/style URLs. The member anchor implementation in Hugo
uses the same UTF-8 hex encoding as `contract.Anchor`; it does not reuse P0's
readable slash-to-dash prototype.

The render scope includes publication, language, and request revision. Each
member's **own page** renders through `.Markup(scope).Render.Content`. Within
that scope the code-block hook emits escaped static `pre/code`; the contents
shortcode emits nothing. The assembly's contents partial emits exactly one
selected list when `toc` is true. Both dispatchers delegate to the aliased OINK
original outside the TySE scope, without setting OINK page-store flags.

The raw HTML wrappers carry matching logical path, source filename/URL, role,
authored number, and member anchor. Minimal CSS is local and has no external
imports/fonts/scripts. `book-a5` remains requested metadata, not a proven page
layout or font choice. Physical outputs remain:

```text
_tyse/document.html
_tyse/manifest.json
tyse/print.css
```

With `baseURL=https://example.test/manual/`, emitted URLs include `/manual/`;
the physical destination paths do not. This case is included in every P3 real
build, so later URL-to-file mapping cannot assume a root-only publication.

### 10.3 Normalization contract now exercised

Normalization requires strict manifest shape and matching member wrappers in
the same order under `main`, plus a raw normalization marker. Source URLs come
from the manifest/wrappers, never from guessed logical-path-to-URL conversions.
It namespaces local IDs with `<member-anchor>--`, rewrites supported ID-reference
attributes, turns selected-page links/fragments into internal anchors, and
resolves omitted-page links against their originating website URLs. Relative
image sources are resolved from that same source context. No network fetch or
resource copy occurs.

Duplicate IDs within a member, unresolved selected fragments/ID references,
ambiguous member URLs, wrapper disagreement, and accidental repeated
normalization fail explicitly. Identical original IDs in different members are
allowed and become distinct. Literal code text containing `id=`, `href=`, and
escaped tags is unchanged. The real chapter-2 test checks all directory-listing
text as supplied by Hugo's code-hook `Inner`; Hugo itself omits its final
fence-adjacent newline. The Go pass checks code text again after serialization.

The initial transform accepts explicitly balanced static HTML. Duplicate
attributes, parser-driven element-tree repair, scripts, SVG, iframes, inline
styles/events, `srcset`, unsafe URL schemes, ambiguous encoded path separators,
and resources outside the publication fail. HTML with optional tags removed by
minification is not qualified. This is intentionally narrower than all HTML or
all OINK features; unsupported cases must not be silently promoted later.

Raw HTML remains untouched. The result carries the normalization profile and
separate raw/final file digests; only the new bytes contain the normalized
marker. This does **not** establish complete `static-basic-v1` coverage. P5 must
still bind manifest/request/metadata to a verified plan, validate the complete
DOM and resource closure, handle CSS dependencies, map URLs to contained files,
capture bytes, and decide promotion eligibility. It must reuse this pass rather
than implement a second fragment-rewriting algorithm.

### 10.4 Disposable fixtures and measured outcomes

`TestRealOINKAssembly` copies the original site without `.git`, existing
`public/`, or its Hugo lock, and copies the already available OINK tree into a
temporary directory. All caches, overlays, raw output, normalized output, and
mutation controls are external temporary files. Go/Hugo workspaces, proxies,
and automatic toolchain downloads are disabled; the copied OINK tree is selected
through the explicit local replacement qualified in P0.

The fixture uses the same fixed clock, development environment, and base URL
for baseline and assembly builds. **Fixture-only adjustment:**
`--enableGitInfo=false` avoids requiring or copying repository history. The
original config is unchanged; this qualifies website preservation under that
explicit fixture context, not Git-derived last-modification metadata. No Git
command is run. Hugo's own lock behavior is retained; warnings are not promoted
to panics or suppressed.

| P3 control | Observed result |
| --- | --- |
| Chapter 2 | One member and one contents link; title `Understand the Structure`, number `2`; all three headings namespaced; exact rendered listing text; no root/other chapter body |
| Full book | Root plus all four chapters, in canonical order; five matching contents links; no authored/unfiltered `book-toc` list |
| Chapters 3/2 requested | Canonical chapters 2/3 emitted, authored numbers retained, two matching contents links |
| Contents disabled | Chapter 2 emitted with no generated contents list |
| Ordinary website | All **145** baseline output files byte-identical in each of the four successful assembly controls |
| Manifest/HTML/resources | Strict manifest decode; exact request and eligible sequence; wrapper and contents targets match; base-path URL mapping and exact package CSS verified |
| Ineligible members | Missing path, root requested as chapter, unrelated section, `no_print` chapter, and draft-excluded chapter all produce nonzero Hugo results |
| Malformed requests | Duplicate selection, missing boolean, string boolean/schema, invalid revision, and unknown field all produce nonzero Hugo results |
| Package controls | Modified/extra/symlinked files and unsupported descriptor rejected; project collisions rejected; changed upstream shortcode digest rejected |
| DOM controls | Duplicate/ambiguous IDs, unresolved references, malformed/repaired structures, unsupported embeds/attributes/URLs, wrapper mismatch, and repeated transformation rejected; cross-member links and literal code preserved |

The tested package ID is
`file-83fdcab6f8d561dedbe98a535e501e5a911cbd0b286f04c3cb2eb61302490e93`;
the copied upstream inventory ID is
`file-062ff05f8d9acb40f3972f493103639840ec97596a88e0e77f2db90809b8d95d`.
These are observed source identities, not portable absolute paths or proof of
ordinary unreplaced module resolution. Output digests appear in verbose test
results; generated websites and executables are not stored in the repository.

Run the real acceptance test explicitly with available local inputs:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P3_HUGO=/absolute/path/to/hugo \
  TYSE_P3_SITE=/absolute/path/to/tyse-docs \
  TYSE_P3_OINK=/absolute/path/to/oink \
  go test ./internal/integration -run '^TestRealOINKAssembly$' -v -count=1
```

Ordinary `go test` runs package/normalization tests without Hugo or the original
site; this test skips unless all three inputs are provided. Build, race-enabled
tests, vet, and the real-Hugo acceptance test passed with Go 1.25.6. Before/after
inventories matched **438 original site files** and **1,303 cached OINK files**.
Hugo and the original site/theme were unchanged, and no Git operations occurred.

### 10.5 Remaining phases

P3's five acceptance gates are satisfied for the qualified English starter-book
context. P4 has since completed ordered base-plus-overlay inspection, package
binding, preservation/collision checks, candidate verification, and exact
artifact application; see section 11. P3's test-local overlay builder remains
fixture code, distinct from the production planner.

P5 must coordinate successful process completion, normalization, complete
validation/capture, freshness checks, and promotion. P6 remains responsible for
the urfave/cli v3 command interface. The chapter-2 **end-to-end milestone** is
therefore still open despite successful P3 fixture assemblies.

## 11. P4 implementation and qualification record

Implemented on **2026-12-04** in `internal/plan`, with focused extensions to
`internal/hugo` and `internal/workspace`. No dependencies were added. The
operations are Go APIs; the urfave/cli v3 interface remains P6 work.

### 11.1 Operation boundary and base reconstruction

`plan.Service` provides three operations:

| Operation | Inputs | Result and authority |
| --- | --- | --- |
| `Create` | Saved adapter settings path, explicit inherited environment, Hugo inspection options | Inspect base, compose/stage exact candidate, verify through Hugo, retain verified plan; never apply |
| `Read` | Settings path, environment, explicit plan ID | Stored review with separate application state and `not-checked` freshness; no implicit verification |
| `Apply` | Settings path, environment, explicit verified plan ID | Reload and recheck relevant inputs, reprobe staged candidate, atomically select active plan |

Planning uses the P1 active proof and resolved publication, including selection,
root-body and contents policy. The operation obtains a live P2 snapshot rather
than accepting deserialized report JSON as verification authority. Relevant
desired settings, executable identity, language, inherited/overridden environment
identity, clock/base URL options, and ordered config context are bound into the
plan. The request revision also binds the integration package digest and
inspection options; observation timestamps and probe durations do not affect
plan identity. Editing an unused proof does not invalidate the active request.

The base is always inspected without a prior managed overlay. If the author's
adapter config list includes the **currently applied** plan's exact owned,
inventory-verified overlay path, the planner removes that entry from its
in-memory base context. It does not edit the saved settings or subtract fields
from an augmented effective map. An unrecognized input under the managed plans
directory blocks planning. An external file with `params.tyse` or reserved
output names is an unowned conflict, regardless of its filename.

P2 now inventories **ordered explicit YAML/JSON root config files**, including
the staged candidate appended last. Additional base files can contribute
parameters, output lists, and mount declarations. Module import selection must
remain in the first root file. A managed-overlay inspection option accepts an
owned `plans` artifact reference, verifies its inventory, and appends its exact
`hugo.tyse.json` path. This is the sole allowed exception to P2's prohibition on
source inputs overlapping the managed workspace. `OpenExisting` lets these
checks read owned storage without creating or adopting a directory.

TOML, nonempty config-directory composition, ordinary unreplaced module
resolution, multiple enabled languages, arbitrary flags, and unsupported
provenance remain explicit capability failures. In particular, a
configuration-directory override is rejected at preflight; P4 does not claim
general config-directory precedence support. No dependency repair or theme
installation is attempted.

### 11.2 Overlay, preservation, and collision checks

The generated JSON changes exactly four areas:

1. A complete normalized `params.tyse.request` for the selected proof.
2. The package's `tyse` and `tysemanifest` output format definitions.
3. The base's ordered home outputs with those two names appended once.
4. The complete effective project mount list with the package's four external
   mounts appended: templates, static styles, and two upstream aliases.

The review records before/after values, reasons and verification conditions,
base inspection ID, package/upstream digests, collision inventory, parent
active-reference precondition, locator and validation/normalization profiles.
Its launch specification records the executable, directory, ordered arguments,
and environment identity. It deliberately has no concrete build destination:
P5 must allocate a fresh owned generation and append its destination argument.
Application never rewrites candidate bytes or patches runtime IDs into them.

Project mounts retain all qualified fields (`source`, `target`, `files`,
`disablewatch`, `sites`) and order. Qualified implicit defaults are retained;
inactive conventional layout/static mounts are not restored over custom mounts.
Imported mounts remain in their original owner group. The adapter inventories
physical files in project layout/static mounts, including external and
file-filtered mounts, and binds their bytes. This deliberately conservative
inventory includes filtered-out files rather than attempting to reproduce
Hugo's glob/site matcher. Symlinked/nonregular inputs are rejected.

Planning blocks reserved parameter/output names, existing formats claiming
`_tyse`, project/upstream static files in `_tyse` or `tyse`, and virtual template
paths conflicting with the package or compatibility dispatchers. It also checks
the actual OINK source against P3's supported binding and hashes the complete
upstream tree. These are configuration and known file-claim checks; page routes
derived from content/front matter, actual template lookup, selected-page
eligibility, and final output/resource validation remain P5 checks.

**New measured mount detail:** Hugo 0.170.1 retains nonexistent explicit mount
sources in full effective config but omits them from `config mounts`. It then
appends conventional fallback mounts for components left without any mount.
For the chapter-2 fixture, serializing the base defaults makes missing
`layouts` and `archetypes` explicit. The package supplies layouts, so only the
`archetypes` fallback is appended at the end of the stream. P2/P4 now compare
this qualified stream projection while preserving the original full records in
the overlay. They never use the abbreviated stream to reconstruct mount
options. Custom sources, filters, disabled watching, and fallback ordering are
covered by fixtures and a focused projection test.

The initial assembly URL policy requires a canonical HTTP(S) base URL with a
trailing slash, no credentials/query/fragment, English without a language
subdirectory, and ordinary non-canonicalized/non-relative URLs. Minified HTML
and unsupported ugly-URL policies block planning because they are outside the
P3 normalization profile.

### 11.3 Exact candidate verification and retained state

Candidate probes use the same executable, captured environment, language and
other options as the base, plus the exact immutable staged file. Verification
constructs the expected effective config by applying only the four intended
changes to the base. It compares the **entire** resulting config, including
unrelated parameters, existing formats, other output kinds and module settings.
The two format definitions are compared with the defaults qualified against
Hugo 0.170.1. Imported mount groups must remain identical, and the project's
mount stream must match the qualified projection. Executable identity must also
match. A top-level key allowlist cannot hide unexpected nested changes.

The storage arrangement is:

```text
<workdir>/plans/<plan-id>-candidate/
    hugo.tyse.json              exact staged bytes
    draft.json                 initial review and binding
<workdir>/plans/<plan-id>-blocked/       when a probe failed
    plan.json                  first blocked observation
    private-inspections.json
<workdir>/plans/<plan-id>/               only after successful verification
    plan.json
    private-inspections.json
<workdir>/state/active-plan.json        only after successful application
```

Each artifact has the workspace's ownership marker and complete file inventory.
The separate candidate and result artifacts avoid mutating a file while Hugo
is inspecting it. A blocked observation also has its own artifact: a transient
probe failure must not occupy the immutable verified record permanently.
Retrying unchanged inputs can verify the **same plan ID and candidate bytes**.
Conflicts discovered before staging return blocked diagnostics without inventing
a retained candidate ID. An interrupted staged candidate remains a draft.

The plan ID binds semantic inputs, intended changes and the parent application
precondition. Repeated planning against the same context does not duplicate
mounts or outputs. An equivalent already-applied plan keeps its original ID.
Verified records are historical evidence; `Read` does not declare them current.
Detected changed/corrupt candidate bytes produce a stale view without rewriting
the historical record. Applied/unapplied state is read from the separate active
reference, not inferred from the plan's verification state.

Public review data contains intended values, paths, input identities and
diagnostic key names. Full config, source and raw probe output are private
evidence. The captured environment map is not serialized, but Hugo may echo its
values into private config/log evidence. These files are not sanitized exports.

### 11.4 Application, freshness, and failure behavior

Application accepts only an explicit retained verified ID. Under the workspace
writer lock and the same settings-file lock used by `project.Save`, it:

1. Checks the active-reference precondition, allowing idempotent application
   when that exact plan is already selected.
2. Reloads saved settings, reconstructs the base, resolves the current proof,
   and obtains fresh Hugo inspection/package/collision evidence.
3. Requires the reviewed basis, request, changes and assembly contract to match
   current inputs; verification does not silently replace the reviewed plan.
4. Reprobes the exact staged candidate and requires the same candidate identity.
5. Rechecks settings/context, live inspection freshness, package and full
   upstream inventories, project layout/static inventory, and candidate bytes
   immediately before committing.
6. Atomically updates `active-plan.json` with compare-and-swap semantics, or
   leaves its bytes unchanged for a still-current idempotent application.

Proof changes, source/config changes, package/upstream/layout drift, changed
environment, staged-file corruption, or a competing applied plan make an old
review inapplicable. A failed, stale, or cancelled application leaves the
previous active reference intact. Selecting `all` generates a complete request
without the old `include` paths. Changed legitimate base outputs are preserved
in the next plan. Selecting a plan is entirely adapter state; no site file is
swapped, copied into place, or edited.

Locks serialize cooperating adapter operations; arbitrary editors and external
processes do not participate. Before/after checks establish observed stability,
not an atomic filesystem/content snapshot. P5 still needs launch-time and
promotion-time checks, content observations, and result validation. Atomic
reference visibility also retains P1's existing power-loss durability limits.

### 11.5 Disposable tests and acceptance evidence

The real-Hugo tests copy the original site, cached OINK and integration package
into temporary directories. The copy excludes `.git`, existing `public/`, and
the Hugo lock. All settings, overlays, caches and mutation controls are private
fixture files. They use Hugo **0.170.1+withdeploy**, Go **1.25.6**, the explicit
copied OINK **v1.7.0** replacement, disabled Go/Hugo workspaces and proxies,
development environment, fixed clock `2026-12-04T12:00:00Z`, and base URL
`https://example.test/manual/`. P4 invokes configuration probes, not site builds.

| Control | Observed outcome |
| --- | --- |
| Chapter-2 lifecycle | Exact include request; base `html/rss/markdown/llms` order retained, then `tyse/tysemanifest`; verified but unapplied until explicit apply |
| Repetition and known overlay | Stable ID/bytes, no duplicated mounts/outputs, idempotent apply leaves reference bytes unchanged; a known current overlay in the adapter config list is removed from the inspected base |
| Desired state | Unused-proof edits remain applicable; active proof change invalidates old plan; `include` to `all` removes stale paths |
| Custom mounts and extra root config | Custom layouts, filtered static files, external static mount and `disableWatch` options preserved; new home output and unrelated parameter retained |
| Conflicts | Reserved format/namespace, project dispatcher override, static locator, conflicting format route, environment request override, config-directory scope and unknown managed config all rejected |
| Exact candidate mismatch | Fault-injected candidate-only proof or unrelated parameter override rejected by full comparison; private value absent from public review; previous active plan preserved |
| Stale application | Changed integration CSS, upstream tree, project layouts, base config bytes, environment, staged overlay or competing applied plan rejected without altering active reference |
| Commit boundary | Package mutation after candidate probes caught before active-reference commit |
| Probe recovery | Failed candidate retained as blocked; application rejected; clean retry verifies and applies the same ID/bytes |
| Cancellation and ownership | Cancelled apply cannot select a plan; read-only workspace access does not initialize missing storage; settings save shares the application lock |

Run the opt-in P4 controls with available local inputs:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P4_HUGO=/absolute/path/to/hugo \
  TYSE_P4_SITE=/absolute/path/to/tyse-docs \
  TYSE_P4_OINK=/absolute/path/to/oink \
  go test ./internal/plan -run '^TestReal' -v -count=1
```

Ordinary tests skip those controls unless all three inputs are provided. The
real P4 suite, P2 real-Hugo regression, `go build ./...`, `go test -race ./...`,
and `go vet ./...` passed. Before/after inventories matched **438 original site
files** and **1,303 cached OINK files**. Hugo, the original site and cached theme
were unchanged. No Git operations occurred.

### 11.6 Phase revisions and next gate

P4's five acceptance gates are satisfied within the qualified local-replacement
context. The material refinements are ordered root-config support, the observed
mount-stream fallback rule, independent immutable candidate/blocked/verified
records, and settings/workspace locking around application. Broader
configuration support remains explicitly blocked rather than inferred from a
successful probe outside the qualified context.

P5 has since implemented consumption of the verified overlay/launch context,
fresh destinations, finite Hugo execution, normalization, validation/capture,
and guarded promotion; see section 12. It rechecks plan freshness at launch;
reading an applied reference remains insufficient. The chapter-2 command-line
milestone remains open until the P6 interface and acceptance workflow are complete.

## 12. P5 implementation and qualification record

Implemented on **2026-12-04**. One-shot assembly now produces a retained,
validated HTML/manifest/resource package and can atomically select it as the
current assembly. No typesetter, PDF output, preview, listener, or CLI was added.
No new Go dependencies were required.

### 12.1 Boundaries and operation

`app.Assembler.Assemble(ctx, settingsFile, inheritedEnvironment, planID)` is the
coordinator. An explicit ID selects a retained verified plan; an empty ID selects
the applied plan. An explicit verified plan need not first be applied, but its
desired settings and active-reference precondition must still match. Assembly
does not apply the plan as a side effect.

| Package | P5 responsibility |
| --- | --- |
| `app` | Launch registration, source observation, phase/outcome reporting, retained result and promotion |
| `plan` | New `WithCurrent` boundary: reload and freshly verify a plan while holding workspace/settings locks, without applying it |
| `hugo` | Finite build capability probe, concrete-destination config comparison, supervised process execution |
| `assembly` | Strict manifest/request/selection agreement, P3 normalization, final DOM validation and capture revalidation |
| `resources` | Publication URL-to-file mapping, recursive CSS dependencies, resource-byte validation and capture |
| `workspace` | Generation allocation within a transaction, write-once build logs, confined output access, immutable artifacts and atomic references |

The coordinator calls these operations directly. It does not interpret source
Markdown/front matter, invoke a CLI recursively, or import Hugo internals.
P6 can expose this API through urfave/cli v3.

### 12.2 Launch qualification and explicit storage setup

Launch rechecks the exact P4 plan and candidate, package/upstream identities,
settings/environment and active-plan state. It records a unique generation,
plan/request, executable identity, working directory, ordered arguments,
environment identity, clock policy, and newly allocated empty destination.
Runtime IDs never enter the immutable overlay. The inherited environment is
supplied again and is not serialized as a value map.

The concrete invocation adds only `--destination <generation>/hugo`,
`--watch=false`, and `--renderToMemory=false` to the verified argument vector.
Before building, Hugo's effective config for that destination must equal the
fresh candidate config with **only `publishdir` changed**. Build capabilities
are checked. Measured detail: Hugo 0.170.1's `config` command does not accept
`--watch`; its fixed false value is a qualified build-only mode switch, omitted
from that config probe. `--renderToMemory=false` is accepted by both commands.
The actual finite command is `hugo build`, invoked directly through P2's bounded,
cancellable process runner. A nonzero exit, timeout, cancellation, truncated log
capture or incomplete process-group cleanup cannot start output acceptance.

**Launch requirement added:** Hugo's transformed-resource cache must already
resolve to the absolute `<workDir>/cache/hugo-resources` directory. This is
configured in an external base file and inspected during planning, for example:

```json
{
  "resourceDir": "/absolute/adapter-work/cache/hugo-resources"
}
```

Keep this base file outside `workDir` and add it after `hugo.yaml` in the adapter's
ordered `configFiles`, then replan. The operation returns an actionable error
for a different resource directory; it never silently rewrites the reviewed
configuration. Hugo otherwise defaults this generated-resource directory into
the source tree. This follows the documented distinction between
[resourceDir and publishDir](https://gohugo.io/configuration/all/), and was
exercised with real probes/builds. Build-statistics source output is currently
unsupported and rejected. Hugo's ordinary build lock remains enabled; P5 does
not disable it or change warning handling.

The fixtures additionally set `enableGitInfo: false` in that external base file
before planning, because they exclude `.git`. This is a fixture context choice,
not an option injected during assembly or a production Git-metadata restriction.
All Hugo caches, generated resource files, outputs and adapter records are
temporary and external to the copied authored content.

### 12.3 Manifest and DOM validation

The locator comes from the bound integration package. P5 reads only its expected
manifest and HTML paths; it does not search for fallback output or accept an old
generation. The strict P1 decoder rejects unknown/duplicate keys, missing fields,
invalid types/nulls and trailing JSON. The complete request must equal the plan,
including its revision and every selection/rendering policy.

Validation requires a unique eligible catalog within the publication root,
filters it in Hugo's reported canonical order, and prepends exactly one root
member only when requested. The ordered manifest members must match that
sequence and have valid, unique source identities/URLs and contract anchors.
HTML/style URLs must agree with the package locator and publication mapping.
Hugo remains authoritative for eligibility and canonical order; these checks
do not independently discover omitted source pages.

P3's existing `NormalizeMembers` is reused. Raw/final HTML hashes and the
normalization profile are retained. The final DOM is checked for:

- An explicit HTML doctype, valid document structure, UTF-8, language,
  publication, revision, page-template and normalization markers.
- Exactly one assembly main and the manifest's ordered member sections,
  matching wrapper metadata and title/number headings.
- Exactly the requested contents list, with matching labels, order and targets;
  no generated list when contents are disabled.
- Unique IDs, resolvable local fragments and ID references, and exact declared
  stylesheet links. Unsupported or unowned envelope content is rejected.
- Static supported markup: no scripts, embedded widgets, SVG, inline CSS,
  responsive-image syntax, event attributes, parser-driven structure repair,
  or member-local stylesheet injection.

Hugo 0.170.1 automatically inserts its generator meta tag for this HTML output.
P5 accepts that specific optional singleton in the document head; it does not
weaken the required TySE markers. Hyperlinks are recorded separately and are
never fetched as rendering dependencies. These checks certify the static
assembly contract, not CSS layout behavior or typesetter support.

### 12.4 Resource capture and the qualified profile

The resource graph starts at validated HTML stylesheet/image references. CSS
imports and `url(...)` references are resolved relative to the containing
stylesheet. Canonical same-origin absolute, root-relative and relative URLs map
through the publication base path to this generation's output. No HTTP fetching
or fallback lookup in `content/` or `assets/` occurs. Queries, resource fragments,
ambiguous percent encodings, paths outside the publication, missing files and
symlinks are rejected. The output root and its generation parents are also
checked for replacement; file reads are confined through `os.Root`.

The first resource profile is deliberately bounded:

| Construct | P5 behavior |
| --- | --- |
| External CSS | UTF-8, balanced tokens, comments/strings handled separately; recursively inspect every supported import/URL, including conditional branches |
| CSS grammar | A restricted token scanner, not a general CSS parser/layout engine; known at-rules/functions only, with explicit errors for escapes, dynamic `var`/`attr`/`env`, image-set and unknown dependency constructs |
| Import cycles | Canonical file identities prevent endless traversal; all encountered references remain in the inventory |
| Raster images | PNG/JPEG headers, dimensions and complete decoding checked; at most 16 million pixels; other formats, including GIF and SVG, unsupported |
| Font URLs | TTF/OTF table extents or WOFF/WOFF2 headers checked; exact bytes captured; usable font/glyph/shaping support remains unverified |
| CSS `local()` and system fonts | Recorded as deferred font selection, with any explicit URL alternatives still captured |
| Data/remote resources, inline CSS, responsive images | Explicit unsupported-resource/feature errors |
| Limits | 32 MiB per published file, 4 MiB per CSS file, 128 MiB captured resources, 512 resource files, 8,192 references, traversal depth 32 |

The scanner's distinction between comments, strings, URL tokens and functions
follows the [CSS tokenization model](https://www.w3.org/TR/css-syntax-3/);
unsupported syntax is rejected rather than ignored. P5 does not claim complete
CSS grammar validation or renderer compatibility. The package's unchanged
`tyse/print.css` must match its verified source digest; a different published
file at that URL fails validation.

Capture preserves publication-relative paths and exact resource bytes. The
normalized HTML is the only transformed publication file; raw output remains in
the build directory. Manifest, final DOM and resource closure are checked again
against the captured byte map. Storage writes independent files and verifies
their digests before reference promotion. Retained assemblies therefore survive
raw-output deletion or later source/resource changes; they contain no hard links
or symlinks to mutable input. Base-path mapping is part of the result, so the
package does not claim that opening its HTML directly as `file://` will resolve
publication URLs correctly.

### 12.5 Run ordering, source checks and promotion

Under the workspace and settings locks, a successful launch preflight allocates
a generation and advances `requested-assembly.json` to its immutable launch
record. That registration makes older runs superseded, **even if the newer
registered run later fails**. It is separate from the last successful assembly
reference. The actual build runs outside those adapter locks, using Hugo's own
build-lock behavior.

Before launch and before promotion, P5 hashes the physical trees of all resolved
base mounts, conservatively including filtered-out files and absent paths.
It observes content, data, assets, templates, translations and static inputs;
P4's fresh checks independently cover configuration, package and upstream bytes.
The source inventory rejects symlinks/nonregular files and is bounded to 20,000
entries, 64 MiB per source file and 512 MiB total source bytes. Detected changes
invalidate the run. These are before/after observations of live inputs, not an
atomic source snapshot; arbitrary template reads outside mounted inputs,
external services and transient change-and-revert events are not certified.

After validation, `WithCurrent` rechecks the plan and current desired/application
state under both locks. The source observation must still match. Only then is
an immutable assembly retained. If the run is still the latest registered
request, a compare-and-swap updates `current-assembly.json`. A valid older run
is retained with a superseded outcome and cannot replace current work. A failed,
cancelled, timed-out or invalidated run leaves the previous current reference
unchanged. Cancellation is checked again immediately before promotion.

The immutable result says `validated`; the operation outcome separately reports
`promoted` and `superseded`. A post-commit outcome-log write failure is reported
as a diagnostic and cannot retrospectively turn an already committed assembly
into a failed run. Locks coordinate adapter operations, not arbitrary manual
editors; P1's atomic-visibility versus power-loss-durability distinction remains.

```text
builds/<generation>/
    launch.json, process.json, stdout.log, stderr.log
    private-probes.json, sources-before.json, sources-after.json
    outcome.json
    hugo/                         raw output; may also contain the ordinary site
assemblies/<generation>-request/
    launch.json                   latest-request reference target
assemblies/<generation>/
    launch.json, result.json, inventory.json
    publication/_tyse/document.html
    publication/_tyse/manifest.json
    publication/tyse/print.css
    publication/...               captured resource closure only
state/requested-assembly.json
state/current-assembly.json
```

Failure paths may have only the records for stages reached. Logs and raw probe
evidence are private and may include values echoed by Hugo. The result/inventory
records identities, members, file sizes/hashes, resource referrers, URL mapping,
validation checks, source coverage and pending renderer checks. Bookkeeping
files are outside the publication inventory, avoiding circular hashes.

### 12.6 Disposable acceptance evidence

Tests copy the site, cached OINK and integration package into temporary
directories. They use Hugo **0.170.1+withdeploy**, Go **1.25.6**, the explicit local
OINK **v1.7.0** replacement, disabled Go/Hugo workspaces and Go module proxies,
development environment, fixed clock `2026-12-04T12:00:00Z`, and base URL
`https://example.test/manual/`. The external fixture base binds `resourceDir`
and disables Git metadata before planning. No Git operations occur.

| Control | Observed outcome |
| --- | --- |
| Chapter 2 | Validated/promoted package with one member, number 2, correct title/contents and namespaced headings; exactly HTML, manifest and package CSS in the publication inventory |
| Full book, two chapters, no contents, chapter 2 again | Root plus four chapters, canonical chapters 2/3 with authored numbers, omitted contents, then one chapter again; each build gets a fresh destination |
| Locator/manifest faults after a zero exit | Missing/malformed manifest, wrong request and extra member rejected; previous good reference preserved |
| DOM/resource faults after a zero exit | Wrong heading/contents target, missing or changed CSS, symlinked CSS rejected; previous good reference preserved |
| Published resource graph | Disposable package variant imports nested/cyclic CSS; PNG and synthetic sfnt font bytes captured from Hugo output, with HTML image URL resolved in its source-page context |
| Captured independence | Raw-output deletion and source resource changes do not change retained inventories/bytes |
| Source/settings/package drift | Mutation after Hugo completes prevents promotion, including live chapter content changes |
| Failed/cancelled/timed-out process | Output from a completed fixture build is deliberately made ineligible through process-result/cancellation controls; no promotion occurs |
| Newer failed request | An older valid build remains superseded after a newer registered build fails; the previous good current reference survives |
| Ordinary validation tests | Strict contract/DOM failures, missing dependencies, URL escapes, unsupported CSS/embedded resources, truncated PNG, symlink roots, immutable logs and resource cycles checked without Hugo |

The resource variant changes only its disposable CSS and descriptor digest; the
repository's integration package remains unchanged. Its synthetic sfnt directory
tests capture/header bounds, not glyph data or usable typesetting fonts. The
original package and P3 source-rendering controls remain the rendering baseline.
P2's process-runner tests independently exercise actual timeouts, cancellation
and descendant-writer cleanup; P5's injected process failures test the acceptance
boundary after output already exists.

Run the real P5 tests explicitly:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P5_HUGO=/absolute/path/to/hugo \
  TYSE_P5_SITE=/absolute/path/to/tyse-docs \
  TYSE_P5_OINK=/absolute/path/to/oink \
  go test ./internal/app -run '^TestReal' -v -count=1
```

The real P5 suite, `go build ./...`, `go test -race ./...`, and `go vet ./...`
passed. Original-input inventories matched **438 site files** and **1,303 cached
OINK files** before/after testing. Hugo and the original site/theme were unchanged.

### 12.7 Next gate

P5's six acceptance gates are satisfied within the qualified context/profile.
The phase refinements are the explicit external resource-cache requirement,
finite-build versus config-probe flag distinction, optional Hugo generator
marker, bounded resource grammar, and immutable latest-request records separate
from accepted results.

The next gate at P5 completion was P6; section 13 records its implementation.
Neither P5 nor P6 depends on a runnable typesetter. `current-assembly.json`
identifies an assembled document; page-template/font resolution, layout,
pagination, PDF production and preview remain deferred.

## 13. P6 implementation and acceptance (2026-12-04)

### 13.1 Delivered CLI and boundaries

`cmd/tyse-hugo` installs SIGINT/SIGTERM cancellation and returns the adapter
exit status. `internal/cli` uses **github.com/urfave/cli/v3 v3.14.0** for command
parsing, typed settings edits, service orchestration and result presentation.
The executable has no Hugo-library or typesetter dependency. Existing project,
inspection, planning, assembly, resource and storage services retain their
semantic responsibilities.

| Command | Effect |
| --- | --- |
| `configure site` | Create/edit Hugo context and external storage/package settings |
| `configure publication NAME` | Create/edit a named publication |
| `configure proof NAME` | Create/edit a selection without activating it |
| `configure use NAME` | Select desired proof; does not apply or build |
| `configure show` | Show saved settings with process-environment values redacted |
| `inspect [--source-only]` | Return source/effective evidence; full inspection retains its observation |
| `hugo plan [--details]` | Inspect, compose and verify an immutable candidate; does not apply/build |
| `hugo plan show PLAN_ID [--details]` | Read retained review and exact overlay; no fresh external inspection |
| `hugo apply PLAN_ID` | Recheck and select a specific verified plan, without another confirmation |
| `assemble` | Run P5 against the applied plan; no implicit planning/application |
| `status` | Read desired, inspected, planned, applied, requested and last validated state without Hugo |

The global `--adapter-config PATH` defaults only to `tyse.yaml` in the invocation
directory. There is no upward search. Source/work/package paths and executable
paths containing a slash are resolved against the CLI working directory before
saving. Relative paths already in settings use the settings-file directory.
Hugo config filenames and `configDir` preserve Hugo's source-relative rules.

The typed publication/proof flags implement include/all replacement, explicit
root-body inheritance, TOC booleans and authored numbering. Omitted flags
preserve saved fields. Duplicate selections and conflicting edits fail before
the settings save. `--set-env NAME=VALUE`, `--unset-env NAME` and
`--inherit-env NAME` use the existing environment-edit contract. Repeated flags
do **not** split on commas: an environment value containing a comma is one value.
No arbitrary Hugo flag passthrough or page-range option was added.

### 13.2 Planning-context and cache preparation refinements

P5 requires `resourceDir` to resolve to `<workDir>/cache/hugo-resources` before
planning. Requiring authors to hand-write that base input would leave a hidden
first-use step, so P6 adds:

```text
configure site --prepare-assembly [--git-info=true|false]
```

`project.Document.PrepareAssembly` writes an owned immutable base JSON artifact
under `<adapter-config>.inputs/inputs/<file-digest>/hugo.execution.json`, outside
the site, integration package and `workDir`. It appends that exact file to the
ordered Hugo config list, recording its path as `hugo.assemblyConfig`. The
separate inputs store uses the existing workspace ownership, inventory and
write-lock machinery. The new artifact kind is `inputs`.

This input sets only `resourceDir` and, when explicitly requested, `enableGitInfo`.
The fixture sequence uses `--git-info=false` because the copies omit history;
ordinary assembly does not silently disable Git metadata. Re-preparation
reuses identical bytes, or retains a new immutable input and replaces the
previous owned entry in the desired config list. It never rewrites an existing
input. Omitted Git policy is preserved on re-preparation. An interrupted or
conflicting settings save may leave an unreferenced immutable input. Settings
remain the commit point; no cleanup/adoption of foreign files is attempted.

Choose an external settings file with a sibling `work/` directory, rather than
placing that file inside `workDir`. Preparation requires explicit root config
files. After changing `workDir`, prepare the cache input again before planning.
Hand-authored external base inputs remain supported as in P5.

P5's unsupported assembly-context checks now expose a typed prerequisite error,
so an unprepared resource cache or unsupported source-writing mode is adapter
exit 3 rather than an unexpected internal failure. This does not weaken the
launch checks or introduce an automatic repair during assembly.

`configure site --clock RFC3339 --base-url URL` now persists `hugo.clock` and
`hugo.baseURL`. Inspection defaults to these saved values; desired-context and
plan identities include them. Empty values clear the override. They are not
late assembly flags. `--timeout` on inspect/plan/apply/assemble is a total
operation bound (default two minutes), reported with the result, and does not
change the plan's semantic identity.

`plan.WithCurrent` now compares desired settings and environment against the
retained basis **before launching any Hugo process**. Its existing full
reinspection still follows for matching intent. This closes the CLI gate where
switching proofs must immediately reject bare assembly. `MatchesDesired`
provides the same settings-only comparison to status without claiming that
source/package/executable bytes are still fresh. The known currently applied
overlay is removed from base inputs using the existing ownership rule.

### 13.3 Results, status and failures

`--format json` emits exactly one versioned result object, including ordinary
argument and operation failures:

```json
{
  "schema_version": 1,
  "command": "assemble",
  "status": "validated",
  "exit_code": 0,
  "adapter_config": "/tmp/tyse-demo/adapter.yaml",
  "timeout": "2m0s",
  "data": {"outcome": {}, "artifacts": {}},
  "hugo_processes": [],
  "diagnostics": [],
  "next": "status (typesetting and PDF remain deferred)"
}
```

The nested objects above are abbreviated, not usable assembly receipts.
`data.outcome` contains P5's generation, phase, promotion/supersession state,
diagnostics and validated result. `data.artifacts` locates retained HTML,
manifest, inventory, result and raw build logs. A plan result contains its full
plan contract; `--details` adds the exact retained overlay text. Human text uses
the same results and gives concise plan/selection, assembly and status summaries.
Explicit `--help`/`--version` remain normal urfave text in either format.

Each observed Hugo call contributes a redacted `ProcessSummary` to
`hugo_processes`, preserving its original exit status separately from the adapter
status, including when a service fails before producing a successful receipt.
Hugo diagnostic lines use stderr. Raw config stdout stays private; captured
environment values are removed from forwarded diagnostics, and settings output
redacts stored overrides. Parser failures do not echo private argument values.
Private retained probe/build evidence has the same sensitivity as in P2/P5.

| Adapter code | Meaning |
| --- | --- |
| 0 | Declared operation succeeded; assembly means validated |
| 1 | Unexpected adapter failure |
| 2 | Invalid CLI arguments/settings edit |
| 3 | Missing prerequisite, unsupported/stale context, ownership/integrity or revision conflict |
| 4 | Required Hugo process/probe/build failed |
| 5 | Assembly validation/resource closure failed after Hugo |
| 6 | Artifact/state or output I/O failure |
| 124 | Operation timed out |
| 130 | Cancellation |

No successful assembly is inferred from child exit zero. Promotion remains
separate from validation, and all P5 failure/supersession protections remain.

Full `inspect` keeps a `last-inspection` reference. Successful CLI planning keeps
an immutable review observation and `last-plan` reference with an observation
time. These are advisory history, not active configuration. `status` also reads
the P4 active plan and P5 requested/current assembly references. It checks stored
artifact integrity and recomputes desired compatibility without launching Hugo
or initializing missing storage. It always labels external freshness
`not-rechecked`; an absent application timestamp is not invented. Source-only
inspection creates no storage. A failed planning attempt returns its diagnostic
result but does not displace the last successful plan observation.

### 13.4 Reproducible executable acceptance

The first-use commands are documented in [README.md](../README.md). The complete
test entry point needs only a compatible executable and readable site/theme
inputs; it creates its own disposable copies and builds a temporary CLI binary:

```sh
GOTOOLCHAIN=local GOWORK=off GOPROXY=off GOSUMDB=off \
  TYSE_P6_HUGO=/absolute/path/to/hugo \
  TYSE_P6_SITE=/absolute/path/to/tyse-docs \
  TYSE_P6_OINK=/absolute/path/to/oink \
  TYSE_P6_REPORT=/tmp/tyse-p6-acceptance.json \
  go test ./internal/cli -run '^TestRealCLIMilestone$' -v -count=1 -timeout=8m
```

Go dependencies must already be cached for this offline invocation. The test
runs the CLI from a directory distinct from source, settings and work storage.
It supplies an explicit local OINK replacement and disabled Go/Hugo workspaces,
uses fixed clock `2026-12-04T12:00:00Z`, and exercises base URL
`https://example.test/manual/`. Hugo's declared-module/toolchain limitations from
P0 remain unchanged.

The retained [P6 acceptance report](qualification/p6/report.json) records the
actual commands/statuses, Hugo identity, package digest, chapter plan and
generation. Its temporary paths are historical evidence; test directories were
removed by Go. Re-running produces new path-bound IDs. This run used Go 1.25.6,
Darwin/arm64, Hugo 0.170.1+withdeploy and OINK 1.7.0. Integration-package digest:
`file-83fdcab6f8d561dedbe98a535e501e5a911cbd0b286f04c3cb2eb61302490e93`.

| Check | Observed outcome |
| --- | --- |
| First-use chapter 2 | CLI configuration, inspection, detailed plan review, explicit apply and assembly pass; one member numbered 2, expected prose/code/headings, root omitted |
| Separate states | Proof creation does not activate; planning does not apply/build; missing apply ID exits 2 |
| Selection changes | Switching to whole book makes bare assembly exit 3 with **zero Hugo calls** and preserves current chapter result; status shows the mismatch |
| Controls | Whole book includes five members including root; two-chapter proof retains authored 2/3 order; no-TOC and return-to-chapter controls pass |
| Output channels | Every executable JSON response decodes as one object; text status reports the same desired/applied/last-validated states; a private test override is absent from both streams |
| Hugo failure | Missing selected member fails the real Hugo build, exits 4, retains child nonzero status and preserves current result |
| Validation failure | Missing image in copied chapter yields Hugo success but adapter exit 5, with no promotion |
| Missing cache preparation | Removing the external base config permits review but assembly exits 3 before allocating a build generation; current result is preserved |
| Process controls | Separate helper probe exit 17 remains visible under adapter exit 4; real timeout exits 124; SIGINT exits 130 with child cleanup complete |
| Independent artifact | Removing the chapter's raw Hugo output does not invalidate its retained assembly inventory |
| Original inputs | All 438 original site files and 1,303 cached OINK files match their pre-work inventories; no Hugo invocation used the original site |

The disposable source copy acquires Hugo's empty `.hugo_build.lock`, as P5
intentionally keeps Hugo's normal build lock. That is the only permitted added
file in its source inventory. Copied authored inputs and copied theme bytes
remain unchanged. The original source/theme inventories include their existing
files and allow no change.

### 13.5 Regression evidence and milestone closure

The enabled real suites passed again: `internal/hugo` (P2),
`internal/integration` (P3), `internal/plan` (P4), `internal/app` (P5), and
`internal/cli` (P6). This includes full website preservation, mount/namespace
conflicts, drift and candidate tampering, malformed/mismatched outputs,
resource closure, cancelled and superseded builds, and independent artifact
retention. Ordinary `go test -race ./...`, `go build ./...` and `go vet ./...`
also passed. The sandboxed build returned zero with a nonfatal Go module stat
cache write warning; compilation succeeded. No Git commands were run.

| Milestone criteria | Evidence |
| --- | --- |
| A01, A04–A06, A10 | New CLI first-use/selection tests plus P1/P3/P5 contract/DOM checks |
| A02–A03, A08 | Re-run P2/P4 provenance/config tests and P3 complete website comparison |
| A07, A09 | Re-run P5 resource/failure/supersession controls plus CLI exit/validation/cancellation tests |
| A11 | CLI raw-output removal and P5 independent immutable inventory tests |
| A12 | Pre/post original inventories, unchanged integration package, external Hugo process boundary and explicit deferred result fields |

P6's five acceptance gates and the A01–A12 milestone matrix are satisfied within
the qualified configuration/resource profile. There is now a runnable **adapter
CLI** producing validated assembly packages. A runnable **typesetter CLI**,
layout/fonts/pagination, PDF production, output watching and preview remain
separate future work. No changes were made to Hugo or the original `tyse-docs`
site, and no Git actions were taken.

## 14. Hugo-to-PDF milestone

### 14.1 Outcome and scope

An author uses the existing Hugo/OINK selection workflow to assemble chapter 2,
selects a reusable base print design or a named derived design, explicitly plans
and accepts a font set, and produces a PDF with one adapter build operation.
Subsequent content edits reuse those captured fonts. The author can view the
last successful PDF and the latest attempt's status in a local browser preview.

The acceptance target remains the actual English `starter-book` chapter
`/book/02-structure`, including its authored number, headings, generated contents
entry and preformatted directory listing. A synthetic PDF or a chapter with its
TOC/code block removed does not complete this milestone. Use a supported
multi-chapter fixture to exercise ordering and article breaks. Preserve P6's
whole-book and two-chapter assembly controls; PDF support for every element in
the example's full book is a separate qualification, not an implied promise.

Continue using unmodified Hugo and disposable copies of `tyse-docs` and OINK.
Keep authored site files and ordinary website behavior unchanged. Generated
settings, overlays, designs used in tests, fonts, projects and PDFs live in
adapter-owned external storage. The existing assembly workflow remains usable
without installing TySE or fontfind.

The first supported pipeline uses local design assets and controlled saved
catalogs with static, single-face monochrome TrueType fonts. Qualify explicit
refresh of the initial host's catalog separately from matching saved catalogs.
Downloads and FontTools execution remain explicit capabilities. Real remote
discovery/downloads, variable-font instancing, broader host support, and richer
content profiles do not become qualified merely because an upstream tool offers
them. Unsupported content or fonts must produce a specific diagnostic.

One-shot PDF generation precedes preview; preview consumes published results.
Source/output watching, automatic rebuild scheduling, page-range extraction,
native viewer integration, PDF.js diagnostics and source synchronization remain
later work. Preview notifications about committed results do not require a Hugo
filesystem listener.

### 14.2 Agreements, assumptions, and remaining gates

The controlling agreements are in [design section 16.4](OINK-INTEGRATION.md#164-four-design-decisions-for-discussion).

| Decision | Commitment carried into implementation | Phases |
| --- | --- | --- |
| Shared file digest | Ordinary SHA-256 of exact file bytes; `tyse/file/v1` identifies the scheme outside the hash. Preserve the interpretation of existing adapter identities. | P8, P10–P12 |
| Accepted fonts | Reuse captured files, mapping and fallback order across ordinary rebuilds and chapter selections. Replacement requires explicit planning and application of the captured candidate. | P10–P13 |
| Print designs | Provide author-independent bases, named derived definitions, explicit base revisions, and capture the resolved design for every render. | P9, P11–P13 |
| PDF publication | Publish only complete, validated results for the current request. Failure preserves the last successful PDF with truthful status; superseded attempts cannot become current. | P12–P14 |

The original design gates and their current disposition are:

- **Prepared-project adoption:** use TySE's existing version-1 artifact contract
  as the planning assumption. Confirm the adapter handoff in P7 before fixing
  the producer schema. Prefer the implemented consumer contract unchanged;
  additional producer evidence belongs in inventoried files, not unknown
  descriptor fields. If the decision changes, revise the dependent gates.
- **Font acceptance:** agreed for P10 on 2026-12-09: HIGH or MODERATE confidence
  requires explicit candidate application; LOW is rejected. Explicit paths have
  no fabricated confidence. A successful `collect` exit does not establish that
  every candidate is acceptable. Section 21 records the named policy and its
  format/capability gates.

Configuration schemas, revision representations, internal generation identifiers,
storage layout, PDF-validation tooling and exact command grammar are implementation
choices to document in their phases. They support the agreed behavior and do not
require authors to manage PDF serial numbers. Neither a new public Go API nor a
new ecosystem-wide utility module is required for this milestone.

### 14.3 Module and package boundaries

Retain the external executable and artifact boundaries. The adapter orchestrates
Hugo, fontfind and TySE; it does not duplicate their source interpretation,
matching, shaping, layout or PDF algorithms. Proposed internal package names below
describe responsibilities and may be combined where that makes the code simpler.

| Owner / proposed location | Responsibility | Boundary |
| --- | --- | --- |
| Hugo + existing `internal/hugo`, `plan`, `assembly`, `resources`, `integration/oink/` | Preserve P0–P6 inspection, selection, assembly validation and resource capture | Hugo remains an unmodified process; retained assemblies stay immutable |
| `hugo-adapter/internal/project`, `contract`, `workspace` | Extend settings, explicit stage records, shared file digests, retained inputs and atomic references | Separate desired state, accepted fonts, prepared inputs, render attempts and successful PDFs; retain existing contract meanings |
| `hugo-adapter/internal/process` or equivalent small shared helper | Supervise external executables, timeouts, cancellation, bounded private diagnostics and invocation identities | Extract reusable behavior from the current Hugo runner only as needed; tool-specific parsing stays with each caller |
| `hugo-adapter/internal/printdesign` | Resolve base revisions and derived definitions; order CSS and capture effective design inputs | No layout engine and no silent tracking of upstream design edits |
| `hugo-adapter/internal/fontset` | Invoke fontfind, evaluate candidate reports/profile, retain candidates, apply an accepted set and reuse it | Fontfind owns discovery, acquisition, extraction and instancing; applying a candidate never rediscovers fonts |
| `hugo-adapter/internal/preparation` | Derive qualified typesetter HTML/CSS, revalidate member agreement, bind design/fonts and emit the prepared-project inventory | Does not mutate an assembly or conceal unsupported source content; TySE retains the manifest as opaque JSON |
| `hugo-adapter/internal/render` + `app` | Invoke TySE from captured inputs, validate PDF completion, retain results and coordinate publication | TySE owns rendering; neither process success alone nor a mapping commit publishes the full pipeline |
| `hugo-adapter/internal/preview` | Serve completed PDFs and attempt status; notify clients after state publication | No layout or font discovery; client failures do not invalidate a good PDF |
| `cmd/tyse-hugo`, `internal/cli` | Expose application operations with urfave/cli v3 and consistent text/JSON results | No subprocess calls to the adapter's own CLI and no stage algorithms in handlers |
| `fontfind` | Existing requirements/collection CLI, saved catalogs, reports and portable resolved mapping | Fix genuine discovery/preparation defects upstream; application acceptance and pinning belong to the adapter |
| `tyse` | Existing prepared-project consumer, explicit page-template arguments and atomic PDF writer | No Hugo-specific types, discovery at render time, or adapter design inheritance |
| `pagelayout/content`, `css-box-layout`, `typography`, `khipu` and other owning renderer modules as needed | Qualify/fix faithful preformatted content and other specific rendering gaps | Route each reproducer to its actual owner; do not copy renderer algorithms into the adapter |

The P0–P6 restriction against needing sibling changes applied to assembly. The
PDF milestone may require narrowly scoped upstream rendering work. Such work
must be named and tested at its owning boundary. This update records those
dependencies without changing any sibling code.

### 14.4 Stage records and invalidation

Keep the original validated assembly, the resolved design snapshot, accepted
font set, prepared project, render attempt and successful PDF distinguishable.
Names such as `current-project` and `current-pdf` are conceptual references here,
not prescribed filenames. Capture enough provenance to trace a PDF back through
all of these inputs and the executable identities.

| Change or event | Required behavior |
| --- | --- |
| Markdown or selected chapters change | Assemble/prepare/render the requested content; reuse the design's accepted fonts |
| Derived CSS or page template changes | Capture a new resolved design and affected prepared/render inputs; keep old snapshots; reuse fonts if requirements are unchanged |
| Resolved font requirements change | Mark the accepted set out of date; assembly may continue, but new preparation waits for explicit font plan/apply |
| Catalog refresh or installation changes | Do not alter the accepted set; only an explicit re-evaluation can propose replacement |
| New base design revision exists | Continue using the referenced revision until the author deliberately adopts another |
| Pinned font or captured input missing/corrupt | Fail with a specific diagnostic; never silently substitute or rediscover |
| Preparation fails | Preserve the previous valid prepared project and successful PDF |
| Rendering of valid prepared input B fails | Keep B as valid prepared input, continue showing successful PDF A, and report B's failure |
| An older attempt finishes after a newer request | Retain its outcome for diagnosis if useful, but do not publish it as current or overwrite the newer attempt's status |

Reuse eligibility must include the relevant semantic inputs and consumer profile,
not merely a human-readable name. Whole-design changes need not all invalidate
fonts: font requirements and acceptance/profile compatibility determine font-set
reuse. Supersession must detect intervening requests even if selection changes
away and back to the same value.

## 15. PDF phase order and gates

P7's initial qualification record is in section 17; section 18 closes its chapter
rendering gate for the recorded `pre` profile and toolchain.
P8's foundation, P9's design capture, P10's font workflow and P11's preparation are
implemented in sections 19–22. P12's rendering/publication implementation is recorded
in section 23; P13's CLI and complete executable workflow are recorded in section 24.
P14's implementation and remaining browser visual gate are recorded in section 25.
Update each phase with actual evidence. A synthetic handoff probe is a baseline, not a substitute for the
actual chapter's exit gate.

| Phase | Deliverable | Prerequisite | Exit gate |
| --- | --- | --- | --- |
| P7 | Qualified downstream contract and faithful chapter-2 rendering profile | P6 and design review | Real toolchain renders the complete chapter through a disposable handoff; gaps resolved at their owners |
| P8 | Settings/contracts, shared file digests, retained stage storage and process boundaries | P7 contract qualification | Old assembly state remains valid; new stage inputs and failures are represented safely |
| P9 | Reusable base and named derived print designs | P8 and qualified template/CSS profile | Deterministic resolution and captured inputs survive edits to their originals |
| P10 | Explicit font planning/application and persistent reuse | P9, P7 font profile and acceptance-policy decision | Accepted fonts remain stable until an exact reviewed candidate is applied |
| P11 | Portable prepared-project production | P7 complete, P9–P10 | TySE consumes the relocated captured project and design without source-machine dependencies |
| P12 | Supervised one-shot rendering and PDF publication | P11 | Success, failure, cancellation and supersession obey Decision 4 |
| P13 | CLI integration and one-shot end-to-end acceptance | P8–P12 | Author workflow produces the actual chapter PDF and passes failure/reuse controls |
| P14 | Browser preview of committed results | P12–P13 | Correct PDF and latest status survive updates, failures, reconnects and restarts |

P7 has separable contract and renderer-compatibility work. P8 and independent
design/font work may proceed once the relevant contracts are qualified while a
named upstream rendering issue is still open. The actual chapter must be faithfully
renderable before P7 closes or P11 can meet its exit gate. Section 18 now supplies
that rendering evidence; it does not implement P11 or the end-to-end milestone.
Thin command wiring may accompany individual phases; P13 consolidates and
qualifies the complete user workflow.

### P7 — Qualify the downstream handoff and chapter profile

**Status:** qualified on 2026-12-09 within section 18's explicit context. General
Hugo-version support and a clean TySE `-mod=readonly` build are separate remaining
toolchain tasks; they were not silently bypassed or changed upstream.

**Owners:** adapter qualification fixtures; fontfind/TySE maintainers and the
specific rendering modules identified by each reproducer.

**Work:**

- Record compatible executable, Go/toolchain and sibling revisions using
  disposable fixtures. Recheck the review's failures against those exact inputs;
  do not infer that a newer checkout still has or has fixed them.
- Confirm [TySE's version-1 project contract](../../tyse/doc/PREPARED-PROJECT.md),
  [fontfind collection/report behavior](../../fontfind/collection/README.md),
  template arguments, consumer font profile and failure exits. TySE currently
  reports human-readable completion on stderr; do not assume a JSON render API.
- Establish a dedicated typesetter HTML/CSS profile. Handle stylesheet links
  through an explicit preparation transform and ordered CSS. Unsupported
  declarations are checked even when selectors do not match, so appending
  overrides to the browser stylesheet cannot qualify it.
- Retain TOC entries/links using the original supported `ul`/`li` markup. Qualify
  the owning modules' `pre` support and faithful line/indentation handling.
  The selected initial policy is no optional wrapping. Preserve author content; diagnostic removal of a
  TOC or conversion of the listing to ordinary whitespace is not an exit path.

**Acceptance:**

1. A disposable real-Hugo chapter assembly, controlled fonts and explicit page
   template produce a structurally valid PDF with the complete expected content.
   Inspect every rendered page for directory-listing alignment, headings, TOC,
   clipping and overflow. Record page geometry/count as observed, not guessed.
2. The handoff/profile, transformation rules, unsupported features and exact
   toolchain are recorded. Each required upstream fix has a focused regression
   in its owning module and is rechecked through the executable handoff.
3. Controlled font/profile failures and malformed inputs produce diagnostics;
   the original site, theme and existing adapter assembly output remain intact.

### P8 — Extend contracts, settings, storage and process supervision

**Status:** implemented and checked on 2026-12-09; see section 19. P8 supplies
internal contracts/storage transitions, not the P9–P14 application workflows.

**Owners:** `project`, `contract`, `workspace`, shared process helper and `app`.

**Work:** add versioned settings and stage records for selected print design,
font/tool configuration, acceptance/profile identity, prepared inputs and render
outcomes. Define migration/read compatibility for existing settings and retained
P1–P6 records. Add ordinary byte SHA-256 as a distinct content digest; keep legacy
`file-…` identities and structured request/recipe hashes under their old meanings.
Reuse locking, immutable artifacts and atomic reference operations, extending
their ownership rules only where new stages require it. Share process mechanics
without moving Hugo-specific decoding into a generic runner.

**Acceptance:**

1. Old settings and assemblies remain readable and usable. Tests prove that
   existing identities are not reinterpreted and that a shared file digest is
   computed from captured bytes, never by stripping `file-`.
2. Independent standard SHA-256 results match adapter, TySE inventory and
   fontfind filename digests for the same fixture bytes. Structured identities
   remain distinct and no new scheme field is injected into TySE v1 JSON.
3. Incomplete writes, competing updates and interruption cannot expose a partial
   stage as current. Captured records distinguish input acceptance from rendering
   and publication, and retain referenced inputs used by older results.
4. Controlled child processes establish argument/path handling, timeout,
   cancellation/child cleanup and private diagnostic handling. P0–P6 process and
   workspace regressions remain green; PDF tools are unnecessary for assembly.

### P9 — Resolve and capture base and derived print designs

**Status:** implemented on 2026-12-09; section 20 records the definition format,
capture boundaries, A5 rendering controls and remaining consumer responsibilities.

**Owner:** `printdesign`, with adapter settings and external design assets.

**Work:** specify a minimal versioned definition for a standalone base and a
derived design referencing an exact base revision. Supply a qualified `book-a5`
base usable without author adaptations and a `my-book` example. Define explicit
setting replacement, whole-template replacement and ordered base/derived CSS
within the separate publication/template style streams. Capture effective inputs
and provenance before rendering. Keep arbitrary HTML merging and a general
template-extension framework outside this first implementation.

**Acceptance:**

1. The base alone resolves successfully; a derived design changes only declared
   values and preserves inherited defaults. Both work across proof selections.
   Invalid references, revision mismatches, unsupported definitions and cycles
   are diagnosed rather than silently resolved to another design.
2. A rendered fixture demonstrates the intended CSS customization behavior,
   including specificity, and the qualified article-break rule. File order
   alone is not taken as evidence that an adaptation wins the cascade.
3. Editing/deleting original templates, CSS or local resources after capture
   leaves earlier snapshots usable. A deliberate base update or derived edit
   yields new resolved evidence; upstream edits never change a pinned revision.
4. The captured design resolves to concrete TySE template arguments. If multiple
   template stylesheets must be materialized for its single `--template-css`
   input, preserve ordering and relative resource bases explicitly and inventory
   the result. Font-requirement changes are distinguishable from spacing changes.

### P10 — Plan, apply and reuse accepted font sets

**Status:** implemented and checked on 2026-12-09; section 21 records the explicit
HIGH/MODERATE policy, static TrueType scope, saved catalogs and qualified macOS
refresh. Author-facing command wiring remains P13.

**Owner:** adapter `fontset`; fontfind supplies the existing CLI operations.

**Work:** implement font re-evaluation against saved catalogs and optional
explicit provider refresh as separate operations. Run collection into an isolated
candidate, preserving relative requirements paths and reporting changes in faces,
bytes, axes, fallback order and confidence. Evaluate both process outcome and
report, plus the agreed acceptance policy and consumer profile. Apply a candidate
by identity after verifying its captured inputs and current target requirements;
never rediscover during application. Retain the accepted mapping and every
referenced font, including unused rules and fallbacks.

**Acceptance:**

1. First acceptance and replacement use the same plan/apply workflow. Editing a
   catalog or original font between plan and apply does not change the candidate
   being applied. Changed requirements or candidate tampering blocks application.
2. Content edits and chapter-2/whole-book selection changes reuse identical
   accepted font bytes and mapping with **zero fontfind discovery/collection,
   catalog refresh, download or FontTools calls** during ordinary rebuilds.
3. Explicit re-evaluation detects a changed candidate without replacing the
   active set. Explicit refresh invokes only the selected provider; refreshing
   catalogs alone does not activate fonts. Qualify the initial host provider
   separately and use controlled providers for deterministic failure tests.
4. No-match, unacceptable confidence, unsupported font format, missing report,
   preparation failure and late collector error all preserve the accepted set.
   Explicit-path sources retain their absence of match confidence. Missing or
   corrupt pinned files fail without substitution; requirements drift prevents
   new preparation until an applicable set is accepted.
5. Mapping/files relocate together and preserve fallback/rule order. Do not
   prune files referenced by retained projects; fontfind ownership metadata is
   not a substitute for the adapter's complete inventory.

### P11 — Produce and validate portable prepared projects

**Status:** implemented and checked on 2026-12-09; section 22 records portable
production/validation, real chapter and control renders, and the explicit
restriction to the generated markerless ToC for lists in this initial profile.

**Owner:** `preparation`, with `assembly`, `resources`, `printdesign` and `fontset`.

**Work:** derive a new typesetter representation from a validated retained
assembly using P7's versioned transform. Bind resolved publication CSS and
accepted fonts, revalidate selection/manifest/DOM agreement after transformation,
and capture the complete dependency closure and evidence. Under the confirmed
contract, emit exactly TySE v1's `schema_version`, `generation`, `html`, ordered
`styles`, `manifest`, `fonts` and `files` fields. The descriptor does not inventory
itself. Record the original assembly identity and transformation profile without
mutating that assembly. The captured page scaffold remains an explicit render
input, retained and inventoried alongside the project under adapter ownership.

**Acceptance:**

1. The real consumer accepts the emitted descriptor. Every designated file,
   mapping target, unused font/fallback, content resource and preparation-evidence
   file is inventoried with byte size and ordinary SHA-256. Paths, symlinks and
   size limits follow the consumer contract; materialize portable regular files.
2. The derived DOM preserves member identities/order, authored numbering,
   heading anchors, internal references, TOC membership and preformatted text.
   Removing linked styles never silently drops required presentation; the
   qualified styles are explicit and ordered. The original assembly is unchanged.
3. Relocating the prepared project **and captured design inputs** still renders
   after removing access to the disposable source site, base/derived files,
   original fonts, catalogs and caches. Template arguments use the relocated
   capture. Historical source paths in provenance are not runtime dependencies.
4. Missing/tampered mapping or resources, unsupported HTML/CSS, omitted closure,
   escaped paths and a partially published collection block project acceptance
   and preserve the previous project/PDF. Capture alone does not qualify an
   image, table or other element for rendering.

### P12 — Render once and publish eligible PDFs

**Status:** implemented; see section 23 for the qpdf runtime dependency,
publication/failure policy and disposable-fixture evidence.

**Owner:** `render`, `app` and `workspace`; TySE remains an external renderer.

**Work:** invoke TySE with the retained project and captured template inputs,
writing to a separate candidate PDF outside immutable inputs. Record request,
input/design/font and tool identities with each outcome. Define a concrete PDF
validation check for complete parseable output and positive page count; neither
a filename nor a `%PDF` prefix suffices. Choose its parser/tool dependency in
this phase and document the runtime requirement. After successful rendering and
validation, recheck request freshness and publish atomically. Do not parse TySE's
human-readable completion message as a stable machine contract.

**Acceptance:**

1. A successful current render becomes the current PDF with matching provenance.
   Process failure, timeout, cancellation, later-page failure, missing/truncated
   output, validation failure and publication failure leave the old PDF byte-for-
   byte intact. Existing input-alias protections remain effective.
2. Valid prepared input B remains available after its render fails while PDF A
   stays current. Status exposes both facts. A failure before any success reports
   no current PDF, rather than fabricating one from a partial file.
3. Controlled overlapping attempts prove that old completion cannot supersede
   a newer request, including when that newer attempt fails or the user changes
   selection away and back. Late failure cannot overwrite newer success status.
4. Changing live design/font source files during a render cannot alter captured
   inputs. Promotion failure or restart cannot expose a half-written current
   record; any retained candidate is distinguishable from published success.

### P13 — Expose and qualify the complete CLI workflow

**Status:** implemented; see section 24 and [the CLI workflow](PIPELINE-CLI.md)
for finalized grammar, result fields and acceptance evidence.

**Owner:** `internal/cli`, `cmd/tyse-hugo` and application-level acceptance tests.

**Work:** extend the existing urfave/cli v3 CLI with design selection/inspection,
font plan/show/apply, preparation, build and status operations. Commands below
express the milestone vocabulary; the implemented commands and JSON fields are
documented in [PIPELINE-CLI.md](PIPELINE-CLI.md). Argument parsing remains separate
from application orchestration:

| Planned operation | Behavior |
| --- | --- |
| Configure/select/inspect a named design | Save desired intent and explain resolved base revision and adaptations; do not accept new fonts implicitly |
| `fonts plan` / `fonts plan --refresh-catalog macos` | Capture and compare a candidate, optionally refreshing the explicitly selected source first |
| `fonts plan show FONT_PLAN_ID` / `fonts apply FONT_PLAN_ID` | Review retained evidence; apply those exact bytes subject to freshness/integrity checks |
| `prepare` | Derive and retain the consumer project from a current validated assembly, design and accepted fonts |
| `build` | Coordinate current assembly, preparation and TySE rendering with the existing explicit Hugo plan/apply prerequisites |
| `status` | Distinguish desired proof/design, accepted fonts, prepared input, latest attempt and last successful PDF |
| `serve` (P14) | Serve committed output/status; do not start discovery or typesetting as a side effect |

**Acceptance:**

1. From disposable site/theme copies, the documented executable workflow selects
   chapter 2, resolves the base and derived design, plans/applies fonts, builds
   the actual chapter PDF, edits content and builds again with pinned-font reuse.
2. Existing `assemble` and all P6 controls remain functional without downstream
   executables. `build` diagnoses missing/stale Hugo plans, design/font prerequisites
   and unavailable tools without silently planning/applying replacements.
3. Text and JSON report consistent stage identities/status; child failures,
   cancellation and timeout preserve their distinctions. Commands work from a
   directory different from the site/settings/work directory and do not expose
   private process-environment values in reports.
4. A repeatable executable acceptance entry point produces machine-readable
   evidence and reviewable PDFs/pages, records exact toolchain/fixture identities,
   and verifies the unchanged original inputs and ordinary website outputs.

### P14 — Preview committed PDFs and build status

**Status:** implemented; automated and wrapper qualification recorded in section
25. Native PDF visual display is still an open acceptance item; PDF14 is not yet
declared fully qualified.

**Owner:** adapter `preview` and CLI, following [the preview design](tyse-live-pdf-preview.md).

**Work:** start with a loopback HTTP server, an HTML wrapper using the browser's
PDF viewer, a direct PDF link and a status display. Serve only completed retained
outputs. Bind each PDF URL/range request to one immutable published artifact;
adding a query parameter to a mutable latest-file endpoint is insufficient.
Then add SSE updates driven by committed result/status changes, including builds
run by a separate CLI process. Observing those state records is distinct from
watching Hugo output or scheduling builds.

**Acceptance:**

1. Manual refresh shows the committed PDF and latest status; first-run failure
   shows no PDF. After success A and failed attempt B, the UI keeps A visible
   with an explicit B-failed/showing-A message.
2. Only committed eligible PDFs cause viewer replacement. Failure/status events
   update the wrapper without discarding the PDF. Reconnection or server restart
   reconstructs both last success and latest attempt from retained state.
3. Range requests remain bound to the same PDF across a newer publication.
   Slow/disconnected clients do not block builds or invalidate a good output.
   The server confines reads to published artifacts and supports orderly shutdown.
4. A browser smoke test on the initial supported host verifies display, update
   and failure behavior; HTTP/SSE tests cover deterministic state transitions.
   Browser-specific zoom/scroll retention is not part of this milestone.

## 16. PDF milestone acceptance and validation

### 16.1 Acceptance matrix

The original A01–A12 remain assembly regression requirements. Add the following
criteria; a phase's unit tests alone do not establish end-to-end completion.

| ID | Required outcome | Primary evidence |
| --- | --- | --- |
| PDF01 | Actual chapter 2 contains its authored number, prose, headings, TOC entry/links and faithful directory listing, with no silent omissions | P7/P11/P13 DOM checks, independent PDF inspection and every-page visual review |
| PDF02 | Hugo, the original site/theme, and ordinary web output remain unchanged | Disposable fixtures, pre/post original inventories and P6 website comparisons |
| PDF03 | Base-only and derived designs resolve predictably; upstream edits cannot change a pinned base; old captures remain usable | P9 resolution/revision tests and rendered style controls |
| PDF04 | Ordinary rebuilds and chapter selection reuse accepted files/mapping without discovery or external preparation calls | P10/P13 invocation counters and captured byte identities |
| PDF05 | Explicit refresh/re-evaluation produces a reviewable candidate; apply uses captured bytes and rejects stale/tampered/ineligible candidates | P10 real CLI and controlled report/provider failures |
| PDF06 | Shared byte digests agree across components while legacy adapter records keep their meanings | P8 known-byte vectors and old-record compatibility tests |
| PDF07 | Project and captured design relocate and render without original fonts, catalogs, caches, design sources or site | P11/P13 disconnected-source render |
| PDF08 | Descriptor, manifest/DOM and complete resource/mapping closure validate; corruption and unsupported features cannot promote | P11 real consumer rejection controls |
| PDF09 | Required-font changes block preparation pending acceptance; spacing-only edits reuse fonts; missing pinned files never trigger substitution | P9–P11 drift controls |
| PDF10 | Failed rendering of B preserves PDF A while retaining valid prepared B and truthful status | P12/P14 early/late failure, cancellation and publication controls |
| PDF11 | Superseded completion and late failure cannot replace current output/status, including away-and-back selections | P12 deterministic concurrency controls |
| PDF12 | Render provenance binds exact assembly, resolved design, fonts, tool identities and options; live edits cannot change captured inputs | P11/P12 capture and replay controls |
| PDF13 | CLI workflow and text/JSON diagnostics are complete and P6 assembly remains independent | P13 executable acceptance and existing regression suites |
| PDF14 | Browser preview shows only committed output, preserves A on B failure and recovers correct state on reconnect/restart | P14 browser smoke and HTTP/SSE/range tests |

### 16.2 Fixtures, checks and retained evidence

Use the established disposable real-Hugo site/theme copy as the integration
fixture. Add a controlled saved catalog, licensed test font bytes, a base/derived
design pair, a supported multi-chapter pagination control, and explicit failure
fixtures. Keep normal tests offline and deterministic; host catalog refresh and
real external preparation capabilities need separately named qualification runs.
Do not delete or alter real installed fonts to prove reuse: remove only fixture
sources and assert no discovery/provider calls.

Validate at the appropriate boundary:

- Unit/contract tests for digest compatibility, design resolution, freshness,
  storage transitions and report policy; controlled processes for races and
  failure paths that cannot be reliably induced with real tools.
- Real fontfind and TySE executable handoffs for collection, strict inventory
  consumption, relocation and supported font/HTML/CSS profiles.
- Real Hugo-to-PDF runs for the milestone content, plus P0–P6 regressions when
  shared infrastructure or external assembly assets change.
- Independent PDF structure checking (for example `qpdf --check`), page rendering
  and visual inspection of every acceptance page. Verify preformatted alignment,
  content completeness, headings and article boundaries, not only exit status.

With fixed inputs and toolchain, require equivalent content, page geometry and
layout. Do not promise byte-identical PDFs across tool versions or timestamps
unless separately established. File digests identify exact captured inputs;
they do not by themselves prove visual fidelity or full environmental reproducibility.

Retain a concise qualification report under `doc/qualification/` when each
phase is executed, including commands, capabilities, versions/digests, test
outcomes, failures still outstanding, and reviewable fixture/artifact references.
Document prerequisites for repeating the run; ephemeral absolute paths alone
are not durable evidence. The planning update itself ran no qualification builds.
The subsequent P7 record below distinguishes its measured controls from the
still-open chapter-rendering gate and later implementation criteria.

### 16.3 Completion rule and subsequent work

P7–P13 complete the one-shot PDF milestone when their gates and PDF01–PDF13 pass
with the actual chapter and repeatable CLI evidence. P14 and PDF14 complete the
browser-preview milestone. A successful synthetic render, a font mapping by
itself, or an HTML package accompanied by an unvalidated PDF is insufficient.

After those milestones, plan output listening and automatic rebuild scheduling
using the committed-input protocol in design section 12. Keep weak live-output
observation separately qualified; a quiet directory is not proof of Hugo build
completion. Broader book/blog/documentation content, additional HTML/CSS/font
profiles, live remote providers, native viewers and page-range extraction remain
separate extensions. Internal identifiers and storage mechanics may evolve while
preserving the agreed user-visible publication policy.

## 17. P7 downstream qualification record — 2026-12-07

**Historical record:** the blocked outcomes and owning-module tasks below describe
the 2026-12-07 checkouts. Section 18 supersedes their current-status claims after
the upstream list/whitespace work and the 2026-12-09 rerun. Original evidence is
retained unchanged.

### 17.1 Outcome and scope

**P7 is partially qualified, not complete.** The current external Hugo assembly,
fontfind collection and TySE version-1 prepared-project handoff work in disposable
fixtures. A relocated synthetic project renders successfully using captured fonts
after its original font file and saved catalog are removed. The actual chapter
still cannot render faithfully because the consumer rejects preformatted text.
Forcing normal whitespace produces a visibly incorrect directory listing and
does not satisfy the gate.

**No necessary `w3c-dom` improvement was demonstrated for this chapter.** Its
existing detached style API correctly resolves the `pre` policy and retains the
source text. The blocking restrictions are in `pagelayout/content` and the
preparation/typography path, not in parsing that CSS value or inheriting it.
The detailed ownership conclusions are in sections 17.4–17.5.

This qualification changes documentation and fixture scripts only. Production
adapter and sibling code are unchanged. Hugo was invoked only on disposable
site/theme copies, with external settings, local OINK replacement, disabled
workspaces/module-network access and a fixed Hugo clock. No Git commands were
issued. No catalog refresh, remote font acquisition or FontTools execution was
performed.

### 17.2 Tested context and reproducible evidence

The retained [P7 evidence guide](qualification/p7/README.md) contains the repeat
command, fixture inputs, public-API DOM probe and inspected page images. The
[report](qualification/p7/report.json) records commands, expected rejections,
process outcomes, executable hashes and source-file fingerprints. Temporary
paths are normalized to `$WORK`; the executable reproduction is
[probe.py](qualification/p7/probe.py).

| Input | Qualified instance |
| --- | --- |
| Platform/toolchain | Darwin/arm64; cached Go 1.27.4, `CGO_ENABLED=0` |
| Hugo/OINK | Hugo 0.170.1+withdeploy; disposable copy of cached OINK 1.7.0 selected by explicit local replacement |
| Adapter | Current P6 CLI, freshly built; external configure/plan/apply/assemble sequence |
| Consumer | Current TySE CLI, freshly built, using `--publication`, explicit `--template` and separate PDF output |
| Font provider | Controlled saved fontconfig catalog, exact Gentium Plus / numeric weight 400 / upright request |
| Captured font | `fontfind-fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8.ttf`; ordinary SHA-256 verified from bytes |
| Page scaffold | Captured TySE example template; measured 480 × 660 pt pages, not an implemented `book-a5` design |
| Independent PDF checks | qpdf syntax/stream validation, Poppler page information/rasterization, visual inspection of all three control pages |

Before/after inventories match for all **438 original site files**, **1,303 cached
OINK files** and **11 external integration-package files**. The Hugo executable
hash is unchanged. Go source/module files fingerprinted in ten modules remain
unchanged. Neither library test runs nor these probes are a qualification of
ordinary Hugo module resolution or additional operating systems.

### 17.3 Measured handoff and chapter controls

| Control | Observed result | Interpretation |
| --- | --- | --- |
| Real chapter-2 assembly | Success; one authored chapter numbered 2, generated contents entry, expected heading IDs and six code lines | Existing P6 assembly remains a usable input |
| Exact font collection | Exit 0, `published`, HIGH confidence; repeat exit 0, `unchanged`, same font bytes | Collection and content-addressed mapping work |
| Family substring request `Gentium` | Exit 0, MODERATE confidence | Process success does not settle the adapter's acceptance policy |
| Missing family request | Exit 1, no JSON result | Failure handling must not require every invocation to emit a report |
| Relocated synthetic prepared project | Exit 0; two PDF pages after fixture font source/catalog removal; all pages inspected | Consumer artifact contract works for this supported content |
| Raw chapter HTML | `input.resource` rejects linked stylesheet | Preparation needs explicit supported stylesheet binding |
| Link removed; original assembly CSS supplied explicitly | Rejects `white-space:pre-wrap`, `overflow-wrap:anywhere`, `max-width:100%`, `border-collapse`, `list-style` | Nonmatching declarations are still audited; trailing overrides cannot qualify this stylesheet |
| Minimal explicit CSS, unchanged TOC list | Rejects unsupported `ul`/`li` and list-item display; also reports effective `pre` | Generated TOC representation and preformatted layout are distinct concerns |
| TOC adapted to `div`/`p`, preserving links/text; original `pre` retained | Rejects effective `white-space:pre` on `pre`, `code` and its text node | This is the remaining full-chapter blocker after the fixture's representation adaptation |
| Explicit `pre { white-space:pre-wrap }` | Authored CSS profile rejects the value | A different supported DOM keyword does not bypass the consumer profile |
| Diagnostic `pre { white-space:normal }` | Exit 0, one structurally valid PDF page; visual inspection shows collapsed lines and columns | Disqualified experiment, not an acceptable production transform |
| Unknown descriptor field, missing/tampered font, escaped HTML path | Exit 1 in every case; previous PDF bytes preserved | Strict input verification and error preservation work in these controls |
| Failed chapter render over a prior successful PDF | Exit 1; previous PDF unchanged | Existing TySE atomic-output behavior supports Decision 4; adapter coordination is still P12 work |
| CFF fixture collection then consumption | Fontfind exits 0; TySE exits 1 because the fixture lacks GSUB | Obtained bytes need consumer qualification; this rejection precedes a CFF-specific PDF check and does not qualify every CFF font |

Repeated collection establishes fontfind's existing byte reuse. Persistent
adapter acceptance across ordinary rebuilds, with no collection calls, remains
P10 work and is not claimed by this probe.

The fixture TOC transform retains all original IDs and fragment links, and the
exact six-line directory text has SHA-256
`f4c2a24d9680857f021d10f031fed63b69e51a83625157f292b4fdf086a0bb03`
before and after adaptation. It uses spaces, with no tabs. These checks do not
claim clickable PDF-link support. The candidate stylesheet is deliberately
minimal; it is not the final publication design.

The prepared-project controls use the existing exact version-1 fields and
ordinary SHA-256 inventory. Adding a `digest_scheme` field is rejected, confirming
that the agreed external scheme label cannot be added silently to this strict
descriptor. Technical interoperability is qualified; this record does not change
the discussion document's pending formal adoption of the consumer contract.

### 17.4 `w3c-dom`: necessary changes versus future extensions

The standalone [DOM probe](qualification/p7/dom_probe.go.txt), with its
[recorded results](qualification/p7/dom-probe.json), uses public CSSOM and
`style/textstyle` APIs against the real chapter and small controlled documents.
It confirms:

- The actual `pre` and nested `code` resolve to `WhiteSpace == "pre"`. All six
  lines, repeated spaces and decoded text bytes survive styling unchanged.
- All six supported whitespace keywords inherit through descendants. The HTML
  `pre` hint also reaches a nested highlighting span; author declarations and
  `inherit`/`initial`/`unset` behave as expected.
- Later author sheets can select `pre-wrap`; explicit `font-family:monospace`
  and unitless line height resolve correctly. Normal-whitespace overrides change
  the policy value, not the DOM text bytes themselves.
- `overflow-wrap:anywhere` already has checked grammar and CSS inheritance;
  `display:list-item` and percentage `max-width` already parse. Their rejection
  in this pipeline is a narrower consumer decision.

Accordingly, do not add font lookup, whitespace collapsing, line breaking,
pagination, list-marker layout or linked-resource fetching to `w3c-dom` to
unblock P7. Its boundary is detached source style and HTML/CSS semantics.
Relevant existing contracts are [source snapshots](../../w3c-dom/style/textstyle/README.md),
[resolution](../../w3c-dom/style/textstyle/resolve.go), and
[declaration validation](../../w3c-dom/style/textstyle/declaration.go).

Two extensions are useful **only when a broader text profile is pursued**:

1. Add checked `tab-size` metadata, declaration parsing and an inherited detached
   value, retaining whether the author supplied a space-count factor or a length.
   Actual tab-stop advances belong downstream with font metrics. The current
   checked declaration API rejects `tab-size:4`; this chapter contains no tabs,
   so it is not a P7 prerequisite.
2. Carry typed `overflow-wrap` and `word-break` policy in detached text snapshots
   if consumers need those policies after source detachment. Grammar helpers and
   property-map inheritance already exist; do not implement another parser.
   Add defaults, CSS-wide inheritance, invalid-value and detached-value tests
   when extending the snapshot contract. Neither policy is needed to preserve
   this chapter's six explicit lines under a qualified `pre` profile.

The chapter's code currently inherits `serif` unless author CSS changes it.
The base print design should explicitly request and pin a suitable monospace
face for code. The successful explicit-family probe establishes that this does
not require DOM font discovery. Expanding general HTML user-agent defaults is
separate from the minimal rendering fix.

### 17.5 Owning-module work needed to close the chapter gate

| Owner | Required work or qualification | Evidence / boundary |
| --- | --- | --- |
| Adapter preparation | Qualified ordered CSS; supported generated TOC markup with entries/anchors intact; explicit code-font requirements | The fixture removes only stylesheet linkage and changes generated list containers; retained assembly remains immutable |
| `pagelayout/content` | Admit the chosen preformatted profile in authored and effective checks; propagate whitespace to the box style; preserve line/space source mappings during extraction | [profile.go](../../pagelayout/content/profile.go) accepts normal-only text policies; [project.go](../../pagelayout/content/project.go) checks normal and hardcodes `WhiteSpaceNormal`; [extract.go](../../pagelayout/content/extract.go) always calls `NormalizeNormal` |
| `css-box-layout/text` with the content extractor | Provide policy-aware processing with mappings for preserved runs, segment breaks and line edges as needed by the selected profile | Existing [normal.go](../../css-box-layout/text/normal.go) deliberately collapses/trims; box-level whitespace enums and box-retention behavior already exist |
| `pagelayout/preparation/typography` | Accept and map the qualified policy into paragraph preparation without weakening it | [input.go](../../pagelayout/preparation/typography/input.go) currently rejects all non-normal whitespace |
| `typography` / `khipu` integration | Qualify preserved spacing, mandatory newlines, line-edge treatment and allowed wrapping; extend neutral policies where needed | [resolver.go](../../typography/glyphing/resolver.go) selects fixed spacing only for `pre-wrap`; [khipu whitespace contract](../../khipu/doc/WHITESPACE.md) distinguishes elasticity, discardability and break eligibility |

Removing the `pre` guard alone would still send the text through normal-space
collapse and an incompatible preparation policy. Likewise, selecting fixed-width
spaces alone does not ensure preserved indentation or mandatory line breaks.
Keep these behaviors covered through extraction, shaping, fitting and final
paint rather than masking them with NBSP substitution, inserted markup or source
text rewrites in the adapter.

The next upstream regression should preserve the chapter's six lines and columns
through the full path, with an explicit qualified monospace font. Add focused
controls for leading/trailing spaces, blank lines, nested styled spans, page
continuation and long lines at the supported width. Define whether the initial
profile is `pre` (no optional wrapping) or `pre-wrap` (preserved breaks/spaces with
wrapping), and diagnose unsupported variants. Recheck the real chapter PDF and
all its pages before closing P7. No sibling implementation was attempted here.

### 17.6 Regression evidence and plan consequences

The following existing suites passed under the recorded Go toolchain:

- `w3c-dom`: `go test -mod=readonly ./style/... -count=1 -timeout=90s` (six packages).
- `tyse`: `go test -mod=readonly ./... -count=1 -timeout=90s`.
- `fontfind`: `go test -mod=readonly ./collection ./cmd/fontfind -count=1 -timeout=90s`,
  with live API and real FontTools test configuration disabled.
- `css-box-layout`: focused existing `TestWhitespace*` and
  `TestCSSNormalWhitespace` tests in `layout` and `text`.

These establish current contracts, including deliberate rejections. They do not
establish newly implemented preformatted layout. Font-confidence acceptance and
the final renderer-compatible font set remain application qualification work;
the MODERATE and CFF controls make that boundary concrete.

**Gate accounting:** P7's artifact-contract and controlled-failure portions are
qualified; the complete-chapter render and owning-module extension regressions
are outstanding. P8 can proceed on the qualified existing contract assumption.
P11's exit and PDF01 remain blocked until the preformatted-content work passes.
P8–P14 and the wider PDF acceptance matrix are not marked complete. No new
`w3c-dom` phase is required for the demonstrated blocker; route the next rendering
work to the owners above and retain the DOM probe as a boundary regression.

## 18. P7 requalification: unwrapped preformatted content — 2026-12-09

### 18.1 Outcome and authorized stylesheet policy

**P7's chapter-rendering gate is met in the qualified context below.** A fresh
real-Hugo chapter-2 assembly passes through fontfind collection, a portable
version-1 prepared project and the current TySE renderer. The result is one
480 × 660 pt page with 684 reported glyphs. All chapter prose, headings, the
generated ToC entry and the six-line directory listing are visible. The listing's
description column aligns across all six rows; no line wraps or clips.

The requested assembly policy is now:

```css
pre { white-space: pre; }
```

The former `overflow-wrap:anywhere` declaration was removed together with
`pre-wrap`. Preserve authored line breaks and spaces without optional wrapping;
do not shrink or rewrite long lines. The current consumer permits horizontal
text overflow for the exact preformatted owner. A print design must choose a
suitable font size/frame width; this chapter fits without invoking overflow.
Tabs follow the downstream fixed-four-space policy, not tab stops. `pre-wrap`,
other deferred whitespace modes, `tab-size` and authored overflow controls remain
outside the qualified profile.

The external package's `package.json` inventory was updated with the new CSS
digest, `file-2592e9430e9675704841d1b7011edcd4710eacfc4cf3c930754732e7d5eb98de`.
The package identity therefore changes: existing plans must be replanned against
it, as already required by P4 freshness checks. Existing assembly generations
were not edited.

The reproducible [qualification guide](qualification/p7-pre/README.md),
[probe](qualification/p7-pre/probe.py), [report](qualification/p7-pre/report.json),
captured HTML/manifest/template, font mapping and inspected rasters are retained
separately from the earlier P7 evidence. They are qualification artifacts, not
an implementation of adapter preparation, print-design resolution or rendering.

### 18.2 Toolchain findings and bounded adapter repair

| Input or control | Observed result and consequence |
| --- | --- |
| Installed Homebrew Hugo 0.172.0 | Inspection reports `unqualified_hugo_version`; planning exits 3 before configuration decoding. This release has not been qualified. Installed executable bytes remain unchanged. |
| Isolated official Hugo 0.170.1 | Downloaded the official withdeploy Darwin package, verified its SHA-256 against the release API and checksum file, then used `pkgutil --expand-full` in disposable storage. No package installation or change to Hugo source/binary was made. |
| Official release banner | Includes `-c8b03de9564cf846a3986e879727d638bb96ab33` before `+withdeploy`. The adapter incorrectly rejected this form despite the qualified numeric release. |
| Adapter repair | `internal/hugo/inspect.go` now recognizes the optional full 40-hex commit suffix. The exact release gate remains 0.170.1. Tests cover Homebrew/official success and newer-release/prerelease rejection before configuration probes; the real-OINK test's version guard accepts the same banner form. |
| TySE build from unchanged checkout | `-mod=readonly` refuses the stale module graph. An explicitly enabled disposable `-modfile` build succeeds; sibling `go.mod`/`go.sum` remain unchanged. |
| Required TySE graph delta | `github.com/npillmayer/uax` changes from `v0.3.0-alpha1` to `v0.3.0-alpha1.0.20261208153712-7a046efcdcb2`. Relative replacements become absolute only inside the temporary modfile. The [normalized delta](qualification/p7-pre/tyse-modfile.diff) is retained. |
| Other inputs | Darwin/arm64, cached Go 1.27.4, `CGO_ENABLED=0`; freshly built adapter and fontfind; OINK 1.7.0 copied from the cache and selected by explicit local replacement. Workspaces and module network access disabled; fixed Hugo clock. |

The downloaded package SHA-256 is
`7ea695a10c15d9997e73f07902a6e8d1cc18bb59368b0526a282afbf6ebf83aa`.
Executable identities/build information and source fingerprints are in the report.
This qualifies the official 0.170.1 binary as well as recognizing its banner;
it does not extend the decoder or external package to 0.172.0. Normal use still
needs an explicitly qualified Hugo executable and synchronization of TySE's
module graph. No sibling implementation was changed during this rerun.

### 18.3 Prepared HTML, CSS and accepted fixture fonts

The fresh assembly contains exactly `/book/02-structure`, authored number `2`,
and one generated contents entry. The derived HTML removes only the single
linked-stylesheet element and supplies captured CSS through the descriptor's
ordered `styles` array. The original `ul`, `li`, `pre` and `code` elements remain;
there is no ToC-container substitution and no source-text rewrite. IDs and
fragment links are unchanged. The six-line listing retains SHA-256
`f4c2a24d9680857f021d10f031fed63b69e51a83625157f292b4fdf086a0bb03`.

The [qualified fixture stylesheet](qualification/p7-pre/publication.css) uses
16px body text, explicit heading sizes/spacing, `hyphens:none`, a markerless ToC,
and 12px unwrapped monospace code. Its page scaffold is a captured TySE example
with a 512px-wide main content frame. This is a measured qualification design,
not an implementation of the requested `book-a5` design.

Controlled saved-catalog discovery selects Gentium Plus Regular for body text
and Inconsolata Regular for the `monospace` rule, both at HIGH confidence. Ordinary
SHA-256 identities are:

| Role | Captured static TrueType bytes |
| --- | --- |
| Body: Gentium Plus | `fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8` |
| Code: Inconsolata | `127875d255d4c5973ca57267a43bb9d1c04397e6c7d236984a595b6cdcb12b7c` |

Inconsolata came from the existing local runtime font bundle. No font download,
catalog refresh, FontTools operation or implicit fallback was used. Repeat
collection reports `unchanged` and reuses both exact font files. After deleting
the disposable source fonts and saved catalog, the prepared projects still
render from their captured bytes. Moving the chapter project produces a
byte-identical PDF. This establishes portable fixture reuse, not P10's persistent
adapter font-acceptance workflow.

An earlier Courier New candidate collected successfully but failed at PDF paint
because its `EBDT` bitmap table is outside the static-outline backend profile.
That diagnostic and source digest are retained. The successful Inconsolata choice
is explicit; neither discovery confidence nor a `.ttf` extension alone establishes
consumer compatibility. The existing Go-Regular CFF control still fails for its
missing GSUB table, without claiming that every CFF font has the same limitation.

### 18.4 Measured controls and remaining profile boundaries

| Control | Observed result |
| --- | --- |
| Configure → plan → apply → assemble with isolated Hugo | All succeed; validated chapter, ToC, manifest and revised CSS are captured. |
| Original HTML, including stylesheet link | Rejected with `input.resource`; explicit stylesheet binding is still preparation work. |
| Link removed; complete revised assembly CSS supplied | Still rejected for `max-width:100%` and `border-collapse`; there is no longer a list or whitespace rejection. Nonmatching declarations are still audited. |
| Original chapter structure + dedicated print CSS + captured fonts | Success: one 480 × 660 pt page; qpdf passes; every visible element inspected with Poppler rasterization. |
| Relocated chapter after source-font/catalog removal | Success; PDF bytes identical to the first successful chapter render. |
| Synthetic relocated consumer control | Success: two 480 × 660 pt pages; qpdf passes and both raster pages inspected. |
| Explicit `pre-wrap` override | Located unsupported-value failure, rather than wrapping or silently collapsing text. |
| Failed `pre-wrap` render over a successful chapter PDF | Exit 1; previous chapter PDF bytes unchanged. |
| Unknown descriptor field, missing/tampered font, escaped HTML path | Exit 1 for each; previous successful PDF unchanged. |
| MODERATE family match / missing family | MODERATE remains a successful collection requiring application policy; missing family exits 1 with no JSON report. |
| Public DOM probe | Six original lines, inherited whitespace and explicit-family behavior remain correct. No new `w3c-dom` prerequisite is demonstrated. |

Visible PDF content and page geometry are qualified. Clickable PDF links, numbered
ToC page references, search/copy text and accessibility remain outside this gate.
An additional pdfplumber/pdfminer text-extraction attempt could not handle the
embedded font's cmap format 12; it was not used as acceptance evidence.

After the run, all **438 original site files**, **1,303 cached OINK files**, and
**11 revised integration-package files** match their pre-run inventories. Both
the installed and isolated Hugo executables are unchanged. Go source/module
fingerprints in twelve modules match their pre-run values, taken after the
intentional adapter banner fix. The captured assembly is also unchanged by
preparation and rendering. No Git commands were issued.

### 18.5 Regression evidence and phase consequences

The following checks passed; exact output is retained beside the report:

- Adapter: `go test -mod=readonly ./... -count=1 -timeout=120s`.
- Adapter inspection and integration packages with real-Hugo fixtures enabled:
  chapter 2, selection/full-book controls and original website preservation.
- TySE: `go test -mod=readonly -modfile=<disposable modfile> ./... -count=1 -timeout=120s`.
- Fontfind: `go test -mod=readonly ./collection ./cmd/fontfind -count=1 -timeout=120s`.
- Pagelayout: `go test -mod=readonly ./content ./preparation/typography -run '(Pre|Whitespace|List|Marker)' -count=1 -timeout=120s`.
- Tytui: `go test -mod=readonly ./demo -run '(Pre|List|Marker)' -count=1 -timeout=120s`.

The pagelayout and tytui regressions exercise admitted preformatted content,
source mappings, retained output, list markers and continuation through the
public path. They supplement the executable chapter proof. The maintained
upstream contracts are [WHITESPACE.md](../../tytui/doc/WHITESPACE.md) and
[LIST-STYLE.md](../../tytui/doc/LIST-STYLE.md); pagelayout's earlier whitespace
proposal is archived.

**Plan revisions:**

1. Close P7's list/whitespace rendering blocker for this explicit `pre` profile.
   Remove the proposed ToC-container workaround from subsequent preparation work.
   Keep the earlier failed artifacts as historical evidence.
2. Carry the no-wrap decision into P9's design requirements and P11's qualified
   CSS profile. Choose/pin a code font explicitly; `<pre>` implies no font lookup.
   Neither `pre-wrap` nor tab-stop/`tab-size` work is a prerequisite for this slice.
3. Keep P11's stylesheet-link transform, explicit ordered CSS and resource/member
   validation requirements. Changing this one assembly rule does not qualify the
   entire browser-oriented stylesheet for TySE.
4. Record operational follow-ups: synchronize TySE's module graph and separately
   qualify Hugo 0.172.0 before claiming support for the installed version. Do not
   replace the exact release gate with an untested version range.
5. At P7's close, P8–P14 remained planned; section 19 subsequently implements P8.
   P11 and PDF01 no longer depend on an unresolved pre/list
   renderer capability, but still require their adapter implementations, accepted
   design/font workflow, publication controls and full end-to-end acceptance.

## 19. P8 implementation record — 2026-12-09

### 19.1 Delivered boundaries

**P8 is implemented.** Existing assembly settings, identities, workspace ownership
and artifact formats retain their meanings. The new foundation supplies optional
PDF-pipeline settings, ecosystem file digests, the exact TySE v1 descriptor shape,
versioned stage records, private shared process supervision and atomic stage-state
transitions. No design resolution, font-discovery/acceptance algorithm, preparation
transform, render orchestration, preview server or additional CLI workflow is
claimed. Those remain P9–P14 work.

| Owner | Implemented responsibility |
| --- | --- |
| `internal/project/pipeline.go` | Optional schema-v1 pipeline settings; named pinned design sources; explicit tool executable/timeout/environment settings; saved catalog references; explicit policy name; publication `printDesign`; path/environment resolution and recipe identity |
| `internal/contract/digest.go`, `prepared.go` | Standard byte SHA-256, sorted file inventories and byte verification, a distinct structured recipe identity, the bounded `tyse-pre-v1` profile identifier and exact prepared-project v1 fields |
| `internal/process/` | Shared no-shell runner, bounded output, cancellation/timeouts, descendant cleanup, private results, executable-byte identity and invocation identity binding argv/directory/environment |
| `internal/hugo/process.go` | Existing Hugo-facing type aliases over the shared implementation; Hugo decoding and qualified-version policy remain in `internal/hugo` |
| `internal/workspace/` | Existing locking/atomic inventory storage extended with explicit stage namespaces and isolated downstream jobs; old build-generation layout remains unchanged |
| `internal/pipeline/records.go` | Captured design, font candidate, accepted font set, prepared input, render attempt and validated-PDF evidence records; immutable byte capture and transitive dependency verification |
| `internal/app/pipeline.go` | One atomic pipeline-state reference, fresh request tokens, CAS updates, accepted-input selection and publication guards; failure/supersession do not replace the previous PDF |
| `internal/cli/configure.go` | Existing configure/show output also redacts pipeline tool environment values; no new PDF commands |

### 19.2 Settings and compatibility

The existing top-level `schemaVersion: 1` remains unchanged. Old files are read
without an implicit migration or rewrite. A new optional `pipeline` mapping has
its own `schemaVersion: 1`. Publications may explicitly name `printDesign`; this
does not reinterpret their existing `pageTemplate` assembly metadata. A design
source names a local definition file and its expected ordinary byte digest.

The shape below is illustrative; the zero digest and design path are placeholders
for a future P9 definition, not an installed or validated print design:

```yaml
schemaVersion: 1
# Existing hugo, workDir, publications, proofs and active settings remain.
pipeline:
  schemaVersion: 1
  consumerProfile: tyse-pre-v1
  designs:
    book-print:
      file: ../designs/book.yaml
      revision: "0000000000000000000000000000000000000000000000000000000000000000"
  tools:
    tyse:
      executable: ../bin/tyse
      timeout: 2m
    fontfind:
      executable: ../bin/fontfind
      timeout: 2m
  fonts:
    catalogs:
      - provider: fontconfig
        path: ../catalogs/fonts.txt
    # acceptancePolicy is optional until P10 resolves an explicit named policy.
publications:
  starter-book:
    root: /book
    language: en
    pageTemplate: book-a5
    printDesign: book-print
```

`Document.SetPipeline` and `PublicationEdit.PrintDesign` perform validated,
comment-preserving edits. `ResolvePipeline` resolves filesystem paths relative
to the settings file and captures each tool's explicit environment separately.
Bare executable names remain unresolved until a future invoking stage chooses
the executable; settings loading launches nothing. The default downstream timeout
is two minutes, with a checked positive duration override. Only the initially
qualified saved `fontconfig` catalog provider is admitted by this settings slice;
downloads, refresh and FontTools capabilities are not implicitly enabled.

`acceptancePolicy` is a named reference, not a threshold implementation. P8 does
not choose the still-open confidence/alternative rules. P10 must recognize and
evaluate the chosen policy before creating accepted-font evidence; an arbitrary
name or successful collection is not itself application acceptance.

New readers continue to accept P1–P6 settings and artifacts. Older executables
reject the new optional YAML fields, consistent with strict settings decoding;
this is forward-read compatibility, not a claim that older binaries understand
PDF settings. Tests prove that adding/selecting a print design leaves the existing
Hugo assembly request revision unchanged. Pipeline recipe identities bind the
assembly request and resolved print context separately, including tool environment
identities and pinned design revision. No environment values are serialized in
that resolved context or incidental command formatting.

### 19.3 Digests and downstream descriptor

`ContentDigest`, `DigestBytes` and `DigestReader` use ordinary SHA-256 over exact
captured bytes. `FileDigestScheme == "tyse/file/v1"` is an external scheme name;
it is never prepended to those bytes. The existing `FileRevision`, `FileHash`,
`FileHashReader`, request revisions and workspace ownership inventories are
unchanged. No migration strips a `file-` prefix or relabels a legacy hash.

The new sorted `InventoryFile` entries contain exactly `path`, byte `size` and
`sha256`. The prepared-project descriptor contains exactly the consumer's existing
seven fields: `schema_version`, `generation`, `html`, `styles`, `manifest`, `fonts`,
and `files`. Unknown scheme fields, missing/duplicate paths, changed bytes,
overlapping designated files and consumer size-limit violations are rejected.
P8 validates shape and captured bytes; resource closure, manifest/member agreement,
font-mapping closure and actual HTML/CSS/font support remain P11 responsibilities.

The real executable handoff test collects the controlled Gentium Plus fixture,
compares independent standard SHA-256 with the adapter inventory and fontfind's
filename, removes the disposable source font, relocates the prepared package and
passes it to the qualified TySE consumer. All agree on
`fa09788adcc651d77eba7d96f8cc3a600d6484c58e3b4ff79c2b2464dbfea6f8`.
This verifies the new Go descriptor against the real consumer without changing
TySE v1 JSON or importing renderer/fontfind libraries into the adapter.

### 19.4 Retention, state and interruption semantics

The workspace now admits `designs`, `font-candidates`, `font-sets`,
`prepared-projects`, `render-attempts`, `pdfs` and `pipeline-states` alongside the
unchanged P1–P6 namespaces. Each payload has an immutable `stage.json` record and
standard byte inventory; its enclosing `.tyse-artifact.json` still uses the
legacy workspace format/digests. Reads verify both layers and the retained input
graph. Accepted sets refer to exact candidates and requirements/policy identities;
prepared inputs refer to the validated assembly, design and accepted font set;
attempts bind prepared input and captured tool invocation; PDF records bind a
successful attempt and validator evidence. A PDF signature/check-name record is
not a substitute for P12's future PDF validator.

`Repository.Retain` publishes no current reference. `Stages.Begin` allocates a fresh
request token even when the desired recipe changes A→B→A. `Stages.Advance` selects
completed stages using both the expected state revision and current request token.
All selected stage pointers are committed together through the single
`current-pipeline` reference. This avoids separate, partially updated current-PDF
and attempt-status files. An old accepted font set, prepared project and successful
PDF can intentionally remain selected while a new request is pending or fails.

A font candidate cannot be selected as an accepted set. A changed prepared input
must use the selected accepted fonts. A newly selected attempt must match the
current request/prepared input, and a newly published PDF must refer to that
successful attempt. Merely retaining a successful attempt does not publish PDF.
The caller can retain superseded outcomes for diagnosis, but their state update
fails. No garbage collection is added: older PDF/input graphs remain available.

`AllocateJob`, `OpenJobOutput` and `WriteJob` provide isolated mutable directories
under `jobs/<generation>/output`, with an exact owner marker and write-once private
logs outside the tool's output. They cannot select partial output as a stage.
Existing `builds/<generation>/hugo` APIs and markers are unchanged. Interrupted or
failed writes can leave unselected artifacts/job output, never a partial current
stage. As before, atomic visibility is qualified; power-loss durability and
noncooperating external edits are not upgraded into stronger guarantees.

### 19.5 Verification and P7 constraints carried forward

All tests use disposable fixtures. The [P8 evidence](qualification/p8/README.md)
retains the command/tool/input report, full integration test output, race output
and P6 CLI acceptance record. Checks passed:

- `go test ./... -count=1 -timeout=120s` with downstream integrations disabled.
- `go test ./... -count=1 -timeout=240s -v` with P2–P6 real-Hugo fixtures and the
  P8 real digest/consumer handoff explicitly enabled; no opt-in test was skipped.
- `go test -race ./... -count=1 -timeout=120s` without external integrations.
- `go vet ./...` and `go build -buildvcs=false` of the CLI into disposable storage.

New regressions cover settings read/edit compatibility, unchanged assembly
identity, environment redaction, standard-versus-legacy digests, exact consumer
shape, byte corruption, accepted-input/render/publication separation, stale and
competing updates, A→B→A supersession, cancellation before commit, failed partial
artifact writes, transitive input retention and job ownership/symlink boundaries.
Existing helper-process tests moved with their owner into `internal/process` and
still cover argument/path boundaries, no shell expansion, explicit environment,
bounded private diagnostics, timeout/cancellation and descendant cleanup.

The explicit test context is the P7-qualified isolated official Hugo 0.170.1,
cached OINK 1.7.0, Go 1.27.4 and the retained P7 fontfind/TySE binaries. The TySE
binary therefore retains P7's documented temporary-modfile qualification; P8
does not update sibling dependencies or build tools implicitly. Installed Hugo
0.172.0 remains unqualified. The `tyse-pre-v1` record/profile identity carries the
unwrapped-pre decision and qualified static-font boundary, without admitting the
remaining unsupported browser CSS or assuming every TrueType file is suitable.

Before/after inventories confirm all **438 original site files** and **1,303 cached
OINK files** are unchanged, as are installed/isolated Hugo and downstream executable
bytes. No sibling code or configuration was edited. No Git operation was performed.

**Next:** P9 can build design resolution/capture on these contracts; P10 supplies
actual font-policy evaluation and explicit plan/apply reuse; P11 produces qualified
prepared input; P12 supplies supervised rendering and full PDF validation/publication.
P13–P14 still own the user-facing pipeline commands and preview. P8's internal
state transitions do not claim those later milestones are implemented.


## 20. P9 implementation record — 2026-12-09

### 20.1 Delivered boundaries and definition format

**P9 is implemented.** `internal/printdesign` owns definition loading, pinned
inheritance, effective-input resolution, immutable capture and materialization.
`app.CaptureDesign` connects the selected publication's explicit `printDesign`
to the P8 repository. It retains a design artifact and selects no pipeline state.
No font discovery/acceptance, publication preparation, production render or new
CLI workflow is implemented by this phase.

The external [print-designs package](../print-designs/README.md) supplies a usable
[book-a5 base](../print-designs/book-a5/design.json) and a
[my-book derived example](../print-designs/my-book/design.json). The definition
format is strict JSON with its own `schema_version: 1` and
`profile: "tyse-pre-v1"`; adapter settings remain YAML. Unknown/duplicate fields,
nulls, unsupported versions/profiles, invalid references, cycles and missing or
changed assets fail. There is no implicit design registry, network lookup,
latest-version selection or automatic pin refresh.

A selected definition and each inherited base are pinned by the ordinary SHA-256
of their exact definition-file bytes. Each definition's `files` map pins all its
owned assets by ordinary byte SHA-256. This closes an important gap: pinning only
a definition that names editable CSS would not pin the design. Editing an asset
without updating its manifest fails. Updating the base manifest without updating
a derived design's base pin also fails. Adoption is explicit at each reference.

The supplied pins are:

| Definition | Definition-file SHA-256 |
| --- | --- |
| `book-a5` | `753e662dcbedc9d9bd8b879fea538b2afbbf197a4de587f85eed749a685ab965` |
| `my-book` | `686e85e78b5f8ae0027ef4a9e507dc359e4ae82a41f33e6efd0056c1e933dd7c` |

A publication can explicitly select either name through P8's existing settings
extension. Settings loading still launches no tool; the legacy `pageTemplate`
assembly field remains metadata and does not implicitly select a print design.
Tests resolve both designs for chapter-2 and whole-book proof settings and obtain
the same respective design identity. The design belongs to the publication.

### 20.2 Replacement, cascade and resource policy

Version 1 has six numeric geometry settings in CSS px: `width`, `height`,
`margin_top`, `margin_right`, `margin_bottom`, `margin_left`. A base supplies all
six; a derived definition replaces only supplied keys. It can replace the entire
page-template HTML or the entire font-requirements YAML. Publication CSS and
page-template CSS append independently, base first then derived, with sequence
order retained. Empty CSS lists add nothing; they do not erase base styles.

Geometry generates `.tyse-page` and `.tyse-main` rules; replacement scaffolds
retain those classes. Embedded template CSS precedes generated geometry and then
the ordered base/derived template styles. Geometry settings are authored defaults,
not a claim about final computed geometry if an author overrides them in CSS.
The materialized `template.css` contains the complete ordered template stream for
TySE's single `--template-css` argument. The separate publication style sequence
is returned for P11's project descriptor. Both original sheets and the generated
combined CSS are inventoried.

The base uses low-specificity selectors. Normal CSS specificity, inline styles
and `!important` still apply; file order alone is insufficient. A real four-glyph
PDF control proves the expected red/blue/green/red result for equal specificity,
a stronger base ID selector, a normal inline declaration, and a derived important
declaration. Inspection reads decoded PDF page commands, excluding embedded font
streams, and is supplemented by raster review.

The qualified article rule is exactly `main > section { break-before:page; }`.
The higher-specificity adjacent-section rule is absent. Thus the first article
starts after front matter too. A named derived control deliberately sets the same
selector to `break-before:auto` and places all its content on one page. No content
or ToC markup is rewritten for this behavior.

The bounded consumer still loads no CSS imports or image URLs. P9 rejects at-rules,
resource lookups and resource-bearing templates, rather than producing a combined
stylesheet whose relative URLs would silently change meaning. The shared resource
scanner adds a separate standalone-CSS mode; ordinary assembly-resource traversal
is unchanged. It handles comments/strings as tokens and checks complete rule
boundaries. General CSS/DSL compatibility remains consumer validation; this check
is a capture/concatenation boundary, not a second layout engine.

Explicit local font `path` sources are supported as captured resources. Paths
resolve relative to the owning requirements file, stay inside its definition's
root and must name pinned assets. Effective `requirements.yaml` rewrites them to
`fonts/<byte-sha256>.<extension>`. Consequently local font-byte changes also change
the effective requirements digest used by P8 stage guards. Spacing-only edits
preserve it. Fontfind `find` requests remain unchanged in meaning and cause no
lookup during resolution. P10 still owns strict fontfind-schema validation,
matching, capability checks and acceptance policy; P9 does not equate capture or
a font-file extension with renderer compatibility.

### 20.3 Captured evidence and downstream binding

A capture contains original definitions/assets, ordered provenance, effective
settings/template/styles/requirements, generated geometry and combined template
CSS. `resolved.json` inventories these bytes and identifies the sources. The
captured design revision is the ordinary digest of that evidence file, distinct
from the selected definition pin. Storage allocation retains its own P8 artifact
ID; repeat resolution of the same relative-source inputs is deterministic.

`Snapshot.Retain` uses the existing `designs` namespace. `printdesign.Open` verifies
the P8 artifact and P9 evidence without consulting originals. `Materialize` writes
only to an empty disposable destination and returns concrete absolute paths;
`Binding.TemplateArgs` produces `--template <captured-html> --template-css
<captured-template.css>`. Requirements and ordered publication CSS have separate
bindings. A failed/interrupted materialization can leave unselected job files,
never a new current design, accepted font set or PDF.

Tests edit and delete disposable originals after capture, reopen retained inputs,
and materialize them under paths containing spaces. Revision mismatches, changes
to the base pin, whole-template replacement, inherited defaults, font-byte drift,
symlink/path escapes and cancellation are covered. Real collection from captured
local-path requirements still selects the same two font files after its editable
source tree is removed. No original font files are changed.

### 20.4 Rendering qualification and verification

The base supplies actual A5 geometry, approximately **419.528 × 595.276 pt**,
with one receiving frame and no running heads, folios or mirrored margins.
It retains P7's 16 px body text, explicit static Gentium Plus/Inconsolata requests,
markerless original ToC and 12 px `white-space:pre` listing. `my-book` changes the
left margin, heading color, paragraph spacing and page background. Neither design
re-enables wrapping or assumes the full browser assembly stylesheet is supported.

| Disposable render control | Observed outcome |
| --- | --- |
| `book-a5`, retained P7 chapter-2 prepared HTML | Two A5 pages: contents, then the complete chapter with aligned six-line listing |
| `my-book`, same chapter | Two A5 pages; inherited content and intended CSS/geometry adaptations visible |
| Base and derived front-matter/two-article controls | Three pages each; the first and second articles both start new pages |
| Explicit derived `break-before:auto` control | One page, with front matter and both articles |
| Four-glyph cascade control | Equal-specificity override, base ID specificity, inline style and important override verified in PDF drawing commands |
| Whole-template replacement plus width/height changes | One 300 × 225 pt page from a 400 × 300 CSS-px scaffold |
| Relocated chapter capture after source deletion | Byte-identical PDF to the initial base chapter render |

These are executable design tests using a fixture project builder, not an
implementation of P11 or P12. The chapter input is the unchanged retained P7
prepared HTML; original Hugo sources are not edited. PDF structure/page counts
are checked with qpdf, page boxes and cascade colors through decoded page data,
and all distinct output pages through Poppler rasterization and visual inspection.
The P7 text-extraction/link/accessibility qualifications are not broadened.

The [P9 evidence directory](qualification/p9/README.md) records tools, before/after
inventories, tests, render outcomes and representative raster proofs. The full
adapter suite, real-Hugo P2–P6 fixtures, P8 digest handoff and P9 rendering controls
pass with their opt-ins enabled. Race tests, `go vet` and the CLI build also pass.
The tool context remains P7's isolated official Hugo 0.170.1, OINK 1.7.0, Go 1.27.4
and the retained qualified fontfind/TySE binaries. No sibling module graph is
changed; installed Hugo 0.172.0 remains outside the version gate.

Before/after inventories confirm the original site, cached theme and tool binaries
are unchanged. All mutable author inputs, catalogs, font copies, captures,
collections, projects and PDFs used by tests are disposable. No Git operation
was performed.

### 20.5 Plan refinements and next work

1. Pin all design assets transitively through the definition manifest, not just
   the definition's path or name. P13 should make deliberate pin adoption convenient;
   P9 supplies no silent refresh or new author command.
2. For the current resource-free CSS profile, materialize template CSS by ordered
   concatenation and fail unsupported dependencies. General URL rebasing/import
   flattening is not needed to qualify this milestone and remains future work.
3. Keep effective font requirements separate from overall design evidence.
   Rebased local-font paths bind their bytes to the existing requirements digest;
   P10 can distinguish spacing-only design edits from font-input changes.
4. The agreed first-article rule intentionally changes the chapter proof from
   P7's one-page qualification layout to contents plus chapter on two A5 pages.
   This is a design behavior, not a renderer regression or a source rewrite.
5. P10 is next: saved-catalog planning, acceptance-policy evaluation, exact
   candidate application and persistent font reuse. P11–P14 still own portable
   preparation, supervised rendering/publication, CLI integration and preview.

## 21. P10 implementation record — 2026-12-09

### 21.1 Scope and module boundaries

**P10 is implemented.** The adapter now plans isolated font candidates, applies
their exact captured bytes, and persistently reuses the accepted mapping and
font closure for a publication/design pair. First acceptance and replacement
use the same workflow. The author explicitly chose **HIGH or MODERATE confidence
with explicit application; reject LOW**. The named policy is
`high-or-moderate-v1`, with no implicit default.

| Owner | Implemented responsibility |
| --- | --- |
| `internal/fontset` | Saved-catalog collection, report/policy/profile validation, candidate review, exact application, accepted-set integrity and reuse, isolated provider refresh |
| `internal/app.Fonts` | Saved settings and active publication/design binding, P9 capture, optional explicitly selected refresh, settings-revision guard at application |
| `internal/project` | Existing optional pipeline settings; named policy and `fontconfig`/`macos` catalog inputs, without changing assembly settings or request identities |
| `internal/process` | Existing bounded external process supervision and tool/environment identity capture |
| `internal/pipeline`, `internal/workspace` | Existing verified candidate/font-set records and immutable inventories; a new `font-catalogs` artifact namespace; atomic per-target accepted references |
| fontfind CLI | Catalog inspection/refresh, matching and collection into an isolated job |

There are no new Go dependencies or changes to Hugo, the original example site,
OINK, sibling modules or their module graph. No Git operation was performed.
P11–P14 still own portable project production, supervised rendering/publication,
author CLI commands and PDF preview. The [fontset package guide](../internal/fontset/README.md)
documents the internal operations and bounds.

### 21.2 Planning, review and application

Planning opens a captured P9 design and validates its effective requirements.
For `find` sources it requires explicit saved catalogs; it never consults an
implicit default catalog. Both `fontconfig` and `macos` saved formats are admitted.
Catalog bytes and the complete design are copied into an owned job before
collection. Catalog inspection rejects relative font-resource paths, which
would otherwise change meaning when the catalog is copied. Explicit path sources
come from the captured design and are checked against the final collected bytes.

Collection is supervised with an explicit executable, environment and timeout.
The adapter captures the executable identity around each invocation, retains
private stdout/stderr, and requires completed cleanup, exit zero and untruncated
output. It separately validates the JSON publication report, ordered requirements,
mapping, every referenced font and the consumer profile. Process success by itself
does not authorize a candidate, and output published before a late error is rejected.
Captured design/catalog inputs are checked again after the process exits.

A retained candidate contains the design reference and requirements digest,
policy, publication/design target, prior accepted-reference revision, catalog
bytes/digests, invocation identity, process outcome, raw report and complete
mapping/font payload. Its review lists each role in default/fallback/rule order,
selected family/weight/slant where reported, confidence, path and byte digest.
The delta identifies initial, changed or unchanged results, mapping changes and
per-role before/after details. Changed confidence is visible even when the font
bytes do not change. Planning leaves the existing accepted reference untouched.

Application reopens and validates that retained evidence, checks the current
target, effective requirements and policy, then retains an accepted set. Under
the workspace lock it compares the accepted-reference revision recorded by the
plan. The application bridge also holds the settings lock and rechecks the loaded
settings revision at commit. A stale plan, changed requirements, mismatched target,
tampering, cancellation or failed guard cannot change the accepted reference.
Application invokes no tool and never rereads source fonts or catalogs. An
unchanged candidate reuses the existing accepted identity; failed commits may
leave unselected immutable artifacts, not partially selected state.

### 21.3 Reuse and the initial profile

Accepted references are keyed by **publication and design name**, independently
of proof selection and the global pipeline/render state. This lets chapter 2 and
whole-book proofs share a set while retained projects and the last successful
PDF keep their own inputs. P11 will place the selected font-set reference in its
prepared-project record; accepting fonts alone does not publish or supersede a PDF.

Reuse verifies the complete retained graph and accepted payload, checks the
current requirements digest and policy, and returns copied mapping/font bytes.
It has no process/tool/catalog/environment input. Content edits and spacing-only
design edits therefore require **zero discovery, collection, refresh, download
or FontTools calls**. Different requirements block reuse pending explicit
plan/apply. Missing or corrupt captured files fail without substitution.

Every fallback and rule is retained, including ones unused by the current chapter.
The mapping and font filenames are relative and relocate together. Their byte
identities use ordinary SHA-256, consistent with `tyse/file/v1` and fontfind's
existing `fontfind-<digest>.ttf` naming. Existing adapter domain-prefixed identities
keep their prior meaning. No file pruning is implemented.

The qualified initial profile remains **static, single-face TrueType**. Structural
checks cover bounded SFNT tables, required normal-policy tables including GSUB
and GPOS, basic metrics and glyph extents; collection/CFF/variable/color/bitmap
inputs are rejected. This is a format/capability gate, not a full glyph parser,
shaping check or guarantee of coverage for future content. P11/P12 retain those
content and rendering responsibilities. Face/axis preparation requests,
FontTools, downloads and collection caching are not enabled in P10. Reports
claiming unrequested preparation are rejected.

Every discovered selection must be HIGH or MODERATE. LOW and unknown confidence
reject the candidate, even with exit zero. Explicit paths have no fabricated
confidence. The adapter preserves fontfind's chosen alternatives and the author's
ordered requirements; it introduces no numeric scoring or silent preference
changes. Authors reconsider a selection by editing requirements and planning again.

### 21.4 Explicit catalog refresh and qualification findings

`Refresh` is distinct from collection. The initial host refresh is explicitly
`macos`: it asks fontfind to write a new catalog inside an owned job, inspects it,
checks the report/count, and retains an immutable catalog snapshot. It never
overwrites the author's catalog or changes accepted fonts. A later plan can
explicitly select that snapshot. The application bridge's optional refresh
argument replaces exactly one matching configured provider for that plan;
missing or ambiguous selections fail. It does not silently rewrite saved settings.

Real macOS refresh succeeded and inspection reported **2,683 records**. This is
host-provider qualification, not acceptance of those fonts. The inventory remains
in disposable storage; checked-in evidence contains only its digest, count and
process summary. Two practical details were qualified:

- CLI/settings provider `macos` is reported as `macos-catalog` in fontfind's JSON.
  The adapter handles this wire distinction explicitly.
- The explicit tool environment needs `/usr/sbin` in PATH for `system_profiler`.
  The first probe omitted it and failed; the corrected disposable probe passed.

The real MODERATE-confidence control uses the family-prefix request `Gentium`,
as established in P7. Requesting an unavailable exact weight instead produces
no match; it is not a lower-confidence fallback. The test was corrected to exercise
an actual MODERATE selection. Fontfind's deliberate null match/actual fields also
require a separate strict wire decoder; adapter contract decoding remains unchanged.

### 21.5 Acceptance evidence and next work

[P10 qualification evidence](qualification/p10/README.md) records the full test
run, focused P10 checks, race tests, tool/source identities, font review reports
and refresh summary.

| Check | Result |
| --- | --- |
| Real initial plan and apply | Four roles (default, fallback, code rule, unused rule), two distinct static fonts; HIGH matches; planning does not activate fonts |
| Catalog/source changes between plan and apply | Disposable source fonts removed and catalog changed; application uses the exact candidate with no fontfind call |
| Persistent proof reuse | Chapter-2 → whole-book selection and content edit, catalog removed and configured fontfind executable absent; identical accepted identity and zero tool calls |
| Relocation | Only accepted mapping/fonts copied to a new directory; real TySE consumes them with a captured design and produces a PDF |
| Explicit re-evaluation | Real MODERATE result is reported before application; explicit-path collection has no confidence and requires no catalog; old accepted sets remain readable |
| Failure preservation | Controlled no-match, LOW, malformed/missing report, unsupported font, preparation/late collector failures, timeout/truncation, missing unused font and symlink/input tampering preserve prior acceptance |
| Drift and concurrency | Requirements changes, stale accepted-reference revision, wrong target, candidate/accepted corruption and cancellation/guard failure at commit are rejected |
| Strict boundaries | Duplicate/unknown JSON/YAML fields, aliases, extra documents, changed mapping selectors/order and malformed SFNT directories are rejected |
| Regression | Full adapter suite with P2–P6 Hugo, P8, P9 and P10 real-tool opt-ins passes; race tests, vet and CLI build pass |

The full regression run has no skipped tests. Focused checks additionally cover
the final report/format/commit guards. The tool context is unchanged: isolated
official Hugo 0.170.1, OINK 1.7.0, Go 1.27.4 and the qualified retained P7
fontfind/TySE binaries. P7's temporary-modfile qualification still applies to the
TySE executable; no sibling build repair is claimed. Installed Hugo 0.172.0
remains outside the version gate.

Before/after inventories confirm all **471 original site files** (including 33
Git metadata files), **1,303 cached theme files** and tool binaries are unchanged.
Mutable inputs, collections, catalog snapshots, projects and PDFs are disposable.
The relocation render is a P10 handoff control, not a new layout qualification
or an implementation of P11/P12.

**Next:** P11 can combine validated assembly, captured print design and accepted
font-set references into a portable prepared project. P13 should expose this
workflow with explicit policy/configuration, candidate review/application and
provider refresh commands. It must not bypass the P10 gates or rediscover fonts
during normal preparation/rendering.

## 22. P11 implementation record — 2026-12-09

### 22.1 Implemented boundary

**P11 is implemented for the chapter-2 profile.** `internal/preparation` now
produces a portable TySE version-1 project from a retained validated assembly,
captured print design and explicitly accepted font set. Preparation invokes no
Hugo, fontfind, catalog, download, FontTools or TySE process. The real consumer
is exercised separately in disposable qualification tests.

| Owner | Implemented responsibility |
| --- | --- |
| `assembly` | Shared retained-result schema and revalidation of normalized assembly bytes, original request/manifest, member DOM, hyperlinks and resource closure |
| `preparation` | Versioned transform, bounded HTML/CSS/scaffold admission, complete project/evidence inventory, immutable capture, regular-file materialization and independent relocated validation |
| `printdesign` | Portable capture verification by reconstructing the resolved design from its captured pinned definitions/assets; no original-path access |
| `fontset` | Accepted target/policy access and reusable verification of collected mapping/font bytes against the captured requirements and original report |
| `app.Preparer` | Validation/retention followed by atomic prepared-input/font selection for a registered pipeline request, with expected revision/request checks |
| `pipeline`, `workspace` | Existing P8 retained dependency records and current-state transitions; no new prepared-stage schema or namespace |

The former `app.Launch`, `app.Result` and `app.InventoryFile` types remain aliases
of the shared assembly schema. Their serialized shape is unchanged. Strict
contract decoding now delegates scalar wire types such as `time.Time` to their
own unmarshaler, while preserving duplicate/unknown/null-field checks. No new Go
dependency or renderer-library import was added.

The [preparation package guide](../internal/preparation/README.md) defines the
API and exact initial profile. P12 still owns supervised rendering and PDF
publication. P13 owns translating current saved settings into captured inputs,
desired-state freshness checks and author-facing commands; this phase does not
add a `prepare` command to the CLI.

### 22.2 Qualified transformation and binding

The transformation identity is **`oink-print-design-v1`**, under consumer profile
`tyse-pre-v1`. It recognizes exactly the current structural assembly stylesheet,
whose ordinary SHA-256 is
`2b84b47c2961840e283379bfec725a933b41efead81772a2a4f44c38dc18cc05`.
It removes only its single unqualified stylesheet-link token. All other HTML
bytes are preserved, including authored pre/code whitespace. Unknown linked CSS
or additional link qualifiers fail preparation; changing the integration sheet
requires deliberate transform qualification.

The captured print design's ordered content styles replace the structural sheet.
This carries the P7/P9 choice into production: the browser-oriented sheet contains
declarations outside the consumer profile, while print presentation is owned by
the explicitly selected reusable/derived design. The original HTML, stylesheet
and entire captured resource closure remain in inventoried evidence.

Before transformation, preparation rechecks the retained assembly's successful
process/result, launch, file inventory, manifest request/selection, normalized
member DOM and complete static-resource closure. It does not normalize the
members a second time. After transformation it rechecks the original member
sequence, authored numbers, titles, wrappers, ToC membership, IDs and internal
references. It also compares the portable derived HTML with the exact transform.
Neither page numbering nor a different ToC representation is introduced.

The original manifest stays byte-identical. Its original HTML/style URLs are
source provenance; the descriptor supplies the actual local document and ordered
print stylesheet paths. This distinction is explicit in the transform evidence.
No browser URL is fetched during preparation, validation or materialization.

Content CSS uses a deliberately bounded grammar: simple selectors/combinators,
font/color/spacing/article-break properties and markerless-list settings. Every
declaration is checked, including nonmatching rules. Unsupported properties,
values, at-rules, URL/function lookups, complex selectors and inline styles fail.
The design must establish `hyphens:none` on body, unwrapped `pre` where needed,
and a markerless generated ToC where needed. Scaffold admission currently covers
one page template and one main receiver, resolved P9 geometry and background
paint overrides. Broader content or scaffold capabilities need their own tests.

### 22.3 Portable project and validation

The bundle contains:

```text
project/
  tyse-project.json
  document.html
  manifest.json
  fonts.yaml
  fonts/fontfind-<sha256>.ttf
  design/                         complete captured P9 design
  evidence/preparation.json       generation, profile, transform, input references
  evidence/assembly/              original retained assembly and resource closure
  evidence/font-acceptance.json
  evidence/font-candidate/        plan, raw report and captured catalog bytes
```

The descriptor emits exactly `schema_version`, `generation`, `html`, ordered
`styles`, `manifest`, `fonts` and `files`. Every other file is inventoried with
size and ordinary byte SHA-256; the descriptor does not inventory itself. All
mapping targets survive, including unused rules and fallbacks. Captured design
inputs, including the scaffold and merged template stylesheet, are inventoried
inside the project and still passed explicitly through `--template` and
`--template-css`. The managed `stage.json` stays outside the consumer project.

`Build` accepts explicit captured references, including intentional historical
inputs. It checks publication/design identity and effective font requirements,
then verifies the mapping/report/policy/font bytes through P10's acceptance gates.
It neither discovers fonts nor selects a new accepted font set.

`Retain` stores the complete project without selecting it. `Open` checks the
retained dependency graph and compares portable evidence with those actual source
records. `app.Preparer` selects fonts and prepared input together only after these
checks, using P8's expected revision/request guard. Failed validation, cancellation
or a superseded completion preserves the previous prepared project/PDF. It does
not publish a PDF or change the publication's P10 accepted-font registry.

`Materialize` creates regular private files in an empty destination and writes
the descriptor last. It returns concrete input arguments only after completion.
It never overwrites an existing destination; a failed write may leave unselected
job files. PDF outputs must be outside the retained input tree.

`Load` validates a relocated bundle independently of the original workspace. It
rechecks the descriptor and file inventory, original assembly closure, exact
transformation, captured design reconstructed from its pins, ordered styles,
collection outcome, accepted review and complete mapping/font closure. Historical
source/catalog/tool paths remain evidence and are not opened. Missing, tampered,
extra or inconsistent producer files fail; no repair or substitution is attempted.
These checks establish internal consistency and profile admission, not producer
authentication or a new act of font acceptance.

Descriptor bounds are 1 MiB, 4096 files, 64 MiB per file and 512 MiB total, matching
TySE v1. The current materialized reader further limits individual files to 32 MiB,
consistent with existing resource/font capture. Each file's size/digest is checked
before it is retained, so understated sizes cannot bypass the aggregate bound.
All symlink components are rejected, even when their target remains inside the
project. Capture alone never grants rendering support to an image or table.

### 22.4 Actual consumer findings and profile refinement

The main positive tests start with Markdown in a disposable copy of `tyse-docs`
and run the real P5 Hugo assembly workflow. Fontfind plans and applies controlled
saved-catalog selections for both design names before preparation. These are
separate publication/design acceptances; later preparation reuses them.

| Prepared case | Outcome |
| --- | --- |
| Original chapter 2, `book-a5` | Real consumer accepts descriptor; qpdf passes; 2 pages; 25 inventoried files |
| Original chapter 2, `my-book` | Real consumer accepts descriptor; qpdf passes; 2 pages; 28 inventoried files, with base/derived style order preserved |
| Chapter 2 plus a disposable control member | Real consumer accepts descriptor; qpdf passes; 3 pages; 25 inventoried files; authored numbers 2 and 9, navigation order, two-entry ToC, duplicate local heading names and rewritten cross-member reference retained |
| Each bundle relocated after source/workspace deletion | Independent validation and rendering succeed; each PDF is byte-identical to its first render |
| Preparation tool calls | Zero; only qualification tests invoke TySE/qpdf |

Before the relocation renders, the test deletes its copied site/theme/integration
package, design definitions, source fonts, saved catalog, caches and adapter
workspace. The complete portable bundle and the explicitly supplied executables
remain. This verifies runtime independence from the historical paths in evidence.
PDF structure/page counts and exact relocation equality are checked; P7/P9's
visual-layout qualifications are not broadened into a general layout guarantee.

**An additional authored-list control exposed a consumer limitation.** The
retained qualified P7 TySE executable fails with
`pagination incomplete at span 3: outcome 2` when the added control member contains
an ordinary visible-marker unordered list. Disposable reductions showed:

| Reduction of the failing two-member project | Result |
| --- | --- |
| Remove only the authored list | Success, 3 pages |
| Remove the control's preformatted block | Same span-3 failure |
| Remove the generated ToC | Failure at span 2 |
| Keep only the control member | Failure at span 2 |

This is not evidence that preparation should flatten lists or change authored
content. The initial producer profile now rejects authored lists and visible
list-style declarations with a diagnostic. The generated markerless ToC remains
unchanged and is qualified with multiple entries. The original assembly still
retains the rejected list. A focused future consumer investigation should use
the retained reproducer before expanding admission; these probes do not locate
the root cause in a particular sibling implementation or claim that all current
list code is broken. No sibling code or binary was changed to conceal the result.

### 22.5 Verification and next phase

[P11 qualification evidence](qualification/p11/README.md) retains commands,
outcomes, source/tool identities, descriptors, manifests, prepared HTML, font
mappings, render summaries and the reduced list-failure probes. Font binaries,
raw host catalog inventory and PDFs remain in disposable storage.

Deterministic tests cover exact closure, unused font retention, source-independent
load, changed numbering/preformatted text/manifest, mapping escapes, missing
resources/fonts, reordered styles, extra files, late collection failure, corrupt
invocation evidence, unqualified HTML/CSS and symlinks. Captured-design tests
reconstruct pinned inheritance after source deletion and reject inconsistent
assets, requirements or stylesheet order even when outer inventories are updated.
State tests cover failure preserving the existing project/PDF and an older
completion being unable to replace a newer request's prepared selection.

The full adapter regression suite with P2–P6, P8, P9, P10 and P11 real-tool opt-ins
passes without skips. Final focused P11/P9 checks include the strengthened portable
validation. Race tests, vet and CLI build pass. The qualified tools remain official
Hugo 0.170.1, OINK 1.7.0, Go 1.27.4 and the retained P7 fontfind/TySE executables;
P7's temporary-modfile qualification still applies. Installed Hugo 0.172.0 remains
outside the version gate.

Before/after inventories confirm all 471 original site files (including 33 Git
metadata files), 1,303 cached OINK files and checked tool binaries are unchanged.
All mutable test inputs and outputs are disposable. No Git operation or sibling
module/configuration change was performed.

**Next:** P12 can consume the retained project and its concrete relocated template
binding, run TySE into a separate candidate PDF, validate complete output and
publish only a current successful result. Prepared-input admission cannot promise
that arbitrary text will fit or paginate: render failure must continue to preserve
the last successful PDF with truthful status. The broader list profile remains
an explicit qualification follow-up; it is not silently enabled by this milestone.


## 23. P12 implementation record — 2026-12-09

P12 implements one-shot rendering from a retained P11 project, structural PDF
validation and guarded publication. The actual chapter/base, chapter/derived and
two-member control run through the production renderer/publication API. Hugo,
OINK, TySE and fontfind remain external tools; their original sources and binaries
are unchanged. CLI orchestration and browser preview remain P13 and P14.

### 23.1 Module boundaries and runtime dependency

| Owner | Implemented responsibility |
| --- | --- |
| `internal/render` | Revalidate/materialize a P11 project; construct fixed TySE arguments; capture invocation identities; supervise the process; capture and structurally validate PDF bytes; retain/read PDF provenance without selecting current output |
| `internal/app.Renderer` | Select a running attempt, retain terminal outcomes, atomically select successful PDFs only for the current request/revision, expose separate latest-attempt/displayed-PDF status, recover abandoned attempts |
| `internal/workspace` | Per-job OS lease, in addition to the existing owned job directories, immutable artifact writes and atomic current-reference updates |
| `internal/project` | Optional `pipeline.tools.qpdf` settings, using the existing tool timeout/environment model; validator configuration participates in the pipeline identity |
| `internal/pipeline` | Existing P8 record and dependency contracts; no incompatible stage-schema migration |
| `internal/testfixture` | Shared disposable retained assembly/design/font fixture used by P11/P12 tests; no runtime rendering dependency |

**Validator choice:** qpdf, qualified at **12.4.3**. The production
`qpdf-structural-v1` policy runs `--check` followed by `--show-npages` on the same
captured bytes. Each must finish with exit zero, complete cleanup and bounded
logs. Warning/recovery exit 3 is rejected. The page count must be numeric and
positive; the production validator does not assume the chapter always has two
pages. A PDF signature and final EOF marker are preliminary checks only.

qpdf's own installed help states that it checks syntax/structure, not actual page
content or semantic correctness. The adapter therefore makes no visual, glyph
coverage, accessibility or arbitrary-content pagination claim. There is no
prefix-only fallback if the validator is missing or fails. The shared bounded
resource reader currently limits a candidate PDF to **32 MiB**.

Existing assembly/font settings need no qpdf entry. A render call requires a
resolved absolute validator executable and explicitly captured environment, just
as it requires a concrete TySE tool. Default budgets are two minutes for TySE and
30 seconds per validator call; configured positive budgets override them. P13
will connect saved settings and executable lookup to the author-facing workflow.
See [the rendering API and policy](../internal/render/README.md).

### 23.2 Capture, supervision and validation

The renderer accepts the selected retained prepared-project reference for a
registered request. It reopens P11's full captured input graph, allocates a fresh
owned TySE job and materializes private regular copies of the portable project.
The candidate PDF lives in `candidate/document.pdf`, outside `project/`; neither
user-supplied output paths nor arbitrary extra rendering arguments are accepted.
The immutable retained input directories are never render destinations.

The retained launch record binds request, prepared project, project generation,
assembly, resolved design and accepted fonts, plus descriptor SHA-256, TySE and
qpdf executable hashes, concrete argument order, working directory, environment
identities and time budgets. No environment values are serialized. Tool hashes
are checked before/after invocation. Captured executable identity does not claim
to capture the entire OS, interpreter or dynamic-library environment.

A running attempt is retained and selected before TySE starts. The existing
process supervisor applies timeouts, bounded stdout/stderr and process-group
cleanup. Exit zero alone is insufficient: launch, cleanup and log capture must
also be complete. TySE's human-readable completion message is never parsed.

The candidate is captured only after orderly renderer completion. Its exact bytes
are copied into `validation/document.pdf` for qpdf, then rechecked for mutation.
The prepared job copies are verified before launch and after rendering/validation.
Changing live author font/design files cannot change the render inputs; changing
the materialized copies rejects the result. PDF evidence retains the byte digest,
size, positive page count and supervised validator invocations. `render.ReadPDF`
checks the retained byte/evidence/project relationship without invoking tools.

Raw logs, process launch errors and detailed validation/publication failures stay
in private inventoried attempt files; public attempt diagnostics are sanitized.
The inherited P11 admission profile remains in force: unwrapped `pre`, generated
markerless ToC and no authored lists. P12 does not broaden renderer qualification.

### 23.3 Publication and restart behavior

A complete terminal attempt and any validated PDF are retained first. One existing
pipeline-state compare-and-swap then selects both attempt and PDF. Readers see
one complete old or new selection. The prepared input, latest attempt and displayed
PDF may intentionally refer to different generations.

- Rendering, validation or publication failure leaves the prior PDF bytes and
  reference intact. Prepared B remains selected/available if rendering B fails
  while PDF A is displayed. Before any successful render there is no current PDF.
- Cancellation stops external work, but short terminal-evidence/status writes use
  a detached context so cancellation does not erase its outcome. Those writes
  remain guarded by the registered request and state revision.
- A stale success or late failure cannot replace a newer request's output/status,
  including a newer failed request, away-and-back selections, and overlapping
  attempts for the same request. Successful candidates may remain retained and
  unselected; `RenderResult.Published` and the committed reference distinguish them.
- If PDF retention/publication fails while storage remains usable, the current
  attempt records failure. If storage prevents even that status write, the API
  returns the failure and leaves the old committed selection intact. It does not
  claim that an unwritten status is durable.
- `Renderer.Recover` can later mark a still-running record as interrupted. A job
  lease held for the complete attempt prevents recovery of an active adapter
  owner. After owner exit, recovery preserves the previous PDF and never adopts
  any orphan candidate or claims that an orphan process was cleaned up.

Recovery is an explicit startup operation for P13/P14, not a new daemon or watcher.
The storage guarantee remains atomic visibility, not directory-entry durability
through power loss. P13 still owns desired-settings freshness and choosing the
intended prepared project before registering/starting work.

### 23.4 Disposable-fixture findings and acceptance

The real P12 test begins with copied site Markdown and OINK content, runs the
unchanged qualified Hugo assembly path, captures base/derived designs, explicitly
plans/applies fonts, prepares each project, then invokes TySE and qpdf through
`app.Renderer`:

| Case | Page count | Publication result |
| --- | --- | --- |
| Chapter 2 / `book-a5` | 2 | Published; byte-identical to the direct qualified render |
| Chapter 2 / `my-book` | 2 | Published; byte-identical to the direct qualified render |
| Two-member control / `book-a5` | 3 | Published; authored numbering/order preserved |
| Chapter 2 / deliberately tiny receiving frame | No published PDF | Actual TySE failure (`pagination incomplete at span 1: outcome 2`); valid prepared B retained, prior PDF A unchanged and status reports failure |

The existing source-removal/relocation checks also run: the successful PDFs remain
byte-identical after all disposable source/workspace paths are removed. Production
publication is checked before source removal; the relocation replay is an
independent consumer check. No new font discovery occurs during preparation or
rendering.

Deterministic controls cover early/later-page process failure, timeout,
cancellation, launch failure, incomplete cleanup, output truncation, missing PDF,
symlink output, malformed/truncated PDF, warning/invalid validator result,
zero/non-numeric page count, mutated job inputs/validation bytes, changed tool
executables, retained-provenance mismatches and PDF-storage failure. Real process
controls exercise launch failure, timeout and cancellation at the rendering
boundary. Real qpdf controls accept a valid one-page PDF and reject malformed,
truncated and zero-page documents.

Controlled overlapping renders exercise old success/late failure against newer
success/failure, including A→B→A selection and same-request competition. Recovery
refuses an active lease, records an abandoned attempt, and never publishes its
candidate. Reopening the workspace preserves complete committed state. Failure
before the first PDF fabricates no output; failures after success preserve its
bytes and truthful status. Existing workspace atomic-write tests remain the
reference-commit failure boundary.

The full regression suite with every available real-tool opt-in passes with
**zero skipped tests**. Final focused P12/settings/redaction checks, race tests,
vet and CLI build pass. The final overlap checks inspect retained older success
as well as failure, rather than relying solely on a rejected state update.

Before/after inventories verify all **471 original site files** (including its
33 Git metadata files), **1,303 cached OINK files**, installed/qualified Hugo and
retained TySE/fontfind binaries are unchanged. The qpdf executable digest matches
all recorded publication invocations. The tools remain the qualified Go 1.27.4,
Hugo 0.170.1, OINK 1.7.0 and retained P7 downstream binaries, plus qpdf 12.4.3.
No Git operation or sibling/site configuration edit was performed.

Validation results and tool/source inventories are recorded in
[qualification/p12](qualification/p12/README.md).

**Next:** P13 can connect the author-facing CLI to design/font/preparation/render
operations, desired-state request registration, status and recovery. No preview
server, watcher or automatic font reevaluation was introduced by P12.


## 24. P13 implementation record — 2026-12-09

P13 exposes the full author workflow through the existing **urfave/cli v3.14.0**
executable. The compiled CLI is exercised from an unrelated working directory,
starting with copied Markdown, a pinned design definition and saved font catalog,
and ending with published chapter PDFs. It preserves the P6 assembly-only commands
and P12 publication policy. Browser preview remains P14.

### 24.1 Final command grammar and author behavior

[PIPELINE-CLI.md](PIPELINE-CLI.md) is the user-facing walkthrough and result/exit
contract. The additive commands are:

| Command | Behavior |
| --- | --- |
| `configure design NAME --file FILE` | Validate a local definition/base/asset chain and explicitly save its current definition pin |
| `configure publication NAME --print-design DESIGN` | Bind the publication to a registered base or derived design |
| `configure tool tyse\|fontfind\|qpdf` | Save executable, per-tool timeout and explicit environment overrides |
| `configure fonts --catalog PROVIDER=PATH` | Replace saved catalog sources; `--clear-catalogs` supports explicit-path requirements |
| `design inspect [NAME]` | Resolve the named or active design and show inheritance, geometry, ordered styles and effective requirements |
| `fonts plan [--refresh-catalog PROVIDER]` | Reevaluate discovery into a retained candidate; optional explicit provider refresh |
| `fonts plan show ID` | Read the retained review and changes from the accepted set |
| `fonts apply ID` | Accept exactly that reviewed candidate after current target/requirements/policy checks |
| `prepare` | Recheck the applied Hugo plan and sources, then prepare the current validated assembly with accepted fonts |
| `build` | Check prerequisites, assemble with the applied plan, prepare, render, validate and publish |
| `status` | Read desired settings and retained assembly/font/preparation/operation/render/PDF state without launching tools |
| `recover` | Recover abandoned pipeline/render work without adopting leftover candidates or interrupting a live owner |

Initial design registration creates the optional pipeline extension with executable
names `tyse`, `fontfind`, `qpdf` and the already-agreed `high-or-moderate-v1` policy.
It neither discovers nor accepts fonts. HIGH/MODERATE discovery results still
require explicit application, LOW remains rejected and explicit paths have no
invented confidence score. Catalog refresh remains an explicit part of font
planning; ordinary builds never refresh or rediscover.

`prepare` deliberately consumes an existing validated assembly and rejects stale
source/plan evidence. `build` makes a fresh assembly itself. Neither command
silently creates/applies a Hugo overlay, repairs a design pin, substitutes missing
font bytes or accepts a new font candidate. A print-only design/tool edit does not
require reapplying an otherwise compatible Hugo plan. Switching publication/design
font targets requires that target's explicit accepted set.

### 24.2 Module boundaries and guarded orchestration

| Owner | P13 responsibility |
| --- | --- |
| `internal/cli` | Command grammar, typed setting edits, safe text/JSON results, separate downstream process summaries, action-oriented prerequisite diagnostics |
| `internal/app.Workflow` | Register one request, persist its operation outcome, coordinate existing assembly/design/font/preparation/render services and preserve accepted fonts |
| `internal/app.Stages` | Add an optional selected operation receipt and guarded positive state transitions, using the existing atomic state-reference replacement |
| `internal/plan.Current` | Recheck the live inspection acquired by `WithCurrent` without launching Hugo again, under workspace/settings locks |
| `internal/process.Lookup` | Resolve executables using explicit absolute paths or absolute entries in the captured PATH |
| `internal/project` | Typed tool edits using existing pipeline settings and environment rules |
| `internal/workspace` | Owned `pipeline` jobs/leases and immutable `pipeline-operations` records |

The workflow captures desired settings/environment, applied plan observation,
source digest, resolved design and accepted font selection. Positive preparation
selection, render registration and PDF publication use a guard under the same
workspace-then-settings lock order as Hugo/font application. It rechecks settings,
plan/config/tool/package observation, source bytes, latest assembly/request,
resolved design pins and accepted font reference. Changes reject selection while
retained captured inputs remain untouched.

Two orchestration details were tightened during acceptance:

1. A settings byte hash alone cannot detect an author selecting away and back to
   the same values. The workflow also captures file identity/modification time;
   CLI saves use atomic replacement. The executable control restores identical
   final settings bytes during rendering and still rejects the old publication.
2. A finishing workflow must use the last state revision it selected itself.
   Reading and borrowing a newer revision could overwrite another attempt's
   status. Terminal operation receipts retain the original optimistic-concurrency
   boundary, including same-request competition inherited from P12.

The checks remain conservative before/after observations and cooperative locks,
not an atomic source-tree snapshot. Arbitrary external editors do not participate
in the settings lock. No watcher or implicit rebuild scheduler was added.

### 24.3 Failure/status contract and recovery

A workflow operation is registered before prerequisite checking. Consequently,
a missing plan/font/tool or failed assembly/preparation records failure even before
TySE has a render attempt. The previous PDF and valid prepared input remain
selected. This closes the user-facing pre-render status gap left by P12's
lower-level API.

`PipelineState.operation` is an additive pointer to an immutable operation receipt
with request/recipe, command, phase/status, settings revision, job lease and stage
references. Existing P8–P12 artifacts keep their interpretation; older strict
readers reject unknown state fields rather than silently misreading them.

The existing JSON envelope remains schema version 1. `hugo_processes` retains its
meaning; `tool_processes` adds downstream executable/process summaries without raw
logs or environment values. Text and JSON use the same stage identities. Child
failure, timeout and cancellation retain exit codes **4**, **124** and **130** and
the actual child process summary. Missing/stale prerequisites use **3**;
preparation/assembly/PDF validation failure uses **5**. Existing P6 argument,
generic and I/O exit distinctions remain intact.

Status separates desired design, accepted fonts for that target, selected prepared
input, latest operation/render attempt and displayed PDF provenance.
`matches_last_request` compares desired recipe to the registered request;
`pdf_matches_latest` describes the renderer's committed request/attempt relation.
Neither is an assertion about unobserved external edits: status continues to say
`external_freshness: not-rechecked`. If a crash prevented final operation-receipt
retention, `operation_status` derives a terminal render result from the authoritative
attempt/PDF selection rather than reporting a completed publication as running.

A whole-workflow job lease complements P12's renderer lease. Explicit `recover`
refuses an active owner, marks abandoned pre-render work interrupted and invokes
P12 recovery for abandoned rendering. It does not publish an orphan PDF. A PDF
already atomically published remains authoritative if a later advisory operation
receipt was not written. P14 can build on these records and recovery APIs.

### 24.4 Executable acceptance and findings

`TestRealPDFCLIMilestone` is the repeatable compiled-executable entry point. Its
opt-in variables and commands are documented in
[qualification/p13](qualification/p13/README.md). It starts without an accepted
font registry or exported prepared bundle, configures the author workflow through
CLI commands, and retains reviewable PDFs plus machine-readable evidence in an
explicit new disposable output directory.

The accepted workflow covers base and named derived designs, exact candidate
review/application, separate assembly/preparation, complete builds and a content
edit/rebuild. The rebuilt chapter retains the **same accepted-font reference**
even after its original font files and saved catalog are removed and fontfind is
configured to an unavailable executable. Its PDF changes with the source text.
A new derived target requires its own explicit font application.

The negative controls verify missing/stale Hugo plans, absent accepted fonts,
stale assemblies, unavailable fontfind/qpdf, changed design pins, changed effective
font requirements, unsupported authored lists, renderer exit 17, per-tool timeout,
SIGINT cancellation, source edits during rendering and settings away/back changes.
Every failed build keeps the last successful PDF and reports failure instead of
claiming that PDF is the latest output. Explicit recovery and consistent text/JSON
stage identities are checked. Known private process-environment values never
appear in stdout or stderr.

**Ordinary website preservation:** all **145** baseline output files match the
website produced alongside the assembly overlay. The original site and cached
OINK theme are read only and copied for each test. Tool/source-font byte digests
and source inventories are retained with the evidence. No original site
configuration, Hugo code, sibling source or Git state was changed.

**Validation:** the full Go regression suite passed with every real-tool opt-in
enabled and zero skipped tests, including the existing assembly-only CLI workflow.
After the final settings-away/back guard and status refinements, the focused
compiled-CLI acceptance, deterministic race suite, `go vet ./...` and CLI build
all passed. The base, edited-source rebuild and named derived design each produced
a structurally valid **two-page PDF**, checked by qpdf 12.4.3. Final inventories
confirm **471 original site files** (including 33 Git metadata files) and **1,303
cached theme files** unchanged; original tool and source-font digests also match.
Commands, results, PDF digests and launch/validation provenance are retained in
[qualification/p13](qualification/p13/README.md).

The P11/P12 rendering/validation boundaries remain unchanged: `pre` is unwrapped,
generated markerless ToC is supported, authored lists remain excluded, accepted
fonts must meet the existing static-font profile and qpdf performs structural
validation with positive page count. This milestone does not claim general CSS,
glyph coverage, pagination or visual correctness.

**Next:** P14 can serve immutable published PDFs and truthful status, using the
selected records and explicit recovery boundary. Font discovery, typesetting and
Hugo watching must not become side effects of opening the preview server.

## 25. P14 implementation record — 2026-12-10

P14 adds `tyse-hugo serve` to the existing urfave/cli v3 executable. It serves a
browser wrapper, immutable committed PDFs and public build status from an
existing owned workspace. No Hugo/source watcher, build scheduler, discovery,
implicit recovery, browser launcher or new dependency is introduced. Usage is
in [PIPELINE-CLI.md](PIPELINE-CLI.md#browser-preview); repeatable checks and results
are in [qualification/p14](qualification/p14/README.md).

**Qualification status:** implementation and automated HTTP/SSE/CLI acceptance
passed. Browser wrapper updates/failure/reconnect behavior were observed, but
native PDF pixels were not verified. P14's visual smoke gate and the complete
PDF14 criterion therefore remain open; the browser-preview milestone is not
marked fully qualified.

### 25.1 Module boundaries and CLI

| Owner | P14 responsibility |
| --- | --- |
| `internal/preview.Source` | Read committed state and validated PDF provenance; project safe public status; admit only current or historical committed PDF IDs |
| `internal/preview.Server` | Loopback HTTP, embedded wrapper/assets, immutable ranges/ETags, state observation, bounded SSE delivery and shutdown |
| `internal/app.Stages` | Atomically preserve previous committed PDF IDs when publishing a replacement |
| `internal/app.RenderStatus` | Share the authoritative terminal-operation fallback with CLI and preview |
| `internal/cli` | `serve` arguments, existing owned-workspace resolution, stderr startup URL, final text/JSON result and signal cancellation |

`serve` defaults to `127.0.0.1:1314`; `--listen 127.0.0.1:0` chooses an available
port. Literal IPv6 loopback is supported. `--poll-interval` defaults to 500 ms,
with an allowed range of 50 ms–1 minute. The server stays attached to the workspace
selected at startup; changing `workDir` requires a restart. Starting preview
never creates or adopts a workspace. The ready URL goes to stderr; stdout retains
one final versioned result on shutdown. Ctrl-C/SIGTERM follows the existing exit
130 cancellation contract, closes streams/listener and leaves independent builds
alone.

Only GET/HEAD routes exist: `/preview`, its embedded JS/CSS, `/status`, `/events`
and `/pdfs/ID/document.pdf`. There is no arbitrary file server or mutable
latest-PDF endpoint. Literal loopback binding, exact Host/Origin checks and no
CORS prevent unrelated web origins from reading the workspace. The wrapper has
no remote assets. Public JSON contains status and stage IDs, without settings,
filesystem paths, environment values or raw process logs. It is not isolation
from other processes running under the same local account.

### 25.2 Durable eligibility and immutable range requests

A successful retained candidate is not necessarily published: P12 can reject its
selection as stale after rendering. Serving every artifact in `pdfs/` would expose
such candidates. Conversely, an in-memory list of observed PDF IDs would lose old
viewer URLs after a server restart.

P14 therefore adds optional `previous_pdfs` to the atomically selected pipeline
state. On replacement, the old selected PDF enters that list in the same commit
that selects the new PDF. Failed/superseded attempts cannot add entries. Current
and previous IDs remain distinct and unique; previous candidate files are not
scanned or inferred to be publications. Existing state without the new field
retains its current PDF's eligibility. Pre-P14 replaced artifacts are not
retroactively admitted, and strict old readers reject the additive state field.

Each HTTP PDF request checks this committed eligibility, verifies managed hashes
and P12's PDF/evidence binding, and serves independent captured bytes through
`http.ServeContent`. Range/HEAD/ETag requests remain bound to the exact ID even
while a newer PDF is published. Historical tampering or symlinks are rejected;
requests cannot address templates, font files, settings, job output or logs.

The initial implementation reads/verifies bytes in memory per request. It is
qualified for the chapter fixture, not large-document throughput. No PDF expiry
or garbage collection is added; future retention must preserve active viewer URL
lifetimes. This is an explicit implementation refinement to the earlier preview
design's illustrative mutable `/document.pdf?v=...` route.

### 25.3 Observation, wrapper behavior and recovery

The server polls only the atomic pipeline reference. An unchanged reference
avoids repeated input-graph reads; a changed reference loads a complete snapshot.
It acquires no workspace write lock and runs no tools. The P13 operation receipt
and P12 terminal-render fallback distinguish prerequisite failure, running,
prepared, published, cancelled, timed-out and interrupted work. Status describes
retained observations and explicitly reports `external_freshness: not-rechecked`;
it is not a claim about live source freshness or an abandoned process's liveness.
Recovery remains the explicit `recover` command.

SSE sends a complete `state` snapshot immediately to each subscriber, including
reconnection with an obsolete `Last-Event-ID`. Event IDs hash public snapshot
bytes; replaying every intermediate state is unnecessary. Each client's mailbox
holds only the latest snapshot. Heartbeats, write deadlines, request cancellation
and bounded shutdown keep slow/disconnected clients out of the build path.
Notification failure never changes a committed PDF.

The wrapper uses the browser's native viewer in an iframe and offers **Open PDF**.
Only a different eligible PDF ID navigates the iframe. Failure updates the status
to “The latest build failed. Showing the previous successful PDF.” without
changing the URL. No-PDF failure keeps the viewer empty. Manual refresh and
reconnection reconstruct latest status and last success. Lost connections show
an explicit potentially-out-of-date warning; unreadable retained state reports
unavailable status while leaving the last observed viewer in place. Browser
zoom/scroll retention across replacements is outside this phase.

### 25.4 Qualification and remaining visual gate

The full regression suite passed with every existing real-tool opt-in and P14's
separate-process preview control enabled, with zero skipped tests. The final
race suite (deterministic tests), `go vet ./...` and CLI build passed. Focused
HTTP tests cover initial failure, success/failure/replacement, old and new ranges,
HEAD/ETags/416 responses, reconnect/restart, slow-client mailboxes, unavailable
state, loopback/origin/method restrictions, candidate/path/symlink/corruption
rejection and shutdown. A CLI lifecycle test confirms preview launches no tools
and leaves its workspace byte-for-byte unchanged.

`TestRealPDFCLIMilestone` now optionally starts `serve` as a separate executable
and compares HTTP observations with real build/prepare results. Base,
source-edited rebuild and named derived design produced three validated two-page
PDFs. Failure and stale-input controls preserved the selected output. The accepted
font reference was reused without discovery inputs. All **145** ordinary website
files matched the baseline. Final inventories verify **471 original site files**
(including 33 Git metadata files) and **1,303 cached OINK files**, as well as
qualified tool/source-font bytes, unchanged. No Git operation or sibling/Hugo
source edit was performed.

On the macOS host, the Codex in-app browser showed the actual wrapper connected
to the disposable server. A separate real `build` changed the status to published
and changed the iframe/direct-link PDF ID; a controlled renderer exit 17 restored
the failure message with the same last-success ID. Refresh/page reload preserved
the result. Server stop showed the disconnected warning, and restart on the same
port reconnected with failure status and the same PDF ID. These are observed UI
results, in addition to the automated HTTP evidence.

**Open gate:** the in-app browser displayed a blank dark PDF area, both embedded
and at the direct PDF URL, despite successful verified PDF HTTP delivery. It is
not a qualified native PDF viewer for this run. A minimal Python HTTP server
without preview response headers also produced a blank in-app PDF display.
Firefox automation returned
inconsistent window/accessibility/screenshot state and did not provide reliable
PDF display evidence; Safari computer use was not approved. Neither browser is
claimed as visually tested. A supported desktop-browser smoke test must still
confirm actual chapter pixels, live replacement and old-PDF preservation on
failure. The retained disposable fixture and repeatable commands make that final
check concrete. No PDF.js dependency or browser setting change was introduced to
bypass this qualification gap.

P7/P11's rendering profile remains unchanged: unwrapped `pre`, generated markerless
ToC and authored-list exclusion. This phase makes no new content/layout/glyph
coverage claim. Once native display is qualified, PDF14 can close; watching Hugo
output and scheduling automatic builds remain a separate future milestone.
