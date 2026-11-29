package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// The queue of posts whose diagrams a browser still has to draw
// (migration 0007; internal/drawqueue runs it). Everything here is safe
// with several API instances on one database.

// DiagramFailure is one diagram that didn't draw, and why.
type DiagramFailure struct {
	Source string `json:"source"`
	Error  string `json:"error"`
}

// DiagramJob is one row of diagram_jobs.
type DiagramJob struct {
	Slug string
	// State is "queued", "running", "done" (drawn, with Failures) or
	// "failed" (given up; Error says why).
	State      string
	Generation int
	Attempts   int
	NotBefore  time.Time
	Error      string
	Failures   []DiagramFailure
}

// Pending reports whether the job is still to be drawn.
func (j DiagramJob) Pending() bool { return j.State == "queued" || j.State == "running" }

const diagramJobCols = `slug, state, generation, attempts, not_before, error, failures`

func scanDiagramJob(row pgx.Row) (DiagramJob, error) {
	var j DiagramJob
	var failures []byte
	if err := row.Scan(&j.Slug, &j.State, &j.Generation, &j.Attempts, &j.NotBefore, &j.Error, &failures); err != nil {
		return DiagramJob{}, err
	}
	if err := json.Unmarshal(failures, &j.Failures); err != nil {
		return DiagramJob{}, err
	}
	return j, nil
}

// EnqueueDiagrams queues slug's diagrams for drawing, as of now. A post
// already queued, running or finished starts over: what's drawn is decided
// by the post as it is when the browser loads it.
func (s *Store) EnqueueDiagrams(ctx context.Context, slug string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO diagram_jobs (slug, state) VALUES ($1, 'queued')
		ON CONFLICT (slug) DO UPDATE SET
			state = 'queued', generation = diagram_jobs.generation + 1, attempts = 0,
			not_before = now(), locked_until = NULL, error = '', failures = '[]', updated_at = now()`, slug)
	return err
}

// diagramClaimLock serialises claims, so that counting the running jobs
// and taking one more can't interleave between instances.
const diagramClaimLock = 0x6469616772616d // "diagram"

// ClaimDiagramJob takes a job that's due, marking it running for lease: the
// one for slug, or with slug "" the one that has waited longest. ok is
// false if there's none due, or if max jobs are already running (a job
// whose lease ran out doesn't count: its instance is taken to have died).
func (s *Store) ClaimDiagramJob(ctx context.Context, slug string, max int, lease time.Duration) (job DiagramJob, ok bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DiagramJob{}, false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(diagramClaimLock)); err != nil {
		return DiagramJob{}, false, err
	}
	var running int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM diagram_jobs WHERE state = 'running' AND locked_until >= now()`).Scan(&running); err != nil {
		return DiagramJob{}, false, err
	}
	if running >= max {
		return DiagramJob{}, false, nil
	}
	job, err = scanDiagramJob(tx.QueryRow(ctx, `
		UPDATE diagram_jobs SET state = 'running', attempts = attempts + 1,
			locked_until = now() + $2::interval, updated_at = now()
		WHERE slug = (
			SELECT slug FROM diagram_jobs
			WHERE ((state = 'queued' AND not_before <= now()) OR (state = 'running' AND locked_until < now()))
			  AND ($1 = '' OR slug = $1)
			ORDER BY not_before LIMIT 1)
		RETURNING `+diagramJobCols, slug, lease.String()))
	if errors.Is(err, pgx.ErrNoRows) {
		return DiagramJob{}, false, nil
	}
	if err != nil {
		return DiagramJob{}, false, err
	}
	return job, true, tx.Commit(ctx)
}

// FinishDiagramJob records a claimed job's draw: the row goes if every
// diagram drew, or stays as "done" with the ones that didn't. A job queued
// again since it was claimed (another generation) is left as it is.
func (s *Store) FinishDiagramJob(ctx context.Context, job DiagramJob, failures []DiagramFailure) error {
	if len(failures) == 0 {
		_, err := s.pool.Exec(ctx, `DELETE FROM diagram_jobs WHERE slug = $1 AND generation = $2`, job.Slug, job.Generation)
		return err
	}
	b, err := json.Marshal(failures)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		UPDATE diagram_jobs SET state = 'done', failures = $3, error = '', locked_until = NULL, updated_at = now()
		WHERE slug = $1 AND generation = $2`, job.Slug, job.Generation, b)
	return err
}

// RetryDiagramJob puts a claimed job back to be tried after wait, noting
// why. counted false gives the attempt back: the browser was busy or
// rate-limited, which isn't the job failing.
func (s *Store) RetryDiagramJob(ctx context.Context, job DiagramJob, wait time.Duration, reason string, counted bool) error {
	back := 0
	if !counted {
		back = 1
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE diagram_jobs SET state = 'queued', attempts = attempts - $5, not_before = now() + $3::interval,
			locked_until = NULL, error = $4, updated_at = now()
		WHERE slug = $1 AND generation = $2`, job.Slug, job.Generation, wait.String(), reason, back)
	return err
}

// FailDiagramJob gives up on a claimed job.
func (s *Store) FailDiagramJob(ctx context.Context, job DiagramJob, reason string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE diagram_jobs SET state = 'failed', error = $3, locked_until = NULL, updated_at = now()
		WHERE slug = $1 AND generation = $2`, job.Slug, job.Generation, reason)
	return err
}

// ForgetDiagramJob drops slug's job, whatever its state: the post has no
// undrawn diagrams any more, or the editor has taken over drawing them.
func (s *Store) ForgetDiagramJob(ctx context.Context, slug string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM diagram_jobs WHERE slug = $1`, slug)
	return err
}

// DiagramJobs returns every job, by slug: the posts with diagrams waiting,
// failed, or drawn with some that didn't parse.
func (s *Store) DiagramJobs(ctx context.Context) (map[string]DiagramJob, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+diagramJobCols+` FROM diagram_jobs`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]DiagramJob{}
	for rows.Next() {
		j, err := scanDiagramJob(rows)
		if err != nil {
			return nil, err
		}
		out[j.Slug] = j
	}
	return out, rows.Err()
}

// DiagramJobFor returns slug's job; ok is false if it has none.
func (s *Store) DiagramJobFor(ctx context.Context, slug string) (job DiagramJob, ok bool, err error) {
	job, err = scanDiagramJob(s.pool.QueryRow(ctx, `SELECT `+diagramJobCols+` FROM diagram_jobs WHERE slug = $1`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return DiagramJob{}, false, nil
	}
	return job, err == nil, err
}
