package render

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Mermaid diagrams. A post asks for one with a fenced block:
//
//	```mermaid How a patch is applied
//	flowchart LR
//	  A --> B
//	```
//
// Text after "mermaid" on the fence line is the caption. The drawing is
// made by mermaid.js in a browser (the editor's, today) and stored in the
// bucket as a Diagram under DiagramKey; this package only places stored
// drawings. A block with no stored drawing renders as code, so a page
// never breaks for want of one.

// DiagramStyle is part of every diagram's key. Changing it (say, after
// changing the colours mermaid.js is given, in frontend/src/lib/diagram.ts)
// makes every diagram count as not yet drawn: pages show those blocks as
// code until each is drawn afresh, which happens when its post is next
// opened or saved in the site's editor (the editor's browser draws it),
// saved over MCP, or published with cmd/publish (both queue it for the
// API's browser, internal/drawqueue). Nothing redraws on deploy.
//
// "2": the blue-ink palette (December 2026).
// "3": the redesign's palette, warm paper and the banner's blue (December 2026).
const DiagramStyle = "3"

// MaxSVGBytes caps one stored drawing.
const MaxSVGBytes = 512 << 10

// Diagram is one diagram drawn for each theme. Both are already cleaned
// (CleanSVG) when stored.
type Diagram struct {
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

// DiagramKey is the object key a diagram's drawings are stored under.
func DiagramKey(slug, source string) string {
	sum := sha256.Sum256([]byte(DiagramStyle + "\n" + source))
	return "diagrams/" + slug + "/" + hex.EncodeToString(sum[:8]) + ".json"
}

// mermaidSource returns a fenced block's source if it's a mermaid diagram,
// and its caption.
func mermaidSource(n ast.Node, source []byte) (src, caption string, ok bool) {
	fenced, isFenced := n.(*ast.FencedCodeBlock)
	if !isFenced || string(fenced.Language(source)) != "mermaid" {
		return "", "", false
	}
	var b strings.Builder
	lines := fenced.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		b.Write(seg.Value(source))
	}
	if fenced.Info != nil {
		info := string(fenced.Info.Segment.Value(source))
		caption = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(info), "mermaid"))
	}
	return b.String(), caption, true
}

// MermaidBlocks lists the sources of a post's mermaid diagrams, each once,
// in order of first appearance.
func MermaidBlocks(src []byte) []string {
	doc := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(src))
	seen := map[string]bool{}
	var out []string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if s, _, ok := mermaidSource(n, src); ok && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
		return ast.WalkContinue, nil
	})
	return out
}

var diagramContextKey = parser.NewContextKey()

// diagramTransformer swaps each mermaid block that has a stored drawing for
// a figure holding it.
type diagramTransformer struct{}

func (diagramTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	drawn, _ := pc.Get(diagramContextKey).(map[string]Diagram)
	if len(drawn) == 0 {
		return
	}
	source := reader.Source()
	var swaps []ast.Node
	var figs []*diagramNode
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if s, caption, ok := mermaidSource(n, source); ok {
			if d, ok := drawn[s]; ok {
				swaps = append(swaps, n)
				figs = append(figs, &diagramNode{d: d, caption: caption})
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	// Restructure after the walk: moving nodes mid-walk breaks its traversal.
	for i, n := range swaps {
		n.Parent().ReplaceChild(n.Parent(), n, figs[i])
	}
}

var kindDiagram = ast.NewNodeKind("Diagram")

type diagramNode struct {
	ast.BaseBlock
	d       Diagram
	caption string
}

func (n *diagramNode) Kind() ast.NodeKind            { return kindDiagram }
func (n *diagramNode) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type diagramRenderer struct{}

// RegisterFuncs writes both drawings; the site's CSS shows the one for the
// current theme. They're inline rather than <img> so their labels are set
// in the page's own font, the one mermaid.js measured them with.
func (diagramRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindDiagram, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		d := n.(*diagramNode)
		_, _ = w.WriteString(`<figure class="diagram"><div class="diagram-scroll"`)
		if width := drawingWidth(d.d.Light); width > 0 {
			// The CSS keeps a wide diagram's text legible on a phone: it
			// scrolls in its frame rather than shrinking past a point.
			fmt.Fprintf(w, ` style="--diagram-width:%dpx"`, width)
		}
		_, _ = w.WriteString(`><div class="diagram-light">`)
		_, _ = w.WriteString(d.d.Light)
		_, _ = w.WriteString(`</div><div class="diagram-dark">`)
		_, _ = w.WriteString(d.d.Dark)
		_, _ = w.WriteString(`</div></div>`)
		if d.caption != "" {
			_, _ = w.WriteString("<figcaption>")
			gmhtml.DefaultWriter.Write(w, []byte(d.caption))
			_, _ = w.WriteString("</figcaption>")
		}
		_, _ = w.WriteString("</figure>\n")
		return ast.WalkSkipChildren, nil
	})
}

