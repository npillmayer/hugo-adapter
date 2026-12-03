# TySE / OINK assembly package 0.1.0

This local package adds the `tyse` HTML and `tysemanifest` JSON home outputs
to the qualified Hugo 0.170.1 / OINK v1.7.0 setup. It is an input to the adapter,
not an installed theme, a CLI, or a PDF renderer.

`package.json` records exact package file hashes, format definitions, physical
artifact locations, profiles, and upstream compatibility requirements. Load it
with `internal/integration.Load`; bind the actually resolved OINK directory with
`BindUpstream`. The binding checks the three compatibility files and records the
whole upstream tree digest. There is no implicit theme discovery or download.
File hashes are SHA-256 over `tyse-hugo/file/v1` followed by a NUL and file bytes.
The descriptor's own bytes contribute the package identity; it does not list
itself in its file inventory. Intentional edits require updated inventory hashes.

The caller supplies a complete schema-v1 `params.tyse.request`. Both outputs use
`tyse/resolve.html`, which asks OINK's `book/pages.html` for the canonical sequence,
excludes `no_print` members, filters without reordering, and handles root content
separately. Explicit selection of missing, hidden, draft-excluded, root, or
`no_print` pages fails when those pages are absent from the eligible sequence.
No selection-aware replacement of OINK's shared navigation partial is installed.

Render scope is `tyse:<publication>:<language>:<config_revision>`, using Hugo's
[named Markup scope](https://gohugo.io/methods/page/markup/). The code-block
dispatcher emits escaped static code in that scope. The `book-toc` dispatcher
suppresses the authored list because the assembly provides its selected list
when requested. In ordinary scopes both dispatchers call the original OINK
templates through the two declared alias file mounts. Project overrides or
collisions with package/alias paths must be rejected before composing an overlay.
`CheckProjectClaims` expects the planner's full list of project virtual file
paths, including nonstandard mounts. `AdditionalMounts` returns additions only;
preserving all existing mounts and verifying precedence remain P4 responsibilities.

Raw HTML uses the contract's hex-encoded member anchors and checked source URL,
file, role, and number metadata. After a successful Hugo exit, call
`assembly.NormalizeMembers` once with the strict manifest and bound base URL.
It uses the Go [HTML parser](https://pkg.go.dev/golang.org/x/net/html) to namespace
member IDs and ID references, internalize selected-page links, resolve omitted
links against their source website pages, and preserve code text. Raw and
normalized bytes have separate digests. It never rewrites Markdown or raw output.

The normalizer accepts explicitly balanced static HTML. Unsupported elements,
inline styles/events, responsive-image syntax, duplicate IDs, unresolved local
references, and wrapper/manifest disagreement fail. This is transformation
coverage, not full `static-basic-v1` validation: P5 must still validate plan and
request agreement, metadata, stylesheet/resource closure, files, and promotion.
Page-template metadata does not establish font availability or pagination.

Physical outputs are `_tyse/document.html`, `_tyse/manifest.json`, and
`tyse/print.css`. Manifest URLs include the site's base-path prefix; the physical
paths do not. Keep raw and normalized documents separate in a managed generation.
The initial qualification covers the English starter book, ordinary headings,
links, inline/fenced code, its root contents shortcode and final chapter callout.
It does not qualify every OINK shortcode or dynamic embed.

Acceptance tests are in `internal/integration/assembly_test.go`; the plan records
the opt-in disposable fixture command. All generated websites stay in temporary
directories. No source-site edit or Git operation is part of this package.
