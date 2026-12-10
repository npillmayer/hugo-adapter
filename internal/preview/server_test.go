package preview

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

type feed struct {
	mu     sync.Mutex
	state  Snapshot
	pdfs   map[string][]byte
	broken bool
}

func (f *feed) Revision() (contract.FileRevision, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.broken {
		return "", errors.New("private PATH/TOKEN")
	}
	return f.state.Revision, nil
}
func (f *feed) Observe() (Snapshot, error) { f.mu.Lock(); defer f.mu.Unlock(); return f.state, nil }
func (f *feed) ReadPDF(id string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.pdfs[id]
	if !ok {
		return nil, errors.New("not published")
	}
	return b, nil
}
func (f *feed) set(v Snapshot) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v.SchemaVersion = 1
	v.Freshness = "not-rechecked"
	v.Revision = contract.FileHash([]byte(fmt.Sprint(v)))
	f.state = v
}

func start(t *testing.T, f Feed) (*Server, string, func()) {
	t.Helper()
	s, e := New(f, 50*time.Millisecond)
	if e != nil {
		t.Fatal(e)
	}
	l, e := Listen("127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, l) }()
	stop := sync.OnceFunc(func() {
		cancel()
		select {
		case e := <-done:
			if !errors.Is(e, context.Canceled) {
				t.Error(e)
			}
		case <-time.After(5 * time.Second):
			t.Error("shutdown blocked")
		}
	})
	t.Cleanup(stop)
	return s, "http://" + l.Addr().String(), stop
}
func get(t *testing.T, url string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	r, _ := http.NewRequest("GET", url, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	res, e := (&http.Client{Timeout: 5 * time.Second}).Do(r)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	b, e := io.ReadAll(res.Body)
	if e != nil {
		t.Fatal(e)
	}
	return res, b
}
func stream(t *testing.T, url string) (*bufio.Reader, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	r, _ := http.NewRequestWithContext(ctx, "GET", url+"/events", nil)
	r.Header.Set("Last-Event-ID", "obsolete")
	res, e := http.DefaultClient.Do(r)
	if e != nil {
		cancel()
		t.Fatal(e)
	}
	if res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatal(res.Status)
	}
	close := func() { cancel(); res.Body.Close() }
	t.Cleanup(close)
	return bufio.NewReader(res.Body), close
}
func next(t *testing.T, r *bufio.Reader) Snapshot {
	t.Helper()
	for {
		line, e := r.ReadString('\n')
		if e != nil {
			t.Fatal(e)
		}
		if strings.HasPrefix(line, "data: ") {
			var v Snapshot
			if e = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &v); e != nil {
				t.Fatal(e)
			}
			return v
		}
	}
}
func until(t *testing.T, r *bufio.Reader, status string) Snapshot {
	t.Helper()
	for {
		v := next(t, r)
		if v.Status == status {
			return v
		}
	}
}

