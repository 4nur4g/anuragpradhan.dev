// Package curation arranges posts for readers: the managed tag list, series
// (ordered groups of posts) and the homepage's Start here list. The site's
// admin API (internal/api) and the MCP server (internal/mcpserver) both
// change them through this one service, so the rules, revision checks and
// cache purges are the same whichever is used, as internal/editing does for
// saving posts.
//
// The rules:
//   - a post's tags must be on the list, unless it already carries them
//     (store.UnknownTags; an empty list enforces nothing);
//   - a post is in at most one series;
//   - Start here has 1 to 6 posts (4 or 5 read best);
//   - every list and series has a revision, and a change made from a stale
//     one is refused rather than overwriting someone else's.
//
// Errors: *InvalidError for a broken rule (in words for its author),
// store.ErrConflict (a *store.ConflictError) for a stale revision, and
// store.ErrNotFound for a tag or series that doesn't exist.
package curation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/store"
)

// Store is what curation reads and writes; *store.Store is one.
type Store interface {
	ListPublished(ctx context.Context) ([]store.Post, error)

	ListTags(ctx context.Context) (store.TagList, error)
	PutTag(ctx context.Context, t store.Tag, expected int) (int, error)
	MergeTag(ctx context.Context, from, into string, expected int, via string) (store.Merged, error)
	DeleteTag(ctx context.Context, slug string, expected int) (int, error)
	RetagPosts(ctx context.Context, changes []store.TagChange, via string) ([]store.PostRevision, error)

	ListSeries(ctx context.Context) ([]store.Series, error)
	GetSeries(ctx context.Context, slug string) (store.Series, error)
	PutSeries(ctx context.Context, s store.Series, posts []string, expected int, move bool) (int, error)
	DeleteSeries(ctx context.Context, slug string, expected int) error
	SetPostSeries(ctx context.Context, post, series string, part, expected int) (*store.Place, error)

	GetStartHere(ctx context.Context) (store.StartHere, error)
	PutStartHere(ctx context.Context, posts []string, expected int) (int, error)
}

// Purger clears cached pages; *purge.Client is one.
type Purger interface {
	Tags(ctx context.Context, tags ...string) error
}

// Service is the one way posts are curated.
type Service struct {
	Store Store
	Purge Purger // nil: nothing caches this environment
}

// InvalidError is a change that breaks a rule, in words for its author.
type InvalidError struct{ Err error }

func (e *InvalidError) Error() string { return e.Err.Error() }
func (e *InvalidError) Unwrap() error { return e.Err }

func invalid(format string, a ...any) error { return &InvalidError{fmt.Errorf(format, a...)} }

// PurgeWarning is set on a change that went through while Cloudflare kept
// the old pages.
const PurgeWarning = "Saved, but Cloudflare still has the old pages; they update within the hour."

// Start here's limits: it may hold MinStartHere to MaxStartHere posts, and
// reads best with 4 or 5.
const (
	MinStartHere = 1
	MaxStartHere = 6
)

// Lengths a label, title or description may have, in characters.
const (
	MaxLabel       = 60
	MaxTitle       = 120
	MaxDescription = 500
)

// done finishes a write: store errors that break a rule become
// *InvalidError, and a change that went through purges the cached pages
// (every curation change shows on some page). It returns the warning to
// pass on, if any.
func (s *Service) done(ctx context.Context, what string, err error) (string, error) {
	var (
		rule    *store.RuleError
		unknown *store.UnknownTagsError
	)
	switch {
	case errors.As(err, &rule), errors.As(err, &unknown):
		return "", &InvalidError{err}
	case err != nil:
		return "", err
	}
	if s.Purge == nil {
		return "", nil
	}
	if err := s.Purge.Tags(ctx, purge.HTML); err != nil {
		slog.Error("purge after curation", "change", what, "err", err)
		return PurgeWarning, nil
	}
	return "", nil
}

// ── tags ──────────────────────────────────────────────────────────────────

// Tags returns the managed list with its revision.
func (s *Service) Tags(ctx context.Context) (store.TagList, error) { return s.Store.ListTags(ctx) }

// TagInput is a tag's details.
type TagInput struct {
	Label       string
	Description string
}

// Changed is the outcome of a change to a list or series.
type Changed struct {
	Revision int
	Warning  string
}

