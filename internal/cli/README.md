# Calling the CLI from Go

Use `Run` with arguments including the executable name, an explicit environment
and separate output writers. It returns an exit code and does not call `os.Exit`
or install process signal handlers. The command binary supplies its signal context.

## Capture machine-readable status

```go
package example

import (
    "bytes"
    "context"

    "github.com/npillmayer/hugo-adapter/internal/cli"
)

func statusJSON(ctx context.Context, settings string, env []string) (int, string, string) {
    var stdout, stderr bytes.Buffer
    code := cli.Run(ctx, []string{
        "tyse-hugo", "--adapter-config", settings, "--format", "json", "status",
    }, env, &stdout, &stderr)
    return code, stdout.String(), stderr.String()
}
```

Operations emit one schema-v1 `Result` on stdout, including argument failures.
Help/version produce ordinary text even with `--format json`. Progress, safe error
messages and the preview startup URL go to stderr. Raw tool logs and environment
values belong in private managed evidence. Check `ExitCode` and command-specific
`Data`; artifact presence alone does not establish publication.

| Exit | Handle as |
| --- | --- |
| 0 | Completed operation/observation |
| 1 | Unclassified operation failure |
| 2 | Invalid arguments/settings edit |
| 3 | Missing/stale prerequisite, supersession, ownership/integrity/revision conflict |
| 4 | Supervised child-process failure |
| 5 | Assembly/preparation/PDF validation failure |
| 6 | Other local I/O/reporting failure |
| 124 | Timeout |
| 130 | Cancellation |

Paths passed on the command line resolve from the current directory; saved paths
resolve beside the settings file. `--adapter-config` defaults to `./tyse.yaml`
without parent-directory search. Run commands serially when a shared working
directory or output writer could change.

Use the [author workflow](../../doc/PIPELINE-CLI.md) for configuration, explicit
plan/application, font acceptance, build, recovery and preview examples.
