package preview

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/npillmayer/hugo-adapter/internal/contract"
)

//go:embed web/*
var web embed.FS

// Feed implementations must return independent immutable values. Production
// uses Source; tests can model state failures without starting a typesetter.
type Feed interface {
	Revision() (contract.FileRevision, error)
	Observe() (Snapshot, error)
	ReadPDF(string) ([]byte, error)
}

type event struct {
	id   string
	data []byte
}

// Server serves committed PDF/status snapshots and embedded browser assets from one read-only Feed.
// Construct it with New and run it with a literal loopback listener.
type Server struct {
	source   Feed
	interval time.Duration
	mu       sync.Mutex
	latest   event
	clients  map[chan event]struct{}
}

// New constructs a server without listening. The polling interval must be between 50ms and one minute.
func New(source Feed, interval time.Duration) (*Server, error) {
	if source == nil || interval < 50*time.Millisecond || interval > time.Minute {
		return nil, fmt.Errorf("preview polling interval must be between 50ms and 1m")
	}
	return &Server{source: source, interval: interval, clients: map[chan event]struct{}{}}, nil
}

// Listen accepts literal loopback IPs only; no wildcard or DNS resolution.
func Listen(address string) (net.Listener, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("preview requires a loopback IP:port")
	}
	ip, err := netip.ParseAddr(host)
	n, e := strconv.Atoi(port)
	if err != nil || !ip.IsLoopback() || ip.Zone() != "" || e != nil || n < 0 || n > 65535 {
		return nil, fmt.Errorf("preview requires a loopback IP:port")
	}
	return net.Listen("tcp", net.JoinHostPort(ip.String(), port))
}

// Run consumes the listener and exits only after handlers and the observer stop.
// The observer holds no workspace lock and subscribers cannot block it/builds.
func (s *Server) Run(ctx context.Context, listener net.Listener) error {
	defer listener.Close()
	addr, ok := listener.Addr().(*net.TCPAddr)
	if !ok || !addr.IP.IsLoopback() {
		return fmt.Errorf("preview requires loopback")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.refresh(true)
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.refresh(false)
			}
		}
	}()
	h := &http.Server{Handler: s.handler(listener.Addr().String()), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10, BaseContext: func(net.Listener) context.Context { return ctx }, ErrorLog: log.New(io.Discard, "", 0)}
	done := make(chan error, 1)
	go func() { done <- h.Serve(listener) }()
	var result error
	select {
	case <-ctx.Done():
		result = ctx.Err()
	case result = <-done:
		if errors.Is(result, http.ErrServerClosed) {
			result = nil
		}
	}
	cancel()
	stop, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer stopCancel()
	if err := h.Shutdown(stop); err != nil {
		_ = h.Close()
	}
	<-watchDone
	return result
}

func (s *Server) refresh(force bool) {
	s.mu.Lock()
	old := s.latest
	s.mu.Unlock()
	var prior Snapshot
	_ = json.Unmarshal(old.data, &prior)
	rev, err := s.source.Revision()
	if !force && err == nil && prior.Status != "unavailable" && rev == prior.Revision {
		return
	}
	var v Snapshot
	if err == nil {
		v, err = s.source.Observe()
	}
	if err != nil {
		v = prior
		v.SchemaVersion, v.Status, v.Freshness, v.MatchesLatest = 1, "unavailable", "not-rechecked", false
		// Preserve the previously observed PDF, but never invent a newer result.
	}
	b, _ := json.Marshal(v)
	e := event{id: string(contract.DigestBytes(b)), data: b}
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.id == s.latest.id {
		return
	}
	s.latest = e
	for ch := range s.clients {
		select {
		case ch <- e:
		default:
			select {
			case <-ch:
			default:
			}
			ch <- e
		}
	}
}

func (s *Server) handler(host string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		if r.Host != host || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+host) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "Preview is available only from its loopback origin.", http.StatusForbidden)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "Read-only preview.", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; frame-src 'self'; object-src 'self'; frame-ancestors 'self'; base-uri 'none'")
		path := r.URL.Path
		switch path {
		case "/":
			http.Redirect(w, r, "/preview", http.StatusTemporaryRedirect)
		case "/preview", "/preview.js", "/preview.css":
			name, mime := "index.html", "text/html; charset=utf-8"
			if path == "/preview.js" {
				name, mime = "preview.js", "text/javascript; charset=utf-8"
			}
			if path == "/preview.css" {
				name, mime = "preview.css", "text/css; charset=utf-8"
			}
			b, _ := web.ReadFile("web/" + name)
			w.Header().Set("Content-Type", mime)
			http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
		case "/status":
			s.mu.Lock()
			e := s.latest
			s.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if r.Method == "GET" {
				_, _ = w.Write(e.data)
			}
		case "/events":
			w.Header().Set("Content-Type", "text/event-stream")
			if r.Method == "GET" {
				s.events(w, r)
			}
		default:
			parts := strings.Split(path, "/")
			if len(parts) != 4 || parts[1] != "pdfs" || parts[3] != "document.pdf" || !contract.Name(parts[2]) {
				http.NotFound(w, r)
				return
			}
			b, err := s.source.ReadPDF(parts[2])
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", `inline; filename="document.pdf"`)
			w.Header().Set("ETag", `"`+string(contract.DigestBytes(b))+`"`)
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(15 * time.Second))
			http.ServeContent(w, r, "document.pdf", time.Time{}, bytes.NewReader(b))
		}
	})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	ch := make(chan event, 1)
	s.mu.Lock()
	s.clients[ch] = struct{}{}
	ch <- s.latest
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.clients, ch); s.mu.Unlock() }()
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()
	c := http.NewResponseController(w)
	for {
		var data string
		select {
		case <-r.Context().Done():
			return
		case e := <-ch:
			data = "id: " + e.id + "\nevent: state\ndata: " + string(e.data) + "\n\n"
		case <-heartbeat.C:
			data = ": heartbeat\n\n"
		}
		if c.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
			return
		}
		if _, err := io.WriteString(w, data); err != nil {
			return
		}
		if err := c.Flush(); err != nil {
			return
		}
	}
}
