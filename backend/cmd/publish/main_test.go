package main

import (
	"bytes"
	"context"
	"errors"
	stdimage "image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
)

func writePost(t *testing.T, dir, body string, images map[string]string) string {
	t.Helper()
	for name, content := range images {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	post := filepath.Join(dir, "my-post.md")
	os.WriteFile(post, []byte("---\ntitle: T\nstatus: draft\n---\n"+body), 0o644)
	return post
}

func TestLoadHashesImageNames(t *testing.T) {
	dir := t.TempDir()
	path := writePost(t, dir,
		"![a](./images/diagram.png)\n\n![again](./images/diagram.png)\n\n![ref][d]\n\n[d]: ./images/other.png\n",
		map[string]string{"images/diagram.png": "v1", "images/other.png": "o"})

	p, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.draft.Meta.Slug != "my-post" {
		t.Errorf("slug = %q", p.draft.Meta.Slug)
	}
	if len(p.draft.Images) != 2 {
		t.Fatalf("images = %d, want 2 (duplicate reference uploads once)", len(p.draft.Images))
	}
	key := p.draft.Images[0].Key
	if !strings.HasPrefix(key, "images/my-post/diagram.") || !strings.HasSuffix(key, ".png") || len(key) != len("images/my-post/diagram.12345678.png") {
		t.Errorf("key = %q, want images/my-post/diagram.<8 hex>.png", key)
	}
	body := string(p.draft.Body)
	if strings.Contains(body, "./images/") {
		t.Errorf("body still references local paths:\n%s", body)
	}
	if !strings.Contains(body, "]("+strings.TrimPrefix(key, "images/my-post/")+")") ||
		!strings.Contains(body, "[d]: "+strings.TrimPrefix(p.draft.Images[1].Key, "images/my-post/")) {
		t.Errorf("body not rewritten to hashed names:\n%s", body)
	}

	// Editing the image must change its key; that's the whole point.
	os.WriteFile(filepath.Join(dir, "images", "diagram.png"), []byte("v2"), 0o644)
	p2, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if p2.draft.Images[0].Key == key {
		t.Error("changed image kept the same key; caches would serve the old one")
	}
}

func TestLoadMissingImage(t *testing.T) {
	path := writePost(t, t.TempDir(), "![x](./nope.png)\n", nil)
	if _, err := load(path); err == nil {
		t.Error("expected an error for a missing image file")
	}
}

func TestLoadEncodesImageDimensions(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, stdimage.NewRGBA(stdimage.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	path := writePost(t, t.TempDir(), "![d](./diagram.png)\n", map[string]string{"diagram.png": buf.String()})
	p, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(p.draft.Body), ".png?w=3&h=2)") {
		t.Errorf("size hint missing from body:\n%s", p.draft.Body)
	}
	if strings.Contains(p.draft.Images[0].Key, "?") {
		t.Errorf("size hint leaked into the object key %q", p.draft.Images[0].Key)
	}
}

func TestLoadLeavesUploadedImagesToTheBucketCheck(t *testing.T) {
	// A file written in the browser and pulled with its hashed names kept
	// refers to images that are only in the bucket.
	path := writePost(t, t.TempDir(), "![d](diagram.3f2a9c1d.png?w=3&h=2)\n", nil)
	p, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.draft.Images) != 0 || !strings.Contains(string(p.draft.Body), "](diagram.3f2a9c1d.png?w=3&h=2)") {
		t.Errorf("uploaded reference was changed or queued: %d image(s), body:\n%s", len(p.draft.Images), p.draft.Body)
	}
}

func TestLocalNameAvoidsOverwritingOtherImages(t *testing.T) {
	dir := t.TempDir()
	img := publishing.PulledImage{Name: "diagram.3f2a9c1d.png", Data: []byte("mine")}

	if name, err := localName(dir, img); err != nil || name != "diagram.png" {
		t.Fatalf("free name: %q, %v; want diagram.png", name, err)
	}
	if name, _ := localName(dir, img); name != "diagram.png" {
		t.Errorf("identical file: %q, want diagram.png reused", name)
	}
	os.WriteFile(filepath.Join(dir, "diagram.png"), []byte("another post's"), 0o644)
	if name, err := localName(dir, img); err != nil || name != "diagram.3f2a9c1d.png" {
		t.Errorf("taken name: %q, %v; want the hashed name", name, err)
	}
}

func TestCheckOverwriteKeepsUncommittedFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "my-post.md")
	if err := checkOverwrite(file, false); err != nil {
		t.Errorf("no file yet: %v", err)
	}
	os.WriteFile(file, []byte("local edits"), 0o644)
	if err := checkOverwrite(file, false); err == nil {
		t.Error("an existing file outside git should be refused")
	}
	if err := checkOverwrite(file, true); err != nil {
		t.Errorf("--force: %v", err)
	}

	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Skipf("git unavailable: %v %s", err, out)
		}
	}
	git("init", "-q")
	git("add", "my-post.md")
	git("commit", "-qm", "post")
	if err := checkOverwrite(file, false); err != nil {
		t.Errorf("committed and unchanged: %v", err)
	}
	os.WriteFile(file, []byte("newer local edits"), 0o644)
	if err := checkOverwrite(file, false); err == nil {
		t.Error("uncommitted changes should be refused")
	}
}

func TestEdgeCacheOnlyForProduction(t *testing.T) {
	t.Setenv("CF_ZONE_ID", "z1")
	t.Setenv("CF_PURGE_TOKEN", "tok")
	if edgeCache("staging") != nil {
		t.Error("staging must never purge, even with Cloudflare settings in the environment")
	}
	if edgeCache("production") == nil {
		t.Error("production with a zone and token should purge")
	}
	t.Setenv("CF_PURGE_TOKEN", "")
	if edgeCache("production") != nil {
		t.Error("a missing token should mean no purge client")
	}
}

func TestPurgeOnlyRefusesStagingAndPosts(t *testing.T) {
	if err := runPurgeOnly("staging", true, nil); err == nil {
		t.Error("--purge-only on staging should be an error")
	}
	if err := runPurgeOnly("production", true, []string{"post.md"}); err == nil {
		t.Error("--purge-only with post files should be an error")
	}
	if err := runPurgeOnly("production", true, nil); err != nil {
		t.Errorf("dry run: %v", err)
	}
}

// memBucket and memStore stand in for R2 and Postgres, as in the other
// packages' tests.
type memBucket struct{ objects map[string][]byte }

func (b *memBucket) Put(_ context.Context, key, _ string, body []byte) error {
	b.objects[key] = body
	return nil
}

func (b *memBucket) Get(_ context.Context, key string) ([]byte, error) {
	v, ok := b.objects[key]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return v, nil
}

func (b *memBucket) Exists(_ context.Context, key string) (bool, error) {
	_, ok := b.objects[key]
	return ok, nil
}

type memStore struct{ posts map[string]store.Post }

// CheckTags allows every tag, as an empty tag list does.
func (s *memStore) CheckTags(context.Context, string, []string) error { return nil }

func (s *memStore) GetAny(_ context.Context, slug string) (store.Post, error) {
	p, ok := s.posts[slug]
	if !ok {
		return store.Post{}, store.ErrNotFound
	}
	return p, nil
}

func (s *memStore) Save(_ context.Context, p store.Post, _ int) (int, error) {
	p.Revision = s.posts[p.Slug].Revision + 1
	s.posts[p.Slug] = p
	return p.Revision, nil
}

// gitRepo makes dir a git repository and returns a helper that runs git in
// it, skipping the test when git isn't installed.
func gitRepo(t *testing.T, dir string) func(args ...string) string {
	t.Helper()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Skipf("git %v: %v %s", args, err, out)
		}
		return string(out)
	}
	git("init", "-q")
	return git
}