var viewBox = regexp.MustCompile(`^<svg[^>]*\sviewBox="[-\d.]+[ ,]+[-\d.]+[ ,]+([\d.]+)`)

// drawingWidth is a drawing's natural width in pixels, from its viewBox;
// 0 if it has none.
func drawingWidth(svg string) int {
	m := viewBox.FindStringSubmatch(svg)
	if m == nil {
		return 0
	}
	f, err := strconv.ParseFloat(m[1], 64)
	if err != nil || f <= 0 || f > 100000 {
		return 0
	}
	return int(math.Ceil(f))
}

// ---- cleaning a drawing

// A drawing comes from a browser and goes into the page inline, past the
// guard that keeps raw HTML out of posts, so CleanSVG is that guard for it.
// It parses the SVG and writes it out again from what it parsed, so the
// page gets exactly what was checked, never the string that arrived:
// elements only from svgElements (nothing that runs script, embeds other
// documents or would make an HTML parser leave the SVG), no event
// handlers, links only to fragments (or the web, from an <a>), and CSS
// that can't fetch anything. Anything else fails the whole drawing.

var svgElements = func() map[string]bool {
	m := map[string]bool{}
	for _, e := range strings.Fields(`svg g defs symbol use marker path rect circle ellipse line
		polyline polygon text tspan textpath title desc style a clippath mask pattern
		lineargradient radialgradient stop filter fegaussianblur feoffset feblend feflood
		fecomposite femerge femergenode fecolormatrix femorphology fedropshadow switch`) {
		m[e] = true
	}
	return m
}()

const (
	svgNS   = "http://www.w3.org/2000/svg"
	xlinkNS = "http://www.w3.org/1999/xlink"
)

var (
	xmlName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
	// cssURL finds url( and what follows its optional quote.
	cssURL = regexp.MustCompile(`(?i)url\(\s*['"]?\s*(.)`)
)

// CleanSVG checks one drawing and returns it rewritten from what was parsed.
func CleanSVG(in string) (string, error) {
	if len(in) > MaxSVGBytes {
		return "", fmt.Errorf("drawing is over %d KB", MaxSVGBytes>>10)
	}
	dec := xml.NewDecoder(strings.NewReader(in))
	dec.Strict = true
	dec.Entity = xml.HTMLEntity // &nbsp; and friends
	var b strings.Builder
	var open []string // lower-case names of the elements we're inside
	root := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("not a well-formed SVG: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name, lower := t.Name.Local, strings.ToLower(t.Name.Local)
			if len(open) == 0 {
				if root || lower != "svg" {
					return "", errors.New("must be a single <svg> element")
				}
				root = true
			}
			if (t.Name.Space != "" && t.Name.Space != svgNS) || !xmlName.MatchString(name) || !svgElements[lower] {
				return "", fmt.Errorf("<%s> isn't allowed in a diagram", name)
			}
			// A browser reads what's inside <title> and <desc> as HTML, not
			// SVG, so they may hold text only.
			if n := len(open); n > 0 && (open[n-1] == "title" || open[n-1] == "desc") {
				return "", fmt.Errorf("<%s> inside <%s> isn't allowed in a diagram", name, open[n-1])
			}
			b.WriteString("<" + name)
			if len(open) == 0 {
				b.WriteString(` xmlns="` + svgNS + `"`)
			}
			for _, a := range t.Attr {
				attr, ok, err := cleanAttr(lower, a)
				if err != nil {
					return "", err
				}
				if ok {
					b.WriteString(attr)
				}
			}
			b.WriteString(">")
			open = append(open, lower)
		case xml.EndElement:
			b.WriteString("</" + t.Name.Local + ">")
			open = open[:len(open)-1]
		case xml.CharData:
			if len(open) == 0 {
				if strings.TrimSpace(string(t)) != "" {
					return "", errors.New("text outside the <svg> element")
				}
				continue
			}
			if open[len(open)-1] == "style" {
				if err := checkCSS(string(t)); err != nil {
					return "", err
				}
			}
			escapeTo(&b, string(t), false)
		}
		// Comments, processing instructions and doctypes are dropped.
	}
	if !root {
		return "", errors.New("no <svg> element")
	}
	return b.String(), nil
}

