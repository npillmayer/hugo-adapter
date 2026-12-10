package hugo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// BuildResult combines the finite Hugo process outcome with its private pre-build probe evidence.
type BuildResult struct {
	Process ProcessResult
	Probes  []ProbeEvidence
}

// Build verifies the concrete finite invocation before running it. expected is
// the freshly verified candidate config with only its publishdir rebound to
// the exclusive generation destination. No flags are guessed from stdout.
func Build(ctx context.Context, runner Runner, command Command, language string, expected Object) (BuildResult, error) {
	mode := map[string]int{}
	destination := ""
	for i, arg := range command.Args {
		if arg == "--watch=false" || arg == "--renderToMemory=false" {
			mode[arg]++
		}
		if arg == "--watch" || strings.HasPrefix(arg, "--watch=") && arg != "--watch=false" || arg == "--renderToMemory" || strings.HasPrefix(arg, "--renderToMemory=") && arg != "--renderToMemory=false" {
			return BuildResult{}, fmt.Errorf("finite disk invocation required")
		}
		if arg == "--destination" {
			if destination != "" || i+1 == len(command.Args) {
				return BuildResult{}, fmt.Errorf("one destination required")
			}
			destination = command.Args[i+1]
		}
	}
	var expectedDestination string
	_ = json.Unmarshal(expected["publishdir"], &expectedDestination)
	if mode["--watch=false"] != 1 || mode["--renderToMemory=false"] != 1 || destination == "" || destination != expectedDestination {
		return BuildResult{}, fmt.Errorf("unbound finite build context")
	}
	if runner == nil {
		runner = ProcessRunner{}
	}
	var result BuildResult
	probe := func(name string, args []string) ProcessResult {
		c := command
		c.Args = args
		r := runner.Run(ctx, c)
		result.Probes = append(result.Probes, ProbeEvidence{Name: name, Executable: c.Executable, Args: c.Args, Directory: c.Dir, Process: r.Summary, Stdout: r.Stdout(), Stderr: r.Stderr(), Error: r.PrivateError()})
		return r
	}
	help := probe("build-help", []string{"build", "--help"})
	if !help.Success() {
		return result, processError(help)
	}
	for _, flag := range []string{"--destination", "--watch", "--renderToMemory"} {
		if !strings.Contains(string(help.Stdout()), flag) {
			return result, fmt.Errorf("missing finite-build capability")
		}
	}
	// --watch is a build-only mode switch in 0.170.1. Its explicit false value
	// is qualified by build help; config accepts the remaining disk context.
	args := []string{"config"}
	for _, arg := range command.Args {
		if arg != "--watch=false" {
			args = append(args, arg)
		}
	}
	args = append(args, "--format", "json", "--printZero", "--lang", language)
	config := probe("launch-config", args)
	if !config.Success() {
		return result, processError(config)
	}
	v, err := DecodeConfig(config.Stdout())
	if err != nil {
		return result, err
	}
	canonical := func(value any) []byte {
		b, _ := json.Marshal(value)
		d := json.NewDecoder(bytes.NewReader(b))
		d.UseNumber()
		var x any
		_ = d.Decode(&x)
		b, _ = json.Marshal(x)
		return b
	}
	if !bytes.Equal(canonical(v.Raw), canonical(expected)) {
		return result, fmt.Errorf("launch config differs beyond allocated destination")
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	command.Args = append([]string{"build"}, command.Args...)
	result.Process = runner.Run(ctx, command)
	if !result.Process.Success() {
		return result, processError(result.Process)
	}
	return result, nil
}
