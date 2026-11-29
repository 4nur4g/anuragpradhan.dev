// Package editing saves posts on behalf of an editor that isn't the CLI: the
// site's browser editor (internal/api) and the MCP server
// (internal/mcpserver). Both save exactly the same way, so a post saved
// through either one is stored, and its cached pages purged, identically.
package editing

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"anuragpradhan.dev/backend/internal/drawqueue"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/store"
)

// Store is what saving reads beyond the publisher.
type Store interface {
	ListAll(ctx context.Context) ([]store.Post, error)
	GetAny(ctx context.Context, slug string) (store.Post, error)
	ForgetDiagramJob(ctx context.Context, slug string) error
}

// Purger clears cached pages; *purge.Client is one.
type Purger interface {
	Tags(ctx context.Context, tags ...string) error
}

// Service saves posts and keeps the edge cache in step.
type Service struct {
	Store Store
	Pub   *publishing.Publisher
	Purge Purger // nil: nothing caches this environment
	// Queue draws diagrams for saves with no editor open (MCP). Nil: they
	// stay code blocks until the post is opened in the editor.
	Queue *drawqueue.Queue
}

// Saved is the outcome of a save that went through.
type Saved struct {
	Revision int
	// Warning is set when the post saved but readers may briefly see the
	// old version.
	Warning string
}

// PurgeWarning is Saved.Warning when the purge failed.
const PurgeWarning = "Saved, but Cloudflare still has the old pages; they update within the hour."

// Save writes a draft as publishing.Publisher.Save does (same errors), then
// purges cached pages if readers could see the change. via is "web" or "mcp".
func (s *Service) Save(ctx context.Context, d publishing.Draft, expected int, via string) (Saved, error) {
	// A draft that stays a draft changes nothing a reader sees, so it doesn't
	// purge the edge cache. The editor autosaves drafts every few seconds.
	public := true
	if d.Meta.Status == "draft" {
		prev, err := s.Store.GetAny(ctx, d.Meta.Slug)
		public = err == nil && prev.Status == "published"
	}
	rev, err := s.Pub.Save(ctx, d, expected, via)
	if err != nil {
		return Saved{}, err
	}
	out := Saved{Revision: rev}
	if via == "web" {
		// The editor draws its own diagrams (and shows why one didn't), so
		// whatever an MCP save queued or failed at is its business now.
		if err := s.Store.ForgetDiagramJob(ctx, d.Meta.Slug); err != nil {
			slog.Error("forget diagram job", "slug", d.Meta.Slug, "err", err)
		}
	}
	if s.Purge != nil && public {
		if err := s.Purge.Tags(ctx, purge.HTML); err != nil {
			// Saved all the same; readers see it within the edge TTL.
			slog.Error("purge after save", "slug", d.Meta.Slug, "via", via, "err", err)
			out.Warning = PurgeWarning
		}
	}
	return out, nil
}

// DrawDiagrams sees to the diagrams in a saved post's body that have no
// drawing yet: drawn now if the browser is free, queued if it isn't. It
// never fails a save: what it returns is a warning for whoever saved, ""
// if every diagram is drawn.
func (s *Service) DrawDiagrams(ctx context.Context, slug string, body []byte) string {
	if s.Queue == nil {
		missing, err := s.Pub.MissingDiagrams(ctx, slug, body)
		if err != nil || len(missing) == 0 {
			return ""
		}
		return noBrowser(len(missing))
	}
	o, err := s.Queue.Submit(ctx, slug, body)
	if err != nil {
		slog.Error("queue diagrams", "slug", slug, "err", err)
		return fmt.Sprintf("%s not drawn (the queue failed: %v): %s as code until the post is saved again or opened in the site's editor.",
			count(o.Missing, "diagram"), err, them(o.Missing, "it shows", "they show"))
	}
	switch {
	case o.NoBrowser:
		return noBrowser(o.Missing)
	case o.GaveUp:
		return fmt.Sprintf("%s not drawn (%s): %s as code until the post is saved again or opened in the site's editor.",
			count(o.Missing, "diagram"), o.Reason, them(o.Missing, "it shows", "they show"))
	case o.Queued:
		why := "the browser that draws them is busy"
		if o.Reason != "" {
			why = "the first try failed (" + o.Reason + ") and will be repeated"
		}
		return fmt.Sprintf("%s queued for drawing: %s. Nothing more to do: %s as code until drawn, usually within a minute, and get_post shows when %s done or if one doesn't parse.",
			count(o.Missing, "diagram"), why, them(o.Missing, "it shows", "they show"), them(o.Missing, "it's", "they're"))
	}
	return FailuresText(o.Failed)
}

func noBrowser(n int) string {
	return fmt.Sprintf("%s without a drawing: %s as code until the post is opened in the site's editor, which draws %s.",
		count(n, "diagram"), them(n, "it shows", "they show"), them(n, "it", "them"))
}

// FailuresText says which diagrams didn't draw and why; "" for none.
func FailuresText(failed []publishing.DiagramFailure) string {
	if len(failed) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s not drawn, so %s as code:", count(len(failed), "diagram"), them(len(failed), "it shows", "they show"))
	for _, f := range failed {
		fmt.Fprintf(&b, "\n- %q: %s", f.Brief(), f.Error)
	}
	return b.String()
}

func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func them(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
