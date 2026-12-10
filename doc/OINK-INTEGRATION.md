# OINK integration architecture

`hugo-adapter` implements a one-shot path from Hugo Markdown to a selected,
validated assembly, a portable TySE project, a published PDF and browser preview.
Authors maintain the same content for web and print. Hugo, OINK, fontfind and TySE
run unchanged as external tools; the adapter owns configuration, selection,
capture, coordination and publication.

The implementation is complete for the qualified English chapter-2 profile.
Automated end-to-end checks pass. Native PDF visual display in a supported desktop
browser is the remaining acceptance gate; wrapper updates and HTTP/SSE behavior
are verified. [Delivery status and open work](OINK-INTEGR-PLAN.md) distinguish this
gate from extensions outside the current scope.

Use [PIPELINE-CLI.md](PIPELINE-CLI.md) for commands, [print-designs](../print-designs/README.md)
for design definitions, and [qualification](qualification/README.md) for repeatable
checks and exact recorded tool identities. This document describes the current
architecture rather than a sequence of implementation phases.

## System boundary

```mermaid
flowchart TD
    M[Markdown, front matter and resources] --> H[External Hugo process]
    C[Adapter settings and verified overlay] --> H
    X[External OINK assembly templates] --> H
    H --> W[Ordinary website]
    H --> A[Validated HTML, manifest and resource capture]
    D[Pinned base or derived print design] --> P[Portable prepared project]
    F[Explicitly accepted font set] --> P
    A --> P
    P --> T[External TySE process]
    T --> Q[qpdf validation]
    Q --> S[Atomic PDF selection]
    S --> V[Read-only browser preview]
```

Hugo supplies content processing, page eligibility, navigation order and rendering
through shortcodes/hooks. The OINK integration package assembles the selected
content. The adapter verifies its contract and captures inputs. TySE and sibling
layout/font modules own shaping, line breaking, pagination and PDF painting.
The adapter imports no Hugo, fontfind or TySE implementation library.

Selection precedes layout. A chapter proof has its own pagination; it need not
have the page numbers or recto/verso positions of the complete book. Extracting a
page range from a fully laid-out PDF is outside the current model.

## Publications, proofs and selection

A **publication** identifies a logical Hugo root, language, reading order,
root-content policy, authored numbering and named print design. A **proof** selects
all eligible members or a nonempty explicit subset. `active.proof` chooses the
saved proof to build. Editing a proof does not activate it.

The implemented policies are:

| Concern | Current behavior |
| --- | --- |
| Identity | Canonical Hugo logical paths within the selected language; not deployed URLs or rename-stable IDs |
| Ordering | OINK's canonical navigation sequence, filtered without reordering |
| Selection | `all` or unique `include` paths; empty, duplicate, unavailable or out-of-publication members fail |
| Root body | Explicitly included or omitted independently of descendant selection |
| Exclusions | Hugo availability and OINK `no_print` exclusions remain effective; selection does not resurrect excluded content |
| Chapter numbers | Preserve authored numbers; chapter 2 stays chapter 2 in a single-chapter proof |
| Contents | One generated list from the same selected sequence, controlled by `toc` |
| Included links | Rewrite to namespaced member/fragment destinations when resolvable |
| Omitted links | Preserve a link to the originating website page under the `website` policy |
| Missing local targets | Validation failure; never silently accept broken fragments |

Explicit editorial reordering, cross-section collections, blog chronology,
multilingual assembly and richer ancestor-introduction policies are extensions,
not alternative behavior hidden in the current selection resolver.

### Chapter-2 intent

The example site's book root is `/book`; the selected source is
`content/book/02-structure.md`, “Understand the Structure”, with authored number 2.
The following settings show assembly intent. Paths are examples; the CLI adds
resource-cache configuration and the optional PDF pipeline settings explicitly.

```yaml
schemaVersion: 1
hugo:
  source: /scratch/site
  configFiles: [hugo.yaml]
  environment: development
  executable: /tools/hugo
workDir: /scratch/work
integrationDir: /tools/hugo-adapter/integration/oink
publications:
  book:
    root: /book
    language: en
    order: navigation
    includeRootContent: true
    chapterNumbers: authored
    pageTemplate: book-a5
proofs:
  chapter-2:
    publication: book
    includeRootContent: false
    include: [/book/02-structure]
    toc: true
    omittedReferences: website
active:
  proof: chapter-2
```

