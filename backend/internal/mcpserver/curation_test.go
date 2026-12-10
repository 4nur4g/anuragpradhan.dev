package mcpserver

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"anuragpradhan.dev/backend/internal/curation"
	"anuragpradhan.dev/backend/internal/editing"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

// The curation tools run against a real Postgres (storetest.Postgres), as
// the service's rules live in its transactions. Sign-in stays in memory.
func curationSetup(t *testing.T) (*fixture, *store.Store) {
	t.Helper()
	pg := storetest.Postgres(t, "mcpserver")
	f := setup(t, func(c *Config) {
		bucket := c.Bucket.(*memBucket)
		purges := c.Edit.Purge
		c.Store = pg
		c.Edit = &editing.Service{Store: pg, Pub: &publishing.Publisher{Bucket: bucket, Store: pg}, Purge: purges}
		c.Curation = &curation.Service{Store: pg, Purge: purges}
	})
	return f, pg
}

func livePost(t *testing.T, cs *mcp.ClientSession, slug string, tags ...string) {
	t.Helper()
	args := map[string]any{"slug": slug, "revision": 0, "title": "Title of " + slug, "markdown": "Body.\n"}
	if len(tags) > 0 {
		args["tags"] = tags
	}
	p := post(mustCall(t, cs, "save_post", args))
	mustCall(t, cs, "publish_post", map[string]any{"slug": slug, "revision": p["revision"],
		"published_at": time.Now().AddDate(0, 0, -2).Format(time.DateOnly)})
}

func wantRefusal(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any, want string) {
	t.Helper()
	if _, msg := call(t, cs, name, args); !strings.Contains(msg, want) {
		t.Errorf("%s %v: %q, want it to mention %q", name, args, msg, want)
	}
}

func revOf(t *testing.T, cs *mcp.ClientSession, slug string) float64 {
	t.Helper()
	return post(mustCall(t, cs, "get_post", map[string]any{"slug": slug}))["revision"].(float64)
}

func TestCurationToolsAreListed(t *testing.T) {
	f, _ := curationSetup(t)
	cs := f.connect(t)
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, tool := range tools.Tools {
		have[tool.Name] = true
	}
	for _, name := range []string{"list_tags", "save_tag", "merge_tag", "delete_tag", "set_post_tags",
		"list_series", "get_series", "save_series", "delete_series", "set_post_series", "get_start_here", "set_start_here"} {
		if !have[name] {
			t.Errorf("no %s tool", name)
		}
	}
	if text := cs.InitializeResult().Instructions; !strings.Contains(text, "Never put customer names, logos, data, or screenshots of customer projects in a post.") ||
		!strings.Contains(text, "Start here") {
		t.Errorf("instructions lack the curation guide or the customer rule")
	}
}

