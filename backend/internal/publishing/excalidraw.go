package publishing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"anuragpradhan.dev/backend/internal/browser"
	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/storage"
)

// ── Excalidraw drawings made over MCP ─────────────────────────────────────
//
// Claude describes a drawing as Excalidraw elements (the "skeleton" format:
// shapes with labels, arrows that name what they join). The drawing is made
// in a browser, like the mermaid diagrams: the browser loads the site's
// /draw-excalidraw page, which expands the elements with Excalidraw's own
// library and exports an SVG with the scene embedded (so it opens again in
// Excalidraw) and a PNG preview, and leaves both on #excalidraw-done. The
// SVG becomes one of the post's images, named name.excalidraw.<hash>.svg,
// which readers get as a plain <img>, inverted on a dark page. The PNG goes
// back to Claude, so it can see what it drew.
//
// The elements are stored twice in the bucket: under their hash while the
// page draws them (the page reads them from there), and as the drawing's
// latest version with the image it made, for get_excalidraw. A drawing
// that fails leaves the latest version alone.

// Limits on one drawing.
const (
	MaxSceneBytes    = 256 << 10
	MaxSceneElements = 500
)

var drawingName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidDrawingName reports whether name can name a drawing: lowercase words
// joined by hyphens, as slugs are.
func ValidDrawingName(name string) bool { return len(name) <= 60 && drawingName.MatchString(name) }

// SceneKey is where the elements with hash wait for the drawing page.
func SceneKey(slug, name, hash string) string {
	return "scenes/" + slug + "/" + name + "." + hash + ".json"
}

// sceneLatestKey is where a drawing's latest elements and image are.
func sceneLatestKey(slug, name string) string { return "scenes/" + slug + "/" + name + ".json" }

// Scene is a drawing's latest version.
type Scene struct {
	// Elements are as Claude sent them (Excalidraw's skeleton format).
	Elements json.RawMessage `json:"elements"`
	// Ref is the image the post refers to, e.g.
	// flow.excalidraw.3f2a9c1d.svg?w=…&h=….
	Ref string `json:"ref"`
}

// Sketch is a drawing just made.
type Sketch struct {
	Ref string
	// PNG is a preview, up to 1200 px on its longer side.
	PNG []byte
}

// ExcalidrawToken is what the site checks before showing the drawing page
// for one version of a drawing. Kept in step with frontend/src/lib/print.ts;
// TestExcalidrawTokenMatchesSite pins both to the same value.
func ExcalidrawToken(secret, slug, name, hash string, expires int64) string {
	e := strconv.FormatInt(expires, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("excalidraw-draw:" + slug + ":" + name + ":" + hash + ":" + e))
	return slug + "." + name + "." + hash + "." + e + "." + hex.EncodeToString(mac.Sum(nil))[:32]
}

