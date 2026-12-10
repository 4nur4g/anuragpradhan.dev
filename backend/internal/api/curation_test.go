package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"anuragpradhan.dev/backend/internal/curation"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

// The curation routes run against a real Postgres (storetest.Postgres):
// the rules they answer 409 and 422 for live in its transactions.

type curationFixture struct {
	h      http.Handler
	st     *store.Store
	bucket *memBucket
	purges *fakePurger
}

func curationSetup(t *testing.T) *curationFixture {
	t.Helper()
	st := storetest.Postgres(t, "api")
	b := &memBucket{objects: map[string][]byte{}}
	p := &fakePurger{}
	s := New(st, b, render.New("https://cdn.test"))
	s.EnableAdmin(token, st, &publishing.Publisher{Bucket: b, Store: st}, p)
	s.EnableCuration(&curation.Service{Store: st, Purge: p})
	return &curationFixture{h: s.Handler(), st: st, bucket: b, purges: p}
}

// post saves a post: "live" (published yesterday), "draft" or "scheduled".
func (f *curationFixture) post(t *testing.T, slug, state string, tags ...string) {
	t.Helper()
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	p := store.Post{Slug: slug, Title: "Title of " + slug, R2Key: "posts/" + slug + ".md", Status: "published", PublishedAt: &day, Tags: tags}
	switch state {
	case "draft":
		p.Status = "draft"
	case "scheduled":
		later := day.AddDate(0, 0, 60)
		p.PublishedAt = &later
	}
	f.bucket.objects[p.R2Key] = []byte("Body of " + slug + ".\n")
	if _, err := f.st.Save(context.Background(), p, store.AnyRevision); err != nil {
		t.Fatal(err)
	}
}