// SaveTag adds a tag to the list or changes its label and description.
// expected is the list's revision.
func (s *Service) SaveTag(ctx context.Context, slug string, in TagInput, expected int) (Changed, error) {
	t := store.Tag{Slug: slug, Label: strings.TrimSpace(in.Label), Description: strings.TrimSpace(in.Description)}
	switch {
	case !frontmatter.ValidSlug(slug):
		return Changed{}, invalid("tag %q must be lowercase words joined by hyphens, like real-time", slug)
	case t.Label == "":
		return Changed{}, invalid("a tag needs a label, the name readers see")
	case len([]rune(t.Label)) > MaxLabel:
		return Changed{}, invalid("a tag's label can be at most %d characters", MaxLabel)
	case len([]rune(t.Description)) > MaxDescription:
		return Changed{}, invalid("a tag's description can be at most %d characters", MaxDescription)
	}
	rev, err := s.Store.PutTag(ctx, t, expected)
	warning, err := s.done(ctx, "save tag "+slug, err)
	return Changed{Revision: rev, Warning: warning}, err
}

// Merged is the outcome of MergeTag.
type Merged struct {
	Revision int                  // the tag list's
	Posts    []store.PostRevision // each post retagged, at its new revision
	Warning  string
}

// MergeTag moves every post from one tag to another and deletes the first.
// expected is the list's revision; via ("web" or "mcp") is recorded on the
// posts it changes, which move on a revision.
func (s *Service) MergeTag(ctx context.Context, from, into string, expected int, via string) (Merged, error) {
	if from == into {
		return Merged{}, invalid("a tag can't be merged into itself")
	}
	m, err := s.Store.MergeTag(ctx, from, into, expected, via)
	warning, err := s.done(ctx, "merge tag "+from, err)
	return Merged{Revision: m.Revision, Posts: m.Posts, Warning: warning}, err
}

// DeleteTag removes a tag no post carries. expected is the list's revision.
func (s *Service) DeleteTag(ctx context.Context, slug string, expected int) (Changed, error) {
	rev, err := s.Store.DeleteTag(ctx, slug, expected)
	warning, err := s.done(ctx, "delete tag "+slug, err)
	return Changed{Revision: rev, Warning: warning}, err
}

// Retagged is the outcome of SetPostTags.
type Retagged struct {
	Posts   []store.PostRevision
	Warning string
}

// SetPostTags changes many posts' tags in one go, all or none, with one
// purge. Each change carries the revision of the post it was made from.
func (s *Service) SetPostTags(ctx context.Context, changes []store.TagChange, via string) (Retagged, error) {
	if len(changes) == 0 {
		return Retagged{}, invalid("give at least one post to retag")
	}
	seen := map[string]bool{}
	clean := make([]store.TagChange, len(changes))
	for i, c := range changes {
		switch {
		case seen[c.Slug]:
			return Retagged{}, invalid("%s is listed twice", c.Slug)
		case c.Revision < 1:
			return Retagged{}, invalid("%s: give the revision you loaded the post at", c.Slug)
		}
		seen[c.Slug] = true
		clean[i] = store.TagChange{Slug: c.Slug, Revision: c.Revision, Tags: CleanTags(c.Tags)}
	}
	posts, err := s.Store.RetagPosts(ctx, clean, via)
	warning, err := s.done(ctx, "retag posts", err)
	return Retagged{Posts: posts, Warning: warning}, err
}

