// Package render turns post markdown into HTML: CommonMark + GFM, syntax
// highlighting with CSS classes (so light and dark themes are just CSS), and
// relative image paths rewritten to wherever post images are served.
//
// Raw HTML in markdown is omitted (goldmark's default — html.WithUnsafe is
// deliberately not set), so the output needs no separate sanitiser. The one
// iframe it can emit, a video player, is built here from an allowlist
// (embed.go).
package render

import (
	"bytes"
	"fmt"
	"html"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// ImageKey is the object key a post image is stored under. The publisher
// uploads with it and the renderer links to it, so the two always agree.
func ImageKey(slug, dest string) string {
	return "images/" + slug + "/" + path.Base(dest)
}

// IsLocalImage reports whether an image destination points at a file next to
// the post (and so must be uploaded) rather than at a URL.
func IsLocalImage(dest string) bool {
	if dest == "" || strings.HasPrefix(dest, "/") || strings.HasPrefix(dest, "#") {
		return false
	}
	u, err := url.Parse(dest)
	return err == nil && u.Scheme == "" && u.Host == ""
}

var excalidrawName = regexp.MustCompile(`(?i)\.excalidraw(\.[0-9a-f]{8})?\.svg$`)

// IsExcalidraw reports whether an image is an Excalidraw drawing:
// name.excalidraw.svg, before or after its content hash is added.
func IsExcalidraw(dest string) bool { return excalidrawName.MatchString(dest) }

// Renderer is safe for concurrent use.
type Renderer struct {
	md        goldmark.Markdown
	assetBase string
}

// New returns a Renderer that links local images under assetBase.
func New(assetBase string) *Renderer {
	return &Renderer{
		assetBase: strings.TrimSuffix(assetBase, "/"),
		md: goldmark.New(
			goldmark.WithExtensions(extension.GFM, extension.Footnote, extension.Typographer),
			goldmark.WithParserOptions(
				parser.WithAutoHeadingID(),
				parser.WithASTTransformers(
					// Lower runs first: videos must become players before
					// imageTransformer sees them as pictures.
					util.Prioritized(embedTransformer{}, 50),
					util.Prioritized(headingTransformer{}, 60),
					util.Prioritized(imageTransformer{}, 100),
					util.Prioritized(anchorTransformer{}, 100),
					util.Prioritized(diagramTransformer{}, 100),
				),
			),
			goldmark.WithRendererOptions(
				renderer.WithNodeRenderers(
					util.Prioritized(codeRenderer{}, 100),
					util.Prioritized(figureRenderer{}, 100),
					util.Prioritized(embedRenderer{}, 100),
					util.Prioritized(anchorRenderer{}, 100),
					util.Prioritized(diagramRenderer{}, 100),
				),
			),
		),
	}
}

var imageContextKey = parser.NewContextKey()

type imageContext struct{ base, slug string }

// AssetURL is the public URL of an object stored under key, e.g. a post's
// OpenGraph card.
func (r *Renderer) AssetURL(key string) string {
	return r.assetBase + "/" + key
}

// Doc is a rendered post: its HTML, its h2 and h3 sections, and its length.
type Doc struct {
	HTML     string
	Headings []Heading
	// Words counts the markdown's words, the same way reading time does
	// (publishing.ReadingTime).
	Words int
}

// HTML renders one post's markdown. Its mermaid diagrams stay code blocks;
// HTMLWithDiagrams draws them.
func (r *Renderer) HTML(slug string, src []byte) (string, error) {
	return r.HTMLWithDiagrams(slug, src, nil)
}

// HTMLWithDiagrams renders one post's markdown, placing the stored drawing
// of each mermaid block found in diagrams (keyed by the block's source).
func (r *Renderer) HTMLWithDiagrams(slug string, src []byte, diagrams map[string]Diagram) (string, error) {
	d, err := r.Render(slug, src, diagrams)
	return d.HTML, err
}

// Render renders one post's markdown as HTMLWithDiagrams does, and lists its
// sections from the same pass.
func (r *Renderer) Render(slug string, src []byte, diagrams map[string]Diagram) (Doc, error) {
	pc := parser.NewContext()
	pc.Set(imageContextKey, imageContext{base: r.assetBase, slug: slug})
	pc.Set(diagramContextKey, diagrams)
	headings := []Heading{}
	pc.Set(headingsContextKey, &headings)

	var buf bytes.Buffer
	if err := r.md.Convert(src, &buf, parser.WithContext(pc)); err != nil {
		return Doc{}, err
	}
	// A wrapper lets wide tables scroll on narrow screens without the
	// whole page scrolling sideways; a table can't do that itself.
	out := strings.ReplaceAll(buf.String(), "<table>", `<div class="table-wrap"><table>`)
	out = strings.ReplaceAll(out, "</table>", "</table></div>")
	return Doc{HTML: out, Headings: headings, Words: len(bytes.Fields(src))}, nil
}

// LocalImages lists the local image paths a post references, in order of
// first appearance.
func LocalImages(src []byte) []string {
	doc := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(src))
	seen := map[string]bool{}
	var out []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if img, ok := n.(*ast.Image); ok && entering {
			dest := string(img.Destination)
			if IsLocalImage(dest) && !seen[dest] {
				seen[dest] = true
				out = append(out, dest)
			}
		}
		return ast.WalkContinue, nil
	})
	return out
}

