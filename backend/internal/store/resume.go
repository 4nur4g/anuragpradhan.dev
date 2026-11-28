package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrUnchanged is returned by PublishResume when the draft has nothing that
// isn't already published.
var ErrUnchanged = errors.New("nothing to publish")

// The resume: one working draft and the versions published from it
// (migrations/0006_resume.up.sql). Data is the resume as JSON, already
// checked by internal/resume; the store never looks inside it.

// ResumeDraft is the single row of resume_draft.
type ResumeDraft struct {
	Data []byte
	// Revision counts saves; SaveResumeDraft increments it.
	Revision int
	// PublishedRevision is the draft revision last published. Less than
	// Revision when the draft has changes readers can't see yet.
	PublishedRevision int
	UpdatedAt         time.Time
	// EditedVia is "seed", "web" or "mcp": whichever saved it last.
	EditedVia string
}

// ResumeVersion is one row of resume_versions. Data is nil in listings.
type ResumeVersion struct {
	Version      int
	Data         []byte
	PublishedAt  time.Time
	PublishedVia string
	PDF          ResumePDF
}

// ResumePDF is how a version's PDF print went.
type ResumePDF struct {
	// Key is the PDF's bucket key; "" until a print succeeds.
	Key string
	// Status is "none" (never printed), "pending", "ready" or "failed".
	Status      string
	Error       string
	Pages       int
	GeneratedAt *time.Time
}

// GetResumeDraft returns the draft, or ErrNotFound before migration 0006
// has seeded it.
func (s *Store) GetResumeDraft(ctx context.Context) (ResumeDraft, error) {
	var d ResumeDraft
	err := s.pool.QueryRow(ctx,
		`SELECT data, revision, published_revision, updated_at, edited_via FROM resume_draft WHERE id = 1`,
	).Scan(&d.Data, &d.Revision, &d.PublishedRevision, &d.UpdatedAt, &d.EditedVia)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResumeDraft{}, ErrNotFound
	}
	return d, err
}

// SaveResumeDraft replaces the draft if it is still at revision expected
// (ErrConflict otherwise) and returns the new revision.
func (s *Store) SaveResumeDraft(ctx context.Context, data []byte, expected int, via string) (int, error) {
	var rev int
	err := s.pool.QueryRow(ctx, `
		UPDATE resume_draft
		   SET data = $1, revision = revision + 1, edited_via = $2, updated_at = now()
		 WHERE id = 1 AND revision = $3
		RETURNING revision`, data, via, expected).Scan(&rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrConflict
	}
	if err != nil {
		return 0, fmt.Errorf("save resume draft: %w", err)
	}
	return rev, nil
}

// PublishResume publishes the draft as the next version, if the draft is
// still at revision expected (ErrConflict otherwise) and has changes since
// it was last published (ErrUnchanged otherwise).
func (s *Store) PublishResume(ctx context.Context, expected int, via string) (ResumeVersion, error) {
	return s.publishResume(ctx, expected, via, 0)
}

// RestoreResume makes an old version the draft and publishes it as the next
// version, so restoring never rewrites history. The draft must still be at
// revision expected (ErrConflict otherwise), so unsaved edits aren't lost
// without the editor knowing. ErrNotFound if there is no such version.
func (s *Store) RestoreResume(ctx context.Context, version, expected int, via string) (ResumeVersion, error) {
	if version < 1 {
		return ResumeVersion{}, ErrNotFound
	}
	return s.publishResume(ctx, expected, via, version)
}

