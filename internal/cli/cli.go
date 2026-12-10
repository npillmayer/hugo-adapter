// Package cli exposes the tyse-hugo command tree through Run.
//
// Pass arguments including the executable name, an explicit base environment and
// separate stdout/stderr writers. Run returns an exit code instead of terminating
// the process. Operations emit one result; help/version use ordinary text output.
// Use --format json for the versioned public envelope. Private tool logs and
// configuration evidence are retained in managed storage, not emitted in results.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/app"
	"github.com/npillmayer/hugo-adapter/internal/contract"
	"github.com/npillmayer/hugo-adapter/internal/fontset"
	"github.com/npillmayer/hugo-adapter/internal/hugo"
	"github.com/npillmayer/hugo-adapter/internal/plan"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
	u "github.com/urfave/cli/v3"
)

// Result is the schema-versioned public command envelope. Data is command-specific;
// raw tool output and environment values must stay in private evidence.
type Result struct {
	SchemaVersion int                   `json:"schema_version"`
	Command       string                `json:"command"`
	Status        string                `json:"status"`
	ExitCode      int                   `json:"exit_code"`
	AdapterConfig string                `json:"adapter_config,omitempty"`
	Timeout       string                `json:"timeout,omitempty"`
	Data          any                   `json:"data,omitempty"`
	Processes     []hugo.ProcessSummary `json:"hugo_processes"`
	Tools         []ToolProcess         `json:"tool_processes,omitempty"`
	Diagnostics   []contract.Diagnostic `json:"diagnostics"`
	Next          string                `json:"next,omitempty"`
}
type failure struct {
	code    int
	message string
}

// Error returns a caller-safe message with no private process details.
func (e failure) Error() string { return e.message }
func invalid(s string) error    { return failure{2, s} }

type invocation struct {
	result Result
	env    []string
	stderr io.Writer
	cwd    string
	runner hugo.Runner
}