// checkElements checks a drawing's elements and returns them compacted.
func checkElements(elements json.RawMessage) ([]byte, error) {
	if len(elements) > MaxSceneBytes {
		return nil, &InvalidError{fmt.Errorf("the elements are over %d KB", MaxSceneBytes>>10)}
	}
	var list []map[string]any
	if err := json.Unmarshal(elements, &list); err != nil {
		return nil, &InvalidError{errors.New("elements must be a JSON array of Excalidraw elements")}
	}
	if len(list) == 0 {
		return nil, &InvalidError{errors.New("give at least one element")}
	}
	if len(list) > MaxSceneElements {
		return nil, &InvalidError{fmt.Errorf("at most %d elements", MaxSceneElements)}
	}
	// Excalidraw skips what it doesn't understand without a word, leaving a
	// drawing with pieces missing, so those are refused here instead.
	ids := map[string]bool{}
	for _, el := range list {
		if id, ok := el["id"].(string); ok && id != "" {
			ids[id] = true
		}
	}
	refers := func(i int, what string, v any) error {
		id, _ := v.(string)
		if id != "" && !ids[id] {
			return &InvalidError{fmt.Errorf("element %d: %s refers to id %q, which no element has", i+1, what, id)}
		}
		return nil
	}
	for i, el := range list {
		t, _ := el["type"].(string)
		if !elementTypes[t] {
			return nil, &InvalidError{fmt.Errorf("element %d: type %q isn't one of rectangle, ellipse, diamond, arrow, line, text, frame, freedraw", i+1, t)}
		}
		for _, end := range []string{"start", "end"} {
			if b, ok := el[end].(map[string]any); ok {
				if err := refers(i, end, b["id"]); err != nil {
					return nil, err
				}
			}
		}
		if kids, ok := el["children"].([]any); ok {
			for _, k := range kids {
				if err := refers(i, "children", k); err != nil {
					return nil, err
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, elements); err != nil {
		return nil, &InvalidError{err}
	}
	return buf.Bytes(), nil
}

// elementTypes are the elements a drawing may have. Images and embeds
// would pull in content from elsewhere.
var elementTypes = map[string]bool{
	"rectangle": true, "ellipse": true, "diamond": true, "arrow": true,
	"line": true, "text": true, "frame": true, "freedraw": true,
}

var sketchRE = regexp.MustCompile(`data-result="([A-Za-z0-9+/=]*)"`)

// Excalidraw draws elements as the post's drawing called name, stores it as
// one of the post's images, and returns it. Busy browsers are waited for,
// a few times. An InvalidError is the elements' fault.
func (d *Drawing) Excalidraw(ctx context.Context, slug, name string, elements json.RawMessage) (Sketch, error) {
	if !frontmatter.ValidSlug(slug) {
		return Sketch{}, &InvalidError{fmt.Errorf("slug %q must be lowercase words joined by hyphens", slug)}
	}
	if !ValidDrawingName(name) {
		return Sketch{}, &InvalidError{fmt.Errorf("name %q must be lowercase words joined by hyphens, up to 60 characters", name)}
	}
	scene, err := checkElements(elements)
	if err != nil {
		return Sketch{}, err
	}
	sum := sha256.Sum256(scene)
	hash := hex.EncodeToString(sum[:8])
	if err := d.Pub.Bucket.Put(ctx, SceneKey(slug, name, hash), "application/json", scene); err != nil {
		return Sketch{}, err
	}

	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	page := d.SiteURL + "/draw-excalidraw?token=" + url.QueryEscape(ExcalidrawToken(d.Secret, slug, name, hash, now().Add(drawTokenTTL).Unix()))
	ctx, cancel := context.WithTimeout(ctx, 2*DrawTimeout)
	defer cancel()
	var html string
	for try := 1; ; try++ {
		html, err = d.Browser.Content(ctx, page, "#excalidraw-done")
		var busy *browser.BusyError
		if !errors.As(err, &busy) || try == 4 {
			break
		}
		wait := min(max(busy.After, 2*time.Second), 12*time.Second)
		select {
		case <-ctx.Done():
			return Sketch{}, fmt.Errorf("the browser that draws is busy; try again in a minute (%w)", err)
		case <-time.After(wait):
		}
	}
	if err != nil {
		return Sketch{}, fmt.Errorf("drawing failed: %w", err)
	}
	m := sketchRE.FindStringSubmatch(html)
	if m == nil {
		return Sketch{}, errors.New("the drawing page didn't finish")
	}
	raw, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil {
		return Sketch{}, fmt.Errorf("the drawing page's result: %w", err)
	}
	var res struct {
		SVG   string `json:"svg"`
		PNG   string `json:"png"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return Sketch{}, fmt.Errorf("the drawing page's result: %w", err)
	}
	if res.Error != "" {
		return Sketch{}, &InvalidError{fmt.Errorf("excalidraw couldn't draw it: %s", res.Error)}
	}
	svg := []byte(res.SVG)
	if !IsExcalidrawSVG(svg) {
		return Sketch{}, errors.New("the drawing page didn't return an Excalidraw SVG")
	}
	png, err := base64.StdEncoding.DecodeString(res.PNG)
	if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
		return Sketch{}, errors.New("the drawing page's preview isn't a PNG")
	}
	ref, err := d.Pub.UploadImage(ctx, slug, name+".excalidraw.svg", svg)
	if err != nil {
		return Sketch{}, err
	}
	latest, err := json.Marshal(Scene{Elements: scene, Ref: ref})
	if err != nil {
		return Sketch{}, err
	}
	if err := d.Pub.Bucket.Put(ctx, sceneLatestKey(slug, name), "application/json", latest); err != nil {
		return Sketch{}, err
	}
	return Sketch{Ref: ref, PNG: png}, nil
}

// ExcalidrawScene returns the elements waiting under hash, for the drawing
// page; storage.ErrNotFound if there are none.
func (p *Publisher) ExcalidrawScene(ctx context.Context, slug, name, hash string) ([]byte, error) {
	if !frontmatter.ValidSlug(slug) || !ValidDrawingName(name) || !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(hash) {
		return nil, storage.ErrNotFound
	}
	return p.Bucket.Get(ctx, SceneKey(slug, name, hash))
}

// GetExcalidraw returns a drawing's latest version; storage.ErrNotFound if
// there's no drawing by that name.
func (p *Publisher) GetExcalidraw(ctx context.Context, slug, name string) (Scene, error) {
	if !frontmatter.ValidSlug(slug) || !ValidDrawingName(name) {
		return Scene{}, storage.ErrNotFound
	}
	b, err := p.Bucket.Get(ctx, sceneLatestKey(slug, name))
	if err != nil {
		return Scene{}, err
	}
	var s Scene
	if err := json.Unmarshal(b, &s); err != nil {
		return Scene{}, err
	}
	return s, nil
}
