# Integration delivery status and open work

**Status as of 2026-12-10:** the planned implementation is delivered for the
qualified English chapter-2 workflow, from Hugo content through accepted fonts,
portable preparation, rendering, PDF publication and browser preview. The phased
implementation plan has no remaining coding phase. One acceptance item remains:
verify actual PDF display and replacement in a supported desktop browser.
Accordingly, the complete browser-preview acceptance gate is still open.

This file is the current delivery checklist and remaining work list. The
[architecture](OINK-INTEGRATION.md) describes the implementation;
[CLI workflow](PIPELINE-CLI.md) documents its use. Development chronology is not
part of either reference. Machine-readable qualification evidence and regression
fixtures remain under [qualification](qualification/README.md).

## Delivered capabilities

| Capability | Owner | Acceptance evidence |
| --- | --- | --- |
| Strict settings, named publications/proofs, explicit activation | `project`, `contract`, `cli` | Typed edits, strict decoders, comment preservation and revision-conflict tests |
| Effective Hugo inspection with explicit capability coverage | `hugo`, `process` | Real config/mount probes, partial-context rejection and process-failure controls |
| External OINK selection-aware HTML/manifest templates | `integration`, Hugo templates | Chapter/all/subset/root/ToC controls; ordinary website preserved |
| Exact overlay planning, verification and explicit application | `plan` | Full effective-config/mount comparison; preservation, collisions, stale inputs and idempotence |
| One-shot assembly, DOM/resource validation and promotion | `app`, `assembly`, `resources` | Fresh destinations, manifest agreement, source observations and failure/supersession controls |
| Pinned reusable base and named derived print designs | `printdesign` | Inheritance, explicit pin adoption, CSS order, capture and relocation checks |
| Explicit font planning/application and persistent reuse | `fontset`, `app` | HIGH/MODERATE policy, exact candidate application, requirement drift, missing/corrupt inputs and discovery-free rebuilds |
| Portable prepared projects using TySE's existing v1 contract | `preparation`, `pipeline`, `contract` | Descriptor/inventory/DOM/font closure, disconnected-source relocation and consumer rejection controls |
| Supervised TySE rendering and qpdf validation | `render`, `process` | Real chapter/control PDFs, malformed/zero-page failures, timeout/cancellation and input/tool drift |
| Atomic PDF selection, truthful status and explicit recovery | `app`, `workspace` | Last-success preservation, competing/superseded attempts, settings away/back, lease and restart controls |
| Author workflow through urfave/cli v3 | `cli` | Compiled executable from unrelated cwd; explicit prerequisites, text/JSON identities and private-value redaction |
| Loopback HTTP/SSE preview of committed PDFs | `preview`, `cli` | Separate `serve`/`build` processes, immutable ranges/HEAD/ETags, failed-build preservation, reconnect/restart and orderly shutdown |
| Native browser PDF pixels | Browser smoke test | **Open**; wrapper behavior verified, actual native display not yet qualified |

## Qualified context

| Component | Qualification boundary |
| --- | --- |
| Hugo | Exact 0.170.1 gate, including official release-banner spelling; 0.172.0 is not qualified |
| OINK | `github.com/pgsty/oink v1.7.0`, explicit local replacement and bound upstream source bytes |
| Site/config | English book; explicit ordered YAML/JSON roots; external cache input and overlay; Go/Hugo workspaces disabled |
| TySE/fontfind | Exact retained executable identities in the qualification reports; a different sibling build needs requalification |
| Font inputs | Captured static Gentium Plus Regular and Inconsolata Regular fixture bytes; explicit font acceptance |
| Preparation | `tyse-pre-v1`, `oink-print-design-v1`; unwrapped `pre`, generated markerless ToC, bounded resource-free content CSS |
| PDF validation | qpdf 12.4.3, `qpdf-structural-v1`; exit-zero structure check and positive page count |
| Host | Recorded real-tool runs on macOS ARM64 with Go 1.27.4; adapter module requires Go 1.25 or newer |

The assembly profile can capture resources that the preparation profile does not
admit to rendering. In particular, authored lists, images, tables and richer CSS
are not accepted merely because a sibling library can represent them. See the
[preparation profile](../internal/preparation/README.md) for precise restrictions.
There is no general HTML/CSS, glyph-coverage, pagination or visual-fidelity claim.

