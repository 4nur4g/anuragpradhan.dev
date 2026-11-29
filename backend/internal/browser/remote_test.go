package browser

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// macMini fakes the browser service: status picks the answer.
func macMini(t *testing.T, status *int, seen *http.Header) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = r.Header.Clone()
		var req map[string]string
		json.NewDecoder(r.Body).Decode(&req)
		switch *status {
		case http.StatusOK:
			json.NewEncoder(w).Encode(map[string]string{"html": "<div id=" + req["wait_for"] + "></div> from " + r.URL.Path})
		case http.StatusServiceUnavailable:
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(*status)
			io.WriteString(w, `{"error":"busy: every tab is in use"}`)
		default:
			w.WriteHeader(*status)
			io.WriteString(w, `{"error":"#done never appeared"}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

type fixed struct {
	html  string
	calls int
}

func (f *fixed) Content(context.Context, string, string) (string, error) {
	f.calls++
	return f.html, nil
}

func TestRemoteAndFallback(t *testing.T) {
	status := http.StatusOK
	var seen http.Header
	srv := macMini(t, &status, &seen)
	cf := &fixed{html: "from cloudflare"}
	r := NewRemote(srv.URL+"/", strings.Repeat("t", 32), "id.access", "secret")
	f := &Fallback{Primary: r, Secondary: cf}
	ctx := context.Background()

	html, err := f.Content(ctx, "https://site.example/draw-diagrams?token=x", "done")
	if err != nil || html != "<div id=done></div> from /content" || cf.calls != 0 {
		t.Errorf("mac mini up: %q, %v, cloudflare called %d times", html, err, cf.calls)
	}
	if seen.Get("Authorization") != "Bearer "+strings.Repeat("t", 32) || seen.Get("CF-Access-Client-Id") != "id.access" || seen.Get("CF-Access-Client-Secret") != "secret" {
		t.Errorf("headers = %v", seen)
	}

	// Busy: wait for the Mac Mini, don't spend Cloudflare's quota.
	status = http.StatusServiceUnavailable
	_, err = f.Content(ctx, "https://site.example/x", "done")
	var busy *BusyError
	if !errors.As(err, &busy) || busy.After != 2*time.Second || cf.calls != 0 {
		t.Errorf("busy: %v, cloudflare called %d times", err, cf.calls)
	}

	// The page itself didn't finish: Cloudflare would load the same page.
	status = http.StatusUnprocessableEntity
	_, err = f.Content(ctx, "https://site.example/x", "done")
	var page *PageError
	if !errors.As(err, &page) || cf.calls != 0 {
		t.Errorf("page error: %v, cloudflare called %d times", err, cf.calls)
	}

	// Broken, or not there at all: Cloudflare.
	status = http.StatusBadGateway
	if html, err := f.Content(ctx, "https://site.example/x", "done"); err != nil || html != "from cloudflare" {
		t.Errorf("mac mini failing: %q, %v", html, err)
	}
	srv.Close()
	start := time.Now()
	if html, err := f.Content(ctx, "https://site.example/x", "done"); err != nil || html != "from cloudflare" || cf.calls != 2 {
		t.Errorf("mac mini gone: %q, %v, cloudflare called %d times", html, err, cf.calls)
	}
	if time.Since(start) > 4*time.Second {
		t.Errorf("falling back took %s", time.Since(start))
	}

	// With no fallback, the Mac Mini's error is the answer.
	if _, err := (&Fallback{Primary: r}).Content(ctx, "https://site.example/x", "done"); err == nil || !strings.Contains(err.Error(), "mac mini browser") {
		t.Errorf("no fallback: %v", err)
	}
}
