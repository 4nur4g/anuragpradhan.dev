// Package browserd is a small web service around one headless Chrome, run
// on a machine of our own (the Mac Mini at home) so the API can load its
// pages without Cloudflare Browser Rendering's rate limit. The API reaches
// it through a Cloudflare Tunnel (infra/MAC-MINI.md) and falls back to
// Cloudflare when it can't (internal/browser.Fallback).
//
//	POST /content  {"url": ..., "wait_for": "#css"} → {"html": ...}
//	POST /pdf      {"url": ...}                     → application/pdf
//	GET  /healthz
//
// Chrome starts on the first request and closes after Idle with none. Each
// request gets its own tab in a fresh browser context (no cookies or
// storage carried over), and at most Max run at once; past that the answer
// is 503 with Retry-After, and the API keeps the job for later.
//
// It loads only pages on Allowed origins, and Chrome runs behind a gate
// (gate.go) that connects to those origins and nothing else, so a leaked
// token can't turn it into a way into the home network. Every request
// needs the token.
package browserd

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/chromedp/chromedp"
)

// Config is how the service is set up.
type Config struct {
	// Token is what every request must carry, as "Authorization: Bearer".
	Token string
	// Allowed are the origins it loads pages from, e.g.
	// "https://anuragpradhan.dev". A page may fetch from these and nothing
	// else.
	Allowed []string
	// ChromePath is the browser to run.
	ChromePath string
	// Max is how many pages may load at once; 0 means 2.
	Max int
	// Idle is how long Chrome stays open with nothing to do; 0 means 30
	// minutes.
	Idle time.Duration
	// JobTimeout bounds one page, load and wait included; 0 means 45 s.
	JobTimeout time.Duration
}

// Server is the service.
type Server struct {
	cfg     Config
	allowed map[string]bool
	slots   chan struct{}
	gate    *gate

	mu      sync.Mutex
	browser context.Context // nil while Chrome isn't running
	stop    context.CancelFunc
	active  int
	idle    *time.Timer
	dataDir string
	starts  int // how many times Chrome was started, for tests
}

// New returns a server; Chrome isn't started until it's needed.
func New(cfg Config) (*Server, error) {
	if len(cfg.Token) < 32 {
		return nil, errors.New("the token must be at least 32 characters")
	}
	if cfg.ChromePath == "" {
		return nil, errors.New("no Chrome to run")
	}
	if cfg.Max <= 0 {
		cfg.Max = 2
	}
	if cfg.Idle <= 0 {
		cfg.Idle = 30 * time.Minute
	}
	if cfg.JobTimeout <= 0 {
		cfg.JobTimeout = 45 * time.Second
	}
	s := &Server{cfg: cfg, allowed: map[string]bool{}, slots: make(chan struct{}, cfg.Max)}
	for _, o := range cfg.Allowed {
		u, err := url.Parse(strings.TrimSuffix(o, "/"))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" {
			return nil, fmt.Errorf("allowed origin %q must be like https://example.com", o)
		}
		s.allowed[u.Scheme+"://"+u.Host] = true
	}
	if len(s.allowed) == 0 {
		return nil, errors.New("no allowed origins")
	}
	g, err := newGate(s.allowed)
	if err != nil {
		return nil, fmt.Errorf("start the gate: %w", err)
	}
	s.gate = g
	return s, nil
}

// allows reports whether a URL is on an allowed origin.
func (s *Server) allows(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil {
		return false
	}
	return s.allowed[u.Scheme+"://"+u.Host]
}

// Handler returns the service's routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		running, active := s.browser != nil, s.active
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "chrome": running, "active": active, "max": s.cfg.Max})
	})
	mux.Handle("POST /content", s.auth(http.HandlerFunc(s.content)))
	mux.Handle("POST /pdf", s.auth(http.HandlerFunc(s.pdf)))
	return mux
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.cfg.Token)) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

type request struct {
	URL     string `json:"url"`
	WaitFor string `json:"wait_for"`
}

// read decodes a request and checks its URL; false means it answered.
func (s *Server) read(w http.ResponseWriter, r *http.Request) (request, bool) {
	var req request
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil || req.URL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "send {\"url\": ...}"})
		return req, false
	}
	if !s.allows(req.URL) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "that URL isn't on an allowed origin"})
		return req, false
	}
	return req, true
}

