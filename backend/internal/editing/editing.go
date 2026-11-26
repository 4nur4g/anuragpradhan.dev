// Package editing saves posts on behalf of an editor that isn't the CLI: the
// site's browser editor (internal/api) and the MCP server
// (internal/mcpserver). Both save exactly the same way, so a post saved
// through either one is stored, and its cached pages purged, identically.
package editing

import (
	"context"
	"log/slog"

	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/store"
)

// Store is what saving reads beyond the publisher.
type Store interface {
	ListAll(ctx context.Context) ([]store.Post, error)
	GetAny(ctx context.Context, slug string) (store.Post, error)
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
	if s.Purge != nil && public {
		if err := s.Purge.Tags(ctx, purge.HTML); err != nil {
			// Saved all the same; readers see it within the edge TTL.
			slog.Error("purge after save", "slug", d.Meta.Slug, "via", via, "err", err)
			out.Warning = PurgeWarning
		}
	}
	return out, nil
}
