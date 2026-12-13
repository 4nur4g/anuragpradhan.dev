package publishing

import (
	"bytes"
	"context"
	"errors"
	stdimage "image"
	"image/png"
	"strings"
	"testing"
	"time"

	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
)

type fakeBucket struct{ objects map[string][]byte }

func (b *fakeBucket) Put(_ context.Context, key, _ string, body []byte) error {
	b.objects[key] = body
	return nil
}

func (b *fakeBucket) Get(_ context.Context, key string) ([]byte, error) {
	v, ok := b.objects[key]
	if !ok {
		return nil, storage.ErrNotFound
	}
	return v, nil
}

func (b *fakeBucket) Exists(_ context.Context, key string) (bool, error) {
	_, ok := b.objects[key]
	return ok, nil
}

// fakeStore follows store.Store.Save's revision rules, and its tag rule
// for the tags in tagList.
type fakeStore struct {
	posts   map[string]store.Post
	tagList []string
}

func (s *fakeStore) CheckTags(_ context.Context, slug string, tags []string) error {
	if e := store.UnknownTags(slug, s.tagList, s.posts[slug].Tags, tags); e != nil {
		return e
	}
	return nil
}

func (s *fakeStore) GetAny(_ context.Context, slug string) (store.Post, error) {
	p, ok := s.posts[slug]
	if !ok {
		return store.Post{}, store.ErrNotFound
	}
	return p, nil
}

func (s *fakeStore) Save(_ context.Context, p store.Post, expected int) (int, error) {
	cur, exists := s.posts[p.Slug]
	switch {
	case expected == 0 && exists, expected > 0 && (!exists || cur.Revision != expected):
		return 0, store.ErrConflict
	}
	p.Revision = cur.Revision + 1
	s.posts[p.Slug] = p
	return p.Revision, nil
}

func setup() (*Publisher, *fakeBucket, *fakeStore) {
	b := &fakeBucket{objects: map[string][]byte{}}
	s := &fakeStore{posts: map[string]store.Post{}}
	return &Publisher{Bucket: b, Store: s}, b, s
}

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, stdimage.NewRGBA(stdimage.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func draft(body string) Draft {
	return Draft{Meta: frontmatter.Meta{Slug: "my-post", Title: "T", Status: "draft"}, Body: []byte(body)}
}

func TestCardFooter(t *testing.T) {
	day := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	if got := Card(frontmatter.Meta{Title: "T", PublishedAt: &day}, 4).Footer; got != "Oct 6, 2026 · 4 min read" {
		t.Errorf("dated footer = %q", got)
	}
	// The same instant read from the database on a machine west of UTC.
	west := day.In(time.FixedZone("west", -8*3600))
	if got := Card(frontmatter.Meta{Title: "T", PublishedAt: &west}, 4).Footer; got != "Oct 6, 2026 · 4 min read" {
		t.Errorf("footer in another zone = %q", got)
	}
	if got := Card(frontmatter.Meta{Title: "T"}, 1).Footer; got != "1 min read" {
		t.Errorf("undated footer = %q", got)
	}
}

func TestSaveWritesBodyCardAndRow(t *testing.T) {
	pub, b, s := setup()
	rev, err := pub.Save(context.Background(), draft("Hello world.\n"), 0, "web")
	if err != nil || rev != 1 {
		t.Fatalf("rev %d, err %v; want 1", rev, err)
	}
	row := s.posts["my-post"]
	if row.R2Key != BodyKey("my-post", []byte("Hello world.\n")) || string(b.objects[row.R2Key]) != "Hello world.\n" {
		t.Errorf("body key %q doesn't hold the body", row.R2Key)
	}
	if !strings.HasPrefix(row.R2Key, "posts/my-post/") || !strings.HasSuffix(row.R2Key, ".md") {
		t.Errorf("body key = %q, want posts/my-post/<hash>.md", row.R2Key)
	}
	if !bytes.HasPrefix(b.objects[row.OGKey], []byte("\x89PNG")) || !strings.HasPrefix(row.OGKey, "images/my-post/og.") {
		t.Errorf("og card missing or misnamed: %q", row.OGKey)
	}
	if row.EditedVia != "web" || row.ReadingTime != 1 {
		t.Errorf("row = %+v", row)
	}
}

func TestSaveKeepsEarlierVersions(t *testing.T) {
	pub, b, s := setup()
	ctx := context.Background()
	pub.Save(ctx, draft("one"), 0, "web")
	first := s.posts["my-post"].R2Key
	if _, err := pub.Save(ctx, draft("two"), 1, "web"); err != nil {
		t.Fatal(err)
	}
	if s.posts["my-post"].R2Key == first || string(b.objects[first]) != "one" {
		t.Error("a new version overwrote the old body instead of getting its own key")
	}
}

func TestSaveRejectsInvalidAndStale(t *testing.T) {
	pub, _, _ := setup()
	ctx := context.Background()
	var invalid *InvalidError

	bad := draft("x")
	bad.Meta.Title = ""
	if _, err := pub.Save(ctx, bad, 0, "web"); !errors.As(err, &invalid) {
		t.Errorf("missing title: %v, want InvalidError", err)
	}
	if _, err := pub.Save(ctx, draft("![a](ghost.12345678.png)"), 0, "web"); !errors.As(err, &invalid) || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("unuploaded image: %v, want InvalidError naming it", err)
	}
	pub.Save(ctx, draft("x"), 0, "web")
	if _, err := pub.Save(ctx, draft("y"), 0, "web"); !errors.Is(err, store.ErrConflict) {
		t.Errorf("taken slug: %v, want ErrConflict", err)
	}
}

