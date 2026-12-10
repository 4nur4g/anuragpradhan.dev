package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
)

func init() { gin.SetMode(gin.TestMode) }

type fakeStore struct {
	posts   []store.Post
	pingErr error
}

func (f *fakeStore) Ping(context.Context) error { return f.pingErr }

func (f *fakeStore) ListPublished(context.Context) ([]store.Post, error) { return f.posts, nil }

func (f *fakeStore) GetPublished(_ context.Context, slug string) (store.Post, error) {
	for _, p := range f.posts {
		if p.Slug == slug {
			return p, nil
		}
	}
	return store.Post{}, store.ErrNotFound
}

type fakeBucket struct {
	objects map[string][]byte
	gets    int
}

func (f *fakeBucket) Get(_ context.Context, key string) ([]byte, error) {
	f.gets++
	b, ok := f.objects[key]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return b, nil
}

func (f *fakeBucket) Open(ctx context.Context, key string) (storage.Object, error) {
	b, err := f.Get(ctx, key)
	if err != nil {
		return storage.Object{}, err
	}
	return storage.Object{Body: io.NopCloser(bytes.NewReader(b)), ContentType: "image/png", Size: int64(len(b))}, nil
}

func setup() (*fakeStore, *fakeBucket, http.Handler) {
	when := time.Date(2026, 9, 12, 0, 0, 0, 0, time.UTC)
	st := &fakeStore{posts: []store.Post{
		{Slug: "hello", Title: "Hello", R2Key: "posts/hello.md", PublishedAt: &when, UpdatedAt: when, OGKey: "images/hello/og.abcd1234.png"},
		{Slug: "orphan", Title: "Orphan", R2Key: "posts/orphan.md", PublishedAt: &when, UpdatedAt: when},
	}}
	b := &fakeBucket{objects: map[string][]byte{
		"posts/hello.md":     []byte("# Hi\n\n![d](d.png)"),
		"images/hello/d.png": []byte("PNG"),
	}}
	return st, b, New(st, b, render.New("https://cdn.test")).Handler()
}

func do(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestListPosts(t *testing.T) {
	_, _, h := setup()
	rec := do(h, "/api/posts")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0]["slug"] != "hello" {
		t.Errorf("got %v", got)
	}
	if _, has := got[0]["content_html"]; has {
		t.Error("listing should not include bodies")
	}
	if tags, ok := got[0]["tags"].([]any); !ok || tags == nil {
		t.Errorf("tags should be [] not null: %v", got[0]["tags"])
	}
	if got[0]["og_image"] != "https://cdn.test/images/hello/og.abcd1234.png" {
		t.Errorf("og_image = %v", got[0]["og_image"])
	}
	if got[1]["og_image"] != "" {
		t.Errorf("post without a card should have og_image \"\", got %v", got[1]["og_image"])
	}
}

func TestGetPostRendersAndCaches(t *testing.T) {
	_, b, h := setup()
	for i := 0; i < 3; i++ {
		rec := do(h, "/api/posts/hello")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
		var got struct {
			ContentHTML string           `json:"content_html"`
			Headings    []render.Heading `json:"headings"`
			Words       int              `json:"words"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		// The cached copy keeps the sections and length, not just the HTML.
		if len(got.Headings) != 1 || got.Headings[0] != (render.Heading{Level: 2, ID: "hi", Text: "Hi"}) || got.Words == 0 {
			t.Errorf("headings = %+v, words = %d", got.Headings, got.Words)
		}
		if !strings.Contains(got.ContentHTML, `<h2 id="hi">Hi<a class="anchor"`) ||
			!strings.Contains(got.ContentHTML, `src="https://cdn.test/images/hello/d.png"`) {
			t.Errorf("unexpected html: %s", got.ContentHTML)
		}
	}
	if b.gets != 1 {
		t.Errorf("bucket read %d times; rendered HTML should be cached", b.gets)
	}
}

func TestRepublishInvalidatesCache(t *testing.T) {
	st, b, h := setup()
	do(h, "/api/posts/hello")
	b.objects["posts/hello.md"] = []byte("# Changed")
	st.posts[0].UpdatedAt = st.posts[0].UpdatedAt.Add(time.Minute)

	if body := do(h, "/api/posts/hello").Body.String(); !strings.Contains(body, "Changed") {
		t.Errorf("stale cache served after republish: %s", body)
	}
}

func TestGetPostErrors(t *testing.T) {
	_, _, h := setup()
	if rec := do(h, "/api/posts/nope"); rec.Code != http.StatusNotFound {
		t.Errorf("missing post: status = %d, want 404", rec.Code)
	}
	// A row whose body is missing from the bucket is a publishing bug.
	if rec := do(h, "/api/posts/orphan"); rec.Code != http.StatusInternalServerError {
		t.Errorf("orphan row: status = %d, want 500", rec.Code)
	}
}

func TestAssets(t *testing.T) {
	_, _, h := setup()
	rec := do(h, "/assets/images/hello/d.png")
	if rec.Code != http.StatusOK || rec.Body.String() != "PNG" || rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("asset: %d %q %q", rec.Code, rec.Body, rec.Header().Get("Content-Type"))
	}
	for _, path := range []string{"/assets/posts/hello.md", "/assets/images/../posts/hello.md", "/assets/images/nope.png"} {
		if rec := do(h, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", path, rec.Code)
		}
	}
}

func TestHealth(t *testing.T) {
	st, _, h := setup()
	if rec := do(h, "/healthz"); rec.Code != http.StatusOK {
		t.Errorf("healthy: %d", rec.Code)
	}
	st.pingErr = errors.New("down")
	if rec := do(h, "/healthz"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("unhealthy: %d", rec.Code)
	}
}