// cleanAttr returns one attribute as it's written out, or ok false to drop
// it (namespace declarations, attributes from other namespaces).
func cleanAttr(element string, a xml.Attr) (string, bool, error) {
	name := a.Name.Local
	switch {
	case a.Name.Space == "xmlns" || (a.Name.Space == "" && name == "xmlns"):
		return "", false, nil // the root gets the one declaration it needs
	// "xlink" itself is the space of a prefix nothing declared, which is how
	// a browser serialises an inline SVG.
	case (a.Name.Space == xlinkNS || a.Name.Space == "xlink") && name == "href":
		name = "xlink:href"
	case a.Name.Space != "":
		return "", false, nil
	}
	lower := strings.ToLower(name)
	switch {
	case !xmlName.MatchString(strings.TrimPrefix(name, "xlink:")):
		return "", false, fmt.Errorf("attribute %q isn't allowed in a diagram", name)
	case strings.HasPrefix(lower, "on"):
		return "", false, fmt.Errorf("event handlers (%s) aren't allowed in a diagram", name)
	case lower == "href" || lower == "xlink:href":
		v := strings.TrimSpace(a.Value)
		web := element == "a" && (strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://"))
		if !strings.HasPrefix(v, "#") && !web {
			return "", false, fmt.Errorf("link %q isn't allowed in a diagram", a.Value)
		}
	case lower == "style":
		if err := checkCSS(a.Value); err != nil {
			return "", false, err
		}
	}
	value := a.Value
	if roundable(lower, value) {
		value = roundNumbers(value)
	}
	var b strings.Builder
	b.WriteString(" " + name + `="`)
	escapeTo(&b, value, true)
	b.WriteString(`"`)
	return b.String(), true, nil
}

// geometry is the attributes that hold coordinates and lengths.
var geometry = func() map[string]bool {
	m := map[string]bool{}
	for _, a := range strings.Fields("d points x y x1 y1 x2 y2 cx cy r rx ry dx dy width height viewbox") {
		m[a] = true
	}
	return m
}()

// roundable reports whether an attribute's numbers may be rounded: only
// coordinates and lengths, and a transform only if it just moves things
// (rounding a small scale() would change the drawing). Labels, ids and
// everything else are left exactly as they came.
func roundable(attr, value string) bool {
	if attr == "transform" {
		v := strings.ToLower(value)
		for _, f := range []string{"scale", "skew", "matrix", "rotate"} {
			if strings.Contains(v, f) {
				return false
			}
		}
		return true
	}
	return geometry[attr]
}

// svgNumber reads numbers the way SVG does, so "12.26.001" is 12.26 then
// .001: a second dot starts the next number.
var svgNumber = regexp.MustCompile(`\d*\.\d+`)

// roundNumbers shortens numbers to three decimal places, a thousandth of a
// pixel. mermaid.js writes them to fifteen, which can double a drawing.
// Numbers written without a separator must stay apart: "6.9999.5" becomes
// "7.0.5", not "7.5". Browsers don't accept a trailing point ("7."), so
// the point stays only as ".0", and only where the next number follows.
func roundNumbers(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range svgNumber.FindAllStringIndex(s, -1) {
		n := s[m[0]:m[1]]
		_, frac, _ := strings.Cut(n, ".")
		if len(frac) <= 3 {
			continue
		}
		f, err := strconv.ParseFloat(n, 64)
		if err != nil {
			continue
		}
		out := strings.TrimRight(strconv.FormatFloat(f, 'f', 3, 64), "0")
		if strings.HasPrefix(n, ".") {
			out = strings.TrimPrefix(out, "0") // ".001" may follow a number too
		}
		if strings.HasSuffix(out, ".") {
			if out == "." || (m[1] < len(s) && s[m[1]] == '.') {
				out += "0"
			} else {
				out = strings.TrimSuffix(out, ".")
			}
		}
		b.WriteString(s[last:m[0]])
		b.WriteString(out)
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// checkCSS refuses CSS that could fetch something or hide what it does.
func checkCSS(css string) error {
	lower := strings.ToLower(css)
	for _, bad := range []string{"@import", "expression(", "javascript:", "\\"} {
		if strings.Contains(lower, bad) {
			return fmt.Errorf("%q isn't allowed in a diagram's CSS", bad)
		}
	}
	for _, m := range cssURL.FindAllStringSubmatch(css, -1) {
		if m[1] != "#" {
			return errors.New("CSS in a diagram may only refer to its own parts (url(#…))")
		}
	}
	return nil
}

func escapeTo(b *strings.Builder, s string, attr bool) {
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"' && attr:
			b.WriteString("&#34;")
		default:
			b.WriteRune(r)
		}
	}
}
