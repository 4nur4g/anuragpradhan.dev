// Package publishing writes posts to the bucket and the database. The
// publisher CLI and the API's admin routes both go through it, so a post
// saved from the browser is stored exactly as one published from a file.
package publishing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"mime"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/imagesize"
	"anuragpradhan.dev/backend/internal/og"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/store"
)

// Bucket is the subset of *storage.Client publishing needs.
type Bucket interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	Get(ctx context.Context, key string) ([]byte, error)
	Exists(ctx context.Context, key string) (bool, error)
}

// Store is the subset of *store.Store publishing needs.
type Store interface {
	GetAny(ctx context.Context, slug string) (store.Post, error)
	Save(ctx context.Context, p store.Post, expected int) (int, error)
	// CheckTags refuses tags that aren't on the managed tag list (a
	// *store.UnknownTagsError), unless the post already carries them.
	CheckTags(ctx context.Context, slug string, tags []string) error
}

// Publisher saves posts.
type Publisher struct {
	Bucket Bucket
	Store  Store
}

// Draft is a post ready to save. Body refers to images by their uploaded
// names (diagram.3f2a9c1d.png?w=…&h=…); Images are uploaded first, so a
// draft can bring its own (the CLI's local files) or rely on ones uploaded
// earlier (the web editor's).
type Draft struct {
	Meta   frontmatter.Meta
	Body   []byte
	Images []Image
}

// Image is one object to upload beside a post.
type Image struct {
	Key, ContentType string
	Data             []byte
}

// InvalidError lists what's wrong with a draft, in words meant for its author.
type InvalidError struct{ Err error }

func (e *InvalidError) Error() string { return e.Err.Error() }
func (e *InvalidError) Unwrap() error { return e.Err }

// Save writes a draft in dependency order: images, the share card, the body,
// then the row that makes it visible. The body gets a key of its own per
// version (posts/<slug>/<hash>.md), so a save that loses a conflict leaves
// only an unreferenced object, never a live row pointing at a body that
// isn't its own. Earlier versions stay in the bucket as history.
//
// expected is the revision the caller loaded, as for store.Store.Save; a
// stale one returns store.ErrConflict.
func (p *Publisher) Save(ctx context.Context, d Draft, expected int, via string) (int, error) {
	if err := d.Meta.Validate(); err != nil {
		return 0, &InvalidError{err}
	}
	// Every save path comes through here, the CLI's included, so none can
	// give a post a tag that isn't on the list.
	var unknown *store.UnknownTagsError
	if err := p.Store.CheckTags(ctx, d.Meta.Slug, d.Meta.Tags); errors.As(err, &unknown) {
		return 0, &InvalidError{err}
	} else if err != nil {
		return 0, err
	}
	if err := p.checkImages(ctx, d); err != nil {
		return 0, err
	}

	ogImage, err := CardImage(d.Meta, ReadingTime(d.Body))
	if err != nil {
		return 0, err
	}

	for _, img := range append(d.Images, ogImage) {
		if err := p.Bucket.Put(ctx, img.Key, img.ContentType, img.Data); err != nil {
			return 0, err
		}
	}
	key := BodyKey(d.Meta.Slug, d.Body)
	if err := p.Bucket.Put(ctx, key, "text/markdown; charset=utf-8", d.Body); err != nil {
		return 0, err
	}

	return p.Store.Save(ctx, store.Post{
		Slug:        d.Meta.Slug,
		Title:       d.Meta.Title,
		Description: d.Meta.Description,
		Tags:        d.Meta.Tags,
		R2Key:       key,
		ReadingTime: ReadingTime(d.Body),
		Status:      d.Meta.Status,
		PublishedAt: d.Meta.PublishedAt,
		OGKey:       ogImage.Key,
		EditedVia:   via,
	}, expected)
}