// publishResume copies the draft (or, with from > 0, version from) into a
// new version, in one transaction with the draft row locked, so two
// publishes can't both take the same version number.
func (s *Store) publishResume(ctx context.Context, expected int, via string, from int) (ResumeVersion, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ResumeVersion{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit

	var rev, publishedRev int
	var data []byte
	err = tx.QueryRow(ctx, `SELECT revision, published_revision, data FROM resume_draft WHERE id = 1 FOR UPDATE`).
		Scan(&rev, &publishedRev, &data)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResumeVersion{}, ErrNotFound
	}
	if err != nil {
		return ResumeVersion{}, err
	}
	if rev != expected {
		return ResumeVersion{}, ErrConflict
	}
	if from == 0 && publishedRev == rev {
		return ResumeVersion{}, ErrUnchanged
	}

	if from > 0 {
		err = tx.QueryRow(ctx, `SELECT data FROM resume_versions WHERE version = $1`, from).Scan(&data)
		if errors.Is(err, pgx.ErrNoRows) {
			return ResumeVersion{}, ErrNotFound
		}
		if err != nil {
			return ResumeVersion{}, err
		}
		if err := tx.QueryRow(ctx, `
			UPDATE resume_draft SET data = $1, revision = revision + 1, edited_via = $2, updated_at = now()
			 WHERE id = 1 RETURNING revision`, data, via).Scan(&rev); err != nil {
			return ResumeVersion{}, err
		}
	}

	v := ResumeVersion{Data: data, PublishedVia: via, PDF: ResumePDF{Status: "none"}}
	if err := tx.QueryRow(ctx, `
		INSERT INTO resume_versions (version, data, published_via)
		SELECT COALESCE(MAX(version), 0) + 1, $1, $2 FROM resume_versions
		RETURNING version, published_at`, data, via).Scan(&v.Version, &v.PublishedAt); err != nil {
		return ResumeVersion{}, fmt.Errorf("publish resume: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE resume_draft SET published_revision = $1 WHERE id = 1`, rev); err != nil {
		return ResumeVersion{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ResumeVersion{}, err
	}
	return v, nil
}

const versionColumns = `version, published_at, published_via, pdf_key, pdf_status, pdf_error, pdf_pages, pdf_generated_at`

func scanVersion(row pgx.Row, withData bool) (ResumeVersion, error) {
	var v ResumeVersion
	dest := []any{&v.Version, &v.PublishedAt, &v.PublishedVia,
		&v.PDF.Key, &v.PDF.Status, &v.PDF.Error, &v.PDF.Pages, &v.PDF.GeneratedAt}
	if withData {
		dest = append(dest, &v.Data)
	}
	err := row.Scan(dest...)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResumeVersion{}, ErrNotFound
	}
	return v, err
}

// LatestResume returns the newest published version: the one readers see.
func (s *Store) LatestResume(ctx context.Context) (ResumeVersion, error) {
	return scanVersion(s.pool.QueryRow(ctx,
		`SELECT `+versionColumns+`, data FROM resume_versions ORDER BY version DESC LIMIT 1`), true)
}

// GetResumeVersion returns one published version, or ErrNotFound.
func (s *Store) GetResumeVersion(ctx context.Context, version int) (ResumeVersion, error) {
	return scanVersion(s.pool.QueryRow(ctx,
		`SELECT `+versionColumns+`, data FROM resume_versions WHERE version = $1`, version), true)
}

// ListResumeVersions returns every published version without its data,
// newest first.
func (s *Store) ListResumeVersions(ctx context.Context) ([]ResumeVersion, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+versionColumns+` FROM resume_versions ORDER BY version DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ResumeVersion{}
	for rows.Next() {
		v, err := scanVersion(rows, false)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// MarkResumePDFPending records that a print of version has started. A PDF
// the version already has keeps serving until the new one replaces it.
func (s *Store) MarkResumePDFPending(ctx context.Context, version int) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE resume_versions SET pdf_status = 'pending', pdf_error = '' WHERE version = $1`, version)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SetResumePDF records how a print of version went. A failure keeps the
// key of any PDF it had, so that one goes on serving.
func (s *Store) SetResumePDF(ctx context.Context, version int, pdf ResumePDF) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE resume_versions
		   SET pdf_status = $2, pdf_error = $3,
		       pdf_key = CASE WHEN $2 = 'ready' THEN $4 ELSE pdf_key END,
		       pdf_pages = CASE WHEN $2 = 'ready' THEN $5 ELSE pdf_pages END,
		       pdf_generated_at = CASE WHEN $2 = 'ready' THEN now() ELSE pdf_generated_at END
		 WHERE version = $1`, version, pdf.Status, pdf.Error, pdf.Key, pdf.Pages)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// LatestResumePDF returns the newest version that has a PDF, without its
// data: the PDF /resume.pdf serves. Usually the latest version; an older one
// while the latest is still printing, or if its print failed.
func (s *Store) LatestResumePDF(ctx context.Context) (ResumeVersion, error) {
	return scanVersion(s.pool.QueryRow(ctx,
		`SELECT `+versionColumns+` FROM resume_versions WHERE pdf_key <> '' ORDER BY version DESC LIMIT 1`), false)
}