func TestUploadImageThenSave(t *testing.T) {
	pub, b, _ := setup()
	ctx := context.Background()
	data := pngBytes(t, 3, 2)

	ref, err := pub.UploadImage(ctx, "my-post", "My Diagram (final).PNG", data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ref, "my-diagram-final.") || !strings.HasSuffix(ref, ".png?w=3&h=2") {
		t.Errorf("ref = %q, want my-diagram-final.<hash>.png?w=3&h=2", ref)
	}
	name, _, _ := strings.Cut(ref, "?")
	if _, ok := b.objects["images/my-post/"+name]; !ok {
		t.Errorf("image not stored under images/my-post/%s", name)
	}
	if _, err := pub.Save(ctx, draft("![d]("+ref+")"), 0, "web"); err != nil {
		t.Errorf("saving a body that uses the upload: %v", err)
	}

	pasted, err := pub.UploadImage(ctx, "my-post", "image.png", data)
	if err != nil || !strings.HasPrefix(pasted, "image-20") {
		t.Errorf("pasted image: %q, %v; want a timestamped name", pasted, err)
	}
}

func TestUploadImageRejects(t *testing.T) {
	pub, _, _ := setup()
	ctx := context.Background()
	for name, c := range map[string]struct {
		slug, file string
		data       []byte
	}{
		"bad slug":     {"Bad Slug", "a.png", pngBytes(t, 1, 1)},
		"extension":    {"my-post", "a.exe", pngBytes(t, 1, 1)},
		"not an image": {"my-post", "a.png", []byte("hello")},
		"too big":      {"my-post", "a.png", make([]byte, MaxImageBytes+1)},
	} {
		var invalid *InvalidError
		if _, err := pub.UploadImage(ctx, c.slug, c.file, c.data); !errors.As(err, &invalid) {
			t.Errorf("%s: %v, want InvalidError", name, err)
		}
	}
}

func TestGuardCLI(t *testing.T) {
	pub, _, s := setup()
	ctx := context.Background()
	m := frontmatter.Meta{Slug: "my-post"}

	if rev, err := pub.GuardCLI(ctx, m, false); err != nil || rev != 0 {
		t.Errorf("new post: %d, %v; want 0", rev, err)
	}
	s.posts["my-post"] = store.Post{Slug: "my-post", Revision: 4, EditedVia: "cli"}
	if rev, err := pub.GuardCLI(ctx, m, false); err != nil || rev != 4 {
		t.Errorf("last edited by the CLI: %d, %v; want 4", rev, err)
	}
	s.posts["my-post"] = store.Post{Slug: "my-post", Revision: 5, EditedVia: "web"}
	if _, err := pub.GuardCLI(ctx, m, false); err == nil || !strings.Contains(err.Error(), "--pull my-post") {
		t.Errorf("edited in the browser since: %v, want a refusal suggesting --pull", err)
	}
	s.posts["my-post"] = store.Post{Slug: "my-post", Revision: 5, EditedVia: "mcp"}
	if _, err := pub.GuardCLI(ctx, m, false); err == nil || !strings.Contains(err.Error(), "through MCP") {
		t.Errorf("edited through MCP since: %v, want a refusal naming MCP", err)
	}
	m.Revision = 5
	if rev, err := pub.GuardCLI(ctx, m, false); err != nil || rev != 5 {
		t.Errorf("pulled at the current revision: %d, %v; want 5", rev, err)
	}
	m.Revision = 2
	if rev, err := pub.GuardCLI(ctx, m, true); err != nil || rev != 5 {
		t.Errorf("--force: %d, %v; want 5", rev, err)
	}
}

