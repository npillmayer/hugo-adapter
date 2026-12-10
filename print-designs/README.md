# Choosing and adapting a print design

Use `book-a5` as a reusable base or `my-book` as a named derived design. The assets
live outside the Hugo site. Registering a definition accepts its exact byte pin;
selecting it for a publication is a separate operation.

## Select a supplied design

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml configure design book-a5 \
  --file /tools/hugo-adapter/print-designs/book-a5/design.json
tyse-hugo --adapter-config /scratch/adapter.yaml configure publication book \
  --print-design book-a5
tyse-hugo --adapter-config /scratch/adapter.yaml design inspect
```

`book-a5` uses an A5 page, 40 CSS px margins, 16 px body text and 12 px unwrapped
listings. It requests static Gentium Plus Regular and Inconsolata Regular. Follow
font plan/review/apply before building; a request is not permission to download or
substitute fonts. The single receiver supplies no running heads, folios or mirrored
margins. Chapter 2 has contents on page 1 and starts on page 2 because every article
has `break-before:page`.

To use a derived design, register [my-book/design.json](my-book/design.json) and
select `my-book` for the publication. Its 44 px left margin, heading color, spacing
and page background demonstrate adaptation. Font acceptance is scoped to the
publication/design name, so a newly selected derived name needs its own explicit
font application even if the requirements match the base.

## Author a definition

Definitions are strict JSON with `schema_version: 1`, a matching `name` and
`profile: "tyse-pre-v1"`. Unknown/duplicate fields, nulls and incorrect pins fail.
Use [book-a5/design.json](book-a5/design.json) and [my-book/design.json](my-book/design.json)
as complete examples.

| Field | Standalone design | Derived design |
| --- | --- | --- |
| `base` | Omit | Pin `name`, local `file`, and exact definition-byte `revision` |
| `settings` | Supply all six geometry keys | Replace supplied keys; omit others to inherit |
| `template` | Local scaffold HTML | Omit to inherit or replace the whole file |
| `requirements` | Local fontfind YAML | Omit to inherit or replace the whole file |
| `content_styles` | Ordered publication CSS paths | Append after inherited publication CSS |
| `template_styles` | Ordered scaffold CSS paths | Append after inherited scaffold CSS |
| `files` | Map each owned asset path to byte SHA-256 | Pin this layer's assets |

Geometry keys are `width`, `height`, `margin_top`, `margin_right`, `margin_bottom`
and `margin_left`, in CSS px. Values must be finite, nonnegative, at most 10,000
and leave a positive receiving area. Preserve `.tyse-page` and `.tyse-main` in the
scaffold. For the current renderer profile, change geometry through these settings;
author template CSS may change page/receiver background paint only.

An empty CSS list adds nothing; it does not remove inherited sheets. Publication
and scaffold CSS are separate streams. Base-to-derived order applies within each;
ordinary specificity still matters. For example, a derived content sheet can use:

```css
h1 { color: #234567; }
p { margin-bottom: 12px; }
main > section { break-before: auto; }
```

Use resource-free CSS without imports or URL/local-font lookups. Required profile
policies include `body {hyphens:none}`, unwrapped `pre`, and a markerless generated
ToC. See [preparation usage](../internal/preparation/README.md) for admitted content.
Line width remains the author's/design's responsibility; no wrapping is added.

## Update pins and adopt changes

All `revision` and `files` pins are ordinary SHA-256 of exact file bytes:

```sh
shasum -a 256 /path/to/derived/publication.css
shasum -a 256 /path/to/base/design.json
```

After an intentional asset edit, update its `files` entry. After changing a base
definition, update each derived `base.revision`. Then register the selected
definition again and inspect it. `configure design` validates the chain; it does
not repair internal pins or resolve a moving latest version.

Asset paths are clean and relative to their owning definition directory: no `..`,
absolute paths, backslashes, colons or symlink components. Base references may
point to another local directory. Local font `path` requirements must refer to
pinned files inside their owning definition; capture makes them portable.

Resolution is limited to 16 layers, 512 declared files, 32 MiB per asset and
128 MiB source bytes. Definitions are at most 1 MiB; active HTML, requirements,
each CSS input and combined template CSS are bounded to 4 MiB. Missing bytes or
pin mismatches fail without fallback.

For Go capture/materialization examples, see [printdesign](../internal/printdesign/README.md).
For the complete author workflow, see [CLI usage](../doc/PIPELINE-CLI.md).