`pageTemplate` is assembly metadata. It does not implicitly select a downstream
design. `configure design book-a5 --file FILE` registers an exact definition-byte
pin; `configure publication book --print-design book-a5` selects it. These commands
create/use `pipeline.schemaVersion: 1`, containing `consumerProfile`, named
`designs`, tool settings and font policy/catalogs. Each design source stores `file`
and ordinary SHA-256 `revision`. Assembly-only settings need none of these inputs.

The outer settings schema remains version 1. Readers accept assembly-only files;
older binaries reject optional fields they do not understand. Typed edits preserve
unrelated YAML/comments and save with a loaded-revision check. Relative saved
paths are settings-file-relative; relative CLI paths are caller-relative. Hugo
config names/directories remain source-relative. `--adapter-config` defaults to
`./tyse.yaml`, with no parent-directory search.

## Configuration inspection

An inspection is evidence about one explicit Hugo invocation, not an independent
implementation of Hugo's configuration merge rules. Its context binds:

- Source and working directories, ordered root config files and config directory.
- Environment name, language view, base URL, optional fixed clock and supported
  semantic options.
- Executable identity and the complete captured process-environment identity.
- Configuration source bytes, module declarations/replacements, effective values,
  mount ownership and capability/coverage diagnostics.

Source-only inspection launches nothing and can work before proof selection.
Full inspection asks the qualified Hugo executable for effective JSON and mount
records. It retains the full effective tree and a typed projection needed for
planning, while preserving owner/order distinctions between project and imported
mounts. Source values, effective values, observed provenance and unresolved
coverage are separate facts. A nil process error alone does not establish that
an inspection is sufficient for automatic planning.

The automatic path qualifies explicit ordered YAML/JSON root configs, managed
base/overlay composition and explicit local module replacements. Dependency
selection must remain in the first root config. Go/Hugo workspaces are disabled
in the qualified context. TOML, ambiguous discovery, nonempty config-directory
composition, ordinary remote/module-cache resolution, legacy directory/theme
selection and unqualified flags/import options produce partial evidence or block
planning. No dependency installation or configuration repair runs implicitly.

Public reports are redacted; full config, source and raw probe output remain
private retained evidence and can contain values echoed by Hugo. Captured process
environment values are not serialized into public identities. Freshness compares
observed context/configuration; it is not an atomic source-tree snapshot.

## Overlay planning and application

A Hugo **overlay** is an additional configuration file supplied in the ordered
`--config` list. It changes the effective configuration of that invocation without
editing the site's original files. It does not replace templates by itself:
`module.mounts` exposes the external templates/styles that interpret its request.

The adapter generates and verifies JSON changing exactly four areas:

1. A complete normalized `params.tyse.request` for the selected proof.
2. The package's `tyse` HTML and `tysemanifest` JSON output formats.
3. Existing ordered home outputs with those two formats appended once.
4. The complete effective project mount list with integration/compatibility
   mounts appended, preserving qualified options and order.

Both assembly formats are home outputs. Physical paths are `_tyse/document.html`
and `_tyse/manifest.json`; the stylesheet is `tyse/print.css`. Manifest URLs include
the site's base-path prefix, while physical paths do not. This routing does not
make the website home page the publication's content root.

### Mount preservation example

This **excerpt** illustrates a reviewed overlay for a site whose effective mounts
are exactly the seven conventional entries shown. The real planner preserves its
inspected list, including custom sources, file filters, watch settings and site
selectors; it never replaces it with a guessed conventional list. Request and
format definitions are omitted here and generated from the bound contracts.

