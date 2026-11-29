package mcpserver

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"anuragpradhan.dev/backend/internal/editing"
	"anuragpradhan.dev/backend/internal/publishing"
)

var tinyPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")

// sketchPage answers the drawing page with an Excalidraw SVG, or with the
// error Excalidraw would give when there's a "broken" element.
type sketchPage struct{ pub *publishing.Publisher }

func (p *sketchPage) Content(ctx context.Context, u, _ string) (string, error) {
	res := map[string]string{
		"svg": `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 300 120" width="300" height="120"><!-- svg-source:excalidraw --><rect/></svg>`,
		"png": base64.StdEncoding.EncodeToString(tinyPNG),
	}
	tok := strings.Split(strings.SplitN(u, "token=", 2)[1], ".")
	if scene, _ := p.pub.ExcalidrawScene(ctx, tok[0], tok[1], tok[2]); strings.Contains(string(scene), "broken") {
		res = map[string]string{"error": "Cannot read properties of undefined (reading 'x')"}
	}
	j, _ := json.Marshal(res)
	return `<div id="excalidraw-done" data-result="` + base64.StdEncoding.EncodeToString(j) + `"></div>`, nil
}

func TestExcalidrawTools(t *testing.T) {
	var pub *publishing.Publisher
	f := setup(t,
		func(e *editing.Service) { pub = e.Pub },
		func(c *Config) {
			c.Sketch = &publishing.Drawing{Pub: pub, Browser: &sketchPage{pub: pub}, SiteURL: "https://site.example", Secret: "s"}
		},
	)
	cs := f.connect(t)

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	for _, tool := range tools.Tools {
		if tool.Name == "draw_excalidraw" {
			b, _ := json.Marshal(tool.InputSchema)
			json.Unmarshal(b, &schema)
		}
	}
	el := schema["properties"].(map[string]any)["elements"].(map[string]any)
	if !strings.Contains(fmtJSON(el["type"]), "array") || !strings.Contains(fmtJSON(el["items"]), "object") {
		t.Errorf("elements schema = %v, want an array", el)
	}

	if _, msg := call(t, cs, "draw_excalidraw", map[string]any{"slug": "nope", "name": "x", "elements": []any{map[string]any{"type": "text"}}}); !strings.Contains(msg, "save it first") {
		t.Errorf("no such post: %q", msg)
	}
	mustCall(t, cs, "save_post", map[string]any{"slug": "sketchy", "revision": 0, "title": "S", "markdown": "x"})

	elements := []any{map[string]any{"type": "rectangle", "id": "a", "x": 0, "y": 0, "width": 180, "height": 80, "label": map[string]any{"text": "API"}}}
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "draw_excalidraw", Arguments: map[string]any{"slug": "sketchy", "name": "site-map", "elements": elements}})
	if err != nil || res.IsError {
		t.Fatalf("draw: %v %+v", err, res)
	}
	var out struct{ Ref, Markdown string }
	b, _ := json.Marshal(res.StructuredContent)
	json.Unmarshal(b, &out)
	if !strings.HasPrefix(out.Ref, "site-map.excalidraw.") || !strings.Contains(out.Markdown, "]("+out.Ref+")") {
		t.Errorf("out = %+v", out)
	}
	var sawImage, sawText bool
	for _, c := range res.Content {
		switch c := c.(type) {
		case *mcp.ImageContent:
			sawImage = c.MIMEType == "image/png" && len(c.Data) == len(tinyPNG)
		case *mcp.TextContent:
			sawText = strings.Contains(c.Text, out.Ref)
		}
	}
	if !sawImage || !sawText {
		t.Errorf("content = %+v, want the snippet and the picture", res.Content)
	}

	got := mustCall(t, cs, "get_excalidraw", map[string]any{"slug": "sketchy", "name": "site-map"})
	if got["ref"] != out.Ref || !strings.Contains(fmtJSON(got["elements"]), `"label":{"text":"API"}`) {
		t.Errorf("get_excalidraw = %v", got)
	}

	// Excalidraw refusing the elements comes back to Claude as its error.
	if _, msg := call(t, cs, "draw_excalidraw", map[string]any{"slug": "sketchy", "name": "site-map", "elements": []any{map[string]any{"type": "arrow", "id": "broken"}}}); !strings.Contains(msg, "Cannot read properties") {
		t.Errorf("excalidraw error: %q", msg)
	}
	if _, msg := call(t, cs, "get_excalidraw", map[string]any{"slug": "sketchy", "name": "other"}); !strings.Contains(msg, "no drawing named") {
		t.Errorf("missing drawing: %q", msg)
	}
}

func TestNoExcalidrawWithoutABrowser(t *testing.T) {
	f := setup(t)
	tools, _ := f.connect(t).ListTools(context.Background(), nil)
	for _, tool := range tools.Tools {
		if strings.Contains(tool.Name, "excalidraw") {
			t.Errorf("%s offered with no browser to draw", tool.Name)
		}
	}
}

func fmtJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
