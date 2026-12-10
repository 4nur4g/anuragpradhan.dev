package mcpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"anuragpradhan.dev/backend/internal/editing"
	"anuragpradhan.dev/backend/internal/oauth"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/resume"
	"anuragpradhan.dev/backend/internal/safefetch"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

// memStore keeps posts in memory with store.Store's revision rules, and
// sign-in secrets in storetest.Secrets.
type memStore struct {
	*storetest.Secrets
	*storetest.DiagramQueue
	mu      sync.Mutex
	posts   map[string]store.Post
	tagList []string // store.UnknownTags's list
}

func (m *memStore) CheckTags(_ context.Context, slug string, tags []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := store.UnknownTags(slug, m.tagList, m.posts[slug].Tags, tags); e != nil {
		return e
	}
	return nil
}

func (m *memStore) ListAll(context.Context) ([]store.Post, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []store.Post{}
	for _, p := range m.posts {
		out = append(out, p)
	}
	return out, nil
}

func (m *memStore) GetAny(_ context.Context, slug string) (store.Post, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.posts[slug]
	if !ok {
		return store.Post{}, store.ErrNotFound
	}
	return p, nil
}

func (m *memStore) Save(_ context.Context, p store.Post, expected int) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, exists := m.posts[p.Slug]
	if (expected == 0 && exists) || (expected > 0 && (!exists || cur.Revision != expected)) {
		return 0, store.ErrConflict
	}
	p.Revision = cur.Revision + 1
	p.UpdatedAt = time.Now()
	m.posts[p.Slug] = p
	return p.Revision, nil
}

type memBucket struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func (b *memBucket) Get(_ context.Context, key string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	v, ok := b.objects[key]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return v, nil
}

func (b *memBucket) Put(_ context.Context, key, _ string, body []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objects[key] = body
	return nil
}

func (b *memBucket) Exists(_ context.Context, key string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.objects[key]
	return ok, nil
}

type countPurges struct{ n int }

func (c *countPurges) Tags(context.Context, ...string) error {
	c.n++
	return nil
}

// web serves client metadata documents and images by URL.
type web map[string]safefetch.Response

func (w web) Get(_ context.Context, rawURL string, limit int64) (safefetch.Response, error) {
	r, ok := w[rawURL]
	if !ok {
		return safefetch.Response{}, errors.New("404")
	}
	if int64(len(r.Body)) > limit {
		return safefetch.Response{}, safefetch.ErrTooBig
	}
	r.URL, _ = url.Parse(rawURL)
	return r, nil
}

const clientID = "https://claude.ai/oauth/claude-code-client-metadata"

func pngBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

type fixture struct {
	srv    *httptest.Server
	st     *memStore
	purges *countPurges
	edit   *editing.Service
	auth   *oauth.Server
	token  string
}

// setup builds the server. opts are func(*editing.Service) or func(*Config).
func setup(t *testing.T, opts ...any) *fixture {
	t.Helper()
	st := &memStore{Secrets: storetest.NewSecrets(), DiagramQueue: storetest.NewDiagramQueue(), posts: map[string]store.Post{}}
	bucket := &memBucket{objects: map[string][]byte{}}
	purges := &countPurges{}
	fetch := web{
		clientID:                               {Body: []byte(`{"client_id":"` + clientID + `","client_name":"Claude Code","redirect_uris":["http://localhost/callback"]}`)},
		"https://images.example/photos/sunset": {Body: pngBytes(t), ContentType: "image/png"},
	}

	f := &fixture{st: st, purges: purges}
	f.srv = httptest.NewUnstartedServer(nil)
	base := "http://" + f.srv.Listener.Addr().String()
	f.auth = oauth.New(st, fetch, base, "https://site.example")
	loc, _ := time.LoadLocation("Asia/Kolkata")
	edit := &editing.Service{Store: st, Pub: &publishing.Publisher{Bucket: bucket, Store: st}, Purge: purges}
	for _, o := range opts {
		if o, ok := o.(func(*editing.Service)); ok {
			o(edit)
		}
	}
	f.edit = edit
	cfg := Config{
		Store: st, Bucket: bucket, Auth: f.auth, Fetch: fetch,
		Edit:    edit,
		Resume:  &resume.Service{Store: storetest.NewResume(storetest.ResumeSeed()), Purge: purges},
		BaseURL: base, SiteURL: "https://site.example", Loc: loc,
	}
	for _, o := range opts {
		if o, ok := o.(func(*Config)); ok {
			o(&cfg)
		}
	}
	s := New(cfg)
	f.srv.Config.Handler = s.Handler()
	f.srv.Start()
	t.Cleanup(f.srv.Close)
	f.token = f.signIn(t)
	return f
}

