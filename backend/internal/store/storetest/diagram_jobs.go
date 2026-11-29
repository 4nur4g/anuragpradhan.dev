package storetest

import (
	"context"
	"sync"
	"time"

	"anuragpradhan.dev/backend/internal/store"
)

// DiagramQueue is an in-memory diagram_jobs table that behaves as the real
// one does (internal/store/diagram_jobs.go), for tests of what uses it.
type DiagramQueue struct {
	mu   sync.Mutex
	jobs map[string]*diagramJob
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

type diagramJob struct {
	store.DiagramJob
	lockedUntil time.Time
}

// NewDiagramQueue returns an empty queue.
func NewDiagramQueue() *DiagramQueue { return &DiagramQueue{jobs: map[string]*diagramJob{}} }

// lock takes the mutex; the zero DiagramQueue is ready to use.
func (d *DiagramQueue) lock() {
	d.mu.Lock()
	if d.jobs == nil {
		d.jobs = map[string]*diagramJob{}
	}
}

func (d *DiagramQueue) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *DiagramQueue) EnqueueDiagrams(_ context.Context, slug string) error {
	d.lock()
	defer d.mu.Unlock()
	gen := 1
	if j, ok := d.jobs[slug]; ok {
		gen = j.Generation + 1
	}
	d.jobs[slug] = &diagramJob{DiagramJob: store.DiagramJob{Slug: slug, State: "queued", Generation: gen, NotBefore: d.now()}}
	return nil
}

func (d *DiagramQueue) ClaimDiagramJob(_ context.Context, slug string, max int, lease time.Duration) (store.DiagramJob, bool, error) {
	d.lock()
	defer d.mu.Unlock()
	now := d.now()
	running := 0
	for _, j := range d.jobs {
		if j.State == "running" && !j.lockedUntil.Before(now) {
			running++
		}
	}
	if running >= max {
		return store.DiagramJob{}, false, nil
	}
	var pick *diagramJob
	for _, j := range d.jobs {
		due := (j.State == "queued" && !j.NotBefore.After(now)) || (j.State == "running" && j.lockedUntil.Before(now))
		if due && (slug == "" || j.Slug == slug) && (pick == nil || j.NotBefore.Before(pick.NotBefore)) {
			pick = j
		}
	}
	if pick == nil {
		return store.DiagramJob{}, false, nil
	}
	pick.State, pick.lockedUntil = "running", now.Add(lease)
	pick.Attempts++
	return pick.DiagramJob, true, nil
}

// current returns job's row if it's still the generation that was claimed.
func (d *DiagramQueue) current(job store.DiagramJob) *diagramJob {
	if j, ok := d.jobs[job.Slug]; ok && j.Generation == job.Generation {
		return j
	}
	return nil
}

func (d *DiagramQueue) FinishDiagramJob(_ context.Context, job store.DiagramJob, failures []store.DiagramFailure) error {
	d.lock()
	defer d.mu.Unlock()
	j := d.current(job)
	switch {
	case j == nil:
	case len(failures) == 0:
		delete(d.jobs, job.Slug)
	default:
		j.State, j.Failures, j.Error = "done", failures, ""
	}
	return nil
}

func (d *DiagramQueue) RetryDiagramJob(_ context.Context, job store.DiagramJob, wait time.Duration, reason string, counted bool) error {
	d.lock()
	defer d.mu.Unlock()
	if j := d.current(job); j != nil {
		j.State, j.NotBefore, j.Error = "queued", d.now().Add(wait), reason
		if !counted {
			j.Attempts--
		}
	}
	return nil
}

func (d *DiagramQueue) FailDiagramJob(_ context.Context, job store.DiagramJob, reason string) error {
	d.lock()
	defer d.mu.Unlock()
	if j := d.current(job); j != nil {
		j.State, j.Error = "failed", reason
	}
	return nil
}

func (d *DiagramQueue) ForgetDiagramJob(_ context.Context, slug string) error {
	d.lock()
	defer d.mu.Unlock()
	delete(d.jobs, slug)
	return nil
}

func (d *DiagramQueue) DiagramJobs(context.Context) (map[string]store.DiagramJob, error) {
	d.lock()
	defer d.mu.Unlock()
	out := map[string]store.DiagramJob{}
	for slug, j := range d.jobs {
		out[slug] = j.DiagramJob
	}
	return out, nil
}

func (d *DiagramQueue) DiagramJobFor(_ context.Context, slug string) (store.DiagramJob, bool, error) {
	d.lock()
	defer d.mu.Unlock()
	j, ok := d.jobs[slug]
	if !ok {
		return store.DiagramJob{}, false, nil
	}
	return j.DiagramJob, true, nil
}
