// Package og draws the 1200×630 OpenGraph card shown when a link to the site
// is shared. Chat apps show it at about half size, with the page's title,
// description and domain printed underneath, so the card carries only what
// reads at that size and isn't already in that text: the site's mark, the
// title set large, and for posts a footer with the date and reading time.
// It's drawn like the site's light theme: a sheet on a dotted mat, edged
// with a hairline and oxblood corner marks. The large title and footer keep
// it from reading as an empty white card, and the mat's border sets it off a
// white chat background. Pure Go, so the publisher needs no browser or
// native library.
package og

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// The site's faces, all SIL OFL 1.1, with the licences beside them in
// fonts/. Embedded in the binary, so no reader ever downloads them.
var (
	// Titles: Newsreader SemiBold in its display cut (opsz 72), made for
	// sizes like these and spaced tighter than the 16pt cut the site
	// serves. Newsreader 1.003, "Newsreader[opsz,wght].ttf" from
	// google/fonts at db2573db84bc (ofl/newsreader), instanced and
	// subset with fontTools:
	//   fonttools varLib.instancer "Newsreader[opsz,wght].ttf" wght=600 opsz=72 --update-name-table
	//   pyftsubset … --layout-features=kern --no-hinting --unicodes=<the previous title face's latin set, plus U+2000-206F and arrows>
	//go:embed fonts/Newsreader72pt-SemiBold.ttf
	newsreaderTTF []byte
	// The footer's date and reading time.
	//go:embed fonts/Inter-Regular.ttf
	interTTF []byte
	// The mark's "a.": Geist Mono SemiBold, the site's mono at the
	// favicon's weight. Geist 1.900 from github.com/vercel/geist-font
	// v1.9.2 (GeistMono/ttf/GeistMono-SemiBold.ttf), subset to ASCII.
	//go:embed fonts/GeistMono-SemiBold.ttf
	geistMonoTTF []byte
)

const (
	Width  = 1200
	Height = 630

	margin   = 80
	maxWidth = Width - 2*margin

	markSize   = 88 // the favicon's "a." tile, top left
	footerSize = 36
	footerGap  = 84 // footer baseline to the title's last baseline

	// The sheet sits this far in from every edge, leaving a band of mat.
	inset = 36
	// The mat's dots: one every dotPitch pixels, dotRadius across, as the
	// site's body background has them (20px, ~1px with a soft edge).
	dotPitch  = 20
	dotRadius = 1.2
	// Corner marks: the site's 5px arm and 1.5px weight (global.css), at
	// twice the size, since chat apps show the card at about half.
	markArm    = 10
	markWeight = 3
)

// The site's light-theme tokens (global.css, :root).
var (
	mat      = rgb(0xf4, 0xf2, 0xec) // --bg
	sheet    = rgb(0xff, 0xfe, 0xfb) // --bg-elevated
	heading  = rgb(0x11, 0x11, 0x11) // --fg-heading: 18.7:1 on the sheet
	muted    = rgb(0x5f, 0x5c, 0x56) // --fg-muted, the footer: 6.6:1 on the sheet
	faint    = rgb(0x6b, 0x67, 0x60) // --fg-faint
	hairline = rgb(0xd6, 0xd1, 0xc4) // --hairline
	accent   = rgb(0x9f, 0x12, 0x39) // --accent and --corner; the sheet on it is 8.0:1

	rule = mix(hairline, sheet, 0.85) // --rule: the hairline at 85%
	dot  = mix(faint, mat, 0.45)      // --grid: --fg-faint at 45%
)

func rgb(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 0xff} }

// mix is CSS's color-mix(in srgb, a p, b).
func mix(a, b color.RGBA, p float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(math.Round(p*float64(x) + (1-p)*float64(y))) }
	return rgb(m(a.R, b.R), m(a.G, b.G), m(a.B, b.B))
}

// titleTracking tightens titles a little, as the site's headings are
// (-0.01em); the display cut is already spaced for these sizes.
const titleTracking = -0.01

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
	drawPaper(img)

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
		if f, err = newFace(newsreaderTTF, fit.size, titleTracking); err != nil {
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

// drawPaper draws the ground: the dotted mat, and on it the sheet with its
// hairline edge and a corner mark at each corner.
func drawPaper(dst *image.RGBA) {
	fill(dst, dst.Bounds(), mat)
	// Each dot is drawn with an antialiased edge; only the mat's band shows
	// them. The grid is symmetric on the card, and its rows and columns
	// nearest the sheet sit clear of its edge (6px across, 11px down)
	// rather than half under it.
	off := image.Pt(10, 5)
	for cy := off.Y; cy < Height; cy += dotPitch {
		for cx := off.X; cx < Width; cx += dotPitch {
			for y := cy - 2; y <= cy+2; y++ {
				for x := cx - 2; x <= cx+2; x++ {
					d := math.Hypot(float64(x)+0.5-float64(cx), float64(y)+0.5-float64(cy))
					if a := math.Min(1, dotRadius+0.5-d); a > 0 {
						dst.SetRGBA(x, y, mix(dot, mat, a))
					}
				}
			}
		}
	}
	r := image.Rect(inset, inset, Width-inset, Height-inset)
	fill(dst, r, rule)
	fill(dst, r.Inset(1), sheet)
	// A cross on each corner of the edge, markWeight thick, reaching
	// markArm beyond the edge's line each way.
	for _, c := range []image.Point{r.Min, {r.Max.X - 1, r.Min.Y}, {r.Min.X, r.Max.Y - 1}, r.Max.Sub(image.Pt(1, 1))} {
		h := markWeight / 2
		fill(dst, image.Rect(c.X-markArm, c.Y-h, c.X+markArm+1, c.Y+h+1), accent)
		fill(dst, image.Rect(c.X-h, c.Y-markArm, c.X+h+1, c.Y+markArm+1), accent)
	}
}

func fill(dst draw.Image, r image.Rectangle, c color.Color) {
	draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Src)
}

// drawMark draws the favicon: "a." in semibold mono, sheet-coloured on an
// oxblood tile, its top left corner at x, y.
func drawMark(dst draw.Image, x, y int) error {
	f, err := newFace(geistMonoTTF, markSize*17/32, 0) // the favicon's 17px on 32
	if err != nil {
		return err
	}
	fill(dst, image.Rect(x, y, x+markSize, y+markSize), accent)
	w := measure(f, "a.")
	drawText(dst, f, "a.", x+(markSize-w)/2, y+markSize*22/32, sheet)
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
