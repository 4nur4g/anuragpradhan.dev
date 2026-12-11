package og

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestRenderSizeAndDeterminism(t *testing.T) {
	c := Card{Title: "Hello, world", Footer: "Oct 6, 2026 · 4 min read"}
	a, err := Render(c)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(a))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != Width || cfg.Height != Height {
		t.Errorf("size = %d×%d, want %d×%d", cfg.Width, cfg.Height, Width, Height)
	}
	b, _ := Render(c)
	if !bytes.Equal(a, b) {
		t.Error("same card rendered different bytes; its hashed name would churn")
	}
}

func TestWrap(t *testing.T) {
	f, err := newFace(newsreaderTTF, 64, titleTracking)
	if err != nil {
		t.Fatal(err)
	}
	if got := wrap(f, "Short title", maxWidth, 3); len(got) != 1 || got[0] != "Short title" {
		t.Errorf("short = %q", got)
	}
	long := strings.Repeat("Postgres replication lag under real traffic ", 6)
	got := wrap(f, long, maxWidth, 3)
	if len(got) != 3 || !strings.HasSuffix(got[2], "…") {
		t.Errorf("long title = %q, want 3 lines ending in …", got)
	}
	for _, l := range got {
		if w := measure(f, l); w > maxWidth {
			t.Errorf("line %q is %dpx, over %d", l, w, maxWidth)
		}
	}
	one := wrap(f, strings.Repeat("x", 200), maxWidth, 3)
	if len(one) != 1 || measure(f, one[0]) > maxWidth {
		t.Errorf("unbreakable word not clipped: %q", one)
	}
	if got := wrap(f, "", maxWidth, 2); len(got) != 0 {
		t.Errorf("empty = %q", got)
	}
}

func TestFitTitle(t *testing.T) {
	f, lines, err := fitTitle("Anurag Pradhan")
	if err != nil {
		t.Fatal(err)
	}
	if f.size != titleFits[0].size || len(lines) != 1 {
		t.Errorf("short title set at %vpx in %d line(s), want %vpx in 1", f.size, len(lines), titleFits[0].size)
	}

	// Too long for two lines at the largest size: steps down before it
	// gives up a word.
	medium := "Postgres replication lag under real traffic, and the three dashboards that lied to us"
	f, lines, _ = fitTitle(medium)
	if f.size >= titleFits[0].size || strings.Join(lines, " ") != medium {
		t.Errorf("medium title = %q at %vpx, want it whole at a smaller size", lines, f.size)
	}

	last := titleFits[len(titleFits)-1]
	f, lines, _ = fitTitle(strings.Repeat("Postgres replication lag under real traffic ", 6))
	if f.size != last.size || len(lines) != last.lines || !strings.HasSuffix(lines[len(lines)-1], "…") {
		t.Errorf("long title = %q at %vpx, want %d lines at %vpx ending in …", lines, f.size, last.lines, last.size)
	}
}

// A title that ends in its own "…" isn't mistaken for one that didn't fit.
func TestFitTitleOwnEllipsis(t *testing.T) {
	f, lines, _ := fitTitle("And then…")
	if f.size != titleFits[0].size || len(lines) != 1 {
		t.Errorf("set at %vpx in %d line(s), want the largest size", f.size, len(lines))
	}
}

// The tallest title each size allows, above a footer, stays clear of the mark.
func TestTitleClearsMark(t *testing.T) {
	const clearance = 40
	for _, fit := range titleFits {
		f, err := newFace(newsreaderTTF, fit.size, titleTracking)
		if err != nil {
			t.Fatal(err)
		}
		firstBaseline := Height - margin - footerGap - (fit.lines-1)*f.lead()
		top := firstBaseline - f.Metrics().CapHeight.Ceil()
		if gap := top - (margin + markSize); gap < clearance {
			t.Errorf("%vpx × %d lines: %dpx below the mark, want at least %d", fit.size, fit.lines, gap, clearance)
		}
	}
}