// slot takes a place among the pages loading; false means it answered 503.
func (s *Server) slot(w http.ResponseWriter) bool {
	select {
	case s.slots <- struct{}{}:
		return true
	default:
		w.Header().Set("Retry-After", "2")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "busy: every tab is in use"})
		return false
	}
}

func (s *Server) content(w http.ResponseWriter, r *http.Request) {
	req, ok := s.read(w, r)
	if !ok || !s.slot(w) {
		return
	}
	defer func() { <-s.slots }()
	if req.WaitFor == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "wait_for is required"})
		return
	}
	start := time.Now()
	var html string
	err := s.page(r.Context(), req.URL, func(ctx context.Context) error {
		if err := chromedp.Do(ctx, chromedp.WaitReady(chromedp.CSS(req.WaitFor))); err != nil {
			return &pageError{fmt.Errorf("%s never appeared: %w", req.WaitFor, err)}
		}
		var err error
		html, err = chromedp.Run(ctx, chromedp.OuterHTML(chromedp.CSS("html")))
		return err
	})
	if err != nil {
		s.fail(w, "content", req.URL, err)
		return
	}
	slog.Info("content", "url", redact(req.URL), "bytes", len(html), "took", time.Since(start).Round(time.Millisecond))
	writeJSON(w, http.StatusOK, map[string]string{"html": html})
}

func (s *Server) pdf(w http.ResponseWriter, r *http.Request) {
	req, ok := s.read(w, r)
	if !ok || !s.slot(w) {
		return
	}
	defer func() { <-s.slots }()
	start := time.Now()
	var out []byte
	err := s.page(r.Context(), req.URL, func(ctx context.Context) error {
		// Web fonts must be in before the page is printed.
		if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`document.fonts.ready.then(() => true)`, chromedp.EvalAwaitPromise)); err != nil {
			return &pageError{fmt.Errorf("fonts: %w", err)}
		}
		var err error
		// The page sets its paper and margins with @page (global.css).
		out, err = chromedp.Run(ctx, chromedp.PrintToPDF(chromedp.PDFPreferCSSPageSize(), chromedp.PDFPrintBackground()))
		return err
	})
	if err != nil {
		s.fail(w, "pdf", req.URL, err)
		return
	}
	slog.Info("pdf", "url", redact(req.URL), "bytes", len(out), "took", time.Since(start).Round(time.Millisecond))
	w.Header().Set("Content-Type", "application/pdf")
	_, _ = w.Write(out)
}

// pageError is a page that loaded but didn't do what was asked: the API
// shouldn't try another browser for it.
type pageError struct{ err error }

func (e *pageError) Error() string { return e.err.Error() }
func (e *pageError) Unwrap() error { return e.err }

func (s *Server) fail(w http.ResponseWriter, what, u string, err error) {
	var pe *pageError
	status := http.StatusBadGateway
	if errors.As(err, &pe) {
		status = http.StatusUnprocessableEntity
	}
	slog.Error(what, "url", redact(u), "status", status, "err", err)
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// page opens url in a fresh tab and runs do on it once it has loaded.
// Whatever the page tries to reach off the allowed origins is refused by
// the gate Chrome runs behind. A browser that has died is started again,
// once.
func (s *Server) page(ctx context.Context, u string, do func(ctx context.Context) error) error {
	for try := 1; ; try++ {
		err := s.tryPage(ctx, u, do)
		var pe *pageError
		var le *loadError
		if err == nil || errors.As(err, &pe) || ctx.Err() != nil || try == 2 {
			return err
		}
		switch {
		case s.dead():
			slog.Warn("chrome died; starting it again", "err", err)
		case errors.As(err, &le):
			// A network hiccup on the way to the site (one draw in
			// production failed with net::ERR_HTTP2_PROTOCOL_ERROR and
			// worked when tried again by hand).
			slog.Warn("page didn't load; trying it again", "err", err)
		default:
			return err
		}
	}
}

// loadError is a page that didn't load at all: a network error between
// Chrome and the site, not anything the page did. It's tried again once,
// and then answered as a 502, so the API tries its other browser.
type loadError struct{ err error }

func (e *loadError) Error() string { return e.err.Error() }
func (e *loadError) Unwrap() error { return e.err }

func (s *Server) tryPage(ctx context.Context, u string, do func(ctx context.Context) error) error {
	browser, done, err := s.acquire()
	if err != nil {
		return err
	}
	defer done()
	tab, closeTab := chromedp.NewContext(browser, chromedp.WithNewBrowserContext())
	defer closeTab()
	tab, cancel := context.WithTimeout(tab, s.cfg.JobTimeout)
	defer cancel()
	stopWatch := context.AfterFunc(ctx, cancel) // the API gave up
	defer stopWatch()

	if err := chromedp.Do(tab, chromedp.Navigate(u)); err != nil {
		if browser.Err() != nil {
			// Chrome itself has gone, which isn't the page's doing.
			return fmt.Errorf("chrome: %w", err)
		}
		return &loadError{fmt.Errorf("load %s: %w", redact(u), err)}
	}
	if err := do(tab); err != nil {
		var pe *pageError
		if browser.Err() != nil && errors.As(err, &pe) {
			return fmt.Errorf("chrome: %w", pe.err)
		}
		return err
	}
	return nil
}

// acquire returns the running Chrome, starting it if need be, and a func
// to call when the page is done with it.
func (s *Server) acquire() (context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
	if s.browser == nil {
		if err := s.start(); err != nil {
			return nil, nil, err
		}
	}
	s.active++
	browser := s.browser
	return browser, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.active--
		if s.active == 0 && s.browser != nil {
			s.idle = time.AfterFunc(s.cfg.Idle, s.closeIfIdle)
		}
	}, nil
}

