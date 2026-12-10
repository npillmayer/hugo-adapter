# Using Hugo configuration fixtures

Use these inputs to test decoding and comparison against the qualified Hugo
configuration/mount protocol. Use the maintained [real-tool checks](../README.md)
for current product behavior; prototype listings are diagnostic data, not a package
to install or an overlay to copy into a site.

| Input | Use |
| --- | --- |
| [Base config](raw/config-base.json), [candidate config](raw/config-candidate.json) | Compare full effective config with an external overlay |
| [Custom-mount config](raw/config-custom-mounts.json) | Exercise mount options, filtering and watch settings |
| `raw/mounts-*.jsonstream` | Decode consecutive JSON objects while preserving owner/order |
| [Prototype manifest](raw/chapter-2-manifest.json) | Exercise diagnostic data; do not treat it as the current manifest schema |
| `raw/*-error.txt` | Check unsupported tool/mount-setting diagnostics |
| [CSS token probe](raw/css-tokens.json) | Inspect lexical behavior, not resource closure |

Use [commands.json](commands.json) and [report.json](report.json) to identify the
exact invocation/tool associated with a fixture. Raw `/tmp` paths are evidence,
not usable portable settings. Reproduction must use fresh disposable destinations
and copied sources; never replay recorded mutation paths against an original site.
Keep raw bytes unchanged so decoder and digest checks remain meaningful.
