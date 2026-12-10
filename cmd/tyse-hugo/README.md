# Running tyse-hugo

Build from the module root with Go 1.25 or newer:

```sh
GOTOOLCHAIN=local GOWORK=off go build -o /tmp/tyse-hugo ./cmd/tyse-hugo
/tmp/tyse-hugo --help
```

Keep adapter settings and work storage outside the authored site. Follow the
[complete setup example](../../doc/PIPELINE-CLI.md) to configure site/proof/design/
tools, apply a verified Hugo overlay and explicitly accept fonts.

## Build and preview

Once setup is complete:

```sh
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml build
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml --format json status
/tmp/tyse-hugo --adapter-config /scratch/adapter.yaml serve --listen 127.0.0.1:0
```

Open the printed preview URL and run further builds in another terminal. Preview
shows committed PDF/status; it does not watch sources or trigger builds. A failed
build preserves the previous PDF with its originating status. Native viewer
support depends on the browser; see [preview usage](../../doc/tyse-live-pdf-preview.md).

`assemble` stops at HTML/manifest/resources. `prepare` creates a portable project
from a current validated assembly. `recover` explicitly marks abandoned work and
refuses active owners. Build prerequisites are never accepted implicitly.

SIGINT/SIGTERM cancels the command context; cancellation exits 130. Machine-readable
operation output goes to stdout, progress/startup information to stderr. For
embedding without process exit, use [cli.Run](../../internal/cli/README.md).
