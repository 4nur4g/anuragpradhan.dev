// Command publish uploads posts to R2 and registers them in Postgres.
//
//	go run ./cmd/publish --env staging ../posts/my-post.md
//	go run ./cmd/publish --env production ../posts/*.md
//	go run ./cmd/publish --env production --dry-run ../posts/my-post.md
//
// Each file is an independent upsert: posts not named are never touched,
// and nothing is ever deleted.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"math"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"anuragpradhan.dev/backend/internal/config"
	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/imagesize"
	"anuragpradhan.dev/backend/internal/og"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
)

// Env files per target. They override the shell environment on purpose, so
// a DATABASE_URL left exported in your shell can't redirect a production
// publish into the wrong database.
var envFiles = map[string][]string{
	"staging":    {".env", ".env.r2"},
	"production": {".env.r2.production"},
}

func main() {
	env := flag.String("env", "staging", "target: staging | production")
	dryRun := flag.Bool("dry-run", false, "parse and report; write nothing")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: publish [--env staging|production] [--dry-run] post.md [post.md ...]")
		flag.PrintDefaults()
	}
	flag.Parse()

	if err := run(*env, *dryRun, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "publish:", err)
		os.Exit(1)
	}
}

func run(env string, dryRun bool, paths []string) error {
	files, ok := envFiles[env]
	if !ok {
		return fmt.Errorf("unknown --env %q (want staging or production)", env)
	}
	if len(paths) == 0 {
		flag.Usage()
		return fmt.Errorf("no post files given")
	}

	// Parse and validate everything before writing anything, so one bad file
	// doesn't leave a half-published batch.
	posts := make([]post, 0, len(paths))
	for _, path := range paths {
		p, err := load(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		posts = append(posts, p)
	}

	if dryRun {
		for _, p := range posts {
			fmt.Printf("[dry-run] %-11s %-40s %d image(s) + og card → %s\n", p.meta.Status, p.meta.Slug, len(p.images), env)
		}
		return nil
	}

	if err := config.LoadEnvFiles(true, files...); err != nil {
		return err
	}
	cfg, err := config.FromEnv()
	if err != nil {
		return fmt.Errorf("%w (looked in %s)", err, strings.Join(files, ", "))
	}

	ctx := context.Background()
	bucket := storage.New(cfg.R2)
	db, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		return err
	}

	for _, p := range posts {
		if err := publish(ctx, bucket, db, p); err != nil {
			return fmt.Errorf("%s: %w", p.path, err)
		}
		fmt.Printf("published %-11s %-40s %d image(s) + og card → %s (%s)\n",
			p.meta.Status, p.meta.Slug, len(p.images), env, cfg.R2.Bucket)
	}
	return nil
}

type post struct {
	path   string
	meta   frontmatter.Meta
	body   []byte
	images []image
	og     image // the post's share card, uploaded beside its images
}

type image struct {
	key, contentType string
	data             []byte
}

func load(path string) (post, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return post{}, err
	}
	meta, body, err := frontmatter.Parse(raw)
	if err != nil {
		return post{}, err
	}
	if meta.Slug == "" {
		meta.Slug = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	if err := meta.Validate(); err != nil {
		return post{}, err
	}

	p := post{path: path, meta: meta}
	uploaded := map[string]bool{}
	for _, dest := range render.LocalImages(body) {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(path), filepath.FromSlash(dest)))
		if err != nil {
			return post{}, fmt.Errorf("image: %w", err)
		}

		// Name the upload after its content, so an edited image gets a new
		// URL instead of being masked by browser and CDN caches.
		name := hashedName(dest, data)

		// Carry the image's size to the renderer as a query hint, which it
		// turns into width/height attributes and strips from the URL.
		ref := name
		if w, h, ok := imagesize.Size(data, filepath.Ext(dest)); ok {
			ref += "?w=" + strconv.Itoa(w) + "&h=" + strconv.Itoa(h)
		} else {
			fmt.Fprintf(os.Stderr, "publish: %s: can't read the size of %s; it may shift the page as it loads\n", path, dest)
		}
		body = bytes.ReplaceAll(body, []byte("]("+dest), []byte("]("+ref))   // inline: ![alt](dest)
		body = bytes.ReplaceAll(body, []byte("]: "+dest), []byte("]: "+ref)) // reference: [id]: dest

		key := render.ImageKey(meta.Slug, name)
		if uploaded[key] {
			continue // same name and same bytes: already queued
		}
		uploaded[key] = true

		ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(dest)))
		if ct == "" {
			ct = "application/octet-stream"
		}
		p.images = append(p.images, image{key: key, contentType: ct, data: data})
	}
	p.body = body

	card, err := og.Render(og.Card{Title: meta.Title, Subtitle: subtitle(meta)})
	if err != nil {
		return post{}, fmt.Errorf("og card: %w", err)
	}
	p.og = image{key: render.ImageKey(meta.Slug, hashedName("og.png", card)), contentType: "image/png", data: card}
	return p, nil
}

// subtitle is the card's second line: the description, else the date.
func subtitle(m frontmatter.Meta) string {
	if m.Description != "" {
		return m.Description
	}
	if m.PublishedAt != nil {
		return m.PublishedAt.Format("Jan 2, 2006")
	}
	return ""
}

// hashedName turns "./images/diagram.png" into "diagram.3f2a9c1d.png", using
// the first 8 hex digits of the content's SHA-256.
func hashedName(dest string, data []byte) string {
	sum := sha256.Sum256(data)
	base := path.Base(dest)
	ext := path.Ext(base)
	return strings.TrimSuffix(base, ext) + "." + hex.EncodeToString(sum[:4]) + ext
}

// publish writes in dependency order: images, then the body, then the row
// that makes the post visible. A failure part-way leaves objects nothing
// references yet — harmless, and fixed by re-running — never a visible post
// pointing at a missing body.
func publish(ctx context.Context, bucket *storage.Client, db *store.Store, p post) error {
	for _, img := range append(p.images, p.og) {
		if err := bucket.Put(ctx, img.key, img.contentType, img.data); err != nil {
			return err
		}
	}

	key := "posts/" + p.meta.Slug + ".md"
	if err := bucket.Put(ctx, key, "text/markdown; charset=utf-8", p.body); err != nil {
		return err
	}

	return db.Upsert(ctx, store.Post{
		Slug:        p.meta.Slug,
		Title:       p.meta.Title,
		Description: p.meta.Description,
		Tags:        p.meta.Tags,
		R2Key:       key,
		ReadingTime: readingTime(p.body),
		Status:      p.meta.Status,
		PublishedAt: p.meta.PublishedAt,
		OGKey:       p.og.key,
	})
}

// readingTime estimates minutes at 200 words a minute, minimum one.
func readingTime(body []byte) int {
	return max(1, int(math.Ceil(float64(len(bytes.Fields(body)))/200)))
}
