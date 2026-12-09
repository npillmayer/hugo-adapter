//go:build darwin || linux

package process

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Reexecute this test binary: the runner never needs a shell or a network tool.
func TestProcessHelper(t *testing.T) {
	if os.Getenv("TYSE_PROCESS_HELPER") != "yes" {
		return
	}
	args := os.Args
	for len(args) > 0 && args[0] != "--" {
		args = args[1:]
	}
	args = args[1:]
	switch args[0] {
	case "echo":
		cwd, _ := os.Getwd()
		_ = json.NewEncoder(os.Stdout).Encode(struct {
			Args                  []string
			Cwd, Value, Inherited string
		}{args[1:], cwd, os.Getenv("EXPLICIT"), os.Getenv("UNEXPECTED")})
	case "fail":
		fmt.Fprint(os.Stderr, "private-error-token")
		os.Exit(7)
	case "flood":
		fmt.Fprint(os.Stdout, strings.Repeat("x", 16384))
		fmt.Fprint(os.Stderr, strings.Repeat("e", 16384))
	case "sleep":
		time.Sleep(20 * time.Second)
	case "writer":
		for {
			_ = os.WriteFile(os.Getenv("WRITER_FILE"), []byte(time.Now().String()), 0600)
			time.Sleep(10 * time.Millisecond)
		}
	case "descendant", "descendant-pipes":
		cmd := exec.Command(os.Args[0], "-test.run=^TestProcessHelper$", "--", "writer")
		cmd.Env = os.Environ()
		if args[0] == "descendant-pipes" {
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
		}
		if err := cmd.Start(); err != nil {
			os.Exit(9)
		}
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(os.Getenv("WRITER_FILE")); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	os.Exit(0)
}
func helper(t *testing.T, mode string) Command {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return Command{Executable: exe, Args: []string{"-test.run=^TestProcessHelper$", "--", mode}, Dir: t.TempDir(), Env: []string{"TYSE_PROCESS_HELPER=yes"}}
}
func TestRunnerExplicitInvocation(t *testing.T) {
	t.Setenv("UNEXPECTED", "must-not-inherit")
	c := helper(t, "echo")
	args := []string{"a b", "$(touch never)", "`false`", "--arg=value"}
	c.Args = append(c.Args, args...)
	c.Env = append(c.Env, "EXPLICIT=chosen")
	r := (ProcessRunner{}).Run(context.Background(), c)
	if !r.Success() || !r.Summary.CleanupComplete {
		t.Fatalf("%+v: %s", r, r.PrivateError())
	}
	var got struct {
		Args                  []string
		Cwd, Value, Inherited string
	}
	if err := json.Unmarshal(r.Stdout(), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Args, args) || canonical(got.Cwd) != canonical(c.Dir) || got.Value != "chosen" || got.Inherited != "" {
		t.Fatalf("%+v", got)
	}
}
func TestRunnerFailuresAndBounds(t *testing.T) {
	p := ProcessRunner{Timeout: 250 * time.Millisecond, Grace: 30 * time.Millisecond, CleanupTimeout: 250 * time.Millisecond, MaxStdout: 512, MaxStderr: 512}
	for _, tc := range []struct{ mode, status string }{{"fail", "failed"}, {"flood", "output_limit"}, {"sleep", "timed_out"}} {
		t.Run(tc.mode, func(t *testing.T) {
			r := p.Run(context.Background(), helper(t, tc.mode))
			if r.Success() || r.Summary.Status != tc.status {
				t.Fatalf("%+v", r)
			}
			if len(r.Stdout()) > 512 || len(r.Stderr()) > 512 {
				t.Fatal("unbounded output")
			}
			if tc.mode == "fail" {
				if *r.Summary.ExitCode != 7 || !strings.Contains(string(r.Stderr()), "private-error-token") {
					t.Fatal("diagnostics lost")
				}
				b, _ := json.Marshal(r)
				if strings.Contains(string(b), "private-error-token") || strings.Contains(fmt.Sprintf("%#v", r), "private-error-token") {
					t.Fatal("private diagnostics exported")
				}
			}
		})
	}
	c := helper(t, "sleep")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	if r := p.Run(ctx, c); r.Summary.Status != "cancelled" {
		t.Fatalf("%+v", r)
	}
	c.Executable = filepath.Join(c.Dir, "missing")
	if r := p.Run(context.Background(), c); r.Summary.Status != "launch_failed" || r.Summary.Started {
		t.Fatalf("%+v", r)
	}
}
func TestRunnerStopsDescendantWriters(t *testing.T) {
	for _, mode := range []string{"descendant", "descendant-pipes"} {
		t.Run(mode, func(t *testing.T) {
			c := helper(t, mode)
			file := filepath.Join(c.Dir, "writer")
			c.Env = append(c.Env, "WRITER_FILE="+file)
			r := (ProcessRunner{Timeout: 2 * time.Second, CleanupTimeout: 200 * time.Millisecond}).Run(context.Background(), c)
			if r.Success() {
				t.Fatal("successful leader left a descendant")
			}
			before, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			time.Sleep(100 * time.Millisecond)
			after, err := os.ReadFile(file)
			if err != nil || string(before) != string(after) {
				t.Fatal("writer survived cleanup")
			}
		})
	}
}

func canonical(p string) string {
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return p
	}
	return resolved
}
