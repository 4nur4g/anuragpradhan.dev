package og

import (
	"bytes"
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
	f, err := newFace(funnelTTF, 64, -0.02)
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
		f, err := newFace(funnelTTF, fit.size, -0.02)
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