```json
{
  "outputs": {"home": ["HTML", "RSS", "markdown", "LLMS", "tyse", "tysemanifest"]},
  "module": {
    "mounts": [
      {"source": "content", "target": "content"},
      {"source": "data", "target": "data"},
      {"source": "layouts", "target": "layouts"},
      {"source": "i18n", "target": "i18n"},
      {"source": "archetypes", "target": "archetypes"},
      {"source": "assets", "target": "assets"},
      {"source": "static", "target": "static"},
      {"source": "/tools/hugo-adapter/integration/oink/layouts", "target": "layouts"},
      {"source": "/tools/hugo-adapter/integration/oink/static", "target": "static"},
      {"source": "/scratch/oink/layouts/_markup/render-codeblock.html", "target": "layouts/_partials/tyse/upstream/render-codeblock.html"},
      {"source": "/scratch/oink/layouts/_shortcodes/book-toc.html", "target": "layouts/_partials/tyse/upstream/book-toc.html"}
    ]
  }
}
```

Imported mounts remain with their original owners. The abbreviated `config mounts`
stream can omit nonexistent explicit sources and add fallback mounts; it is not
used to reconstruct full mount options. Candidate verification checks the qualified
stream projection as well as complete effective configuration.

Planning rejects reserved names/paths, conflicting project templates/static files,
unsupported URL policies, incompatible upstream dispatchers and unknown source
coverage. It binds the integration package inventory, whole OINK source tree and
project layout/static claims. Minified HTML, unsupported ugly URLs and language
subdirectory configurations are outside this planning profile. The base URL must
be canonical HTTP(S), with trailing slash and no credentials/query/fragment.

### Review, verify, apply

`hugo plan` inspects the unaugmented base, retains immutable candidate bytes, then
probes those exact bytes with the same Hugo context. It compares the entire
expected effective configuration and mount stream, including unrelated settings;
an allowlist of changed top-level keys would be insufficient. A plan records
before/after values, reasons, identities, launch context and verification checks.

`hugo plan show ID` reads that review without claiming external freshness.
`hugo apply ID` accepts an explicit verified ID, reloads/reprobes its inputs and
atomically selects `state/active-plan.json`. It does not rewrite the candidate,
edit the site or build content. A still-current identical application is
idempotent. Stale/corrupt/conflicting input preserves the prior applied plan.

Generated overlay, template and style files live outside the site. No site file
needs swapping. `configure site --prepare-assembly` also retains an external base
config beside the adapter settings, selecting `resourceDir` under the managed
workspace. A fixture can explicitly disable Git metadata there. Changing `workDir`
requires preparing this cache input again. Hugo's ordinary empty build lock may
appear in a built source copy; qualification never invokes Hugo on the original
`tyse-docs` site.

## Selection-aware assembly and resource capture

The external [OINK package](../integration/oink/README.md) provides dedicated
HTML/manifest templates and one selection resolver. Both outputs derive from
OINK's `book/pages.html` sequence, then apply the same proof filter. This is a
separate TySE manifest, not OINK's optional `BookManifest` format.

Named Markup scope `tyse:<publication>:<language>:<config_revision>` propagates the
print context. Compatibility dispatchers emit escaped static code and suppress
the authored `book-toc` because the assembly supplies the selected list. Ordinary
scopes delegate to the captured upstream aliases. Website output remains ordinary
OINK output; shared navigation is not replaced with a filtered version.

`assemble` rechecks an applied plan, registers a fresh generation and launches one
Hugo process into an exclusively owned empty destination. It accepts completed
process supervision, not console messages or directory quietness, as the build
boundary. It then:

1. Decodes the exact package-located manifest and requires the complete request
   to match the verified plan.
2. Checks Hugo's eligible catalog and canonical order against selected members,
   root inclusion, source identities, authored numbering and anchors.
3. Normalizes member IDs/references and relative links using each source page's
   website URL. Raw and normalized HTML retain separate hashes.
4. Validates static DOM/envelope markers, ordered wrappers/headings, contents,
   unique IDs, local references and declared stylesheet links.
5. Resolves and captures supported resources from that generation only, then
   repeats validation over captured bytes before promotion.

