# Portable prepared projects

P11 consumes retained assembly, captured P9 design and accepted P10 font-set
references. It runs no Hugo, fontfind, catalog, download, FontTools or TySE process.
[Rendering and publication](../render/README.md) are implemented by P12; author
CLI commands are documented in the [P13 workflow](../../doc/PIPELINE-CLI.md).

## Operations and storage

`Build(ctx, repository, Inputs)` opens and revalidates the three inputs, checks the
publication/design target and effective font requirements, and returns an immutable
snapshot. `Snapshot.Retain` stores it without selecting a current stage. `Open`
revalidates the retained stage against its dependency graph and captured originals.

`Snapshot.Materialize` writes regular private copies into an empty absolute
`os.Root`, with the descriptor last. It returns `Binding.InputArgs()`:

```text
--publication <root>/project
--template <root>/project/design/<captured-template>
--template-css <root>/project/design/template.css
```

The caller supplies a PDF output outside these immutable inputs. Cancellation or
a write failure may leave unselected job files; materialization never replaces an
existing destination. `Files()` and `Descriptor()` return defensive copies.

`Load(root)` verifies a relocated bundle using only its bytes and supplies new
template arguments under that root. It does not open the historical paths in
provenance or require the original workspace. `Verify(files)` performs the same
semantic and inventory validation on project-relative in-memory files. Validation
establishes consistency and profile admission, not producer authenticity or a new
act of font acceptance.

`app.Preparer.Prepare` consumes explicit captured inputs for a registered P8
pipeline request and selects accepted fonts/prepared input together only after
validation and retention. Its expected revision/request guard rejects older
completions. Failure preserves the previous project/PDF. The build/CLI layer
still owns translating current saved settings into those inputs and checking
desired-state freshness; preparation does not infer a live site request or change
the publication's accepted-font registry.

```text
project/
  tyse-project.json
  document.html
  manifest.json
  fonts.yaml
  fonts/fontfind-<sha256>.ttf
  design/                         complete captured design, including scaffold
  evidence/preparation.json       generation, profile, transform, input references
  evidence/assembly/              original retained assembly and resource closure
  evidence/font-acceptance.json
  evidence/font-candidate/        plan, raw collection report and captured catalogs
```

The descriptor has exactly TySE v1's seven fields. Every other project file,
including unused font rules/fallbacks, original assembly resources, catalog
evidence and page scaffold inputs, has a byte size and ordinary SHA-256 entry.
The descriptor does not inventory itself. `stage.json` remains outside the
consumer project in managed storage. Normalized source paths and original manifest
URLs are historical evidence; runtime content/styles/fonts/template paths are local.

## Qualified transform and presentation

`oink-print-design-v1` removes only the single qualified assembly stylesheet-link
token. Every other HTML byte, including pre/code whitespace, is preserved. The
known structural stylesheet's SHA-256 is
`2b84b47c2961840e283379bfec725a933b41efead81772a2a4f44c38dc18cc05`.
Unknown styles or link qualifiers fail. Updating that stylesheet requires explicit
transform qualification; arbitrary author CSS is never silently discarded.

The captured print design replaces that structural sheet with its ordered content
style stream. Original HTML/CSS and the byte-identical original manifest remain
inventoried evidence. The descriptor is authoritative for runtime stylesheet
binding. Member order, authored numbering, wrappers, ToC membership, IDs and
fragment references are checked again against the original manifest after the
transform. Nothing is renumbered, flattened or rewritten to conceal unsupported
content.

The initial profile is deliberately smaller than all HTML/CSS that downstream
libraries may support:

- HTML: document metadata/envelope, headings, paragraphs, section/article/div
  containers, anchors, code/pre, basic emphasis/span/blockquote, and the generated
  markerless `nav > ul > li` ToC. Authored lists, images, tables, line-break elements,
  embedded resources, inline styles and behavior attributes fail admission.
- Content CSS: complete resource-free rule blocks; simple type/class/ID/universal
  selectors, descendant/child/sibling combinators and selector lists; selected
  font/color, spacing, article-break and markerless-list declarations. No at-rules,
  functions, escapes, attribute/pseudo selectors or unknown declarations, even
  in nonmatching rules. Colors use basic named colors or 3/6-digit hex; lengths
  use bounded px/pt/em/rem or unitless zero. Normal CSS order/specificity and
  `!important` remain the consumer's responsibility.
- A design must establish `body {hyphens:none}`, `pre {white-space:pre}` when
  needed, and `.tyse-toc {list-style:none}` (or `list-style-type:none`) when needed.
  Other hyphenation/whitespace policies and visible list markers are rejected.
- Scaffold: one page template with one `tyse-page` and one `tyse-main` receiver.
  Geometry must be P9's resolved settings; author template sheets may alter
  page/receiver background paint. More elaborate scaffolds need qualification.

The visible-list gate follows an actual qualified-binary failure, not a change to
authored content: the retained P7 TySE executable fails pagination for the added
body list, while the otherwise identical two-member control renders without it.
See [P11 findings](../../doc/OINK-INTEGR-PLAN.md#22-p11-implementation-record--2026-12-09).
The generated markerless ToC remains intact and works with multiple members.

## Validation boundaries

Descriptor bounds match TySE v1: 1 MiB, 4096 files, 64 MiB per file, 512 MiB total.
The current materialized reader further limits individual files to 32 MiB,
consistent with the existing resource/font captures. It checks each file before
retaining it, rejects all symlink components, and never fetches a URL. An
inventoried image is still an unsupported rendering input in this profile.

Portable verification repeats retained-assembly closure checks, compares the
derived document to the exact transform, validates design/style bindings, checks
the accepted review against the raw collection report and every font byte, and
rejects extra/missing producer files. Missing or corrupt files never trigger
rediscovery or repair. Fonts retain P10's static TrueType/HIGH-or-MODERATE policy.
Content-specific glyph coverage, fitting, pagination and PDF completeness remain
render-time responsibilities; admitted preparation is not a promise of successful
layout for arbitrary text.
