package render

import (
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const flow = "flowchart LR\n  A --> B\n"

func TestMermaidBlocks(t *testing.T) {
	src := []byte("```mermaid\n" + flow + "```\n\n" +
		"- in a list:\n\n  ```mermaid Caption here\n  sequenceDiagram\n    A->>B: hi\n  ```\n\n" +
		"```mermaid\n" + flow + "```\n\n" + // the same diagram again
		"```go\nfunc main() {}\n```\n\n    indented code\n")
	got := MermaidBlocks(src)
	want := []string{flow, "sequenceDiagram\n  A->>B: hi\n"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MermaidBlocks = %q, want %q", got, want)
	}
}

func TestDiagramKey(t *testing.T) {
	k := DiagramKey("my-post", flow)
	if !strings.HasPrefix(k, "diagrams/my-post/") || !strings.HasSuffix(k, ".json") || len(k) != len("diagrams/my-post/")+16+5 {
		t.Errorf("DiagramKey = %q", k)
	}
	if DiagramKey("my-post", flow) != k {
		t.Error("DiagramKey isn't stable")
	}
	if DiagramKey("my-post", flow+" ") == k || DiagramKey("other", flow) == k {
		t.Error("different sources or posts share a key")
	}
}

func TestDiagramPlaced(t *testing.T) {
	light := `<svg xmlns="http://www.w3.org/2000/svg" id="d1-l"><text>light</text></svg>`
	dark := `<svg xmlns="http://www.w3.org/2000/svg" id="d1-d"><text>dark</text></svg>`
	src := []byte("```mermaid How a *patch* is applied\n" + flow + "```\n\n```mermaid\nflowchart TD\n  X --> Y\n```\n")
	html, err := New("").HTMLWithDiagrams("p", src, map[string]Diagram{flow: {Light: light, Dark: dark}})
	if err != nil {
		t.Fatal(err)
	}
	want := `<figure class="diagram"><div class="diagram-scroll"><div class="diagram-light">` + light +
		`</div><div class="diagram-dark">` + dark + `</div></div><figcaption>How a *patch* is applied</figcaption></figure>`
	if !strings.Contains(html, want) {
		t.Errorf("drawn diagram not placed:\n%s", html)
	}
	// The second has no drawing: it stays code, for the editor to draw.
	if !strings.Contains(html, `<div class="code-block" data-lang="mermaid">`) || !strings.Contains(html, "X --&gt; Y") {
		t.Errorf("undrawn diagram isn't a code block:\n%s", html)
	}
}

func TestDiagramWidth(t *testing.T) {
	d := Diagram{Light: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="4 4 791.05 239.2"></svg>`, Dark: "<svg></svg>"}
	html, err := New("").HTMLWithDiagrams("p", []byte("```mermaid\n"+flow+"```\n"), map[string]Diagram{flow: d})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `<div class="diagram-scroll" style="--diagram-width:792px">`) {
		t.Errorf("no width on the frame:\n%s", html)
	}
	if drawingWidth(`<svg id="x"></svg>`) != 0 || drawingWidth(`<svg viewBox="0 0 -5 3"></svg>`) != 0 {
		t.Error("a width from no viewBox")
	}
}

func TestDiagramWithoutDrawingsIsCode(t *testing.T) {
	html, err := New("").HTML("p", []byte("```mermaid Caption\n"+flow+"```\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<figure") || !strings.Contains(html, `data-lang="mermaid"`) {
		t.Errorf("want a plain code block:\n%s", html)
	}
}

func TestDiagramInList(t *testing.T) {
	d := Diagram{Light: "<svg></svg>", Dark: "<svg></svg>"}
	html, err := New("").HTMLWithDiagrams("p", []byte("- step:\n\n  ```mermaid\n  flowchart LR\n    A --> B\n  ```\n"), map[string]Diagram{flow: d})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `<li>`) || !strings.Contains(html, `<figure class="diagram">`) {
		t.Errorf("diagram in a list not placed:\n%s", html)
	}
}

func TestCleanSVGKeepsMermaidOutput(t *testing.T) {
	for _, name := range []string{"flow", "seq", "state"} {
		raw, err := os.ReadFile("testdata/mermaid-" + name + ".svg")
		if err != nil {
			t.Fatal(err)
		}
		out, err := CleanSVG(string(raw))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !strings.HasPrefix(out, `<svg xmlns="http://www.w3.org/2000/svg"`) || !strings.Contains(out, "<style>") {
			t.Errorf("%s: lost its root or styles: %.200s", name, out)
		}
		if name == "flow" && len(out) > len(raw)*2/3 {
			t.Errorf("%s: coordinates not rounded (%d → %d bytes)", name, len(raw), len(out))
		}
		// Browsers stop drawing a path at a number like "71.".
		for _, d := range regexp.MustCompile(` d="([^"]*)"`).FindAllStringSubmatch(out, -1) {
			if bad := regexp.MustCompile(`\d\.(?:[^\d]|$)`).FindString(d[1]); bad != "" {
				t.Errorf("%s: path has a number ending in a point (%q)", name, bad)
				break
			}
		}
		// Cleaning is stable: what's stored passes again unchanged.
		if again, err := CleanSVG(out); err != nil || again != out {
			t.Errorf("%s: cleaning twice changed it (%v)", name, err)
		}
	}
	// A label's markup stays text.
	raw, _ := os.ReadFile("testdata/mermaid-seq.svg")
	out, _ := CleanSVG(string(raw))
	if !strings.Contains(out, "&lt;b&gt;bold&lt;/b&gt; &amp; ") {
		t.Errorf("label text not escaped as text")
	}
}

