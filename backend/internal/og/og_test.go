package og

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestRenderSizeAndDeterminism(t *testing.T) {
	c := Card{Title: "Hello, world", Subtitle: "A tour of everything a post on this site can do."}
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
