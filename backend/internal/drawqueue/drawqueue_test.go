package drawqueue

import (
	"context"
	"errors"
	"testing"
	"time"

	"anuragpradhan.dev/backend/internal/browser"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

const body = "```mermaid\nflowchart LR\n  A --> B\n```\n"

type posts struct {
	*storetest.DiagramQueue
	status string
}

func (p *posts) GetAny(_ context.Context, slug string) (store.Post, error) {
	if slug == "gone" {
		return store.Post{}, store.ErrNotFound
	}
	return store.Post{Slug: slug, R2Key: "posts/" + slug + ".md", Status: p.status}, nil
}

type bucket map[string][]byte

func (b bucket) Get(_ context.Context, key string) ([]byte, error) { return b[key], nil }
func (b bucket) Put(_ context.Context, key, _ string, v []byte) error {
	b[key] = v
	return nil
}
func (b bucket) Exists(_ context.Context, key string) (bool, error) { _, ok := b[key]; return ok, nil }

// drawer answers each Draw with the next scripted result, and notes the
// posts it was asked to draw.
type drawer struct {
	script []func() (publishing.Drawn, error)
	drew   []string
}

func (d *drawer) Draw(_ context.Context, slug string, _ []byte) (publishing.Drawn, error) {
	d.drew = append(d.drew, slug)
	if len(d.script) == 0 {
		return publishing.Drawn{Missing: 1, Drawn: 1}, nil
	}
	next := d.script[0]
	d.script = d.script[1:]
	return next()
}

type purges struct{ n int }

func (p *purges) Tags(context.Context, ...string) error { p.n++; return nil }

type fixture struct {
	q     *Queue
	st    *posts
	d     *drawer
	purge *purges
	now   time.Time
}

func setup() *fixture {
	f := &fixture{now: time.Unix(1800000000, 0), d: &drawer{}, purge: &purges{}}
	jobs := storetest.NewDiagramQueue()
	jobs.Now = func() time.Time { return f.now }
	f.st = &posts{DiagramQueue: jobs, status: "published"}
	b := bucket{"posts/a.md": []byte(body), "posts/b.md": []byte(body)}
	f.q = &Queue{Store: f.st, Bucket: b, Pub: &publishing.Publisher{Bucket: b}, Draw: f.d, Purge: f.purge}
	return f
}

func (f *fixture) job(t *testing.T, slug string) (store.DiagramJob, bool) {
	t.Helper()
	j, ok, err := f.st.DiagramJobFor(context.Background(), slug)
	if err != nil {
		t.Fatal(err)
	}
	return j, ok
}

func ok(n int) func() (publishing.Drawn, error) {
	return func() (publishing.Drawn, error) { return publishing.Drawn{Missing: n, Drawn: n}, nil }
}

func fails(err error) func() (publishing.Drawn, error) {
	return func() (publishing.Drawn, error) { return publishing.Drawn{Missing: 1}, err }
}

func TestSubmitDrawsWhenTheBrowserIsFree(t *testing.T) {
	f := setup()
	ctx := context.Background()
	o, err := f.q.Submit(ctx, "a", []byte(body))
	if err != nil || o.Missing != 1 || o.Drawn != 1 || o.Queued {
		t.Fatalf("Submit = %+v, %v", o, err)
	}
	if _, left := f.job(t, "a"); left {
		t.Error("a drawn post still has a job")
	}
	if f.purge.n != 1 {
		t.Errorf("purges = %d, want 1 for a live post", f.purge.n)
	}

	// A draft's drawings change nothing readers see.
	f.st.status = "draft"
	if _, err := f.q.Submit(ctx, "b", []byte(body)); err != nil || f.purge.n != 1 {
		t.Errorf("a draft purged the edge (%d), %v", f.purge.n, err)
	}

	// Nothing to draw: no job, no browser, and an old job goes.
	f.st.EnqueueDiagrams(ctx, "a")
	if o, err := f.q.Submit(ctx, "a", []byte("no diagrams")); err != nil || o.Missing != 0 || o.Queued || len(f.d.drew) != 2 {
		t.Errorf("nothing to draw: %+v, %v, drew %v", o, err, f.d.drew)
	}
	if _, left := f.job(t, "a"); left {
		t.Error("the post's old job wasn't dropped")
	}
}

func TestDiagramsThatDontParseStayOnTheJob(t *testing.T) {
	f := setup()
	f.d.script = []func() (publishing.Drawn, error){func() (publishing.Drawn, error) {
		return publishing.Drawn{Missing: 2, Drawn: 1, Failed: []publishing.DiagramFailure{{Source: "flowchart LR\n  oops -->\n", Error: "Parse error"}}}, nil
	}}
	o, err := f.q.Submit(context.Background(), "a", []byte(body))
	if err != nil || o.Drawn != 1 || len(o.Failed) != 1 {
		t.Fatalf("Submit = %+v, %v", o, err)
	}
	j, _ := f.job(t, "a")
	if j.State != "done" || len(j.Failures) != 1 || j.Failures[0].Error != "Parse error" || j.Pending() {
		t.Errorf("job = %+v", j)
	}
}

func TestABusyBrowserQueuesWithoutCountingAgainstTheJob(t *testing.T) {
	f := setup()
	ctx := context.Background()
	f.d.script = []func() (publishing.Drawn, error){fails(&browser.BusyError{After: 7 * time.Second, Err: errors.New("429")})}

	o, err := f.q.Submit(ctx, "a", []byte(body))
	if err != nil || !o.Queued || o.Reason != "" || o.GaveUp {
		t.Fatalf("Submit = %+v, %v", o, err)
	}
	j, _ := f.job(t, "a")
	if j.State != "queued" || j.Attempts != 0 || !j.NotBefore.Equal(f.now.Add(7*time.Second)) {
		t.Errorf("job = %+v", j)
	}

	// While the browser rests, another save is queued without bothering it,
	// and the worker leaves both alone.
	if o, _ := f.q.Submit(ctx, "b", []byte(body)); !o.Queued || len(f.d.drew) != 1 {
		t.Errorf("second save: %+v, drew %v", o, f.d.drew)
	}
	if f.q.Work(ctx) {
		t.Error("the worker drew while the browser rests")
	}

	// Once it has rested, the worker draws both, the longest-waiting first.
	f.q.busyUntil = time.Time{}
	f.now = f.now.Add(8 * time.Second)
	for f.q.Work(ctx) {
	}
	if len(f.d.drew) != 3 || f.d.drew[1] != "b" || f.d.drew[2] != "a" {
		t.Errorf("drew %v, want a, then b and a", f.d.drew)
	}
	if jobs, _ := f.st.DiagramJobs(ctx); len(jobs) != 0 {
		t.Errorf("jobs left: %+v", jobs)
	}
}

func TestOnePostAtATime(t *testing.T) {
	f := setup()
	ctx := context.Background()
	// Another instance is drawing a.
	f.st.EnqueueDiagrams(ctx, "a")
	if _, ok, _ := f.st.ClaimDiagramJob(ctx, "a", 1, lease); !ok {
		t.Fatal("couldn't claim a")
	}
	if o, _ := f.q.Submit(ctx, "b", []byte(body)); !o.Queued || len(f.d.drew) != 0 {
		t.Errorf("drew b while a was drawing: %+v", o)
	}
	// That instance died: its lease runs out, and both jobs are drawn here.
	f.now = f.now.Add(lease + time.Second)
	for f.q.Work(ctx) {
	}
	if len(f.d.drew) != 2 {
		t.Errorf("drew %v, want both", f.d.drew)
	}
}

func TestFailuresAreRetriedThenGivenUpOn(t *testing.T) {
	f := setup()
	ctx := context.Background()
	down := errors.New("the drawing page didn't finish")
	for range len(retryWaits) + 1 {
		f.d.script = append(f.d.script, fails(down))
	}

	o, _ := f.q.Submit(ctx, "a", []byte(body))
	if !o.Queued || o.Reason != down.Error() {
		t.Fatalf("first failure: %+v", o)
	}
	for i, wait := range retryWaits {
		j, _ := f.job(t, "a")
		if j.State != "queued" || j.Attempts != i+1 || !j.NotBefore.Equal(f.now.Add(wait)) || j.Error != down.Error() {
			t.Fatalf("after %d tries: %+v, want a retry in %s", i+1, j, wait)
		}
		if f.q.Work(ctx) {
			t.Fatalf("try %d ran before its wait", i+2)
		}
		f.now = f.now.Add(wait)
		if !f.q.Work(ctx) {
			t.Fatalf("try %d didn't run", i+2)
		}
	}
	j, _ := f.job(t, "a")
	if j.State != "failed" || j.Error != down.Error() || j.Pending() {
		t.Errorf("after every try: %+v", j)
	}
	if f.q.Work(ctx) {
		t.Error("a failed job was tried again")
	}

	// Saving the post again starts over.
	if o, _ := f.q.Submit(ctx, "a", []byte(body)); o.Drawn != 1 {
		t.Errorf("after a new save: %+v", o)
	}
}

func TestASaveDuringADrawIsntMarkedDone(t *testing.T) {
	f := setup()
	ctx := context.Background()
	f.d.script = []func() (publishing.Drawn, error){func() (publishing.Drawn, error) {
		// The post is saved again while its first draw is in the browser.
		f.st.EnqueueDiagrams(ctx, "a")
		return publishing.Drawn{Missing: 1, Drawn: 1}, nil
	}}
	f.q.Submit(ctx, "a", []byte(body))
	j, left := f.job(t, "a")
	if !left || j.State != "queued" || j.Generation != 2 {
		t.Errorf("job = %+v (%v), want the second save still queued", j, left)
	}
}

func TestWithoutABrowserNothingIsQueued(t *testing.T) {
	f := setup()
	f.q.Draw = nil
	o, err := f.q.Submit(context.Background(), "a", []byte(body))
	if err != nil || !o.NoBrowser || o.Missing != 1 {
		t.Errorf("Submit = %+v, %v", o, err)
	}
	if _, left := f.job(t, "a"); left {
		t.Error("queued with no browser to draw it")
	}
}

func TestWorkerDropsAJobWhosePostIsGone(t *testing.T) {
	f := setup()
	ctx := context.Background()
	f.st.EnqueueDiagrams(ctx, "gone")
	if !f.q.Work(ctx) || len(f.d.drew) != 0 {
		t.Errorf("drew %v", f.d.drew)
	}
	if _, left := f.job(t, "gone"); left {
		t.Error("job for a missing post kept")
	}
}