func TestPullReturnsImagesAndRevision(t *testing.T) {
	pub, _, _ := setup()
	ctx := context.Background()
	ref, _ := pub.UploadImage(ctx, "my-post", "diagram.png", pngBytes(t, 3, 2))
	d := draft("![d](" + ref + ")\n")
	day := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	d.Meta.Status, d.Meta.PublishedAt, d.Meta.Tags = "published", &day, []string{"go"}
	pub.Save(ctx, d, 0, "web")

	got, err := pub.Pull(ctx, "my-post")
	if err != nil {
		t.Fatal(err)
	}
	if got.Meta.Revision != 1 || got.Meta.Title != "T" || !got.Meta.PublishedAt.Equal(day) || string(got.Body) != string(d.Body) {
		t.Errorf("pulled %+v", got.Meta)
	}
	if len(got.Images) != 1 || got.Images[0].Dest != ref || !bytes.HasPrefix(got.Images[0].Data, []byte("\x89PNG")) {
		t.Fatalf("images = %+v", got.Images)
	}
	if plain, ok := UnhashedName(got.Images[0].Name); !ok || plain != "diagram.png" {
		t.Errorf("UnhashedName(%q) = %q, %v", got.Images[0].Name, plain, ok)
	}
}

func TestReadingTime(t *testing.T) {
	if got := ReadingTime([]byte("one two")); got != 1 {
		t.Errorf("short post = %d, want 1", got)
	}
	if got := ReadingTime([]byte(strings.Repeat("w ", 401))); got != 3 {
		t.Errorf("401 words = %d, want 3", got)
	}
}

// Every save path, the CLI's included, refuses a tag that isn't on the
// list, before uploading anything.
func TestSaveKeepsToTheTagList(t *testing.T) {
	p, b, s := setup()
	d := draft("Hi.\n")
	d.Meta.Tags = []string{"go", "legacy"}
	if _, err := p.Save(context.Background(), d, store.AnyRevision, "cli"); err != nil {
		t.Fatalf("with no tag list: %v", err)
	}
	s.tagList = []string{"go"}
	d.Meta.Tags = []string{"go", "legacy", "brand-new"}
	objects := len(b.objects)
	_, err := p.Save(context.Background(), d, store.AnyRevision, "cli")
	var invalid *InvalidError
	if !errors.As(err, &invalid) || !strings.Contains(err.Error(), `"brand-new" not on the tag list`) {
		t.Errorf("unknown tag: %v", err)
	}
	if len(b.objects) != objects {
		t.Error("a refused save uploaded objects")
	}
}

func TestUnchanged(t *testing.T) {
	ctx := context.Background()
	pub, b, s := setup()
	day := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	d := draft("Hello.\n\n![p](p.1a2b3c4d.png)\n")
	d.Meta.Status, d.Meta.PublishedAt, d.Meta.Tags = "published", &day, []string{"go"}
	d.Images = []Image{{Key: "images/my-post/p.1a2b3c4d.png", ContentType: "image/png", Data: pngBytes(t, 2, 2)}}

	if same, err := pub.Unchanged(ctx, d); same || err != nil {
		t.Fatalf("a new post: unchanged %v, err %v; want false", same, err)
	}
	if _, err := pub.Save(ctx, d, 0, "cli"); err != nil {
		t.Fatal(err)
	}
	if same, err := pub.Unchanged(ctx, d); !same || err != nil {
		t.Fatalf("the same file again: unchanged %v, err %v; want true", same, err)
	}

	// The same date read back in another zone is the same date.
	west := day.In(time.FixedZone("west", -8*3600))
	again := d
	again.Meta.PublishedAt = &west
	if same, _ := pub.Unchanged(ctx, again); !same {
		t.Error("the same instant in another zone should be unchanged")
	}

	edited := d
	edited.Body = []byte("Hello, edited.\n\n![p](p.1a2b3c4d.png)\n")
	retitled := d
	retitled.Meta.Title = "Another"
	retagged := d
	retagged.Meta.Tags = []string{"go", "databases"}
	for name, c := range map[string]Draft{"body": edited, "title": retitled, "tags": retagged} {
		if same, _ := pub.Unchanged(ctx, c); same {
			t.Errorf("a changed %s should not be unchanged", name)
		}
	}

	// Saved in the browser since: not the file's to skip.
	row := s.posts["my-post"]
	row.EditedVia = "web"
	s.posts["my-post"] = row
	if same, _ := pub.Unchanged(ctx, d); same {
		t.Error("a post last saved in the browser should not be unchanged")
	}
	row.EditedVia = "cli"
	s.posts["my-post"] = row

	// The bucket lost an image (S3Mock restarted, say): publish again.
	delete(b.objects, "images/my-post/p.1a2b3c4d.png")
	if same, _ := pub.Unchanged(ctx, d); same {
		t.Error("a missing image should make the post worth publishing again")
	}
}
