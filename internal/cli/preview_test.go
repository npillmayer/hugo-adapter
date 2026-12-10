package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/app"
	"github.com/npillmayer/hugo-adapter/internal/preview"
	"github.com/npillmayer/hugo-adapter/internal/workspace"
)

// Used by real-tool acceptance too: serve and build are independent executables.
type cliPreview struct {
	url    string
	stop   func()
	events []preview.Snapshot
}

func startCLIPreview(t *testing.T, binary, file, caller string, env []string) *cliPreview {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	c := exec.CommandContext(ctx, binary, "--adapter-config", file, "--format=json", "serve", "--listen", "127.0.0.1:0", "--poll-interval", "50ms")
	c.Dir = caller
	c.Env = env
	var out bytes.Buffer
	c.Stdout = &out
	stderr, e := c.StderrPipe()
	if e != nil {
		cancel()
		t.Fatal(e)
	}
	if e = c.Start(); e != nil {
		cancel()
		t.Fatal(e)
	}
	ready := make(chan string, 1)
	scanned := make(chan struct{})
	go func() {
		defer close(scanned)
		scanner := bufio.NewScanner(stderr)
		sent := false
		for scanner.Scan() {
			line := scanner.Text()
			if !sent && strings.HasPrefix(line, "Preview: ") {
				ready <- strings.TrimSuffix(strings.TrimPrefix(line, "Preview: "), "/preview")
				sent = true
			}
		}
	}()
	stop := sync.OnceFunc(func() {
		_ = c.Process.Signal(os.Interrupt)
		e := c.Wait()
		cancel()
		<-scanned
		var r Result
		if json.Unmarshal(out.Bytes(), &r) != nil || r.ExitCode != 130 || len(r.Processes) != 0 || len(r.Tools) != 0 {
			t.Errorf("serve shutdown: %v %s", e, &out)
		}
	})
	t.Cleanup(stop)
	var url string
	select {
	case url = <-ready:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("preview did not announce readiness")
	}
	return &cliPreview{url: url, stop: stop}
}
func (p *cliPreview) check(t *testing.T, want app.WorkflowResult) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		res, e := (&http.Client{Timeout: 2 * time.Second}).Get(p.url + "/status")
		if e == nil {
			var state preview.Snapshot
			e = json.NewDecoder(res.Body).Decode(&state)
			res.Body.Close()
			if e == nil && state.Request == want.State.Request && state.Status == want.Operation.Status {
				if (state.PDF == nil) != (want.State.PDF == nil) || (state.PDF != nil && state.PDF.ID != want.State.PDF.ID) {
					t.Fatal("preview/CLI PDF disagree", state, want.State)
				}
				if state.PDF != nil {
					res, e = (&http.Client{Timeout: 3 * time.Second}).Get(p.url + state.PDF.URL)
					if e != nil {
						t.Fatal(e)
					}
					b, err := io.ReadAll(res.Body)
					res.Body.Close()
					if err != nil || res.StatusCode != 200 || !bytes.Equal(b, fixtureRead(t, want.Artifacts["pdf"])) {
						t.Fatal("preview bytes differ from committed PDF", err)
					}
				}
				p.events = append(p.events, state)
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("preview did not observe separate CLI commit", want.Operation.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestPreviewCLIReadOnlyAndArguments(t *testing.T) {
	file, root := configured(t)
	store, e := workspace.Open(filepath.Join(root, "work"), file)
	if e != nil {
		t.Fatal(e)
	}
	store.Close()
	before := fixtureInventory(t, root)
	for _, args := range [][]string{{"serve", "--listen", "0.0.0.0:0"}, {"serve", "--poll-interval", "0"}, {"serve", "extra"}} {
		r, _, _ := invoke(t, file, args...)
		if r.ExitCode != 2 {
			t.Fatal(args, r)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	var out, errout bytes.Buffer
	code := Run(ctx, []string{"tyse-hugo", "--adapter-config", file, "--format=json", "serve", "--listen", "127.0.0.1:0"}, nil, &out, &errout)
	var r Result
	if code != 124 || json.Unmarshal(out.Bytes(), &r) != nil || !strings.Contains(errout.String(), "Preview: http://127.0.0.1:") || len(r.Processes) != 0 || len(r.Tools) != 0 {
		t.Fatal(code, &out, &errout)
	}
	if !reflect.DeepEqual(before, fixtureInventory(t, root)) {
		t.Fatal("serve modified configured workspace")
	}
}
