# Captured print designs, version 1

P9 supplies a reusable [book-a5](book-a5/design.json) and a named derived
[my-book](my-book/design.json). These assets live outside Hugo's site/theme and
are consumed by `internal/printdesign`. They are not Hugo assembly templates.
P13 will expose the author workflow through the CLI; P9 supplies internal APIs.

`book-a5` has a 148 × 210 mm page (559.370079 × 793.700787 CSS px), 40 px margins,
16 px body text and 12 px unwrapped monospace listings. Its font requirements
request static Gentium Plus Regular and Inconsolata Regular. Those requests are
inputs to future font planning, not permission to download or substitute fonts.
The P9 fixture qualifies the exact static fonts recorded in P7. The default has
one receiving frame; it does not supply mirrored margins, running heads or folios.

`my-book` inherits the page size, scaffold, requirements and article treatment.
It replaces the left margin with 44 px, adds heading color and paragraph spacing,
and changes the page background through separate publication/template CSS.

## Definitions and pins

Design definitions use **strict JSON**, independently versioned from the adapter's
YAML settings. Unknown/duplicate fields, nulls and unsupported versions/profiles
fail. Every definition requires `schema_version: 1`, a `name`, and
`profile: "tyse-pre-v1"`. The selected name must match the definition's name.

| Field | Standalone design | Derived design |
| --- | --- | --- |
| `base` | Absent | `{ "name": "book-a5", "file": "../book-a5/design.json", "revision": "<SHA-256>" }` |
| `settings` | All six geometry values | Replace only supplied keys |
| `template` | Required local HTML file | Omit to inherit; supply to replace the entire HTML file |
| `requirements` | Required fontfind YAML file | Omit to inherit; supply to replace the entire requirements file |
| `content_styles` | Ordered publication CSS files | Append after inherited publication CSS |
| `template_styles` | Ordered scaffold CSS files | Append after inherited scaffold CSS |
| `files` | Map of local asset paths to exact byte SHA-256 | Pins assets owned by this definition, including local font resources |

The geometry keys are `width`, `height`, `margin_top`, `margin_right`,
`margin_bottom`, `margin_left`, all numeric CSS px. Values must be finite,
nonnegative and at most 10,000; the receiving area must have positive dimensions.
Width/height replace individual dimensions. An empty CSS list adds nothing; it
does not remove inherited styles. There is no arbitrary HTML merge or general
template engine.

The adapter settings' `pipeline.designs.<name>.revision` and each `base.revision`
are **ordinary SHA-256 of exact definition-file bytes**. Each definition pins its
asset bytes in `files`, so changing an upstream stylesheet without updating the
pin fails. Adopting an update means deliberately updating asset pins, then the
definition pin and any derived/base references. Nothing resolves “latest.” P9
does not automatically refresh these pins or edit settings.

Asset paths are relative to their owning definition directory. They must be
clean local paths, with no `..`, absolute path, backslash, colon or symlink
component. Base references may point to other local definition directories;
relative base paths resolve beside the referring definition. Active template,
requirements and CSS role paths must be distinct and listed in `files`.
All declared assets are captured, including superseded inherited inputs.

Resolution is bounded to 16 layers, 512 declared source files, 32 MiB per asset
and 128 MiB source bytes. Definitions are at most 1 MiB; active template,
requirements and each CSS input are at most 4 MiB. The combined template CSS is
also bounded to 4 MiB. Missing bytes, mismatched revisions, cycles and exceeded
limits fail; they never trigger fallback to another design.

## Cascade and resources

The HTML scaffold uses `.tyse-page` and `.tyse-main`. Resolution emits geometry
rules for these classes; a replacement scaffold must retain them. Embedded
template styles precede generated geometry, then base template styles, then
derived template styles. Publication styles remain a separate ordered stream.
Only template styles are concatenated for TySE's single `--template-css` argument.
The capture inventories both original sheets and the generated combined file.

These are ordinary author CSS rules. Later equally specific declarations win;
more specific selectors and inline declarations still take precedence, subject
to `!important`. The supplied base uses simple element/class selectors to make
adaptation straightforward. Geometry settings supply defaults; more specific
authored template CSS can override them too. Captured settings do not claim to
be the final computed CSS layout.

The article default is exactly `main > section { break-before:page; }`, including
the first article after front matter. The old, more specific adjacent-section
rule is absent. A derived sheet can deliberately replace this with
`main > section { break-before:auto; }`. Consequently the chapter-2 fixture has
two A5 pages: contents, then chapter. Listings use `white-space:pre`; line width
is the author's/design's responsibility, with no automatic wrapping.

The current consumer loads no CSS imports or image URLs. P9 therefore rejects
at-rules, URL/local-font lookups and dynamic functions outside the bounded CSS
scanner, as well as resource-bearing template elements/attributes. It checks
complete rule boundaries before concatenation. Comments/quoted text are scanned
as units, not searched with a URL regex. Relative CSS resource bases cannot be
silently changed because resource-bearing CSS is not admitted. Supporting such
resources later requires a separate qualified capture/rebasing design.

Font requirements may use fontfind `find` requests or explicit local `path`
sources. A local path is resolved relative to its requirements file and must
refer to a pinned file inside that definition's directory. It is captured and
rewritten to `fonts/<byte-sha256>.<extension>` in effective `requirements.yaml`.
Original requirements bytes and resources remain in the provenance capture.
Changing a local font's bytes thus changes the effective requirements digest;
spacing-only edits leave that digest unchanged. This is dependency capture,
not confirmation that an arbitrary font file is supported by TySE. Fontfind's
strict requirements validation, discovery and application policy belong to P10.

## Capture and use

`printdesign.Resolve` performs local reads and returns an immutable snapshot.
`Snapshot.Retain` stores a P8 `designs` artifact; `printdesign.Open` verifies and
reopens it without reading the originals. `app.CaptureDesign` connects these
operations to the explicit publication `printDesign` in resolved settings.
The legacy `pageTemplate` assembly field does not select a design implicitly.
Chapter selection has no effect on design identity.

The artifact retains original definitions, their declared assets, the effective
geometry, template, ordered CSS, requirements and `resolved.json` provenance.
Its design revision is the SHA-256 of `resolved.json`, which inventories the
captured bytes. This is distinct from the definition pin in settings. Captures
with the same inputs are deterministic; artifact allocation still has its own
storage ID. Source-relative definitions remain identical after source relocation.

`Snapshot.Materialize` copies the capture into an empty disposable job directory.
Its binding returns absolute template, combined template-CSS, requirements and
ordered publication-CSS paths. `Binding.TemplateArgs()` supplies:

```text
--template <capture>/sources/00/assets/pages.html
--template-css <capture>/template.css
```

The template path reflects the layer that last replaced it. No original source
path is needed to render from the materialized capture. Cancellation/failure may
leave unselected job files; no current pipeline state or PDF is selected by P9.
P10–P12 will consume these captured inputs for font acceptance, preparation and
rendering. Full CSS/DSL/font compatibility is checked by those consumers; P9's
capture checks do not claim general browser CSS support.
