// Package drawqueue draws the diagrams of posts saved with no editor open
// (over MCP, or with the publisher CLI), one browser page at a time.
//
// The queue is the diagram_jobs table (internal/store), so it survives a
// deploy and works with several API instances: a save puts its post in the
// queue, and whichever instance claims the row draws it. A save draws its
// own post at once when the browser is free, and otherwise leaves it to
// the worker (Run) and says so.
//
// A browser that's busy or rate-limited (browser.BusyError) puts the job
// back without counting against it. Any other failure is retried a few
// times, further apart each time, and then given up on.
package drawqueue

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"anuragpradhan.dev/backend/internal/browser"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/store"
)

// Store is the queue's table, and the posts it draws; *store.Store is one.
type Store interface {
	EnqueueDiagrams(ctx context.Context, slug string) error
	ClaimDiagramJob(ctx context.Context, slug string, max int, lease time.Duration) (store.DiagramJob, bool, error)
	FinishDiagramJob(ctx context.Context, job store.DiagramJob, failures []store.DiagramFailure) error
	RetryDiagramJob(ctx context.Context, job store.DiagramJob, wait time.Duration, reason string, counted bool) error
	FailDiagramJob(ctx context.Context, job store.DiagramJob, reason string) error
	ForgetDiagramJob(ctx context.Context, slug string) error
	GetAny(ctx context.Context, slug string) (store.Post, error)
}

// Bucket reads post bodies, for jobs the worker picks up.
type Bucket interface {
	Get(ctx context.Context, key string) ([]byte, error)
}

// Drawer draws a post's missing diagrams; *publishing.Drawing is one.
type Drawer interface {
	Draw(ctx context.Context, slug string, body []byte) (publishing.Drawn, error)
}

// Purger clears cached pages; *purge.Client is one.
type Purger interface {
	Tags(ctx context.Context, tags ...string) error
}

const (
	// lease is how long a claimed job is another instance's to leave
	// alone. Longer than one draw can take (publishing.DrawTimeout).
	lease = publishing.DrawTimeout + 15*time.Second
	// busyWait is how long to leave a busy browser alone when it didn't
	// say: Cloudflare's free plan takes about one page every ten seconds.
	busyWait = 10 * time.Second
	// pollEvery is how often the worker looks for jobs that are due:
	// retries, and jobs queued by another instance or the CLI.
	pollEvery = 5 * time.Second
)

// retryWaits are the waits before a failed job's second and later tries.
// After them, the job is given up on.
var retryWaits = []time.Duration{10 * time.Second, 30 * time.Second, 2 * time.Minute, 5 * time.Minute}

// Queue draws queued posts.
type Queue struct {
	Store  Store
	Bucket Bucket
	Pub    *publishing.Publisher
	// Draw is the browser. Nil: this process can't draw, and Submit says so
	// without queueing.
	Draw Drawer
	// Purge clears a live post's cached pages once it has drawings. Nil:
	// nothing caches this environment.
	Purge Purger
	// Max is how many posts may be drawn at once, across every instance;
	// 0 means 1, which is all Cloudflare's rate limit has room for.
	Max int

	mu        sync.Mutex
	busyUntil time.Time
	nudge     chan struct{}
	once      sync.Once
}

// Outcome is what became of a post's diagrams when it was submitted.
type Outcome struct {
	// Missing is how many diagrams had no drawing.
	Missing int
	// NoBrowser: this process has no browser, so nothing was queued.
	NoBrowser bool
	// Queued: left for the worker, because the browser is busy or the draw
	// failed and will be tried again. Reason says which, if there's more
	// to say than "busy".
	Queued bool
	Reason string
	// GaveUp: the draw failed too often; Reason says why.
	GaveUp bool
	// Drawn and Failed are set when the post was drawn here and now.
	Drawn  int
	Failed []publishing.DiagramFailure
}

func (q *Queue) max() int {
	if q.Max > 0 {
		return q.Max
	}
	return 1
}

func (q *Queue) wake() {
	q.once.Do(func() { q.nudge = make(chan struct{}, 1) })
	select {
	case q.nudge <- struct{}{}:
	default:
	}
}

// resting reports whether the browser asked to be left alone for now.
func (q *Queue) resting() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return time.Now().Before(q.busyUntil)
}

func (q *Queue) rest(d time.Duration) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if t := time.Now().Add(d); t.After(q.busyUntil) {
		q.busyUntil = t
	}
}

// Submit queues a saved post's undrawn diagrams and, if the browser is
// free, draws them before returning. An error is the queue itself failing
// (the database); a diagram or a browser failing is in the Outcome.
func (q *Queue) Submit(ctx context.Context, slug string, body []byte) (Outcome, error) {
	missing, err := q.Pub.MissingDiagrams(ctx, slug, body)
	if err != nil {
		return Outcome{}, err
	}
	if len(missing) == 0 {
		// Whatever an earlier save queued or failed at is gone from the post.
		return Outcome{}, q.Store.ForgetDiagramJob(ctx, slug)
	}
	out := Outcome{Missing: len(missing)}
	if q.Draw == nil {
		out.NoBrowser = true
		return out, nil
	}
	if err := q.Store.EnqueueDiagrams(ctx, slug); err != nil {
		return out, err
	}
	if !q.resting() {
		job, ok, err := q.Store.ClaimDiagramJob(ctx, slug, q.max(), lease)
		if err != nil {
			return out, err
		}
		if ok {
			// Saves that came in meanwhile are waiting for the browser.
			defer q.wake()
			return q.draw(ctx, job, body), nil
		}
	}
	out.Queued = true
	q.wake()
	return out, nil
}