// CleanTags trims tags and drops empty and repeated ones.
func CleanTags(in []string) []string {
	out := []string{}
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// ── series ────────────────────────────────────────────────────────────────

// Series returns every series in homepage order, drafts included.
func (s *Service) Series(ctx context.Context) ([]store.Series, error) { return s.Store.ListSeries(ctx) }

// GetSeries returns one series, drafts included.
func (s *Service) GetSeries(ctx context.Context, slug string) (store.Series, error) {
	return s.Store.GetSeries(ctx, slug)
}

// SeriesInput is a whole series as saved.
type SeriesInput struct {
	Title       string
	Description string
	Position    int      // order on the homepage, low first
	Posts       []string // its parts, in order
	// Move takes posts out of another series they're in, instead of
	// refusing them.
	Move bool
}

// SaveSeries creates a series (expected 0) or replaces one at revision
// expected.
func (s *Service) SaveSeries(ctx context.Context, slug string, in SeriesInput, expected int) (Changed, error) {
	sr := store.Series{Slug: slug, Title: strings.TrimSpace(in.Title), Description: strings.TrimSpace(in.Description), Position: in.Position}
	switch {
	case expected < 0:
		return Changed{}, invalid("revision must be 0 (a new series) or the one you loaded")
	case !frontmatter.ValidSlug(slug):
		return Changed{}, invalid("series %q must be lowercase words joined by hyphens", slug)
	case sr.Title == "":
		return Changed{}, invalid("a series needs a title")
	case len([]rune(sr.Title)) > MaxTitle:
		return Changed{}, invalid("a series title can be at most %d characters", MaxTitle)
	case len([]rune(sr.Description)) > MaxDescription:
		return Changed{}, invalid("a series description can be at most %d characters", MaxDescription)
	}
	posts := in.Posts
	if posts == nil {
		posts = []string{}
	}
	if dup := firstRepeat(posts); dup != "" {
		return Changed{}, invalid("%s is in the series twice", dup)
	}
	rev, err := s.Store.PutSeries(ctx, sr, posts, expected, in.Move)
	warning, err := s.done(ctx, "save series "+slug, err)
	return Changed{Revision: rev, Warning: warning}, err
}

func firstRepeat(in []string) string {
	seen := map[string]bool{}
	for _, s := range in {
		if seen[s] {
			return s
		}
		seen[s] = true
	}
	return ""
}

// DeleteSeries removes the grouping; the posts are untouched.
func (s *Service) DeleteSeries(ctx context.Context, slug string, expected int) (Changed, error) {
	err := s.Store.DeleteSeries(ctx, slug, expected)
	warning, err := s.done(ctx, "delete series "+slug, err)
	return Changed{Warning: warning}, err
}

// Placed is the outcome of SetPostSeries.
type Placed struct {
	Place   *store.Place // nil: in no series
	Warning string
}

// SetPostSeries puts a post into series as part (0: at the end), moves it,
// or with series "" takes it out of its series. expected is the revision of
// the series changed: the one it goes into, or the one it leaves.
func (s *Service) SetPostSeries(ctx context.Context, post, series string, part, expected int) (Placed, error) {
	if part < 0 {
		return Placed{}, invalid("part must be 1 or more, or left out for the end")
	}
	p, err := s.Store.SetPostSeries(ctx, post, series, part, expected)
	warning, err := s.done(ctx, "set series of "+post, err)
	return Placed{Place: p, Warning: warning}, err
}

// Place is where a post stands in its series, with its neighbours.
type Place struct {
	store.Place
	Prev, Next *store.Part
}

// Places returns where every post in a series stands, drafts counted, by
// post slug: what the editor and MCP show.
func (s *Service) Places(ctx context.Context) (map[string]Place, error) {
	all, err := s.Store.ListSeries(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]Place{}
	for _, sr := range all {
		for slug, p := range places(sr) {
			out[slug] = p
		}
	}
	return out, nil
}

// PlaceOf returns where one post stands, drafts counted; ok is false if
// it's in no series.
func (s *Service) PlaceOf(ctx context.Context, post string) (Place, bool, error) {
	all, err := s.Places(ctx)
	p, ok := all[post]
	return p, ok, err
}

func places(sr store.Series) map[string]Place {
	out := map[string]Place{}
	for i, p := range sr.Parts {
		pl := Place{Place: store.Place{Series: sr.Slug, Title: sr.Title, Part: p.Part, Of: len(sr.Parts), Revision: sr.Revision}}
		if i > 0 {
			pl.Prev = &sr.Parts[i-1]
		}
		if i < len(sr.Parts)-1 {
			pl.Next = &sr.Parts[i+1]
		}
		out[p.Slug] = pl
	}
	return out
}

// ── Start here ────────────────────────────────────────────────────────────

// StartHere returns the list, drafts included, with its revision.
func (s *Service) StartHere(ctx context.Context) (store.StartHere, error) {
	return s.Store.GetStartHere(ctx)
}

// SetStartHere replaces the list. expected is its revision.
func (s *Service) SetStartHere(ctx context.Context, posts []string, expected int) (Changed, error) {
	switch n := len(posts); {
	case n < MinStartHere || n > MaxStartHere:
		return Changed{}, invalid("Start here takes %d to %d posts, not %d", MinStartHere, MaxStartHere, n)
	case firstRepeat(posts) != "":
		return Changed{}, invalid("%s is in Start here twice", firstRepeat(posts))
	}
	rev, err := s.Store.PutStartHere(ctx, posts, expected)
	warning, err := s.done(ctx, "set start here", err)
	if err != nil {
		return Changed{}, err
	}
	if n := len(posts); n < 4 || n > 5 {
		warning = strings.TrimSpace(fmt.Sprintf("Start here has %d %s; 4 or 5 read best. %s", n, plural(n, "post", "posts"), warning))
	}
	return Changed{Revision: rev, Warning: warning}, nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
