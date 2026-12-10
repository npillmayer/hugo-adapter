# TySE and Hugo: system overview

Hugo remains the authoring frontend: Markdown, front matter, shortcodes and site
resources supply both website and print content. `hugo-adapter` integrates through
external processes, additional output formats and mounted templates/styles.
Neither Hugo's code nor the original site needs modification for the qualified
workflow.

The implemented path is:

```text
configure publication/proof → inspect → plan/apply Hugo overlay
configure print design → plan/review/apply fonts
build → Hugo assembly → portable preparation → TySE → qpdf → committed PDF
serve → browser wrapper and committed build status
```

A proof compiles selected content into a complete document. It preserves authored
chapter numbers and publication order while obtaining its own pagination. This is
not page-range extraction from an existing full-book PDF.

## Responsibilities

| Component | Responsibility |
| --- | --- |
| Hugo | Content availability, page model, Markdown/shortcode/hook rendering and ordinary website output |
| External OINK package | Selection-aware HTML/manifest assembly and scoped compatibility hooks |
| Adapter | Saved intent, inspected configuration, exact overlays, captured resources/design/fonts, validation, process coordination and atomic publication |
| Fontfind | Explicit discovery/collection and explicitly requested catalog refresh |
| TySE and its sibling modules | Font use, shaping, line breaking, layout, pagination and PDF painting |
| qpdf | Structural checking of captured candidate PDF bytes and positive page count |
| Preview | Read-only observation of committed state, immutable PDF serving and SSE status |

The renderer boundary is TySE's portable version-1 prepared-project descriptor,
plus explicit captured page-template arguments. Hugo-specific selection and
manifest agreement remain adapter responsibilities. Runtime rendering does not
need original site, design, discovery catalog or font-source paths.

The default workflow reuses explicitly accepted font bytes. Re-evaluation and
application are separate user operations. Reusable base print designs support
named derived designs with pinned inheritance and a captured resolved design for
each render. A failed or superseded build preserves the last successful PDF and
reports the failure without presenting that PDF as the latest source.

## Current scope

The complete one-shot path is implemented and tested for the English OINK book
chapter fixture, qualified Hugo 0.170.1 and the recorded TySE/fontfind executables.
The browser protocol/wrapper is implemented; native PDF visual acceptance remains
open. Automatic Hugo watching/build scheduling, broader content/layout profiles,
other publication kinds and page-range extraction are separate work.

## Reference documentation

- [OINK integration architecture](OINK-INTEGRATION.md): current decisions,
  configuration ownership, selection, overlays, captured stages and publication.
- [CLI workflow](PIPELINE-CLI.md): concrete configuration, font acceptance,
  assembly/preparation/build, recovery and preview commands.
- [Print-design format](../print-designs/README.md): reusable bases, named derived
  definitions, asset pins, CSS order and capture.
- [Browser preview](tyse-live-pdf-preview.md): actual routes, immutable URLs,
  status/reconnect behavior and viewer limits.
- [Delivery status and open work](OINK-INTEGR-PLAN.md): completed implementation,
  remaining acceptance gate and explicitly separate extensions.
- [Qualification index](qualification/README.md): repeatable tests, fixtures and
  exact tool/input evidence.
