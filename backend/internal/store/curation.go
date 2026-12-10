package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Curation (migration 0008): the managed tag list, series, and the
// homepage's Start here list. Each write is one transaction that checks the
// revision the caller loaded, so of two edits made from the same starting
// point only the first lands. The rules a caller can break come back as a
// *RuleError or *UnknownTagsError; a stale revision as a *ConflictError,
// which errors.Is matches to ErrConflict. internal/curation is the one
// caller.

// RuleError is a change that breaks a curation rule, in words for its author.
type RuleError struct{ Msg string }

func (e *RuleError) Error() string { return e.Msg }

func ruleErr(format string, a ...any) error { return &RuleError{fmt.Sprintf(format, a...)} }

// ConflictError is a change refused because what it changes moved on since
// the caller loaded it. Revision is the current one, when there is one.
type ConflictError struct {
	Msg      string
	Revision int
}

func (e *ConflictError) Error() string        { return e.Msg }
func (e *ConflictError) Is(target error) bool { return target == ErrConflict }

func stale(what string, loaded, now int) error {
	return &ConflictError{
		Msg:      fmt.Sprintf("%s changed since it was loaded (you have revision %d, it's now %d)", what, loaded, now),
		Revision: now,
	}
}

// UnknownTagsError refuses tags that aren't on the managed list.
type UnknownTagsError struct {
	Post    string   // the post being tagged
	Unknown []string // the tags refused
	Valid   []string // the list
}

func (e *UnknownTagsError) Error() string {
	noun := "tag"
	if len(e.Unknown) > 1 {
		noun = "tags"
	}
	return fmt.Sprintf("%s: %s %s not on the tag list. Use tags from the list (%s), or add a new tag to the list first",
		e.Post, noun, strings.Join(quoteAll(e.Unknown), ", "), strings.Join(e.Valid, ", "))
}

func quoteAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

