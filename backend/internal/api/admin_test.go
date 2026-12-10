package api

import (
	"bytes"
	"context"
	"encoding/json"
	stdimage "image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

const token = "0123456789abcdef0123456789abcdef"

// memStore keeps posts in memory with store.Store's revision rules, and
// its tag rule for the tags in tagList.
type memStore struct {
	posts   map[string]store.Post
	tagList []string
	storetest.DiagramQueue
}

func (m *memStore) CheckTags(_ context.Context, slug string, tags []string) error {
	if e := store.UnknownTags(slug, m.tagList, m.posts[slug].Tags, tags); e != nil {
		return e
	}
	return nil
}

func (m *memStore) Ping(context.Context) error { return nil }
func (m *memStore) ListPublished(context.Context) ([]store.Post, error) {
	return nil, nil
}
func (m *memStore) GetPublished(context.Context, string) (store.Post, error) {
	return store.Post{}, store.ErrNotFound
}
func (m *memStore) ListAll(context.Context) ([]store.Post, error) {
	out := []store.Post{}
	for _, p := range m.posts {
		out = append(out, p)
	}
	return out, nil
}
func (m *memStore) GetAny(_ context.Context, slug string) (store.Post, error) {
	p, ok := m.posts[slug]
	if !ok {
		return store.Post{}, store.ErrNotFound
	}
	return p, nil
}
func (m *memStore) Save(_ context.Context, p store.Post, expected int) (int, error) {
	cur, exists := m.posts[p.Slug]
	if (expected == 0 && exists) || (expected > 0 && (!exists || cur.Revision != expected)) {
		return 0, store.ErrConflict
	}
	p.Revision = cur.Revision + 1
	p.UpdatedAt = time.Now()
	m.posts[p.Slug] = p
	return p.Revision, nil
}

type memBucket struct{ objects map[string][]byte }

func (b *memBucket) Get(_ context.Context, key string) ([]byte, error) {
	v, ok := b.objects[key]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return v, nil
}
func (b *memBucket) Open(ctx context.Context, key string) (storage.Object, error) {
	v, err := b.Get(ctx, key)
	return storage.Object{Body: io.NopCloser(bytes.NewReader(v)), Size: int64(len(v))}, err
}
func (b *memBucket) Put(_ context.Context, key, _ string, body []byte) error {
	b.objects[key] = body
	return nil
}
func (b *memBucket) Exists(_ context.Context, key string) (bool, error) {
	_, ok := b.objects[key]
	return ok, nil
}

type fakePurger struct{ calls int }

func (f *fakePurger) Tags(context.Context, ...string) error { f.calls++; return nil }

func adminSetup() (*memStore, *memBucket, *fakePurger, http.Handler) {
	st := &memStore{posts: map[string]store.Post{}}
	b := &memBucket{objects: map[string][]byte{}}
	p := &fakePurger{}
	s := New(st, b, render.New("https://cdn.test"))
	s.EnableAdmin(token, st, &publishing.Publisher{Bucket: b, Store: st}, p)
	return st, b, p, s.Handler()
}

func send(h http.Handler, method, path, tok string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	if tok != "" {
		req.Header.Set("X-Admin-Token", tok)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sendJSON(h http.Handler, method, path string, v any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(v)
	return send(h, method, path, token, bytes.NewReader(raw), "application/json")
}

func TestAdminRoutesNeedTheToken(t *testing.T) {
	_, _, _, h := adminSetup()
	for _, tok := range []string{"", "wrong", token + "x"} {
		if rec := send(h, http.MethodGet, "/admin/api/posts", tok, nil, ""); rec.Code != http.StatusNotFound {
			t.Errorf("token %q: status %d, want 404", tok, rec.Code)
		}
	}
	if rec := send(h, http.MethodGet, "/admin/api/posts", token, nil, ""); rec.Code != http.StatusOK {
		t.Errorf("right token: status %d", rec.Code)
	}

	// Without EnableAdmin the routes don't exist at all.
	plain := New(&memStore{}, &memBucket{}, render.New("")).Handler()
	if rec := send(plain, http.MethodGet, "/admin/api/posts", token, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("admin disabled: status %d, want 404", rec.Code)
	}
}

func TestAdminSaveThenRead(t *testing.T) {
	st, _, purger, h := adminSetup()
	rec := sendJSON(h, http.MethodPut, "/admin/api/posts/new-post", map[string]any{
		"title": " New post ", "tags": []string{"go", " go ", ""}, "status": "published",
		"published_at": "2026-10-06", "markdown": "# Hi\n", "revision": 0,
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revision":1`) {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if purger.calls != 1 {
		t.Errorf("purges = %d, want 1", purger.calls)
	}
	p := st.posts["new-post"]
	if p.Title != "New post" || strings.Join(p.Tags, ",") != "go" || p.EditedVia != "web" ||
		!p.PublishedAt.Equal(time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("stored %+v", p)
	}

	rec = send(h, http.MethodGet, "/admin/api/posts/new-post?html=1", token, nil, "")
	var got adminPostJSON
	json.Unmarshal(rec.Body.Bytes(), &got)
	if got.Markdown != "# Hi\n" || got.Revision != 1 || got.Status != "published" || !strings.Contains(got.ContentHTML, "<h2") {
		t.Errorf("read back: %s", rec.Body)
	}
	if rec := send(h, http.MethodGet, "/admin/api/posts/nope", token, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("missing post: %d", rec.Code)
	}
}

func TestAdminSaveConflictsAndInvalid(t *testing.T) {
	_, _, purger, h := adminSetup()
	ok := map[string]any{"title": "T", "status": "draft", "markdown": "x", "revision": 0}
	sendJSON(h, http.MethodPut, "/admin/api/posts/a", ok)

	if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/a", ok); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "already exists") {
		t.Errorf("taken slug: %d %s", rec.Code, rec.Body)
	}
	ok["revision"] = 1
	sendJSON(h, http.MethodPut, "/admin/api/posts/a", ok) // now revision 2
	if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/a", ok); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), `"revision":2`) {
		t.Errorf("stale revision: %d %s", rec.Code, rec.Body)
	}

	for name, body := range map[string]map[string]any{
		"no title":          {"title": "", "status": "draft", "markdown": "x"},
		"bad date":          {"title": "T", "status": "published", "published_at": "Oct 6", "markdown": "x"},
		"published undated": {"title": "T", "status": "published", "markdown": "x"},
		"missing image":     {"title": "T", "status": "draft", "markdown": "![a](gone.12345678.png)"},
	} {
		if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/b", body); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s, want 422", name, rec.Code, rec.Body)
		}
	}
	if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/Bad_Slug", ok); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad slug: %d, want 422", rec.Code)
	}
	if purger.calls != 0 {
		t.Errorf("purges = %d, want 0 (drafts only, and failures)", purger.calls)
	}
}

