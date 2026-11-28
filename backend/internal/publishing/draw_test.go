package publishing

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDrawTokenMatchesSite(t *testing.T) {
	// frontend/src/lib/print.test.ts pins the same value.
	if got := DrawToken("test-secret", "my-post", 1800000000); got != "my-post.1800000000.d5f5d561ec944d96b9731610c8366ba5" {
		t.Errorf("DrawToken = %s", got)
	}
}

// page is a browser that "draws" by answering with results it was given.
type page struct {
	html string
	err  error
	url  string
}

func (p *page) Content(_ context.Context, u, done string) (string, error) {
	p.url = u
	if done != "#diagrams-done" {
		return "", errors.New("waits for the wrong element: " + done)
	}
	return p.html, p.err
}

func drawnPage(t *testing.T, results []map[string]string) string {
	t.Helper()
	b, err := json.Marshal(results)
	if err != nil {
		t.Fatal(err)
	}
	return `<html><body><p>Drawing</p><div id="diagrams-done" hidden="" data-diagrams="` + base64.StdEncoding.EncodeToString(b) + `"></div></body></html>`
}

func TestDraw(t *testing.T) {
	pub, _, _ := setup()
	ctx := context.Background()
	a, bad, gone, stored := "flowchart LR\n  A --> B\n", "flowchart LR\n  A -->\n", "pie\n  \"x\": 1\n", "graph TD\n  X --> Y\n"
	body := []byte("```mermaid\n" + a + "```\n\n```mermaid\n" + bad + "```\n\n```mermaid\n" + gone + "```\n\n```mermaid\n" + stored + "```\n")
	if err := pub.PutDiagram(ctx, "my-post", stored, svg, svg); err != nil {
		t.Fatal(err)
	}
	p := &page{html: drawnPage(t, []map[string]string{
		{"source": a, "light": svg, "dark": svg},
		{"source": bad, "error": "Parse error on line 2"},
	})}
	now := time.Unix(1800000000, 0)
	d := &Drawing{Pub: pub, Browser: p, SiteURL: "https://site.example", Secret: "test-secret", Now: func() time.Time { return now }}

	got, err := d.Draw(ctx, "my-post", body)
	if err != nil {
		t.Fatal(err)
	}
	if got.Missing != 3 || got.Drawn != 1 || len(got.Failed) != 2 ||
		got.Failed[0] != (DiagramFailure{bad, "Parse error on line 2"}) || got.Failed[1].Source != gone {
		t.Errorf("Draw = %+v", got)
	}
	want := "https://site.example/draw-diagrams?token=" + url.QueryEscape(DrawToken("test-secret", "my-post", now.Add(5*time.Minute).Unix()))
	if p.url != want {
		t.Errorf("loaded %s, want %s", p.url, want)
	}
	if missing, _ := pub.MissingDiagrams(ctx, "my-post", body); len(missing) != 2 {
		t.Errorf("after drawing, missing = %q", missing)
	}

	// Nothing missing: no browser.
	p.url = ""
	if got, err := d.Draw(ctx, "my-post", []byte("```mermaid\n"+a+"```\n")); err != nil || got.Missing != 0 || p.url != "" {
		t.Errorf("nothing to draw: %+v, %v, loaded %q", got, err, p.url)
	}
}

func TestDrawFails(t *testing.T) {
	pub, _, _ := setup()
	body := []byte("```mermaid\nflowchart LR\n  A --> B\n```\n")
	for name, p := range map[string]*page{
		"browser":      {err: errors.New("rate limited")},
		"never done":   {html: "<html><body><p>Drawing</p></body></html>"},
		"bad base64":   {html: `<div id="diagrams-done" data-diagrams="!!!"></div>`},
		"bad json":     {html: `<div id="diagrams-done" data-diagrams="` + base64.StdEncoding.EncodeToString([]byte("{")) + `"></div>`},
		"unsafe image": {html: drawnPage(t, []map[string]string{{"source": "flowchart LR\n  A --> B\n", "light": "<svg><script/></svg>", "dark": svg}})},
	} {
		d := &Drawing{Pub: pub, Browser: p, SiteURL: "https://site.example", Secret: "s"}
		got, err := d.Draw(context.Background(), "my-post", body)
		if name == "unsafe image" {
			if err != nil || got.Drawn != 0 || len(got.Failed) != 1 || !strings.Contains(got.Failed[0].Error, "light drawing") {
				t.Errorf("%s: %+v, %v", name, got, err)
			}
			continue
		}
		if err == nil || got.Missing != 1 {
			t.Errorf("%s: %+v, %v; want an error", name, got, err)
		}
	}
}

func TestFailureBrief(t *testing.T) {
	for src, want := range map[string]string{
		"flowchart LR\n  A --> B\n":     "flowchart LR; A --> B",
		"\n\nsequenceDiagram\n":         "sequenceDiagram",
		strings.Repeat("ab", 40) + "\n": strings.Repeat("ab", 29) + "a…",
	} {
		if got := (DiagramFailure{Source: src}).Brief(); got != want {
			t.Errorf("Brief(%q) = %q, want %q", src, got, want)
		}
	}
}