// seedPosts saves a published post with an image and a draft without one,
// as the browser editor would.
func seedPosts(t *testing.T) (*publishing.Publisher, *memBucket) {
	t.Helper()
	ctx := context.Background()
	b := &memBucket{objects: map[string][]byte{}}
	pub := &publishing.Publisher{Bucket: b, Store: &memStore{posts: map[string]store.Post{}}}

	var png1 bytes.Buffer
	png.Encode(&png1, stdimage.NewRGBA(stdimage.Rect(0, 0, 3, 2)))
	ref, err := pub.UploadImage(ctx, "live-post", "diagram.png", png1.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	live := publishing.Draft{Body: []byte("Intro.\n\n![d](" + ref + ")\n")}
	live.Meta.Slug, live.Meta.Title, live.Meta.Status, live.Meta.PublishedAt = "live-post", "Live", "published", &day
	if _, err := pub.Save(ctx, live, 0, "web"); err != nil {
		t.Fatal(err)
	}
	draft := publishing.Draft{Body: []byte("Not done yet.\n")}
	draft.Meta.Slug, draft.Meta.Title, draft.Meta.Status = "a-draft", "Draft", "draft"
	if _, err := pub.Save(ctx, draft, 0, "mcp"); err != nil {
		t.Fatal(err)
	}
	return pub, b
}

func TestPullAllWritesEveryPostAndIsRepeatable(t *testing.T) {
	ctx := context.Background()
	pub, _ := seedPosts(t)
	dir := t.TempDir()
	git := gitRepo(t, dir)
	out := filepath.Join(dir, "posts")

	var log bytes.Buffer
	if err := pullAll(ctx, pub, []string{"live-post", "a-draft"}, out, false, &log); err != nil {
		t.Fatalf("first run: %v\n%s", err, log.String())
	}
	if !strings.Contains(log.String(), "2 of 2 post(s) pulled") || strings.Count(log.String(), "pulled    ") != 2 {
		t.Errorf("output:\n%s", log.String())
	}
	live, err := os.ReadFile(filepath.Join(out, "live-post.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(live), "](./images/diagram.png)") || !strings.Contains(string(live), "revision: 1") {
		t.Errorf("live-post.md:\n%s", live)
	}
	if _, err := os.Stat(filepath.Join(out, "images", "diagram.png")); err != nil {
		t.Errorf("image not written: %v", err)
	}
	if d, err := os.ReadFile(filepath.Join(out, "a-draft.md")); err != nil || !strings.Contains(string(d), "status: draft") {
		t.Errorf("draft not pulled: %v\n%s", err, d)
	}

	git("add", "posts")
	git("commit", "-qm", "backup")
	log.Reset()
	if err := pullAll(ctx, pub, []string{"a-draft", "live-post"}, out, false, &log); err != nil {
		t.Fatalf("second run: %v\n%s", err, log.String())
	}
	if st := git("status", "--porcelain"); st != "" {
		t.Errorf("an unchanged pull changed files:\n%s", st)
	}
}

func TestPullAllKeepsUncommittedEditsAndCarriesOn(t *testing.T) {
	ctx := context.Background()
	pub, b := seedPosts(t)
	dir := t.TempDir()
	git := gitRepo(t, dir)
	out := filepath.Join(dir, "posts")
	if err := pullAll(ctx, pub, []string{"live-post", "a-draft"}, out, false, io.Discard); err != nil {
		t.Fatal(err)
	}
	git("add", "posts")
	git("commit", "-qm", "backup")

	// Local edits git doesn't have, and a newer stored version of both posts.
	dirty := filepath.Join(out, "a-draft.md")
	os.WriteFile(dirty, []byte("local edits"), 0o644)
	for _, slug := range []string{"a-draft", "live-post"} {
		got, err := pub.Pull(ctx, slug)
		if err != nil {
			t.Fatal(err)
		}
		d := publishing.Draft{Meta: got.Meta, Body: append(got.Body, "More.\n"...)}
		if _, err := pub.Save(ctx, d, got.Meta.Revision, "web"); err != nil {
			t.Fatal(err)
		}
	}

	var log bytes.Buffer
	err := pullAll(ctx, pub, []string{"a-draft", "live-post"}, out, false, &log)
	if err == nil || !strings.Contains(err.Error(), "a-draft") {
		t.Fatalf("want an error naming a-draft, got %v", err)
	}
	if got, _ := os.ReadFile(dirty); string(got) != "local edits" {
		t.Errorf("uncommitted edits were overwritten:\n%s", got)
	}
	if live, _ := os.ReadFile(filepath.Join(out, "live-post.md")); !strings.Contains(string(live), "More.") {
		t.Error("the post after the refused one wasn't pulled")
	}
	if !strings.Contains(log.String(), "FAILED    a-draft") || !strings.Contains(log.String(), "1 of 2 post(s) pulled") {
		t.Errorf("output:\n%s", log.String())
	}

	if err := pullAll(ctx, pub, []string{"a-draft"}, out, true, io.Discard); err != nil {
		t.Fatalf("--force: %v", err)
	}
	if got, _ := os.ReadFile(dirty); !strings.Contains(string(got), "More.") {
		t.Errorf("--force didn't replace the file:\n%s", got)
	}

	// A post that can't be read fails alone too.
	delete(b.objects, mustGetAny(t, pub, "live-post").R2Key)
	if err := pullAll(ctx, pub, []string{"a-draft", "live-post"}, out, false, io.Discard); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("missing body: %v, want storage.ErrNotFound", err)
	}
}

