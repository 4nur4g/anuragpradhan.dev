package render

import (
	"html"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// Heading is one of a post's sections, for its table of contents.
type Heading struct {
	Level int    `json:"level"`
	ID    string `json:"id"`
	Text  string `json:"text"`
}

var headingsContextKey = parser.NewContextKey()

// headingTransformer shifts every heading by the same amount, so a post's
// shallowest heading becomes an h2: the page's h1 is the post's title, and
// posts are written with whatever level felt right (most use only ###).
// Then it lists the h2s and h3s, which are what get anchors and what a
// table of contents shows. It runs before anchorTransformer, which only
// anchors h2 and h3.
type headingTransformer struct{}

func (headingTransformer) Transform(doc *ast.Document, reader text.Reader, pc parser.Context) {
	var headings []*ast.Heading
	shallowest := 7
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if h, ok := n.(*ast.Heading); ok && entering {
			headings = append(headings, h)
			shallowest = min(shallowest, h.Level)
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	shift := 2 - shallowest
	list := []Heading{}
	for _, h := range headings {
		h.Level = min(6, h.Level+shift)
		if h.Level > 3 {
			continue
		}
		id, _ := h.AttributeString("id")
		b, _ := id.([]byte)
		if len(b) == 0 {
			continue
		}
		list = append(list, Heading{Level: h.Level, ID: string(b), Text: plainText(h, reader.Source())})
	}
	if out, ok := pc.Get(headingsContextKey).(*[]Heading); ok {
		*out = list
	}
}

// plainText is what a reader sees of a heading: its text without markup,
// with the typographer's entities (&rsquo;) turned back into characters.
func plainText(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch c := c.(type) {
		case *ast.Text:
			b.Write(c.Segment.Value(source))
			if c.SoftLineBreak() || c.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.WriteString(html.UnescapeString(string(c.Value)))
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(b.String()), " ")
}
