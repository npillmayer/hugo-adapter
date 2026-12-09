// Package process supervises explicit external commands without a shell.
package process

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

type Command struct {
	Executable string
	Args       []string
	Dir        string
	Env        []string
}
type ProcessSummary struct {
	Status          string        `json:"status"`
	Started         bool          `json:"started"`
	ExitCode        *int          `json:"exit_code,omitempty"`
	Duration        time.Duration `json:"duration_ns"`
	StdoutBytes     int64         `json:"stdout_bytes"`
	StderrBytes     int64         `json:"stderr_bytes"`
	Truncated       bool          `json:"truncated"`
	CleanupComplete bool          `json:"cleanup_complete"`
}
type ProcessResult struct {
	Summary        ProcessSummary
	stdout, stderr []byte
	detail         string
}

// Result captures private diagnostics for controlled runners and tool adapters.
// Formatting/JSON still expose only the summary, never these bytes or details.
func Result(summary ProcessSummary, stdout, stderr []byte, detail string) ProcessResult {
	if summary.ExitCode != nil {
		code := *summary.ExitCode
		summary.ExitCode = &code
	}
	return ProcessResult{summary, append([]byte(nil), stdout...), append([]byte(nil), stderr...), detail}
}

func (r ProcessResult) Success() bool                { return r.Summary.Status == "succeeded" }
func (r ProcessResult) Stdout() []byte               { return append([]byte(nil), r.stdout...) }
func (r ProcessResult) Stderr() []byte               { return append([]byte(nil), r.stderr...) }
func (r ProcessResult) PrivateError() string         { return r.detail }
func (r ProcessResult) MarshalJSON() ([]byte, error) { return json.Marshal(r.Summary) }
func (r ProcessResult) String() string               { b, _ := r.MarshalJSON(); return string(b) }
func (r ProcessResult) GoString() string             { return r.String() }

type Runner interface {
	Run(context.Context, Command) ProcessResult
}
type ProcessRunner struct {
	Timeout               time.Duration
	MaxStdout, MaxStderr  int
	Grace, CleanupTimeout time.Duration
}

func (p ProcessRunner) defaults() ProcessRunner {
	if p.Timeout <= 0 {
		p.Timeout = 30 * time.Second
	}
	if p.MaxStdout <= 0 {
		p.MaxStdout = 4 << 20
	}
	if p.MaxStderr <= 0 {
		p.MaxStderr = 256 << 10
	}
	if p.Grace <= 0 {
		p.Grace = 200 * time.Millisecond
	}
	if p.CleanupTimeout <= 0 {
		p.CleanupTimeout = 2 * time.Second
	}
	return p
}

type capture struct {
	mu       sync.Mutex
	data     []byte
	total    int64
	limit    int
	overflow chan struct{}
	once     sync.Once
}

func (b *capture) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	b.total += int64(n)
	keep := min(n, b.limit-len(b.data))
	b.data = append(b.data, p[:keep]...)
	if keep < n {
		b.once.Do(func() { close(b.overflow) })
	}
	return n, nil
}
func (p ProcessRunner) Run(parent context.Context, c Command) (result ProcessResult) {
	p = p.defaults()
	start := time.Now()
	result.Summary.Status = "launch_failed"
	defer func() { result.Summary.Duration = time.Since(start) }()
	if !filepath.IsAbs(c.Executable) || !filepath.IsAbs(c.Dir) {
		result.detail = "executable and working directory must be absolute"
		return
	}
	ctx, cancel := context.WithTimeout(parent, p.Timeout)
	defer cancel()
	if ctx.Err() != nil {
		result.Summary.Status = contextStatus(ctx.Err())
		return
	}
	cmd := exec.Command(c.Executable, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = append([]string{}, c.Env...)
	if err := prepareProcess(cmd); err != nil {
		result.detail = err.Error()
		return
	}
	out := &capture{limit: p.MaxStdout, overflow: make(chan struct{})}
	errout := &capture{limit: p.MaxStderr, overflow: make(chan struct{})}
	cmd.Stdout = out
	cmd.Stderr = errout
	cmd.WaitDelay = p.CleanupTimeout
	if err := cmd.Start(); err != nil {
		result.detail = err.Error()
		return
	}
	result.Summary.Started = true
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	var waitErr error
	stopped := ""
	select {
	case waitErr = <-wait:
	case <-ctx.Done():
		stopped = contextStatus(ctx.Err())
	case <-out.overflow:
		stopped = "output_limit"
	case <-errout.overflow:
		stopped = "output_limit"
	}
	if stopped != "" {
		_ = signalGroup(cmd.Process.Pid, false)
		timer := time.NewTimer(p.Grace)
		select {
		case waitErr = <-wait:
			timer.Stop()
		case <-timer.C:
			_ = signalGroup(cmd.Process.Pid, true)
			waitErr = <-wait
		}
	}
	// Even a zero-exit leader must not leave a same-group writer running.
	leftovers := groupExists(cmd.Process.Pid)
	if leftovers {
		_ = signalGroup(cmd.Process.Pid, true)
	}
	deadline := time.Now().Add(p.CleanupTimeout)
	for groupExists(cmd.Process.Pid) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	result.Summary.CleanupComplete = !groupExists(cmd.Process.Pid) && !errors.Is(waitErr, exec.ErrWaitDelay)
	result.stdout = append([]byte(nil), out.data...)
	result.stderr = append([]byte(nil), errout.data...)
	result.Summary.StdoutBytes = out.total
	result.Summary.StderrBytes = errout.total
	result.Summary.Truncated = out.total > int64(p.MaxStdout) || errout.total > int64(p.MaxStderr)
	if cmd.ProcessState != nil {
		code := cmd.ProcessState.ExitCode()
		result.Summary.ExitCode = &code
	}
	if waitErr != nil {
		result.detail = waitErr.Error()
	}
	switch {
	case stopped != "":
		result.Summary.Status = stopped
	case ctx.Err() != nil:
		result.Summary.Status = contextStatus(ctx.Err())
	case result.Summary.Truncated:
		result.Summary.Status = "output_limit"
	case !result.Summary.CleanupComplete || leftovers:
		result.Summary.Status = "descendant_cleanup"
	case waitErr != nil:
		result.Summary.Status = "failed"
	default:
		result.Summary.Status = "succeeded"
	}
	return
}
func contextStatus(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed_out"
	}
	return "cancelled"
}
