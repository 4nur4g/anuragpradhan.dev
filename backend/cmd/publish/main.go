// Command publish uploads posts to R2 and registers them in Postgres.
//
//	go run ./cmd/publish --env staging ../posts/my-post.md
//	go run ./cmd/publish --env production ../posts/*.md
//	go run ./cmd/publish --env production --dry-run ../posts/my-post.md
//	go run ./cmd/publish --env production --purge-only
//
//	go run ./cmd/publish --env production --pull my-post
//	go run ./cmd/publish --env production --pull-all
//	go run ./cmd/publish --env production --redraw-cards
//
//	go run ./cmd/publish --env local ../seed/posts/*.md
//
// Each file is an independent upsert: posts not named are never touched,
// and nothing is ever deleted. A post last saved in the browser is only
// overwritten by a file pulled after that save (or with --force). A production publish then purges Cloudflare's
// cached pages, so the change shows at once; --purge-only does just that,
// for after a deploy. --pull-all writes every post, drafts included, into
// --out: the git backup (infra/mac-mini/backup-posts.sh). --redraw-cards redraws every post's share card, for
// after internal/og changes.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"anuragpradhan.dev/backend/internal/config"
	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
)

// Env files per target. They override the shell environment on purpose, so
// a DATABASE_URL left exported in your shell can't redirect a production
// publish into the wrong database.
// local reads none: it must never pick up .env.r2's staging bucket.
var envFiles = map[string][]string{
	"local":      {},
	"staging":    {".env", ".env.r2"},
	"production": {".env.r2.production"},
}

// loadConfig reads env's files over the shell environment and returns the
// settings, refusing a local target that isn't on this machine. Nothing is
// contacted.
func loadConfig(env string) (config.Config, error) {
	files, ok := envFiles[env]
	if !ok {
		return config.Config{}, unknownEnv(env)
	}
	if err := config.LoadEnvFiles(true, files...); err != nil {
		return config.Config{}, err
	}
	where := "looked in " + strings.Join(files, ", ")
	if len(files) == 0 {
		where = "--env local reads only the shell's environment"
	}
	cfg, err := config.FromEnv()
	if err != nil {
		return config.Config{}, fmt.Errorf("%w (%s)", err, where)
	}
	if env == "local" {
		if err := checkLocal(cfg); err != nil {
			return config.Config{}, err
		}
	}
	return cfg, nil
}

func unknownEnv(env string) error {
	return fmt.Errorf("unknown --env %q (want local, staging or production)", env)
}

// localHosts are the hosts --env local accepts: this machine, and the
// service names of docker-compose.yml's network.
var localHosts = []string{"localhost", "127.0.0.1", "::1", "db", "r2"}

// checkLocal refuses a database or bucket that isn't local.
func checkLocal(cfg config.Config) error {
	var bad []string
	for _, t := range []struct{ name, value string }{
		{"DATABASE_URL", cfg.DatabaseURL},
		{"R2_ENDPOINT", cfg.R2.Endpoint},
	} {
		if !isLocalURL(t.value) {
			bad = append(bad, fmt.Sprintf("%s points at %s", t.name, hostOf(t.value)))
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("--env local is only for the stack on this machine, but %s; refusing", strings.Join(bad, " and "))
	}
	return nil
}

// isLocalURL reports whether raw is a URL whose host is one of localHosts.
// Anything it can't read as a URL (a key=value database DSN) isn't.
func isLocalURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return slices.Contains(localHosts, strings.ToLower(u.Hostname()))
}

// hostOf names a URL's host for an error message, never its password.
func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return fmt.Sprintf("%q", u.Hostname())
	}
	return "something that isn't a URL"
}