type imageTransformer struct{}

// Transform rewrites local image paths to their served URL, turns the
// publisher's "?w=&h=" size hint into width and height attributes (so the
// page reserves the space before a lazy image loads), and lifts a titled
// image that stands alone in its paragraph into a <figure> with the title as
// its caption.
func (imageTransformer) Transform(doc *ast.Document, _ text.Reader, pc parser.Context) {
	ic, ok := pc.Get(imageContextKey).(imageContext)
	if !ok {
		return
	}
	var lone []*ast.Image
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		img, ok := n.(*ast.Image)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		if dest := string(img.Destination); IsLocalImage(dest) {
			u, _ := url.Parse(dest) // IsLocalImage already parsed it
			w, h := positiveInt(u.Query().Get("w")), positiveInt(u.Query().Get("h"))
			if w > 0 && h > 0 {
				img.SetAttributeString("width", []byte(strconv.Itoa(w)))
				img.SetAttributeString("height", []byte(strconv.Itoa(h)))
			}
			img.Destination = []byte(ic.base + "/" + ImageKey(ic.slug, u.Path))
			if IsExcalidraw(u.Path) {
				// Drawn for a light page; the site's CSS inverts it on a dark one.
				img.SetAttributeString("class", []byte("excalidraw"))
			}
		}
		img.SetAttributeString("loading", "lazy")
		img.SetAttributeString("decoding", "async")
		if para, ok := img.Parent().(*ast.Paragraph); ok && len(img.Title) > 0 && para.ChildCount() == 1 {
			lone = append(lone, img)
		}
		return ast.WalkContinue, nil
	})
	// Restructure after the walk: moving nodes mid-walk breaks its traversal.
	for _, img := range lone {
		para := img.Parent()
		fig := &figure{caption: img.Title}
		img.Title = nil // the caption already says it; no duplicate tooltip
		para.RemoveChild(para, img)
		fig.AppendChild(fig, img)
		para.Parent().ReplaceChild(para.Parent(), para, fig)
	}
}

func positiveInt(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// kindFigure is a captioned image: <figure><img><figcaption>.
var kindFigure = ast.NewNodeKind("Figure")

type figure struct {
	ast.BaseBlock
	caption []byte
}

func (n *figure) Kind() ast.NodeKind            { return kindFigure }
func (n *figure) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type figureRenderer struct{}

func (figureRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindFigure, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString("<figure>")
		} else {
			// The title is raw markdown: the writer resolves its backslash
			// escapes and entities as goldmark does for a title attribute.
			_, _ = w.WriteString("<figcaption>")
			gmhtml.DefaultWriter.Write(w, n.(*figure).caption)
			_, _ = w.WriteString("</figcaption></figure>\n")
		}
		return ast.WalkContinue, nil
	})
}

