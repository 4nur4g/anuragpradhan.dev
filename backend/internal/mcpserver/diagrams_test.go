package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"anuragpradhan.dev/backend/internal/browser"
	"anuragpradhan.dev/backend/internal/drawqueue"
	"anuragpradhan.dev/backend/internal/editing"
	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/publishing"
)

const drawing = `<svg xmlns="http://www.w3.org/2000/svg"><text>A</text></svg>`

// fakeBrowser draws every diagram the post has, except ones containing
// "oops", which don't parse.
type fakeBrowser struct {
	pub   *publishing.Publisher
	body  *string
	loads int
	err   error
}

func (b *fakeBrowser) Content(ctx context.Context, _, _ string) (string, error) {
	b.loads++
	if b.err != nil {
		return "", b.err
	}
	missing, _ := b.pub.MissingDiagrams(ctx, "with-diagrams", []byte(*b.body))
	var results []map[string]string
	for _, src := range missing {
		if strings.Contains(src, "oops") {
			results = append(results, map[string]string{"source": src, "error": "Parse error on line 2"})
		} else {
			results = append(results, map[string]string{"source": src, "light": drawing, "dark": drawing})
		}
	}
	j, _ := json.Marshal(results)
	return `<div id="diagrams-done" data-diagrams="` + base64.StdEncoding.EncodeToString(j) + `"></div>`, nil
}

// withBrowser gives the fixture's saves a queue that draws with b.
func withBrowser(b **fakeBrowser, body *string) func(*editing.Service) {
	return func(e *editing.Service) {
		*b = &fakeBrowser{pub: e.Pub, body: body}
		e.Queue = &drawqueue.Queue{
			Store: e.Store.(drawqueue.Store), Bucket: e.Pub.Bucket.(drawqueue.Bucket), Pub: e.Pub, Purge: e.Purge,
			Draw: &publishing.Drawing{Pub: e.Pub, Browser: *b, SiteURL: "https://site.example", Secret: "s"},
		}
	}
}

func TestSavingDrawsDiagrams(t *testing.T) {
	var body string
	var b *fakeBrowser
	f := setup(t, withBrowser(&b, &body))
	cs := f.connect(t)

	body = "Intro.\n\n```mermaid The flow\nflowchart LR\n  A --> B\n```\n"
	out := mustCall(t, cs, "save_post", map[string]any{"slug": "with-diagrams", "revision": 0, "title": "D", "markdown": body})
	if out["warning"] != nil || b.loads != 1 {
		t.Errorf("drawn diagram: warning %v, %d loads", out["warning"], b.loads)
	}

	// Saving again with the same diagram doesn't load the page.
	body += "\nMore.\n"
	out = mustCall(t, cs, "save_post", map[string]any{"slug": "with-diagrams", "revision": 1, "markdown": body})
	if out["warning"] != nil || b.loads != 1 {
		t.Errorf("nothing new: warning %v, %d loads", out["warning"], b.loads)
	}

	// Publishing purges once for the publish; a diagram drawn after purges again.
	before := f.purges.n
	mustCall(t, cs, "publish_post", map[string]any{"slug": "with-diagrams", "revision": 2})
	body += "\n```mermaid\nflowchart LR\n  C --> D\n```\n\n```mermaid\nflowchart LR\n  oops -->\n```\n"
	out = mustCall(t, cs, "save_post", map[string]any{"slug": "with-diagrams", "revision": 3, "markdown": body})
	w, _ := out["warning"].(string)
	if !strings.Contains(w, "1 diagram not drawn") || !strings.Contains(w, "oops") || !strings.Contains(w, "Parse error on line 2") {
		t.Errorf("a diagram that doesn't parse: warning %q", w)
	}
	if f.purges.n != before+3 {
		t.Errorf("purges = %d, want %d (publish, save, drawing)", f.purges.n-before, 3)
	}

	// The diagram that doesn't parse is on the post until it's fixed.
	d, _ := post(mustCall(t, cs, "get_post", map[string]any{"slug": "with-diagrams"}))["diagrams"].(map[string]any)
	if d["status"] != "errors" || !strings.Contains(fmt.Sprint(d["not_drawn"]), "oops") {
		t.Errorf("get_post diagrams = %v", d)
	}
	listed := mustCall(t, cs, "list_posts", nil)["posts"].([]any)[0].(map[string]any)
	if s, _ := listed["diagrams"].(map[string]any); s["status"] != "errors" {
		t.Errorf("list_posts diagrams = %v", listed["diagrams"])
	}
	body = strings.Replace(body, "oops -->", "E --> F", 1)
	out = mustCall(t, cs, "save_post", map[string]any{"slug": "with-diagrams", "revision": 4, "markdown": body})
	if post(mustCall(t, cs, "get_post", map[string]any{"slug": "with-diagrams"}))["diagrams"] != nil || out["warning"] != nil {
		t.Errorf("after the fix: warning %v", out["warning"])
	}
}

func TestABusyBrowserDoesntFailTheSave(t *testing.T) {
	var body string
	var b *fakeBrowser
	f := setup(t, withBrowser(&b, &body))
	cs := f.connect(t)

	// Rate-limited: the save goes through, and says the diagram is queued.
	b.err = &browser.BusyError{Err: errors.New("cloudflare browser: 429 Too Many Requests: Rate limit exceeded")}
	body = "```mermaid\nflowchart LR\n  A --> B\n```\n"
	out := mustCall(t, cs, "save_post", map[string]any{"slug": "with-diagrams", "revision": 0, "title": "D", "markdown": body})
	if w, _ := out["warning"].(string); !strings.Contains(w, "1 diagram queued") || !strings.Contains(w, "busy") || post(out)["revision"] != 1.0 {
		t.Errorf("busy browser: %v", out)
	}
	d, _ := post(mustCall(t, cs, "get_post", map[string]any{"slug": "with-diagrams"}))["diagrams"].(map[string]any)
	if d["status"] != "drawing" {
		t.Errorf("get_post diagrams = %v", d)
	}

	// A save from the site's editor takes the job over: the editor draws.
	if _, err := f.edit.Save(context.Background(), publishing.Draft{
		Meta: frontmatter.Meta{Slug: "with-diagrams", Title: "D", Status: "draft"}, Body: []byte(body)}, 1, "web"); err != nil {
		t.Fatal(err)
	}
	if post(mustCall(t, cs, "get_post", map[string]any{"slug": "with-diagrams"}))["diagrams"] != nil {
		t.Error("the job outlived a save from the editor")
	}
}

func TestDiagramsWithoutABrowser(t *testing.T) {
	f := setup(t)
	cs := f.connect(t)
	out := mustCall(t, cs, "save_post", map[string]any{"slug": "with-diagrams", "revision": 0, "title": "D",
		"markdown": "```mermaid\nflowchart LR\n  A --> B\n```\n"})
	if w, _ := out["warning"].(string); !strings.Contains(w, "1 diagram without a drawing") || !strings.Contains(w, "editor") {
		t.Errorf("warning = %q", w)
	}
}