## Acceptance summary

The recorded full regression run enables all real-tool fixtures with zero skipped
tests. Separate deterministic race tests, vet and CLI build pass. Disposable
fixtures produce base, edited-source and named derived-design chapter PDFs, each
with two structurally validated pages. Rebuilds retain the accepted font set after
source fonts/catalogs are removed and fontfind is unavailable. Failed and stale
work preserves the previous PDF and records failure.

All 145 ordinary website output files match the baseline in the executable
acceptance run. Original-input inventories cover 471 site files, including 33 Git
metadata files, and 1,303 cached OINK files, plus recorded tool/source-font hashes.
Those inputs remain unchanged. No qualification command targets the original site
for a Hugo build or edits sibling/Hugo source.

The browser wrapper visibly updates on a real publication and keeps the same PDF
identity on renderer failure. Refresh, page reload, disconnected status and
same-port server restart reconstruct the last success and latest recorded failure.
The in-app browser showed a blank native-PDF area, including a minimal HTTP control
without preview headers. Native-browser automation did not provide reliable PDF
pixel evidence. HTTP success and qpdf validation do not close this visual gate.

Evidence records describe their exact captured inputs. Updating documentation does
not rewrite those records or imply a fresh qualification of other executables.

## Open work

| Item | Required outcome / ownership | Scope |
| --- | --- | --- |
| Native PDF browser acceptance | On a supported desktop browser, see actual chapter pixels, replace PDF after success, retain it with failure status after a failed build, then verify refresh/reconnect/restart | Remaining acceptance gate for delivered preview |
| Current toolchain qualification | Verify/synchronize the TySE module graph for a reproducible ordinary build and qualify fresh TySE/fontfind binaries; extend Hugo support only with config/mount/output and website-preservation controls | New versions cannot inherit fixture qualification by name |
| Broader Hugo configuration | TOML, config-directory precedence, ordinary module resolution/workspaces, additional languages and URL policies with explicit coverage/provenance | Additional inspection/planning capabilities |
| Broader publications | Documentation hierarchies, blog chronology, editorial ordering, cross-section collections, ancestor prose, richer front matter, numbering and omitted-target policies | New explicit selection/manifest policies; preserve current behavior |
| Richer content/layout | Authored lists, images, tables, more CSS, whitespace/hyphenation modes, glyph coverage, overflow behavior, running material, folios and page-numbered contents | Qualify in owning typesetter/DOM/layout modules before widening adapter admission |
| Font preparation/providers | Explicit face/axis conversion, variable/CFF/collection/color support where viable, remote acquisition and FontTools execution | Separate opt-in policy and consumer-profile qualification |
| Automatic rebuilds | Supervised one-shot scheduling or a separately qualified weaker live-output observer; ready receipts, coalescing, cancellation and startup policy | No Hugo patches; filesystem quietness is not completion |
| Operational scaling | Artifact retention/garbage collection, large-PDF memory/streaming, resource limits and power-loss durability | Preserve active immutable viewer URLs and last-success semantics |
| Additional preview frontends | Browser matrix, controlled PDF.js, optional native viewers, source synchronization and diagnostic overlays | No current zoom/scroll-retention or PDF.js/native integration claim |
| PDF quality beyond structure | Visual regression, clickable links, text extraction/copy, accessibility and document-specific layout completeness | qpdf structure checks alone are insufficient |

Page-range extraction from a complete layout remains outside current scope and is
not a prerequisite for selective compilation.

## Completion and change rules

Closing the native visual gate completes acceptance of the implemented preview
milestone. Other rows are independent future extensions, not unfinished coding
steps from the delivered plan.

New capability work must keep the original site/Hugo unchanged, use disposable
fixtures, define an explicit profile/capability boundary and retain meaningful
failure/reuse/concurrency controls. Font changes require explicit acceptance;
base-design updates require pin adoption; stale plans require review/application.
No failure may silently substitute fonts, repair settings or publish partial PDFs.

Generated package artifacts are integrity-pinned, including the integration
README. Updating an inventoried file changes the package identity even if rendered
behavior is unchanged. Refresh the inventory entry, then re-plan/apply before
using an existing setup that pins the old package. Raw qualification artifacts
retain their recorded identities.