func TestFooterChangesCard(t *testing.T) {
	a, _ := Render(Card{Title: "Hello"})
	b, _ := Render(Card{Title: "Hello", Footer: "Oct 6, 2026 · 4 min read"})
	if bytes.Equal(a, b) {
		t.Error("footer didn't change the card")
	}
	if blank, err := Render(Card{Title: "Hello", Footer: " "}); err != nil || !bytes.Equal(a, blank) {
		t.Errorf("blank footer: err %v, or drawn differently from none", err)
	}
}

// Real titles, from the shortest to the longest on the site, all fit whole:
// none is ellipsized, and none drops below 80px.
func TestRealTitlesFitWhole(t *testing.T) {
	for _, title := range []string{
		"Hello, world",
		"Anurag Pradhan",
		"Migrating 379,000 documents to a new format",
		`"It's extremely slow": the backend was 2% of it`,
		"Building an AI agent that streams, and stops when you ask",
		"Why an AI agent editing your document isn't like a colleague editing it",
	} {
		f, lines, err := fitTitle(title)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%vpx × %d: %q", f.size, len(lines), lines)
		if strings.Join(lines, " ") != title || f.size < 80 {
			t.Errorf("%q set at %vpx as %q, want it whole at 80px or more", title, f.size, lines)
		}
	}
}

// The paper: one colour to the card's edges and corners, and the two rules
// across its top and foot, ruleWeight thick, in the hairline; not down the
// sides.
func TestPaper(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, Width, Height))
	drawPaper(img)
	at := func(x, y int) color.RGBA { return img.RGBAAt(x, y) }
	for _, p := range []image.Point{{Width / 2, Height / 2}, {0, 0}, {Width - 1, Height - 1}, {inset, Height / 2}, {Width - inset - 1, Height / 2}} {
		if got := at(p.X, p.Y); got != paper {
			t.Errorf("%v = %v, want the paper %v: no mat, no edges", p, got, paper)
		}
	}
	for _, r := range ruleRows {
		for _, x := range []int{inset, Width / 2, Width - inset - 1} {
			thick := 0
			for y := r.Min.Y - 3; y < r.Max.Y+3; y++ {
				if at(x, y) == hairline {
					thick++
				}
			}
			if thick != ruleWeight {
				t.Errorf("rule %v at x %d: %dpx of the hairline, want %d", r, x, thick, ruleWeight)
			}
		}
		// The rule stops at its ends: paper beyond them.
		for _, x := range []int{inset - 1, Width - inset} {
			if got := at(x, r.Min.Y); got != paper {
				t.Errorf("past the rule's end at x %d = %v, want the paper", x, got)
			}
		}
	}
}

// One paper, no marks: on a whole rendered card, every pixel outside the
// text's box is the paper or a rule's hairline. The accent appears only in
// the favicon's tile, inside that box.
func TestNoMarks(t *testing.T) {
	b, err := Render(Card{Title: "Hello, world", Footer: "Oct 6, 2026 · 4 min read"})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	// The mark, the title and the footer, with room for glyphs that
	// overhang their advance.
	content := image.Rect(margin-8, margin-8, Width-margin+8, Height-margin+24)
	onRule := func(p image.Point) bool { return p.In(ruleRows[0]) || p.In(ruleRows[1]) }
	paperC, hairC, accentC := color.RGBAModel.Convert(paper), color.RGBAModel.Convert(hairline), color.RGBAModel.Convert(accent)
	for y := 0; y < Height; y++ {
		for x := 0; x < Width; x++ {
			p := image.Pt(x, y)
			got := color.RGBAModel.Convert(img.At(x, y))
			if !p.In(content) && got == accentC {
				t.Fatalf("(%d,%d) is the accent: a mark outside the text", x, y)
			}
			if p.In(content) {
				continue
			}
			want := paperC
			if onRule(p) {
				want = hairC
			}
			if got != want {
				t.Fatalf("(%d,%d) = %v, want %v", x, y, got, want)
			}
		}
	}
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