The assembly profile (`static-basic-v1`, `member-dom-v1`) excludes scripts,
widgets, SVG, inline CSS/events, responsive-image syntax and repaired malformed
structure. Resource capture traverses supported CSS imports/URLs, preserves their
origin bases and checks PNG/JPEG/font containers. It never fetches HTTP, data URLs
or files from fallback source directories. Hyperlinks are recorded separately.
Symlinks, missing files, ambiguous URL encodings and paths escaping publication
mapping fail. Limits and exact consumer restrictions are documented in the
[preparation profile](../internal/preparation/README.md); an assembly's captured
image/font resource is not automatically admitted to typesetting.

Before launch and promotion, the adapter observes all resolved mounted source
trees, including conservatively captured filtered-out files. Plan checks cover
configuration/package/upstream bytes. A new registered request supersedes older
work even if the new run fails. Only validated, still-current output advances
`state/current-assembly.json`; failed or superseded work leaves it intact.

## Print-design resolution and capture

A reusable base design supplies author-independent page geometry, scaffold,
publication CSS and font requirements. A named derived design pins its base and
declares adaptations. The supplied `book-a5` and `my-book` demonstrate this model;
author changes are part of the selected design, not an extra unrecorded override.

Definitions are strict version-1 JSON. Each base reference pins exact definition
bytes; each definition pins local assets. Resolution replaces supplied geometry
keys, optionally replaces the whole template or requirements file, and appends
base-to-derived CSS in recorded order. Template CSS and publication CSS remain
separate. Ordinary CSS specificity still applies; arbitrary HTML merging and
moving “latest” base references are unsupported.

Each render uses captured resolved bytes, including provenance for definitions,
assets, effective geometry, template, ordered styles and requirements. Original
paths are evidence, not runtime dependencies. A design update requires deliberate
pin adoption. `configure design` accepts the current definition pin after validation;
it does not repair internal asset/base pins.

The default is A5 with one content receiver, authored chapter numbering,
`main > section { break-before:page; }`, no automatic hyphenation, markerless
contents and unwrapped `pre` listings. Line width is the author's/design's
responsibility. Richer scaffolds, folios and running material require further
qualification. See the [design format and API](../print-designs/README.md).

## Font discovery, acceptance and reuse

Font discovery is explicit. `fonts plan` invokes fontfind using pinned requirements
and configured saved catalogs, retains a complete candidate, and reports differences
from the accepted set. `fonts plan show ID` reviews it; `fonts apply ID` applies
those exact captured bytes after freshness/integrity checks. Application does not
rediscover fonts.

Acceptance is scoped to the publication/design-name pair, independent of proof
selection. Ordinary content edits and compatible spacing-only design edits reuse
the captured mapping, font bytes and fallback order. They do not need fontfind,
installed source fonts or the original discovery catalog. Changed requirements,
missing/corrupt accepted bytes or a new target require explicit planning/application.
A new catalog or installed font never silently changes acceptance.

`high-or-moderate-v1` admits HIGH/MODERATE matches only after explicit application;
LOW, unknown confidence, no match or incomplete reports reject the candidate.
Explicit file paths have no invented confidence score and still require apply.
The static consumer profile admits single-face monochrome TrueType, not CFF,
collections, variable/color/bitmap representations or automatic face/axis conversion.
Every fallback/rule is captured even if unused by this chapter.

Saved `fontconfig` and `macos` catalogs are supported. Explicit
`fonts plan --refresh-catalog macos` refreshes a configured provider into new managed
storage for that plan. It does not overwrite author catalogs or accept the result.
Remote acquisition, implicit cache fallback and FontTools execution are not enabled.
See [font workflow](../internal/fontset/README.md) for bounds and APIs.

## Portable prepared-project contract and digests

Preparation consumes a validated assembly, captured design and accepted font set.
It runs no external process. `oink-print-design-v1` removes only the single qualified
assembly stylesheet-link token and binds the captured design's content CSS. All
other HTML bytes, including preformatted whitespace, and the original manifest
remain unchanged. Original assembly/resources are inventoried evidence.

The qualified `tyse-pre-v1` profile admits the chapter's prose, headings, code and
generated markerless ToC. It rejects authored lists, images, tables, embedded
resources, unsupported CSS and broader scaffolds even where assembly capture can
represent them. Profile admission is not a glyph-coverage or successful-pagination
guarantee. The [preparation guide](../internal/preparation/README.md) is the detailed
profile usage guide. The precise admission rules are:

