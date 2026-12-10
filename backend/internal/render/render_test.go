package render

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestHTMLBasics(t *testing.T) {
	r := New("https://cdn.example.com/")
	html, err := r.HTML("my-post", []byte("## Section\n\nSome *emphasis* and `code`.\n\n| a | b |\n|---|---|\n| 1 | 2 |\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<h2 id="section">`, "<em>emphasis</em>", "<code>code</code>", `<div class="table-wrap"><table>`, "</table></div>"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
}

func TestRawHTMLIsOmitted(t *testing.T) {
	html, err := New("").HTML("p", []byte("hi <script>alert(1)</script>\n\n<div onclick=x>block</div>\n\n[x](javascript:alert(1))\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script", "onclick", "javascript:"} {
		if strings.Contains(html, bad) {
			t.Errorf("unsafe %q leaked into:\n%s", bad, html)
		}
	}
}

func TestImageRewrite(t *testing.T) {
	r := New("https://cdn.example.com")
	src := "![local](./img/diagram.png)\n\n![remote](https://other.example.com/a.png)\n"
	html, err := r.HTML("my-post", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `src="https://cdn.example.com/images/my-post/diagram.png"`) {
		t.Errorf("local image not rewritten:\n%s", html)
	}
	if !strings.Contains(html, `src="https://other.example.com/a.png"`) {
		t.Errorf("remote image changed:\n%s", html)
	}
	if !strings.Contains(html, `loading="lazy"`) {
		t.Errorf("missing lazy loading:\n%s", html)
	}
}

func TestLocalImagesMatchesRewrite(t *testing.T) {
	src := []byte("![a](a.png) ![b](./sub/b.jpg) ![a again](a.png) ![r](https://x.dev/r.png) ![abs](/abs.png)")
	got := LocalImages(src)
	want := []string{"a.png", "./sub/b.jpg"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("LocalImages = %v, want %v", got, want)
	}
	// The publisher uploads to ImageKey; the renderer must link to the same key.
	if k := ImageKey("p", "./sub/b.jpg"); k != "images/p/b.jpg" {
		t.Errorf("ImageKey = %q", k)
	}
}

func TestCodeHighlighting(t *testing.T) {
	html, err := New("").HTML("p", []byte("```go\nfunc main() {}\n```\n\n```\nplain text\n```\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `class="chroma"`) {
		t.Errorf("no chroma wrapper:\n%s", html)
	}
	if !strings.Contains(html, `<span class="kd">func</span>`) {
		t.Errorf("go keyword not highlighted:\n%s", html)
	}
	if strings.Contains(html, "style=") {
		t.Errorf("inline styles emitted; want classes only:\n%s", html)
	}
	if !strings.Contains(html, "plain text") {
		t.Errorf("unlabelled block lost:\n%s", html)
	}
	for _, want := range []string{
		`<div class="code-block" data-lang="go"><div class="code-head"><span class="code-lang">go</span></div><pre class="chroma"><code>`,
		`data-lang="text"`, // a block with no language is labelled plainly
		"</code></pre></div>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
}

func TestCodeLanguageIsEscaped(t *testing.T) {
	html, err := New("").HTML("p", []byte("```\"><x\nhi\n```\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<x") {
		t.Errorf("language label not escaped:\n%s", html)
	}
}

func TestImageDimensions(t *testing.T) {
	html, err := New("https://cdn.example.com").HTML("my-post", []byte("![a](d.3f2a9c1d.png?w=680&h=220)\n\n![b](e.png?w=0&h=x)\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`src="https://cdn.example.com/images/my-post/d.3f2a9c1d.png"`,
		`width="680"`, `height="220"`,
		`src="https://cdn.example.com/images/my-post/e.png"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "?w=") || strings.Contains(html, `width="0"`) {
		t.Errorf("size hint leaked or invalid size used:\n%s", html)
	}
}

func TestFigureFromTitle(t *testing.T) {
	html, err := New("").HTML("p", []byte("![alt](a.png \"How <it> \\\"flows\\\" &amp; more\")\n\ntext ![alt](b.png \"t\") more\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`<figure><img src="/images/p/a.png" alt="alt"`, "<figcaption>How &lt;it&gt; &quot;flows&quot; &amp; more</figcaption></figure>", `<p>text <img src="/images/p/b.png"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, "<p><figure>") || strings.Contains(html, `title="How`) {
		t.Errorf("figure nested in <p>, or caption duplicated as a title:\n%s", html)
	}
}

func TestHeadingAnchors(t *testing.T) {
	html, err := New("").HTML("p", []byte("## Code\n\n### Sub part\n\n#### Deep\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<h2 id="code">Code<a class="anchor" href="#code" aria-label="Link to this section">#</a></h2>`,
		`href="#sub-part"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, `href="#deep"`) {
		t.Errorf("only h2 and h3 get anchors:\n%s", html)
	}
}

func TestHeadingsShiftToH2(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		html      []string
		headings  []Heading
	}{
		{
			// Every live post is written like this.
			name: "h3 only",
			src:  "Intro.\n\n### First part\n\nText.\n\n### Why it's `hard`\n",
			html: []string{
				`<h2 id="first-part">First part<a class="anchor" href="#first-part" aria-label="Link to this section">#</a></h2>`,
				`<h2 id="why-its-hard">Why it&rsquo;s <code>hard</code><a class="anchor" href="#why-its-hard"`,
			},
			headings: []Heading{{2, "first-part", "First part"}, {2, "why-its-hard", "Why it’s hard"}},
		},
		{
			name:     "h2 and h3 stay put",
			src:      "## Setup\n\n### Step one\n\n## Results\n",
			html:     []string{`<h2 id="setup">`, `<h3 id="step-one">Step one<a class="anchor"`, `<h2 id="results">`},
			headings: []Heading{{2, "setup", "Setup"}, {3, "step-one", "Step one"}, {2, "results", "Results"}},
		},
		{
			name:     "h4 under h3 becomes h3",
			src:      "### Outer\n\n#### Inner\n\n##### Deeper\n",
			html:     []string{`<h2 id="outer">`, `<h3 id="inner">Inner<a class="anchor" href="#inner"`, `<h4 id="deeper">Deeper</h4>`},
			headings: []Heading{{2, "outer", "Outer"}, {3, "inner", "Inner"}},
		},
		{
			name:     "an h1 moves down",
			src:      "# Top\n\n## Below\n",
			html:     []string{`<h2 id="top">`, `<h3 id="below">`},
			headings: []Heading{{2, "top", "Top"}, {3, "below", "Below"}},
		},
		{
			name:     "no headings",
			src:      "Just a paragraph.\n",
			html:     []string{"<p>Just a paragraph.</p>"},
			headings: []Heading{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := New("").Render("p", []byte(tc.src), nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.html {
				if !strings.Contains(d.HTML, want) {
					t.Errorf("missing %q in:\n%s", want, d.HTML)
				}
			}
			if !reflect.DeepEqual(d.Headings, tc.headings) {
				t.Errorf("headings = %#v, want %#v", d.Headings, tc.headings)
			}
		})
	}
}

func TestRenderCountsWords(t *testing.T) {
	d, err := New("").Render("p", []byte("### One two\n\nthree four five\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Words != 6 { // "###" counts, as it does for reading time
		t.Errorf("words = %d, want 6", d.Words)
	}
}

func TestWriteThemeCSS(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteThemeCSS(&buf, "github-dark", ".dark"); err != nil {
		t.Fatal(err)
	}
	css := buf.String()
	if !strings.Contains(css, ".dark .chroma .kd") {
		t.Errorf("selectors not scoped:\n%s", css)
	}
	for _, line := range strings.Split(css, "\n") {
		if (strings.HasPrefix(line, ".dark .chroma {") || strings.HasPrefix(line, ".dark .bg ")) &&
			strings.Contains(line, "background-color") {
			t.Errorf("block background should be stripped: %s", line)
		}
	}
	if strings.Contains(css, ".err") {
		t.Errorf("lexer-error highlighting should be dropped:\n%s", css)
	}
	if !strings.Contains(css, ".dark .chroma .gi") || !strings.Contains(css, "#0f5323") {
		t.Errorf("diff insert background should be kept:\n%s", css)
	}
}

func TestExcalidrawImages(t *testing.T) {
	html, err := New("https://cdn.example.com").HTML("p", []byte(
		"![a](flow.excalidraw.1a2b3c4d.svg?w=400&h=200)\n\n![b](flow.excalidraw.svg)\n\n![c](plain.1a2b3c4d.svg)\n\n![d](photo.excalidraw.png)\n\n![e](https://x.dev/r.excalidraw.svg)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(html, `class="excalidraw"`); n != 2 {
		t.Errorf("%d images marked as Excalidraw drawings, want 2:\n%s", n, html)
	}
	if !strings.Contains(html, `src="https://cdn.example.com/images/p/flow.excalidraw.1a2b3c4d.svg"`) {
		t.Errorf("drawing's path changed:\n%s", html)
	}
}
