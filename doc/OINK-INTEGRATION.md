# OINK integration: publications, selection, and print assembly

**Status:** Working design discussion; not an implementation specification.

**Initial findings:** 2026-12-03.

**Latest review:** 2026-12-07 — [pipeline readiness and design
decisions](#16-pipeline-readiness-review-2026-12-07).

**Companion document:** [Integrating Hugo with TySE](tyse-hugo-integration.md).

This document records findings from the OINK example site and develops the
publication and content-selection design for the Hugo–TySE integration. It
should evolve as decisions are made. Observed behavior in source code,
proposals, and unresolved questions are distinguished below.

The current work is design only. No application code or configuration in the
`tyse-docs` site is to be changed as part of this phase.

**Current direction:** the first milestone, consistently compiling selected
content into validated HTML, a selection manifest, and resources, is implemented
through P6; see [the implementation plan](OINK-INTEGR-PLAN.md). TySE and fontfind
now have runnable CLIs, and TySE accepts a prepared publication directory. The
next proposed milestone connects assembly, font collection/pinning, a captured
page scaffold, PDF rendering, and preview. Section 16 records the remaining
compatibility gaps and four decisions for discussion. The shared file-digest
convention in Decision 1, font reuse with explicit re-evaluation in Decision 2,
the base/derived print-design model in Decision 3, and the PDF publication policy
in Decision 4 are agreed. Implementation is pending and the remaining proposals
await discussion.
Earlier command/configuration sketches remain design history;
the implementation plan records their qualified realizations. Output listening
follows a working one-shot PDF path.

## 1. Objectives and constraints

Authors maintain one set of Markdown sources for the website and printed
documents. They should be able to define a publication, assemble its content in
an output directory, and render it to PDF. A particular build may include the
complete publication or only selected material for proofreading or printing.

The integration must:

- Use Hugo's content processing, including front matter, shortcodes, render
  hooks, translations, and resource handling.
- Integrate through Hugo configuration, templates, output formats, and separate
  processes, without modifying Hugo itself.
- Keep typography, physical page layout, pagination, painting, and PDF generation
  in TySE and its supporting modules.
- Support articles, documentation trees, books, and eventually explicitly
  assembled collections that cross website sections.
- Keep temporary proof selections separate from the authored content and from
  the definition of the complete publication.
- Preserve enough source identity to explain which Markdown contributed to an
  output and to associate diagnostics with that source.
- Understand existing Hugo configuration and support deliberate changes to the
  site's effective configuration for the current proof/print setup.
- Store publication and proof selections in adapter-owned configuration and
  distinguish saved settings from settings actually applied to a Hugo build.

Page-range extraction from a complete layout is deferred to a possible distant
future. It is outside the current model, CLI scope, and validation plan.

OINK is the first concrete integration target. The publication model and the
HTML/CSS interface to TySE should remain usable with other Hugo themes and,
eventually, other content producers.

## 2. Inspection baseline

The example site is at:

```text
/Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs
```

The findings below come from reading its configuration, representative content,
and the locally cached OINK module source. No Hugo build, browser inspection, or
TySE rendering was performed for this investigation. Template presence and
source logic are evidence of the intended mechanisms, not end-to-end validation
of their generated output.

| Item | Observed value |
| --- | --- |
| Theme dependency | `github.com/pgsty/oink v1.7.0` in the site's `go.mod` |
| Go module directive | `go 1.27.4`; this is not a measurement of the installed Go toolchain |
| Installed Hugo | `v0.170.1+withdeploy`, Darwin ARM64 |
| Active language | English; Chinese and French are declared but disabled |
| Home outputs | `HTML`, `RSS`, `markdown`, `LLMS` |
| Regular-page outputs | `HTML`, `markdown` |
| Section outputs | `HTML`, `RSS`, `print`, `markdown` |
| Book-root front matter | Declares `HTML`, `print`, `markdown` |

The current configuration is the authority for this inspection; starter README
examples do not necessarily describe the site's current language settings.

### 2.1 Content structure

The three principal reading modes have different assembly needs:

| Content | Current structure | Implication for publication assembly |
| --- | --- | --- |
| Blog | Posts under subgroups such as `post` and `design`, with dates | A collection needs an explicit ordering policy, such as chronological or editorial order |
| Documentation | Nested sections with their own `_index.md` introductions and regular pages | Assembly must distinguish section introductions, structural grouping, and leaf content |
| Book | A root introduction and four sequential chapters | Provides a small, concrete first publication |

There is also a separate `content/release/` section. Publication membership
should be explicit enough that selecting the book cannot accidentally include
unrelated content elsewhere in the site.

The current English book is:

| Source relative to the site | Title | Weight | Chapter number |
| --- | --- | --- | --- |
| `content/book/_index.md` | Using OINK Starter | — | — |
| `content/book/01-preview.md` | Preview the Site | 10 | 1 |
| `content/book/02-structure.md` | Understand the Structure | 20 | 2 |
| `content/book/03-customize.md` | Make It Yours | 30 | 3 |
| `content/book/04-deploy.md` | Publish the Site | 40 | 4 |

The root supplies `type: book` through a cascade. The chapters carry
`book_kind: chapter`, `book_number`, and `weight`. The root body includes prose
and a `book-toc` shortcode, so it is authored content as well as a structural
container.

### 2.2 Existing OINK print machinery

OINK already defines a `print` output format with media type `text/html`,
`baseName: index`, `path: _print`, and `permalinkable: false`. Its definition
deliberately leaves `isHTML` unset/false. This differs from the illustrative
`tyse` format in the general integration proposal. The classification and actual
output paths must be tested before choosing the adapter's output definition.

The inspected theme contains these mechanisms:

- Book print templates assemble a sequence obtained through `book/pages.html`.
  That partial derives a reading sequence from the sidebar/navigation model,
  restricts it to the relevant section, and ensures the section root is present.
- The navigation sequence is a preorder traversal. It can use an explicit
  documentation navigation tree when available; it is not simply a global sort
  of descendant regular pages by weight.
- Book assembly filters descendants marked `no_print: true`, while retaining
  the assembly root. This is a persistent exclusion mechanism, not a general
  per-build chapter selection interface.
- Generic section printing recursively handles children and section content;
  group-only sections can contribute their children without an empty page.
- Print content is rendered in a print context. The inspected coordinator uses
  `RenderString` and page-store flags to obtain print variants, including a book
  aggregate variant.
- Assembly namespaces heading and footnote IDs and adjusts related local links.
  Relative links are resolved against the originating page's ordinary HTML URL.

These are useful reference mechanisms. They do not yet establish compatibility
with TySE's supported HTML/CSS, arbitrary selections, or all cross-chapter
references. Renaming an output format alone would not demonstrate that OINK's
format-dependent shortcodes and hooks behave correctly in the new context.

### 2.3 Optional BookManifest output

OINK also defines an opt-in `BookManifest` JSON output, with base name `book`.
It is not enabled by the inspected site's output declarations.

The implementation emits a schema version, language, base URL, book identity,
HTML/print URLs, and an ordered page list. Page entries include source paths,
titles, chapter numbers, aggregate IDs, HTML/Markdown URLs, headings, numbered
targets, and cross-references. It shares the book sequence mechanism and applies
the corresponding `no_print` filtering.

This is a valuable precedent for a machine-readable publishing handoff. It is
not itself a PDF pipeline or a complete portable input package: the inspected
schema does not supply a TySE build selection, complete resource inventory, or
physical page-template contract. Whether to adapt it or define an independent
TySE manifest remains open.

## 3. Proposed model: publication and build selection

A **publication** is a named, ordered assembly of source content with a language,
document identity, and physical design selection. A website section is a useful
default source of membership, but is not the definition of a publication.

Examples include the complete book, an installation manual assembled from part
of the documentation, a dated collection of blog posts, or a separately ordered
collection spanning several sections. The same source page may participate in
more than one publication.

A **build selection** describes what to produce on a particular invocation.
It can request the complete publication or selected content. Named proof
profiles may save frequently used selections; temporary selections should not
require editing Markdown front matter or the complete publication definition.
The adapter's configuration also needs to identify the currently selected
publication/profile, with a way to return to the complete publication.

The following is illustrative design notation, not an accepted schema or
configuration supported by existing software:

```yaml
publications:
  starter-book:
    language: en
    root: /book
    includeRootContent: true
    order: navigation
    pageTemplate: book-a5

proofs:
  structure-review:
    publication: starter-book
    includeRootContent: false
    include:
      - /book/02-structure
      - /book/03-customize
```

Here, `/book/...` denotes a logical Hugo page path in the chosen language, not
a deployed URL or a promise of identity across a source rename. `book-a5` is an
illustrative template identifier, not a claim that such a template exists.

Proposed initial selection rules are:

- Resolve the publication's complete ordered membership first, then filter it
  for a content proof. A filter preserves publication order.
- Keep explicit editorial reordering separate from filtering. A publication
  with an explicitly ordered member list should also be possible.
- Make inclusion of root and ancestor prose explicit. Selecting a chapter need
  not silently pull in all ancestor introductions; necessary structural wrappers
  may still be retained.
- Preserve authored chapter identifiers and numbers by default. A proof of
  chapters 2 and 3 should retain those chapter numbers. An abridged edition with
  different numbering can have its own publication definition.
- Diagnose unknown, ambiguous, or out-of-publication selections. Do not silently
  replace an invalid selection with the complete publication.
- Make language explicit. Do not merge translations or silently substitute
  content from another language.

The treatment of empty selections, repeated members, exclusions, drafts, and
future-dated content still needs agreement. Hugo's content availability rules
and a publication's selection rules are separate concerns.

## 4. Consistent compilation of selected content

Selection happens before document assembly and physical layout. Each selection
produces a document that is internally consistent for the material it contains.

| Mode | Selection point | Intended result |
| --- | --- | --- |
| Complete publication | No content restriction | One continuously laid-out document |
| Selected-content proof | Before assembly/layout | Only the chosen chapters or sections are assembled and paginated |

A selected-content proof is useful for focused reading and potentially quicker
rendering. Removing earlier material can change page numbers, recto/verso starts,
running material, references, and layout. Its pagination therefore does not
promise to match the complete book. The selected document receives its own
pagination while retaining authored chapter numbering by default.

Consistency means that:

- The body, contents lists, numbering, references, and resource collection use
  the same resolved selection and rendering context.
- Changing the selection replaces the previous selection; a one-chapter proof
  must not accidentally include files left over from an earlier full build.
- Missing or omitted targets receive a defined treatment rather than silently
  becoming broken internal links.
- The output records which configuration and ordered content produced it.
- A failed or superseded build cannot be presented as the successful result of
  the current selection.

The single-chapter case is the first useful design exercise: selecting chapter
2 should assemble that chapter, its required resources, and explicitly chosen
front matter. That assembly is the current milestone; generating a coherent
proof PDF from it belongs to the later typesetter integration.

## 5. Proposed integration responsibilities

The initial proposal is to keep publication selection and semantic assembly in
the **Hugo-facing adapter templates**, driven by a publication definition and
the current build selection. Hugo resolves content through its page model and
renders it in the appropriate print context. TySE receives the assembled result.

```mermaid
flowchart TD
    S[Markdown, front matter, resources] --> H[Hugo content processing]
    H --> W[Website output]
    P[Adapter configuration and current selection] --> C[Hugo configuration integration]
    C --> H
    H --> A
    A[Adapter selection and assembly in Hugo] --> I[Assembled HTML/CSS, manifest, resources]
    I -. Deferred until the typesetter CLI is available .-> T[TySE layout and pagination]
    T --> O[PDF output]
```

The integration layer owns publication configuration, build coordination,
selection validation, staging, resource mapping, and publication of results.
TySE owns the interpretation and physical layout of the assembled document.
HTML/CSS remains the principal engine boundary; a Hugo-specific manifest need
not become a dependency of the layout engine.

The proposed configuration handoff is described in section 9. A generated Hugo
configuration overlay could carry the active selection through namespaced
parameters that adapter templates consume. A data input is another possibility.
Neither mechanism has been validated against this site. Generated build inputs
should live outside the authored content tree.

Configuration and templates must work together: adding a list of chapter paths
to Hugo settings does not make the existing OINK assembly filter itself. The
adapter must provide the template behavior that interprets the selection and
uses it consistently for bodies and generated material. Proof selection should
affect the print assembly while the website retains its ordinary content.

An alternative is to export semantic fragments plus a catalog from Hugo and
assemble them in the external adapter. That may suit arbitrary collections, but
would require an explicit contract for fragment resources, IDs, shortcodes, and
publication-wide generated content. For now, assembly within Hugo is the
preferred prototype direction, not a settled requirement.

## 6. Proposed assembly output

A dedicated staging directory should contain enough material to inspect and
reproduce the selected document independently of the website's visual shell.
An illustrative arrangement is:

```text
<build-directory>/
    input/
        document.html
        manifest.json
        styles/
        assets/
    output/
        document.pdf
```

The exact paths and whether resources are copied or resolved through an explicit
publication-root mapping remain open. Inputs should not depend accidentally on
the current working directory, a live development server, or unrestricted
external downloads.

For the first milestone, only the assembly inputs are produced. The `output/`
directory and PDF above describe the later end-to-end pipeline. A successful
Hugo assembly is inspectable without installing or starting a typesetter.

The resolved manifest should describe the build that actually occurred:

- Contract version, publication identity, language, and build identity.
- The applied configuration revision and selection identity.
- The requested mode/selection and the resulting ordered members.
- The resolver's canonical eligible-page sequence, for checking selection/order
  against the Hugo page model as described in section 11.3.
- Member source identities, titles, authored numbering, and assembly anchors.
- Inclusion of root and ancestor content.
- The HTML entry point, styles, assets, and their resolution context.
- Page-template selection and rendering parameters.

Dependency hashes and a complete resource inventory may be introduced in stages.
Source identities should already be retained for diagnostics; detailed mapping
to layout positions can be considered separately when needed.

This resolved manifest differs from the author-maintained publication
definition: the definition expresses intent; the manifest records its resolution
for a particular build. Generated manifests and PDFs are build artifacts, not
additional authoring sources.

## 7. Assembly semantics that selection must preserve

### 7.1 Contents lists and other generated material

The sample book's `book-toc` shortcode derives entries from the book navigation.
The inspected print template also creates a cover contents list. A selection
cannot simply remove chapter bodies from an already assembled document and
assume that these lists remain consistent.

All generated contents, figure lists, references, and similar material need the
same resolved publication membership. We must also decide whether an authored
contents shortcode, an automatically generated print contents list, or both
belong in the publication. Actual duplication has not been checked in rendered
output.

### 7.2 References and identifiers

The assembly contract must distinguish references to included content, content
omitted from a proof, content outside the publication, and genuinely missing
targets. Possible treatments include an internal destination, a website link,
an explicit omitted-target indication, or a diagnostic; the policy remains open.

OINK's ID namespacing is a useful starting point, but support must be verified
for cross-chapter links, repeated headings, footnotes, numbered figures/tables,
and authored IDs. Stable source identity and assembled HTML identity serve
different purposes and should both be retained.

### 7.3 Hierarchy, resources, and render context

Documentation assembly must preserve meaningful section structure and provide a
policy for section introductions. Flattening all regular pages by weight loses
this information.

Moving content into an aggregate changes the base against which relative URLs
would otherwise resolve. Images, CSS, fonts, and links must retain their
originating resolution context or be rewritten consistently. Site subpaths and
language prefixes must also be covered.

The print rendering context must reach shortcodes and render hooks, including
content rendered from another page during assembly. Any caching must account
for the inputs that affect the rendered variant; OINK's existing page-level
print caches do not by themselves establish correctness for arbitrary
publication-specific selections.

## 8. OINK reuse boundary

Two approaches warrant comparison before implementation:

| Approach | Benefit | Design concern |
| --- | --- | --- |
| Adapt OINK's `print` and optional `BookManifest` outputs | Reuses existing assembly, semantic conversion, ordering, and ID handling | Couples integration to theme conventions and still needs selection and TySE input adaptation |
| Add a dedicated TySE output and adapter templates | Provides a clearer TySE interchange contract and a path to other themes | Must deliberately preserve useful theme shortcode/render-hook behavior and handle template precedence |

The current preference is a theme-independent publication contract with an OINK
adapter as its first implementation. How much of that adapter delegates to OINK
partials is unresolved. The current theme's browser-print styles are not
evidence that TySE supports those styles or should inherit them as its physical
page design.

## 9. Configuration ownership and Hugo reconfiguration

### 9.1 Three configuration concerns

The adapter should distinguish these responsibilities:

| Concern | Owner and purpose |
| --- | --- |
| Existing Hugo project settings | Author-maintained site configuration; establishes the normal website, languages, modules, and outputs |
| Adapter configuration | Publication definitions, proof profiles, current selection, and local build/preview settings |
| Hugo integration settings | Changes derived from the adapter setup that enable print templates/outputs and convey the selected content to Hugo |

This makes the adapter configuration the authority for print intent. Generated
Hugo settings are a translation of that intent, not another independently
maintained selection list. Editing the adapter configuration directly and
changing it through a CLI should have the same meaning.

Section 11.4 proposes an explicit `--adapter-config` path with `./tyse.yaml` as
the initial CLI fallback. It should eventually be possible to keep reusable
publication definitions with the project while separating local session details
such as an active proof and absolute build paths. The first combined-file
workflow need not support multiple simultaneous proof sessions.

### 9.2 Understanding the site configuration

Hugo accepts TOML, YAML, and JSON configuration, supports configuration
directories and environments, and combines explicitly listed configuration
files. Environment variables and command-line flags also affect the result.
Theme/module merging has its own rules. These mechanisms are documented in
[Hugo's configuration guide](https://gohugo.io/configuration/introduction/).

The proposed adapter has two complementary views:

- **Source view:** discover and parse the site's configuration files, preserving
  their structure and identifying where an intended edit belongs.
- **Effective view:** ask the selected Hugo executable for its resolved settings
  using the same source, configuration files, environment, language, and relevant
  invocation options as the intended build.

Hugo exposes `hugo config --format json`, `--printZero`, and configuration mount
inspection. The installed command's help confirms these facilities; see also
the [command reference](https://gohugo.io/commands/hugo_config/). They have not
yet been exercised on this site for adapter use.

Using Hugo's resolved view is the preferred way to avoid reimplementing its
configuration resolution. It does not replace source parsing when editing files,
and it should not be assumed to provide edit provenance or every page's
front-matter overrides. Actual membership and assembly still need to be resolved
through Hugo's page model.

The adapter should carry a concrete invocation context rather than silently
switch an existing development or production setup to a new environment. The
configuration displayed by inspection and the configuration used by a build
must describe the same setup.

Section 9.6 develops the inspection inputs, result model, and limits of this
resolved view. It treats configuration as belonging to a specific invocation,
rather than as one merged file belonging to a directory.

### 9.3 Reconfiguration mechanism

The preferred starting point is to generate an adapter-owned Hugo configuration
overlay and provide the invocation that includes it. Hugo supports an ordered
`--config` file list, with later files overwriting matching earlier keys. This
makes an overlay plausible, but its interaction with a site's configuration
directory and module settings must be validated for the supported arrangements.
[Hugo configuration composition](https://gohugo.io/configuration/introduction/#configuration-file)
documents the mechanism.

The reconfiguration operation would:

1. Read the site and adapter settings and determine the intended print setup.
2. Produce a concrete plan containing exact integration artifacts, intended
   setting changes, and the Hugo invocation that consumes them.
3. Stage the candidate externally and check its effective configuration without
   activating it. Section 9.7 defines the verification and preservation checks.
4. On application, recheck the plan's inputs and select that verified plan in
   adapter state. Report the invocation or restart needed for an independently
   managed Hugo process to use it.

In the preferred arrangement these artifacts stay outside the site. Targeted
project-configuration edits remain a possible later integration mechanism,
rather than a routine part of changing a selection or part of the first planner.

An overlay would contain output/template integration and namespaced selection
parameters, potentially under `params.tyse`. Exact keys are not settled. Merely
placing an overlay on disk does not make an already running Hugo process read
it. The adapter must either start Hugo with it or tell the user exactly how to
use it in an independently managed Hugo command.

Changes should preserve unrelated outputs, theme imports, mounts, and language
settings. List-valued settings require particular care. Repeated application
should not duplicate entries, and regenerating managed settings should not erase
an intervening user edit without identifying the conflict. Source-file edits
should preserve comments and formatting where possible; writing the flattened
effective configuration back over the author's files is not an adequate editor.
If the first version supports only certain edit shapes, it should say so.

### 9.4 Saved, verified, applied, and assembled are different states

For a single-chapter proof, the intended sequence is:

1. The user selects `/book/02-structure`; the adapter saves that intent.
2. Planning produces an overlay and verifies the intended effective settings.
3. Application selects that plan for subsequent adapter-managed invocations.
4. Hugo builds an assembly whose manifest reports the configuration revision and
   actual selected members.

Saving step 1 does not prove that steps 2–4 happened. Status should distinguish
the requested selection, the verified/applied adapter plan, and the latest
successfully assembled selection. Applying adapter state does not establish
that a separate Hugo process has consumed it. A previous assembly retained
during a failure must be identified as belonging to its earlier build.

The current milestone ends at step 4. Typesetter invocation and a successfully
rendered PDF add later states once the runnable typesetter CLI is available.

### 9.5 External integration files and preservation of mounts

The preferred arrangement supplies reusable TySE templates and styles from an
external directory. The generated overlay also lives outside the site and makes
those files available to Hugo. Changing a proof selection updates the adapter's
saved settings and overlay; it does not swap template files or modify Markdown,
front matter, or the site's ordinary configuration.

An illustrative physical arrangement is:

```text
tyse-docs/                              Existing authored site
    hugo.yaml
    content/
    ...existing project files...

/tmp/tyse-adapter-files/                 Reusable integration package
    layouts/
        home.tyse.html
        home.tysemanifest.json
        _partials/tyse/...
    static/tyse/
        print.css

/tmp/tyse-chapter-2/                     Local proof workspace
    tyse.yaml                          Adapter settings
    generated/hugo.tyse.yaml            Generated Hugo overlay
    hugo/                              Hugo output, including the assembly
    output/                            Completed PDFs and preview state
```

The `/tmp` paths are examples, not an installation policy. The reusable package
would normally be installed or distributed with the adapter and updated when
its integration changes, independently of chapter selections. None of these
external files or directories has been created for this design discussion.

Hugo allows absolute mount sources in main-project configuration. An overlay
can therefore expose an external template directory as `layouts`, and an
external stylesheet directory as `static/tyse`. Mounts present files through
Hugo's virtual filesystem; the source files remain in their original locations.
[Hugo mount configuration](https://gohugo.io/configuration/module/#mounts)
describes this mechanism.

Preservation has two distinct requirements. The generated `module.mounts` list
must carry forward the project's existing explicit list instead of assuming
that the overlay appends to it. Also, defining a project mount for a component
removes that component's default mount. Required defaults must therefore be
made explicit. Mounts within an imported module have different default-removal
rules; this design leaves OINK's import and its own mounts in place.
[Hugo's default-mount rules](https://gohugo.io/configuration/module/#default-mounts)
explain the distinction.

The proposed generation procedure is:

1. Inspect the base invocation without the TySE overlay. Identify the main
   project's explicit mounts, effective defaults, and imported-module mounts
   separately, under the intended environment and other configuration inputs.
2. Carry forward every explicit project mount, preserving its order and full
   settings, including filters, site/language restrictions, and watch behavior.
   Preserve the source path's original resolution context when serializing it.
3. For each component touched by TySE, retain any previously active default as
   an explicit mount. Do not add a conventional directory if the author had
   deliberately replaced or excluded it with custom mounts.
4. Add the adapter's managed mounts once. Do not copy imported-module mount
   records into the project list: doing so would change their ownership and
   potentially their precedence. Existing imports remain in the base config.
5. Inspect the resulting effective mount table and template paths. Report
   conflicting paths rather than silently rearranging precedence or swapping
   user files. Regeneration starts from the base setup, not from its previously
   augmented mount list, so repeated application does not accumulate entries.

This procedure must also detect legacy directory settings such as `layoutDir`
and `staticDir`. Hugo documents restrictions on combining them with mounts; the
adapter must design a semantics-preserving conversion or explain that the
arrangement is not yet supported. It must not guess conventional paths.

For future validation, compare
[`hugo config mounts`](https://gohugo.io/commands/hugo_config_mounts/) before and
after adding the overlay, using the same source, environment, and base config
files. Inspect the original mount records as well as the resolved paths; a
flattened effective view alone is not a round-trip editing representation.
Actual template selection and resource URLs still require a later build check.
No mount-inspection command against the site has been run for this example.

Local directory mounts introduce no new remote module dependency for the TySE
package. This is a goal of leaving authored site files intact, not a promise
that Hugo itself performs no cache, lock, dependency, or build-output writes.
Distribution as a versioned Hugo module remains a separate packaging option.

### 9.6 Configuration inspection: inputs and effective state

The adapter should ask two separate questions: **what has the author supplied?**
and **what would this Hugo invocation use?** Source parsing answers the first;
the selected Hugo executable is the authority for the second. The inspection
result joins those views without claiming that Hugo exposes a complete history
of how each value was chosen. No Hugo internals need to be imported or modified.

#### 9.6.1 What to read

| Input | What the adapter records | Why it matters |
| --- | --- | --- |
| Adapter settings and invocation request | Site path, intended operation, ordered config files or automatic discovery, config directory, environment, requested language, and explicit overrides | Establishes which setup is being inspected |
| Hugo executable | Resolved executable path, version/build identity, and supported inspection options | The installed tool determines defaults, supported settings, and output shape |
| Process context | Working directory, arguments, inherited environment plus explicit set/unset overrides | Relative paths and process overrides can change the result without a site-file edit |
| Project configuration | Selected TOML/YAML/JSON files, applicable configuration-directory files, original bytes, parsed nodes, and source locations | Supports explanations and later overlay construction without flattening authored files |
| Module/theme inputs | Import declarations, relevant `go.mod`/`go.sum`, an active workspace and replacements, vendor metadata, and configuration from the modules actually selected | A declared dependency and the dependency used for this invocation can differ |
| Hugo inspection results | Configuration for the relevant language(s), configured mounts, exit status, and diagnostics | Supplies effective values and resolved mount ownership |

Discovery must distinguish explicit file order from Hugo's automatic search.
It should record files as selected, candidate, or excluded, with the evidence
available for that classification. Finding another YAML file is not grounds to
load it. Configuration-directory names can supply category and language scope;
the parser must preserve that context as well as declarations such as `_merge`.
Hugo's [configuration guide](https://gohugo.io/configuration/introduction/)
describes file selection, directory scopes, and the separate module-merge rules.

Keep both the spelling of a path and its resolved location with the owning
project/module base. An overlay's physical directory must not accidentally
become the base of an existing project mount. Module imports and their order,
local replacements, workspaces, and vendoring need their own records; a
`go.mod` version alone does not establish which files supply the theme.
See [module configuration](https://gohugo.io/configuration/module/) and
[module use and resolution](https://gohugo.io/hugo-modules/use-modules/).

The process environment is part of the invocation, not a file the adapter can
discover by scanning the site. Capture it once for inspection and the subsequent
build, applying explicit set/unset overrides consistently. Identify Hugo
configuration overrides, including its alternate environment-variable delimiter
syntax, and module/toolchain inputs such as `HUGO_MODULE_REPLACEMENTS`,
`HUGO_MODULE_WORKSPACE`, and `GOWORK`. Preserve other inherited variables for the
child process: templates may depend on values the adapter does not interpret.
Do not execute shell startup files, `.env` files, Make targets, or CI workflows
to infer a context. They can provide evidence of an intended command, but that
command's context must be made explicit.

The effective-value projection needs these groups first:

- **Languages:** default, declared and enabled languages, language-specific
  settings, and URL/subdirectory behavior.
- **Assembly routing:** `outputs`, `outputFormats`, media types, disabled kinds,
  and segment restrictions that might prevent the home assembly from running.
- **Paths and mounts:** source/publish directories, legacy component directories,
  module ownership, declared and resolved mount sources, targets, ordering,
  language restrictions, filters, and watch options.
- **Content and rendering policy:** drafts/future/expired content, clock and
  timezone, front-matter/cascade configuration, markup/render-hook settings,
  URL/permalink rules, and the parameters used by OINK and TySE templates.

Retain unknown settings in the raw result. The typed projection is the subset
the adapter understands, not a complete replacement for Hugo's schema. Page
front matter, actual chapter membership, navigation order, template selection,
and generated resource URLs still require the later Hugo assembly. Inspection
must not present those as verified merely because the configuration is valid.

#### 9.6.2 Delegate resolution to Hugo with a matching context

The proposed inspection sequence is:

1. Establish the executable and invocation context. Resolve the environment
   explicitly: a server and a finite build have different defaults. Record
   whether a value was requested, inherited, or selected by a default.
2. Inventory and parse the applicable source configuration without rewriting it.
   Preserve discovery gaps; do not reconstruct Hugo's entire merge algorithm.
3. Ask Hugo for configuration using `--format json --printZero`, selecting the
   publication language with `--lang`. Inspect additional enabled languages
   before claiming that an overlay preserves their effective settings.
4. Run mount inspection with the same applicable context. Keep project and
   imported-module records separate, including their full original fields.
5. Correlate source declarations and resolved values, create the projection,
   and report coverage and diagnostics. Recheck input identities around the
   probes; discard or repeat an inspection if configuration changed between them.

Hugo's [`config` command](https://gohugo.io/commands/hugo_config/) supports
language selection and inclusion of zero-valued options. A default-language
result must not be treated as the effective configuration of every language:
Hugo supports [language-specific configuration](https://gohugo.io/configuration/languages/).
`--lang` selects the inspection view; it is not a request to restrict the build
to that language or to enable a disabled language.

Illustrative probes for the chapter-2 context, run with the site as the working
directory and a shared captured process environment, would be:

```sh
hugo config \
  --source /Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs \
  --config hugo.yaml --configDir config --environment development \
  --lang en --format json --printZero

hugo config mounts \
  --source /Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs \
  --config hugo.yaml --configDir config --environment development
```

These are command sketches, not executed inspection results. Mount inspection
has its own supported options and output representation; do not assume that
`--format`, `--printZero`, or `--lang` apply to it. Its parser must be validated
against the selected Hugo version and retain the original output for diagnosis.
[Mount command reference](https://gohugo.io/commands/hugo_config_mounts/).

There is an important limit to the phrase “same invocation options.” For
example, `--buildDrafts` is exposed by
[`hugo build`](https://gohugo.io/commands/hugo_build/) but not by the inspected
`hugo config` command. The first adapter should support an explicit set of
options whose effect it can inspect. Adapter-owned content-policy settings can
be expressed through shared configuration or environment inputs once that
mapping is validated. An imported build command with unsupported semantic flags
must receive an incomplete/unsupported-context diagnostic; silently dropping
those flags would falsely certify a different configuration. Logging-only
options can be recorded separately from settings that affect the assembly.

Inspection does not run a site build, fetch page resources, or install/upgrade
dependencies as a repair step. However, Hugo configuration loading itself
includes module resolution; it is not merely parsing one file. This is visible
in the inspected [v0.170.1 configuration loader](https://github.com/gohugoio/hugo/blob/v0.170.1/config/allconfig/load.go).
The future probe implementation must account for cache and dependency-file
side effects before promising strictly read-only execution. If dependencies
cannot be resolved under the chosen inspection policy, retain a source-only
report with the reason rather than inventing an effective result. No such
project probe is being run in this design phase.

#### 9.6.3 Represent an inspection snapshot, not another Hugo config file

Use a versioned, immutable `InspectionSnapshot` as an adapter result. The name
is conceptual; it does not prescribe a Go type or persistence format.

| Part | Proposed contents |
| --- | --- |
| `context` | Executable identity; intended operation; working/source directories; ordered configuration inputs; environment; requested language; arguments; process-environment identity |
| `sources` | Source IDs, ownership, paths, format/scope, selection evidence, content digests, original declarations, and source spans |
| `resolution` | Each Hugo probe's arguments, status, diagnostics, raw stdout, and losslessly decoded values; configuration indexed by inspected language |
| `view` | Typed language/routing/path/render-policy values the adapter understands, plus references back to their resolution evidence |
| `modules` / `mounts` | Declared versus resolved module identities and grouped mount records, with source ownership and ordered fields preserved |
| `provenance` | Candidate source declarations, known override relationships, and explicit certainty for each relevant field |
| `coverage` | What was inspected, what remains unknown, and whether source explanation, overlay planning, or assembly preflight is supported |
| `identity` | Context/input fingerprints, observation time, and the snapshot's own identity |

Effective values must retain type and presence. Distinguish missing, explicit
`false`, zero, empty string, empty list, and `null` where supplied. `--printZero`
helps expose zero values; it does not explain whether they were authored or
defaulted, and it does not turn the command into a complete runtime-state dump.
Preserve array order and unfamiliar fields. Normalize only known Hugo keys or
identifiers for lookup, retaining their original representation; do not apply
blanket case conversion or sorting to arbitrary parameters and mount lists.

Represent an effective field with its scope, value/presence, and evidence
reference. For example, `outputs.home` in the English probe is a resolved value
for English, not proof of the global declaration's origin. Unknown properties
remain available in `resolution` even when `view` has no corresponding field.
Never serialize `view` or the flattened Hugo result back over authored files.

Raw configuration and environment values can contain private parameters.
Keep the execution snapshot separate from the human/report export: display
names and redacted values where appropriate, without dumping the entire process
environment. Redaction must not collapse distinct execution contexts into the
same internal identity. Persisting a reusable snapshot needs a deliberate
storage policy; a report is not automatically an executable configuration.

#### 9.6.4 Provenance, freshness, and overlay planning

Hugo-resolved values and edit provenance have different certainty. Use origin
states such as **established**, **candidate**, and **unknown**, with supporting
source references. A matching value in `hugo.yaml` is a candidate explanation,
not proof that no language, module, environment, or flag supplied the same value.
Do not label every unmatched value “Hugo default.” Missing source provenance
does not invalidate a successfully resolved value, but can prevent a safe edit.

That distinction is especially important for mounts. Section 9.5 needs the
complete main-project declarations as well as active defaults; a flattened
mount list cannot automatically be copied into an overlay. If ownership,
explicit/default status, or ordering cannot be established for a touched
component, explain the effective view but stop automatic mount-plan generation
for that arrangement. Unsupported unrelated settings can remain opaque.

The snapshot fingerprint should cover the executable, invocation context,
configuration contents and directory membership, relevant environment,
dependency manifests, and selected module configuration. Include absent paths
whose creation would alter discovery. Changes to replacement/workspace/vendor
selection also invalidate the inspection. If the selected dependency inputs
cannot be tracked completely, record that limitation and re-probe before use.
This is configuration freshness, not a hash of all Markdown or a reproducible
source-build guarantee; later assembly tracks content and resource changes.

Overlay planning uses two snapshots:

1. **Base:** inspect the author's invocation without the adapter overlay.
2. **Candidate:** inspect the same context with the generated overlay included,
   then compare the resolved settings against the proposed change set.

Do not predict the candidate solely by merging maps in the adapter. Explicit
file order is only part of resolution: the configuration directory,
language-specific settings, and process overrides also matter. The inspected
[configuration loader](https://github.com/gohugoio/hugo/blob/v0.170.1/config/allconfig/load.go)
loads configuration-directory input after the explicitly named files. Appending
an overlay to `--config` therefore does not prove that every overlay value wins.
If the intended selection/output settings are overridden, report the conflicting
scope; do not quietly remove environment variables or disable the config directory.
Supporting that arrangement requires a separately reviewed composition plan.

The comparison should permit the intended `params.tyse` request, new output
definitions, preserved-plus-added home outputs, and managed mounts. It should
identify other effective changes, including changes in another enabled language.
Reinspect if base inputs changed before application. A candidate that resolves
correctly is **configuration verified**; it becomes **applied to an assembly**
only when the subsequent Hugo invocation and its manifest demonstrate that use.
Inspection identity, selection/configuration revision, and build generation
remain separate; observation time alone must not change the selection revision.

#### 9.6.5 What inspection would say about the example site

The current source evidence supports the following preliminary report. This is
not a recorded effective-configuration query:

| Observation | Evidence | Still to establish through an actual inspection |
| --- | --- | --- |
| The example request selects `hugo.yaml`, environment `development`, language `en` | Adapter example in section 10.2 | Executable/context capture and all inherited overrides |
| English is declared as the default; `zh` and `fr` are disabled | Site `hugo.yaml` | Enabled languages and effective values for the chosen context |
| Home outputs are declared as `HTML`, `RSS`, `markdown`, `LLMS` | Site `hugo.yaml` | Resolved English home outputs and the corresponding format definitions |
| OINK is imported and `v1.7.0` is required | Site `hugo.yaml` and `go.mod` | Actual selected module location/version, replacements, and imported configuration |
| No project mounts are explicitly declared in `hugo.yaml` | Source inspection | Active defaults, imported mounts, and any declarations from other inputs |
| `examples/hugo.single.yaml` and `examples/hugo.bilingual.yaml` exist | File inventory | They are examples, not additional inputs to the explicitly selected `hugo.yaml` invocation |

The site's Makefile demonstrates why the process context matters. Its `dev`
target sets `HUGO_MODULE_REPLACEMENTS` to use the sibling OINK checkout, disables
module workspaces, and starts a server with output in memory. Its `build` target
unsets that replacement, disables workspaces, and selects production with build
flags including minification. Those are different invocations of the same site.
The proposed development assembly in section 10 is a third context; it must
state whether it inherits a replacement instead of silently imitating either
Make target. Reading the Makefile does not mean executing it.

Before a successful Hugo probe, the adapter's result would therefore have
`resolution: not-queried`, source observations with file references, and
`canPlanOverlay: false`. After resolution, the useful review is a concise
language/output/module/mount summary, its exact invocation, and any gaps that
block a plan. The requested `/book/02-structure` should be shown as **awaiting
page-model validation**. Existence, membership, and selected HTML remain the
responsibility of the assembly stage.

For the first prototype, support the sample's explicit single-file invocation,
English, and a known executable/context. The result model should still express
config-directory, multilingual, and replacement cases so that unsupported
arrangements receive accurate diagnostics. Expanding those cases requires
validation rather than a second configuration resolver inside the adapter.

Section 9.7 consumes this snapshot to construct and verify the actual overlay
plan; inspection alone does not generate or activate integration settings.

### 9.7 Overlay planning: from inspected state to a concrete change plan

The planner turns **an inspected base invocation plus a selected proof** into
an explicit proposed change. Its result includes the generated file contents,
their locations, the invocation that consumes them, and checks for the intended
effective result. It must also explain what prevents that result from being
verified. An overlay file alone is not a complete plan.

The initial scope remains the external-file arrangement: one English publication
through the dedicated home outputs, with Hugo unchanged. Site-file editing,
module installation, and typesetter invocation are outside this first planner.
The descriptions below are design contracts; no planner or files are created
by this document.

#### 9.7.1 Inputs and preconditions

| Input | Required information |
| --- | --- |
| Base `InspectionSnapshot` | The context and effective views from section 9.6, with sufficient source/mount provenance for the proposed changes |
| Selected proof | Publication definition, profile overrides, and active selection revision; the request is resolved from these together |
| Integration package | Package/schema identity, location, content digest, required Hugo/OINK capabilities, provided template/style inventory, assembly locator, and supported static validation profile |
| Managed state | Previously generated overlay/package identities, their recorded digests, and the currently applied plan, if any |
| Workspace policy | External managed locations, how private build destinations are allocated, and the operations this planner supports |

The inspection snapshot and proof express the base and intent. The integration
package supplies the actual behavior needed to implement that intent. Without
its files or a concrete package description, the planner can explain the desired
changes, but cannot certify template availability or produce a verified plan.
The package must identify any shared render-hook/shortcode overrides separately
from its dedicated output templates; those overrides cannot be hidden among
ordinary mount additions.

Start from the author's base configuration, excluding only an adapter overlay
whose identity and ownership are known. Do not remove a file merely because its
name contains `tyse`, and do not subtract guessed managed entries from a flattened
effective map. If inspection used the previous managed overlay, perform a new
base inspection without that identified layer. User-owned settings that happen
to resemble adapter settings stay part of the base.

Check that the snapshot still matches the executable, configuration inputs,
environment, and module resolution. Also bind the package inventory and relevant
template/static collision evidence; configuration fingerprints alone do not
detect a changed file inside an already mounted directory. A missing input or
uncertain ownership needed for a change makes that part of the plan blocked.
An unrelated opaque setting can remain untouched.

#### 9.7.2 Resolve intent and describe the planned changes

Resolve profile overrides against the publication exactly once. Produce the
complete request described in section 10.3: root, language, selection mode and
paths, ordering policy, root-body inclusion, numbering, contents policy, and
omitted-reference policy. Validate the supported schema and policies, require
an enabled target language, and reject empty or duplicate include selections.
Keep the requested order policy separate from the list of selected paths.
Existence, publication membership, `no_print`, and final reading order remain
Hugo page-model checks during assembly.

Assign a configuration revision to that request and its relevant integration
settings. Its derivation must exclude the revision field itself, inspection
timestamps, and build-generation numbers. The complete plan has a separate
identity that also binds its inspected base, package, artifacts, and invocation.
Thus a new inspection does not necessarily mean a new proof selection, while a
changed baseline still requires a new or revalidated plan.

Each planned change should carry a target/scope, operation, before evidence,
intended after value, reason, ownership, and verification condition. The first
planner needs this small set of changes:

| Target | Planned operation | Preservation condition |
| --- | --- | --- |
| `params.tyse.request` | Write the complete resolved request into the generated overlay | Other parameters retain their effective values; existing unowned request data is a conflict |
| `outputFormats.tyse` and `outputFormats.tysemanifest` | Supply the definitions required by the integration package | Existing output definitions are unchanged; a pre-existing managed definition is reused only with established ownership and compatibility |
| `outputs.home` | Compose a complete list retaining the base entries and adding the two managed formats once | Existing order and the primary output remain intact; other page-kind lists are unchanged |
| Main-project `module.mounts` | Serialize the preserved project records, required active defaults, and package mounts according to section 9.5 | Imported mounts keep their owners; existing filters, restrictions, options, and ordering are preserved |
| Hugo invocation | Add the managed overlay to the preserved configuration inputs and bind a private output destination | Source, environment, module selection, and other semantic options stay as inspected unless a change is explicitly listed |

These are semantic operations, not a generic recursive merge. Hugo documents
separate rules for [configuration composition](https://gohugo.io/configuration/introduction/)
and [module mounts](https://gohugo.io/configuration/module/#mounts). The planner
should serialize only the required branches; it should never export the whole
resolved configuration as a replacement site config.

For `outputs.home`, append only missing managed names using Hugo's supported
identifier comparison; do not sort the list or clean up unrelated duplicates.
The [first output is the primary output](https://gohugo.io/configuration/outputs/),
so preserving order has semantic importance. For mounts, preserve the complete
project list across components, not just the two components TySE adds to.
Re-declaring an active default to keep it is a preservation operation and must
appear as such in the plan.

Writing a complete request map does not prove that Hugo discards older nested
keys from another source. Generate each candidate from the base and compare the
entire effective request with the normalized schema, including unexpected keys.
Switching from `include` to `all` must not inherit stale chapter paths from an
earlier managed overlay. Do not invent deletion semantics using `null` or an
empty map. An unowned namespace contribution that prevents an exact request is
a conflict requiring a different, explicit configuration arrangement.

For this first English-only case the overlay can use the global branches shown
in section 10.3. A site with additional enabled languages needs an explicitly
supported language-scoping plan and preservation checks. The planner must not
enable outputs for all languages or disable other languages merely to make the
single-language example work.

#### 9.7.3 Artifacts, invocation, and the plan representation

Use a versioned `OverlayPlan` result, separate from both the snapshot and the
generated Hugo configuration. Proposed parts are:

| Part | Contents |
| --- | --- |
| `inputs` | Snapshot/context fingerprints, publication/profile revision, package identity/digest, and managed-state preconditions |
| `request` | The complete resolved proof request and configuration revision |
| `changes` | Ordered semantic changes with before/after evidence and preservation conditions |
| `artifacts` | Exact generated bytes, encoding/format, intended path, digest, ownership, and create/reuse expectations for each file |
| `invocation` | Executable, working directory, ordered argument vector, captured environment reference, and private-destination allocation rule |
| `verification` | Required probes, expected effective differences, preservation checks, actual results, and remaining assembly checks |
| `assemblyContract` | Manifest locator, publication URL-to-file mapping, schema, and HTML/resource validation profile used by section 11.3 |
| `status` / `diagnostics` | Planning/verification state, blocking conflicts, and nonblocking limitations with actionable explanations |

Keep overlay contents inside the plan or in an immutable referenced artifact;
an instruction to regenerate them later is insufficient. A real plan must
include complete values and file bytes, even if the human summary abbreviates
long preserved mount lists. Before values must cite the snapshot evidence from
which they came.

For verified plans, refine the earlier fixed-path sketches to use a private
plan directory, for example:

```text
<workDir>/plans/example-p7/
    plan.json               Plan data and verification evidence
    hugo.tyse.yaml           Exact overlay used for candidate inspection
<workDir>/state/
    active-plan.json        Reference to the applied plan, when applied
```

The package can remain in its external installation directory; the plan records
the required digest and file inventory rather than copying it into the site.
If the package is mutable, changes invalidate the plan before application or
building. Acquiring a missing package is a prerequisite, not an implicit update
performed by planning.

Represent process arguments as an ordered vector, not a shell command string.
The displayed command is a quoted rendering of that vector. Preserve the base
config-file order and configuration-directory behavior; add exactly one managed
overlay. For automatic discovery, explicitly specifying only the overlay may
change which base files Hugo loads. Such a case needs a verified expansion of
the base inputs or a supported alternative composition strategy. It cannot be
treated as appending to an imaginary implicit list.

A build launch record later binds the generation-specific destination, such as
`<workDir>/builds/g17/hugo`. That allocation is explicit execution state; it does
not alter the selected proof or require editing the overlay. Inspection and
build options still follow section 9.6's equivalence rules. Any destination-
dependent effective differences must be accounted for, rather than broadly
excluding path settings from verification.

#### 9.7.4 Verify the candidate before application

Pure plan construction can run without writing files. Hugo verification needs
the proposed bytes on disk: the planning workflow may stage them in the private
plan directory and inspect that exact overlay path. Staging is not activation
and does not change the site's authored files or a running Hugo process. The
same package contents and overlay bytes must be used after application.

Candidate verification uses the section 9.6 inspection procedure and requires:

1. The effective request to equal the normalized selected proof and revision.
2. Both output definitions to resolve to the package's required behavior, and
   the home output list to preserve its base entries/order and add the managed
   outputs exactly once.
3. Every preserved mount to retain its source, target, owner, restrictions, and
   precedence, with only the declared package additions/default preservation.
4. No unexplained changes to other output formats/kinds, parameters, enabled
   languages, module selection, URL policy, or other effective settings.
5. The required package files to be available, with no known conflicting virtual
   paths or output-route claims. Actual template selection and published paths
   remain assembly checks.

The supported routing contract must provide the manifest locator and publication
mapping required by section 11.3. A plan with no supported way to locate its
assembly cannot be verified for execution; it must not rely on a later recursive
search for plausible output files.

Compare observed differences against the specific after values, not just a
broad allowlist such as “changes under `params` are allowed.” Hugo may fill in
defaults for new format definitions; any normalization used for comparison must
be defined for the supported tool version and retain the original evidence.
Unexplained differences stay diagnostics, not automatically accepted changes.

Config directories, environment overrides, and language-specific settings can
prevent an overlay from taking effect. In that case show the intended value,
actual value, and known or candidate contributing sources. Do not resolve the
conflict by clearing inherited environment variables or suppressing authored
configuration. Unsupported precedence arrangements produce a blocked plan.

Likewise, an existing unowned `tyse` format, request namespace, integration file,
or claimed static path is a collision even when its name looks convenient.
Compatible reuse needs an explicit ownership/binding record; automatic renaming
would also require changing templates and their contracts. The first planner
should report the conflict. It must not reorder mounts to hide it. Hugo requires
[distinct output paths](https://gohugo.io/configuration/output-formats/), and its
[template lookup rules](https://gohugo.io/templates/lookup-order/) involve more
than mount order.

Use these states for the plan itself:

| State | Meaning |
| --- | --- |
| `draft` | Concrete proposed changes exist; candidate verification has not completed |
| `blocked` | A conflict, missing prerequisite, or unsupported context prevents verification/application |
| `verified` | Required configuration/package checks passed for the bound inputs |
| `stale` | A bound input changed after the plan was constructed or verified |

Track application separately. A verified plan can be unapplied; an applied plan
can later become stale. A verified plan also still has pending page-model and
assembly checks. The unresolved typesetter page-template contract is recorded
as deferred and does not by itself block this front-of-pipeline milestone.

#### 9.7.5 Chapter-2 plan review

Assume a future successful base inspection confirms section 10's simple
English-only setup and active `layouts`/`static` defaults, with a compatible
external integration package available. The human review for `example-p7`
would contain this concrete change summary:

| Item | Before | Planned result |
| --- | --- | --- |
| Proof request | No active adapter request in the base | `starter-book`, `chapter-2`, English, root `/book`, include only `/book/02-structure`, omit root body, retain chapter number 2, request revision `example-r7` |
| Home outputs | `[HTML, RSS, markdown, LLMS]` | `[HTML, RSS, markdown, LLMS, tyse, tysemanifest]` |
| Format definitions | Neither managed name exists | The two definitions in section 10.3, producing HTML and a JSON manifest |
| Project mounts | No explicit list; the relevant defaults are active | Explicit `layouts -> layouts` and `static -> static` preservation, followed by `/tmp/tyse-adapter-files/layouts -> layouts` and `/tmp/tyse-adapter-files/static/tyse -> static/tyse` |
| Other project/imported mounts and outputs | As recorded by the base snapshot | Preserved with their original ownership and behavior |
| Files | No artifact for this new plan | `/tmp/tyse-chapter-2/plans/example-p7/hugo.tyse.yaml`, with the complete contents shown in section 10.3 |
| Configuration inputs | `hugo.yaml` | `hugo.yaml` followed by that exact plan overlay; the base config-directory behavior is retained |

The review must also show the full normalized request, including `toc: true`,
navigation order, `omitted_references: website`, and requested
`page_template: book-a5`. The latter remains unvalidated by a typesetter. It must
show the captured executable, working directory, development environment, and
whether a module replacement is active; a directory path alone is insufficient.
The actual plan contains complete artifact bytes and digests, not just references
to this document's examples.

The expected candidate result is the same website configuration plus the
declared assembly settings. The review should list each verification check as
passed, failed, or pending. It must not report chapter existence, exact rendered
membership, correct template execution, or PDF readiness as configuration facts.

This example remains **unverified** in the present design discussion: no effective
site inspection, integration-package installation, or candidate probe has been
performed. It illustrates the review to produce, not an executable plan already
available for application.

#### 9.7.6 Application, repeated planning, and conflicts

Application consumes the reviewed plan, rather than regenerating a new overlay
from whatever settings happen to be current. Recheck the base, proof revision,
package, staged bytes, and expected active-plan identity first. If any relevant
input changed, mark the plan stale and replan; do not silently rebase a reviewed
plan onto different settings.

After all artifacts and verification evidence are complete, application can
atomically update the adapter's active-plan reference. Serialize that update
against other configuration operations so an older plan cannot replace a newer
selection. A failed stage or verification leaves the previous reference intact;
incomplete files do not become an active plan. The previous assembly remains
identified by the plan that produced it.

New plan directories should be absent, or already contain the identical
adapter-owned artifacts for a reuse. Never overwrite an unowned or manually
modified file merely because it occupies a managed-looking path. Repeating the
same request against unchanged inputs should reuse equivalent verified work
without duplicate outputs or mounts. When the base changes, recompute from the
new base so legitimate user additions survive. When the selection changes,
construct a fresh complete request so prior chapter paths cannot leak through.

Applying the plan changes adapter state and managed external artifacts. It does
not restart an independently running Hugo server. A later assembly invocation
uses the recorded overlay and reports the revision in its manifest; only then
is that plan known to have produced an assembly. Switching away from an applied
plan means selecting another verified plan or the original base invocation,
not restoring backup copies of authored site files. PDF rendering and preview
remain deferred.

## 10. Worked example: a chapter 2 proof

This example makes one possible design concrete. All configuration and template
snippets are sketches inside this document, not installed or executed files.
Names and schemas remain provisional. Adapter-specific partials shown below do
not exist yet; their required behavior is described alongside the examples.

### 10.1 The requested document and its assembly entry point

The author requests an English proof of `/book/02-structure`, titled
**Understand the Structure**, retaining chapter number **2**. The proof omits
the book root's body and the other three chapters. It has a short generated
contents list containing only chapter 2, followed by that chapter's content.
The book title remains available as publication metadata even though its
introductory prose is omitted.

For this example, choose **dedicated TySE outputs on the Hugo home page** as the
assembly entry point. The home template resolves `/book` as the publication
root; it does not include the website home page's content. This gives one active
publication an HTML/manifest pair without adding outputs to individual chapter
files or to the book root's front matter. The current site home has no custom
`layout` field, so it is a useful candidate for this experiment.

This is a routing choice for the example, not a decision that publications are
home pages. Section-root outputs or a publication catalog may become preferable
for multiple simultaneous publications. The example is limited to the site's
currently enabled English language; a multilingual site needs an explicit
output-enablement policy per language.

OINK's ordinary website and existing `print` output retain their current roles.
The listener consumes only the dedicated TySE assembly. Selecting chapter 2
therefore restricts the PDF input, not Hugo's entire website build.

### 10.2 Adapter-owned configuration: author intent

An illustrative `tyse.yaml` could contain:

```yaml
schemaVersion: 1

hugo:
  source: /Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs
  configFiles: [hugo.yaml]
  environment: development

workDir: /tmp/tyse-chapter-2
integrationDir: /tmp/tyse-adapter-files

publications:
  starter-book:
    root: /book
    language: en
    order: navigation
    includeRootContent: true
    pageTemplate: book-a5
    chapterNumbers: authored

proofs:
  chapter-2:
    publication: starter-book
    includeRootContent: false
    include: [/book/02-structure]
    toc: true
    omittedReferences: website

active:
  proof: chapter-2
```

The adapter resolves the active profile against its publication definition.
`include` is a filter on publication membership, not a new ordering. An explicit
empty filter is an error; it does not mean “include everything.” A complete
publication would use an explicit `all` selection in the generated request.

For this example, `omittedReferences: website` means that a reference to a known
but omitted page becomes a link to its ordinary website URL. A genuinely unknown
target remains a diagnostic. In a real publication this policy requires a usable
canonical website address; the starter's `https://example.org/` is a placeholder.
It does not affect the current chapter, which has no such cross-chapter links.

The absolute paths, integration-package location, and active profile are local
session settings. Keeping them beside the publication definition here makes the
handoff readable; it does not settle whether they belong in a separate local
file. `book-a5` remains an
illustrative page-template identifier whose actual TySE resource must be supplied.

### 10.3 Generated Hugo overlay: the resolved request

The adapter translates the active setup into a Hugo-readable overlay, for
example `<workDir>/generated/hugo.tyse.yaml`:

This fixed path keeps the example readable. Section 9.7 refines it into an
immutable per-plan artifact, such as
`<workDir>/plans/example-p7/hugo.tyse.yaml`, used by both verification and the
subsequent build. The overlay contents below are the same in either arrangement.

```yaml
# Generated from the adapter setup; not an independently edited selection.
module:
  # imports is intentionally omitted: retain the base configuration's OINK import.
  mounts:
    # Preserve the site's default mounts for the components touched below.
    - source: layouts
      target: layouts
    - source: static
      target: static
    # Add the external integration files without copying them into the site.
    - source: /tmp/tyse-adapter-files/layouts
      target: layouts
    - source: /tmp/tyse-adapter-files/static/tyse
      target: static/tyse

outputFormats:
  tyse:
    mediaType: text/html
    baseName: document
    path: _tyse
    isHTML: true
    notAlternative: true
    permalinkable: false
  tysemanifest:
    mediaType: application/json
    baseName: manifest
    path: _tyse
    isPlainText: true
    notAlternative: true
    permalinkable: false

outputs:
  home: [HTML, RSS, markdown, LLMS, tyse, tysemanifest]

params:
  tyse:
    request:
      schema_version: 1
      config_revision: example-r7
      publication_id: starter-book
      proof_id: chapter-2
      root: /book
      language: en
      order: navigation
      include_root_content: false
      selection:
        mode: include
        paths: [/book/02-structure]
      page_template: book-a5
      chapter_numbers: authored
      toc: true
      omitted_references: website
```

The profile inheritance is already resolved: Hugo receives the effective
request, not the whole profile registry. Lowercase parameter keys avoid relying
on preservation of key casing in Hugo's parameters. `config_revision` stands for
an adapter-assigned identity of the effective setup. It changes when the request
or relevant integration settings change; it is not a content-build identifier.

The generated `outputs.home` preserves this site's four existing home outputs
and appends two. The adapter must derive that list from the inspected setup,
not copy the example over an arbitrary site's settings. Other page kinds and
the OINK import are not overridden by this overlay. Hugo documents both
[custom output formats](https://gohugo.io/configuration/output-formats/) and
[output enablement by page kind](https://gohugo.io/configuration/outputs/).

This mount list illustrates the default-directory case suggested by the
inspected `tyse-docs/hugo.yaml`: it contains an OINK import, no explicit project
mounts, and no legacy component-directory overrides. The effective mount
inventory has not yet been checked. The adapter must verify that assumption
before using this list for a real build.

The relative `layouts` and `static` sources refer to the Hugo project root, not
to the directory containing the generated overlay. They retain the project's
ordinary files for those components. The absolute sources expose the external
package. In particular, its `static/tyse/print.css` becomes the virtual static
file `tyse/print.css`, matching the link in the HTML template below. Defaults
for untouched components remain available; OINK's own files remain supplied by
its existing import.

The external directories must contain the reusable integration files before
Hugo consumes the overlay. YAML mount declarations make files available; they
do not install or generate the package. Section 9.5 describes the corresponding
file ownership and preservation procedure.

For a site with custom mounts, the generated list must instead retain those
records. For example, **in a hypothetical different site** whose existing list
contains `site-layouts`, `public-files`, and shared figures, the `module` block
would look like this; the other overlay settings above are unchanged:

```yaml
module:
  mounts:
    # Existing project records, preserved in their original order.
    - source: site-layouts
      target: layouts
    - source: public-files
      target: static
    - source: ../shared/figures
      target: static/figures
      disableWatch: true
    # Adapter-owned additions.
    - source: /tmp/tyse-adapter-files/layouts
      target: layouts
    - source: /tmp/tyse-adapter-files/static/tyse
      target: static/tyse
```

Here, adding conventional `layouts` or `static` source entries would restore
directories that the custom setup had already replaced. The adapter preserves
the existing choices instead. These three custom records are illustrative; a
real generator carries forward the complete project list, including mounts for
other components and every option on each record.

The package uses dedicated output names and namespaced partials/styles to
reduce collisions. Any deliberate hook or shortcode overrides needed for OINK
compatibility must be identified separately in the integration plan. Mount
order alone is not proof that the required template wins Hugo's lookup rules.

Once that prerequisite is satisfied, the proposed invocation has this shape:

```sh
hugo --source /Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs \
  --config hugo.yaml,/tmp/tyse-chapter-2/generated/hugo.tyse.yaml \
  --environment development \
  --destination /tmp/tyse-chapter-2/hugo
```

This command is illustrative and has not been run. Temporary/cache paths and
any other site-specific invocation options would also be part of the adapter's
actual launch plan. A running Hugo server must be launched or reconfigured to
consume the overlay; saving it does not establish activation.

### 10.4 One selection resolver shared by all outputs

The proposed logical template tree inside the external integration package is:

```text
layouts/
    home.tyse.html
    home.tysemanifest.json
    _partials/tyse/
        resolve.html
        toc.html
        member-content.html
        normalize-fragment.html
static/tyse/
    print.css
```

The two home templates are standalone documents, without a `define "main"`
wrapper, to avoid inheriting OINK's website shell. This follows Hugo's
[base-template rules](https://gohugo.io/templates/types/#base); the actual
[lookup precedence](https://gohugo.io/templates/lookup-order/) must still be
checked against the mounted template collection.

`tyse/resolve.html` is a proposed returning partial. Both outputs call it with
the current home Page. Its algorithm, in pseudocode, is:

```text
request = home.Site.Params.tyse.request
validate schema, required fields, supported policies, and active language
root = home.Site.GetPage(request.root)
require root to be the requested book section in this language

sequence = partial("book/pages.html", root)   # existing OINK sequence
eligible = non-root entries of sequence with no_print members excluded

if selection.mode == "include":
    require a nonempty, duplicate-free list of canonical page paths
    resolve every path in this language and require it to be eligible
    selected = eligible filtered by the requested paths, in sequence order
else if selection.mode == "all":
    selected = eligible
else:
    fail the assembly

if request.include_root_content:
    prepend the root body to selected

members = map selected Pages to records containing:
    page, path, source, role, title, authored number, assembly anchor

return request, root, members, eligible_paths = paths(eligible),
       a render-scope name, and validation status
```

Page lookup uses Hugo's [Site.GetPage](https://gohugo.io/methods/site/getpage/).
The resolver must distinguish “not found,” “wrong language,” “not a publication
member,” and “excluded from print.” It must not silently skip a misspelled
chapter path. An invalid result prevents a valid assembly/manifest from being
published; the concrete Hugo diagnostic and error-handling implementation is
still to be chosen.

OINK's `book/pages.html` is used only to obtain the unfiltered publication order.
Do not globally replace that partial with a filtered version: website navigation
also depends on the same ordering machinery. Selection belongs in the namespaced
TySE resolver.

For this request, the resolver returns one member, conceptually:

```yaml
path: /book/02-structure
source: book/02-structure.md
role: chapter
title: Understand the Structure
number: "2"
anchor: tyse-en-book-02-structure
# page: the corresponding Hugo Page object, used only inside templates
```

`source` is relative to the configured content root in this example. The anchor
is illustrative; the eventual encoder must be deterministic and collision-safe
across members and languages. It is not derived from the member's position in
the current selection.

Call the resolver directly at first. Repeating deterministic resolution for the
HTML and JSON outputs is acceptable; adding a shared cache before its complete
dependency and invalidation rules are understood is unnecessary. The same
request and Hugo build must resolve to the same ordered member records.

### 10.5 HTML assembly and the contents list

An illustrative `layouts/home.tyse.html`:

```go-html-template
{{- $ctx := partial "tyse/resolve.html" . -}}
{{- if $ctx.valid -}}
<!doctype html>
<html lang="{{ $ctx.request.language }}">
<head>
  <meta charset="utf-8">
  <title>{{ $ctx.root.Title }} — {{ $ctx.request.proof_id }}</title>
  <meta name="tyse-config-revision" content="{{ $ctx.request.config_revision }}">
  <meta name="tyse-page-template" content="{{ $ctx.request.page_template }}">
  <link rel="stylesheet" href="{{ "tyse/print.css" | relURL }}">
</head>
<body data-tyse-publication="{{ $ctx.request.publication_id }}">
  <header><p>{{ $ctx.root.Title }} — chapter proof</p></header>
  {{ if $ctx.request.toc }}{{ partial "tyse/toc.html" $ctx }}{{ end }}
  <main>
    {{ range $ctx.members }}
    <section id="{{ .anchor }}" data-tyse-source="{{ .path }}">
      <h1>{{ with .number }}{{ . }}. {{ end }}{{ .title }}</h1>
      {{ partial "tyse/member-content.html" (dict "context" $ctx "member" .) }}
    </section>
    {{ end }}
  </main>
</body>
</html>
{{- end -}}
```

And `layouts/_partials/tyse/toc.html`:

```go-html-template
<nav aria-label="Contents">
  <ul class="tyse-toc">
    {{ range .members }}
    <li><a href="#{{ .anchor }}">{{ with .number }}{{ . }}. {{ end }}{{ .title }}</a></li>
    {{ end }}
  </ul>
</nav>
```

Both loops receive the same members. Neither ranges over all of `/book` again.
The resulting contents entry reads **2. Understand the Structure**, regardless
of its being the only entry. The root's title is metadata; its body, including
the original `book-toc` shortcode, is not rendered in this proof.

An unordered list avoids introducing an automatic “1” alongside the authored
chapter number “2.” The print stylesheet can control the list's visual markers.

The stylesheet is an adapter-supplied input whose supported declarations need
to match TySE. The example does not import OINK's entire browser stylesheet or
claim that the `tyse-page-template` metadata is already an implemented loader
contract.

### 10.6 Rendering a member in a print context

`member-content.html` must render content in the originating chapter's Page
context while retaining the publication's print context. Calling ordinary
`$page.Content` from the home template is insufficient evidence that the desired
print shortcode/render-hook variants will be used.

A candidate rendering primitive is Hugo's named markup scope:

```go-html-template
{{- $ctx := .context -}}
{{- $member := .member -}}
{{- $rendered := ($member.page.Markup $ctx.scope).Render -}}
{{- partial "tyse/normalize-fragment.html" (dict
      "context" $ctx
      "member" $member
      "html" $rendered.Content) -}}
```

The resolver could assign a scope such as
`tyse:starter-book:en:example-r7`. Hugo documents
[named markup scopes](https://gohugo.io/methods/page/markup/) as separate rendering
and caching contexts; hooks and shortcodes can inspect
`hugo.Context.MarkupScope`. Including the publication, language, and configuration
revision distinguishes selection-sensitive variants. This does not replace
normal source/resource invalidation or identify a completed build.

The scope is only the routing mechanism. OINK's inspected print coordinator uses
page-store flags, so a new scope name does not automatically make its components
print-aware. The adapter needs scope-aware implementations or compatibility
delegation for the features it supports. Their intended contract is:

| Feature | Behavior in the TySE scope |
| --- | --- |
| Headings and code blocks | Emit static semantic content; preserve authored headings and code text |
| Images and resources | Resolve in the originating page context and publish/reference assets available to the renderer |
| Links | Resolve against the source page; map selected destinations into the assembly and apply the omitted-target policy |
| `book-toc` and similar lists | Consume the resolved publication members; suppress an authored contents list when the assembly already supplies it |
| Other shortcodes | Use a supported static representation or report the unsupported feature explicitly |

The ordinary website rendering must continue through its existing behavior.
Shared Page Store mutation must not be used as an unexamined switch between web
and TySE output. How to preserve/delegate OINK's original hooks when introducing
scope-aware overrides remains implementation work.

`normalize-fragment.html` is a proposed semantic normalization step, not an
existing Hugo function. It must namespace local IDs and update their references,
resolve source-relative URLs, and avoid changing identifiers inside code text.
For example, the chapter's `#map` heading could become
`#tyse-en-book-02-structure--map`. Reusing OINK's relevant partials or performing
this step in an external HTML processor are alternatives to evaluate. The
example does not claim that a general HTML rewrite is already available in
templates.

The current chapter exercises prose, headings, and a fenced code block. It does
not validate shortcodes, images, footnotes, or cross-chapter references. Those
contracts must be checked before generalizing the example to the whole book.

### 10.7 Manifest output and the renderer handoff

`layouts/home.tysemanifest.json` uses the same resolver and serializes only
plain member metadata, not Hugo Page objects:

```go-html-template
{{- $ctx := partial "tyse/resolve.html" . -}}
{{- if $ctx.valid -}}
  {{- $members := slice -}}
  {{- range $ctx.members -}}
    {{- $members = $members | append (dict
      "path" .path "source" .source "role" .role
      "title" .title "number" .number "anchor" .anchor) -}}
  {{- end -}}
  {{- $html := .OutputFormats.Get "tyse" -}}
  {{- dict
    "schema_version" 1
    "request" $ctx.request
    "resolution" (dict "eligible_paths" $ctx.eligible_paths)
    "html" $html.RelPermalink
    "styles" (slice ("tyse/print.css" | relURL))
    "members" $members
    | jsonify -}}
{{- end -}}
```

The resolver's validation contract includes the presence of the required output
formats. The manifest contains the resolved request and exactly the one member
shown above. A missing `tyse` output or invalid selection must not produce an
apparently valid empty manifest.

`resolution.eligible_paths` records the canonical ordered, eligible non-root
page paths from Hugo's resolver. Section 11.3 uses it to check selection and
order for both `include` and `all`, with root-body inclusion handled separately.
It is a proposed extension of the manifest contract, not an implemented output.

Under the sample site's simple URL setup, the intended staged files are
conceptually:

```text
<workDir>/hugo/
    _tyse/document.html
    _tyse/manifest.json
    tyse/print.css
    ...ordinary website output and published resources...
```

These paths remain unverified. The manifest obtains the HTML URL from
`OutputFormats`; the adapter maps it to the configured publication root rather
than assuming URLs equal filesystem paths. Template lookup and both output
locations are explicit prototype checks.

The fixed directory above describes one build. The committed listener protocol
in section 12 uses a fresh directory per build, so that later Hugo writes cannot
change the inputs of a running TySE job.

Section 11.3 specifies the one-shot version of that isolation and the checks on
the manifest, HTML, and captured resources before retaining a successful result.

The `styles` entry is a declared starting dependency, not a complete discovered
resource graph. The coordinator must resolve the HTML/CSS references and the
selected page-template/font resources before rendering. If it stages a separate
input package, it must preserve or consistently rewrite their URLs.

For a one-shot build, the adapter waits for Hugo's successful completion, checks
the request revision and expected member identities, and verifies that the HTML
and manifest agree. It then retains the assembly with its resources and build
identity. This is the stopping point for the first milestone. The eventual
renderer handoff additionally requires the complete fixed input package
described in section 12. The generated manifest's arrival alone is not permission
to read a potentially unfinished Hugo build.

### 10.8 What the example decides, and what it leaves open

This worked path fixes the following choices only for the example:

- One active English proof, routed through dedicated home outputs.
- Selection stored in adapter configuration and translated into Hugo parameters.
- One resolver supplying the body, contents list, and manifest.
- Chapter 2 retained as chapter 2, with the root body omitted.
- A separate print render context and explicit resource/identifier handling.

The first reviewable result would be an HTML document containing one member,
one contents entry, and the chapter's four existing content blocks: opening
prose, directory overview, navigation, and translations. Its manifest must name
only `/book/02-structure`, and the assembly must be identified as the chapter-2
proof. A future PDF must retain that identity; PDF generation is not an
acceptance condition for the first milestone.

The remaining technical questions are concrete: template installation and
lookup, scope-aware OINK compatibility, semantic normalization, actual output
paths, and the TySE page-template/resource contract. No code, generated overlay,
template package, or stylesheet has been created as part of this design example.

## 11. Possible CLI and module boundary

A CLI is a plausible first user interface. The Go module could expose reusable
operations for configuration and assembly, with the CLI calling those operations.
Output listening, typesetter invocation, and preview serving can be added later.
This is a working division of responsibilities, not a commitment to package
names, separate services, or a fixed executable.

The command name `tyse-hugo` below is only a placeholder. This table describes
possible capabilities; no commands have been implemented.

| Candidate command | Responsibility | Sequence |
| --- | --- | --- |
| `tyse-hugo inspect` | Explain the detected Hugo setup, available publication information, and current configuration/build status | First milestone |
| `tyse-hugo configure` | Set the current proof/print selection and save adapter settings; accept a whole publication or selected members | First milestone |
| `tyse-hugo hugo plan` | Construct exact overlay artifacts, stage and verify the candidate, and show changes, conflicts, and invocation | First milestone |
| `tyse-hugo hugo apply` | Recheck and select the verified plan's external artifacts for subsequent invocations | First milestone |
| `tyse-hugo assemble` | Run one finite Hugo build, validate the selected assembly, and retain its HTML, manifest, and resources | First milestone; no typesetter dependency |
| `tyse-hugo status` | Explain desired, planned, applied, and assembled state from retained records, including known mismatches | First milestone |
| `tyse-hugo watch` | Observe assembly status; later consume committed input generations or explicitly observe live output with weaker completion guarantees | After one-shot assembly; typesetter invocation remains deferred |
| `tyse-hugo build` | Assemble and invoke the typesetter to produce a PDF | Deferred until the typesetter CLI is available |
| `tyse-hugo serve` | Serve completed PDFs, a preview page, and current build status | Deferred |

`assemble` names the operation that ends before typesetting; `build` describes
the eventual end-to-end operation. These names are provisional, but their
different success conditions should remain explicit. Interactive selection and
command-line flags could both call the same configuration operations; choosing
a TUI framework is premature.

`watch` should be usable with a Hugo process started by the user. `serve` should
be usable for an already generated PDF without implicitly starting Hugo or a
watcher. A later convenience command such as `dev` could supervise all three,
but need not define their architecture now. Section 11.4 proposes explicit
configuration, planning, application, and assembly commands: saving intent does
not automatically perform the later stages.

### 11.1 First milestone: configure and assemble chapter 2

The smallest useful path is the existing English chapter-2 example, from saved
selection to validated HTML. It should work with the normal Hugo executable and
the external integration arrangement, without changing Hugo or swapping site
files. The proposed order is:

1. **Inspect the Hugo setup.** Identify the source directory, configuration
   files/directories, environment, language, outputs, and mounts. Keep the
   authored configuration distinct from the effective configuration used for
   an invocation. Report unsupported arrangements rather than silently
   flattening them. Section 9.6 defines the inspection snapshot and its evidence.
2. **Resolve the adapter request.** Read the publication and selected proof;
   validate the adapter configuration and assign its revision. For this example
   the request is `/book`, English, only `/book/02-structure`, with the root body
   omitted. Hugo's page model remains responsible for confirming that the page
   exists and is eligible for the publication; the adapter need not duplicate
   Hugo's Markdown/front-matter interpretation.
3. **Plan and materialize the integration.** Generate the selection parameters,
   output declarations, and external mounts. Preserve the existing outputs and
   mounts as described in sections 9.5 and 10. Follow section 9.7's plan/verify/apply
   sequence and show the effective changes and exact Hugo invocation. A staged
   or applied overlay is not evidence that Hugo has used it for an assembly.
4. **Assemble once.** Run Hugo to completion in a fresh destination outside the
   site's authored tree. Keep diagnostics and build identity. A failed process
   or invalid assembly produces no successful result for the current request.
5. **Validate and retain the result.** Check the manifest against the request
   and HTML, retain the required Hugo-produced resources and their URL mapping,
   and report the assembly location and any unresolved dependencies. No
   typesetter or preview server is launched.

Section 11.3 defines the execution, validation, and result-publication contract
for steps 4 and 5.

The first successful result should demonstrate all of these conditions:

- The manifest contains exactly `/book/02-structure` in English and the applied
  configuration revision matches the requested revision.
- The HTML contains one chapter body and one contents entry, preserves authored
  chapter number 2, and omits the root body and other chapter bodies.
- The chapter's assembly anchor, headings, and local links agree; referenced
  assembly styles/resources resolve using the documented output mapping.
- The original website outputs remain enabled and proof selection is confined
  to the dedicated assembly; ordinary content membership is unchanged.
- Switching between the full book and chapter 2 leaves no stale members in the
  selected assembly. Missing selections and missing required assembly resources
  produce diagnostics, not an apparently successful empty or partial result.

### 11.2 Assembly validation and the later renderer contract

The current result means **Hugo assembly complete**, not **TySE rendering
verified**. It can be checked by inspecting HTML, manifest, dependencies, and
diagnostics. This does not require a mock renderer or a PDF viewer, and browser
presentation would not establish TySE's eventual pagination behavior.

Physical design choices such as `pageTemplate: book-a5` can remain in the
request and manifest. Until the typesetter contract is defined, retain these
values as requested settings and report their validation as pending; do not
claim that the template exists or that its fonts are available. Keep these
pending renderer checks separate from missing HTML/CSS/image dependencies that
the assembly stage can already detect.

Section 12's full ready record requires capture of every rendering input,
including externally managed fonts, page templates, and renderer settings.
An initial assembly with that contract still unresolved must not publish such a
record or claim to be ready for automatic typesetting. Its retained output and
manifest are enough to review and develop the front of the pipeline. Once the
typesetter CLI and resource contract are available, the adapter can complete
that package and add invocation without changing publication-selection rules.

### 11.3 One-shot assembly: execute, validate, and retain

One-shot assembly consumes a verified `OverlayPlan` and ends with a validated
assembly artifact. It does not merely forward Hugo's exit status. Success means
that the requested selection, emitted manifest, static HTML, and required
published resources agree under a declared validation profile. It does not
mean that TySE has accepted or paginated the document.

The proposed sequence is:

```mermaid
flowchart LR
    P[Verified plan] --> L[Bind launch and fresh destination]
    L --> H[Run finite Hugo process]
    H --> V[Validate manifest and HTML]
    V --> R[Capture and validate resource dependencies]
    R --> A[Finalize assembly artifact]
    A --> C{Still the requested result?}
    C -->|Yes| U[Update current assembly reference]
    C -->|No| S[Retain as superseded]
```

Every failed stage produces diagnostics and leaves the previous successful
assembly reference intact. No listener or typesetter is required for this path.

#### 11.3.1 Bind the verified plan to a launch

Take the explicitly selected verified plan or the current applied plan, then
record the requested run's identity. Recheck the plan's base/context fingerprints,
overlay bytes, package inventory, and required files. A stale or blocked plan
cannot be repaired by quietly changing arguments during launch; return to
inspection/planning when its semantic inputs have changed.

Allocate a unique generation, for example `g17`, and an initially empty Hugo
destination owned only by this invocation. Keep it outside the site's authored
and mounted source trees, including external mounts. Do not share it with a
server or reuse an earlier generation. Hugo normally leaves existing destination
files in place, so freshness must come from this allocation, not from assumptions
about cleanup. [Hugo's build/output behavior](https://gohugo.io/getting-started/usage/#build-your-project)
documents that distinction.

The launch record binds the plan ID, configuration revision, executable/version,
working directory, argument vector, captured environment identity, destination,
clock policy, and generation. The generation belongs to this adapter record;
do not patch a build nonce into the already verified overlay. A fresh exclusive
destination and the recorded process establish which invocation produced the
files. A timestamp or configuration revision inside an output alone would not.

Bind the destination according to the plan's allocation rule and account for
the corresponding effective-path changes as required by section 9.7. Recheck
configuration with the final supported invocation context when needed. Preserve
the inspected environment and content policies, including draft/future/expired
settings; do not enable extra content to make an otherwise missing chapter appear.

For the running example, an illustrative command rendering is:

```sh
hugo build \
  --source /Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs \
  --config hugo.yaml,/tmp/tyse-chapter-2/plans/example-p7/hugo.tyse.yaml \
  --configDir config --environment development \
  --destination /tmp/tyse-chapter-2/builds/g17/hugo \
  --watch=false --renderToMemory=false
```

This is not a complete replacement for the plan's captured working directory,
environment, executable identity, or other relevant arguments, and has not been
run. The finite-build and disk-output requirements must already be compatible
with the plan. Hugo exposes these controls through its
[`build` command](https://gohugo.io/commands/hugo_build/).

#### 11.3.2 Supervise the process and accept its completion

Launch the executable directly with the argument vector, not through an
implicitly constructed shell command. Respect Hugo's build-lock coordination.
Capture stdout, stderr, exit status, and timing for the run, with bounded log
handling and useful file/source references in diagnostics. Do not use a console
message or a filesystem event as a completion signal.

Wait for the finite process to terminate. Nonzero exit, launch failure,
cancellation, or timeout ends the run without accepting any output, even if a
parseable manifest has appeared. On cancellation, stop and wait for processes
that can still write before inspecting or cleaning their destination. Preserve
partial artifacts for diagnosis according to a retention policy; do not present
them as an assembly.

A zero exit permits validation to begin. It is not proof that the required home
outputs ran or that all referenced resources were published. Keep Hugo warnings
as diagnostics; adapter contract violations are errors independently of Hugo's
exit code. Do not infer success by filtering the logs for the word “error.”

Recheck bound configuration, overlay, and integration-package identities after
the run and before final publication. Their change invalidates this result for
the verified plan. Record source-consistency coverage separately: a build from
live Markdown is not an atomic source snapshot. Detected content changes should
prevent promotion and request a new run, but limited observation must not be
reported as proof that no source changed. A full source-snapshot policy remains
a later reproducibility decision.

#### 11.3.3 Locate and validate the manifest

The plan/package contract needs an **assembly locator**: the target language's
publication-root mapping and the expected manifest location. For the simple
chapter-2 routing this is `_tyse/manifest.json` under the fresh Hugo destination.
Other URL arrangements need their own verified mapping. If a location cannot
be determined by the supported routing contract, report that limitation rather
than searching for any JSON file that resembles a manifest. Never fall back to
OINK's ordinary `print` output or a previous build directory.

Parse the manifest strictly under the supported schema. Reject malformed or
truncated JSON, ambiguous duplicate keys, missing required fields, invalid
types, unsupported schema versions, and inconsistent member records. Preserve
diagnostic locations. Unknown extensions need an explicit versioning rule;
unknown selection semantics must not be silently ignored.

Compare the complete normalized `request` with the plan, including revision,
publication/proof identity, root, language, selection, ordering, root-body,
numbering, contents, reference, and requested page-template policies. An echoed
revision with a different chapter list is still a failure.

Use the resolver evidence proposed in section 10.7 to check membership:

1. Require `resolution.eligible_paths` to be a unique, ordered list of canonical
   non-root page paths reported by Hugo for this publication and language.
   For the initial section-based publication, also check logical path boundaries
   against the requested root; `/book-other` is not a descendant of `/book`.
2. For `include`, require every requested path to be eligible and filter that
   canonical list by the requested set. Do not reorder by the include-list order.
   For `all`, use the entire eligible list.
3. If root-body inclusion is requested, prepend exactly one root member with
   the declared root path and role; otherwise require its absence.
4. Require the manifest's ordered member paths to equal this expected sequence,
   with unique member anchors and complete source/title/role/number metadata.

An empty final member sequence is an error for the first assembly profile.

Hugo and the integration resolver remain authoritative for page eligibility and
navigation order. This check verifies selection against their reported catalog;
it does not independently prove that the resolver discovered every source page.
Prototype fixtures must validate that resolver behavior. A manifest containing
only selected members cannot establish the completeness of an `all` selection
merely by agreeing with its HTML.

Member `source` fields are diagnostic identities, not arbitrary paths for the
adapter to open or copy. Missing/ineligible pages must be reported by the Hugo
resolver, not silently skipped or recovered through direct Markdown parsing.
Resource discovery starts from the validated HTML entry and declared styles.

#### 11.3.4 Validate the HTML against the manifest

Resolve the manifest's `html` URL through the publication mapping, then parse
the resulting HTML as a document. Require the entry to agree with the plan's
supported output route; do not accept any HTML file merely because it lies in
the destination. Use a DOM/HTML parser rather than matching
strings or treating every heading as a chapter. HTML parsers can recover from
broken markup; successful parsing alone is insufficient. Report malformed
assembly structure instead of silently accepting a repaired but different tree.

The initial template contract should require:

- The expected document envelope, character encoding, language, publication
  marker, configuration-revision marker, and requested page-template marker.
- One assembly `main` whose member wrappers carry the reserved source-path and
  anchor attributes shown in section 10.5. Their order and count must exactly
  match the manifest; reject extra, missing, duplicate, or nested member markers.
  Only defined assembly structures may occur outside those wrappers within `main`.
- Member title/number headings agreeing with manifest metadata after defined
  text normalization. The single selected chapter remains numbered 2.
- Exactly the generated contents list required by the request, with member
  links in the same order and pointing to the matching anchors; no generated
  list when `toc` is false. An authored contents shortcode needs the same
  integration contract, as discussed in section 7.1.
- Unique document IDs and resolvable local fragment links, including normalized
  heading and footnote targets. Code samples containing literal HTML or `#map`
  text are content, not links to rewrite or validate.
- Agreement between the manifest's declared styles and the HTML's required
  stylesheet links, allowing only profile-defined additional inline styles.

These are structural and cross-output consistency checks. They do not prove
that every sentence was transformed correctly, that a stylesheet produces the
intended layout, or that TySE supports every CSS property. The selected package's
resolver/render hooks and later integration fixtures carry those responsibilities.

The first assembly profile is static. A script-dependent widget, iframe, or
unsupported embedded feature needs a static representation or an explicit
unsupported-feature result; validation must not execute it to obtain content.
Ordinary website hyperlinks, including links to omitted chapters under the
`website` policy, are navigation references rather than rendering dependencies.
Record them without fetching their targets. Local target integrity can be
checked; remote availability and cross-chapter semantic resolution must not be
claimed without the corresponding resolver evidence.

#### 11.3.5 Resolve and capture the resource dependencies

Treat resource closure as a graph rooted at the HTML and declared styles. The
discovery profile must say which static HTML, CSS, and image constructs it can
inspect. Missing support must remain a diagnostic; a successful scan of only
`img[src]` and the manifest's `styles` is not a complete dependency claim.

An unsupported construct that prevents enumeration or capture of required
dependencies blocks acceptance. This differs from a CSS layout feature whose
resource references can be captured but whose eventual TySE rendering remains
unverified. The result must distinguish those two limitations.

| Reference kind | Proposed treatment |
| --- | --- |
| HTML stylesheet/image references and supported `srcset` candidates | Parse with their proper syntax, resolve against the document URL, and capture the referenced local files |
| External CSS `@import` and `url(...)` dependencies | Parse recursively using the containing stylesheet's URL as base, including referenced images and font files |
| Inline CSS/style attributes | Inspect with the document's URL context; include their supported dependencies |
| Fragment-only references | Validate against the appropriate document/resource targets; do not turn them into filesystem filenames |
| Supported SVG or other nested resource formats | Inspect their own references recursively, or reject them as unsupported until that coverage exists |
| Embedded `data:` resources | Decode and validate supported types as embedded bytes, with no external fetch |
| Website hyperlinks | Record separately; do not pull the linked website into the assembly |
| Remote rendering resources, runtime URLs, or references outside the declared local mapping | Fail closure for the initial profile; require prior Hugo publication or a future explicit capture policy |

Resolve URLs using the [HTML document-base rules](https://html.spec.whatwg.org/multipage/urls-and-fetching.html#document-base-urls)
and [CSS URL rules](https://www.w3.org/TR/css-values-4/#urls), rather than joining
URL strings to directories. In particular, relative URLs in an external CSS
file are relative to that stylesheet. A `<base>` element must be accounted for
or rejected by the profile; it cannot be ignored.

The URL-to-file resolver should map a configured publication origin and path
prefix to this generation's output root. A root-relative or same-origin
absolute URL may therefore identify a local output even when its spelling
resembles a web request. Preserve language/site prefixes and apply explicit
rules for percent encoding, queries, and fragments. Queries that are merely
static-file cache keys can map to the same bytes under a declared policy; an
unresolved dynamic query is not permission to fetch a server response.

After URL normalization, require the resolved real file to stay within the
declared publication/resource roots. Do not allow traversal or symlinks to
silently read changing source files outside the package. Detect missing files,
unreadable paths, URL-to-file ambiguities, and inappropriate resource types.
Use visited-resource identities and explicit size/depth limits for recursive
discovery; a cycle must not cause an endless scan or a false success.

Inspect all supported declared candidates conservatively, including CSS import
branches and image candidates, rather than trying to predict the renderer's
viewport or font choice. Capture referenced font files as bytes; system-font
selection, `local()` font lookup, glyph coverage, shaping, and the fonts implied
by `book-a5` remain renderer checks. These deferred checks do not excuse a
missing file explicitly required by the assembly's own CSS.

The collector must not repair broken URLs by guessing a file in `content/` or
`assets/`. Hugo is responsible for publishing the selected resources, including
any transformations. Its [page-resource publishing rules](https://gohugo.io/content-management/page-resources/#publishing)
can affect whether a file appears in the destination. An unpublished resource
is a useful assembly diagnostic, not a reason to copy a potentially different
source file after Hugo exits.

For unchanged static integration files such as `tyse/print.css`, compare the
published bytes with the verified package inventory. This detects a different
mounted file winning the same path. Hugo-transformed resources have their own
generated bytes and inventory entries; their hashes are not expected to equal
the original source file's hash.

Copy the closure into a private assembly package while hashing the exact bytes
copied. Preserve the relevant publication-relative directory structure and
record the URL mapping so relative references keep their meaning. Validate the
captured HTML/manifest/resources, not merely the originals before copying.
An initial collector should avoid URL rewriting; a later rewriting collector
must revalidate the rewritten result and retain its transformation provenance.
No published artifact may depend on hard links or symlinks to mutable files.

#### 11.3.6 Record the result and publish only validated assemblies

The proposed retained layout is:

```text
<workDir>/
    builds/g17/
        launch.json
        hugo/                         Raw Hugo output for this invocation
        stdout.log
        stderr.log
    assemblies/g17/
        publication/
            _tyse/document.html
            _tyse/manifest.json
            tyse/print.css
            ...captured dependencies, at their publication-relative paths...
        inventory.json
        result.json
    state/current-assembly.json       Reference to the current validated result
```

This refines section 6's generic staging sketch. Build the package in a private
temporary location, finalize its files, and publish its generation directory
only when complete. The raw Hugo tree may contain the normal website, blog,
and other book chapters; their presence is expected and is not evidence that
they belong to the selected assembly. Membership checks apply to the dedicated
HTML/manifest, and capture follows resource dependencies, not all output files.

A proposed `AssemblyResult` records:

| Part | Evidence |
| --- | --- |
| Run identity | Generation, plan ID, request revision, publication/proof/language, executable/version, launch context, and process result |
| Assembly | Validated ordered members, HTML and manifest paths, entry URLs, and publication mapping |
| Inventory | Captured file paths, sizes, digests, resource kinds, and the references that required them |
| Validation | Profile/schema version, passed/failed checks, diagnostics with member/file/URL context, and dependency-discovery coverage |
| Limits | Source-consistency coverage and deferred renderer checks, including the requested page-template/font resolution |

The inventory hashes the captured publication files. Result/inventory bookkeeping
must not introduce circular self-hashes. Store enough launch and validation
evidence to explain the result even if raw-output retention later expires.

Execution can end as failed, cancelled, timed out, invalidated, or validated;
being validated is separate from being the current displayed/selected result.
Before atomically updating `current-assembly.json`, serialize a freshness check
against the latest requested run, proof revision, and selected plan. A validated
older run may be retained as superseded but cannot displace newer work, even if
that newer work fails. A failed run leaves the last validated assembly available
under its original identity, with current failure/pending status reported apart
from that immutable result.

CLI success should mean that the invocation produced a validated assembly,
and its report must also say whether it was promoted or superseded. Errors need
a phase and reason, such as `manifest/request mismatch`, `html/duplicate anchor`,
or `resource/missing stylesheet`, with the referring member or URL where known.
Section 11.4 proposes adapter exit codes. No stage should report success merely
because a partial output directory exists.

`current-assembly.json` is an assembly result reference. It is **not** section
12's renderer-ready record and must not trigger TySE. A later renderer handoff
adds its complete resource/settings contract to this validated front-end result.
No PDF or preview server is part of this milestone.

#### 11.3.7 Chapter-2 acceptance example

For `example-p7` / `example-r7`, generation `g17` should pass only when:

1. The recorded finite Hugo invocation exits successfully and bound plan inputs
   remain valid.
2. The expected manifest describes the complete chapter-2 request. Its eligible
   catalog, filtered by `/book/02-structure`, yields exactly that one non-root
   member, with the expected source identity and authored number 2.
3. The captured HTML has one matching member wrapper and one contents link to
   `tyse-en-book-02-structure`, with the root body and other chapter bodies absent.
   The normalized headings and local fragments agree.
4. The HTML/manifest both identify the package stylesheet, and its captured bytes
   and any dependencies pass the resource profile. The chapter's lack of images
   does not establish that the stylesheet has no dependencies.
5. The finalized inventory/result describe those exact captured bytes, with
   source-consistency and renderer limitations stated. Promotion occurs only if
   this is still the requested result.

A fixture should additionally confirm the chapter's prose, structure headings,
and code block survive Hugo rendering; the generic validator need not hard-code
those sentences. Missing CSS, an extra chapter wrapper, an incorrect revision,
or a valid-looking manifest left by a failed process all prevent acceptance.
`book-a5` remains a requested design choice, not a verified typesetting resource.

### 11.4 CLI workflow: configure, inspect, plan, apply, assemble

The first CLI should expose the stages already designed, with predictable
effects and no dependence on an interactive wizard. The working executable name
remains `tyse-hugo`. Every command, flag, and transcript in this section is a
proposal, not an available interface or a command executed during this work.

#### 11.4.1 Addressing a site and keeping its state

Use `--adapter-config PATH` to select the adapter settings. This name avoids
confusing that file with Hugo's own configuration. As an initial convenience,
omitting it selects only `./tyse.yaml`; do not search parent directories or guess
which neighboring Hugo site the user intended. Except for initial configuration,
a missing adapter file produces an error showing the path searched.

For this first workflow, keep the section 10.2 combined settings file: Hugo
context, publications, named proofs, and `active.proof`. Store inspections,
plans, launch records, and assembly results under its `workDir`. The settings
file expresses desired state; `state/active-plan.json` and
`state/current-assembly.json` express applied and successfully assembled state.
A later split between shared publication definitions and local session settings
should preserve these distinctions.

The proposal uses these path rules:

- An explicitly supplied adapter-config path is relative to the CLI's current
  directory. Saved site/work/package paths are interpreted relative to that
  adapter file; `configure` resolves path-valued CLI arguments at command time
  and saves an unambiguous representation.
- Hugo config-file names and its config-directory setting retain the source-
  relative meaning used by the inspected invocation. Logical page paths such
  as `/book/02-structure` are Hugo identities, not filesystem filenames.
- The CLI launches Hugo in the recorded site working directory, regardless of
  where the author runs the adapter. Commands display the selected site and
  adapter file so that the target is evident.

`configure site` may create a new adapter file and its explicitly named parent
directory. It does not initialize a Hugo site or install the integration package.
The examples use an external workspace, keeping authored site files untouched.
Defaults are `hugo` resolved through `PATH` at inspection and automatic Hugo
config discovery unless an ordered file list is supplied. Require an explicit
source, environment, and work directory during first setup; later commands
inherit the saved context. Record the resolved executable/version in the
inspection and plan.

#### 11.4.2 Commands and their effects

| Proposed command | Result and permitted effects |
| --- | --- |
| `configure site ...` | Create/update the saved Hugo context, workspace, and integration-package location |
| `configure publication NAME ...` | Create/update a publication definition; dependent proofs are reevaluated against it |
| `configure proof NAME ...` | Create/update a named proof profile without selecting it merely because it was edited |
| `configure use NAME` | Save that profile as the desired active proof |
| `configure show` | Display saved settings and the resolved desired request, with pending Hugo/renderer checks identified |
| `inspect` | Perform section 9.6's inspection and retain its snapshot; report effective settings, evidence, and planning coverage |
| `inspect --source-only` | Inspect available source declarations without launching Hugo; explicitly report effective resolution as unverified |
| `hugo plan` | Use the active proof and a fresh compatible inspection to construct, stage, and verify a candidate; report its plan ID |
| `hugo plan show PLAN_ID` | Read a recorded plan, its changes/artifact locations, verification evidence, and limitations; no new probe or activation |
| `hugo apply PLAN_ID` | Recheck and select exactly that verified plan in adapter state; the explicit ID is required |
| `assemble` | Run and validate one assembly from the currently applied plan, provided it still matches the desired request and context |
| `status` | Explain desired, inspected, planned, applied, and assembled state from local records |

`hugo plan` can reuse a compatible snapshot after checking freshness, or run the
required inspection when none is usable. Thus a separate `inspect` is useful
for understanding the site, but is not a mandatory extra step before every
plan. The command stages only external candidate artifacts; it neither applies
the plan nor assembles the site. Its normal successful result is a verified
plan. An unresolved prerequisite produces a blocked result with diagnostics,
not an apparently applicable plan ID.

`inspect` needs only the configured site context; a publication or active proof
is not required to inspect languages, outputs, modules, and mounts. Without a
selected proof, it reports the site-level inspection scope explicitly. Actual
chapter availability remains a page-model/assembly check.

`hugo apply PLAN_ID` itself expresses the instruction to apply that plan; no
additional confirmation dialog is needed. It rejects a stale, blocked, or
unverified plan and does not regenerate different bytes under the same ID.
Repeating application of the same still-valid plan is an idempotent success.
There is no implicit “latest plan” selection and no initial `--force` escape
that bypasses verification or ownership checks.

`assemble` does not implicitly configure, plan, or apply. If the desired proof
has changed since application, it fails before launching Hugo and explains the
next step. It does not quietly run the old proof. The first CLI deliberately
uses the applied plan; section 11.3's underlying assembly operation can still
accept an explicit verified plan as a module API. Historical-plan execution can
be designed later without making the default command ambiguous.

Context-changing options belong to `configure site`, not to late `apply` or
`assemble` overrides. Initially there is no arbitrary Hugo-argument passthrough.
An operational `--timeout` on inspection/planning/assembly may bound execution
without changing the proof's content policy; record it in the operation result.

#### 11.4.3 Configuring publications and proofs

The proposed configuration commands accept typed options corresponding to the
adapter schema, not arbitrary Hugo keys:

| Scope | Representative options and semantics |
| --- | --- |
| Site | `--source`, `--hugo-executable`, repeated `--hugo-config`, `--hugo-config-dir`, `--environment`, `--work-dir`, `--integration-dir` |
| Process environment | Repeated `--set-env NAME=VALUE`, `--unset-env NAME`, and `--inherit-env NAME`, updating explicit child-process overrides; conflicting instructions for one name in the same command are an error |
| Publication | `--root`, `--language`, `--order`, `--chapter-numbers`, `--root-content include\|omit`, and `--page-template` |
| Proof | `--publication`, either repeated `--include PATH` or `--all`, `--root-content include\|omit\|inherit`, `--toc=true\|false`, and `--omitted-references` |

Creating a publication requires its root and language; creating a proof requires
an existing publication and an explicit selection. The supported book profile
can default to navigation order, authored numbering, and included root content
at publication level, with contents enabled and website links for omitted targets
at proof level. Display the resolved values after configuration; these defaults
are proposed adapter choices, not inferred Hugo behavior. The root-content
default for a proof is inheritance. `--page-template` records intent without
requiring the future typesetter to exist.

On an existing object, omitted options retain its existing values. A supplied
list option replaces that whole list: two `--include` occurrences specify the
new complete selection, rather than appending to yesterday's chapters. Likewise,
supplying `--hugo-config` entries replaces the ordered explicit config-file list.
A proposed `--hugo-config-auto` clears that explicit list and requests discovery;
it is mutually exclusive with `--hugo-config`.

`--all` removes the proof's include list and records an explicit all-selection;
using `--include` removes that all-selection. In the illustrative adapter YAML,
this can be represented as mutually exclusive `all: true` and `include: [...]`.
An empty include list never means all. Duplicate paths or simultaneous `--all`
and `--include` are errors. Path existence and eligibility remain assembly checks.

`--root-content include`/`omit` writes the corresponding `includeRootContent`
boolean. On a proof, `inherit` removes that override so the publication decides.
Do not use a generic “unset” operation that could accidentally erase unrelated
settings. `configure use NAME` changes the active profile; editing another
profile alone does not switch the user's current work.

Configuration validates the new settings before atomically saving them and
checks for concurrent/manual edits. On failure it leaves the previous file
intact. CLI editing and hand editing use the same schema and resolution rules;
preserve unrelated settings and comments where the supported editing mechanism
allows, and report unsupported edits rather than silently flattening the file.
Changes to an active profile, its publication, or its Hugo context make older
plans ineligible for that desired request. Editing an unrelated unused profile
need not invalidate an otherwise equivalent plan; semantic dependencies decide.
Use the whole settings-file revision to protect configuration edits, and the
resolved relevant settings to decide plan compatibility; these identities serve
different purposes.

For explicit process overrides, a possible saved shape is
`hugo.processEnvironment.set` plus `hugo.processEnvironment.unset`. Other values
are inherited according to the inspection policy. Setting a name removes its
previous unset instruction; unsetting removes its stored value. `--inherit-env`
removes both overrides for that name. Subsequent commands must
reestablish the plan's bound execution context or report a mismatch; they must
not silently adopt a changed module replacement. Reports redact private values
as in section 9.6. A convenient `--set-env` flag does not imply that every
credential should be persisted in an adapter file.

#### 11.4.4 Worked first-use sequence

The following assumes an existing Hugo site and an available compatible external
integration package. No such package has been created by this design work. The
environment settings deliberately select the declared OINK dependency rather
than the Makefile's sibling-checkout replacement; a different choice should be
configured explicitly.

```sh
tyse-hugo --adapter-config /tmp/tyse-chapter-2/tyse.yaml configure site \
  --source /Users/npi/Documents/privat/Sprache/Blog/TySE/tyse-docs \
  --hugo-config hugo.yaml \
  --environment development \
  --work-dir /tmp/tyse-chapter-2 \
  --integration-dir /tmp/tyse-adapter-files \
  --unset-env HUGO_MODULE_REPLACEMENTS \
  --set-env HUGO_MODULE_WORKSPACE=off \
  --set-env GOWORK=off

cd /tmp/tyse-chapter-2

tyse-hugo configure publication starter-book \
  --root /book --language en --order navigation \
  --chapter-numbers authored --root-content include \
  --page-template book-a5

tyse-hugo configure proof chapter-2 \
  --publication starter-book --include /book/02-structure \
  --root-content omit --toc=true --omitted-references website

tyse-hugo configure use chapter-2
tyse-hugo inspect
tyse-hugo hugo plan
```

At this point an illustrative planning result might be:

```text
Plan example-p7: verified, not applied
Desired proof: chapter-2 (starter-book, en)
Selection: /book/02-structure; root body omitted
Configuration revision: example-r7
Overlay: /tmp/tyse-chapter-2/plans/example-p7/hugo.tyse.yaml
Changes: resolved request, two output formats, home outputs, external mounts
Pending: page-model/HTML/resource validation during assembly; typesetting deferred
Next: tyse-hugo hugo apply example-p7
```

The IDs are illustrative; real commands use the ID returned by planning. The
review should offer the before/after details and exact generated overlay from
section 9.7. A proposed `--details` flag on `hugo plan` or `hugo plan show` exposes
the complete request, preserved mount lists, and artifact contents alongside the
normal concise summary.

```sh
tyse-hugo hugo plan show example-p7 --details
tyse-hugo hugo apply example-p7
tyse-hugo assemble
tyse-hugo status
```

Application reports that the plan is selected for subsequent assembly; it does
not claim a Hugo build occurred. Successful assembly reports the generation,
member count/selection, HTML/manifest/resource locations, validation coverage,
and whether the result became current. It labels the result as an assembled
document, with typesetting deferred. There is no PDF path or preview URL.

#### 11.4.5 Change the proof without carrying stale selection forward

Keep the chapter-2 profile and create a full-book profile:

```sh
tyse-hugo configure proof whole-book \
  --publication starter-book --all --root-content inherit
tyse-hugo configure use whole-book
tyse-hugo hugo plan
tyse-hugo hugo apply example-p8
tyse-hugo assemble
```

Here `example-p8` stands for the verified ID returned by that planning command.
Root content follows the publication's included-root policy. A later
`configure use chapter-2` restores the saved selection; planning may reuse an
equivalent still-valid plan, but must check its current inputs before offering
it for application. Returning to a profile does not make an old plan valid by
name alone.

To select multiple chapters, supply one `--include` per logical path when
creating or updating a proof. The adapter reports their canonical publication
order only after Hugo resolves it. The CLI must describe these as content
selections; it offers no page-range argument or promise of preserved pagination.

The first CLI has no shortcut that silently combines configuration, application,
and building. Repeated workflows can be scripted through the explicit commands.
A later convenience command can compose the same operations with clearly
stated effects, once the basic workflow is established.

#### 11.4.6 Status and failure recovery

`status` reads the settings and retained records without launching Hugo. It
reports the most recent inspection/verification time and any known mismatch;
it must not imply that cached records establish current external-input freshness.
Use `inspect` or the inspection performed by `hugo plan` to recheck the context.

For example, immediately after selecting the full book but before planning it,
the status could read:

```text
Desired:     whole-book (saved)
Inspection:  example-s7 (last resolved; freshness not rechecked)
Plan:        example-p7 (verified for chapter-2; not eligible for desired proof)
Applied:     example-p7 (chapter-2; does not match desired proof)
Assembly:    g17 (validated chapter-2; retained from earlier request)
Next:        tyse-hugo hugo plan
```

Application status is adapter state, not evidence that an independently started
Hugo server has reloaded anything. Assembly status comes from the actual run and
validation receipt. Keep the last validated result visible in reports even when
the current desired proof has no successful result, identifying that difference.

Diagnostics should explain the failure, identify the affected file/key/member
where known, and provide a next action without executing it automatically:

| Situation | Result and suggested next step |
| --- | --- |
| No desired proof | Show available named profiles and suggest `configure use NAME` |
| Source-only inspection or missing package | Explain the missing resolution/prerequisite; do not imply an applicable overlay exists |
| Plan no longer matches settings/context | Preserve existing applied state; suggest inspecting the changed input and running `hugo plan` |
| `assemble` has no matching applied plan | Stop before Hugo; show the matching verified plan ID if available, otherwise suggest planning |
| Hugo fails | Report its exit/diagnostics and retained log location; preserve the last validated assembly |
| HTML/manifest/resource validation fails | Report the validation phase and referring member/URL; retain diagnostic artifacts without marking them successful |
| A newer request supersedes this run | Report the validated generation as superseded and identify the current request; do not promote the old result |

Commands are noninteractive by default. Missing required information produces
usage guidance rather than an unexpected prompt. Applying a named plan or saving
configuration needs no second approval question. The operations remain subject
to the concrete ownership/freshness checks already specified; a failure is a
diagnostic, not an invitation to bypass those checks with a blanket confirmation.

#### 11.4.7 Output and scripting contract

Default text output should lead with the outcome, then the selected proof,
relevant plan/generation IDs, artifact paths, limitations, and a concise next
step. Progress and Hugo diagnostics belong on stderr. A proposed global
`--format json` returns one versioned result object on stdout, including for
ordinary command failures; no progress text or Hugo stdout may corrupt it.

For example, `tyse-hugo --format json assemble` might eventually return:

```json
{
  "schema_version": 1,
  "command": "assemble",
  "status": "validated",
  "plan_id": "example-p7",
  "config_revision": "example-r7",
  "generation": "g17",
  "publication_id": "starter-book",
  "proof_id": "chapter-2",
  "promotion": "current",
  "artifacts": {
    "html": "/tmp/tyse-chapter-2/assemblies/g17/publication/_tyse/document.html",
    "manifest": "/tmp/tyse-chapter-2/assemblies/g17/publication/_tyse/manifest.json",
    "inventory": "/tmp/tyse-chapter-2/assemblies/g17/inventory.json",
    "result": "/tmp/tyse-chapter-2/assemblies/g17/result.json"
  },
  "deferred_checks": ["typesetter page template", "font selection", "pagination"]
}
```

This is an illustrative result shape, not an actual successful run. Failure
objects should carry structured diagnostic codes, phase, message, source/URL
references where available, and suggested next actions. Preserve Hugo's original
exit status as a field; it is distinct from the adapter's overall exit status.
Do not expose captured environment secrets in either output mode.

Proposed adapter exit statuses are:

| Code | Meaning |
| --- | --- |
| `0` | The requested command completed with its declared result |
| `1` | Unexpected adapter failure |
| `2` | Invalid command arguments or adapter configuration/request |
| `3` | Missing prerequisite, unsupported context, stale plan, or configuration/ownership conflict |
| `4` | Hugo could not be launched or a required probe/build failed |
| `5` | Hugo finished, but assembly validation failed |
| `6` | Adapter artifact/state I/O failure |
| `124` | Operation timeout |
| `130` | User cancellation |

For `hugo plan`, ordinary success means a verified plan; a blocked/draft candidate
is not an exit-zero planning result. `hugo plan show` can successfully display a
blocked record because its requested operation is reading that record.
`inspect --source-only` can succeed at source inspection while reporting no
effective resolution. A full inspection can also succeed while identifying an
unsupported planning case; scripts must inspect its capability fields.
For `assemble`, zero means a validated artifact exists; `promotion` distinguishes
current from superseded, as required by section 11.3. A script requiring the
current proof must check that field as well as the exit status.

The CLI should call shared configuration, inspection, planning, application,
and assembly operations in the Go module. It should not invoke its own commands
through shell scripts to connect stages. **Decision (2026-12-03): use
[urfave/cli v3](https://github.com/urfave/cli) for the CLI when P6 is implemented.**
JSON schema details, environment snapshot storage, and eventual convenience
commands remain implementation decisions. No TUI, watcher, typesetter command, or PDF
server is needed to validate this initial interface.

## 12. Output listener and PDF preview lifecycle

**Sequencing:** retain this design for the later integration. The current
milestone is section 11.3's one-shot assembly. Completion detection and fixed
inputs still guide that work; a persistent listener follows it, and typesetter
jobs and PDF preview remain deferred until a runnable typesetter CLI exists.

The listener consumes Hugo's generated print assemblies and their dependencies.
It does not independently interpret Markdown. Its first responsibility is to
decide which inputs may safely be handed to TySE; rendering and preview refresh
come after that decision.

The proposed distinction is between **observing output activity** and
**accepting a completed input generation**. A filesystem notification is a reason
to investigate, not proof that Hugo has finished successfully.

**Hugo remains unchanged.** Both modes below use the ordinary Hugo executable.
Watching, process supervision, completion records, input capture, and PDF
publication belong to `hugo-adapter` or an external build wrapper. They require
no Hugo patch, internal API integration, or new callback inside Hugo. The source
inspection below only establishes which existing signals we can rely on.

### 12.1 Available signals and their limits

The installed Hugo server/build help, current documentation, and the
`v0.170.1` command implementation were inspected for this design. No documented
public callback or success token for each rebuild of a persistent Hugo server
was identified. This is the boundary assumed below, not a claim that Hugo has
no internal build lifecycle.

| Candidate signal | What it establishes | Why it is insufficient on its own |
| --- | --- | --- |
| A write/rename event in the output tree | Some filesystem activity occurred | Other files or resources may still be changing |
| A complete, parseable `manifest.json` | That particular file can be read | The template can run before other outputs finish; it may also be left over from an older build |
| A quiet period or unchanged hashes | No change was observed during the measurement | A slow or paused build can resume later; a failed build can leave apparently stable partial output |
| An elapsed-time message on Hugo's console | A timed operation ended | The inspected code emits timing through deferred calls even on error paths |
| A LiveReload notification | Hugo wants browsers to refresh | Notifications also occur to display errors and for individual static-file updates |
| `hugo_stats.json` or a late/deferred template | A particular late build phase ran | Neither supplies a documented successful-publication transaction for all inputs |
| Presence/absence of `.hugo_build.lock` | A build-lock artifact is visible | File existence is not a successful-build result or a documented completion protocol |
| Successful exit of a one-shot Hugo process | That invocation completed successfully | Safe handoff still requires an exclusively owned destination and validated, fixed inputs |

The timing and LiveReload observations come from Hugo's
[`v0.170.1` builder implementation](https://github.com/gohugoio/hugo/blob/v0.170.1/commands/hugobuilder.go).
They are reasons to avoid parsing console text or browser reload messages as a
success API. Such signals can help diagnostics or wake a scanner, but cannot
commit a rendering job.

[`templates.Defer`](https://gohugo.io/functions/templates/defer/) runs a block
after rendering sites and output formats. It may help construct late metadata,
but its documented contract is not an external signal that every output has
been published and the whole build has succeeded. Similarly,
[`hugo_stats.json`](https://gohugo.io/configuration/build/#build-stats) describes
HTML identifiers for CSS processing; it is not a build receipt. An adapter must
not manufacture a supposedly authoritative completion marker from either one.

### 12.2 Two explicit operating modes

| Mode | Producer and completion boundary | Guarantee |
| --- | --- | --- |
| **Committed input** — preferred baseline | The adapter, or a cooperating build wrapper, runs one-shot Hugo and publishes a ready record after success and input validation | TySE reads a fixed package from a known successful Hugo invocation |
| **Observed output** — development option | An independent `hugo server` writes a live tree; the listener waits, scans, and captures it | TySE reads a fixed capture, but Hugo success and a single coherent rebuild cannot be proven from the capture alone |

These are modes of the same coordinator, not necessarily different executables.
The first can be used by `tyse-hugo build`, a Make/CI wrapper, or an eventual
managed development command. An output listener can run independently and
consume the wrapper's ready records.

This does not add a per-rebuild hook to `hugo server`: the reliable mode launches
separate, finite Hugo build invocations and observes their exit status. Stopping
a persistent server is not a substitute for observing individual build success.

A managed live workflow would repeat the one-shot operation after source or
configuration changes. Watching sources to schedule Hugo does not require the
adapter to parse Markdown. This adds cold-build cost compared with Hugo's
persistent incremental server, so its performance needs measurement. A separate
Hugo server can continue providing the website preview; it must not write into
the adapter's per-build destination, and Hugo's normal build-lock coordination
must be respected.

Attaching to an existing server remains useful, but should be an explicit
choice. The interface must distinguish an observed preview from a confirmed
successful Hugo build. No timeout or retry count upgrades observed mode into
committed mode.

### 12.3 Committed input: the producer publishes completion

The reliable boundary is **one-shot process completion followed by an
adapter-owned commit**, rather than a marker emitted from a Hugo template.
The producer performs these steps:

1. Capture the effective request/configuration revision and allocate a unique
   generation. Use a fresh Hugo destination owned by this invocation; do not
   share it with a server, another build, or TySE's output.
2. Run Hugo without persistent watch mode. Await process termination. A nonzero
   exit, cancellation, or timeout produces diagnostics and no ready record.
3. Validate the generated HTML and manifest against the request: publication,
   language, ordered members, configuration revision, and required output files.
   Reuse section 11.3's assembly checks. A successful Hugo exit does not excuse
   a missing or inconsistent assembly.
4. Resolve and capture the required HTML/CSS, images, fonts, page templates, and
   renderer settings into an input package. Preserve or rewrite URL mappings
   consistently. TySE must subsequently resolve inputs from this package,
   including managed resources that originally lived outside Hugo's output.
5. Write an inventory with the captured paths, sizes, and content hashes. Check
   resource closure: all required inputs must be available through the package's
   declared resolver. Missing inputs fail preparation rather than being fetched
   later from a changing live tree.
6. Finalize the package in a generation-specific location. Its contents are now
   immutable by ownership: neither Hugo nor another render will write there.
   Hard links or symlinks to mutable files do not meet that requirement.
7. If the request has been superseded, retire this candidate. Otherwise publish
   a ready record using a temporary file and atomic replacement on the same
   filesystem, only after the package is complete.

An illustrative workspace refines the earlier one-build directory sketch:

```text
<workDir>/
    builds/g17/hugo/          Destination for one Hugo invocation
    inputs/g17/              Fixed rendering package and inventory
    state/ready.json         Atomic pointer to the newest committed input
    output/g17/document.pdf  Versioned render result
    state/current.json       Atomic pointer to the displayed successful PDF
```

`ready.json` is written by the adapter/wrapper, **not by Hugo**. It is separate
from Hugo's publication manifest. Its design-level shape could be:

```json
{
  "schema_version": 1,
  "session_id": "proof-session-a",
  "generation": 17,
  "config_revision": "example-r7",
  "publication_id": "starter-book",
  "proof_id": "chapter-2",
  "language": "en",
  "input_dir": "../inputs/g17",
  "inventory": "inventory.json",
  "inventory_sha256": "<digest of the completed inventory>",
  "producer": {
    "kind": "hugo-one-shot",
    "hugo_version": "0.170.1",
    "exit_code": 0
  }
}
```

The fields and paths are illustrative. Session/generation identity distinguishes
builds even when the chapter selection is unchanged; `config_revision` identifies
the requested setup. The listener resolves the package against its configured
workspace and verifies the inventory, rather than accepting a marker merely
because a file named `ready.json` appeared.

The listener installs its watch and scans the ready state on startup. A change
to the ready pointer wakes it, but the committed record is the authority.
Duplicate events are harmless; missed events can be recovered by rescanning.
If the producer crashes before publishing the pointer, an orphan package does
not become a job. If it crashes afterwards, the complete referenced package
remains consumable. Replacement of the pointer can coalesce intermediate builds
when only the latest proof is wanted.

This establishes completed **output** and stable renderer inputs. It does not
claim that Hugo read every source from one instant if the author edited files
during the invocation. A managed development loop should reschedule when it
observes changes during a build. Reproducibility against one source revision
requires a separate source-snapshot policy, including configuration and external
inputs; that is stronger than the output-completion guarantee described here.

### 12.4 Observed output: bounded settling and snapshot capture

For an independently running Hugo server, both print HTML and its dependencies
must be available on disk. The inspected server supports disk output and a
`--disableFastRender` option. The proposed development invocation makes
`--renderToMemory=false --disableFastRender` explicit; these flags improve
observability and rebuild coverage, not transactionality.
[Hugo server documentation](https://gohugo.io/commands/hugo_server/)
describes their behavior.

The proposed observation algorithm is:

1. Watch directories, including create/remove/rename events, and perform an
   initial scan. Also observe adapter configuration and externally managed
   rendering dependencies. Output watching alone cannot detect an unpublished
   font or page-template change.
2. On relevant activity, increment an observation counter, mark the candidate
   dirty, and reset a quiet timer. A starting value such as 300 ms is a tunable
   heuristic, not a maximum Hugo build duration.
3. After quiet, parse the assembly manifest and validate its requested selection
   and revision. Discover its required resource closure. At first, watching the
   whole configured publication tree is acceptable; later use dependencies to
   narrow invalidation. Do not monitor only the manifest or HTML file.
4. Read and hash the candidate files, copy their bytes into a private staging
   package, then rescan and rehash the live dependency set after another settling
   interval. Check additions/removals as well as file contents. Compare the
   manifest and observation counter before and after capture.
5. If any input is missing, unparseable, changed, or inconsistent, discard the
   candidate and retry after new quiet. Size/mtime comparisons alone are
   insufficient; same-size edits and preserved timestamps must be detected.
6. If checks agree, finalize a fixed package and queue it with completion evidence
   marked **observed**. Do not write a ready record claiming one-shot Hugo success.
   If new activity arrives, supersede the candidate and schedule another capture.
7. Bound repeated unstable captures, for example to a five-second attempt
   window. Exhausting it reports “waiting for stable input” and retains the last
   good PDF; it must not force a render of an incomplete candidate. Further
   changes or a bounded periodic rescan can resume the attempt.

This protects a TySE job from subsequent mutations of the live tree. It cannot
prove that the accepted package belongs to one completed Hugo rebuild. A build
can pause between related writes longer than both settling intervals, or fail
after leaving valid-looking HTML with older assets. Watching only output also
cannot detect a failed source rebuild that produced no output events. If the
listener lacks producer diagnostics, it must report that Hugo build success is
unknown rather than infer success from silence.

Console/LiveReload observations may supplement this mode as diagnostic hints,
but do not remove its limitations. The strict completion path remains the
producer-published record in section 12.3.

### 12.5 Job identity, coalescing, and PDF publication

Both modes feed the same rendering stage, always with a fixed input package.
Keep distinct identifiers for the desired configuration, input generation, and
render attempt. The coordinator tracks the latest requested work separately
from the last successfully displayed result.

```mermaid
flowchart LR
    A[Committed record or observed candidate] --> B[Validate and freeze inputs]
    B --> C[Queue latest generation]
    C --> D[Render to private PDF]
    D --> E{Still current and successful?}
    E -->|Yes| F[Publish result pointer and notify preview]
    E -->|No| G[Retain last successful PDF]
```

An initial scheduler can have one active render and one replaceable pending
candidate per publication. Rapid changes replace pending work with the latest
generation. Cancellation of an active render is an optimization; correctness
comes from checking eligibility again before publication. Older jobs write only
to their private result paths and cannot replace the current PDF.

The freshness check and replacement of `current.json` belong to one serialized
coordinator operation. It verifies the current request revision, latest accepted
generation, and any newer invalidation before making the result visible. If a
new request fails, an older render must not subsequently label itself as that
request's successful output. The previous good PDF can remain visible with its
original identity and a pending/error indication.

Deduplication should use a fingerprint of all rendering inputs and relevant
renderer version/options, including CSS, fonts, images, and page templates.
An unchanged HTML hash alone is insufficient. Identical verified inputs may
reuse a previous PDF while recording that reuse and its provenance; generation
numbers and other bookkeeping should not force unnecessary typesetting.

Publish only a completed, validated PDF, then atomically update the current
result pointer. The preview server serves a versioned PDF URL and notifies
clients only after that update. It should show the selection, configuration and
build identities, completion-evidence mode, and current status alongside the
document. A native browser viewer is sufficient initially.

### 12.6 Startup, failure, and recovery behavior

| Situation | Required response |
| --- | --- |
| Listener starts after a build | Scan existing committed/observed inputs; do not wait indefinitely for a new event |
| Asset changes while HTML/manifest bytes stay unchanged | Invalidate via resource dependencies or the broader watched tree |
| Selection changes before Hugo applies it | Wait for matching configuration evidence; identify the retained PDF as belonging to its earlier selection |
| Input disappears or an assembly is renamed | Mark it unavailable/pending; never assemble arbitrary leftover HTML files |
| Known Hugo failure or invalid manifest | Publish diagnostics, retain the previous PDF, and accept no committed generation |
| Rendering fails | Keep the prior result; make retry policy and errors visible |
| Events overflow, watches are lost, or the tree is replaced | Reinstall watches and rescan; never interpret an event gap as quiet completion |
| A render finishes after newer input arrives | Suppress its publication; process the latest pending generation |
| Adapter restarts or sees duplicate notifications | Recover from ready/current records and inventory identities; avoid duplicate publication |

Output packages and preview state stay outside Hugo's watched source tree.
The raw-output observer also excludes the adapter's own staging/PDF/state paths
to prevent feedback loops. Packages in use by a render or preview cannot be
removed by cleanup; retention policy can be designed after the basic lifecycle.

### 12.7 Chapter 2 walkthrough and initial design choice

For the committed chapter-2 path:

1. `example-r7` is applied; the producer starts Hugo generation 17 in its private
   destination.
2. The listener may see HTML, manifest, and CSS writes, but those do not trigger
   TySE in committed mode.
3. Hugo exits successfully. The producer validates the one-member assembly,
   captures its inputs, and publishes generation 17's ready record.
4. The listener validates that record and starts TySE against the fixed package.
5. A new edit starts generation 18. Generation 17's result is withheld if the
   coordinator already knows it has been superseded; the displayed prior PDF
   stays identified as such until current work succeeds.

If the user switches to a different proof while generation 17 runs, the request
revision changes and generation 17 is ineligible for publication regardless of
whether its rendering succeeds. In observed mode, the analogous sequence starts
from a stable capture and is explicitly labeled as lacking Hugo success evidence.

The proposed implementation order now starts with the one-shot assembly in
section 11.1. Complete the renderer resource contract and committed-input
handoff when the typesetter CLI is available, then connect rendering and PDF
preview. A listener can be added after one-shot assembly is established;
observed mode remains optional if attaching to an independent Hugo server is
useful.
No listener, wrapper, server, or configuration has been implemented or started
as part of this design work.

## 13. Open decisions

This is the original assembly-design checklist. P0–P6 resolutions and evidence
are recorded in [the implementation plan](OINK-INTEGR-PLAN.md). The subsequent
TySE/fontfind review and the four current pipeline decisions are in section 16.

1. **Adapter configuration:** syntax/location, project definitions versus local
   session state, and how the active selection reaches Hugo templates.
2. **Membership and order:** section traversal, explicit lists, optional
   navigation order, deterministic tie-breaking, and treatment of exclusions.
3. **Structural content:** root/ancestor introductions, covers, contents lists,
   and group-only sections in complete publications and proofs.
4. **Identity and language:** page-path identity for the prototype, rename
   behavior, translation selection, and source diagnostics.
5. **Numbering and references:** what remains canonical in a content proof and
   how omitted targets are represented.
6. **OINK integration mechanism:** reuse of `print`/`BookManifest`, dedicated
   outputs, and the precise shortcode/render-hook context.
7. **Input contract:** supported HTML/CSS, metadata, resource resolution, and
   page-template selection; existing TySE capabilities have not been audited
   for this document. The runnable typesetter CLI's invocation, diagnostics,
   exit status, and resource contract remain later integration decisions.
   Section 11.3 proposes the preceding static assembly checks; the exact
   validation profile, locator/mapping support, parsers, and supported nested
   resource formats still need implementation decisions and fixtures.
8. **Hugo reconfiguration:** supported source formats and edit shapes, overlay
   composition, preservation of explicit and default mounts, template collisions,
   legacy directory settings, and activation/restart rules. Section 9.6 proposes
   the inspection model; version support, probe output parsing, exact provenance
   coverage, process-environment capture, and dependency side effects still need
   prototype validation. Section 9.7 defines a proposed concrete plan and
   application lifecycle; package identity, ownership receipts, and the exact
   effective-difference comparison remain implementation decisions.
9. **CLI workflow:** executable identity, configuration/application interaction,
   independent versus supervised Hugo operation, and one-shot build semantics.
   Section 11.4 proposes the first explicit workflow, defaults, and exit statuses;
   final command naming, configuration round-trip editing, environment-state
   persistence, and report schemas remain to be settled before implementation.
10. **Coordination:** ready-record and inventory schemas, observed-mode policy,
    source-change scheduling, resource-closure discovery, and the performance
    cost of repeated one-shot builds. Section 12 proposes the handoff contract;
    its implementation and operational defaults remain open. For one-shot
    assembly, process cancellation/timeouts, result schemas, exit codes, and
    source-change observation coverage are specified only at design level.

## 14. Future validation cases

These are proposed checks for a later implementation phase, not work authorized
by the current design-only scope:

Start with section 11.1's assembly acceptance conditions. The checks below span
the whole design; those involving the typesetter, PDF output, or preview are
deferred until the typesetter CLI is available. Listener checks follow a working
one-shot assembly path.

1. Assemble the English book root and all four chapters in the expected order.
2. Assemble only chapters 2 and 3, explicitly omitting the root body; preserve
   their authored numbers and produce consistent generated material.
3. Configure a single-chapter proof, apply it to Hugo, and verify that the body,
   contents lists, resources, and manifest agree on the selection. Add PDF
   agreement to this check during the later typesetter integration.
4. Assemble a nested documentation section with its introduction and children.
5. Exercise repeated heading/footnote IDs, cross-chapter references, and an
   omitted reference target.
6. Exercise relative assets and a site hosted under a URL subpath.
7. Verify language isolation and clear diagnostics for invalid selections.
8. Inspect and reconfigure both a single-file site and a site using configuration
   directories; verify the effective setup and preserve unrelated settings.
9. Reapply settings, change the selection, and return to the complete publication
   without duplicate integration entries or stale content from earlier outputs.
10. Exercise the listener and preview server through rapid edits, incomplete
    inputs, asset-only changes, failures, and a requested selection that Hugo has
    not yet applied.
11. Compare mount inventories before and after the overlay for default-directory
    and custom-mount sites. Retain the original project records and imported
    module ownership while exposing the external templates and stylesheet.
12. Check repeated application and colliding virtual paths; verify that no
    duplicate mounts, unintended default directories, or silent template
    substitutions are introduced.
13. Delay an asset write beyond the observer's quiet interval, and leave valid
    partial output after a failed rebuild. Confirm that these never count as a
    committed build and that observed-mode limitations are reported accurately.
14. Change CSS/fonts without changing the manifest or HTML; verify invalidation,
    dependency capture, and rendering-input fingerprints.
15. Crash a producer before and after ready-record publication; verify that only
    complete referenced packages are consumed and startup scans recover them.
16. Change the selection during rendering and finish jobs out of order; verify
    that the current-result pointer never moves to a superseded result.
17. Simulate duplicate/lost events, watcher overflow, output-tree replacement,
    malformed input, and unstable capture exhaustion; verify recovery and
    preservation of the last successful PDF.
18. Inspect equivalent TOML, YAML, and JSON setups, ordered explicit files, and
    automatic discovery. Preserve source distinctions while obtaining equivalent
    effective values; do not load unrelated example configurations.
19. Combine `_default` and environment configuration directories, category and
    language files, and a generated overlay. Detect when another scope prevents
    the overlay's requested values from becoming effective.
20. Inspect a nondefault language and a disabled language; preserve language
    isolation and verify that `--lang` inspection does not enable a language.
21. Change environment overrides, including alternate Hugo delimiters and
    explicit unsets, without editing files. Verify context invalidation and
    distinguish the sample's local-theme development command from its pinned
    dependency build command.
22. Exercise default/custom/imported mounts, replacements, workspaces, and
    vendoring. Preserve ownership and refuse automatic mount rewriting when
    declaration/default provenance is insufficient.
23. Supply an unsupported build flag, an unrecognized inspection-output shape,
    or an unavailable dependency. Return useful partial evidence and a precise
    limitation rather than a falsely complete effective configuration.
24. Change or add a configuration file between probes; reject the inconsistent
    snapshot. Verify that zero values, empty collections, unknown keys, and
    ordered lists survive decoding, and that reports redact private values
    without making different execution contexts appear identical.
25. Plan the chapter-2 overlay from a resolved baseline and verify the exact
    request, home-output order, both format definitions, default preservation,
    and imported-mount ownership against a candidate inspection.
26. Repeat planning/application without changes, then add an unrelated site
    output or mount and replan. Avoid duplicates while retaining the user's
    additions and the original primary output.
27. Switch between `include` and `all` selections, and between different chapter
    lists. Verify the complete effective request and absence of inherited stale
    selection keys from previous overlays.
28. Introduce a conflicting environment override, config-directory value,
    unowned format/request namespace, or virtual file path. Report the precise
    conflict without clearing overrides, adopting files, or rearranging mounts.
29. Change the proof, base config, package contents, staged overlay, or active
    plan between verification and application. Reject stale work and preserve
    the latest active plan; do not silently regenerate different artifacts.
30. Interrupt staging or fail candidate verification. Confirm that incomplete
    artifacts never become active and that the previous assembly keeps its
    original identity.
31. Start from automatic config discovery and append a candidate overlay.
    Verify that the original base inputs are still loaded, or report the
    arrangement unsupported before accepting a plan.
32. Run fixtures that exit unsuccessfully, time out, or are cancelled after
    writing valid-looking files. Accept no assembly and wait for writers to
    terminate; do not disturb the last successful result.
33. Exercise missing/malformed manifests, duplicate JSON keys, mismatched
    requests, and incorrect eligible/member sequences. Check `include`, `all`,
    root-body inclusion, and navigation order independently of include-list order.
34. Corrupt HTML member markers, contents links, numbering, IDs, stylesheet
    declarations, and local fragments. Reject structural disagreements while
    preserving literal identifiers and HTML examples inside code blocks.
35. Resolve fixtures with site URL prefixes, nested CSS imports, inline styles,
    image candidates, embedded resources, and supported SVG references. Test
    queries/fragments, encoded paths, cycles, and paths/symlinks outside the
    declared roots without fetching network resources.
36. Omit a published image/font/stylesheet or introduce an unsupported dynamic
    dependency. Fail resource closure; do not substitute a source file or
    confuse the failure with deferred renderer font/layout validation.
37. Change bound configuration/package inputs during Hugo execution and mutate
    raw output around capture. Verify invalidation or detection as applicable,
    validate the copied bytes, and never claim stronger source consistency than
    the recorded observation provides.
38. Retain normal website output containing unselected chapters while packaging
    only the dedicated assembly and its dependencies. Test incomplete package
    finalization and out-of-order run completion, including a newer failed run;
    only a current validated generation may update the assembly reference.
39. Exercise first-use configuration with an explicit external adapter file and
    the local-file fallback. Verify site/work/package path resolution from a
    different CLI directory, and that setup never initializes or edits the Hugo
    site or guesses a neighboring adapter configuration.
40. Create, edit, and select profiles independently. Verify include-list
    replacement, `--all`, root-content inheritance, environment set/unset/inherit,
    and atomic rejection of conflicting or invalid updates.
41. Save a new desired proof while an older plan is applied. Reject bare
    `assemble` before Hugo starts, and report the retained older assembly with
    its original selection rather than relabeling it as the desired result.
42. Plan with and without a suitable prior inspection, show an existing plan,
    and apply its explicit ID. Verify that none of these commands silently
    builds, changes selection, refreshes different plan bytes, or prompts for
    additional approval of the explicitly requested application.
43. Verify text/JSON outcomes for source-only inspection, successful inspection
    with unsupported planning coverage, stale/blocked plans, failed Hugo runs,
    invalid assemblies, timeouts, cancellation, and validated superseded runs.
    Keep progress/Hugo logs off machine-readable stdout and preserve underlying
    Hugo exit status separately.
44. Inspect local status without invoking Hugo. Show known request mismatches,
    verification timestamps, and unverified freshness accurately; redact private
    environment/configuration values in all reports.
45. Edit adapter settings concurrently or by hand, including an unused profile.
    Prevent lost updates while distinguishing file-edit conflicts from changes
    that actually invalidate a plan's semantic inputs.

Section 10 works through the single-chapter path at design level. Its explicit
assumptions and unresolved integration points provide the next review targets
before committing to syntax or implementing the coordinator.

## 15. Evidence and reference locations

Site sources inspected, relative to `tyse-docs/`:

- `AGENTS.md`, `hugo.yaml`, `go.mod`, `Makefile`, and `README.md`.
- `content/book/_index.md` and the four English chapter files listed above.
- `content/_index.md`, to check the proposed home-output entry point.
- Representative documentation and blog section/content files.

OINK source inspected in the local module cache for `v1.7.0`:

- `hugo.yaml`: output format definitions.
- `layouts/book/list.print.html`, `layouts/book/baseof.print.html`, and
  `layouts/_partials/book/print.html`: book print assembly.
- `layouts/_partials/book/pages.html` and
  `layouts/_partials/shell/nav-flatten.html`: reading sequence.
- `layouts/book/list.bookmanifest.json` and
  `layouts/_partials/book/manifest.json`: optional machine-readable handoff.
- `layouts/_partials/print/children.html`, `render.html`, `content.html`, and
  `page-content.html`: section traversal and print rendering.
- `layouts/_partials/print/resolve-links.html` and
  `layouts/_partials/book/namespace-print-headings.html`: URL and ID handling.
- `layouts/_shortcodes/book-toc.html` and
  `layouts/_partials/book/toc-tree.html`: generated book contents.

The installed `hugo config --help` and `hugo --help` were also inspected for the
configuration and invocation capabilities discussed above. No project settings
were changed or builds run during that inspection.

For section 9.6, `hugo config --help`, `hugo config mounts --help`, and
`hugo version` were checked again. The site's configuration-file inventory,
`hugo.yaml`, `go.mod`, and Makefile were read to distinguish source declarations
from invocation-dependent state. The public command/configuration documentation
and tagged `v0.170.1` configuration loader were consulted. No effective-config
or mount query against the project, dependency operation, or Make target was run.

For section 9.7, the existing inspection and overlay examples were reconciled
with the public configuration, mount, output-format, output-order, and template
lookup documentation. No overlay, integration package, plan file, or candidate
inspection was created or executed; all plan artifacts remain design examples.

For section 11.3, the public Hugo build, destination, and page-resource
documentation and the HTML/CSS URL specifications were consulted. The resolver
and manifest sketches now include an eligible-page sequence for selection
validation. No Hugo build, resource capture, assembly validator, result
package, or typesetter execution was implemented or run.

Section 11.4 derives its proposed commands and behavior from the preceding
configuration, inspection, planning, and assembly contracts. Its transcripts and
JSON result are illustrative. No CLI, adapter settings file, or workflow command
was implemented or executed; the existing site configuration remains untouched
by this design work.

For the listener design, `hugo server --help` and `hugo build --help` were
inspected, along with the tagged `v0.170.1` command source for timing,
LiveReload, and rebuild error paths. No running server or filesystem watcher
was exercised; the listener algorithms and example records remain proposals.

Hugo reference documentation consulted:

- [Output format definitions](https://gohugo.io/configuration/output-formats/).
- [Enabling outputs](https://gohugo.io/configuration/outputs/).
- [Configuration files, directories, composition, and precedence](https://gohugo.io/configuration/introduction/).
- [The hugo config command](https://gohugo.io/commands/hugo_config/).
- [Template lookup order](https://gohugo.io/templates/lookup-order/).
- [Template types and base-template application](https://gohugo.io/templates/types/).
- [Named markup scopes](https://gohugo.io/methods/page/markup/).
- [Site.GetPage](https://gohugo.io/methods/site/getpage/).
- [Module mounts and their default-mount rules](https://gohugo.io/configuration/module/#mounts).
- [The hugo config mounts command](https://gohugo.io/commands/hugo_config_mounts/).
- [Language-specific configuration](https://gohugo.io/configuration/languages/).
- [Module resolution, replacements, workspaces, and vendoring](https://gohugo.io/hugo-modules/use-modules/).
- [The hugo build command and its flags](https://gohugo.io/commands/hugo_build/).
- [Hugo build destinations and retained files](https://gohugo.io/getting-started/usage/#build-your-project).
- [Page-resource publication](https://gohugo.io/content-management/page-resources/#publishing).
- [HTML document base URLs](https://html.spec.whatwg.org/multipage/urls-and-fetching.html#document-base-urls).
- [CSS resource URL resolution](https://www.w3.org/TR/css-values-4/#urls).
- [Hugo v0.170.1 configuration loading](https://github.com/gohugoio/hugo/blob/v0.170.1/config/allconfig/load.go).
- [Hugo server command and rendering flags](https://gohugo.io/commands/hugo_server/).
- [Hugo build statistics](https://gohugo.io/configuration/build/#build-stats).
- [Deferred template execution](https://gohugo.io/functions/templates/defer/).
- [Hugo v0.170.1 rebuild coordination source](https://github.com/gohugoio/hugo/blob/v0.170.1/commands/hugobuilder.go).

Configuration and template examples in this document remain proposals until
validated against the concrete site and toolchain.

## 16. Pipeline readiness review (2026-12-07)

**Assessment:** the executable foundations now exist for a working pipeline
from Hugo content through font collection and typesetting to PDF preview. The
remaining work is adapter preparation, persistent font/template pinning, and
qualification of the actual publication content. Chapter 2 exposes concrete
rendering gaps; connecting the processes and emitting a descriptor alone will
not make it renderable.

**Discussion status:** the shared file-digest convention under Decision 1,
font reuse with explicit re-evaluation under Decision 2, reusable base designs
with named derived designs and capture per render under Decision 3, and the PDF
publication policy under Decision 4 were agreed on 2026-12-07.
The remaining policies in the four decisions in section 16.4 are proposals for
author review. Recording a design agreement here does
not implement it. No repository code, Hugo configuration, or original site files
were changed during this review; executable probes used disposable fixtures.

### 16.1 Implemented capabilities and verification

| Component | Available now | Remaining integration work |
| --- | --- | --- |
| `fontfind` | Saved-catalog matching, obtaining bytes, portable font collection and `fonts.yaml`, explicit collection extraction and variable-font preparation | Implement accepted-set reuse and explicit re-evaluation in the adapter; settle match-acceptance thresholds |
| `tyse` | Prepared-project loading, inventory verification, font mappings/fallbacks, pagination, atomic PDF output | Qualify the publication's HTML/CSS and capture its page-template inputs |
| `hugo-adapter` | Selected assemblies, validated HTML/manifest/resources, immutable generations, P6 CLI | Produce TySE's prepared-project format and coordinate collection/rendering |
| Preview | Complete PDF output is available to serve | Local server, successful-generation notification, and eventually watching |

The review covered implementation, contracts and tests in the sibling modules.
Both CLIs built using the cached Go 1.27.4 toolchain. The TySE test suite passed.
Fontfind's offline suite passed with the live Google-resolution test excluded
and real FontTools integration disabled. Live Google downloads, actual FontTools
execution and native Windows exporter behavior were not qualified by this review.

A disposable font handoff probe used a controlled saved fontconfig catalog
pointing to a real Gentium Plus fixture. Matching reported `HIGH` confidence for
the literal family, numeric weight 400 and upright slant. `fontfind collect`
published a content-addressed font and resolved mapping. A synthetic project
using TySE's supplied example content was then inventoried, relocated, and
rendered after deleting the probe's source font and catalog. TySE produced a
two-page PDF (480 × 660 bp, 736 painted glyph occurrences). It passed
`qpdf --check`; both pages were rasterized with Poppler and visually inspected.

This establishes a working collection-to-prepared-project-to-PDF handoff for
that fixture. It does not establish that the current Hugo chapter is renderable,
that all collected formats are supported, or that discovery on arbitrary host
catalogs is qualified.

### 16.2 Actual chapter-2 compatibility findings

The existing adapter successfully assembled chapter 2 from private copies of
the example site, OINK and integration package. Successive temporary inputs
isolated the following TySE failures:

| Probe | Observed failure |
| --- | --- |
| Unmodified retained assembly HTML | `<link rel="stylesheet">` rejected with `input.resource` |
| Link removed in a derived copy; original CSS supplied explicitly | Unsupported declarations: `white-space:pre-wrap`, `overflow-wrap:anywhere`, `max-width:100%`, `border-collapse`, and `list-style` |
| Link removed; minimal CSS with `font-size:16px` and `hyphens:none` | Generated TOC `<ul>/<li>` elements and `display:list-item` rejected |
| TOC additionally removed for diagnosis | Directory listing rejected because `<pre>` and its descendants retain `white-space:pre` |

The last two probes deliberately removed presentation inputs to isolate the
next failure. They are diagnostic experiments, not proposed production output
or evidence that omitting the TOC/code block satisfies the chapter proof.

The content loader checks authored CSS declarations, including declarations
that do not match this selection. Appending overrides therefore cannot make
the existing general-purpose assembly stylesheet acceptable. Preparation needs
a dedicated, qualified typesetter representation with ordered explicit CSS.
Keep the existing browser-oriented assembly available and preserve its identity
when deriving a new representation.

Generated TOC markup can be adapted to supported structures while retaining its
entries and links. Faithful preformatted content needs an explicit capability
in the owning layout/typography modules. Changing the directory listing to
normal whitespace would lose its intended columns and line breaks. Images,
tables and broader HTML/CSS require separate qualification as well; resource
capture does not itself establish rendering support.

Relevant implementation boundaries are the content loader's
[resource checks](../../pagelayout/content/style.go),
[element/text profile](../../pagelayout/content/project.go), and
[CSS declaration profile](../../pagelayout/content/profile.go), alongside the
adapter's current [assembly stylesheet](../integration/oink/static/tyse/print.css).

### 16.3 Proposed pipeline and ownership

```mermaid
flowchart LR
    H[Hugo content] --> A[Validated assembly]
    A --> P[Adapter preparation]
    F[fontfind: resolve and collect] --> P
    P --> J[Immutable prepared project]
    J --> T[tyse]
    S[Captured page scaffold] --> T
    T --> D[Successful PDF generation]
    D --> V[Preview]
```

Hugo continues to interpret Markdown, shortcodes and front matter. The adapter
owns publication selection, preparation and orchestration. Fontfind owns
discovery, acquisition and explicit font preparation. TySE owns rendering from
prepared inputs through its supporting layout/typography/PDF modules. Preview
consumes a completed PDF. These responsibilities fit the existing OS-level
integration approach and require no Hugo changes.

### 16.4 Four design decisions for discussion

#### Decision 1 — Adopt TySE's prepared-project contract

**Status:** prepared-project adoption remains proposed. The shared file-digest
convention below is **agreed (2026-12-07)**; adapter integration is pending.

Derive a new immutable project generation from a validated assembly. Include
qualified HTML, ordered publication CSS, the member manifest, resolved font
mapping, every referenced font, captured resources, and preparation evidence.
Emit the existing version-1 `tyse-project.json` descriptor; retain the source
assembly identity and transformation policy without mutating that assembly.

The [consumer contract](../../tyse/doc/PREPARED-PROJECT.md) already specifies
HTML, styles, manifest, mapping and a size/SHA-256 inventory. It is the interface
between applications; neither application needs access to the other's internal
Go packages. The adapter remains responsible for selection/manifest/DOM agreement;
TySE retains the manifest as opaque JSON and does not repeat those validations.

##### Agreed shared file-digest convention

Use **ordinary SHA-256 of the exact file bytes** as the common file-content
digest throughout the TySE ecosystem:

```text
fileDigest = SHA256(fileBytes)
```

`tyse/file/v1` identifies the scheme outside the hash calculation. It is an
identity/metadata label, not a byte prefix supplied to SHA-256. Paths, filenames,
roles and generation IDs remain separate metadata. Identical bytes therefore
have the same content digest across collection, preparation, storage and rendering.

Existing `sha256` inventory fields continue to contain the lowercase,
64-character hexadecimal digest only. This decision does not add fields to
TySE's strict version-1 descriptor or prescribe a new serialized identity wrapper;
any later explicit scheme field must be introduced through its enclosing
contract's versioning rules.

The current implementations overlap as follows:

| Component | Current file-content digest | Consequence of the agreement |
| --- | --- | --- |
| `fontfind` project fonts and managed-cache objects | `SHA256(fileBytes)` | Already conforms; preserve content-addressed filenames and verification |
| TySE prepared-project inventory | `SHA256(fileBytes)` | Already conforms; preserve the current `sha256` field meaning |
| `hugo-adapter` internal `file-…` identities | `SHA256("tyse-hugo/file/v1" + zero-byte separator + fileBytes)` | Compute the shared content digest from captured bytes at the handoff; keep existing internal identities distinguishable |

Fontfind's [digest implementation](../../fontfind/internal/fontcache/store.go)
is used for `fonts/fontfind-<digest>.ttf`/`.otf` filenames, managed-cache objects,
and integrity/ownership checks. Its textual `fontfind-` filename prefix is
outside the hash. Adopting the shared convention therefore requires no change
to those font digests or filenames.

The adapter's internal digest cannot be converted by removing its visible
`file-` prefix: its hash input includes a domain label. Existing retained
identities must keep their original interpretation. Introducing the shared
content digest must not silently reinterpret old records or change their hash
semantics under the same contract version.

Keep **file-content identities** separate from **structured identities** for
requests, configurations, environments and preparation recipes. Domain-separated
hashing remains appropriate for those structured identities. In particular,
fontfind's [preparation cache key](../../fontfind/prepare.go) includes the source
digest, face index, complete axis tuple, preparation policy and backend version.
That key identifies the recipe; the resulting font's ordinary SHA-256 identifies
its actual bytes. Standardizing the latter does not replace the former.

**For comment:** adopt the existing consumer format unchanged, with adapter
provenance and transformation details retained as inventoried evidence?

#### Decision 2 — Separate discovery from persistent font pinning

**Status:** reuse of the accepted font set and the explicit plan/apply workflow
below are **agreed (2026-12-07)**. The initial acceptance policy is **agreed
(2026-12-09): allow HIGH or MODERATE confidence when the author explicitly
applies the candidate; reject LOW**. P10 implements the internal workflow;
command syntax remains a P13 design sketch. See [the implementation
record](OINK-INTEGR-PLAN.md#21-p10-implementation-record--2026-12-09).

Resolve and accept a font set explicitly, then reuse it for ordinary content
rebuilds until the author explicitly accepts a replacement. Reuse includes the
captured font files, resolved mapping and fallback order; ordinary rebuilds do
not repeat discovery or require the original installed fonts to remain available.
Installing a new font or refreshing a catalog does not change the accepted set.

The accepted set belongs to the publication's print design. Chapter-2 and
whole-book proofs using that design share it; changing the content selection
does not initiate discovery. Decision 3 defines the agreed base/derived design
model; P9 defines its concrete configuration format.

Fontfind already writes content-addressed font files and a portable resolved
mapping. That pins the bytes within one prepared generation. Repeating discovery
for each Markdown edit could nevertheless choose different bytes after a catalog
refresh or installed-font update. The adapter should therefore retain the
accepted set across generations, together with requirements, selected attributes,
match confidence, source/catalog identities, preparation face/axes/backend where
applicable, and final byte identities.

For those final byte identities, use the agreed shared file-content digest in
Decision 1. Fontfind's existing content-addressed output already provides it.
A content digest identifies bytes; the explicit workflow below determines when
to reconsider and replace the accepted set.

##### Explicit re-evaluation workflow

Extend the adapter's plan/apply pattern to fonts. These commands illustrate the
agreed workflow; they are not implemented commands:

```sh
# Re-evaluate the publication's requirements against saved catalogs.
tyse-hugo fonts plan

# Alternatively, refresh the macOS catalog before re-evaluating.
tyse-hugo fonts plan --refresh-catalog macos

# Accept the captured candidate reported by either planning command.
tyse-hugo fonts apply FONT_PLAN_ID
```

Both planning commands use the configured publication and print design. Keep
two operations distinct:

- **Re-evaluate selection:** match the current requirements against saved
  catalogs. Use this after changing family, weight, fallback preferences or
  variable-font axes. Planning does not implicitly refresh those catalogs.
- **Refresh discovery sources:** explicitly regenerate the named catalog so
  newly installed fonts become available, then re-evaluate selection. Fontfind
  already separates catalog refresh from matching; the adapter exposes this
  distinction through the optional flag. Remote downloads and FontTools
  execution retain their own explicit controls.

`fonts plan` collects a candidate set into separate adapter-managed storage,
captures its mapping and files, and checks compatibility with TySE's supported
font formats. Its report compares the candidate with the accepted set: selected
families and faces, changed bytes even where names are unchanged, preparation
axes, fallback order and match confidence. It identifies unchanged results as
such. The accepted set stays active while the candidate is reviewed.

`fonts apply FONT_PLAN_ID` selects exactly the captured candidate, after checking
its integrity and that its requirements and target still match the current
request. It does not repeat discovery. The first accepted set uses the same
workflow. A failed operation leaves the previous accepted set usable, and
previously prepared projects retain their original fonts and mappings.

Ordinary text edits continue using the accepted fonts and declared fallbacks.
If font requirements change, report the accepted set as out of date and require
explicit planning and application before preparing a new render. Missing or
corrupt pinned files likewise produce a diagnostic rather than selecting
replacement fonts. Assembly can still proceed independently, and existing
prepared projects remain tied to their captured inputs.

##### Agreed initial acceptance policy

P10 names the policy `high-or-moderate-v1`. Every discovered selection must have
`HIGH` or `MODERATE` confidence, and the author must explicitly apply its captured
candidate. `LOW`, unknown confidence, no match and incomplete reports reject the
candidate as a whole; process success alone grants no acceptance. Explicit-path
sources have no fabricated match confidence and still require explicit application.
The adapter preserves fontfind's selected result and the author's ordered
requirements; it does not invent a numeric score or silently retry with different
preferences. An author changes the requirements and plans again to reconsider
the selection.

Fontfind can obtain CFF as well as TrueType, while the current PDF backend
requires static, single-face monochrome TrueType. A usable collected mapping
therefore needs both selection acceptance and consumer-profile qualification.
Requirements do not implicitly authorize catalog refresh, downloads or FontTools
execution. P10 admits saved `fontconfig` and `macos` catalogs and separately
qualifies explicit `macos` refresh into new managed storage. Refresh does not
overwrite the author's saved catalog or activate a font set. Automatic font
preparation, collection-face/axis requests, downloads and FontTools execution
remain outside the initial static profile. General preparation capabilities can
be added through separately qualified, explicit controls.

#### Decision 3 — Reuse base print designs, derive named designs, and capture each resolved design

**Status:** the base/derived design model and capture of the resolved design for
each render are **agreed (2026-12-07)**. P9 implements the initial definition,
resolution and capture interface; see [plan section 20](OINK-INTEGR-PLAN.md#20-p9-implementation-record--2026-12-09)
and the [design format](../print-designs/README.md). Render orchestration remains
later work.

Keep Hugo assembly templates and TySE page templates distinct. Hugo's templates
assemble selected content into HTML. TySE's page template supplies the receiving
page scaffold. A print design binds the related layout and typography inputs:

- Page-template HTML and template CSS for the page scaffold.
- Publication CSS for flowing content, including paragraphs, headings and
  article starts.
- Font requirements and, for the publication using the design, its accepted
  font set under Decision 2.

##### Reusable bases and named adaptations

Provide an author-independent **base design**, analogous to a LaTeX document
class. For example, `book-a5` supplies coherent defaults for page geometry,
typography and chapter treatment. An author can select it directly and obtain
sensible output without first defining adaptations.

Author adaptations belong to a **named derived design** with its own definition.
It declares its base and only the changes it needs; unchanged parts are inherited.
For example:

```text
book-a5                 reusable base design
└── my-book             adaptations for this publication
```

`my-book` might change inner margins, heading styles or font requirements. The
author selects `my-book` as a complete design for chapter-2 and whole-book proofs.
Adaptations are part of that definition, rather than a separate override file
that must be remembered at build time. Normally keep the derived definition with
the publication so collaborators can share it; personal reusable designs are
also possible. This is a design convention, not a requirement to modify the
original Hugo site during current integration work.

The base reference identifies an **explicit revision**, not a moving latest
version. Adopting a newer base is deliberate; editing or updating an upstream
design must not silently change a publication's derived design. The concrete
revision and storage representation remains to be designed.

##### Resolve adaptations in a defined order

The adapter loads the selected base revision, applies the derived design's
declared changes, then captures the resolved inputs for rendering. Start with
clear rules for each input type:

- Structured settings have explicit replacement rules, for example replacing
  a page-size setting.
- CSS retains the distinction between page-template styles and publication
  styles. Within each set, base styles precede derived styles in a recorded
  order. Later CSS does not automatically defeat more specific earlier rules;
  base designs must support customization through suitable selectors and a
  documented cascade strategy compatible with TySE.
- A derived design may replace the page-template HTML as a whole. Named template
  customization points can follow when concrete needs justify them; arbitrary
  HTML merging is not part of this initial model.

Changing resolved font requirements makes the accepted font set out of date and
requires the explicit planning and acceptance workflow in Decision 2. A change
to paragraph spacing alone continues to use the accepted fonts. The same check
applies when deliberately adopting a new base revision.

The article rule proposed by the TySE handoff remains
`main > section { break-before: page; }`. When adopting that default, replace
the existing `main > section + section` rule, which excludes the first article
and has higher specificity. Any adaptation of this behavior belongs to the
derived design's publication CSS and is captured with it.

##### Capture the resolved design for each render

Retain the base revision, derived definition and their identities as provenance,
together with the effective settings and exact resolved template, ordered CSS,
referenced resources and accepted font mapping/files. Use the shared file-content
digests from Decision 1. A recorded path to an editable design file is not a
snapshot; the bytes must remain available, either in the render's captured
inputs or through retained immutable resources.

Each render records which resolved design it used. Editing `my-book` can produce
a new snapshot for a subsequent render while the earlier output retains its
original inputs. Capture preserves the evidence for that output without preventing
authors from continuing to adapt their design.

The current `book-a5` request in adapter settings is still metadata; implementing
this decision must give design names concrete bindings. TySE presently accepts
`--template` and optional `--template-css` as explicit inputs, separately from
its prepared publication. Keep that interface: the adapter resolves and captures
the selected design, then passes the captured paths and prepared publication to
TySE. Design inheritance remains the adapter's responsibility.

#### Decision 4 — Publish successful PDFs and preserve the last successful output

**Status:** the PDF publication policy below is **agreed (2026-12-07)**.
Implementation is pending. Generation identifiers, storage layout and replacement
mechanics are implementation details, not further author-facing policy decisions.

##### Agreed publication behavior

- A successfully completed and validated render becomes the current PDF only
  if its request is still current.
- A failed attempt preserves the last successful PDF. Partial or failed output
  must not replace it.
- The preview reports the latest failure and clearly identifies the displayed
  PDF as the previous successful output. It must not imply that this PDF
  represents the latest source or selection. If no render has succeeded yet,
  report the failure without presenting a current PDF.
- If builds overlap, an older attempt finishing late must not become current
  after a newer request. This is a coordination consequence of the same policy.

Keep assembly, prepared input, render attempts and successful PDF state
distinguishable. A newly prepared project can be valid even when rendering it
fails; the displayed PDF still belongs to the earlier successful input:

```text
Prepared input B -> rendering fails
Displayed PDF   -> successful result from input A
Status          -> latest attempt B failed; showing A
```

##### Supporting implementation details

Record which prepared input, captured resolved print design and tool versions
produced each render result. These identities provide provenance and distinguish
outputs from subsequent attempts. They may be opaque internal identifiers;
authors need not assign or manage serial numbers or PDF versions.

Generation-specific storage and an atomic current-PDF reference are one way to
implement the policy. The identifier format, directory layout and exact
replacement mechanism remain implementation choices. They must preserve the
last successful output until a complete eligible replacement is safely published.
TySE already publishes a complete PDF atomically and preserves an existing
destination on failure; the adapter must also coordinate request freshness and
preview status.

Preparation and PDF publication have separate success boundaries. A successful
font mapping publication alone is not a completed prepared project: a collector
may report a late cleanup failure after producing a usable mapping. Preparation
failures preserve the previous valid prepared project and current PDF. Once a
new prepared project is accepted, a later rendering or PDF-publication failure
leaves the previous successful PDF current without invalidating that prepared
project.

### 16.5 Preview and recommended next milestone

Begin with a small localhost server serving a completed PDF and an HTML wrapper.
Add SSE notifications after successful PDF promotion, then add watching. This
follows the existing [preview design](tyse-live-pdf-preview.md) and keeps preview
independent of typesetting. A working one-shot PDF path should precede automatic
rebuild scheduling.

The recommended milestone is **chapter 2 to a portable, reproducible PDF**:

1. Qualify its typesetter representation and resolve the TOC/preformatted-content
   gaps, with reusable layout behavior implemented by the owning modules.
2. Implement adapter preparation using the agreed project, font and print-design
   decisions, retaining complete inputs and provenance in a new generation.
3. Coordinate one-shot TySE execution and current-PDF promotion.
4. Demonstrate relocation, pinned-font reuse, template identity, failed-render
   preservation and basic PDF preview.

Live Google downloads, real FontTools execution, broader publication features,
numbered contents and printed folios remain separate qualifications. The
successful synthetic PDF probe establishes that the downstream handoff works;
the actual chapter remains the acceptance target for the integrated pipeline.

Supporting sibling documents:

- [Font collection](../../fontfind/collection/README.md).
- [Font discovery and preparation boundaries](../../fontfind/doc/tyse-font-discovery-and-instancing.md).
- [TySE prepared-project input](../../tyse/doc/PREPARED-PROJECT.md).
- [TySE producer and consumer handoffs](../../tyse/doc/HANDOFFS.md).
- [TySE publication and article-boundary design](../../tyse/doc/MULTI-SOURCE-CONTENT.md).
