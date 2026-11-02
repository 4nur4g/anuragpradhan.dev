package purge

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fake(t *testing.T, status int, reply string, seen *map[string]any) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/zones/z1/purge_cache" {
			t.Errorf("%s %s, want POST /zones/z1/purge_cache", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q", got)
		}
		if seen != nil {
			json.NewDecoder(r.Body).Decode(seen)
		}
		w.WriteHeader(status)
		w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	c := New("z1", "tok")
	c.BaseURL = srv.URL
	return c
}

func TestTagsSendsTags(t *testing.T) {
	var body map[string]any
	c := fake(t, 200, `{"success":true,"errors":[],"result":{"id":"z1"}}`, &body)
	if err := c.Tags(context.Background(), HTML); err != nil {
		t.Fatal(err)
	}
	tags, _ := body["tags"].([]any)
	if len(tags) != 1 || tags[0] != "html" {
		t.Errorf("body = %v, want {\"tags\":[\"html\"]}", body)
	}
}

func TestTagsReportsCloudflareErrors(t *testing.T) {
	c := fake(t, 403, `{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`, nil)
	err := c.Tags(context.Background(), HTML)
	if err == nil || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "Authentication error") {
		t.Errorf("err = %v, want the status and Cloudflare's message", err)
	}
}

func TestTagsRejectsUnsuccessfulOK(t *testing.T) {
	c := fake(t, 200, `{"success":false,"errors":[]}`, nil)
	if err := c.Tags(context.Background(), HTML); err == nil {
		t.Error("success:false must be an error even with HTTP 200")
	}
}

func TestTagsRejectsNonJSON(t *testing.T) {
	c := fake(t, 502, `<html>bad gateway</html>`, nil)
	if err := c.Tags(context.Background(), HTML); err == nil || !strings.Contains(err.Error(), "502") {
		t.Errorf("err = %v, want an error naming HTTP 502", err)
	}
}