// checkImages makes sure every image the body references is either in the
// draft or already in the bucket, so a typo can't publish a broken image.
// Unchanged reports whether saving d would store what's already there: the
// same title, description, tags, status, date, body and share card, last
// saved from a file, with the body, card and images all still in the
// bucket. The local seed (cmd/publish --env local) skips such posts, so
// running it twice changes nothing.
func (p *Publisher) Unchanged(ctx context.Context, d Draft) (bool, error) {
	cur, err := p.Store.GetAny(ctx, d.Meta.Slug)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	card, err := CardImage(d.Meta, ReadingTime(d.Body))
	if err != nil {
		return false, err
	}
	same := cur.EditedVia == "cli" &&
		cur.Title == d.Meta.Title &&
		cur.Description == d.Meta.Description &&
		slices.Equal(cur.Tags, d.Meta.Tags) &&
		cur.Status == d.Meta.Status &&
		sameTime(cur.PublishedAt, d.Meta.PublishedAt) &&
		cur.R2Key == BodyKey(d.Meta.Slug, d.Body) &&
		cur.OGKey == card.Key
	if !same {
		return false, nil
	}
	keys := []string{cur.R2Key, cur.OGKey}
	for _, img := range d.Images {
		keys = append(keys, img.Key)
	}
	for _, key := range keys {
		ok, err := p.Bucket.Exists(ctx, key)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func (p *Publisher) checkImages(ctx context.Context, d Draft) error {
	queued := map[string]bool{}
	for _, img := range d.Images {
		queued[img.Key] = true
	}
	var missing []string
	for _, dest := range render.LocalImages(d.Body) {
		u, err := url.Parse(dest)
		if err != nil {
			missing = append(missing, dest)
			continue
		}
		key := render.ImageKey(d.Meta.Slug, u.Path)
		if queued[key] {
			continue
		}
		ok, err := p.Bucket.Exists(ctx, key)
		if err != nil {
			return err
		}
		if !ok {
			missing = append(missing, dest)
		}
	}
	if len(missing) > 0 {
		return &InvalidError{fmt.Errorf("images not uploaded: %s", strings.Join(missing, ", "))}
	}
	return nil
}

// BodyKey names one version of a post's markdown by its content.
func BodyKey(slug string, body []byte) string {
	sum := sha256.Sum256(body)
	return "posts/" + slug + "/" + hex.EncodeToString(sum[:4]) + ".md"
}

// HashedName turns "./images/diagram.png" into "diagram.3f2a9c1d.png", using
// the first 8 hex digits of the content's SHA-256. Editing an image changes
// its name, so browser and CDN caches can't serve the old one.
func HashedName(dest string, data []byte) string {
	sum := sha256.Sum256(data)
	base := path.Base(dest)
	ext := path.Ext(base)
	return strings.TrimSuffix(base, ext) + "." + hex.EncodeToString(sum[:4]) + ext
}

var hashedName = regexp.MustCompile(`^(.+)\.[0-9a-f]{8}(\.[A-Za-z0-9]+)$`)

// UnhashedName undoes HashedName: "diagram.3f2a9c1d.png" → "diagram.png".
// ok is false for a name HashedName didn't produce.
func UnhashedName(name string) (string, bool) {
	m := hashedName.FindStringSubmatch(name)
	if m == nil {
		return name, false
	}
	return m[1] + m[2], true
}

// IsHashedName reports whether name looks like HashedName's output.
func IsHashedName(name string) bool {
	_, ok := UnhashedName(path.Base(name))
	return ok
}

// Ref is how a body refers to an uploaded image: its hashed name plus the
// "?w=&h=" size hint the renderer turns into width and height attributes.
// It returns the bare name when the size can't be read.
func Ref(name string, data []byte) (string, bool) {
	w, h, ok := imagesize.Size(data, path.Ext(name))
	if !ok {
		return name, false
	}
	return name + "?w=" + strconv.Itoa(w) + "&h=" + strconv.Itoa(h), true
}

// RewriteImages replaces image destinations in a markdown body: inline
// ![alt](old) and reference-style [id]: old.
func RewriteImages(body []byte, from, to string) []byte {
	body = bytes.ReplaceAll(body, []byte("]("+from), []byte("]("+to))
	return bytes.ReplaceAll(body, []byte("]: "+from), []byte("]: "+to))
}

// ContentType guesses an image's MIME type from its name.
func ContentType(name string) string {
	if ct := mime.TypeByExtension(strings.ToLower(path.Ext(name))); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

// ReadingTime estimates minutes at 200 words a minute, minimum one.
func ReadingTime(body []byte) int {
	return max(1, int(math.Ceil(float64(len(bytes.Fields(body)))/200)))
}

// CardImage draws a post's share card, named after its content.
func CardImage(m frontmatter.Meta, minutes int) (Image, error) {
	card, err := og.Render(Card(m, minutes))
	if err != nil {
		return Image{}, fmt.Errorf("og card: %w", err)
	}
	return Image{Key: render.ImageKey(m.Slug, HashedName("og.png", card)), ContentType: "image/png", Data: card}, nil
}

// Card is a post's share card: its title, then its date and reading time.
// The description stays off it, since apps print that under the card.
// Dates are stored as if UTC (see store.Store), so that's how one is read:
// a card drawn here and one drawn by a machine in another zone match.
func Card(m frontmatter.Meta, minutes int) og.Card {
	footer := fmt.Sprintf("%d min read", minutes)
	if m.PublishedAt != nil {
		footer = m.PublishedAt.UTC().Format("Jan 2, 2006") + " · " + footer
	}
	return og.Card{Title: m.Title, Footer: footer}
}

// MaxImageBytes caps one uploaded image.
const MaxImageBytes = 10 << 20

var uploadExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".svg": true}

// UploadImage stores an image for a post and returns the reference to put in
// its markdown. filename only supplies the readable part of the name and
// the extension; "" names a pasted image after the current time.
func (p *Publisher) UploadImage(ctx context.Context, slug, filename string, data []byte) (string, error) {
	if !frontmatter.ValidSlug(slug) {
		return "", &InvalidError{fmt.Errorf("slug %q must be lowercase words joined by hyphens", slug)}
	}
	if len(data) > MaxImageBytes {
		return "", &InvalidError{fmt.Errorf("image is over %d MB", MaxImageBytes>>20)}
	}
	ext := strings.ToLower(path.Ext(filename))
	if !uploadExt[ext] {
		return "", &InvalidError{errors.New("images must be PNG, JPEG, GIF, WebP or SVG")}
	}
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	stem := strings.TrimSuffix(path.Base(filename), path.Ext(filename))
	// An Excalidraw drawing keeps ".excalidraw" in its name, which is how the
	// renderer knows to invert it on a dark page. A drawing exported as
	// plain "flow.svg" is recognised by the marker Excalidraw writes into it.
	excalidraw := ext == ".svg" && (strings.HasSuffix(strings.ToLower(stem), ".excalidraw") || IsExcalidrawSVG(data))
	if excalidraw && strings.HasSuffix(strings.ToLower(stem), ".excalidraw") {
		stem = stem[:len(stem)-len(".excalidraw")]
	}
	base := CleanName(stem)
	if base == "" || base == "image" {
		base = "image-" + time.Now().UTC().Format("20060102-150405")
	}
	if excalidraw {
		base += ".excalidraw"
	}

	name := HashedName(base+ext, data)
	ref, ok := Ref(name, data)
	if !ok {
		// Every format above has a readable size, so this isn't an image.
		return "", &InvalidError{fmt.Errorf("%s isn't a readable image", filename)}
	}
	if err := p.Bucket.Put(ctx, render.ImageKey(slug, name), ContentType(name), data); err != nil {
		return "", err
	}
	return ref, nil
}

// IsExcalidrawSVG reports whether an SVG was exported from Excalidraw.
func IsExcalidrawSVG(data []byte) bool {
	return bytes.Contains(data, []byte("svg-source:excalidraw")) ||
		bytes.Contains(data, []byte("application/vnd.excalidraw+json"))
}

var notNameChars = regexp.MustCompile(`[^a-z0-9]+`)

// CleanName reduces a filename to lowercase words joined by hyphens.
func CleanName(s string) string {
	return strings.Trim(notNameChars.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// GuardCLI decides the revision a CLI publish may overwrite. A post last
// saved by the CLI is simply overwritten: its file is the source. A post
// last saved anywhere else (the browser, or through MCP) is overwritten only
// if the file was pulled after that save (its frontmatter revision
// matches), or with force.
func (p *Publisher) GuardCLI(ctx context.Context, m frontmatter.Meta, force bool) (int, error) {
	cur, err := p.Store.GetAny(ctx, m.Slug)
	if errors.Is(err, store.ErrNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if cur.EditedVia != "cli" && !force && m.Revision != cur.Revision {
		where := "in the browser"
		if cur.EditedVia == "mcp" {
			where = "through MCP"
		}
		return 0, fmt.Errorf("last edited %s (revision %d; this file says %d). "+
			"Pull it first with --pull %s, or overwrite with --force", where, cur.Revision, m.Revision, m.Slug)
	}
	return cur.Revision, nil
}

// Pulled is a post as stored, for writing back to a file.
type Pulled struct {
	Meta   frontmatter.Meta
	Body   []byte
	Images []PulledImage
}

// PulledImage is one image the body references.
type PulledImage struct {
	Dest string // as written in the body, size hint included
	Name string // the uploaded name: diagram.3f2a9c1d.png
	Data []byte
}

// Pull reads a post's current metadata, markdown and images.
func (p *Publisher) Pull(ctx context.Context, slug string) (Pulled, error) {
	post, err := p.Store.GetAny(ctx, slug)
	if err != nil {
		return Pulled{}, err
	}
	body, err := p.Bucket.Get(ctx, post.R2Key)
	if err != nil {
		return Pulled{}, err
	}
	out := Pulled{
		Meta: frontmatter.Meta{
			Slug: post.Slug, Title: post.Title, Description: post.Description, Tags: post.Tags,
			Status: post.Status, PublishedAt: post.PublishedAt, Revision: post.Revision,
		},
		Body: body,
	}
	for _, dest := range render.LocalImages(body) {
		u, err := url.Parse(dest)
		if err != nil {
			continue
		}
		data, err := p.Bucket.Get(ctx, render.ImageKey(slug, u.Path))
		if err != nil {
			return Pulled{}, fmt.Errorf("image %s: %w", dest, err)
		}
		out.Images = append(out.Images, PulledImage{Dest: dest, Name: path.Base(u.Path), Data: data})
	}
	return out, nil
}