// signIn goes through the whole sign-in as Claude Code would, minus the
// password page, and returns an access token.
func (f *fixture) signIn(t *testing.T) string {
	t.Helper()
	verifier := strings.Repeat("abc123", 8)
	sum := sha256.Sum256([]byte(verifier))
	redirect := "http://localhost:61234/callback"
	res, err := f.auth.Authorize(context.Background(), oauth.AuthorizeRequest{
		ResponseType: "code", ClientID: clientID, RedirectURI: redirect,
		CodeChallenge: base64.RawURLEncoding.EncodeToString(sum[:]), CodeChallengeMethod: "S256", Approve: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.PostForm(f.srv.URL+oauth.TokenPath, url.Values{
		"grant_type": {"authorization_code"}, "code": {res.Code}, "client_id": {clientID},
		"redirect_uri": {redirect}, "code_verifier": {verifier}, "resource": {f.srv.URL + "/mcp"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var tok oauth.TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil || tok.AccessToken == "" {
		t.Fatalf("token: %d %+v %v", resp.StatusCode, tok, err)
	}
	return tok.AccessToken
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func (f *fixture) connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: f.srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{f.token}}, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

// call runs a tool and returns its structured result, or its error text.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (map[string]any, string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		var text []string
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text = append(text, tc.Text)
			}
		}
		return nil, strings.Join(text, " ")
	}
	out, _ := res.StructuredContent.(map[string]any)
	return out, ""
}

func mustCall(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	out, errText := call(t, cs, name, args)
	if errText != "" {
		t.Fatalf("%s: %s", name, errText)
	}
	return out
}

func post(out map[string]any) map[string]any {
	p, _ := out["post"].(map[string]any)
	return p
}

func TestNeedsAToken(t *testing.T) {
	f := setup(t)
	for _, token := range []string{"", "bat_nope"} {
		req, _ := http.NewRequest("POST", f.srv.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(resp.Header.Get("WWW-Authenticate"), oauth.ResourceMetadataPath) {
			t.Errorf("token %q: %d %q, want 401 pointing at the resource metadata", token, resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
		}
	}

	f.st.Expire(store.SecretAccess)
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	if _, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint: f.srv.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer{f.token}}, DisableStandaloneSSE: true,
	}, nil); err == nil {
		t.Error("an expired token still connects")
	}

	for _, path := range []string{"/", "/admin/api/posts", "/api/posts"} {
		resp, _ := http.Get(f.srv.URL + path)
		resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s on the MCP port: %d, want 404", path, resp.StatusCode)
		}
	}
}