func TestTagTools(t *testing.T) {
	f, _ := curationSetup(t)
	cs := f.connect(t)
	livePost(t, cs, "a", "concurrency", "legacy")
	livePost(t, cs, "b", "concurrency")

	list := mustCall(t, cs, "list_tags", nil)
	if list["revision"] != 1.0 || len(list["tags"].([]any)) != 0 || len(list["unlisted"].([]any)) != 2 {
		t.Fatalf("list = %v", list)
	}
	wantRefusal(t, cs, "save_tag", map[string]any{"slug": "Bad Slug", "label": "x", "revision": 1}, "lowercase")
	mustCall(t, cs, "save_tag", map[string]any{"slug": "concurrency", "label": "Concurrency", "revision": 1})
	wantRefusal(t, cs, "save_tag", map[string]any{"slug": "realtime", "label": "Real-time", "revision": 1}, "Read it again")
	mustCall(t, cs, "save_tag", map[string]any{"slug": "realtime", "label": "Real-time", "revision": 2})

	// save_post and edit_post keep to the list; a carried tag is fine.
	ra := revOf(t, cs, "a")
	wantRefusal(t, cs, "save_post", map[string]any{"slug": "a", "revision": ra, "tags": []string{"realtime", "brand-new"}}, `"brand-new" not on the tag list`)
	wantRefusal(t, cs, "save_post", map[string]any{"slug": "fresh", "revision": 0, "title": "New", "markdown": "x", "tags": []string{"brand-new"}}, "concurrency, realtime")
	mustCall(t, cs, "save_post", map[string]any{"slug": "a", "revision": ra, "tags": []string{"realtime", "legacy"}})
	ra++
	mustCall(t, cs, "edit_post", map[string]any{"slug": "a", "revision": ra,
		"edits": []map[string]any{{"old_text": "Body", "new_text": "Text"}}}) // keeps "legacy"
	ra++

	// merge_tag moves the posts on a revision.
	rb := revOf(t, cs, "b")
	wantRefusal(t, cs, "merge_tag", map[string]any{"slug": "concurrency", "into": "nope", "revision": 3}, "no tag")
	wantRefusal(t, cs, "merge_tag", map[string]any{"slug": "ghost", "into": "realtime", "revision": 3}, `no tag ghost`)
	merged := mustCall(t, cs, "merge_tag", map[string]any{"slug": "concurrency", "into": "realtime", "revision": 3})
	if merged["revision"] != 4.0 || len(merged["posts"].([]any)) != 1 || revOf(t, cs, "b") != rb+1 {
		t.Errorf("merged = %v", merged)
	}
	if got := post(mustCall(t, cs, "get_post", map[string]any{"slug": "b"})); got["edited_via"] != "mcp" || got["tags"].([]any)[0] != "realtime" {
		t.Errorf("b after merge = %v", got)
	}

	wantRefusal(t, cs, "delete_tag", map[string]any{"slug": "realtime", "revision": 4}, "merge it into another tag")
	mustCall(t, cs, "save_tag", map[string]any{"slug": "spare", "label": "Spare", "revision": 4})
	wantRefusal(t, cs, "delete_tag", map[string]any{"slug": "spare", "revision": 4}, "Read it again")
	mustCall(t, cs, "delete_tag", map[string]any{"slug": "spare", "revision": 5})

	// set_post_tags: all or none.
	rb = revOf(t, cs, "b")
	wantRefusal(t, cs, "set_post_tags", map[string]any{"changes": []map[string]any{
		{"slug": "a", "revision": ra, "tags": []string{}}, {"slug": "b", "revision": rb + 4, "tags": []string{}},
	}}, "b changed since it was loaded")
	if got := post(mustCall(t, cs, "get_post", map[string]any{"slug": "a"})); len(got["tags"].([]any)) != 2 {
		t.Errorf("a refused bulk retag changed a: %v", got["tags"])
	}
	out := mustCall(t, cs, "set_post_tags", map[string]any{"changes": []map[string]any{
		{"slug": "a", "revision": ra, "tags": []string{"realtime"}}, {"slug": "b", "revision": rb, "tags": []string{}},
	}})
	if len(out["posts"].([]any)) != 2 {
		t.Errorf("retagged = %v", out)
	}
}

