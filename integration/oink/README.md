# Using the OINK assembly templates

Point the adapter at this external package; do not copy it into the site's theme
or swap site templates. Use the qualified Hugo 0.170.1 / OINK v1.7.0 context and an
explicitly resolved OINK directory.

## Select the package and a proof

After initial site configuration:

```sh
tyse-hugo --adapter-config /scratch/adapter.yaml configure site \
  --integration-dir /tools/hugo-adapter/integration/oink
tyse-hugo --adapter-config /scratch/adapter.yaml configure proof chapter-2 \
  --publication book --include /book/02-structure --root-content omit --toc=true
tyse-hugo --adapter-config /scratch/adapter.yaml configure use chapter-2
tyse-hugo --adapter-config /scratch/adapter.yaml inspect
tyse-hugo --adapter-config /scratch/adapter.yaml hugo plan
tyse-hugo --adapter-config /scratch/adapter.yaml hugo plan show PLAN_ID
tyse-hugo --adapter-config /scratch/adapter.yaml hugo apply PLAN_ID
tyse-hugo --adapter-config /scratch/adapter.yaml assemble
```

Use the returned full plan ID after review. The planner preserves inspected site
mounts and appends the package layouts/static files plus upstream compatibility
aliases. Resolve conflicting project hooks, shortcodes or static paths before
planning; they are not silently replaced. See the [complete setup](../../doc/PIPELINE-CLI.md)
for creating the publication, external resource-cache input and tool context.

## Consume the assembly

The package adds home outputs `tyse` and `tysemanifest`. Physical outputs are
`_tyse/document.html`, `_tyse/manifest.json` and `tyse/print.css`; manifest URLs include
the website base-path prefix. The publication root still comes from the request.

Selection filters OINK's canonical sequence without reordering or renumbering.
Explicit missing/excluded members fail. Root body and generated ToC are controlled
separately. Scoped code-block/ToC dispatch preserves ordinary website output.
`pageTemplate` metadata does not select a downstream print design or fonts.

Use the adapter's validated retained assembly, not arbitrary raw files from a
partially written output directory. `assemble` normalizes member links/anchors,
validates manifest agreement and captures resources. Use `build` for the separately
configured design/font/PDF workflow.

## Customize deliberately

`package.json` inventories exact package bytes, including this README. An intentional
edit requires refreshing its entry with `FileHash` (`SHA256("tyse-hugo/file/v1" + NUL
+ bytes)`, prefixed `file-`). It also invalidates existing plans; re-plan/review/apply.
Stylesheet changes additionally require preparation-transform qualification.

For Go callers, use [integration.Load and BindUpstream](../../internal/integration/README.md).
For disposable real builds, use [qualification inputs](../../doc/qualification/README.md).