func TestWritingAPost(t *testing.T) {
	f := setup(t)
	cs := f.connect(t)

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	if got := strings.Join(names, ","); !strings.Contains(got, "save_post") || len(names) != 14 || strings.Contains(got, "delete") {
		t.Errorf("tools = %s", got)
	}

	created := post(mustCall(t, cs, "save_post", map[string]any{
		"slug": "hello-mcp", "revision": 0, "title": "Hello", "tags": []string{"go", " go ", ""},
		"markdown": "First line.\n\nSecond line.\n",
	}))
	if created["revision"] != 1.0 || created["status"] != "draft" || created["edited_via"] != "mcp" ||
		created["url"] != "https://site.example/blog/hello-mcp" || created["live"] != false {
		t.Fatalf("created = %v", created)
	}
	if f.purges.n != 0 {
		t.Errorf("a new draft purged the cache %d times", f.purges.n)
	}
	if _, msg := call(t, cs, "save_post", map[string]any{"slug": "hello-mcp", "revision": 0, "title": "Again", "markdown": "x"}); !strings.Contains(msg, "already exists") {
		t.Errorf("creating over an existing post: %q", msg)
	}
	if _, msg := call(t, cs, "save_post", map[string]any{"slug": "Bad Slug", "revision": 0, "title": "x", "markdown": "x"}); !strings.Contains(msg, "slug") {
		t.Errorf("bad slug: %q", msg)
	}

	got := mustCall(t, cs, "get_post", map[string]any{"slug": "hello-mcp"})
	if got["markdown"] != "First line.\n\nSecond line.\n" {
		t.Errorf("markdown = %q", got["markdown"])
	}
	if tags := post(got)["tags"]; len(tags.([]any)) != 1 {
		t.Errorf("tags = %v, want just go", tags)
	}

	// Edits: stale revision, ambiguous text and a miss all change nothing.
	if _, msg := call(t, cs, "edit_post", map[string]any{"slug": "hello-mcp", "revision": 7,
		"edits": []map[string]any{{"old_text": "First", "new_text": "1st"}}}); !strings.Contains(msg, "changed since you read it") {
		t.Errorf("stale edit: %q", msg)
	}
	if _, msg := call(t, cs, "edit_post", map[string]any{"slug": "hello-mcp", "revision": 1,
		"edits": []map[string]any{{"old_text": "First", "new_text": "1st"}, {"old_text": "line", "new_text": "row"}}}); !strings.Contains(msg, "occurs 2 times") {
		t.Errorf("ambiguous edit: %q", msg)
	}
	edited := post(mustCall(t, cs, "edit_post", map[string]any{"slug": "hello-mcp", "revision": 1,
		"edits": []map[string]any{{"old_text": "First", "new_text": "1st"}, {"old_text": "line", "new_text": "row", "replace_all": true}}}))
	if edited["revision"] != 2.0 {
		t.Fatalf("edited = %v", edited)
	}
	if md := mustCall(t, cs, "get_post", map[string]any{"slug": "hello-mcp"})["markdown"]; md != "1st row.\n\nSecond row.\n" {
		t.Errorf("after edits: %q", md)
	}

	// Publishing: today on the author's calendar, live at once, cache purged.
	published := post(mustCall(t, cs, "publish_post", map[string]any{"slug": "hello-mcp", "revision": 2}))
	today := time.Now().In(time.FixedZone("IST", 5*3600+1800)).Format(time.DateOnly)
	if published["status"] != "published" || published["published_at"] != today || published["live"] != true {
		t.Errorf("published = %v, want live today (%s)", published, today)
	}
	if f.purges.n != 1 {
		t.Errorf("publishing purged %d times, want 1", f.purges.n)
	}
	if _, msg := call(t, cs, "publish_post", map[string]any{"slug": "hello-mcp", "revision": 3}); !strings.Contains(msg, "already published") {
		t.Errorf("publishing twice: %q", msg)
	}

	// Saving a live post keeps it live and updates the site.
	saved := post(mustCall(t, cs, "save_post", map[string]any{"slug": "hello-mcp", "revision": 3, "title": "Hello, MCP"}))
	if saved["status"] != "published" || saved["title"] != "Hello, MCP" || f.purges.n != 2 {
		t.Errorf("saving a live post: %v, %d purges", saved, f.purges.n)
	}
	if md := mustCall(t, cs, "get_post", map[string]any{"slug": "hello-mcp"})["markdown"]; md != "1st row.\n\nSecond row.\n" {
		t.Errorf("a save without markdown changed the body: %q", md)
	}

	// A future date schedules instead.
	scheduled := post(mustCall(t, cs, "publish_post", map[string]any{"slug": "hello-mcp", "revision": 4, "published_at": "2999-01-01"}))
	if scheduled["live"] != false || scheduled["published_at"] != "2999-01-01" {
		t.Errorf("scheduled = %v", scheduled)
	}

	draft := post(mustCall(t, cs, "unpublish_post", map[string]any{"slug": "hello-mcp", "revision": 5}))
	if draft["status"] != "draft" || draft["published_at"] != "2999-01-01" || f.purges.n != 4 {
		t.Errorf("unpublished = %v, %d purges", draft, f.purges.n)
	}
	list := mustCall(t, cs, "list_posts", map[string]any{"status": "published"})
	if posts := list["posts"].([]any); len(posts) != 0 {
		t.Errorf("published posts after unpublishing: %v", posts)
	}
}

