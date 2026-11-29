package pdf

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

const onePage = "%PDF-1.7\n1 0 obj << /Type /Pages /Kids [2 0 R] >>\n2 0 obj << /Type /Page /Parent 1 0 R >>\n%%EOF"
const twoPages = "%PDF-1.7\n1 0 obj << /Type /Pages >>\n2 0 obj << /Type /Page >>\n3 0 obj <</Type/Page>>\n%%EOF"

func TestPages(t *testing.T) {
	for in, want := range map[string]int{onePage: 1, twoPages: 2, "%PDF-1.7": 0} {
		if got := Pages([]byte(in)); got != want {
			t.Errorf("Pages(%q) = %d, want %d", in[:20], got, want)
		}
	}
}

func TestCloudflarePrint(t *testing.T) {
	var got map[string]any
	var auth, path, query string
	// The real API rejects a body with a key it doesn't know (cacheTTL was
	// one, in production), so the fake does too.
	known := map[string]bool{"url": true, "gotoOptions": true, "pdfOptions": true}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path, query = r.Header.Get("Authorization"), r.URL.Path, r.URL.RawQuery
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		for k := range got {
			if !known[k] {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"success":false,"errors":[{"message":"Unrecognized key: \"`+k+`\""}]}`)
				return
			}
		}
		if strings.Contains(got["url"].(string), "broken") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"success":false,"errors":[{"code":2001,"message":"Navigation timeout"}]}`)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = io.WriteString(w, onePage)
	}))
	defer srv.Close()
	c := NewCloudflare("acct", "tok")
	c.BaseURL = srv.URL

	out, err := c.Print(context.Background(), "https://site.test/resume?print=1.x")
	if err != nil || string(out) != onePage {
		t.Fatalf("print: %q, %v", out, err)
	}
	if auth != "Bearer tok" || path != "/accounts/acct/browser-rendering/pdf" {
		t.Errorf("auth %q, path %q", auth, path)
	}
	if query != "cacheTTL=0" || got["pdfOptions"].(map[string]any)["preferCSSPageSize"] != true {
		t.Errorf("query %q, request body: %v", query, got)
	}

	_, err = c.Print(context.Background(), "https://site.test/broken")
	if err == nil || !strings.Contains(err.Error(), "Navigation timeout") {
		t.Errorf("error: %v, want Cloudflare's message", err)
	}
}

func TestCloudflareRejectsNonPDF(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "<html>a login page</html>")
	}))
	defer srv.Close()
	c := NewCloudflare("acct", "tok")
	c.BaseURL = srv.URL
	if _, err := c.Print(context.Background(), "https://site.test/"); err == nil {
		t.Error("accepted HTML as a PDF")
	}
}

func TestCloudflarePrintWaitsOutARateLimit(t *testing.T) {
	calls, busyFor := 0, 2
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls <= busyFor {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"success":false,"errors":[{"code":2001,"message":"Rate limit exceeded"}]}`)
			return
		}
		_, _ = io.WriteString(w, onePage)
	}))
	defer srv.Close()
	c := NewCloudflare("acct", "tok")
	c.BaseURL, c.RetryWait = srv.URL, time.Millisecond

	if out, err := c.Print(context.Background(), "https://site.test/resume"); err != nil || string(out) != onePage || calls != 3 {
		t.Errorf("print: %q, %v after %d calls", out, err, calls)
	}

	// Still rate-limited after every try: the error says so.
	calls, busyFor = 0, 100
	if _, err := c.Print(context.Background(), "https://site.test/resume"); err == nil || !strings.Contains(err.Error(), "Rate limit exceeded") || calls != printTries {
		t.Errorf("always busy: %v after %d calls", err, calls)
	}
}

type printer struct {
	out   []byte
	calls int
}

func (p *printer) Print(context.Context, string) ([]byte, error) {
	p.calls++
	return p.out, nil
}

func TestRemotePrintFallsBack(t *testing.T) {
	cf := &printer{out: []byte(twoPages)}
	var answer []byte
	var fail error
	r := &Remote{Fallback: cf, Do: func(_ context.Context, path string, body any, _ int64) ([]byte, error) {
		if path != "/pdf" || body.(map[string]string)["url"] != "https://site.test/resume" {
			t.Errorf("sent %s %v", path, body)
		}
		return answer, fail
	}}
	ctx := context.Background()

	answer = []byte(onePage)
	if out, err := r.Print(ctx, "https://site.test/resume"); err != nil || string(out) != onePage || cf.calls != 0 {
		t.Errorf("mac mini: %d bytes, %v, fallback called %d times", len(out), err, cf.calls)
	}
	answer = []byte("<html>not a pdf</html>")
	if out, err := r.Print(ctx, "https://site.test/resume"); err != nil || string(out) != twoPages || cf.calls != 1 {
		t.Errorf("not a PDF: %v, fallback called %d times", err, cf.calls)
	}
	answer, fail = nil, errors.New("mac mini browser: connection refused")
	if out, err := r.Print(ctx, "https://site.test/resume"); err != nil || string(out) != twoPages || cf.calls != 2 {
		t.Errorf("down: %v, fallback called %d times", err, cf.calls)
	}
	r.Fallback = nil
	if _, err := r.Print(ctx, "https://site.test/resume"); err == nil {
		t.Error("no fallback, no error")
	}
}