// Run writes one versioned result for operations, including argument failures.
// Explicit --help/--version use urfave's ordinary text output in either format.
// It returns an adapter status, never calls os.Exit, and owns no global flags.
func Run(ctx context.Context, args, env []string, stdout, stderr io.Writer) int {
	return run(ctx, args, env, stdout, stderr, nil)
}
func run(ctx context.Context, args, env []string, stdout, stderr io.Writer, runner hugo.Runner) int {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	inv := &invocation{env: append([]string{}, env...), stderr: stderr, cwd: cwd, runner: runner,
		result: Result{SchemaVersion: 1, Command: "arguments", Status: "failed", Processes: []hugo.ProcessSummary{}, Diagnostics: []contract.Diagnostic{}}}
	var help bytes.Buffer
	root := inv.command()
	root.Writer = &help
	root.ErrWriter = &help // parse errors are converted below; do not echo private argv
	root.ExitErrHandler = func(context.Context, *u.Command, error) {}
	var configureErrors func(*u.Command)
	configureErrors = func(c *u.Command) {
		c.DisableSliceFlagSeparator = true
		c.OnUsageError = func(context.Context, *u.Command, error, bool) error {
			return invalid("Invalid arguments; use --help for this command.")
		}
		for _, sub := range c.Commands {
			configureErrors(sub)
		}
	}
	configureErrors(root)
	err = root.Run(ctx, args)
	if err == nil && inv.result.Command == "arguments" && help.Len() > 0 {
		if _, e := io.Copy(stdout, &help); e != nil {
			return 6
		}
		return 0
	}
	format := root.String("format")
	// Parsing may fail before the global option is reached. Recover only this
	// presentation choice; no semantic flags are reparsed or acted upon.
	if format != "json" {
		for n, a := range args {
			if a == "--format=json" || (a == "--format" && n+1 < len(args) && args[n+1] == "json") {
				format = "json"
			}
		}
	}
	code := classify(ctx, err, inv.allProcesses())
	inv.result.ExitCode = code
	if err != nil {
		inv.result.Status = "failed"
		if inv.result.Command == "build" || inv.result.Command == "prepare" || inv.result.Command == "fonts plan" || inv.result.Command == "serve" {
			if code == 124 {
				inv.result.Status = "timed_out"
			}
			if code == 130 {
				inv.result.Status = "cancelled"
			}
		}
		message := "Operation failed; inspect the diagnostic codes and retained evidence."
		var f failure
		var prerequisite *app.Prerequisite
		if errors.As(err, &f) {
			message = f.message
		} else if errors.As(err, &prerequisite) {
			message = prerequisite.Message
			inv.result.Next = prerequisite.Next
		} else if errors.Is(err, fontset.ErrNotAccepted) || errors.Is(err, fontset.ErrOutdated) {
			message = "Accepted fonts are missing or out of date for this publication/design."
			inv.result.Next = "fonts plan, review with fonts plan show ID, then fonts apply ID."
		} else if errors.Is(err, plan.ErrStale) || errors.Is(err, app.ErrInvalidated) {
			message = "Settings or inputs no longer match the plan. Run hugo plan and apply its verified ID."
		} else if errors.Is(err, plan.ErrBlocked) {
			message = "A matching verified applied plan is required. Inspect the site, then plan and apply."
		} else if errors.Is(err, app.ErrPrerequisite) {
			message = "Assembly context needs preparation; inspect diagnostics, use configure site --prepare-assembly for the resource cache, then plan and apply."
		} else if errors.Is(err, workspace.ErrUnowned) || errors.Is(err, workspace.ErrConflict) || errors.Is(err, workspace.ErrCorrupt) {
			message = "Managed storage ownership, integrity or revision check failed; existing state was preserved."
		} else if code == 124 {
			message = "Operation timed out."
		} else if code == 130 {
			message = "Operation cancelled."
		}
		inv.result.Diagnostics = append(inv.result.Diagnostics, contract.Diagnostic{Code: fmt.Sprintf("cli_exit_%d", code), Phase: inv.result.Command, Message: message})
		fmt.Fprintln(stderr, message)
	} else if inv.result.Status == "failed" {
		inv.result.Status = "ok"
	}
	if format == "json" {
		e := json.NewEncoder(stdout)
		e.SetIndent("", "  ")
		if e.Encode(inv.result) != nil {
			return 6
		}
	} else if err := renderText(stdout, inv.result); err != nil {
		return 6
	}
	return code
}
func classify(ctx context.Context, err error, processes []hugo.ProcessSummary) int {
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return 124
		}
		return 130
	}
	for _, p := range processes {
		if p.Status == "timed_out" {
			return 124
		}
		if p.Status == "cancelled" {
			return 130
		}
	}
	if err == nil {
		return 0
	}
	var f failure
	if errors.As(err, &f) {
		return f.code
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return 124
	}
	if errors.Is(err, context.Canceled) {
		return 130
	}
	for _, p := range processes {
		if p.Status != "succeeded" {
			return 4
		}
	}
	var prerequisite *app.Prerequisite
	if errors.As(err, &prerequisite) || errors.Is(err, fontset.ErrNotAccepted) || errors.Is(err, fontset.ErrOutdated) || errors.Is(err, app.ErrSuperseded) || errors.Is(err, plan.ErrBlocked) || errors.Is(err, plan.ErrStale) || errors.Is(err, hugo.ErrIncomplete) || errors.Is(err, hugo.ErrStale) || errors.Is(err, app.ErrInvalidated) || errors.Is(err, app.ErrPrerequisite) || errors.Is(err, workspace.ErrUnowned) || errors.Is(err, workspace.ErrConflict) || errors.Is(err, workspace.ErrBusy) || errors.Is(err, workspace.ErrCorrupt) || os.IsNotExist(err) {
		return 3
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return 6
	}
	return 1
}
func (i *invocation) begin(c *u.Command, name string, nargs int) error {
	i.result.Command = name
	if c.NArg() != nargs {
		return invalid("Wrong number of arguments; use --help for this command.")
	}
	if c.String("format") != "text" && c.String("format") != "json" {
		return invalid("--format must be text or json")
	}
	file := c.String("adapter-config")
	if file == "" {
		return invalid("--adapter-config must name a file")
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(i.cwd, file)
	}
	i.result.AdapterConfig = filepath.Clean(file)
	return nil
}
func (i *invocation) process(ctx context.Context, c *u.Command) (context.Context, context.CancelFunc, hugo.Runner, error) {
	timeout := c.Duration("timeout")
	if timeout <= 0 {
		return ctx, func() {}, nil, invalid("--timeout must be positive")
	}
	i.result.Timeout = timeout.String()
	ctx, cancel := context.WithTimeout(ctx, timeout)
	r := i.runner
	if r == nil {
		r = hugo.ProcessRunner{Timeout: timeout}
	}
	fmt.Fprintln(i.stderr, i.result.Command+": checking inputs…")
	return ctx, cancel, observer{r, i}, nil
}

type observer struct {
	runner     hugo.Runner
	invocation *invocation
}

