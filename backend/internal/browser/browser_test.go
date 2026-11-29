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

func TestCloudflareContent(t *testing.T) {
	var got map[string]any
	var auth, path, query string
	// The real API rejects keys it doesn't know.
	known := map[string]bool{"url": true, "gotoOptions": true, "waitForSelector": true}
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
		if strings.Contains(got["url"].(string), "busy") {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"success":false,"errors":[{"code":2001,"message":"Rate limit exceeded"}]}`)
			return
		}
		_, _ = io.WriteString(w, `{"success":true,"result":"<html><div id=\"diagrams-done\"></div></html>"}`)
	}))
	defer srv.Close()
	c := NewCloudflare("acct", "tok")
	c.BaseURL = srv.URL

	html, err := c.Content(context.Background(), "https://site.example/draw-diagrams?token=x", "#diagrams-done")
	if err != nil {
		t.Fatal(err)
	}
	if html != `<html><div id="diagrams-done"></div></html>` {
		t.Errorf("html = %q", html)
	}
	if auth != "Bearer tok" || path != "/accounts/acct/browser-rendering/content" || query != "cacheTTL=0" {
		t.Errorf("request: %q %q %q", auth, path, query)
	}
	if w, _ := got["waitForSelector"].(map[string]any); w["selector"] != "#diagrams-done" {
		t.Errorf("waitForSelector = %v", got["waitForSelector"])
	}

	// Rate-limited is "busy", with how long Cloudflare said to wait.
	_, err = c.Content(context.Background(), "https://site.example/busy", "#x")
	var busy *BusyError
	if !errors.As(err, &busy) || busy.After != 7*time.Second || !strings.Contains(err.Error(), "Rate limit exceeded") {
		t.Errorf("rate limited: %v (%+v)", err, busy)
	}
}
