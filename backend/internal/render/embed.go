package render

import (
	"bufio"
	"net/url"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Video embeds. Raw HTML stays off, so a post can't paste an <iframe>; it
// asks for a player with image syntax instead:
//
//	![What it shows](https://youtu.be/<id> "Optional caption")
//
// If the source is a video on a provider below, the image becomes a player.
// Only the video ID comes from the post: it must match the provider's
// pattern, and the rest of the embed URL and every attribute are fixed here.
// Anything that doesn't match is left alone, so a bare or inline link to a
// video is always just a link.

type provider struct {
	name  string
	hosts []string
	id    *regexp.Regexp
	// find pulls a candidate ID (and the frame's shape) out of a link on
	// one of hosts; "" means this link isn't a video.
	find  func(u *url.URL) (id, aspect string)
	embed func(id string) string
}

const aspectWide, aspectTall = "16x9", "9x16"

// pathID returns the single path segment after prefix: "/embed/abc" → "abc".
// More segments after it mean a different kind of page.
func pathID(p, prefix string) string {
	rest, ok := strings.CutPrefix(p, prefix)
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return ""
	}
	return rest
}

var providers = []provider{
	{
		name:  "Clueso",
		hosts: []string{"watchclueso.com", "www.watchclueso.com"},
		id:    regexp.MustCompile(`^[A-Za-z0-9]{8,32}$`),
		find: func(u *url.URL) (string, string) {
			return pathID(u.Path, "/embed/"), aspectWide
		},
		embed: func(id string) string { return "https://watchclueso.com/embed/" + id },
	},
	{
		name:  "YouTube",
		hosts: []string{"youtube.com", "www.youtube.com", "m.youtube.com", "youtu.be"},
		id:    regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`),
		find: func(u *url.URL) (string, string) {
			if strings.EqualFold(u.Host, "youtu.be") {
				return pathID(u.Path, "/"), aspectWide
			}
			switch {
			case u.Path == "/watch":
				return u.Query().Get("v"), aspectWide
			case strings.HasPrefix(u.Path, "/shorts/"):
				return pathID(u.Path, "/shorts/"), aspectTall
			default:
				return pathID(u.Path, "/embed/"), aspectWide
			}
		},
		// The no-cookie domain sets no cookies until the reader presses play.
		embed: func(id string) string { return "https://www.youtube-nocookie.com/embed/" + id },
	},
	{
		name:  "Vimeo",
		hosts: []string{"vimeo.com", "www.vimeo.com", "player.vimeo.com"},
		id:    regexp.MustCompile(`^[0-9]{6,12}$`),
		find: func(u *url.URL) (string, string) {
			if strings.EqualFold(u.Host, "player.vimeo.com") {
				return pathID(u.Path, "/video/"), aspectWide
			}
			return pathID(u.Path, "/"), aspectWide
		},
		embed: func(id string) string { return "https://player.vimeo.com/video/" + id },
	},
}

type embed struct {
	provider, src, aspect string
}

// embedFor reports whether dest is a video on a supported provider, and if
// so where its player lives.
func embedFor(dest string) (embed, bool) {
	u, err := url.Parse(dest)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return embed{}, false
	}
	host := strings.ToLower(u.Hostname())
	for _, p := range providers {
		for _, h := range p.hosts {
			if host != h {
				continue
			}
			id, aspect := p.find(u)
			if !p.id.MatchString(id) {
				return embed{}, false
			}
			return embed{provider: p.name, src: p.embed(id), aspect: aspect}, true
		}
	}
	return embed{}, false
}

// kindEmbed is a video player: <figure class="embed"><iframe><figcaption>.
// Its children are the image's alt text, which becomes the frame's title.
var kindEmbed = ast.NewNodeKind("Embed")

type embedNode struct {
	ast.BaseBlock
	embed
	caption []byte // raw, as goldmark gives an image title
}

func (n *embedNode) Kind() ast.NodeKind            { return kindEmbed }
func (n *embedNode) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

// embedTransformer turns video images into players. It must run before
// imageTransformer, which would otherwise treat them as pictures.
type embedTransformer struct{}

func (embedTransformer) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	var found []*ast.Image
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if img, ok := n.(*ast.Image); ok && entering {
			if _, ok := embedFor(string(img.Destination)); ok {
				found = append(found, img)
			}
		}
		return ast.WalkContinue, nil
	})
	// Restructure after the walk: moving nodes mid-walk breaks its traversal.
	for _, img := range found {
		e, _ := embedFor(string(img.Destination))
		parent := img.Parent()
		switch {
		case parent.ChildCount() == 1 && (parent.Kind() == ast.KindParagraph || parent.Kind() == ast.KindTextBlock):
			// Alone in its paragraph (or a tight list item): a player.
			node := &embedNode{embed: e, caption: img.Title}
			moveChildren(node, img)
			parent.Parent().ReplaceChild(parent.Parent(), parent, node)
		case insideLink(img):
			// A link can't hold a player or another link: keep the alt text.
			for c := img.FirstChild(); c != nil; {
				next := c.NextSibling()
				parent.InsertBefore(parent, img, c)
				c = next
			}
			parent.RemoveChild(parent, img)
		default:
			// Mid-sentence there's no room for a player, and an <img> of a
			// video page would show as broken: link to the video instead.
			link := ast.NewLink()
			link.Destination, link.Title = img.Destination, img.Title
			moveChildren(link, img)
			if !link.HasChildren() {
				link.AppendChild(link, ast.NewString(img.Destination))
			}
			parent.ReplaceChild(parent, img, link)
		}
	}
}

func moveChildren(to, from ast.Node) {
	for c := from.FirstChild(); c != nil; {
		next := c.NextSibling()
		to.AppendChild(to, c) // AppendChild detaches c from its old parent
		c = next
	}
}

func insideLink(n ast.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if k := p.Kind(); k == ast.KindLink || k == ast.KindAutoLink {
			return true
		}
	}
	return false
}

// What a player may ask the browser for. Nothing else is granted.
const embedAllow = "autoplay; fullscreen; picture-in-picture; encrypted-media"

type embedRenderer struct{}

func (embedRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindEmbed, func(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkSkipChildren, nil
		}
		e := n.(*embedNode)
		_, _ = w.WriteString(`<figure class="embed embed-` + e.aspect + `"><iframe src="`)
		_, _ = w.Write(util.EscapeHTML([]byte(e.src)))
		_, _ = w.WriteString(`" title="`)
		var alt strings.Builder
		altBuf := bufio.NewWriter(&alt)
		writeTexts(altBuf, source, e)
		_ = altBuf.Flush()
		switch a := strings.TrimSpace(alt.String()); {
		case a != "":
			_, _ = w.WriteString(a)
		case len(e.caption) > 0:
			gmhtml.DefaultWriter.Write(w, e.caption)
		default:
			_, _ = w.WriteString(e.provider + " video")
		}
		_, _ = w.WriteString(`" loading="lazy" allow="` + embedAllow +
			`" allowfullscreen referrerpolicy="strict-origin-when-cross-origin"></iframe>`)
		if len(e.caption) > 0 {
			_, _ = w.WriteString("<figcaption>")
			gmhtml.DefaultWriter.Write(w, e.caption)
			_, _ = w.WriteString("</figcaption>")
		}
		_, _ = w.WriteString("</figure>\n")
		return ast.WalkSkipChildren, nil
	})
}

// writeTexts writes n's text as goldmark writes an image's alt: plain text,
// escaped for an attribute, with markup like *emphasis* dropped and the
// typographer's quotes and dashes kept.
func writeTexts(w util.BufWriter, source []byte, n ast.Node) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch t := c.(type) {
		case *ast.String:
			switch {
			case t.IsCode():
				_, _ = w.Write(t.Value)
			case t.IsRaw():
				gmhtml.DefaultWriter.RawWrite(w, t.Value)
			default:
				gmhtml.DefaultWriter.Write(w, t.Value)
			}
		case *ast.Text:
			if t.IsRaw() {
				gmhtml.DefaultWriter.RawWrite(w, t.Segment.Value(source))
			} else {
				gmhtml.DefaultWriter.Write(w, t.Segment.Value(source))
				if t.SoftLineBreak() || t.HardLineBreak() {
					_ = w.WriteByte(' ')
				}
			}
		default:
			writeTexts(w, source, c)
		}
	}
}
