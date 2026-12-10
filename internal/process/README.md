# Running external tools

Supply an absolute executable, absolute working directory, literal argument list
and complete environment. No shell is involved. Nil `Env` is empty; it never
inherits ambient values. `Lookup` searches only absolute entries in the supplied
PATH when given a bare executable name.

## Supervise a command

```go
package example

import (
    "context"
    "fmt"
    "time"

    "github.com/npillmayer/hugo-adapter/internal/process"
)

func inspectTool(ctx context.Context, exe, dir string, env []string) error {
    command := process.Command{
        Executable: exe, Args: []string{"--version"}, Dir: dir, Env: env,
    }
    if _, err := process.Capture(command); err != nil {
        return err
    }
    result := (process.ProcessRunner{Timeout: 10 * time.Second}).Run(ctx, command)
    if !result.Success() {
        return fmt.Errorf("tool probe: %s", result.Summary.Status)
    }
    return nil
}
```

`Capture` identifies executable/context bytes without running the tool. It does
not qualify a version or replace freshness checks before a later launch.

Check `Success()`, not just the leader's exit code. Timeout, cancellation,
truncated output and leftover process-group writers all prevent success.
Defaults are 30 seconds, 4 MiB stdout, 256 KiB stderr, 200 ms termination grace
and 2 seconds cleanup. Process supervision requires Darwin or Linux.

`ProcessResult` formatting/JSON exposes only its summary. `Stdout()`, `Stderr()`
and `PrivateError()` intentionally expose private diagnostics; retain or parse
them deliberately rather than copying them into public errors. Inject a `Runner`
for deterministic tests, preserving those result semantics.