func main() {
	env := flag.String("env", "staging", "target: local | staging | production")
	dryRun := flag.Bool("dry-run", false, "parse and report; write nothing")
	purgeOnly := flag.Bool("purge-only", false, "only purge Cloudflare's cached pages (production; run after a deploy)")
	force := flag.Bool("force", false, "overwrite posts edited in the browser since this file was pulled")
	pull := flag.String("pull", "", "write the stored version of this `slug` back to a file")
	pullAll := flag.Bool("pull-all", false, "write every stored post, drafts included, back to files (the git backup)")
	outDir := flag.String("out", "../posts", "directory --pull and --pull-all write into")
	redraw := flag.Bool("redraw-cards", false, "redraw every post's share card (after changing internal/og)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: publish [--env local|staging|production] [--dry-run] [--force] post.md [post.md ...]")
		fmt.Fprintln(os.Stderr, "       publish --env production --pull my-post")
		fmt.Fprintln(os.Stderr, "       publish --env production --pull-all [--out ../posts]")
		fmt.Fprintln(os.Stderr, "       publish --env production --purge-only")
		fmt.Fprintln(os.Stderr, "       publish --env production [--dry-run] --redraw-cards")
		flag.PrintDefaults()
	}
	flag.Parse()

	var err error
	switch {
	case *pull != "" && *pullAll:
		err = errors.New("use --pull or --pull-all, not both")
	case *pull != "" || *pullAll:
		if *dryRun || *purgeOnly || *redraw || flag.NArg() > 0 {
			err = errors.New("--pull and --pull-all take no post files, --dry-run, --purge-only or --redraw-cards")
		} else {
			err = runPull(*env, *pull, *pullAll, *outDir, *force)
		}
	case *redraw:
		if *purgeOnly || *force || flag.NArg() > 0 {
			err = errors.New("--redraw-cards takes no post files, --force or --purge-only")
		} else {
			err = runRedrawCards(*env, *dryRun)
		}
	case *purgeOnly:
		err = runPurgeOnly(*env, *dryRun, flag.Args())
	default:
		err = run(*env, *dryRun, *force, flag.Args())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "publish:", err)
		os.Exit(1)
	}
}

func run(env string, dryRun, force bool, paths []string) error {
	if _, ok := envFiles[env]; !ok {
		return unknownEnv(env)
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
			fmt.Printf("[dry-run] %-11s %-40s %d image(s) + og card → %s\n", p.draft.Meta.Status, p.draft.Meta.Slug, len(p.draft.Images), env)
		}
		return nil
	}

	cfg, err := loadConfig(env)
	if err != nil {
		return err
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

	pub := publishing.Publisher{Bucket: bucket, Store: db}
	var failed error
	published := 0
	for _, p := range posts {
		if env == "local" {
			same, err := pub.Unchanged(ctx, p.draft)
			if err != nil {
				failed = fmt.Errorf("%s: %w", p.path, err)
				break
			}
			if same {
				fmt.Printf("unchanged %-11s %-40s → %s (%s)\n", p.draft.Meta.Status, p.draft.Meta.Slug, env, cfg.R2.Bucket)
				continue
			}
		}
		rev, err := publishOne(ctx, &pub, p, force)
		if err != nil {
			failed = fmt.Errorf("%s: %w", p.path, err)
			break
		}
		published++
		fmt.Printf("published %-11s %-40s %d image(s) + og card → %s (%s), revision %d\n",
			p.draft.Meta.Status, p.draft.Meta.Slug, len(p.draft.Images), env, cfg.R2.Bucket, rev)
		queueDiagrams(ctx, db, &pub, p.draft.Meta.Slug, p.draft.Body)
	}

	// Purge even after a failure part-way: the posts before it are live.
	if published > 0 {
		if err := purgePages(ctx, env); err != nil {
			return errors.Join(failed, err)
		}
	}
	return failed
}

// edgeCache returns a purge client for production, or nil when the zone and
// token aren't configured. Staging never purges: nothing caches it, and a
// CF_ZONE_ID left in the shell must not reach the production zone.
func edgeCache(env string) *purge.Client {
	zone, token := os.Getenv("CF_ZONE_ID"), os.Getenv("CF_PURGE_TOKEN")
	if env != "production" || zone == "" || token == "" {
		return nil
	}
	return purge.New(zone, token)
}

// purgePages clears every cached page, feed and sitemap after a publish.
func purgePages(ctx context.Context, env string) error {
	if env != "production" {
		return nil
	}
	cdn := edgeCache(env)
	if cdn == nil {
		fmt.Fprintln(os.Stderr, "publish: CF_ZONE_ID or CF_PURGE_TOKEN isn't set, so Cloudflare may serve the old pages for up to an hour")
		return nil
	}
	if err := cdn.Tags(ctx, purge.HTML); err != nil {
		return fmt.Errorf("published, but Cloudflare still has the old pages (%w); retry with: go run ./cmd/publish --env production --purge-only", err)
	}
	fmt.Printf("purged    cached pages (tag %q) → %s\n", purge.HTML, env)
	return nil
}

// runPurgeOnly purges cached pages without publishing, for after a deploy:
// pages cached before it link CSS and JS files the new build no longer has.
func runPurgeOnly(env string, dryRun bool, paths []string) error {
	files, ok := envFiles[env]
	if !ok {
		return unknownEnv(env)
	}
	if env != "production" {
		return fmt.Errorf("--purge-only is for production; nothing caches %s", env)
	}
	if len(paths) > 0 {
		return fmt.Errorf("--purge-only takes no post files")
	}
	if dryRun {
		fmt.Printf("[dry-run] purge cached pages (tag %q) → %s\n", purge.HTML, env)
		return nil
	}
	if err := config.LoadEnvFiles(true, files...); err != nil {
		return err
	}
	cdn := edgeCache(env)
	if cdn == nil {
		return fmt.Errorf("CF_ZONE_ID and CF_PURGE_TOKEN must be set (looked in %s; `pnpm infra:deploy:prod` writes them)", strings.Join(files, ", "))
	}
	if err := cdn.Tags(context.Background(), purge.HTML); err != nil {
		return err
	}
	fmt.Printf("purged    cached pages (tag %q) → %s\n", purge.HTML, env)
	return nil
}