// UnknownTags applies the tag rule: a post may carry a tag on the list, or
// one it already carries (so posts tagged before the list existed can still
// be saved until they're retagged). An empty list enforces nothing. It
// returns nil when every tag is allowed.
func UnknownTags(post string, list, current, proposed []string) *UnknownTagsError {
	if len(list) == 0 {
		return nil
	}
	var unknown []string
	for _, t := range proposed {
		if !slices.Contains(list, t) && !slices.Contains(current, t) && !slices.Contains(unknown, t) {
			unknown = append(unknown, t)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	valid := slices.Clone(list)
	slices.Sort(valid)
	return &UnknownTagsError{Post: post, Unknown: unknown, Valid: valid}
}

// CheckTags refuses tags a post may not be given (UnknownTags), for every
// path that saves a post: the editor, MCP and the publisher CLI.
func (s *Store) CheckTags(ctx context.Context, slug string, tags []string) error {
	list, err := s.tagSlugs(ctx, s.pool)
	if err != nil {
		return err
	}
	var current []string
	err = s.pool.QueryRow(ctx, `SELECT tags FROM posts WHERE slug = $1`, slug).Scan(&current)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if e := UnknownTags(slug, list, current, tags); e != nil {
		return e
	}
	return nil
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Store) tagSlugs(ctx context.Context, q querier) ([]string, error) {
	var list []string
	err := q.QueryRow(ctx, `SELECT coalesce(array_agg(slug ORDER BY slug), '{}') FROM tags`).Scan(&list)
	return list, err
}

// bumpList moves a list's revision on, if it is still at expected.
func bumpList(ctx context.Context, tx pgx.Tx, name, what string, expected int) (int, error) {
	var rev int
	err := tx.QueryRow(ctx,
		`UPDATE list_revisions SET revision = revision + 1 WHERE name = $1 AND revision = $2 RETURNING revision`,
		name, expected).Scan(&rev)
	if errors.Is(err, pgx.ErrNoRows) {
		var now int
		if err := tx.QueryRow(ctx, `SELECT revision FROM list_revisions WHERE name = $1`, name).Scan(&now); err != nil {
			return 0, err
		}
		return 0, stale(what, expected, now)
	}
	return rev, err
}

func listRevision(ctx context.Context, q querier, name string) (int, error) {
	var rev int
	err := q.QueryRow(ctx, `SELECT revision FROM list_revisions WHERE name = $1`, name).Scan(&rev)
	return rev, err
}

// readTx runs fn in a read-only transaction that sees one snapshot.
func (s *Store) readTx(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, fn)
}

// ── tags ──────────────────────────────────────────────────────────────────

// Tag is one entry of the managed tag list.
type Tag struct {
	Slug        string
	Label       string
	Description string
	UpdatedAt   time.Time
	// Posts carry it, drafts included; Published of them are on the site.
	Posts, Published int
}

// UnlistedTag is a tag posts carry that isn't on the list: left from before
// the list existed, until they're retagged.
type UnlistedTag struct {
	Slug  string
	Posts int
}

// TagList is the managed list and its revision.
type TagList struct {
	Tags     []Tag
	Unlisted []UnlistedTag
	Revision int
}

// ListTags returns the tag list, by label, with how many posts carry each.
func (s *Store) ListTags(ctx context.Context) (TagList, error) {
	out := TagList{Tags: []Tag{}, Unlisted: []UnlistedTag{}}
	err := s.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT t.slug, t.label, t.description, t.updated_at,
			       count(p.id), count(p.id) FILTER (WHERE `+visible+`)
			  FROM tags t LEFT JOIN posts p ON t.slug = ANY(p.tags)
			 GROUP BY t.slug
			 ORDER BY lower(t.label), t.slug`, s.tz)
		if err != nil {
			return err
		}
		out.Tags, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Tag, error) {
			var t Tag
			err := r.Scan(&t.Slug, &t.Label, &t.Description, &t.UpdatedAt, &t.Posts, &t.Published)
			return t, err
		})
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `
			SELECT tag, count(*) FROM posts, unnest(tags) AS tag
			 WHERE tag NOT IN (SELECT slug FROM tags)
			 GROUP BY tag ORDER BY tag`)
		if err != nil {
			return err
		}
		out.Unlisted, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (UnlistedTag, error) {
			var t UnlistedTag
			err := r.Scan(&t.Slug, &t.Posts)
			return t, err
		})
		if err != nil {
			return err
		}
		out.Revision, err = listRevision(ctx, tx, "tags")
		return err
	})
	return out, err
}

// PutTag adds a tag to the list, or changes its label and description, if
// the list is still at revision expected. It returns the list's new
// revision.
func (s *Store) PutTag(ctx context.Context, t Tag, expected int) (int, error) {
	var rev int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if rev, err = bumpList(ctx, tx, "tags", "the tag list", expected); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO tags (slug, label, description) VALUES ($1, $2, $3)
			ON CONFLICT (slug) DO UPDATE SET label = $2, description = $3, updated_at = now()`,
			t.Slug, t.Label, t.Description)
		return err
	})
	return rev, err
}

// PostRevision is a post's revision after a curation change saved it.
type PostRevision struct {
	Slug     string
	Revision int
}

// Merged is the outcome of MergeTag.
type Merged struct {
	Revision int            // the tag list's
	Posts    []PostRevision // the posts retagged
}

