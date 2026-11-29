package browserd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"anuragpradhan.dev/backend/internal/pdf"
)

const token = "0123456789abcdef0123456789abcdef"

var flaky atomic.Int32

// site serves pages for the browser to load. /draw fills #done after a
// moment, the way the drawing page does, and tries to reach the other
// server, which must be blocked.
func site(t *testing.T, other string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/draw":
			io.WriteString(w, `<!doctype html><html><body><p>Drawing</p><script>
			  const done = (blocked) => { const d = document.createElement("div"); d.id = "done"; d.dataset.blocked = blocked; document.body.append(d); };
			  setTimeout(() => fetch("`+other+`/secret").then(() => done("no"), () => done("yes")), 150);
			</script></body></html>`)
		case "/never":
			io.WriteString(w, `<!doctype html><p>nothing happens</p>`)
		case "/print":
			io.WriteString(w, `<!doctype html><style>@page { size: A4; margin: 1cm }</style><h1>Resume</h1>`)
		case "/flaky":
			// The connection drops the first time, as one did in production
			// (net::ERR_HTTP2_PROTOCOL_ERROR).
			if flaky.Add(1) == 1 {
				c, _, _ := w.(http.Hijacker).Hijack()
				c.Close()
				return
			}
			io.WriteString(w, `<!doctype html><div id="done"></div>`)
		case "/dropped":
			c, _, _ := w.(http.Hijacker).Hijack()
			c.Close()
		case "/slow":
			io.WriteString(w, `<!doctype html><script>setTimeout(() => { const d = document.createElement("div"); d.id = "done"; document.body.append(d); }, 800)</script>`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func server(t *testing.T, mut func(*Config)) (*Server, *httptest.Server, *httptest.Server, *atomic.Int32) {
	t.Helper()
	chrome, ok := pdf.FindChrome()
	if !ok {
		t.Skip("no Chrome on this machine")
	}
	var reached atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		w.Header().Set("Access-Control-Allow-Origin", "*")
		io.WriteString(w, "home router admin page")
	}))
	t.Cleanup(other.Close)
	pages := site(t, other.URL)
	cfg := Config{Token: token, Allowed: []string{pages.URL}, ChromePath: chrome.Path}
	if mut != nil {
		mut(&cfg)
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	api := httptest.NewServer(s.Handler())
	t.Cleanup(api.Close)
	return s, api, pages, &reached
}

func post(t *testing.T, api, path, tok string, body any) (*http.Response, []byte) {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, api+path, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+tok)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res, out
}

func TestContentWaitsAndBlocksOtherOrigins(t *testing.T) {
	s, api, pages, reached := server(t, nil)
	res, body := post(t, api.URL, "/content", token, map[string]string{"url": pages.URL + "/draw?token=secret", "wait_for": "#done"})
	if res.StatusCode != http.StatusOK {
		t.Fatalf("%d %s", res.StatusCode, body)
	}
	var out struct{ HTML string }
	json.Unmarshal(body, &out)
	if !strings.Contains(out.HTML, `id="done"`) || !strings.Contains(out.HTML, `data-blocked="yes"`) {
		t.Errorf("html = %.400s", out.HTML)
	}
	if reached.Load() != 0 {
		t.Errorf("the page reached another origin %d times", reached.Load())
	}

	// A page that never gets there: 422, so the API doesn't try another browser.
	s.cfg.JobTimeout = 2 * time.Second
	res, body = post(t, api.URL, "/content", token, map[string]string{"url": pages.URL + "/never", "wait_for": "#done"})
	if res.StatusCode != http.StatusUnprocessableEntity || !strings.Contains(string(body), "#done") {
		t.Errorf("never done: %d %s", res.StatusCode, body)
	}
}

func TestLoadErrorsAreTriedAgain(t *testing.T) {
	_, api, pages, _ := server(t, nil)
	flaky.Store(0)
	res, body := post(t, api.URL, "/content", token, map[string]string{"url": pages.URL + "/flaky", "wait_for": "#done"})
	if res.StatusCode != http.StatusOK {
		t.Errorf("flaky: %d %s", res.StatusCode, body)
	}
	if n := flaky.Load(); n != 2 {
		t.Errorf("flaky page loaded %d times, want 2", n)
	}
	// Never loads: 502, so the API tries its other browser (422 would stop it).
	res, body = post(t, api.URL, "/content", token, map[string]string{"url": pages.URL + "/dropped", "wait_for": "#done"})
	if res.StatusCode != http.StatusBadGateway {
		t.Errorf("dropped: %d %s, want 502", res.StatusCode, body)
	}
}

