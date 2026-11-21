package render

import (
	"strings"
	"testing"
)

func TestEmbedProviders(t *testing.T) {
	for _, tc := range []struct{ dest, src, aspect string }{
		{"https://watchclueso.com/embed/f3rdkp0u0zykww7s", "https://watchclueso.com/embed/f3rdkp0u0zykww7s", "16x9"},
		{"https://www.watchclueso.com/embed/f3rdkp0u0zykww7s", "https://watchclueso.com/embed/f3rdkp0u0zykww7s", "16x9"},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", "16x9"},
		{"https://youtube.com/watch?v=dQw4w9WgXcQ&t=90s&list=x", "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", "16x9"},
		{"https://m.youtube.com/watch?v=dQw4w9WgXcQ", "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", "16x9"},
		{"https://youtu.be/dQw4w9WgXcQ?si=abc", "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", "16x9"},
		{"https://www.youtube.com/embed/dQw4w9WgXcQ", "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", "16x9"},
		{"https://www.youtube.com/shorts/dQw4w9WgXcQ", "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", "9x16"},
		{"https://vimeo.com/123456789", "https://player.vimeo.com/video/123456789", "16x9"},
		{"https://player.vimeo.com/video/123456789", "https://player.vimeo.com/video/123456789", "16x9"},
		{"https://WWW.YouTube.com/watch?v=dQw4w9WgXcQ", "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ", "16x9"},
	} {
		html, err := New("").HTML("p", []byte("![A demo]("+tc.dest+")\n"))
		if err != nil {
			t.Fatal(err)
		}
		want := `<figure class="embed embed-` + tc.aspect + `"><iframe src="` + tc.src + `" title="A demo" loading="lazy"`
		if !strings.Contains(html, want) {
			t.Errorf("%s:\nwant %s\ngot  %s", tc.dest, want, html)
		}
		if strings.Contains(html, "<img") || strings.Contains(html, "<p>") {
			t.Errorf("%s: image or paragraph left behind:\n%s", tc.dest, html)
		}
	}
}