func TestAdminSavePurgesOnlyWhatReadersSee(t *testing.T) {
	_, _, purger, h := adminSetup()
	save := func(status string, revision int) {
		t.Helper()
		body := map[string]any{"title": "T", "status": status, "published_at": "2026-10-06", "markdown": "x", "revision": revision}
		if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/p", body); rec.Code != http.StatusOK {
			t.Fatalf("save %s: %d %s", status, rec.Code, rec.Body)
		}
	}
	for i, step := range []struct {
		status string
		purges int
	}{
		{"draft", 0},     // a new draft
		{"draft", 0},     // an autosave
		{"published", 1}, // publish
		{"published", 2}, // update
		{"draft", 3},     // unpublish
		{"draft", 3},     // a draft again
	} {
		save(step.status, i)
		if purger.calls != step.purges {
			t.Errorf("step %d (%s): purges = %d, want %d", i, step.status, purger.calls, step.purges)
		}
	}
}

func TestAdminUploadThenPreview(t *testing.T) {
	_, b, _, h := adminSetup()
	var img bytes.Buffer
	png.Encode(&img, stdimage.NewRGBA(stdimage.Rect(0, 0, 4, 3)))

	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	fw, _ := w.CreateFormFile("file", "Shot.png")
	fw.Write(img.Bytes())
	w.Close()
	rec := send(h, http.MethodPost, "/admin/api/posts/a/images", token, &form, w.FormDataContentType())
	var up struct{ Ref string }
	json.Unmarshal(rec.Body.Bytes(), &up)
	if rec.Code != http.StatusOK || !strings.HasSuffix(up.Ref, ".png?w=4&h=3") {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	name, _, _ := strings.Cut(up.Ref, "?")
	if _, ok := b.objects["images/a/"+name]; !ok {
		t.Errorf("not stored at images/a/%s", name)
	}

	rec = sendJSON(h, http.MethodPost, "/admin/api/preview", map[string]string{"slug": "a", "markdown": "![x](" + up.Ref + ")"})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "https://cdn.test/images/a/"+name) ||
		!strings.Contains(rec.Body.String(), `width=\"4\"`) {
		t.Errorf("preview: %d %s", rec.Code, rec.Body)
	}
	if len(b.objects) != 1 {
		t.Errorf("preview wrote to the bucket: %d objects", len(b.objects))
	}
	if rec := sendJSON(h, http.MethodPost, "/admin/api/preview", map[string]string{"slug": "", "markdown": "x"}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("preview without slug: %d", rec.Code)
	}
}

func TestAdminUploadRejectsNonImages(t *testing.T) {
	_, _, _, h := adminSetup()
	var form bytes.Buffer
	w := multipart.NewWriter(&form)
	fw, _ := w.CreateFormFile("file", "evil.png")
	fw.Write([]byte("<script>alert(1)</script>"))
	w.Close()
	if rec := send(h, http.MethodPost, "/admin/api/posts/a/images", token, &form, w.FormDataContentType()); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("non-image: %d %s, want 422", rec.Code, rec.Body)
	}
}

