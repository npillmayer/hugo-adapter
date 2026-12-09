package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/process"
)

func parserPDF(pages bool) []byte {
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Count 0 /Kids [] >>"}
	if pages {
		objects[1] = "<< /Type /Pages /Count 1 /Kids [3 0 R] >>"
		objects = append(objects, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> >>")
	}
	var b strings.Builder
	b.WriteString("%PDF-1.7\n")
	offsets := []int{0}
	for i, o := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets))
	for _, n := range offsets[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets), start)
	return []byte(b.String())
}
func TestRealPDFValidator(t *testing.T) {
	qpdf := os.Getenv("TYSE_P11_QPDF")
	if qpdf == "" {
		t.Skip("set TYSE_P11_QPDF for actual parser controls")
	}
	for _, mode := range []string{"valid", "malformed", "zero-pages", "truncated"} {
		t.Run(mode, func(t *testing.T) {
			f := newRenderFixture(t)
			o := renderOptions()
			o.QPDF.Executable = qpdf
			calls := 0
			runner := runFunc(func(ctx context.Context, c process.Command) process.ProcessResult {
				if c.Args[0] != "--publication" {
					calls++
					return (process.ProcessRunner{Timeout: time.Second * 10}).Run(ctx, c)
				}
				pdf := parserPDF(mode != "zero-pages")
				if mode == "malformed" {
					pdf = []byte("%PDF-1.7\nnot a parseable PDF\n%%EOF\n")
				}
				if mode == "truncated" {
					pdf = pdf[:len(pdf)-12]
				}
				put(t, c.Args[len(c.Args)-1], pdf)
				return success("unstructured text")
			})
			out, e := (Renderer{Store: f.Store, Runner: runner}).Render(context.Background(), f.rev, f.state.Request, o)
			if mode == "valid" {
				if e != nil || !out.Published || calls != 2 {
					t.Fatal("valid PDF rejected", e, calls)
				}
			} else if e == nil || out.Published {
				t.Fatal("invalid PDF published", mode)
			}
			if mode == "malformed" && calls != 1 {
				t.Fatal("did not exercise qpdf parser")
			}
		})
	}
}

// Exercise the actual process supervisor at the rendering boundary; these
// disposable executables never access the site or produce a publishable PDF.
func TestRenderSupervisedTimeoutAndCancellation(t *testing.T) {
	for _, mode := range []string{"timeout", "cancel", "launch"} {
		t.Run(mode, func(t *testing.T) {
			f := newRenderFixture(t)
			o := renderOptions()
			file := filepath.Join(f.Root, "controlled-tyse")
			put(t, file, []byte("#!/bin/sh\nexec /bin/sleep 20\n"))
			if mode != "launch" {
				if e := os.Chmod(file, 0700); e != nil {
					t.Fatal(e)
				}
			}
			o.TySE.Executable = file
			o.TySE.Timeout = 250 * time.Millisecond
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			runner := runFunc(func(ctx context.Context, c process.Command) process.ProcessResult {
				if mode == "cancel" {
					time.AfterFunc(50*time.Millisecond, cancel)
				}
				return (process.ProcessRunner{Timeout: time.Second}).Run(ctx, c)
			})
			out, e := (Renderer{Store: f.Store, Runner: runner}).Render(ctx, f.rev, f.state.Request, o)
			if e == nil || out.Published {
				t.Fatal("failed supervision published", e)
			}
			a, _, e := f.Repo.Read(out.Attempt)
			if e != nil {
				t.Fatal(e)
			}
			expected := map[string]string{"timeout": "timed_out", "cancel": "cancelled", "launch": "failed"}[mode]
			if a.Attempt.Status != expected {
				t.Fatal("wrong terminal status", a.Attempt)
			}
			if mode != "launch" && !a.Attempt.Process.CleanupComplete {
				t.Fatal("child process not cleaned up")
			}
		})
	}
}
