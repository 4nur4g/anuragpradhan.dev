package main

import (
	"bytes"
	stdimage "image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if p.meta.Slug != "my-post" {
		t.Errorf("slug = %q", p.meta.Slug)
	}
	if len(p.images) != 2 {
		t.Fatalf("images = %d, want 2 (duplicate reference uploads once)", len(p.images))
	}
	key := p.images[0].key
	if !strings.HasPrefix(key, "images/my-post/diagram.") || !strings.HasSuffix(key, ".png") || len(key) != len("images/my-post/diagram.12345678.png") {
		t.Errorf("key = %q, want images/my-post/diagram.<8 hex>.png", key)
	}
	body := string(p.body)
	if strings.Contains(body, "./images/") {
		t.Errorf("body still references local paths:\n%s", body)
	}
	if !strings.Contains(body, "]("+strings.TrimPrefix(key, "images/my-post/")+")") ||
		!strings.Contains(body, "[d]: "+strings.TrimPrefix(p.images[1].key, "images/my-post/")) {
		t.Errorf("body not rewritten to hashed names:\n%s", body)
	}

	// Editing the image must change its key; that's the whole point.
	os.WriteFile(filepath.Join(dir, "images", "diagram.png"), []byte("v2"), 0o644)
	p2, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	if p2.images[0].key == key {
		t.Error("changed image kept the same key; caches would serve the old one")
	}
}

func TestLoadMissingImage(t *testing.T) {
	path := writePost(t, t.TempDir(), "![x](./nope.png)\n", nil)
	if _, err := load(path); err == nil {
		t.Error("expected an error for a missing image file")
	}
}

func TestReadingTime(t *testing.T) {
	if got := readingTime([]byte("one two")); got != 1 {
		t.Errorf("short post = %d, want 1", got)
	}
	if got := readingTime([]byte(strings.Repeat("w ", 401))); got != 3 {
		t.Errorf("401 words = %d, want 3", got)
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
	if !strings.Contains(string(p.body), ".png?w=3&h=2)") {
		t.Errorf("size hint missing from body:\n%s", p.body)
	}
	if strings.Contains(p.images[0].key, "?") {
		t.Errorf("size hint leaked into the object key %q", p.images[0].key)
	}
}

func TestLoadGeneratesOGCard(t *testing.T) {
	p, err := load(writePost(t, t.TempDir(), "Body.\n", nil))
	if err != nil {
		t.Fatal(err)
	}
	k := p.og.key
	if !strings.HasPrefix(k, "images/my-post/og.") || !strings.HasSuffix(k, ".png") || len(k) != len("images/my-post/og.12345678.png") {
		t.Errorf("og key = %q, want images/my-post/og.<8 hex>.png", k)
	}
	if p.og.contentType != "image/png" || !bytes.HasPrefix(p.og.data, []byte("\x89PNG")) {
		t.Errorf("og card is not a PNG (%s)", p.og.contentType)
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