func TestRefusals(t *testing.T) {
	_, api, pages, _ := server(t, nil)
	for name, c := range map[string]struct {
		tok  string
		body any
		want int
	}{
		"no token":       {"", map[string]string{"url": pages.URL + "/draw", "wait_for": "#done"}, http.StatusUnauthorized},
		"wrong token":    {strings.Repeat("x", 32), map[string]string{"url": pages.URL + "/draw", "wait_for": "#done"}, http.StatusUnauthorized},
		"other origin":   {token, map[string]string{"url": "http://192.168.1.1/", "wait_for": "#done"}, http.StatusForbidden},
		"lookalike host": {token, map[string]string{"url": pages.URL + ".evil.example/", "wait_for": "#done"}, http.StatusForbidden},
		"userinfo":       {token, map[string]string{"url": strings.Replace(pages.URL, "://", "://user@", 1) + "/draw", "wait_for": "#done"}, http.StatusForbidden},
		"file":           {token, map[string]string{"url": "file:///etc/passwd", "wait_for": "#done"}, http.StatusForbidden},
		"no wait_for":    {token, map[string]string{"url": pages.URL + "/draw"}, http.StatusBadRequest},
		"no url":         {token, map[string]string{}, http.StatusBadRequest},
	} {
		if res, body := post(t, api.URL, "/content", c.tok, c.body); res.StatusCode != c.want {
			t.Errorf("%s: %d %s, want %d", name, res.StatusCode, body, c.want)
		}
	}
	if _, err := New(Config{Token: "short", Allowed: []string{"https://a.example"}, ChromePath: "x"}); err == nil {
		t.Error("accepted a short token")
	}
	if _, err := New(Config{Token: token, Allowed: []string{"https://a.example/path"}, ChromePath: "x"}); err == nil {
		t.Error("accepted an origin with a path")
	}
}

func TestPDF(t *testing.T) {
	_, api, pages, _ := server(t, nil)
	res, body := post(t, api.URL, "/pdf", token, map[string]string{"url": pages.URL + "/print"})
	if res.StatusCode != http.StatusOK || !bytes.HasPrefix(body, []byte("%PDF-")) || pdf.Pages(body) != 1 {
		t.Errorf("pdf: %d, %d bytes, %d pages", res.StatusCode, len(body), pdf.Pages(body))
	}
}

func TestBusyPastMax(t *testing.T) {
	_, api, pages, _ := server(t, func(c *Config) { c.Max = 1 })
	var wg sync.WaitGroup
	codes := make([]int, 3)
	for i := range codes {
		wg.Go(func() {
			time.Sleep(time.Duration(i) * 100 * time.Millisecond)
			res, _ := post(t, api.URL, "/content", token, map[string]string{"url": pages.URL + "/slow", "wait_for": "#done"})
			codes[i] = res.StatusCode
			if res.StatusCode == http.StatusServiceUnavailable && res.Header.Get("Retry-After") == "" {
				t.Error("503 without Retry-After")
			}
		})
	}
	wg.Wait()
	if codes[0] != http.StatusOK || codes[1] != http.StatusServiceUnavailable || codes[2] != http.StatusServiceUnavailable {
		t.Errorf("codes = %v, want one 200 then 503s", codes)
	}
}

func TestChromeStaysOpenThenClosesWhenIdle(t *testing.T) {
	s, api, pages, _ := server(t, func(c *Config) { c.Idle = 1500 * time.Millisecond })
	load := func() time.Duration {
		start := time.Now()
		if res, body := post(t, api.URL, "/content", token, map[string]string{"url": pages.URL + "/draw", "wait_for": "#done"}); res.StatusCode != http.StatusOK {
			t.Fatalf("%d %s", res.StatusCode, body)
		}
		return time.Since(start)
	}
	cold := load()
	warm := load()
	if s.starts != 1 {
		t.Errorf("Chrome started %d times for two pages", s.starts)
	}
	t.Logf("first page %s (starts Chrome), second %s", cold.Round(time.Millisecond), warm.Round(time.Millisecond))

	time.Sleep(2 * time.Second)
	s.mu.Lock()
	running := s.browser != nil
	s.mu.Unlock()
	if running {
		t.Error("Chrome still open after the idle time")
	}
	load()
	if s.starts != 2 {
		t.Errorf("starts = %d, want Chrome started again", s.starts)
	}
}

func TestChromeThatDiesIsStartedAgain(t *testing.T) {
	s, api, pages, _ := server(t, nil)
	req := map[string]string{"url": pages.URL + "/draw", "wait_for": "#done"}
	if res, _ := post(t, api.URL, "/content", token, req); res.StatusCode != http.StatusOK {
		t.Fatal("first page failed")
	}
	s.mu.Lock()
	b := s.browser
	s.mu.Unlock()
	if err := chromeProcess(b).Kill(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if res, body := post(t, api.URL, "/content", token, req); res.StatusCode != http.StatusOK {
		t.Errorf("after Chrome died: %d %s", res.StatusCode, body)
	}
	if s.starts != 2 {
		t.Errorf("starts = %d, want 2", s.starts)
	}
}
