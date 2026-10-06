package store

import (
	"context"
	"os"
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
	if _, err := s.pool.Exec(ctx, "TRUNCATE posts"); err != nil {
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

			if _, err := s.pool.Exec(ctx, "TRUNCATE posts"); err != nil {
				t.Fatal(err)
			}
			for _, p := range []Post{
				{Slug: "today", Title: "T", R2Key: "k", Status: "published", PublishedAt: date(today)},
				{Slug: "tomorrow", Title: "T", R2Key: "k", Status: "published", PublishedAt: date(today.AddDate(0, 0, 1))},
				{Slug: "draft", Title: "T", R2Key: "k", Status: "draft", PublishedAt: date(today.AddDate(0, 0, -1))},
			} {
				if err := s.Upsert(ctx, p); err != nil {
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

func TestUpsertIsIdempotent(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	p := Post{Slug: "a", Title: "First", R2Key: "posts/a.md", Status: "draft"}
	if err := s.Upsert(ctx, p); err != nil {
		t.Fatal(err)
	}
	p.Title = "Second"
	if err := s.Upsert(ctx, p); err != nil {
		t.Fatal(err)
	}
	var n int
	var title string
	s.pool.QueryRow(ctx, "SELECT count(*), max(title) FROM posts").Scan(&n, &title)
	if n != 1 || title != "Second" {
		t.Errorf("rows = %d, title = %q; want 1 row titled Second", n, title)
	}
}

func slugs(ps []Post) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Slug
	}
	return out
}