// runRedrawCards redraws every post's share card from what's stored, and
// points the post at it. Posts whose card comes out the same are skipped.
// Revisions are left alone, so an editor open on a post can still save it.
func runRedrawCards(env string, dryRun bool) error {
	cfg, err := loadConfig(env)
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if !dryRun { // a dry run writes nothing, schema included
		if err := db.Migrate(); err != nil {
			return err
		}
	}
	posts, err := db.ListAll(ctx)
	if err != nil {
		return err
	}

	bucket := storage.New(cfg.R2)
	redrawn := 0
	var failed error
	for _, p := range posts {
		meta := frontmatter.Meta{Slug: p.Slug, Title: p.Title, PublishedAt: p.PublishedAt}
		img, err := publishing.CardImage(meta, p.ReadingTime)
		if err == nil && img.Key == p.OGKey {
			continue
		}
		if err == nil && dryRun {
			fmt.Printf("[dry-run] redraw    %-40s → %s\n", p.Slug, img.Key)
			continue
		}
		if err == nil {
			err = bucket.Put(ctx, img.Key, img.ContentType, img.Data)
		}
		if err == nil {
			err = db.SetOGKey(ctx, p.Slug, img.Key)
		}
		if err != nil {
			failed = fmt.Errorf("%s: %w", p.Slug, err)
			break
		}
		redrawn++
		fmt.Printf("redrew    %-40s → %s\n", p.Slug, img.Key)
	}
	if !dryRun {
		fmt.Printf("%d of %d card(s) redrawn → %s\n", redrawn, len(posts), env)
	}

	// Purge even after a failure part-way: the cards before it are live.
	if redrawn > 0 {
		if err := purgePages(ctx, env); err != nil {
			return errors.Join(failed, err)
		}
	}
	return failed
}

type post struct {
	path  string
	draft publishing.Draft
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

	d := publishing.Draft{Meta: meta}
	uploaded := map[string]bool{}
	for _, dest := range render.LocalImages(body) {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(path), filepath.FromSlash(dest)))
		if err != nil {
			// Already uploaded (written in the browser, or a pull that kept
			// the hashed name): Save checks the bucket has it.
			if u, perr := url.Parse(dest); perr == nil && publishing.IsHashedName(u.Path) {
				continue
			}
			return post{}, fmt.Errorf("image: %w", err)
		}

		// Name the upload after its content, so an edited image gets a new
		// URL instead of being masked by browser and CDN caches.
		name := publishing.HashedName(dest, data)
		ref, ok := publishing.Ref(name, data)
		if !ok {
			fmt.Fprintf(os.Stderr, "publish: %s: can't read the size of %s; it may shift the page as it loads\n", path, dest)
		}
		body = publishing.RewriteImages(body, dest, ref)

		key := render.ImageKey(meta.Slug, name)
		if uploaded[key] {
			continue // same name and same bytes: already queued
		}
		uploaded[key] = true
		d.Images = append(d.Images, publishing.Image{Key: key, ContentType: publishing.ContentType(dest), Data: data})
	}
	d.Body = body
	return post{path: path, draft: d}, nil
}

// runPull writes the stored version of one post (slug), or of every post
// (all), back to files in outDir. See pullOne and pullAll.
func runPull(env, slug string, all bool, outDir string, force bool) error {
	cfg, err := loadConfig(env)
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(); err != nil {
		return err
	}

	pub := publishing.Publisher{Bucket: storage.New(cfg.R2), Store: db}
	if !all {
		line, err := pullOne(ctx, &pub, slug, outDir, force)
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("no post with slug %q in %s", slug, env)
		}
		if err != nil {
			return err
		}
		fmt.Println(line)
		return nil
	}

	posts, err := db.ListAll(ctx)
	if err != nil {
		return err
	}
	slugs := make([]string, len(posts))
	for i, p := range posts {
		slugs[i] = p.Slug
	}
	return pullAll(ctx, &pub, slugs, outDir, force, os.Stdout)
}

