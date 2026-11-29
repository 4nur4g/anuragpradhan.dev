// Package og draws the 1200×630 OpenGraph card shown when a link to the site
// is shared. Chat apps show it at about half size, with the page's title,
// description and domain printed underneath, so the card carries only what
// reads at that size and isn't already in that text: the site's mark, the
// title set large, and for posts a footer with the date and reading time.
// It uses the site's dark-theme colours, which sit well in both dark and
// light chat bubbles. Pure Go, so the publisher needs no browser or native
// library.
package og

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Both fonts are SIL OFL 1.1; the licences sit beside them in fonts/.
var (
	//go:embed fonts/FunnelDisplay-SemiBold.ttf
	funnelTTF []byte
	//go:embed fonts/Inter-Regular.ttf
	interTTF []byte
)

const (
	Width  = 1200
	Height = 630

	margin   = 80
	maxWidth = Width - 2*margin

	markSize   = 88 // the favicon's "a." tile, top left
	footerSize = 36
	footerGap  = 84 // footer baseline to the title's last baseline
)

// The site's dark-theme tokens (global.css, .dark).
var (
	bg      = color.RGBA{0x14, 0x14, 0x15, 0xff}
	heading = color.RGBA{0xf2, 0xf1, 0xf1, 0xff}
	muted   = color.RGBA{0x8f, 0x8d, 0x93, 0xff}
)

// titleFits are the sizes a title may be set at, largest first, each with
// the most lines it may take there before the next size down is tried. The
// line limits keep the title clear of the mark above it.
var titleFits = []struct {
	size  float64
	lines int
}{{112, 2}, {96, 2}, {80, 3}, {68, 3}}

// Card is what goes on one image.
type Card struct {
	Title  string
	Footer string // a post's date and reading time; "" for none
}

type face struct {
	font.Face
	size     float64
	tracking fixed.Int26_6 // extra space after every glyph; negative tightens
}

// lead is the distance between the baselines of a title's lines.
func (f face) lead() int { return int(f.size * 1.1) }

func newFace(ttf []byte, size, trackingEm float64) (face, error) {
	f, err := opentype.Parse(ttf)
	if err != nil {
		return face{}, err
	}
	ff, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return face{}, err
	}
	return face{Face: ff, size: size, tracking: fixed.Int26_6(trackingEm * size * 64)}, nil
}

// Render draws the card as PNG bytes. Same Card in, same bytes out, so the
// publisher's content-hashed name only changes when the card does.
func Render(c Card) ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)

	if err := drawMark(img, margin, margin); err != nil {
		return nil, err
	}

	// Set from the bottom up, so every card's text ends on the same baseline.
	y := Height - margin
	if footer := strings.TrimSpace(c.Footer); footer != "" {
		f, err := newFace(interTTF, footerSize, 0)
		if err != nil {
			return nil, err
		}
		drawText(img, f, wrap(f, footer, maxWidth, 1)[0], margin, y, muted)
		y -= footerGap
	}

	title, lines, err := fitTitle(c.Title)
	if err != nil {
		return nil, err
	}
	y -= (len(lines) - 1) * title.lead()
	for i, line := range lines {
		drawText(img, title, line, margin, y+i*title.lead(), heading)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// fitTitle sets the title at the largest size it fits, ellipsizing it at the
// smallest when it fits nowhere.
func fitTitle(s string) (face, []string, error) {
	whole := strings.Join(strings.Fields(s), " ")
	var f face
	var lines []string
	for _, fit := range titleFits {
		var err error
		if f, err = newFace(funnelTTF, fit.size, -0.02); err != nil {
			return face{}, nil, err
		}
		lines = wrap(f, s, maxWidth, fit.lines)
		// Compared with the text, not by looking for "…": a title may end
		// in one of its own.
		if strings.Join(lines, " ") == whole {
			break
		}
	}
	return f, lines, nil
}

// drawMark draws the favicon: "a." in bold mono on a light tile, its top
// left corner at x, y.
func drawMark(dst draw.Image, x, y int) error {
	f, err := newFace(gomonobold.TTF, markSize*17/32, 0) // the favicon's 17px on 32
	if err != nil {
		return err
	}
	draw.Draw(dst, image.Rect(x, y, x+markSize, y+markSize), image.NewUniform(heading), image.Point{}, draw.Src)
	w := measure(f, "a.")
	drawText(dst, f, "a.", x+(markSize-w)/2, y+markSize*22/32, bg)
	return nil
}

// drawText draws s with its baseline at y and returns the x where it ended.
func drawText(dst draw.Image, f face, s string, x, y int, c color.Color) int {
	d := font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: f.Face, Dot: fixed.P(x, y)}
	prev := rune(-1)
	for _, r := range s {
		if prev >= 0 {
			d.Dot.X += f.Kern(prev, r)
		}
		d.DrawString(string(r))
		d.Dot.X += f.tracking
		prev = r
	}
	return d.Dot.X.Round()
}

func measure(f face, s string) int {
	var w fixed.Int26_6
	prev := rune(-1)
	for _, r := range s {
		if prev >= 0 {
			w += f.Kern(prev, r)
		}
		adv, _ := f.GlyphAdvance(r)
		w += adv + f.tracking
		prev = r
	}
	return w.Round()
}

// wrap breaks s into at most maxLines lines no wider than maxWidth pixels,
// ending the last line with "…" when the text doesn't fit.
func wrap(f face, s string, maxWidth, maxLines int) []string {
	words := strings.Fields(s)
	var lines []string
	line := ""
	for i, w := range words {
		next := w
		if line != "" {
			next = line + " " + w
		}
		if measure(f, next) <= maxWidth || line == "" {
			line = next
			continue
		}
		lines = append(lines, line)
		if len(lines) == maxLines {
			return append(lines[:maxLines-1], ellipsize(f, lines[maxLines-1]+" "+strings.Join(words[i:], " "), maxWidth))
		}
		line = w
	}
	if line != "" {
		lines = append(lines, line)
	}
	// A single word wider than the card still has to fit.
	for i, l := range lines {
		if measure(f, l) > maxWidth {
			lines[i] = ellipsize(f, l, maxWidth)
		}
	}
	return lines
}

// ellipsize trims s until s+"…" fits, preferring to cut at a word boundary.
func ellipsize(f face, s string, maxWidth int) string {
	for s != "" {
		if cut := strings.LastIndexByte(s, ' '); cut > 0 && measure(f, s[:cut]+"…") <= maxWidth {
			s = s[:cut]
		} else {
			_, n := utf8.DecodeLastRuneInString(s)
			s = s[:len(s)-n]
		}
		s = strings.TrimRight(s, " ,.;:—–-")
		if measure(f, s+"…") <= maxWidth {
			return s + "…"
		}
	}
	return "…"
}