// MergeTag moves every post from one tag to another, then deletes the
// first. Each post it retags is saved as a new revision, so an editor open
// on one can't save the old tag back. via is what to record in edited_via.
func (s *Store) MergeTag(ctx context.Context, from, into string, expected int, via string) (Merged, error) {
	out := Merged{Posts: []PostRevision{}}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if out.Revision, err = bumpList(ctx, tx, "tags", "the tag list", expected); err != nil {
			return err
		}
		var found []string
		if err := tx.QueryRow(ctx, `SELECT coalesce(array_agg(slug), '{}') FROM tags WHERE slug IN ($1, $2)`, from, into).Scan(&found); err != nil {
			return err
		}
		if !slices.Contains(found, from) {
			return ErrNotFound
		}
		if !slices.Contains(found, into) {
			return ruleErr("there's no tag %q to merge into; add it to the list first", into)
		}
		// Replace in place, then drop the repeat if a post had both.
		rows, err := tx.Query(ctx, `
			UPDATE posts SET
			       tags = ARRAY(SELECT t FROM unnest(array_replace(tags, $1, $2)) WITH ORDINALITY AS u(t, i)
			                     GROUP BY t ORDER BY min(i)),
			       revision = revision + 1,
			       edited_via = $3
			 WHERE $1 = ANY(tags)
			RETURNING slug, revision`, from, into, via)
		if err != nil {
			return err
		}
		if out.Posts, err = collectRevisions(rows); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM tags WHERE slug = $1`, from)
		return err
	})
	if err != nil {
		return Merged{}, err
	}
	slices.SortFunc(out.Posts, func(a, b PostRevision) int { return strings.Compare(a.Slug, b.Slug) })
	return out, nil
}

func collectRevisions(rows pgx.Rows) ([]PostRevision, error) {
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PostRevision, error) {
		var p PostRevision
		err := r.Scan(&p.Slug, &p.Revision)
		return p, err
	})
}

// DeleteTag removes a tag no post carries from the list.
func (s *Store) DeleteTag(ctx context.Context, slug string, expected int) (int, error) {
	var rev int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if rev, err = bumpList(ctx, tx, "tags", "the tag list", expected); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM posts WHERE $1 = ANY(tags)`, slug).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ruleErr("%q is on %d %s: merge it into another tag, or retag %s first",
				slug, n, plural(n, "post", "posts"), plural(n, "it", "them"))
		}
		tag, err := tx.Exec(ctx, `DELETE FROM tags WHERE slug = $1`, slug)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
	return rev, err
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// TagChange is one post's new tags, made from revision Revision.
type TagChange struct {
	Slug     string
	Revision int
	Tags     []string
}