func TestCleanSVGRejects(t *testing.T) {
	for name, svg := range map[string]string{
		"script":           `<svg><script>alert(1)</script></svg>`,
		"foreignObject":    `<svg><foreignObject><div>x</div></foreignObject></svg>`,
		"html breakout":    `<svg><p>x</p></svg>`,
		"image":            `<svg><image href="https://evil.example/x.png"/></svg>`,
		"animate":          `<svg><a><animate attributeName="href" to="javascript:alert(1)"/></a></svg>`,
		"event handler":    `<svg onload="alert(1)"></svg>`,
		"mixed-case event": `<svg><rect OnClick="alert(1)"/></svg>`,
		"javascript href":  `<svg><a href="javascript:alert(1)"><text>x</text></a></svg>`,
		"xlink js href":    `<svg xmlns:xlink="http://www.w3.org/1999/xlink"><a xlink:href="javascript:alert(1)"/></svg>`,
		"bare xlink js":    `<svg><a xlink:href="javascript:alert(1)"/></svg>`,
		"external use":     `<svg><use href="https://evil.example/s.svg#x"/></svg>`,
		"css import":       `<svg><style>@import url(https://evil.example/x.css);</style></svg>`,
		"css url":          `<svg><style>.a{background:url("https://evil.example/x")}</style></svg>`,
		"css escape":       `<svg><style>.a{background:\75rl(x)}</style></svg>`,
		"style attr url":   `<svg><rect style="fill:url(https://evil.example/x)"/></svg>`,
		"html namespace":   `<svg><x:div xmlns:x="http://www.w3.org/1999/xhtml"/></svg>`,
		"element in title": `<svg><title><style>body{display:none}</style></title></svg>`,
		"element in desc":  `<svg><desc><a href="#x">x</a></desc></svg>`,
		"not svg":          `<div></div>`,
		"two roots":        `<svg></svg><svg></svg>`,
		"text outside":     `hello<svg></svg>`,
		"malformed":        `<svg><g></svg>`,
		"empty":            ``,
		"too big":          `<svg>` + strings.Repeat(" ", MaxSVGBytes) + `</svg>`,
	} {
		if out, err := CleanSVG(svg); err == nil {
			t.Errorf("%s: accepted as %q", name, out)
		}
	}
}

func TestCleanSVGRewrites(t *testing.T) {
	in := `<?xml version="1.0"?><!-- note --><svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" id="d1" viewBox="0 0 10.123456 20">` +
		`<defs><marker id="m"><path d="M0,0 L1.98765,2"/></marker></defs>` +
		`<path marker-end="url(#m)" d="M0 0"/><use xlink:href="#m"/>` +
		`<a href="https://example.com/?a=1&amp;b=2"><text x="1.5">a &lt; b &nbsp;"q"</text></a></svg>`
	out, err := CleanSVG(in)
	if err != nil {
		t.Fatal(err)
	}
	want := `<svg xmlns="http://www.w3.org/2000/svg" id="d1" viewBox="0 0 10.123 20">` +
		`<defs><marker id="m"><path d="M0,0 L1.988,2"></path></marker></defs>` +
		`<path marker-end="url(#m)" d="M0 0"></path><use xlink:href="#m"></use>` +
		`<a href="https://example.com/?a=1&amp;b=2"><text x="1.5">a &lt; b ` + " " + `"q"</text></a></svg>`
	if out != want {
		t.Errorf("CleanSVG =\n%s\nwant\n%s", out, want)
	}
}

func TestRoundNumbers(t *testing.T) {
	for in, want := range map[string]string{
		"M12.2600001.2564 .0001.5":   "M12.26.256 .0.5",
		"10.123456 20 1.5 3.141":     "10.123 20 1.5 3.141",
		"5.9999.5":                   "6.0.5",
		"C-70.9998 4.46,-71.00004 1": "C-71 4.46,-71 1",
		"-0.0004,7.10049":            "-0,7.1",
		"1.0000001e-5":               "1e-5",
	} {
		if got := roundNumbers(in); got != want {
			t.Errorf("roundNumbers(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOnlyGeometryIsRounded(t *testing.T) {
	in := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10.123456 20" style="max-width: 772.046875px;" aria-label="v1.23456">` +
		`<g transform="translate(1.23456, 2)"><path transform="scale(0.00049)" d="M0.12345 1"></path></g>` +
		`<text data-id="n1.23456" x="1.98765">pi is 3.14159</text></svg>`
	want := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10.123 20" style="max-width: 772.046875px;" aria-label="v1.23456">` +
		`<g transform="translate(1.235, 2)"><path transform="scale(0.00049)" d="M0.123 1"></path></g>` +
		`<text data-id="n1.23456" x="1.988">pi is 3.14159</text></svg>`
	if out, err := CleanSVG(in); err != nil || out != want {
		t.Errorf("CleanSVG = %v\n%s\nwant\n%s", err, out, want)
	}
}