// draw draws a claimed job and records how it went.
func (q *Queue) draw(ctx context.Context, job store.DiagramJob, body []byte) Outcome {
	d, err := q.Draw.Draw(ctx, job.Slug, body)
	out := Outcome{Missing: d.Missing}
	// Recording the outcome must not be cut short by the save's request
	// ending: the row would sit "running" until its lease ran out.
	rec, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	var busy *browser.BusyError
	switch {
	case errors.As(err, &busy):
		wait := busy.After
		if wait <= 0 {
			wait = busyWait
		}
		q.rest(wait)
		slog.Info("draw diagrams: browser busy", "slug", job.Slug, "wait", wait)
		q.record(job, "retry", q.Store.RetryDiagramJob(rec, job, wait, "", false))
		out.Queued = true
	case err != nil && job.Attempts > len(retryWaits):
		slog.Error("draw diagrams: giving up", "slug", job.Slug, "attempts", job.Attempts, "err", err)
		q.record(job, "fail", q.Store.FailDiagramJob(rec, job, err.Error()))
		out.GaveUp, out.Reason = true, err.Error()
	case err != nil:
		wait := retryWaits[job.Attempts-1]
		slog.Error("draw diagrams", "slug", job.Slug, "attempt", job.Attempts, "retry_in", wait, "err", err)
		q.record(job, "retry", q.Store.RetryDiagramJob(rec, job, wait, err.Error(), true))
		out.Queued, out.Reason = true, err.Error()
	default:
		out.Drawn, out.Failed = d.Drawn, d.Failed
		slog.Info("diagrams drawn", "slug", job.Slug, "drawn", d.Drawn, "failed", len(d.Failed))
		if d.Drawn > 0 {
			q.purge(rec, job.Slug)
		}
		failures := make([]store.DiagramFailure, len(d.Failed))
		for i, f := range d.Failed {
			failures[i] = store.DiagramFailure{Source: f.Source, Error: f.Error}
		}
		q.record(job, "finish", q.Store.FinishDiagramJob(rec, job, failures))
	}
	return out
}

func (q *Queue) record(job store.DiagramJob, what string, err error) {
	if err != nil {
		slog.Error("draw diagrams: record "+what, "slug", job.Slug, "err", err)
	}
}

// purge clears the edge's copy of a live post that now has drawings.
func (q *Queue) purge(ctx context.Context, slug string) {
	if q.Purge == nil {
		return
	}
	if p, err := q.Store.GetAny(ctx, slug); err != nil || p.Status != "published" {
		return
	}
	if err := q.Purge.Tags(ctx, purge.HTML); err != nil {
		slog.Error("purge after drawing", "slug", slug, "err", err)
	}
}

// Run draws queued jobs until ctx ends: when a save leaves one (Submit),
// and every few seconds for retries and for jobs queued elsewhere.
func (q *Queue) Run(ctx context.Context) {
	if q.Draw == nil {
		return
	}
	q.once.Do(func() { q.nudge = make(chan struct{}, 1) })
	tick := time.NewTicker(pollEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-q.nudge:
		case <-tick.C:
		}
		for ctx.Err() == nil && q.Work(ctx) {
		}
	}
}

// Work draws the job that has waited longest, if one is due and the
// browser is free. It reports whether it drew one.
func (q *Queue) Work(ctx context.Context) bool {
	if q.resting() {
		return false
	}
	job, ok, err := q.Store.ClaimDiagramJob(ctx, "", q.max(), lease)
	if err != nil {
		slog.Error("draw diagrams: claim", "err", err)
		return false
	}
	if !ok {
		return false
	}
	p, err := q.Store.GetAny(ctx, job.Slug)
	if errors.Is(err, store.ErrNotFound) {
		q.record(job, "forget", q.Store.ForgetDiagramJob(ctx, job.Slug))
		return true
	}
	var body []byte
	if err == nil {
		body, err = q.Bucket.Get(ctx, p.R2Key)
	}
	if err != nil && job.Attempts > len(retryWaits) {
		slog.Error("draw diagrams: giving up", "slug", job.Slug, "err", err)
		q.record(job, "fail", q.Store.FailDiagramJob(ctx, job, err.Error()))
		return true
	}
	if err != nil {
		slog.Error("draw diagrams: read post", "slug", job.Slug, "err", err)
		q.record(job, "retry", q.Store.RetryDiagramJob(ctx, job, retryWaits[job.Attempts-1], err.Error(), true))
		return true
	}
	q.draw(ctx, job, body)
	return true
}