// Run records a public Hugo summary and redacts captured environment values
// from forwarded diagnostic lines; complete stdout remains private evidence.
func (o observer) Run(ctx context.Context, c hugo.Command) hugo.ProcessResult {
	r := o.runner.Run(ctx, c)
	o.invocation.result.Processes = append(o.invocation.result.Processes, r.Summary)
	// Hugo's config/stdout is private evidence. Emit diagnostics only, with
	// captured process values removed, including values supplied by overrides.
	redact := func(s string) string {
		values := []string{}
		for _, entry := range c.Env {
			_, v, _ := strings.Cut(entry, "=")
			if v != "" {
				values = append(values, v)
			}
		}
		sort.Slice(values, func(a, b int) bool { return len(values[a]) > len(values[b]) })
		for _, v := range values {
			s = strings.ReplaceAll(s, v, "<redacted>")
		}
		return s
	}
	if b := r.Stderr(); len(b) > 0 {
		fmt.Fprintln(o.invocation.stderr, redact(string(b)))
	}
	for _, line := range strings.Split(string(r.Stdout()), "\n") {
		if strings.HasPrefix(line, "WARN ") || strings.HasPrefix(line, "ERROR ") {
			fmt.Fprintln(o.invocation.stderr, redact(line))
		}
	}
	return r
}
func stringFlag(name, usage string) u.Flag { return &u.StringFlag{Name: name, Usage: usage} }
func sliceFlag(name, usage string) u.Flag  { return &u.StringSliceFlag{Name: name, Usage: usage} }
func timeoutFlag() u.Flag {
	return &u.DurationFlag{Name: "timeout", Value: 2 * time.Minute, Usage: "Total operation timeout"}
}
func detailsFlag() u.Flag {
	return &u.BoolFlag{Name: "details", Usage: "Show complete plan, exact overlay and before/after changes"}
}
func (i *invocation) command() *u.Command {
	missing := func(ctx context.Context, c *u.Command) error {
		_ = i.begin(c, c.FullName(), 0)
		return invalid("Choose a subcommand; use --help for available commands.")
	}
	return &u.Command{Name: "tyse-hugo", Usage: "Configure, assemble and typeset Hugo publications", Version: "0.1.0", DisableSliceFlagSeparator: true,
		Flags: []u.Flag{&u.StringFlag{Name: "adapter-config", Value: "tyse.yaml", Usage: "Adapter settings file (no parent-directory search)"}, &u.StringFlag{Name: "format", Value: "text", Usage: "Result format: text or json"}}, Action: missing,
		Commands: []*u.Command{
			{Name: "configure", Usage: "Edit desired settings; does not apply or build", Action: missing, Commands: []*u.Command{
				{Name: "site", Usage: "Set Hugo context and external storage", Flags: []u.Flag{
					stringFlag("source", "Hugo source directory"),
					stringFlag("environment", "Hugo environment"),
					stringFlag("work-dir", "External managed build workspace"),
					stringFlag("integration-dir", "External OINK integration package"),
					stringFlag("hugo-executable", "Hugo executable name or path"),
					sliceFlag("hugo-config", "Ordered Hugo config filename; repeat to replace the list"),
					&u.BoolFlag{Name: "hugo-config-auto", Usage: "Return to automatic config discovery"},
					stringFlag("hugo-config-dir", "Hugo config directory, source-relative"),
					stringFlag("clock", "Fixed Hugo clock (RFC3339); empty clears"),
					stringFlag("base-url", "Hugo base URL; empty clears"),
					sliceFlag("set-env", "Explicit NAME=VALUE process override"),
					sliceFlag("unset-env", "Remove a name from Hugo's environment"),
					sliceFlag("inherit-env", "Remove a stored override"),
					&u.BoolFlag{Name: "prepare-assembly", Usage: "Retain and select external resource-cache base config"},
					&u.BoolFlag{Name: "git-info", Usage: "Explicit enableGitInfo policy (requires --prepare-assembly)"},
				}, Action: i.site},
				{Name: "publication", ArgsUsage: "NAME", Usage: "Create or edit a named publication", Flags: []u.Flag{
					stringFlag("root", "Logical publication root"),
					stringFlag("language", "Language identifier"),
					stringFlag("order", "Ordering policy (navigation)"),
					stringFlag("chapter-numbers", "Numbering policy (authored)"),
					stringFlag("root-content", "include or omit"),
					stringFlag("page-template", "Typesetter page template identifier"),
					stringFlag("print-design", "Registered named print design"),
				}, Action: i.publication},
				{Name: "proof", ArgsUsage: "NAME", Usage: "Create or edit a proof without selecting it", Flags: []u.Flag{
					stringFlag("publication", "Publication name"),
					sliceFlag("include", "Logical member path; repeat to replace selection"),
					&u.BoolFlag{Name: "all", Usage: "Select all members"},
					stringFlag("root-content", "include, omit or inherit"),
					&u.BoolFlag{Name: "toc", Usage: "Include table of contents"},
					stringFlag("omitted-references", "Reference policy (website)"),
				}, Action: i.proof},
				{Name: "use", ArgsUsage: "NAME", Usage: "Select the desired proof", Action: i.use},
				{Name: "show", Usage: "Show saved settings with environment values redacted", Action: i.show},
				{Name: "design", ArgsUsage: "NAME", Usage: "Register a pinned local base or derived design", Flags: []u.Flag{stringFlag("file", "Pinned design definition JSON")}, Action: i.configureDesign},
				{Name: "tool", ArgsUsage: "tyse|fontfind|qpdf", Usage: "Configure one downstream tool", Flags: []u.Flag{stringFlag("executable", "Executable name or path"), stringFlag("tool-timeout", "Per-invocation budget, e.g. 45s"), sliceFlag("set-env", "Explicit NAME=VALUE override"), sliceFlag("unset-env", "Remove a process environment name"), sliceFlag("inherit-env", "Remove a stored override")}, Action: i.configureTool},
				{Name: "fonts", Usage: "Configure saved discovery catalogs and acceptance policy", Flags: []u.Flag{sliceFlag("catalog", "PROVIDER=PATH; repeat to replace catalogs"), &u.BoolFlag{Name: "clear-catalogs"}, stringFlag("policy", "high-or-moderate-v1")}, Action: i.configureFonts},
			}},
			{Name: "inspect", Usage: "Inspect source and effective Hugo configuration", Flags: []u.Flag{&u.BoolFlag{Name: "source-only", Usage: "Read source configuration without running Hugo"}, timeoutFlag()}, Action: i.inspect},
			{Name: "hugo", Usage: "Review and apply external overlays", Action: missing, Commands: []*u.Command{
				{Name: "plan", Usage: "Create and verify a retained overlay; does not apply or build", Flags: []u.Flag{detailsFlag(), timeoutFlag()}, Action: i.createPlan, Commands: []*u.Command{{Name: "show", ArgsUsage: "PLAN_ID", Usage: "Review retained plan; external freshness not rechecked", Flags: []u.Flag{detailsFlag()}, Action: i.showPlan}}},
				{Name: "apply", ArgsUsage: "PLAN_ID", Usage: "Recheck and select an explicit verified plan", Flags: []u.Flag{timeoutFlag()}, Action: i.applyPlan},
			}},
			{Name: "assemble", Usage: "Build, validate, capture resources and promote the applied plan", Flags: []u.Flag{timeoutFlag()}, Action: i.assemble},
			{Name: "status", Usage: "Read desired and retained state without launching tools", Action: i.status},
			{Name: "design", Usage: "Inspect a configured print design", Action: missing, Commands: []*u.Command{{Name: "inspect", ArgsUsage: "[NAME]", Usage: "Resolve the named or active design without discovery", Action: i.inspectDesign}}},
			{Name: "fonts", Usage: "Explicit font discovery, review and acceptance", Action: missing, Commands: []*u.Command{
				{Name: "plan", Usage: "Discover a candidate without accepting it", Flags: []u.Flag{stringFlag("refresh-catalog", "Explicitly refresh this configured provider first"), timeoutFlag()}, Action: i.fontPlan, Commands: []*u.Command{{Name: "show", ArgsUsage: "ID", Usage: "Review a retained font candidate", Action: i.fontShow}}},
				{Name: "apply", ArgsUsage: "ID", Usage: "Accept exactly the retained candidate", Action: i.fontApply},
			}},
			{Name: "prepare", Usage: "Prepare the current validated assembly with accepted fonts", Flags: []u.Flag{timeoutFlag()}, Action: i.workflow},
			{Name: "build", Usage: "Assemble, prepare and publish a PDF using the applied Hugo plan", Flags: []u.Flag{timeoutFlag()}, Action: i.workflow},
			{Name: "recover", Usage: "Mark abandoned pipeline work as interrupted; never adopt candidate PDFs", Action: i.recoverPipeline},
			{Name: "serve", Usage: "Preview committed PDFs and status; never build or recover", Flags: []u.Flag{&u.StringFlag{Name: "listen", Value: "127.0.0.1:1314", Usage: "Literal loopback IP:port; port 0 chooses a free port"}, &u.DurationFlag{Name: "poll-interval", Value: 500 * time.Millisecond, Usage: "Committed-state observation interval (50ms–1m)"}}, Action: i.serve},
		}}
}