func TestHTTPEventsRangesRestartAndIsolation(t *testing.T) {
	f := &feed{pdfs: map[string][]byte{"generation-A": []byte("%PDF-1.7\nAAAAAAAA\n%%EOF\n"), "generation-C": []byte("%PDF-1.7\nCCCCCCCC\n%%EOF\n")}}
	f.set(Snapshot{Status: "failed"})
	s, url, stop := start(t, f)
	events, closeEvents := stream(t, url)
	if v := next(t, events); v.Status != "failed" || v.PDF != nil {
		t.Fatal(v)
	}
	a := &PDF{ID: "generation-A", URL: "/pdfs/generation-A/document.pdf"}
	f.set(Snapshot{Status: "published", PDF: a, MatchesLatest: true})
	if v := until(t, events, "published"); v.PDF.ID != a.ID {
		t.Fatal(v)
	}
	res, b := get(t, url+a.URL, map[string]string{"Range": "bytes=0-8"})
	etag := res.Header.Get("ETag")
	head, err := http.Head(url + a.URL)
	if err != nil {
		t.Fatal(err)
	}
	headBytes, err := io.ReadAll(head.Body)
	head.Body.Close()
	if err != nil || len(headBytes) != 0 || head.StatusCode != 200 || head.Header.Get("Content-Length") == "" || head.Header.Get("ETag") != etag {
		t.Fatal("HEAD metadata/body", head.Status, err)
	}
	if res.StatusCode != 206 || string(b) != "%PDF-1.7\n" || res.Header.Get("Content-Range") == "" {
		t.Fatal(res.Status, string(b))
	}
	f.set(Snapshot{Status: "failed", PDF: a})
	if v := until(t, events, "failed"); v.PDF.ID != a.ID || v.MatchesLatest {
		t.Fatal(v)
	}
	closeEvents()
	events, closeEvents = stream(t, url)
	if v := next(t, events); v.Status != "failed" || v.PDF.ID != a.ID {
		t.Fatal(v)
	}
	c := &PDF{ID: "generation-C", URL: "/pdfs/generation-C/document.pdf"}
	f.set(Snapshot{Status: "published", PDF: c, MatchesLatest: true})
	until(t, events, "published")
	res, b = get(t, url+a.URL, map[string]string{"Range": "bytes=9-16", "If-Range": etag})
	if res.StatusCode != 206 || string(b) != "AAAAAAAA" || res.Header.Get("ETag") != etag {
		t.Fatal("range switched PDFs", res.Status, string(b))
	}
	res, _ = get(t, url+a.URL, map[string]string{"If-None-Match": etag})
	if res.StatusCode != 304 {
		t.Fatal(res.Status)
	}
	res, _ = get(t, url+a.URL, map[string]string{"Range": "bytes=999-"})
	if res.StatusCode != 416 {
		t.Fatal(res.Status)
	}
	for _, path := range []string{"/document.pdf?v=generation-A", "/pdfs/generation-unselected/document.pdf", "/pdfs/../adapter.yaml", "/state/current-pipeline.json", "/jobs/anything"} {
		res, _ = get(t, url+path, nil)
		if res.StatusCode != 404 {
			t.Fatal(path, res.Status)
		}
	}
	for _, kind := range []string{"host", "origin", "method", "fetch-site"} {
		r, _ := http.NewRequest("GET", url+"/status", nil)
		want := 403
		switch kind {
		case "host":
			r.Host = "attacker.test"
		case "origin":
			r.Header.Set("Origin", "https://attacker.test")
		case "method":
			r.Method = "POST"
			want = 405
		case "fetch-site":
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}
		res, e := http.DefaultClient.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Fatal(kind, res.Status)
		}
	}
	res, b = get(t, url+"/preview", nil)
	if res.StatusCode != 200 || !strings.Contains(string(b), "Published PDF proof") || res.Header.Get("Content-Security-Policy") == "" {
		t.Fatal(res.Status)
	}
	// A subscriber that never consumes its pending state cannot hold the observer.
	ch := make(chan event, 1)
	s.mu.Lock()
	s.clients[ch] = struct{}{}
	s.mu.Unlock()
	for n := 0; n < 100; n++ {
		f.set(Snapshot{Status: fmt.Sprint(n), PDF: c})
		s.refresh(false)
	}
	s.mu.Lock()
	delete(s.clients, ch)
	s.mu.Unlock()
	if len(ch) != 1 {
		t.Fatal("unbounded/missing mailbox")
	}
	f.set(Snapshot{Status: "failed", PDF: c})
	s.refresh(false)
	f.mu.Lock()
	f.broken = true
	f.mu.Unlock()
	s.refresh(false)
	_, b = get(t, url+"/status", nil)
	if !strings.Contains(string(b), "unavailable") || strings.Contains(string(b), "TOKEN") {
		t.Fatal(string(b))
	}
	f.mu.Lock()
	f.broken = false
	f.mu.Unlock()
	s.refresh(false)
	closeEvents()
	stop()
	_, url, _ = start(t, f)
	events, _ = stream(t, url)
	if v := next(t, events); v.Status != "failed" || v.PDF.ID != c.ID {
		t.Fatal(v)
	}
	res, b = get(t, url+a.URL, map[string]string{"Range": "bytes=9-16"})
	if res.StatusCode != 206 || string(b) != "AAAAAAAA" {
		t.Fatal(res.Status)
	}
}

func TestLoopbackAndShutdown(t *testing.T) {
	for _, addr := range []string{":1314", "0.0.0.0:0", "[::]:0", "localhost:0", "192.0.2.1:0", "127.0.0.1:-1", "127.0.0.1:65536"} {
		if l, e := Listen(addr); e == nil {
			l.Close()
			t.Fatal("accepted", addr)
		}
	}
	for _, d := range []time.Duration{0, time.Millisecond, 2 * time.Minute} {
		if _, e := New(&feed{}, d); e == nil {
			t.Fatal(d)
		}
	}
	f := &feed{}
	f.set(Snapshot{Status: "idle"})
	_, url, stop := start(t, f)
	r, _ := stream(t, url)
	next(t, r)
	stop()
	address := strings.TrimPrefix(url, "http://")
	l, e := net.Listen("tcp", address)
	if e != nil {
		t.Fatal("listener not released", e)
	}
	l.Close()
}
