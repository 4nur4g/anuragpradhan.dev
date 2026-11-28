package resume

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/store"
)

// Store is what the service reads and writes; *store.Store is one, and
// storetest.Resume an in-memory one.
type Store interface {
	GetResumeDraft(ctx context.Context) (store.ResumeDraft, error)
	SaveResumeDraft(ctx context.Context, data []byte, expected int, via string) (int, error)
	PublishResume(ctx context.Context, expected int, via string) (store.ResumeVersion, error)
	RestoreResume(ctx context.Context, version, expected int, via string) (store.ResumeVersion, error)
	LatestResume(ctx context.Context) (store.ResumeVersion, error)
	GetResumeVersion(ctx context.Context, version int) (store.ResumeVersion, error)
	ListResumeVersions(ctx context.Context) ([]store.ResumeVersion, error)
	MarkResumePDFPending(ctx context.Context, version int) error
	SetResumePDF(ctx context.Context, version int, pdf store.ResumePDF) error
	LatestResumePDF(ctx context.Context) (store.ResumeVersion, error)
}

// Purger clears cached pages; *purge.Client is one.
type Purger interface {
	Tags(ctx context.Context, tags ...string) error
}

// Service is the one way the resume is edited, by the site's editor
// (internal/api) and the MCP server alike, so both check and publish it
// identically. Store errors (store.ErrNotFound, store.ErrConflict,
// store.ErrUnchanged) pass through unwrapped.
type Service struct {
	Store    Store
	Purge    Purger    // nil: nothing caches this environment
	Printing *Printing // nil: versions aren't printed to PDF (print.go)
}

// PurgeWarning is set on a publish that went through while Cloudflare kept
// the old pages.
const PurgeWarning = "Published, but Cloudflare still has the old pages; they update within the hour."

// Draft is the working copy.
type Draft struct {
	Resume            Resume
	Revision          int
	PublishedRevision int
	UpdatedAt         time.Time
	EditedVia         string
}

// Version is a published resume. Resume is nil in listings.
type Version struct {
	Resume       *Resume
	Version      int
	PublishedAt  time.Time
	PublishedVia string
	PDF          store.ResumePDF
}

// Published is the outcome of a publish or restore.
type Published struct {
	Version Version
	// DraftRevision is the draft's revision afterwards.
	DraftRevision int
	// Warning is set when readers may briefly still see the old resume.
	Warning string
}

// Draft returns the working copy.
func (s *Service) Draft(ctx context.Context) (Draft, error) {
	d, err := s.Store.GetResumeDraft(ctx)
	if err != nil {
		return Draft{}, err
	}
	r, err := stored(d.Data)
	if err != nil {
		return Draft{}, err
	}
	return Draft{Resume: r, Revision: d.Revision, PublishedRevision: d.PublishedRevision, UpdatedAt: d.UpdatedAt, EditedVia: d.EditedVia}, nil
}

// SaveDraft checks a resume (an *InvalidError if it doesn't fit) and saves
// it as the draft if the draft is still at revision expected. Readers see
// nothing until Publish. via is "web" or "mcp".
func (s *Service) SaveDraft(ctx context.Context, data []byte, expected int, via string) (int, error) {
	r, err := Parse(data)
	if err != nil {
		return 0, err
	}
	canonical, err := json.Marshal(r)
	if err != nil {
		return 0, err
	}
	return s.Store.SaveResumeDraft(ctx, canonical, expected, via)
}

// Publish makes the draft, if still at revision expected, the version
// readers see. store.ErrUnchanged if it already is.
func (s *Service) Publish(ctx context.Context, expected int, via string) (Published, error) {
	v, err := s.Store.PublishResume(ctx, expected, via)
	if err != nil {
		return Published{}, err
	}
	return s.published(ctx, v, expected, via)
}

// Restore publishes an old version again, as a new version, and makes it
// the draft. The draft must still be at revision expected.
func (s *Service) Restore(ctx context.Context, version, expected int, via string) (Published, error) {
	v, err := s.Store.RestoreResume(ctx, version, expected, via)
	if err != nil {
		return Published{}, err
	}
	return s.published(ctx, v, expected+1, via)
}

func (s *Service) published(ctx context.Context, v store.ResumeVersion, draftRev int, via string) (Published, error) {
	out, err := toVersion(v)
	if err != nil {
		return Published{}, err
	}
	p := Published{Version: out, DraftRevision: draftRev}
	if s.Printing != nil {
		if err := s.PrintVersion(ctx, v.Version); err != nil {
			slog.Error("resume pdf", "version", v.Version, "err", err)
		} else {
			p.Version.PDF.Status = "pending"
		}
	}
	if s.Purge != nil {
		if err := s.Purge.Tags(ctx, purge.HTML); err != nil {
			slog.Error("purge after resume publish", "version", v.Version, "via", via, "err", err)
			p.Warning = PurgeWarning
		}
	}
	return p, nil
}

// Latest returns the version readers see.
func (s *Service) Latest(ctx context.Context) (Version, error) {
	v, err := s.Store.LatestResume(ctx)
	if err != nil {
		return Version{}, err
	}
	return toVersion(v)
}

// Version returns one published version.
func (s *Service) Version(ctx context.Context, n int) (Version, error) {
	v, err := s.Store.GetResumeVersion(ctx, n)
	if err != nil {
		return Version{}, err
	}
	return toVersion(v)
}

// LatestPDF returns the newest version with a PDF, without content.
func (s *Service) LatestPDF(ctx context.Context) (Version, error) {
	v, err := s.Store.LatestResumePDF(ctx)
	if err != nil {
		return Version{}, err
	}
	return toVersion(v)
}

// Versions lists every published version, newest first, without content.
func (s *Service) Versions(ctx context.Context) ([]Version, error) {
	vs, err := s.Store.ListResumeVersions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Version, len(vs))
	for i, v := range vs {
		out[i] = Version{Version: v.Version, PublishedAt: v.PublishedAt, PublishedVia: v.PublishedVia, PDF: v.PDF}
	}
	return out, nil
}

func toVersion(v store.ResumeVersion) (Version, error) {
	out := Version{Version: v.Version, PublishedAt: v.PublishedAt, PublishedVia: v.PublishedVia, PDF: v.PDF}
	if v.Data != nil {
		r, err := stored(v.Data)
		if err != nil {
			return Version{}, fmt.Errorf("resume version %d: %w", v.Version, err)
		}
		out.Resume = &r
	}
	return out, nil
}

// stored parses a resume read back from the database. Every write was
// checked, so a failure here means the schema changed without an upgrade
// in Parse.
func stored(data []byte) (Resume, error) {
	r, err := Parse(data)
	if err != nil {
		return Resume{}, fmt.Errorf("stored resume no longer fits the schema: %w", err)
	}
	return r, nil
}