// RetagPosts changes many posts' tags at once, all or none: refused as a
// whole if any post moved past the revision given, or would get a tag
// UnknownTags refuses. A post whose tags don't change keeps its revision.
func (s *Store) RetagPosts(ctx context.Context, changes []TagChange, via string) ([]PostRevision, error) {
	out := make([]PostRevision, 0, len(changes))
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		list, err := s.tagSlugs(ctx, tx)
		if err != nil {
			return err
		}
		for _, c := range changes {
			var (
				current []string
				rev     int
			)
			err := tx.QueryRow(ctx, `SELECT tags, revision FROM posts WHERE slug = $1 FOR UPDATE`, c.Slug).Scan(&current, &rev)
			if errors.Is(err, pgx.ErrNoRows) {
				return ruleErr("there's no post %q", c.Slug)
			}
			if err != nil {
				return err
			}
			if rev != c.Revision {
				return stale(c.Slug, c.Revision, rev)
			}
			if e := UnknownTags(c.Slug, list, current, c.Tags); e != nil {
				return e
			}
			if slices.Equal(current, c.Tags) {
				out = append(out, PostRevision{c.Slug, rev})
				continue
			}
			tags := c.Tags
			if tags == nil {
				tags = []string{}
			}
			if err := tx.QueryRow(ctx,
				`UPDATE posts SET tags = $2, revision = revision + 1, edited_via = $3 WHERE slug = $1 RETURNING revision`,
				c.Slug, tags, via).Scan(&rev); err != nil {
				return err
			}
			out = append(out, PostRevision{c.Slug, rev})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// ── series ────────────────────────────────────────────────────────────────

// Series is an ordered group of posts.
type Series struct {
	Slug        string
	Title       string
	Description string
	Position    int // order on the homepage
	Revision    int
	UpdatedAt   time.Time
	Parts       []Part // in order, drafts included
}

// Part is a post in a list (a series or Start here), with where it stands.
type Part struct {
	Post
	Part int  // 1, 2, 3…
	Live bool // on the site: published and its date has arrived
}

const seriesColumns = `id, slug, title, description, position, revision, updated_at`

func scanSeries(r pgx.Row) (int64, Series, error) {
	var (
		id int64
		s  Series
	)
	err := r.Scan(&id, &s.Slug, &s.Title, &s.Description, &s.Position, &s.Revision, &s.UpdatedAt)
	s.Parts = []Part{}
	return id, s, err
}

// partColumns are a post's columns, its place in a list, and whether it's
// live, for a query joining posts to a list as l. $1 is the time zone.
const partColumns = `p.slug, p.title, p.description, p.tags, p.r2_key, p.reading_time, p.status, p.published_at,
	p.updated_at, p.og_key, p.revision, p.edited_via, l.position,
	(p.status = 'published' AND p.published_at <= (now() AT TIME ZONE $1) AT TIME ZONE 'UTC')`

func scanPart(r pgx.Row, extra ...any) (Part, error) {
	var p Part
	dest := append([]any{&p.Slug, &p.Title, &p.Description, &p.Tags, &p.R2Key, &p.ReadingTime, &p.Status, &p.PublishedAt,
		&p.UpdatedAt, &p.OGKey, &p.Revision, &p.EditedVia, &p.Part, &p.Live}, extra...)
	err := r.Scan(dest...)
	return p, err
}

// ListSeries returns every series in homepage order, with its parts.
func (s *Store) ListSeries(ctx context.Context) ([]Series, error) {
	var out []Series
	err := s.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+seriesColumns+` FROM series ORDER BY position, slug`)
		if err != nil {
			return err
		}
		byID := map[int64]int{}
		out = []Series{}
		for rows.Next() {
			id, sr, err := scanSeries(rows)
			if err != nil {
				return err
			}
			byID[id] = len(out)
			out = append(out, sr)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT `+partColumns+`, l.series_id
			FROM series_posts l JOIN posts p ON p.id = l.post_id ORDER BY l.series_id, l.position`, s.tz)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			p, err := scanPart(rows, &id)
			if err != nil {
				return err
			}
			i := byID[id]
			out[i].Parts = append(out[i].Parts, p)
		}
		return rows.Err()
	})
	return out, err
}

// GetSeries returns one series with its parts.
func (s *Store) GetSeries(ctx context.Context, slug string) (Series, error) {
	var out Series
	err := s.readTx(ctx, func(tx pgx.Tx) error {
		id, sr, err := scanSeries(tx.QueryRow(ctx, `SELECT `+seriesColumns+` FROM series WHERE slug = $1`, slug))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if sr.Parts, err = s.parts(ctx, tx, id); err != nil {
			return err
		}
		out = sr
		return nil
	})
	return out, err
}

func (s *Store) parts(ctx context.Context, q querier, seriesID int64) ([]Part, error) {
	rows, err := q.Query(ctx, `SELECT `+partColumns+`
		FROM series_posts l JOIN posts p ON p.id = l.post_id WHERE l.series_id = $2 ORDER BY l.position`, s.tz, seriesID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Part, error) { return scanPart(r) })
}

// postIDs resolves slugs to post ids, in order; a *RuleError names any
// that don't exist.
func postIDs(ctx context.Context, tx pgx.Tx, slugs []string) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT slug, id FROM posts WHERE slug = ANY($1)`, slugs)
	if err != nil {
		return nil, err
	}
	ids := map[string]int64{}
	for rows.Next() {
		var (
			slug string
			id   int64
		)
		if err := rows.Scan(&slug, &id); err != nil {
			return nil, err
		}
		ids[slug] = id
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]int64, len(slugs))
	var missing []string
	for i, slug := range slugs {
		id, ok := ids[slug]
		if !ok {
			missing = append(missing, slug)
		}
		out[i] = id
	}
	if len(missing) > 0 {
		return nil, ruleErr("there's no post %s", strings.Join(quoteAll(missing), ", "))
	}
	return out, nil
}

// setParts makes a series exactly these posts, in this order.
func setParts(ctx context.Context, tx pgx.Tx, seriesID int64, ids []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM series_posts WHERE series_id = $1`, seriesID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO series_posts (series_id, post_id, position)
		SELECT $1, id, ord FROM unnest($2::bigint[]) WITH ORDINALITY AS u(id, ord)`, seriesID, ids)
	return err
}

