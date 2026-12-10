package storetest

import (
	"context"
	"errors"
	"net/url"
	"os"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"anuragpradhan.dev/backend/internal/store"
)

// Postgres returns a store on a real Postgres when TEST_DATABASE_URL is
// set, and skips the test otherwise, e.g.
//
//	TEST_DATABASE_URL=postgres://postgres:dev@localhost:5432/blog_test?sslmode=disable go test ./...
//
// Each package gets a database of its own, test_<name>, created beside the
// one in the URL, because go test runs packages at once and each wipes its
// tables. Posts and everything curated are wiped, so never point this at
// real data.
func Postgres(t *testing.T, name string) *store.Store {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgx.Connect(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	db := "test_" + name
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{db}.Sanitize()); err != nil {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || (pgErr.Code != "42P04" && pgErr.Code != "23505") { // exists, or a race to create it
			t.Fatal(err)
		}
	}
	u.Path = "/" + db
	urls.Store(name, u.String())
	s, err := store.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, `TRUNCATE posts, tags, series CASCADE; UPDATE list_revisions SET revision = 1`); err != nil {
		t.Fatal(err)
	}
	return s
}

var urls sync.Map // name → the database Postgres made for it

// Exec runs SQL on the database Postgres(t, name) made, for a test to set
// up what the store has no method for, such as deleting a post.
func Exec(t *testing.T, name, sql string, args ...any) {
	t.Helper()
	u, ok := urls.Load(name)
	if !ok {
		t.Fatalf("storetest.Exec(%q) before storetest.Postgres", name)
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, u.(string))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}
