package main

import (
	"bytes"
	stdimage "image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"anuragpradhan.dev/backend/internal/publishing"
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
