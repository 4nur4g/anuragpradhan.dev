// Package og draws the 1200×630 OpenGraph card shown when a post's link is
// shared. It uses the site's own type and colours: the mono wordmark, a
// hairline, the title in Funnel Display and the description in Inter, on
// white. Pure Go, so the publisher needs no browser or native library.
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
	"golang.org/x/image/font/gofont/gomono"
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
)

// The site's light-theme tokens.
var (
	bg       = color.RGBA{0xff, 0xff, 0xff, 0xff}
	fg       = color.RGBA{0x11, 0x11, 0x11, 0xff}
	muted    = color.RGBA{0x6b, 0x6b, 0x6b, 0xff}
	faint    = color.RGBA{0x76, 0x76, 0x76, 0xff}
	hairline = color.RGBA{0xe0, 0xe0, 0xe0, 0xff}
)

// Card is what goes on one image.
type Card struct {
	Title    string
	Subtitle string // the post's description, or its date
}

type face struct {
	font.Face
	tracking fixed.Int26_6 // extra space after every glyph; negative tightens
}

func newFace(ttf []byte, size, trackingEm float64) (face, error) {
	f, err := opentype.Parse(ttf)
	if err != nil {
		return face{}, err
	}
	ff, err := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return face{}, err
	}
	return face{Face: ff, tracking: fixed.Int26_6(trackingEm * size * 64)}, nil
}

// Render draws the card as PNG bytes. Same Card in, same bytes out, so the
// publisher's content-hashed name only changes when the card does.
func Render(c Card) ([]byte, error) {
	title, err := newFace(funnelTTF, 64, -0.02)
	if err != nil {
		return nil, err
	}
	sub, err := newFace(interTTF, 30, 0)
	if err != nil {
		return nil, err
	}
	mono, err := newFace(gomono.TTF, 24, 0)
	if err != nil {
		return nil, err
	}

	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	draw.Draw(img, img.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)

	// Masthead: the header's wordmark, then the header's hairline.
	x := drawText(img, mono, "anuragpradhan", margin, 100, fg)
	drawText(img, mono, ".dev", x, 100, faint)
	draw.Draw(img, image.Rect(margin, 140, Width-margin, 141), image.NewUniform(hairline), image.Point{}, draw.Src)

	// Title block, set from the bottom up so short and long titles both sit
	// on the same baseline grid near the foot of the card.
	titleLines := wrap(title, c.Title, maxWidth, 3)
	subLines := wrap(sub, c.Subtitle, maxWidth, 2)
	const titleLead, subLead, gap = 76, 44, 28
	y := Height - margin
	if len(subLines) > 0 {
		y -= (len(subLines) - 1) * subLead
		for i, line := range subLines {
			drawText(img, sub, line, margin, y+i*subLead, muted)
		}
		y -= subLead + gap
	}
	y -= (len(titleLines) - 1) * titleLead
	for i, line := range titleLines {
		drawText(img, title, line, margin, y+i*titleLead, fg)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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