func (f *curationFixture) rev(t *testing.T, slug string) int {
	t.Helper()
	p, err := f.st.GetAny(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return p.Revision
}

// do sends a request (admin ones with the token) and decodes the answer.
func (f *curationFixture) do(t *testing.T, method, path string, body any, want int) map[string]any {
	t.Helper()
	var rec *httptest.ResponseRecorder
	switch {
	case body != nil:
		rec = sendJSON(f.h, method, path, body)
	case strings.HasPrefix(path, "/admin/"):
		rec = send(f.h, method, path, token, nil, "")
	default:
		rec = send(f.h, method, path, "", nil, "")
	}
	if rec.Code != want {
		t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body, want)
	}
	var out map[string]any
	if strings.HasPrefix(rec.Body.String(), "[") {
		var list []any
		json.Unmarshal(rec.Body.Bytes(), &list)
		return map[string]any{"list": list}
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	return out
}

func slugsOf(v any) string {
	var out []string
	for _, p := range v.([]any) {
		out = append(out, p.(map[string]any)["slug"].(string))
	}
	return strings.Join(out, ",")
}

func TestAdminTagRoutes(t *testing.T) {
	f := curationSetup(t)
	f.post(t, "a", "live", "concurrency", "old")
	f.post(t, "b", "draft", "concurrency")

	list := f.do(t, "GET", "/admin/api/tags", nil, 200)
	if list["revision"] != 1.0 || len(list["tags"].([]any)) != 0 || len(list["unlisted"].([]any)) != 2 {
		t.Fatalf("empty list = %v", list)
	}
	f.do(t, "PUT", "/admin/api/tags/Bad_Slug", map[string]any{"label": "x", "revision": 1}, 422)
	f.do(t, "PUT", "/admin/api/tags/concurrency", map[string]any{"label": "", "revision": 1}, 422)
	f.do(t, "PUT", "/admin/api/tags/concurrency", map[string]any{"label": "Concurrency", "revision": 1}, 200)
	if out := f.do(t, "PUT", "/admin/api/tags/realtime", map[string]any{"label": "Real-time", "revision": 1}, 409); out["revision"] != 2.0 {
		t.Errorf("409 = %v, want the current revision", out)
	}
	f.do(t, "PUT", "/admin/api/tags/realtime", map[string]any{"label": "Real-time & concurrency", "description": "Live things.", "revision": 2}, 200)

	list = f.do(t, "GET", "/admin/api/tags", nil, 200)
	tags := list["tags"].([]any)
	if list["revision"] != 3.0 || len(tags) != 2 || tags[0].(map[string]any)["posts"] != 2.0 || tags[0].(map[string]any)["published"] != 1.0 {
		t.Errorf("list = %v", list)
	}

	// Merge: rule, stale, success; the posts move on a revision.
	ra := f.rev(t, "a")
	f.do(t, "POST", "/admin/api/tags/concurrency/merge", map[string]any{"into": "nope", "revision": 3}, 422)
	f.do(t, "POST", "/admin/api/tags/concurrency/merge", map[string]any{"into": "realtime", "revision": 2}, 409)
	f.do(t, "POST", "/admin/api/tags/ghost/merge", map[string]any{"into": "realtime", "revision": 3}, 404)
	merged := f.do(t, "POST", "/admin/api/tags/concurrency/merge", map[string]any{"into": "realtime", "revision": 3}, 200)
	if merged["revision"] != 4.0 || slugsOf(merged["posts"]) != "a,b" || f.rev(t, "a") != ra+1 {
		t.Errorf("merged = %v", merged)
	}

	// Delete: used, stale, missing, success.
	f.do(t, "DELETE", "/admin/api/tags/realtime", map[string]any{"revision": 4}, 422)
	f.do(t, "PUT", "/admin/api/tags/spare", map[string]any{"label": "Spare", "revision": 4}, 200)
	f.do(t, "DELETE", "/admin/api/tags/spare", map[string]any{"revision": 4}, 409)
	f.do(t, "DELETE", "/admin/api/tags/ghost", map[string]any{"revision": 5}, 404)
	f.do(t, "DELETE", "/admin/api/tags/spare", map[string]any{"revision": 5}, 200)

	// Bulk retag: all or none.
	ra, rb := f.rev(t, "a"), f.rev(t, "b")
	f.do(t, "PUT", "/admin/api/posts/tags", map[string]any{"changes": []map[string]any{
		{"slug": "a", "revision": ra, "tags": []string{"realtime"}},
		{"slug": "b", "revision": rb + 3, "tags": []string{}},
	}}, 409)
	out := f.do(t, "PUT", "/admin/api/posts/tags", map[string]any{"changes": []map[string]any{
		{"slug": "b", "revision": rb, "tags": []string{"never-listed"}},
	}}, 422)
	if !strings.Contains(out["error"].(string), "never-listed") || !strings.Contains(out["error"].(string), "realtime") {
		t.Errorf("422 = %v, want the tag and the list", out)
	}
	purges := f.purges.calls
	out = f.do(t, "PUT", "/admin/api/posts/tags", map[string]any{"changes": []map[string]any{
		{"slug": "a", "revision": ra, "tags": []string{"old"}},
		{"slug": "b", "revision": rb, "tags": []string{}},
	}}, 200)
	if slugsOf(out["posts"]) != "a,b" || f.purges.calls != purges+1 {
		t.Errorf("retag = %v, %d purges", out, f.purges.calls-purges)
	}
}

// The editor's post save keeps to the tag list (and so does MCP's: same
// path, tested in mcpserver).
func TestAdminPostSaveKeepsToTheTagList(t *testing.T) {
	f := curationSetup(t)
	save := func(tags []string, revision, want int) map[string]any {
		return f.do(t, "PUT", "/admin/api/posts/tagged", map[string]any{
			"title": "Tagged", "status": "draft", "markdown": "Hi.\n", "tags": tags, "revision": revision,
		}, want)
	}
	save([]string{"anything"}, 0, 200) // no list yet: nothing enforced
	f.do(t, "PUT", "/admin/api/tags/go", map[string]any{"label": "Go", "revision": 1}, 200)
	out := save([]string{"go", "new-thing"}, 1, 422)
	if !strings.Contains(out["error"].(string), `"new-thing" not on the tag list`) || !strings.Contains(out["error"].(string), "(go)") {
		t.Errorf("422 = %v", out)
	}
	save([]string{"go", "anything"}, 1, 200) // carried already
}

func TestAdminSeriesRoutes(t *testing.T) {
	f := curationSetup(t)
	for _, s := range []string{"p1", "p2", "p3"} {
		f.post(t, s, "live")
	}
	f.post(t, "wip", "draft")

	f.do(t, "PUT", "/admin/api/series/patches", map[string]any{"revision": 0, "title": "", "posts": []string{}}, 422)
	f.do(t, "PUT", "/admin/api/series/patches", map[string]any{"revision": 0, "title": "Patches", "posts": []string{"p1", "wip", "p2"}}, 200)
	f.do(t, "PUT", "/admin/api/series/patches", map[string]any{"revision": 0, "title": "Again"}, 409)
	f.do(t, "PUT", "/admin/api/series/other", map[string]any{"revision": 0, "title": "Other", "position": 1, "posts": []string{"p2"}}, 422)
	f.do(t, "PUT", "/admin/api/series/other", map[string]any{"revision": 0, "title": "Other", "position": 1, "posts": []string{"p2"}, "move": true}, 200)

	got := f.do(t, "GET", "/admin/api/series/patches", nil, 200)
	posts := got["posts"].([]any)
	if got["revision"] != 2.0 || slugsOf(posts) != "p1,wip" || posts[1].(map[string]any)["status"] != "draft" || posts[1].(map[string]any)["live"] != false {
		t.Errorf("patches = %v", got)
	}
	f.do(t, "GET", "/admin/api/series/ghost", nil, 404)
	f.do(t, "PUT", "/admin/api/series/patches", map[string]any{"revision": 1, "title": "Patches", "posts": []string{"p1"}}, 409)
	if all := f.do(t, "GET", "/admin/api/series", nil, 200)["list"].([]any); slugsOf(all) != "patches,other" {
		t.Errorf("all = %v", all)
	}

	// The editor drawer's route.
	f.do(t, "PUT", "/admin/api/posts/p3/series", map[string]any{"series": "patches", "part": 9, "revision": 2}, 422)
	f.do(t, "PUT", "/admin/api/posts/p3/series", map[string]any{"series": "patches", "part": 1, "revision": 1}, 409)
	f.do(t, "PUT", "/admin/api/posts/ghost/series", map[string]any{"series": "patches", "revision": 2}, 404)
	placed := f.do(t, "PUT", "/admin/api/posts/p3/series", map[string]any{"series": "patches", "part": 1, "revision": 2}, 200)
	if s := placed["series"].(map[string]any); s["slug"] != "patches" || s["part"] != 1.0 || s["of"] != 3.0 || s["revision"] != 3.0 || s["next"].(map[string]any)["slug"] != "p1" {
		t.Errorf("placed = %v", placed)
	}
	if got := f.do(t, "GET", "/admin/api/posts/p3", nil, 200); got["series"].(map[string]any)["part"] != 1.0 {
		t.Errorf("admin post = %v, want its series", got["series"])
	}
	if out := f.do(t, "PUT", "/admin/api/posts/p3/series", map[string]any{"series": nil, "revision": 3}, 200); out["series"] != nil {
		t.Errorf("removed = %v", out)
	}

	f.do(t, "DELETE", "/admin/api/series/other", map[string]any{"revision": 9}, 409)
	f.do(t, "DELETE", "/admin/api/series/other", map[string]any{"revision": 1}, 200)
	f.do(t, "DELETE", "/admin/api/series/other", map[string]any{"revision": 1}, 404)
	f.do(t, "GET", "/admin/api/posts/p2", nil, 200) // the post survives
}

func TestAdminStartHereRoutes(t *testing.T) {
	f := curationSetup(t)
	for _, s := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		f.post(t, s, "live")
	}
	if got := f.do(t, "GET", "/admin/api/start-here", nil, 200); got["revision"] != 1.0 || len(got["posts"].([]any)) != 0 {
		t.Errorf("empty = %v", got)
	}
	f.do(t, "PUT", "/admin/api/start-here", map[string]any{"revision": 1, "posts": []string{"a", "b", "c", "d", "e", "f", "g"}}, 422)
	f.do(t, "PUT", "/admin/api/start-here", map[string]any{"revision": 1, "posts": []string{"ghost"}}, 422)
	out := f.do(t, "PUT", "/admin/api/start-here", map[string]any{"revision": 1, "posts": []string{"c", "a"}}, 200)
	if out["revision"] != 2.0 || !strings.Contains(out["warning"].(string), "4 or 5") {
		t.Errorf("two posts = %v", out)
	}
	f.do(t, "PUT", "/admin/api/start-here", map[string]any{"revision": 1, "posts": []string{"a"}}, 409)
	got := f.do(t, "GET", "/admin/api/start-here", nil, 200)
	if slugsOf(got["posts"]) != "c,a" || got["revision"] != 2.0 {
		t.Errorf("start here = %v", got)
	}
	if p := f.do(t, "GET", "/admin/api/posts/a", nil, 200); p["start_here"] != 2.0 {
		t.Errorf("admin post start_here = %v", p["start_here"])
	}
}

