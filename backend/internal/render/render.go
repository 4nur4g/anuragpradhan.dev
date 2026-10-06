// Package render turns post markdown into HTML: CommonMark + GFM, syntax
// highlighting with CSS classes (so light and dark themes are just CSS), and
// relative image paths rewritten to wherever post images are served.
//
// Raw HTML in markdown is omitted (goldmark's default — html.WithUnsafe is
// deliberately not set), so the output needs no separate sanitiser.
package render

import (
	"bytes"
	"net/url"
	"path"
	"regexp"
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
				parser.WithASTTransformers(util.Prioritized(imageTransformer{}, 100)),
			),
			goldmark.WithRendererOptions(
				renderer.WithNodeRenderers(util.Prioritized(codeRenderer{}, 100)),
			),
		),
	}
}

var imageContextKey = parser.NewContextKey()

type imageContext struct{ base, slug string }

// HTML renders one post's markdown.
func (r *Renderer) HTML(slug string, src []byte) (string, error) {
	pc := parser.NewContext()
	pc.Set(imageContextKey, imageContext{base: r.assetBase, slug: slug})

	var buf bytes.Buffer
	if err := r.md.Convert(src, &buf, parser.WithContext(pc)); err != nil {
		return "", err
	}
	// A wrapper lets wide tables scroll on narrow screens without the
	// whole page scrolling sideways; a table can't do that itself.
	out := strings.ReplaceAll(buf.String(), "<table>", `<div class="table-wrap"><table>`)
	return strings.ReplaceAll(out, "</table>", "</table></div>"), nil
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

func (imageTransformer) Transform(doc *ast.Document, _ text.Reader, pc parser.Context) {
	ic, ok := pc.Get(imageContextKey).(imageContext)
	if !ok {
		return
	}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		img, ok := n.(*ast.Image)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		if dest := string(img.Destination); IsLocalImage(dest) {
			img.Destination = []byte(ic.base + "/" + ImageKey(ic.slug, dest))
		}
		img.SetAttributeString("loading", "lazy")
		img.SetAttributeString("decoding", "async")
		return ast.WalkContinue, nil
	})
}

// codeRenderer highlights fenced and indented code blocks with chroma,
// emitting CSS classes rather than inline colours.
type codeRenderer struct{}

var formatter = chromahtml.New(chromahtml.WithClasses(true))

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
	if err := formatter.Format(w, styles.Fallback, iterator); err != nil {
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