func TestSeriesTools(t *testing.T) {
	f, _ := curationSetup(t)
	cs := f.connect(t)
	for _, s := range []string{"p1", "p2", "p3"} {
		livePost(t, cs, s)
	}
	mustCall(t, cs, "save_post", map[string]any{"slug": "wip", "revision": 0, "title": "WIP", "markdown": "x"})

	wantRefusal(t, cs, "save_series", map[string]any{"slug": "patches", "revision": 0, "title": "", "posts": []string{}}, "title")
	mustCall(t, cs, "save_series", map[string]any{"slug": "patches", "revision": 0, "title": "Patches", "posts": []string{"p1", "wip", "p2"}})
	wantRefusal(t, cs, "save_series", map[string]any{"slug": "patches", "revision": 0, "title": "Again", "posts": []string{}}, "already exists")
	wantRefusal(t, cs, "save_series", map[string]any{"slug": "other", "revision": 0, "title": "Other", "posts": []string{"p2"}}, "only one series")
	mustCall(t, cs, "save_series", map[string]any{"slug": "other", "revision": 0, "title": "Other", "position": 1, "posts": []string{"p2"}, "move": true})

	got := mustCall(t, cs, "get_series", map[string]any{"slug": "patches"})
	parts := got["parts"].([]any)
	if got["revision"] != 2.0 || len(parts) != 2 || parts[1].(map[string]any)["live"] != false {
		t.Errorf("patches = %v", got)
	}
	wantRefusal(t, cs, "get_series", map[string]any{"slug": "ghost"}, `no series "ghost"`)
	if all := mustCall(t, cs, "list_series", nil)["series"].([]any); len(all) != 2 {
		t.Errorf("list_series = %v", all)
	}
	wantRefusal(t, cs, "save_series", map[string]any{"slug": "patches", "revision": 1, "title": "P", "posts": []string{}}, "Read it again")

	// set_post_series, and the series field on posts.
	wantRefusal(t, cs, "set_post_series", map[string]any{"slug": "p3", "series": "patches", "part": 7, "revision": 2}, "from 1 to 3")
	wantRefusal(t, cs, "set_post_series", map[string]any{"slug": "p3", "series": "patches", "revision": 1}, "Read it again")
	placed := mustCall(t, cs, "set_post_series", map[string]any{"slug": "p3", "series": "patches", "part": 1, "revision": 2})
	if s := placed["series"].(map[string]any); s["part"] != 1.0 || s["of"] != 3.0 || s["revision"] != 3.0 {
		t.Errorf("placed = %v", placed)
	}
	if s := post(mustCall(t, cs, "get_post", map[string]any{"slug": "p1"}))["series"].(map[string]any); s["series"] != "patches" || s["part"] != 2.0 {
		t.Errorf("get_post series = %v", s)
	}
	var withSeries int
	for _, p := range mustCall(t, cs, "list_posts", nil)["posts"].([]any) {
		if _, ok := p.(map[string]any)["series"]; ok {
			withSeries++
		}
	}
	if withSeries != 4 {
		t.Errorf("list_posts: %d posts with a series, want 4", withSeries)
	}
	if out := mustCall(t, cs, "set_post_series", map[string]any{"slug": "p3", "series": "", "revision": 3}); out["series"] != nil {
		t.Errorf("removed = %v", out)
	}

	wantRefusal(t, cs, "delete_series", map[string]any{"slug": "other", "revision": 7}, "Read it again")
	mustCall(t, cs, "delete_series", map[string]any{"slug": "other", "revision": 1})
	wantRefusal(t, cs, "delete_series", map[string]any{"slug": "other", "revision": 1}, "no series")
}

func TestStartHereTools(t *testing.T) {
	f, _ := curationSetup(t)
	cs := f.connect(t)
	for _, s := range []string{"a", "b", "c", "d"} {
		livePost(t, cs, s)
	}
	purges := f.purges.n
	wantRefusal(t, cs, "set_start_here", map[string]any{"revision": 1, "posts": []string{}}, "1 to 6")
	wantRefusal(t, cs, "set_start_here", map[string]any{"revision": 1, "posts": []string{"a", "ghost"}}, "ghost")
	out := mustCall(t, cs, "set_start_here", map[string]any{"revision": 1, "posts": []string{"d", "a", "b", "c"}})
	if out["revision"] != 2.0 || out["warning"] != nil {
		t.Errorf("set = %v", out)
	}
	if f.purges.n != purges+1 {
		t.Errorf("purges = %d, want 1", f.purges.n-purges)
	}
	wantRefusal(t, cs, "set_start_here", map[string]any{"revision": 1, "posts": []string{"a"}}, "Read it again")
	got := mustCall(t, cs, "get_start_here", nil)
	if got["revision"] != 2.0 || len(got["posts"].([]any)) != 4 || got["posts"].([]any)[0].(map[string]any)["slug"] != "d" {
		t.Errorf("get = %v", got)
	}
}