// Readers see published posts only, everywhere.
func TestPublicCurationRoutes(t *testing.T) {
	f := curationSetup(t)
	f.post(t, "intro", "live", "go")
	f.post(t, "wip", "draft", "go", "rust")
	f.post(t, "later", "scheduled", "rust")
	f.post(t, "outro", "live", "go")
	f.do(t, "PUT", "/admin/api/tags/go", map[string]any{"label": "Go", "description": "The language.", "revision": 1}, 200)
	f.do(t, "PUT", "/admin/api/tags/rust", map[string]any{"label": "Rust", "revision": 2}, 200)
	f.do(t, "PUT", "/admin/api/series/s", map[string]any{"revision": 0, "title": "S", "posts": []string{"intro", "wip", "later", "outro"}}, 200)
	f.do(t, "PUT", "/admin/api/start-here", map[string]any{"revision": 1, "posts": []string{"wip", "outro", "later", "intro"}}, 200)

	home := f.do(t, "GET", "/api/home", nil, 200)
	series := home["series"].([]any)
	if slugsOf(home["start_here"]) != "outro,intro" || len(series) != 1 || series[0].(map[string]any)["count"] != 2.0 {
		t.Errorf("home = %v", home)
	}
	s := f.do(t, "GET", "/api/series/s", nil, 200)
	parts := s["posts"].([]any)
	if slugsOf(parts) != "intro,outro" || parts[1].(map[string]any)["part"] != 2.0 {
		t.Errorf("series = %v", s)
	}
	f.do(t, "GET", "/api/series/ghost", nil, 404)

	tags := f.do(t, "GET", "/api/tags", nil, 200)["list"].([]any)
	if slugsOf(tags) != "go" || tags[0].(map[string]any)["count"] != 2.0 {
		t.Errorf("tags = %v", tags)
	}
	tag := f.do(t, "GET", "/api/tags/go", nil, 200)
	if tag["label"] != "Go" || tag["description"] != "The language." || slugsOf(tag["posts"]) != "outro,intro" && slugsOf(tag["posts"]) != "intro,outro" {
		t.Errorf("tag = %v", tag)
	}
	f.do(t, "GET", "/api/tags/rust", nil, 404)

	post := f.do(t, "GET", "/api/posts/outro", nil, 200)
	sr, _ := post["series"].(map[string]any)
	if sr == nil || sr["slug"] != "s" || sr["part"] != 2.0 || sr["of"] != 2.0 || sr["prev"].(map[string]any)["slug"] != "intro" || sr["next"] != nil {
		t.Errorf("post series = %v", post["series"])
	}
	if _, ok := sr["revision"]; ok {
		t.Error("the public post shows the series' revision")
	}
}

func TestCurationRoutesNeedTheToken(t *testing.T) {
	f := curationSetup(t)
	for _, path := range []string{"/admin/api/tags", "/admin/api/series", "/admin/api/start-here"} {
		if rec := send(f.h, "GET", path, "", nil, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s without the token: %d", path, rec.Code)
		}
	}
}