func TestImages(t *testing.T) {
	f := setup(t)
	cs := f.connect(t)

	// From a URL: named from the URL, typed from what was served.
	img := mustCall(t, cs, "add_image_from_url", map[string]any{"slug": "pics", "url": "https://images.example/photos/sunset"})
	ref := img["ref"].(string)
	if !strings.HasPrefix(ref, "sunset.") || !strings.Contains(ref, ".png?w=3&h=2") {
		t.Errorf("ref = %q", ref)
	}
	if _, msg := call(t, cs, "add_image_from_url", map[string]any{"slug": "pics", "url": "https://images.example/missing.png"}); !strings.Contains(msg, "couldn't fetch") {
		t.Errorf("missing image: %q", msg)
	}

	// From the user's device, through a one-time link.
	link := mustCall(t, cs, "request_image_upload", map[string]any{"slug": "pics"})
	uploadURL, id := link["url"].(string), link["upload_id"].(string)
	if !strings.HasPrefix(uploadURL, f.srv.URL+"/upload/bupl_") {
		t.Fatalf("upload url = %q", uploadURL)
	}
	if st := mustCall(t, cs, "get_image_upload", map[string]any{"upload_id": id}); st["status"] != "waiting" {
		t.Errorf("before upload: %v", st)
	}

	req, _ := http.NewRequest("GET", uploadURL, nil)
	req.Header.Set("Accept", "text/html")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(page), `enctype="multipart/form-data"`) || resp.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("upload page: %d %s", resp.StatusCode, page)
	}

	upload := func() (*http.Response, map[string]string) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		w, _ := mw.CreateFormFile("file", "My Diagram.PNG")
		w.Write(pngBytes(t))
		mw.Close()
		resp, err := http.Post(uploadURL, mw.FormDataContentType(), &body) // as curl -F would
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]string
		json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}
	resp, out := upload()
	if resp.StatusCode != 200 || !strings.HasPrefix(out["ref"], "my-diagram.") {
		t.Fatalf("upload: %d %v", resp.StatusCode, out)
	}
	if resp, _ := upload(); resp.StatusCode != http.StatusGone {
		t.Errorf("second upload on the same link: %d, want 410", resp.StatusCode)
	}
	done := mustCall(t, cs, "get_image_upload", map[string]any{"upload_id": id})
	if done["status"] != "done" || done["ref"] != out["ref"] || !strings.HasPrefix(done["markdown"].(string), "![") {
		t.Errorf("after upload: %v", done)
	}

	// Both images are there for a post to use.
	mustCall(t, cs, "save_post", map[string]any{"slug": "pics", "revision": 0, "title": "Pictures",
		"markdown": "![a](" + ref + ")\n\n![b](" + out["ref"] + ")\n"})
	if _, msg := call(t, cs, "save_post", map[string]any{"slug": "pics2", "revision": 0, "title": "x",
		"markdown": "![a](ghost.12345678.png)"}); !strings.Contains(msg, "images not uploaded") {
		t.Errorf("missing image in a post: %q", msg)
	}

	if st := mustCall(t, cs, "get_image_upload", map[string]any{"upload_id": "bupl_nope"}); st["status"] != "expired" {
		t.Errorf("unknown link: %v", st)
	}
	resp, _ = http.Get(f.srv.URL + "/upload/bupl_nope")
	resp.Body.Close()
	if resp.StatusCode != http.StatusGone {
		t.Errorf("unknown link page: %d", resp.StatusCode)
	}
}