// anchorTransformer gives every h2 and h3 a trailing "#" link to itself, so
// a reader can copy a link to any section.
type anchorTransformer struct{}

func (anchorTransformer) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		h, ok := n.(*ast.Heading)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		if id, ok := h.AttributeString("id"); ok && (h.Level == 2 || h.Level == 3) {
			if b, ok := id.([]byte); ok && len(b) > 0 {
				h.AppendChild(h, &anchor{id: string(b)})
			}
		}
		return ast.WalkSkipChildren, nil
	})
}

var kindAnchor = ast.NewNodeKind("HeadingAnchor")

type anchor struct {
	ast.BaseInline
	id string
}

func (n *anchor) Kind() ast.NodeKind            { return kindAnchor }
func (n *anchor) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type anchorRenderer struct{}

func (anchorRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindAnchor, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			id := html.EscapeString(n.(*anchor).id)
			fmt.Fprintf(w, `<a class="anchor" href="#%s" aria-label="Link to this section">#</a>`, id)
		}
		return ast.WalkContinue, nil
	})
}

// codeRenderer highlights fenced and indented code blocks with chroma,
// emitting CSS classes rather than inline colours.
type codeRenderer struct{}

var formatter = chromahtml.New(chromahtml.WithClasses(true))

// codeWrapper frames each block with a slim header naming its language. The
// header sits outside the <pre>, so it stays put while long lines scroll, and
// it is where the site's copy button goes.
type codeWrapper struct{ lang string }

func (c codeWrapper) Start(code bool, styleAttr string) string {
	lang := html.EscapeString(c.lang)
	return `<div class="code-block" data-lang="` + lang + `"><div class="code-head"><span class="code-lang">` +
		lang + `</span></div><pre` + styleAttr + `><code>`
}

func (codeWrapper) End(code bool) string { return "</code></pre></div>" }

func (codeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, renderCode)
	reg.Register(ast.KindCodeBlock, renderCode)
}

func renderCode(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}

	var lang string
	if fenced, ok := n.(*ast.FencedCodeBlock); ok {
		lang = string(fenced.Language(source))
	}
	label := lang
	if label == "" {
		label = "text"
	}

	var code bytes.Buffer
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		code.Write(seg.Value(source))
	}

	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	iterator, err := chroma.Coalesce(lexer).Tokenise(nil, code.String())
	if err != nil {
		return ast.WalkStop, err
	}
	f := chromahtml.New(chromahtml.WithClasses(true), chromahtml.WithPreWrapper(codeWrapper{lang: label}))
	if err := f.Format(w, styles.Fallback, iterator); err != nil {
		return ast.WalkStop, err
	}
	return ast.WalkSkipChildren, nil
}

var bgDecl = regexp.MustCompile(`background-color:\s*[^;}]+;?\s*`)

// WriteThemeCSS writes token colours for a chroma style, every selector
// prefixed with scope (e.g. ".dark"). The block background is dropped: the
// site's own --surface token colours code blocks.
func WriteThemeCSS(w *bytes.Buffer, styleName, scope string) error {
	var buf bytes.Buffer
	if err := formatter.WriteCSS(&buf, styles.Get(styleName)); err != nil {
		return err
	}
	for _, line := range strings.Split(buf.String(), "\n") {
		if line == "" {
			continue
		}
		if i := strings.Index(line, "*/ "); i >= 0 {
			line = line[i+3:] // drop chroma's /* TokenName */ comment
		}
		// Only the wrapper's background goes; diff lines keep theirs.
		if strings.HasPrefix(line, ".bg ") || strings.HasPrefix(line, ".chroma {") {
			line = bgDecl.ReplaceAllString(line, "")
		}
		if strings.HasSuffix(line, "{  }") || strings.HasSuffix(line, "{ }") {
			continue
		}
		// .err marks text the lexer couldn't parse (e.g. a union type in a
		// TS generic). In a blog that's a false alarm, so render it plainly.
		if strings.HasPrefix(line, ".chroma .err ") {
			continue
		}
		if scope != "" {
			line = scope + " " + line
		}
		w.WriteString(line + "\n")
	}
	return nil
}
