package publishing

import (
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
	"strings"
	"time"

	"anuragpradhan.dev/backend/internal/browser"
	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/render"
)

// MaxDiagramSource caps one mermaid block's source.
const MaxDiagramSource = 64 << 10

// MissingDiagrams lists the mermaid blocks in a post's body that have no
// stored drawing yet, each once, in order.
func (p *Publisher) MissingDiagrams(ctx context.Context, slug string, body []byte) ([]string, error) {
	if !frontmatter.ValidSlug(slug) {
		return nil, &InvalidError{fmt.Errorf("slug %q must be lowercase words joined by hyphens", slug)}
	}
	missing := []string{}
	for _, src := range render.MermaidBlocks(body) {
		ok, err := p.Bucket.Exists(ctx, render.DiagramKey(slug, src))
		if err != nil {
			return nil, err
		}
		if !ok {
			missing = append(missing, src)
		}
	}
	return missing, nil
}

// PutDiagram stores one diagram's drawings, light and dark, under the key
// its source gives. Both are cleaned first (render.CleanSVG); one that
// fails is refused, and the diagram stays a code block.
func (p *Publisher) PutDiagram(ctx context.Context, slug, source, light, dark string) error {
	if !frontmatter.ValidSlug(slug) {
		return &InvalidError{fmt.Errorf("slug %q must be lowercase words joined by hyphens", slug)}
	}
	if strings.TrimSpace(source) == "" || len(source) > MaxDiagramSource {
		return &InvalidError{fmt.Errorf("a diagram's source must be 1 byte to %d KB", MaxDiagramSource>>10)}
	}
	var d render.Diagram
	var err error
	if d.Light, err = render.CleanSVG(light); err != nil {
		return &InvalidError{fmt.Errorf("light drawing: %w", err)}
	}
	if d.Dark, err = render.CleanSVG(dark); err != nil {
		return &InvalidError{fmt.Errorf("dark drawing: %w", err)}
	}
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return p.Bucket.Put(ctx, render.DiagramKey(slug, source), "application/json", data)
}

// ── drawing without an editor ─────────────────────────────────────────────
//
// A post saved over MCP or with the CLI has no editor open to draw its
// diagrams. Drawing loads the site's /draw-diagrams page in a browser
// (internal/browser: Cloudflare, or a local Chrome); the page asks the API
// which of the post's diagrams have no drawing, draws them with the same
// code the editor uses (frontend/src/lib/diagram.ts), and leaves the
// results in the page as base64 JSON on #diagrams-done. Drawing reads them
// back out and stores each through PutDiagram, which checks them as it
// checks the editor's.
//
// The page is opened with a token: the slug, an expiry and an HMAC of both
// under the admin token, which the site holds too
// (frontend/src/lib/print.ts), so only this can open it.

// Drawing draws a post's missing diagrams in a browser.
type Drawing struct {
	Pub     *Publisher
	Browser browser.Loader
	// SiteURL is the site's address, which the browser loads.
	SiteURL string
	// Secret signs the page's token: the admin token.
	Secret string
	// Now is the clock for token expiry; nil means time.Now.
	Now func() time.Time
}

// DrawTimeout bounds one drawing, the browser's page load included.
const DrawTimeout = 45 * time.Second

// drawTokenTTL is how long the page's link works.
const drawTokenTTL = 5 * time.Minute

// DrawToken is what the site checks before showing slug's drawing page.
// Kept in step with frontend/src/lib/print.ts; TestDrawTokenMatchesSite
// pins both to the same value.
func DrawToken(secret, slug string, expires int64) string {
	e := strconv.FormatInt(expires, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("diagrams-draw:" + slug + ":" + e))
	return slug + "." + e + "." + hex.EncodeToString(mac.Sum(nil))[:32]
}

// DrawURL is the page the browser loads for slug.
func (d *Drawing) DrawURL(slug string) string {
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	return d.SiteURL + "/draw-diagrams?token=" + url.QueryEscape(DrawToken(d.Secret, slug, now().Add(drawTokenTTL).Unix()))
}

// DiagramFailure is one diagram that wasn't drawn, and why.
type DiagramFailure struct {
	Source string
	Error  string
}

// Brief is the start of the diagram's source on one line, to name it by.
func (f DiagramFailure) Brief() string {
	var lines []string
	for _, l := range strings.Split(f.Source, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	s := []rune(strings.Join(lines, "; "))
	if len(s) > 60 {
		return string(s[:59]) + "…"
	}
	return string(s)
}

// Drawn is how a drawing went.
type Drawn struct {
	// Missing is how many diagrams had no drawing beforehand.
	Missing int
	Drawn   int
	Failed  []DiagramFailure
}

var drawnRE = regexp.MustCompile(`data-diagrams="([A-Za-z0-9+/=]*)"`)

// Draw draws and stores every diagram in body that has no drawing yet. An
// error means nothing was drawn (the browser failed, or the page didn't
// finish); a diagram that doesn't parse is a Failed entry instead.
func (d *Drawing) Draw(ctx context.Context, slug string, body []byte) (Drawn, error) {
	missing, err := d.Pub.MissingDiagrams(ctx, slug, body)
	if err != nil || len(missing) == 0 {
		return Drawn{}, err
	}
	out := Drawn{Missing: len(missing)}
	ctx, cancel := context.WithTimeout(ctx, DrawTimeout)
	defer cancel()
	html, err := d.Browser.Content(ctx, d.DrawURL(slug), "#diagrams-done")
	if err != nil {
		return out, err
	}
	m := drawnRE.FindStringSubmatch(html)
	if m == nil {
		return out, errors.New("the drawing page didn't finish")
	}
	raw, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil {
		return out, fmt.Errorf("the drawing page's results: %w", err)
	}
	var results []struct {
		Source string `json:"source"`
		Light  string `json:"light"`
		Dark   string `json:"dark"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(raw, &results); err != nil {
		return out, fmt.Errorf("the drawing page's results: %w", err)
	}
	bySource := map[string]int{}
	for i, r := range results {
		bySource[r.Source] = i
	}
	for _, src := range missing {
		i, ok := bySource[src]
		switch {
		case !ok:
			// The post changed between the save and the page loading it.
			out.Failed = append(out.Failed, DiagramFailure{src, "the drawing page didn't have it"})
		case results[i].Error != "":
			out.Failed = append(out.Failed, DiagramFailure{src, results[i].Error})
		default:
			if err := d.Pub.PutDiagram(ctx, slug, src, results[i].Light, results[i].Dark); err != nil {
				out.Failed = append(out.Failed, DiagramFailure{src, err.Error()})
				continue
			}
			out.Drawn++
		}
	}
	return out, nil
}
