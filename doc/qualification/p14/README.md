# Checking committed PDF preview

Use ephemeral loopback listeners and disposable workspaces. Ordinary checks need
permission to bind local TCP, but no external network service:

```sh
go test ./internal/preview ./internal/cli \
  -run 'Test(Source|HTTP|Loopback|PreviewCLI)' -count=1 -timeout=90s
```

For real separate-process `serve`/`build` checks:

1. Set the [CLI acceptance inputs](../p13/README.md).
2. Set `TYSE_P14_PREVIEW=1` to enable preview observations and server restart.
3. Optionally set `TYSE_P14_FIXTURE` to a **new absolute disposable directory**
   to retain the workspace/executable for manual browser checks. Never use an
   original site or existing directory.
4. Set `TYSE_P13_OUTPUT` to a new disposable directory for PDFs and
   `preview-observations.json`.
5. Run the compiled executable test:

```sh
go test ./internal/cli -run '^TestRealPDFCLIMilestone$' -count=1 -timeout=480s -v
```

The retained `fixture-environment.json` supplies the isolated environment for
repeat fixture builds. It is local fixture data, not an HTTP resource.

## Inspect protocol and browser behavior

Check initial/no-PDF status, immutable ranges/HEAD/ETags, failed-build preservation,
full initial/reconnect snapshots, restart reconstruction, slow clients, unavailable
state, loopback/Host/Origin/method restrictions, candidate/file rejection and
shutdown. Serving must leave the workspace unchanged and launch no tools.

For a manual browser check, open the printed preview URL from the retained
fixture. Observe actual chapter pixels, edit/rebuild replacement, a deliberate
renderer failure that preserves the prior PDF, refresh, SSE disconnect and restart.
Use **Open PDF** to distinguish inline viewer restrictions. Do not claim zoom/scroll
retention across replacements or infer native display from HTTP/qpdf success.

The native desktop visual gate remains open; use
[browser-smoke.json](browser-smoke.json) to understand the blank in-app PDF control
and already observed wrapper behavior before extending qualification.
[report.json](report.json) identifies exact tools/fonts;
[preview-observations.json](preview-observations.json) supplies reference HTTP
observations. Raw logs/PDFs are not general browser-matrix or layout qualification.

Stop all disposable listeners after checks. Preserve retained evidence and write
new output separately. See [server usage](../../../internal/preview/README.md) and
[remaining acceptance](../../OINK-INTEGR-PLAN.md#open-work).