func partIDs(ctx context.Context, tx pgx.Tx, seriesID int64) ([]int64, error) {
	rows, err := tx.Query(ctx, `SELECT post_id FROM series_posts WHERE series_id = $1 ORDER BY position`, seriesID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// takeFrom removes posts from whatever other series they're in, closing
// the gaps and moving those series' revisions on.
func takeFrom(ctx context.Context, tx pgx.Tx, keep int64, ids []int64) error {
	rows, err := tx.Query(ctx, `SELECT DISTINCT series_id FROM series_posts WHERE post_id = ANY($1) AND series_id <> $2`, ids, keep)
	if err != nil {
		return err
	}
	others, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	for _, other := range others {
		cur, err := partIDs(ctx, tx, other)
		if err != nil {
			return err
		}
		rest := slices.DeleteFunc(cur, func(id int64) bool { return slices.Contains(ids, id) })
		if err := setParts(ctx, tx, other, rest); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE series SET revision = revision + 1, updated_at = now() WHERE id = $1`, other); err != nil {
			return err
		}
	}
	return nil
}

// PutSeries creates a series (expected 0) or replaces one still at revision
// expected: its details and its parts, in order. A post already in another
// series is refused, unless move, which takes it out of that one. It
// returns the series' new revision.
func (s *Store) PutSeries(ctx context.Context, sr Series, posts []string, expected int, move bool) (int, error) {
	var rev int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var id int64
		if expected == 0 {
			err := tx.QueryRow(ctx, `
				INSERT INTO series (slug, title, description, position) VALUES ($1, $2, $3, $4)
				ON CONFLICT (slug) DO NOTHING RETURNING id, revision`,
				sr.Slug, sr.Title, sr.Description, sr.Position).Scan(&id, &rev)
			if errors.Is(err, pgx.ErrNoRows) {
				return &ConflictError{Msg: fmt.Sprintf("a series with slug %q already exists", sr.Slug)}
			}
			if err != nil {
				return err
			}
		} else {
			err := tx.QueryRow(ctx, `
				UPDATE series SET title = $3, description = $4, position = $5, revision = revision + 1, updated_at = now()
				 WHERE slug = $1 AND revision = $2 RETURNING id, revision`,
				sr.Slug, expected, sr.Title, sr.Description, sr.Position).Scan(&id, &rev)
			if errors.Is(err, pgx.ErrNoRows) {
				return seriesMissingOrStale(ctx, tx, sr.Slug, expected)
			}
			if err != nil {
				return err
			}
		}
		ids, err := postIDs(ctx, tx, posts)
		if err != nil {
			return err
		}
		if !move {
			if err := inOtherSeries(ctx, tx, id, ids); err != nil {
				return err
			}
		}
		if err := takeFrom(ctx, tx, id, ids); err != nil {
			return err
		}
		return setParts(ctx, tx, id, ids)
	})
	return rev, err
}

// inOtherSeries refuses posts that are parts of a series other than id.
func inOtherSeries(ctx context.Context, tx pgx.Tx, id int64, ids []int64) error {
	rows, err := tx.Query(ctx, `
		SELECT p.slug, s.slug, l.position FROM series_posts l
		  JOIN posts p ON p.id = l.post_id JOIN series s ON s.id = l.series_id
		 WHERE l.post_id = ANY($1) AND l.series_id <> $2 ORDER BY p.slug`, ids, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var taken []string
	for rows.Next() {
		var (
			post, series string
			part         int
		)
		if err := rows.Scan(&post, &series, &part); err != nil {
			return err
		}
		taken = append(taken, fmt.Sprintf("%s is part %d of %s", post, part, series))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(taken) > 0 {
		return ruleErr("a post can be in only one series: %s. Take it out of that series first, or move it", strings.Join(taken, "; "))
	}
	return nil
}

func seriesMissingOrStale(ctx context.Context, tx pgx.Tx, slug string, expected int) error {
	var now int
	err := tx.QueryRow(ctx, `SELECT revision FROM series WHERE slug = $1`, slug).Scan(&now)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return stale("series "+slug, expected, now)
}

// DeleteSeries removes a series still at revision expected. Its posts are
// untouched; they're just no longer grouped.
func (s *Store) DeleteSeries(ctx context.Context, slug string, expected int) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM series WHERE slug = $1 AND revision = $2`, slug, expected)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return seriesMissingOrStale(ctx, tx, slug, expected)
		}
		return nil
	})
}