// pullAll pulls every slug into outDir, printing a line per post and a
// count. One post failing doesn't stop the rest; the error names every
// post that failed. Posts are pulled in slug order, so a rerun meets the
// same image-name choices and an unchanged post writes identical bytes.
func pullAll(ctx context.Context, pub *publishing.Publisher, slugs []string, outDir string, force bool, w io.Writer) error {
	slugs = slices.Clone(slugs)
	slices.Sort(slugs)
	var failed []error
	for _, slug := range slugs {
		line, err := pullOne(ctx, pub, slug, outDir, force)
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", slug, err))
			fmt.Fprintf(w, "FAILED    %-40s %v\n", slug, err)
			continue
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "%d of %d post(s) pulled → %s\n", len(slugs)-len(failed), len(slugs), outDir)
	if len(failed) > 0 {
		return fmt.Errorf("%d post(s) not pulled: %w", len(failed), errors.Join(failed...))
	}
	return nil
}

// pullOne writes a post's current version back to outDir/<slug>.md, with
// its images in outDir/images/, so a post edited in the browser can be
// committed to git. Image names drop their content hash, so republishing
// the file uploads nothing new; a name already taken by a different file
// keeps it. A different post file already there is kept unless force: it
// may hold edits that were never published. It returns the line to print.
func pullOne(ctx context.Context, pub *publishing.Publisher, slug, outDir string, force bool) (string, error) {
	got, err := pub.Pull(ctx, slug)
	if err != nil {
		return "", err
	}

	file := filepath.Join(outDir, slug+".md")
	if err := checkOverwrite(file, force); err != nil {
		return "", err
	}

	body := got.Body
	imgDir := filepath.Join(outDir, "images")
	for _, img := range got.Images {
		name, err := localName(imgDir, img)
		if err != nil {
			return "", err
		}
		body = publishing.RewriteImages(body, img.Dest, "./images/"+name)
	}
	out, err := frontmatter.Format(got.Meta, body)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(file, out, 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("pulled    %-40s revision %d, %d image(s) → %s", slug, got.Meta.Revision, len(got.Images), file), nil
}

// checkOverwrite refuses to replace a post file that isn't committed as is:
// it may hold the only copy of unpublished edits. Without git to ask, any
// existing file is refused. force skips the check.
func checkOverwrite(file string, force bool) error {
	if force {
		return nil
	}
	if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	dir, name := filepath.Split(file)
	if dir == "" {
		dir = "."
	}
	cmd := exec.Command("git", "status", "--porcelain", "--", name)
	cmd.Dir = dir
	if out, err := cmd.Output(); err == nil && len(bytes.TrimSpace(out)) == 0 {
		return nil // tracked and unchanged: git has it
	}
	return fmt.Errorf("%s has changes git doesn't have; commit or move them first, or pass --force to replace the file", file)
}

// localName writes an image into dir and returns the name it got.
func localName(dir string, img publishing.PulledImage) (string, error) {
	plain, _ := publishing.UnhashedName(img.Name)
	for _, name := range []string{plain, img.Name} {
		path := filepath.Join(dir, name)
		existing, err := os.ReadFile(path)
		if err == nil && bytes.Equal(existing, img.Data) {
			return name, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return "", err
			}
			return name, os.WriteFile(path, img.Data, 0o644)
		}
		if err != nil {
			return "", err
		}
		// Taken by a different image (another post's diagram.png): try the
		// hashed name, which is unique to these bytes.
	}
	return "", fmt.Errorf("%s: both %s and %s exist with other contents", dir, plain, img.Name)
}

// queueDiagrams leaves a published post's undrawn diagrams for the API to
// draw: it has the browser, and takes jobs from the same database
// (internal/drawqueue). Nothing here fails the publish.
func queueDiagrams(ctx context.Context, db *store.Store, pub *publishing.Publisher, slug string, body []byte) {
	missing, err := pub.MissingDiagrams(ctx, slug, body)
	if err != nil || len(missing) == 0 {
		return
	}
	if err := db.EnqueueDiagrams(ctx, slug); err != nil {
		fmt.Printf("          %d diagram(s) not queued for drawing (%v): open %s in the site's editor to draw them\n", len(missing), err, slug)
		return
	}
	fmt.Printf("          %d diagram(s) queued for drawing; they show as code until the API has drawn them\n", len(missing))
}

// publishOne saves one post, refusing to overwrite edits made in the browser
// since the file was pulled (unless force).
func publishOne(ctx context.Context, pub *publishing.Publisher, p post, force bool) (int, error) {
	expected, err := pub.GuardCLI(ctx, p.draft.Meta, force)
	if err != nil {
		return 0, err
	}
	rev, err := pub.Save(ctx, p.draft, expected, "cli")
	if errors.Is(err, store.ErrConflict) {
		return 0, errors.New("changed while publishing (someone saved it in the browser); run it again")
	}
	return rev, err
}