- HTML includes the document envelope, headings, paragraphs, section/article/div
  containers, anchors, code/pre, basic emphasis/span/blockquote and generated
  markerless `nav > ul > li` contents. Authored lists, images, tables, line-break
  elements, inline styles and behavior/resource attributes fail.
- Content CSS consists of complete resource-free rule blocks with simple
  type/class/ID/universal selectors, descendant/child/sibling combinators and
  selector lists. Admitted declarations cover selected font/color, spacing,
  article-break and markerless-list properties. At-rules, functions, escapes,
  attribute/pseudo selectors and unknown declarations fail even in nonmatching
  rules. Colors use basic names or 3/6-digit hex; lengths use bounded px/pt/em/rem
  or unitless zero. The consumer remains responsible for cascade/specificity.
- Designs must establish `body {hyphens:none}`, `pre {white-space:pre}` when needed,
  and `.tyse-toc {list-style:none}` or `list-style-type:none` when needed. Other
  hyphenation/whitespace policies and visible list markers are not admitted.
- The scaffold has one page template with one `tyse-page` and one `tyse-main`
  receiver. Geometry must match the resolved settings; author template sheets
  may change page/receiver background paint only.

The structural stylesheet accepted by `oink-print-design-v1` has byte SHA-256
`2b84b47c2961840e283379bfec725a933b41efead81772a2a4f44c38dc18cc05`.
Unknown source CSS or link qualifiers fail; changes require explicit transform
qualification. Descriptor limits are 1 MiB, 4096 files, 64 MiB per file and
512 MiB total. The materialized reader further limits each file to 32 MiB and
rejects symlink components.

A project contains `document.html`, `manifest.json`, `fonts.yaml`, every mapped font,
the captured design, original inputs/provenance and `tyse-project.json`. The consumer
descriptor has exactly seven fields: `schema_version`, `generation`, `html`, `styles`,
`manifest`, `fonts`, `files`. Every other file has an exact size/SHA-256 entry; the
descriptor does not inventory itself. TySE treats the manifest as opaque JSON;
the adapter checks selection/manifest/DOM agreement and complete resource closure.

Prepared projects validate and relocate using their own bytes. TySE receives
explicit relocated `--publication`, `--template`, `--template-css` and `--output`
arguments. No original site, design path, source font or catalog is required.

Use ordinary SHA-256 of exact file bytes for shared content identities:

```text
fileDigest = SHA256(fileBytes)
```

`tyse/file/v1` names this scheme outside the hash input. The consumer's `sha256`
fields remain lowercase 64-character hexadecimal strings. Fontfind's
`fonts/fontfind-<digest>.ttf` names use the same byte digest. The adapter computes
it from captured bytes at the handoff.

Existing internal `file-…` revisions instead hash
`"tyse-hugo/file/v1" + NUL + fileBytes`. Stripping their textual prefix does not
produce a shared content digest. Their meanings remain unchanged. Configuration,
environment, request and preparation-recipe identities remain distinct structured
hashes; a recipe identity is not the digest of its resulting file.

## Rendering, publication and status

`build` coordinates fresh assembly, design capture, accepted-font reuse, portable
preparation, TySE execution, qpdf validation and publication. It does not plan/apply
an overlay, accept fonts or repair design pins implicitly. `prepare` instead
requires an existing validated assembly matching current plan/source observations.

Each render materializes private copies into an owned job and writes candidate
output outside those inputs. The no-shell supervisor enforces time budgets, bounded
logs and descendant cleanup. Executable identities and captured inputs are checked
before and after work. A candidate needs a complete successful TySE process plus
`qpdf --check` and `qpdf --show-npages`, both successful, with positive page count
and unchanged bytes. qpdf warnings are failures. Structural validation does not
prove visual fidelity, accessibility or arbitrary layout correctness.

Prepared input, operation, render attempt and displayed PDF have separate identities:

```text
Prepared input B → render fails
Displayed PDF   → last successful result from input A
Status          → B failed; showing A
```

