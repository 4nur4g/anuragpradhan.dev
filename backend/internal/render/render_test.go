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