// start launches Chrome; s.mu must be held.
func (s *Server) start() error {
	dir, err := os.MkdirTemp("", "browserd-")
	if err != nil {
		dir = filepath.Join(os.TempDir(), "browserd")
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(s.cfg.ChromePath),
		chromedp.UserDataDir(dir),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("mute-audio", true),
		chromedp.Flag("hide-scrollbars", true),
		// Everything Chrome sends goes through the gate, loopback too
		// (which Chrome would otherwise connect to directly), and nothing
		// goes around it over UDP.
		chromedp.Flag("proxy-server", s.gate.addr()),
		chromedp.Flag("proxy-bypass-list", "<-loopback>"),
		chromedp.Flag("force-webrtc-ip-handling-policy", "disable_non_proxied_udp"),
		chromedp.Flag("disable-quic", true),
		// Chrome's own calls home would only be refused at the gate.
		chromedp.Flag("disable-component-update", true),
		chromedp.Flag("disable-domain-reliability", true),
		chromedp.Flag("no-pings", true),
	)
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	browser, cancelBrowser := chromedp.NewContext(alloc)
	stop := func() {
		cancelBrowser()
		cancelAlloc()
		os.RemoveAll(dir)
	}
	started := time.Now()
	// Runs Chrome and opens its first tab, which tabs in new browser
	// contexts need to exist.
	if err := chromedp.Do(browser); err != nil {
		stop()
		return fmt.Errorf("start chrome: %w", err)
	}
	s.browser, s.dataDir, s.stop = browser, dir, stop
	s.starts++
	slog.Info("chrome started", "path", s.cfg.ChromePath, "took", time.Since(started).Round(time.Millisecond))
	return nil
}

// dead reports whether Chrome has gone away, and forgets it if so, so the
// next page starts it again.
func (s *Server) dead() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.browser == nil {
		return true
	}
	c := chromedp.FromContext(s.browser)
	alive := s.browser.Err() == nil && c != nil && c.Browser != nil
	if alive {
		if p := c.Browser.Process(); p != nil && p.Signal(syscall.Signal(0)) != nil {
			alive = false
		}
	}
	if alive {
		return false
	}
	s.shutdown()
	return true
}

func (s *Server) closeIfIdle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active == 0 && s.browser != nil {
		slog.Info("chrome idle; closing it", "after", s.cfg.Idle)
		s.shutdown()
	}
}

// shutdown closes Chrome; s.mu must be held.
func (s *Server) shutdown() {
	if s.stop != nil {
		s.stop()
	}
	s.browser, s.stop = nil, nil
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
}

// Close closes Chrome, if it's running, and the gate.
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shutdown()
	s.gate.close()
}

// redact drops a URL's query, which carries the drawing page's token.
func redact(u string) string {
	if i := strings.IndexByte(u, '?'); i >= 0 {
		return u[:i] + "?…"
	}
	return u
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// chromeProcess is the Chrome behind a browser context, for tests.
func chromeProcess(browser context.Context) *os.Process {
	return chromedp.FromContext(browser).Browser.Process()
}