One atomic pipeline-reference update selects eligible success. Failed, cancelled,
timed-out or superseded work cannot replace the last PDF. No successful output
means no PDF is presented. A late older completion, a competing attempt for the
same request, and an away-and-back settings change cannot overwrite current work.
Positive commits recheck settings identity/revision, plan observation, source digest,
assembly selection, design pins and accepted font reference under workspace then
settings locks. These are cooperative locks and before/after observations, not an
atomic snapshot against arbitrary external editors.

Workflow failure before a renderer starts also has a retained operation receipt.
Terminal render/PDF selection remains authoritative if final advisory receipt
writing fails. `status` launches no tools and reports `external_freshness:
not-rechecked`; matching a registered request is not proof of fresh live source.

`recover` explicitly marks abandoned work interrupted, refuses active job leases,
and never adopts orphan candidate PDFs. Startup of preview does not recover jobs.
Generation IDs are internal provenance, not author-managed serial numbers.
[Rendering policy](../internal/render/README.md) documents the detailed boundary.

## Browser preview

`serve` observes the existing owned workspace over loopback HTTP. It serves the
wrapper, read-only status, full-state SSE events and `/pdfs/ID/document.pdf`. It
launches no tools or builds and stays attached to its startup workspace.

Only a new eligible PDF identity navigates the iframe. Failure/status events keep
the previous viewer and identify its provenance. Reconnection receives a complete
snapshot. The atomically selected `previous_pdfs` list admits historical committed
IDs after restart; successful unselected candidates are never HTTP resources.
Each PDF/range request verifies immutable bytes, with HEAD and ETag support.
Slow/disconnected clients cannot hold build locks or invalidate publication.

The wrapper and protocol are tested; the native-PDF visual acceptance gate remains
open. See [preview design and limits](tyse-live-pdf-preview.md) for the routes,
connection behavior and desktop-browser check still required.

## Storage and module ownership

Managed workspaces have a settings-path ownership marker, complete artifact
inventories and atomic references. Reads reject modified/missing/extra files and
symlinks. Jobs and raw Hugo output are mutable execution areas; retained inputs
and results are independent immutable captures. Atomic rename gives visibility,
not a claim of directory durability through power loss. Raw logs/probes remain
private; preview serves no arbitrary workspace file.

| Package | Responsibility |
| --- | --- |
| `project`, `contract` | Typed settings, request/manifest/descriptor schemas, identities and edits |
| `workspace`, `pipeline` | Ownership, inventories, jobs, locks, stage records and retained dependency graphs |
| `process`, `hugo` | Bounded external execution; source/effective-config/mount inspection and capability coverage |
| `integration`, `plan` | Package/upstream binding, collision checks, exact overlays, verification and explicit application |
| `assembly`, `resources` | Member normalization, manifest/DOM checks, URL mapping and bounded resource capture |
| `printdesign`, `fontset`, `preparation` | Resolved design capture, explicit persistent font acceptance and portable project validation |
| `render`, `app` | TySE/qpdf execution, workflow freshness, stage selection, status and recovery |
| `preview`, `cli` | Read-only browser protocol and urfave/cli v3 author commands |

All relevant identities include their actual inputs. The integration package
inventory includes its README; even documentation-only changes to that package
require a refreshed inventory hash and re-planning of previously pinned overlays.

## Open work: automatic rebuild coordination

Output listening and automatic scheduling are not implemented. Preview observes
committed adapter state; it is not a Hugo output listener.

The intended reliable mode remains an adapter-supervised one-shot Hugo build into
a fresh generation: successful process completion, validation and capture precede
any ready notification. No Hugo code modification is needed. A future wrapper can
publish an explicit generation receipt/inventory only after that boundary.

Attaching to independently written live output is a weaker mode. Filesystem events,
parseable manifests, quiet periods, LiveReload, timing messages or a build-lock
file do not establish a successful complete rebuild. Any such observer needs a
separate capability/profile, bounded settling, complete dependency capture,
before/after checks and explicit uncertainty. It must not pretend that a quiet
folder is a transaction. Coalescing, cancellation policy, ready-record schema,
startup recovery and performance need their own design/qualification.

The remaining browser, toolchain, format, publication and operational extensions
are tracked once in [open work](OINK-INTEGR-PLAN.md#open-work).