// Place is where a post stands in its series.
type Place struct {
	Series   string // the series' slug
	Title    string // the series' title
	Part, Of int
	Revision int // the series'
}

// SetPostSeries puts a post into a series as part (0: the last part),
// moves it to another part or series, or, with series "", takes it out of
// the one it's in. expected is the revision of the series changed: the one
// it goes into, or the one it leaves. A series it leaves for another one is
// renumbered and moves on too. The result is the post's new place, nil if
// it's in none.
func (s *Store) SetPostSeries(ctx context.Context, post, series string, part, expected int) (*Place, error) {
	var out *Place
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var postID int64
		err := tx.QueryRow(ctx, `SELECT id FROM posts WHERE slug = $1`, post).Scan(&postID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var (
			curID   int64
			curSlug string
			curRev  int
		)
		err = tx.QueryRow(ctx, `
			SELECT s.id, s.slug, s.revision FROM series_posts l JOIN series s ON s.id = l.series_id
			 WHERE l.post_id = $1 FOR UPDATE OF s`, postID).Scan(&curID, &curSlug, &curRev)
		inOne := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		if series == "" {
			if !inOne {
				return nil // already in none
			}
			if curRev != expected {
				return stale("series "+curSlug, expected, curRev)
			}
			return takeFrom(ctx, tx, 0, []int64{postID})
		}

		var (
			id    int64
			rev   int
			title string
		)
		err = tx.QueryRow(ctx, `SELECT id, revision, title FROM series WHERE slug = $1 FOR UPDATE`, series).Scan(&id, &rev, &title)
		if errors.Is(err, pgx.ErrNoRows) {
			return ruleErr("there's no series %q", series)
		}
		if err != nil {
			return err
		}
		if rev != expected {
			return stale("series "+series, expected, rev)
		}
		ids, err := partIDs(ctx, tx, id)
		if err != nil {
			return err
		}
		ids = slices.DeleteFunc(ids, func(p int64) bool { return p == postID })
		switch {
		case part == 0:
			part = len(ids) + 1
		case part < 1 || part > len(ids)+1:
			return ruleErr("part must be from 1 to %d in %s", len(ids)+1, series)
		}
		ids = slices.Insert(ids, part-1, postID)
		if inOne && curID != id {
			if err := takeFrom(ctx, tx, id, []int64{postID}); err != nil {
				return err
			}
		}
		if err := setParts(ctx, tx, id, ids); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `UPDATE series SET revision = revision + 1, updated_at = now() WHERE id = $1 RETURNING revision`, id).Scan(&rev); err != nil {
			return err
		}
		out = &Place{Series: series, Title: title, Part: part, Of: len(ids), Revision: rev}
		return nil
	})
	return out, err
}

// ── Start here ────────────────────────────────────────────────────────────

// StartHere is the homepage's reading list, in order, drafts included.
type StartHere struct {
	Posts    []Part
	Revision int
}

// GetStartHere returns the Start here list.
func (s *Store) GetStartHere(ctx context.Context) (StartHere, error) {
	var out StartHere
	err := s.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+partColumns+`
			FROM start_here l JOIN posts p ON p.id = l.post_id ORDER BY l.position`, s.tz)
		if err != nil {
			return err
		}
		if out.Posts, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Part, error) { return scanPart(r) }); err != nil {
			return err
		}
		out.Revision, err = listRevision(ctx, tx, "start_here")
		return err
	})
	return out, err
}

// PutStartHere replaces the Start here list, if it's still at revision
// expected, and returns its new revision.
func (s *Store) PutStartHere(ctx context.Context, posts []string, expected int) (int, error) {
	var rev int
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if rev, err = bumpList(ctx, tx, "start_here", "Start here", expected); err != nil {
			return err
		}
		ids, err := postIDs(ctx, tx, posts)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM start_here`); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO start_here (post_id, position)
			SELECT id, ord FROM unnest($1::bigint[]) WITH ORDINALITY AS u(id, ord)`, ids)
		return err
	})
	return rev, err
}
