package publishing

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"anuragpradhan.dev/backend/internal/browser"
	"anuragpradhan.dev/backend/internal/storage"
)

func TestExcalidrawTokenMatchesSite(t *testing.T) {
	// frontend/src/lib/print.test.ts pins the same value.
	got := ExcalidrawToken("test-secret", "my-post", "site-map", "0123456789abcdef", 1800000000)
	if got != "my-post.site-map.0123456789abcdef.1800000000.9a29a00f4c4cf96c0e6a160c5f4cce90" {
		t.Errorf("ExcalidrawToken = %s", got)
	}
}

const excalidrawSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 212 112" width="212" height="112"><!-- svg-source:excalidraw --><metadata><!-- payload-type:application/vnd.excalidraw+json --></metadata><rect x="16" y="16" width="180" height="80"/></svg>`

var onePixelPNG, _ = base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII=")

// sketcher is a browser that "draws" whatever the page was asked for, as
// the scene stored under the URL's hash. busy makes it answer busy first.
type sketcher struct {
	b     bucket
	busy  int
	calls int
	err   string
	urls  []string
}

func (s *sketcher) Content(_ context.Context, u, done string) (string, error) {
	s.calls++
	s.urls = append(s.urls, u)
	if done != "#excalidraw-done" {
		return "", errors.New("wrong element: " + done)
	}
	if s.busy > 0 {
		s.busy--
		return "", &browser.BusyError{After: time.Millisecond, Err: errors.New("busy")}
	}
	res := map[string]string{"svg": excalidrawSVG, "png": base64.StdEncoding.EncodeToString(onePixelPNG)}
	if s.err != "" {
		res = map[string]string{"error": s.err}
	}
	j, _ := json.Marshal(res)
	return `<div id="excalidraw-done" hidden="" data-result="` + base64.StdEncoding.EncodeToString(j) + `"></div>`, nil
}

type bucket interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
}

func TestExcalidraw(t *testing.T) {
	pub, b, _ := setup()
	ctx := context.Background()
	sk := &sketcher{b: b, busy: 1}
	now := time.Unix(1800000000, 0)
	d := &Drawing{Pub: pub, Browser: sk, SiteURL: "https://site.example", Secret: "test-secret", Now: func() time.Time { return now }}
	elements := json.RawMessage(`[ {"type":"rectangle","id":"a","x":0,"y":0,"width":180,"height":80,"label":{"text":"API"}} ]`)

	got, err := d.Excalidraw(ctx, "my-post", "site-map", elements)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Ref, "site-map.excalidraw.") || !strings.Contains(got.Ref, ".svg?w=212&h=112") || len(got.PNG) != len(onePixelPNG) {
		t.Errorf("Excalidraw = %q, %d-byte PNG", got.Ref, len(got.PNG))
	}
	if sk.calls != 2 {
		t.Errorf("browser called %d times, want a retry after busy", sk.calls)
	}
	u, _ := url.Parse(sk.urls[0])
	hash := strings.Split(u.Query().Get("token"), ".")[2]
	if u.Path != "/draw-excalidraw" || u.Query().Get("token") != ExcalidrawToken("test-secret", "my-post", "site-map", hash, now.Add(5*time.Minute).Unix()) {
		t.Errorf("loaded %s", sk.urls[0])
	}
	// The page reads the elements, compacted, from under their hash.
	scene, err := pub.ExcalidrawScene(ctx, "my-post", "site-map", hash)
	if err != nil || string(scene) != `[{"type":"rectangle","id":"a","x":0,"y":0,"width":180,"height":80,"label":{"text":"API"}}]` {
		t.Errorf("scene = %s, %v", scene, err)
	}
	// It's one of the post's images, inverted in dark mode by its name.
	if _, ok := b.objects["images/my-post/"+strings.Split(got.Ref, "?")[0]]; !ok {
		t.Errorf("image not stored: %v", got.Ref)
	}
	latest, err := pub.GetExcalidraw(ctx, "my-post", "site-map")
	if err != nil || latest.Ref != got.Ref || string(latest.Elements) != string(scene) {
		t.Errorf("GetExcalidraw = %+v, %v", latest, err)
	}

	// A drawing Excalidraw can't make is the elements' fault, and leaves the
	// latest version alone.
	sk.err = "Cannot read properties of undefined"
	_, err = d.Excalidraw(ctx, "my-post", "site-map", json.RawMessage(`[{"type":"arrow","x":0,"y":0}]`))
	var invalid *InvalidError
	if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "Cannot read") {
		t.Errorf("excalidraw error: %v", err)
	}
	if again, _ := pub.GetExcalidraw(ctx, "my-post", "site-map"); again.Ref != got.Ref {
		t.Error("a failed drawing replaced the latest version")
	}
	if _, err := pub.GetExcalidraw(ctx, "my-post", "nothing"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("missing drawing: %v", err)
	}
}

func TestExcalidrawRefuses(t *testing.T) {
	pub, b, _ := setup()
	d := &Drawing{Pub: pub, Browser: &sketcher{b: b}, SiteURL: "https://site.example", Secret: "s"}
	many := "[" + strings.Repeat(`{"type":"rectangle"},`, MaxSceneElements) + `{"type":"rectangle"}]`
	for name, c := range map[string]struct{ slug, name, elements string }{
		"bad slug":     {"Bad Slug", "x", `[{"type":"text"}]`},
		"bad name":     {"p", "Site Map", `[{"type":"text"}]`},
		"not array":    {"p", "x", `{"type":"text"}`},
		"empty":        {"p", "x", `[]`},
		"no type":      {"p", "x", `[{"x":1}]`},
		"image":        {"p", "x", `[{"type":"image","fileId":"f"}]`},
		"embeddable":   {"p", "x", `[{"type":"embeddable","link":"https://evil.example"}]`},
		"too many":     {"p", "x", many},
		"unknown type": {"p", "x", `[{"type":"hexagon"}]`},
		"missing end":  {"p", "x", `[{"type":"rectangle","id":"a"},{"type":"arrow","start":{"id":"a"},"end":{"id":"b"}}]`},
		"missing kid":  {"p", "x", `[{"type":"frame","children":["a"]}]`},
		"too big":      {"p", "x", `[{"type":"text","text":"` + strings.Repeat("x", MaxSceneBytes) + `"}]`},
	} {
		var invalid *InvalidError
		if _, err := d.Excalidraw(context.Background(), c.slug, c.name, json.RawMessage(c.elements)); !errors.As(err, &invalid) {
			t.Errorf("%s: %v, want InvalidError", name, err)
		}
	}
	if _, err := pub.ExcalidrawScene(context.Background(), "p", "x", "../../etc"); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("odd hash: %v", err)
	}
}