func mustGetAny(t *testing.T, pub *publishing.Publisher, slug string) store.Post {
	t.Helper()
	p, err := pub.Store.GetAny(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLocalTargetsOnlyThisMachine(t *testing.T) {
	// A staging file in the working directory, as backend/ has after
	// `pnpm infra:deploy:staging`: --env local must not read it.
	t.Chdir(t.TempDir())
	os.WriteFile(".env.r2", []byte("R2_ENDPOINT=https://example.r2.cloudflarestorage.com\nDATABASE_URL=postgres://u:p@db.example.com/blog\n"), 0o600)
	t.Setenv("R2_BUCKET", "blog")
	t.Setenv("R2_ACCESS_KEY_ID", "x")
	t.Setenv("R2_SECRET_ACCESS_KEY", "x")
	t.Setenv("ADMIN_API_TOKEN", "")
	t.Setenv("MCP_PORT", "")

	local := func(db, r2 string) error {
		t.Setenv("DATABASE_URL", db)
		t.Setenv("R2_ENDPOINT", r2)
		_, err := loadConfig("local")
		return err
	}
	for _, c := range [][2]string{
		{"postgres://postgres:dev@localhost:5433/blog?sslmode=disable", "http://localhost:9090"},
		{"postgres://postgres:dev@127.0.0.1:5433/blog", "http://127.0.0.1:9090"},
		{"postgres://postgres:dev@db:5432/blog", "http://r2:9090"},
		{"postgres://postgres:dev@[::1]:5433/blog", "http://LOCALHOST:9090"},
	} {
		if err := local(c[0], c[1]); err != nil {
			t.Errorf("%s, %s: %v; want accepted", c[0], c[1], err)
		}
	}
	if got := os.Getenv("R2_ENDPOINT"); got != "http://LOCALHOST:9090" {
		t.Errorf("R2_ENDPOINT = %q: --env local read .env.r2", got)
	}
	for _, c := range [][2]string{
		{"postgres://u:secret@db.example.com:5432/blog", "http://localhost:9090"},
		{"postgres://postgres:dev@localhost:5433/blog", "https://example.r2.cloudflarestorage.com"},
		{"host=localhost dbname=blog", "http://localhost:9090"},
		{"postgres://postgres:dev@localhost.example.com/blog", "http://localhost:9090"},
	} {
		err := local(c[0], c[1])
		if err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("%s, %s: err %v; want a refusal", c[0], c[1], err)
		}
		if err != nil && strings.Contains(err.Error(), "secret") {
			t.Errorf("the refusal shows the password: %v", err)
		}
	}
}
