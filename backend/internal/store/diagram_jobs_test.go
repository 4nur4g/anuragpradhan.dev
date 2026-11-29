package store

import (
	"context"
	"sync"
	"testing"
	"time"
)

func jobsStore(t *testing.T) *Store {
	t.Helper()
	s := testStore(t)
	if _, err := s.pool.Exec(context.Background(), "TRUNCATE diagram_jobs"); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDiagramJobLifecycle(t *testing.T) {
	s := jobsStore(t)
	ctx := context.Background()
	lease := time.Minute

	if _, ok, err := s.ClaimDiagramJob(ctx, "", 1, lease); err != nil || ok {
		t.Fatalf("claimed from an empty queue: %v, %v", ok, err)
	}
	for _, slug := range []string{"first", "second"} {
		if err := s.EnqueueDiagrams(ctx, slug); err != nil {
			t.Fatal(err)
		}
	}

	// The longest-waiting job first, and no second while one is running.
	a, ok, err := s.ClaimDiagramJob(ctx, "", 1, lease)
	if err != nil || !ok || a.Slug != "first" || a.State != "running" || a.Attempts != 1 || a.Generation != 1 {
		t.Fatalf("claim = %+v, %v, %v", a, ok, err)
	}
	if _, ok, _ := s.ClaimDiagramJob(ctx, "", 1, lease); ok {
		t.Error("claimed a second job with max 1")
	}
	if _, ok, _ := s.ClaimDiagramJob(ctx, "second", 1, lease); ok {
		t.Error("claimed by slug with max 1")
	}
	b, ok, _ := s.ClaimDiagramJob(ctx, "", 2, lease)
	if !ok || b.Slug != "second" {
		t.Errorf("with max 2, claim = %+v, %v", b, ok)
	}

	// Drawn in full: the row goes. Drawn in part: it stays, with what failed.
	if err := s.FinishDiagramJob(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.DiagramJobFor(ctx, "first"); ok {
		t.Error("a fully drawn job is still there")
	}
	failures := []DiagramFailure{{Source: "flowchart LR\n  oops -->\n", Error: "Parse error"}}
	if err := s.FinishDiagramJob(ctx, b, failures); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.DiagramJobFor(ctx, "second")
	if err != nil || !ok || got.State != "done" || got.Pending() || len(got.Failures) != 1 || got.Failures[0] != failures[0] {
		t.Errorf("after a partial draw: %+v, %v, %v", got, ok, err)
	}
	if _, ok, _ := s.ClaimDiagramJob(ctx, "", 1, lease); ok {
		t.Error("a done job was claimed")
	}
	all, err := s.DiagramJobs(ctx)
	if err != nil || len(all) != 1 || all["second"].State != "done" {
		t.Errorf("DiagramJobs = %+v, %v", all, err)
	}

	// Saving again starts the job over.
	s.EnqueueDiagrams(ctx, "second")
	got, _, _ = s.DiagramJobFor(ctx, "second")
	if got.State != "queued" || got.Generation != 2 || got.Attempts != 0 || len(got.Failures) != 0 {
		t.Errorf("after enqueueing again: %+v", got)
	}
	if err := s.ForgetDiagramJob(ctx, "second"); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.DiagramJobs(ctx); len(all) != 0 {
		t.Errorf("after forgetting: %+v", all)
	}
}

func TestDiagramJobRetries(t *testing.T) {
	s := jobsStore(t)
	ctx := context.Background()
	s.EnqueueDiagrams(ctx, "p")

	// Busy: back in the queue for later, and the attempt isn't counted.
	j, _, _ := s.ClaimDiagramJob(ctx, "p", 1, time.Minute)
	if err := s.RetryDiagramJob(ctx, j, time.Hour, "", false); err != nil {
		t.Fatal(err)
	}
	got, _, _ := s.DiagramJobFor(ctx, "p")
	if got.State != "queued" || got.Attempts != 0 || time.Until(got.NotBefore) < 59*time.Minute {
		t.Errorf("after busy: %+v", got)
	}
	if _, ok, _ := s.ClaimDiagramJob(ctx, "p", 1, time.Minute); ok {
		t.Error("claimed before its wait was over")
	}

	// A failure is counted, and remembered.
	s.EnqueueDiagrams(ctx, "p")
	j, _, _ = s.ClaimDiagramJob(ctx, "p", 1, time.Minute)
	s.RetryDiagramJob(ctx, j, 0, "page didn't finish", true)
	j, ok, _ := s.ClaimDiagramJob(ctx, "p", 1, time.Minute)
	if !ok || j.Attempts != 2 || j.Error != "page didn't finish" {
		t.Errorf("second try: %+v, %v", j, ok)
	}
	s.FailDiagramJob(ctx, j, "gave up")
	got, _, _ = s.DiagramJobFor(ctx, "p")
	if got.State != "failed" || got.Error != "gave up" || got.Pending() {
		t.Errorf("after giving up: %+v", got)
	}
	if _, ok, _ := s.ClaimDiagramJob(ctx, "", 1, time.Minute); ok {
		t.Error("a failed job was claimed")
	}
}

func TestDiagramJobLeaseAndGenerations(t *testing.T) {
	s := jobsStore(t)
	ctx := context.Background()
	s.EnqueueDiagrams(ctx, "p")

	// An instance that dies mid-draw: its lease runs out, and the job can be
	// claimed again, without counting as running in the meantime.
	if _, ok, _ := s.ClaimDiagramJob(ctx, "p", 1, -time.Second); !ok {
		t.Fatal("couldn't claim")
	}
	old, ok, err := s.ClaimDiagramJob(ctx, "", 1, time.Minute)
	if err != nil || !ok || old.Attempts != 2 {
		t.Fatalf("claim after the lease ran out: %+v, %v, %v", old, ok, err)
	}

	// The post is saved again during that draw: the draw finishing, failing
	// or retrying must not touch the new save's job.
	s.EnqueueDiagrams(ctx, "p")
	s.FinishDiagramJob(ctx, old, nil)
	s.FailDiagramJob(ctx, old, "x")
	s.RetryDiagramJob(ctx, old, time.Hour, "x", true)
	got, ok, _ := s.DiagramJobFor(ctx, "p")
	if !ok || got.State != "queued" || got.Generation != 2 || got.Error != "" {
		t.Errorf("the newer save's job = %+v (%v)", got, ok)
	}
}

func TestDiagramJobsClaimedOnce(t *testing.T) {
	s := jobsStore(t)
	ctx := context.Background()
	for _, slug := range []string{"a", "b", "c"} {
		s.EnqueueDiagrams(ctx, slug)
	}
	// Many instances at once: with room for two, exactly two get a job,
	// and not the same one.
	var mu sync.Mutex
	claimed := map[string]int{}
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			j, ok, err := s.ClaimDiagramJob(ctx, "", 2, time.Minute)
			if err != nil {
				t.Error(err)
			}
			if ok {
				mu.Lock()
				claimed[j.Slug]++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(claimed) != 2 {
		t.Errorf("claimed %v, want two different jobs", claimed)
	}
	for slug, n := range claimed {
		if n != 1 {
			t.Errorf("%s claimed %d times", slug, n)
		}
	}
}

func TestDiagramJobsMigrationGoesDown(t *testing.T) {
	s := jobsStore(t)
	ctx := context.Background()
	for _, f := range []string{"0007_diagram_jobs.down.sql", "0007_diagram_jobs.up.sql"} {
		sql, err := readMigration(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	if err := s.EnqueueDiagrams(ctx, "p"); err != nil {
		t.Errorf("after down and up: %v", err)
	}
}
