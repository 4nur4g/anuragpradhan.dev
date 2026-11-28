package pdf

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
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
	if got["cacheTTL"] != float64(0) || got["pdfOptions"].(map[string]any)["preferCSSPageSize"] != true {
		t.Errorf("request body: %v", got)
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
