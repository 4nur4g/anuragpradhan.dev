package store

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// Runs against a real Postgres when TEST_DATABASE_URL is set, e.g.
//
//	TEST_DATABASE_URL=postgres://postgres:dev@localhost:5432/blog_test?sslmode=disable go test ./internal/store
//
// The database is wiped, so never point this at real data.
func testStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	s, err := Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, "TRUNCATE posts CASCADE"); err != nil {
		t.Fatal(err)
	}
	return s
}

// date returns midnight UTC of the given calendar day, which is how
// frontmatter dates are stored.
func date(t time.Time) *time.Time {
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return &d
}

func TestVisibilityFollowsAuthorTimeZone(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()

	// The two extremes: UTC+14 and UTC-11. Whatever the real clock says,
	// "today" in each zone must be visible and "tomorrow" must not.
	for _, zone := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago", "Asia/Kolkata"} {
		t.Run(zone, func(t *testing.T) {
			if err := s.SetTimeZone(zone); err != nil {
				t.Fatal(err)
			}
			loc, _ := time.LoadLocation(zone)
			today := time.Now().In(loc)

			if _, err := s.pool.Exec(ctx, "TRUNCATE posts CASCADE"); err != nil {
				t.Fatal(err)
			}
			for _, p := range []Post{
				{Slug: "today", Title: "T", R2Key: "k", Status: "published", PublishedAt: date(today)},
				{Slug: "tomorrow", Title: "T", R2Key: "k", Status: "published", PublishedAt: date(today.AddDate(0, 0, 1))},
				{Slug: "draft", Title: "T", R2Key: "k", Status: "draft", PublishedAt: date(today.AddDate(0, 0, -1))},
			} {
				if _, err := s.Save(ctx, p, AnyRevision); err != nil {
					t.Fatal(err)
				}
			}

			posts, err := s.ListPublished(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(posts) != 1 || posts[0].Slug != "today" {
				t.Errorf("visible = %v, want only [today]", slugs(posts))
			}
			if _, err := s.GetPublished(ctx, "today"); err != nil {
				t.Errorf("GetPublished(today): %v", err)
			}
			for _, hidden := range []string{"tomorrow", "draft"} {
				if _, err := s.GetPublished(ctx, hidden); err != ErrNotFound {
					t.Errorf("GetPublished(%s) = %v, want ErrNotFound", hidden, err)
				}
			}
		})
	}
}

func TestSetTimeZoneRejectsGarbage(t *testing.T) {
	s := &Store{}
	if err := s.SetTimeZone("Mars/Olympus_Mons"); err == nil {
		t.Error("expected an error for an unknown zone")
	}
}

func TestSaveAnyRevisionOverwrites(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	p := Post{Slug: "a", Title: "First", R2Key: "posts/a.md", Status: "draft"}
	if rev, err := s.Save(ctx, p, AnyRevision); err != nil || rev != 1 {
		t.Fatalf("first save: rev %d, err %v; want 1", rev, err)
	}
	p.Title = "Second"
	if rev, err := s.Save(ctx, p, AnyRevision); err != nil || rev != 2 {
		t.Fatalf("second save: rev %d, err %v; want 2", rev, err)
	}
	var n int
	var title string
	s.pool.QueryRow(ctx, "SELECT count(*), max(title) FROM posts").Scan(&n, &title)
	if n != 1 || title != "Second" {
		t.Errorf("rows = %d, title = %q; want 1 row titled Second", n, title)
	}
}

func TestSaveDetectsConflicts(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	p := Post{Slug: "a", Title: "T", R2Key: "posts/a/1.md", Status: "draft", EditedVia: "web"}

	if rev, err := s.Save(ctx, p, 0); err != nil || rev != 1 {
		t.Fatalf("create: rev %d, err %v; want 1", rev, err)
	}
	if _, err := s.Save(ctx, p, 0); err != ErrConflict {
		t.Errorf("creating a taken slug: err %v, want ErrConflict", err)
	}

	// Two editors loaded revision 1; the first save wins.
	if rev, err := s.Save(ctx, p, 1); err != nil || rev != 2 {
		t.Fatalf("update: rev %d, err %v; want 2", rev, err)
	}
	p.Title = "Stale"
	if _, err := s.Save(ctx, p, 1); err != ErrConflict {
		t.Errorf("stale update: err %v, want ErrConflict", err)
	}

	got, err := s.GetAny(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "T" || got.Revision != 2 || got.EditedVia != "web" {
		t.Errorf("got %q rev %d via %q; want T, 2, web", got.Title, got.Revision, got.EditedVia)
	}
	if _, err := s.Save(ctx, Post{Slug: "missing", Title: "T", R2Key: "k", Status: "draft"}, 3); err != ErrConflict {
		t.Errorf("updating a missing post: err %v, want ErrConflict", err)
	}
}

func TestListAllIncludesDrafts(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	past, future := date(time.Now().AddDate(0, 0, -3)), date(time.Now().AddDate(0, 0, 3))
	for _, p := range []Post{
		{Slug: "live", Title: "T", R2Key: "k", Status: "published", PublishedAt: past},
		{Slug: "scheduled", Title: "T", R2Key: "k", Status: "published", PublishedAt: future},
		{Slug: "draft", Title: "T", R2Key: "k", Status: "draft"},
	} {
		if _, err := s.Save(ctx, p, AnyRevision); err != nil {
			t.Fatal(err)
		}
	}
	all, err := s.ListAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(slugs(all), ","); got != "draft,scheduled,live" {
		t.Errorf("ListAll = %s, want draft,scheduled,live", got)
	}
	if _, err := s.GetAny(ctx, "draft"); err != nil {
		t.Errorf("GetAny(draft): %v", err)
	}
	if _, err := s.GetAny(ctx, "nope"); err != ErrNotFound {
		t.Errorf("GetAny(nope) = %v, want ErrNotFound", err)
	}
}

func slugs(ps []Post) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Slug
	}
	return out
}
