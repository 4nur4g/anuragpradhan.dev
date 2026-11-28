package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"anuragpradhan.dev/backend/internal/editing"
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

func TestSavingDrawsDiagrams(t *testing.T) {
	var body string
	var b *fakeBrowser
	f := setup(t, func(e *editing.Service) {
		b = &fakeBrowser{pub: e.Pub, body: &body}
		e.Draw = &publishing.Drawing{Pub: e.Pub, Browser: b, SiteURL: "https://site.example", Secret: "s"}
	})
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

	// The browser failing doesn't fail the save.
	b.err = errors.New("cloudflare browser: 429 Too Many Requests: Rate limit exceeded")
	body += "\n```mermaid\nflowchart LR\n  E --> F\n```\n"
	out = mustCall(t, cs, "save_post", map[string]any{"slug": "with-diagrams", "revision": 4, "markdown": body})
	if w, _ := out["warning"].(string); !strings.Contains(w, "2 diagrams not drawn") || !strings.Contains(w, "Rate limit") || post(out)["revision"] != 5.0 {
		t.Errorf("browser down: %v", out)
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
