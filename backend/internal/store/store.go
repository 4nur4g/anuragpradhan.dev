// Package store holds post metadata in Postgres. Post bodies live in R2;
// this table only points at them.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang-migrate/migrate/v4"
	pgxmigrate "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"anuragpradhan.dev/backend/migrations"
)

// ErrNotFound is returned when no visible post matches.
var ErrNotFound = errors.New("post not found")

// ErrConflict is returned by Save when the post changed after the caller
// loaded it, or when a new post's slug is already taken.
var ErrConflict = errors.New("post changed since it was loaded")

// AnyRevision makes Save overwrite whatever is there, as the publisher CLI
// does for posts it last wrote itself.
const AnyRevision = -1

// Post is one row of the posts table.
type Post struct {
	Slug        string
	Title       string
	Description string
	Tags        []string
	R2Key       string
	ReadingTime int
	Status      string
	PublishedAt *time.Time
	UpdatedAt   time.Time
	// OGKey is the bucket key of the post's share card; "" if it has none.
	OGKey string
	// Revision counts saves; every Save increments it.
	Revision int
	// EditedVia is "cli", "web" (the site's editor) or "mcp" (the MCP
	// server): whichever saved the post last.
	EditedVia string
}

// Store wraps a connection pool.
type Store struct {
	pool *pgxpool.Pool
	// tz is the author's IANA time zone. Frontmatter dates are wall-clock
	// times there, stored as if UTC: "2026-10-06" is 2026-10-06T00:00Z, so it
	// displays as Oct 6 everywhere, and goes live at midnight in tz.
	tz string
}

// Connect opens a pool and checks the database is reachable.
func Connect(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Store{pool: pool, tz: "UTC"}, nil
}

// SetTimeZone sets the author's time zone used to decide when a dated post
// goes live. It must be a valid IANA name (e.g. "Asia/Kolkata").
func (s *Store) SetTimeZone(name string) error {
	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("time zone %q: %w", name, err)
	}
	s.tz = name
	return nil
}

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// Ping checks the database is still reachable (used by /healthz).
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }

// Migrate applies any pending embedded migrations. golang-migrate takes a
// Postgres advisory lock first, so two instances booting at once are safe,
// and already-applied versions are skipped.
func (s *Store) Migrate() error {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return err
	}
	db := stdlib.OpenDBFromPool(s.pool)
	defer db.Close()

	driver, err := pgxmigrate.WithInstance(db, &pgxmigrate.Config{})
	if err != nil {
		return err
	}
	m, err := migrate.NewWithInstance("iofs", src, "pgx5", driver)
	if err != nil {
		return err
	}
	// The driver holds a pooled connection until closed; without this,
	// pool.Close() at shutdown waits for it forever.
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}

const columns = `slug, title, description, tags, r2_key, reading_time, status, published_at, updated_at, og_key, revision, edited_via`

// visible is the single definition of "on the site": published, and its date
// has arrived on the author's wall clock. $1 is the author's time zone:
// `now() AT TIME ZONE $1` is the wall-clock time there, and the second
// AT TIME ZONE reinterprets it as UTC to match how dates are stored.
const visible = `status = 'published' AND published_at <= (now() AT TIME ZONE $1) AT TIME ZONE 'UTC'`

func scan(row pgx.Row) (Post, error) {
	var p Post
	err := row.Scan(&p.Slug, &p.Title, &p.Description, &p.Tags, &p.R2Key,
		&p.ReadingTime, &p.Status, &p.PublishedAt, &p.UpdatedAt, &p.OGKey, &p.Revision, &p.EditedVia)
	return p, err
}

// ListPublished returns visible posts, newest first.
func (s *Store) ListPublished(ctx context.Context) ([]Post, error) {
	return s.list(ctx, `SELECT `+columns+` FROM posts WHERE `+visible+` ORDER BY published_at DESC`, s.tz)
}

// ListAll returns every post, drafts and future-dated ones included: undated
// drafts first, then newest first.
func (s *Store) ListAll(ctx context.Context) ([]Post, error) {
	return s.list(ctx, `SELECT `+columns+` FROM posts ORDER BY published_at DESC NULLS FIRST, updated_at DESC`)
}

func (s *Store) list(ctx context.Context, query string, args ...any) ([]Post, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	posts := []Post{}
	for rows.Next() {
		p, err := scan(rows)
		if err != nil {
			return nil, err
		}
		posts = append(posts, p)
	}
	return posts, rows.Err()
}

// GetPublished returns one visible post by slug.
func (s *Store) GetPublished(ctx context.Context, slug string) (Post, error) {
	p, err := scan(s.pool.QueryRow(ctx,
		`SELECT `+columns+` FROM posts WHERE slug = $2 AND `+visible, s.tz, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return Post{}, ErrNotFound
	}
	return p, err
}

// GetAny returns one post by slug, whatever its status or date.
func (s *Store) GetAny(ctx context.Context, slug string) (Post, error) {
	p, err := scan(s.pool.QueryRow(ctx, `SELECT `+columns+` FROM posts WHERE slug = $1`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return Post{}, ErrNotFound
	}
	return p, err
}

// Save writes one post and returns its new revision. expected is the
// revision the caller loaded: 0 creates a new post (ErrConflict if the slug
// is taken), n updates the post only if it is still at revision n
// (ErrConflict otherwise), and AnyRevision inserts or overwrites.
func (s *Store) Save(ctx context.Context, p Post, expected int) (int, error) {
	if p.Tags == nil {
		p.Tags = []string{} // pgx sends a nil slice as NULL; the column is NOT NULL
	}
	if p.EditedVia == "" {
		p.EditedVia = "cli"
	}
	args := []any{p.Slug, p.Title, p.Description, p.Tags, p.R2Key, p.ReadingTime, p.Status, p.PublishedAt, p.OGKey, p.EditedVia}

	const insert = `
		INSERT INTO posts (slug, title, description, tags, r2_key, reading_time, status, published_at, og_key, edited_via, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now())`
	const set = `
			title        = $2,
			description  = $3,
			tags         = $4,
			r2_key       = $5,
			reading_time = $6,
			status       = $7,
			published_at = $8,
			og_key       = $9,
			edited_via   = $10,
			updated_at   = now()`

	var query string
	switch {
	case expected == AnyRevision:
		query = insert + ` ON CONFLICT (slug) DO UPDATE SET` + set + `, revision = posts.revision + 1 RETURNING revision`
	case expected == 0:
		query = insert + ` ON CONFLICT (slug) DO NOTHING RETURNING revision`
	default:
		query = `UPDATE posts SET` + set + `, revision = revision + 1 WHERE slug = $1 AND revision = $11 RETURNING revision`
		args = append(args, expected)
	}

	var rev int
	err := s.pool.QueryRow(ctx, query, args...).Scan(&rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrConflict
	}
	if err != nil {
		return 0, fmt.Errorf("save %s: %w", p.Slug, err)
	}
	return rev, nil
}

// SetOGKey points a post at a redrawn share card. It leaves the revision
// alone: the post itself hasn't changed, so an editor open on it can still
// save.
func (s *Store) SetOGKey(ctx context.Context, slug, key string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE posts SET og_key = $2 WHERE slug = $1`, slug, key)
	if err != nil {
		return fmt.Errorf("set og key %s: %w", slug, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