// Anything that isn't exactly a supported video stays what it was.
func TestEmbedRejects(t *testing.T) {
	for _, dest := range []string{
		"http://watchclueso.com/embed/f3rdkp0u0zykww7s",           // not https
		"https://watchclueso.com.evil.dev/embed/f3rdkp0u0zykww7s", // lookalike host
		"https://evil.dev/watchclueso.com/embed/f3rdkp0u0zykww7s", // host in the path
		"https://user@watchclueso.com/embed/f3rdkp0u0zykww7s",     // credentials
		"https://watchclueso.com:8443/embed/f3rdkp0u0zykww7s",     // port
		"https://watchclueso.com/share/f3rdkp0u0zykww7s",          // not an embed URL
		"https://watchclueso.com/embed/f3rdkp0u0zykww7s/extra",    // extra segment
		"https://watchclueso.com/embed/abc",                       // ID too short
		"https://www.youtube.com/watch?v=dQw4w9WgXc%22%3E",        // ID with markup
		"https://www.youtube.com/watch?v=dQw4w9WgXcQQ",            // ID too long
		"https://www.youtube.com/watch",                           // no ID
		"https://vimeo.com/channels/staffpicks",                   // not a video
		"https://vimeo.com/123456789/abcdef1234",                  // unlisted: not yet
		"https://example.com/video.mp4",                           // other site
	} {
		if _, ok := embedFor(dest); ok {
			t.Errorf("embedFor(%q) accepted it", dest)
		}
		html, err := New("").HTML("p", []byte("![x]("+dest+")\n"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(html, "<iframe") {
			t.Errorf("%s became a player:\n%s", dest, html)
		}
	}
}

func TestEmbedNeedsImageSyntax(t *testing.T) {
	src := "https://youtu.be/dQw4w9WgXcQ\n\n" +
		"<https://youtu.be/dQw4w9WgXcQ>\n\n" +
		"[watch](https://youtu.be/dQw4w9WgXcQ)\n\n" +
		"See https://youtu.be/dQw4w9WgXcQ for more.\n"
	html, err := New("").HTML("p", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<iframe") {
		t.Errorf("a plain link became a player:\n%s", html)
	}
	if n := strings.Count(html, `<a href="https://youtu.be/dQw4w9WgXcQ"`); n != 4 {
		t.Errorf("want 4 links, got %d:\n%s", n, html)
	}
}

func TestEmbedCaptionAndTitle(t *testing.T) {
	html, err := New("").HTML("p", []byte(`![It's *the* "demo" & more](https://vimeo.com/123456789 "Cap \"q\" & <b>")`+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`title="It&rsquo;s the &ldquo;demo&rdquo; &amp; more"`,
		`<figcaption>Cap &quot;q&quot; &amp; &lt;b&gt;</figcaption></figure>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Contains(html, `\`) || strings.Contains(html, "<em>") {
		t.Errorf("escapes or markup leaked:\n%s", html)
	}
}

func TestEmbedTitleFallback(t *testing.T) {
	html, err := New("").HTML("p", []byte("![](https://vimeo.com/123456789 \"Cap\")\n\n![](https://youtu.be/dQw4w9WgXcQ)\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`title="Cap"`, `title="YouTube video"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q in:\n%s", want, html)
		}
	}
	if strings.Count(html, "<figcaption>") != 1 {
		t.Errorf("want one caption:\n%s", html)
	}
}

func TestEmbedAttributesAreFixed(t *testing.T) {
	html, err := New("").HTML("p", []byte("![x](https://youtu.be/dQw4w9WgXcQ)\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := `<figure class="embed embed-16x9"><iframe src="https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ" title="x" loading="lazy" ` +
		`allow="autoplay; fullscreen; picture-in-picture; encrypted-media" allowfullscreen ` +
		`referrerpolicy="strict-origin-when-cross-origin"></iframe></figure>` + "\n"
	if html != want {
		t.Errorf("got:\n%s\nwant:\n%s", html, want)
	}
}

func TestEmbedPlacements(t *testing.T) {
	cases := []struct{ name, src, want, not string }{
		{"inline becomes a link", "See ![the demo](https://youtu.be/dQw4w9WgXcQ) here.\n",
			`<p>See <a href="https://youtu.be/dQw4w9WgXcQ">the demo</a> here.</p>`, "<iframe"},
		{"inline with no alt shows the URL", "See ![](https://youtu.be/dQw4w9WgXcQ) here.\n",
			`<a href="https://youtu.be/dQw4w9WgXcQ">https://youtu.be/dQw4w9WgXcQ</a>`, "<iframe"},
		{"inside a link keeps the alt text", "[![the demo](https://youtu.be/dQw4w9WgXcQ)](https://example.com)\n",
			`<p><a href="https://example.com">the demo</a></p>`, "youtu"},
		{"two on adjacent lines become links", "![a](https://youtu.be/dQw4w9WgXcQ)\n![b](https://vimeo.com/123456789)\n",
			`<a href="https://vimeo.com/123456789">b</a>`, "<iframe"},
		{"tight list item becomes a player", "- ![a](https://youtu.be/dQw4w9WgXcQ)\n- two\n",
			"<li>\n<figure class=\"embed embed-16x9\"><iframe", "<img"},
		{"blockquote becomes a player", "> ![a](https://youtu.be/dQw4w9WgXcQ)\n",
			"<blockquote>\n<figure", "<p><figure"},
		{"ordinary images are untouched", "![a](https://other.example.com/a.png)\n",
			`<img src="https://other.example.com/a.png" alt="a" loading="lazy"`, "<iframe"},
	}
	for _, tc := range cases {
		html, err := New("").HTML("p", []byte(tc.src))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(html, tc.want) || strings.Contains(html, tc.not) {
			t.Errorf("%s: want %q and no %q in:\n%s", tc.name, tc.want, tc.not, html)
		}
	}
}

func TestRawIframeIsStillOmitted(t *testing.T) {
	src := `<iframe src="https://watchclueso.com/embed/f3rdkp0u0zykww7s"></iframe>` + "\n\nok <iframe src=x></iframe>\n"
	html, err := New("").HTML("p", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<iframe") {
		t.Errorf("raw iframe leaked:\n%s", html)
	}
}

func TestLocalImagesSkipsVideos(t *testing.T) {
	if got := LocalImages([]byte("![v](https://youtu.be/dQw4w9WgXcQ) ![a](a.png)")); len(got) != 1 || got[0] != "a.png" {
		t.Errorf("LocalImages = %v", got)
	}
}