func TestAdminDiagrams(t *testing.T) {
	_, _, purger, h := adminSetup()
	src := "flowchart LR\n  A --> B\n"
	md := "Before.\n\n```mermaid The flow\n" + src + "```\n"
	if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/p", map[string]any{
		"title": "P", "status": "published", "published_at": "2026-10-06", "markdown": md, "revision": 0,
	}); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	page := func() string {
		rec := send(h, http.MethodGet, "/admin/api/posts/p?html=1", token, nil, "")
		var out struct {
			HTML string `json:"content_html"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.HTML
	}
	if html := page(); !strings.Contains(html, `data-lang="mermaid"`) {
		t.Fatalf("undrawn diagram should be code:\n%s", html)
	}

	rec := sendJSON(h, http.MethodPost, "/admin/api/posts/p/diagrams/missing", map[string]string{"markdown": md})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"missing":["flowchart LR\n  A --\u003e B\n"]`) {
		t.Fatalf("missing: %d %s", rec.Code, rec.Body)
	}

	bad := `<svg><script>alert(1)</script></svg>`
	if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/p/diagrams", map[string]string{"source": src, "light": bad, "dark": bad}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("bad drawing: %d %s", rec.Code, rec.Body)
	}

	purged := purger.calls
	good := `<svg xmlns="http://www.w3.org/2000/svg"><text>drawn</text></svg>`
	if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/p/diagrams", map[string]string{"source": src, "light": good, "dark": good}); rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	if purger.calls != purged+1 {
		t.Errorf("a published post's pages weren't purged")
	}
	// The first render wasn't cached (it was missing a drawing), so this one sees it.
	if html := page(); !strings.Contains(html, `<figure class="diagram">`) || !strings.Contains(html, "<figcaption>The flow</figcaption>") {
		t.Errorf("drawn diagram not shown:\n%s", html)
	}
	rec = sendJSON(h, http.MethodPost, "/admin/api/posts/p/diagrams/missing", map[string]string{"markdown": md})
	if !strings.Contains(rec.Body.String(), `"missing":[]`) {
		t.Errorf("still missing: %s", rec.Body)
	}
	// The preview places stored drawings too.
	rec = sendJSON(h, http.MethodPost, "/admin/api/preview", map[string]string{"slug": "p", "markdown": md})
	if !strings.Contains(rec.Body.String(), `class=\"diagram\"`) {
		t.Errorf("preview: %s", rec.Body)
	}
	if rec := send(h, http.MethodPut, "/admin/api/posts/p/diagrams", "", strings.NewReader("{}"), "application/json"); rec.Code != http.StatusNotFound {
		t.Errorf("without the token: %d", rec.Code)
	}
}

func TestAdminListMarksUndrawnDiagrams(t *testing.T) {
	st, _, _, h := adminSetup()
	ctx := context.Background()
	for _, slug := range []string{"drawn", "waiting", "broken", "stuck"} {
		if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/"+slug, map[string]any{"title": slug, "status": "draft", "markdown": "x", "revision": 0}); rec.Code != http.StatusOK {
			t.Fatalf("save %s: %d %s", slug, rec.Code, rec.Body)
		}
	}
	// As saves over MCP would leave them (internal/drawqueue).
	for _, slug := range []string{"waiting", "broken", "stuck"} {
		st.EnqueueDiagrams(ctx, slug)
	}
	j, _, _ := st.ClaimDiagramJob(ctx, "broken", 3, time.Minute)
	st.FinishDiagramJob(ctx, j, []store.DiagramFailure{{Source: "x", Error: "Parse error"}})
	j, _, _ = st.ClaimDiagramJob(ctx, "stuck", 3, time.Minute)
	st.FailDiagramJob(ctx, j, "browser down")

	var list []struct{ Slug, Diagrams string }
	if err := json.Unmarshal(send(h, http.MethodGet, "/admin/api/posts", token, nil, "").Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range list {
		got[p.Slug] = p.Diagrams
	}
	want := map[string]string{"drawn": "", "waiting": "drawing", "broken": "errors", "stuck": "failed"}
	for slug, w := range want {
		if got[slug] != w {
			t.Errorf("%s: diagrams = %q, want %q", slug, got[slug], w)
		}
	}

	// Saving in the editor takes the job over: the editor draws from here.
	if rec := sendJSON(h, http.MethodPut, "/admin/api/posts/stuck", map[string]any{"title": "stuck", "status": "draft", "markdown": "y", "revision": 1}); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if _, ok, _ := st.DiagramJobFor(ctx, "stuck"); ok {
		t.Error("the job outlived a save from the editor")
	}
}
