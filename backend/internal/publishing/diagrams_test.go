package publishing

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"anuragpradhan.dev/backend/internal/render"
)

const svg = `<svg xmlns="http://www.w3.org/2000/svg"><text x="1.123456">hi</text></svg>`

func TestDiagramsMissingThenPut(t *testing.T) {
	pub, b, _ := setup()
	ctx := context.Background()
	a, c := "flowchart LR\n  A --> B\n", "sequenceDiagram\n  A->>B: hi\n"
	body := []byte("```mermaid\n" + a + "```\n\ntext\n\n```mermaid\n" + c + "```\n")

	missing, err := pub.MissingDiagrams(ctx, "my-post", body)
	if err != nil || !reflect.DeepEqual(missing, []string{a, c}) {
		t.Fatalf("MissingDiagrams = %q, %v", missing, err)
	}
	if err := pub.PutDiagram(ctx, "my-post", a, svg, svg); err != nil {
		t.Fatal(err)
	}
	if missing, _ = pub.MissingDiagrams(ctx, "my-post", body); !reflect.DeepEqual(missing, []string{c}) {
		t.Errorf("after one put, missing = %q", missing)
	}

	var d render.Diagram
	if err := json.Unmarshal(b.objects[render.DiagramKey("my-post", a)], &d); err != nil {
		t.Fatal(err)
	}
	// Stored as cleaned, not as sent.
	if !strings.Contains(d.Light, `x="1.123"`) || d.Light != d.Dark {
		t.Errorf("stored %+v", d)
	}

	if none, _ := pub.MissingDiagrams(ctx, "my-post", []byte("no diagrams")); none == nil || len(none) != 0 {
		t.Errorf("no diagrams: %#v, want an empty list", none)
	}
}

func TestPutDiagramRejects(t *testing.T) {
	pub, b, _ := setup()
	ctx := context.Background()
	for name, c := range map[string]struct{ slug, source, light, dark string }{
		"bad slug":       {"Bad Slug", "graph LR", svg, svg},
		"empty source":   {"p", "  \n", svg, svg},
		"huge source":    {"p", strings.Repeat("x", MaxDiagramSource+1), svg, svg},
		"script (light)": {"p", "graph LR", `<svg><script>alert(1)</script></svg>`, svg},
		"handler (dark)": {"p", "graph LR", svg, `<svg onload="alert(1)"></svg>`},
	} {
		var invalid *InvalidError
		if err := pub.PutDiagram(ctx, c.slug, c.source, c.light, c.dark); !errors.As(err, &invalid) {
			t.Errorf("%s: %v, want InvalidError", name, err)
		}
	}
	if len(b.objects) != 0 {
		t.Errorf("stored something: %v", b.objects)
	}
}

func TestUploadExcalidraw(t *testing.T) {
	pub, b, _ := setup()
	ctx := context.Background()
	drawing := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><!-- svg-source:excalidraw --><rect/></svg>`)
	plain := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20"><rect/></svg>`)
	for file, c := range map[string]struct {
		data       []byte
		want       string
		excalidraw bool
	}{
		"Stage Graph.excalidraw.svg": {plain, "stage-graph.excalidraw.", true},   // named as one
		"stage-graph.svg":            {drawing, "stage-graph.excalidraw.", true}, // exported as one
		"logo.svg":                   {plain, "logo.", false},
		"photo.excalidraw.png":       {pngBytes(t, 2, 2), "photo-excalidraw.", false},
	} {
		ref, err := pub.UploadImage(ctx, "my-post", file, c.data)
		if err != nil {
			t.Errorf("%s: %v", file, err)
			continue
		}
		name, _, _ := strings.Cut(ref, "?")
		if !strings.HasPrefix(name, c.want) || strings.Count(name, ".") != strings.Count(c.want, ".")+1 {
			t.Errorf("%s → %q, want %s<hash>.<ext>", file, ref, c.want)
		}
		if _, ok := b.objects["images/my-post/"+name]; !ok {
			t.Errorf("%s: not stored under its name", file)
		}
		if render.IsExcalidraw(name) != c.excalidraw {
			t.Errorf("%s: renderer disagrees about %q", file, name)
		}
		if back, ok := UnhashedName(name); !ok || strings.HasSuffix(back, ".excalidraw.svg") != c.excalidraw {
			t.Errorf("%s: UnhashedName(%q) = %q", file, name, back)
		}
	}
}
