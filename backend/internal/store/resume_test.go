package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"anuragpradhan.dev/backend/migrations"
)

// resumeStore is testStore with the resume tables back as migration 0006
// left them: the seed as draft revision 1 and version 1.
func resumeStore(t *testing.T) (*Store, []byte) {
	t.Helper()
	s := testStore(t)
	sql, err := migrations.FS.ReadFile("0006_resume.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	seed := strings.TrimSpace(strings.Split(string(sql), "$resume$")[1])
	ctx := context.Background()
	for _, q := range []string{
		`TRUNCATE resume_versions, resume_draft`,
		`INSERT INTO resume_draft (data, revision, published_revision, edited_via) VALUES ($1, 1, 1, 'seed')`,
		`INSERT INTO resume_versions (version, data, published_via) SELECT 1, data, 'seed' FROM resume_draft`,
	} {
		var args []any
		if strings.Contains(q, "$1") {
			args = append(args, seed)
		}
		if _, err := s.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	return s, []byte(seed)
}

func TestResumeMigrationSeeds(t *testing.T) {
	s, seed := resumeStore(t)
	ctx := context.Background()
	d, err := s.GetResumeDraft(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	_ = json.Unmarshal(d.Data, &got)
	_ = json.Unmarshal(seed, &want)
	if d.Revision != 1 || d.PublishedRevision != 1 || d.EditedVia != "seed" || !jsonEqual(got, want) {
		t.Errorf("draft = rev %d/%d via %s", d.Revision, d.PublishedRevision, d.EditedVia)
	}
	v, err := s.LatestResume(ctx)
	if err != nil || v.Version != 1 || v.PDF.Status != "none" || v.PublishedVia != "seed" {
		t.Errorf("latest = %+v, %v", v, err)
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestResumeSavePublishRestore(t *testing.T) {
	s, _ := resumeStore(t)
	ctx := context.Background()

	rev, err := s.SaveResumeDraft(ctx, []byte(`{"v":2}`), 1, "web")
	if err != nil || rev != 2 {
		t.Fatalf("save: %d, %v", rev, err)
	}
	if _, err := s.SaveResumeDraft(ctx, []byte(`{"v":"stale"}`), 1, "mcp"); !errors.Is(err, ErrConflict) {
		t.Errorf("stale save: %v", err)
	}
	if _, err := s.PublishResume(ctx, 1, "web"); !errors.Is(err, ErrConflict) {
		t.Errorf("stale publish: %v", err)
	}

	v, err := s.PublishResume(ctx, 2, "web")
	if err != nil || v.Version != 2 || string(v.Data) != `{"v": 2}` {
		t.Fatalf("publish: %+v %s, %v", v, v.Data, err)
	}
	if _, err := s.PublishResume(ctx, 2, "web"); !errors.Is(err, ErrUnchanged) {
		t.Errorf("publishing the same draft again: %v, want ErrUnchanged", err)
	}
	if d, _ := s.GetResumeDraft(ctx); d.PublishedRevision != 2 || d.Revision != 2 {
		t.Errorf("draft after publish: %+v", d)
	}

	// Restore version 2 while the draft has moved on: draft becomes v2's
	// data at revision 4, published as version 3.
	if _, err := s.SaveResumeDraft(ctx, []byte(`{"v":"unpublished"}`), 2, "web"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RestoreResume(ctx, 2, 2, "web"); !errors.Is(err, ErrConflict) {
		t.Errorf("restore from a stale draft: %v", err)
	}
	if _, err := s.RestoreResume(ctx, 42, 3, "web"); !errors.Is(err, ErrNotFound) {
		t.Errorf("restore a missing version: %v", err)
	}
	v, err = s.RestoreResume(ctx, 2, 3, "mcp")
	if err != nil || v.Version != 3 || string(v.Data) != `{"v": 2}` {
		t.Fatalf("restore: %+v, %v", v, err)
	}
	d, _ := s.GetResumeDraft(ctx)
	if d.Revision != 4 || d.PublishedRevision != 4 || string(d.Data) != `{"v": 2}` || d.EditedVia != "mcp" {
		t.Errorf("draft after restore: rev %d/%d %s via %s", d.Revision, d.PublishedRevision, d.Data, d.EditedVia)
	}

	vs, err := s.ListResumeVersions(ctx)
	if err != nil || len(vs) != 3 || vs[0].Version != 3 || vs[2].Version != 1 || vs[0].Data != nil {
		t.Errorf("list: %+v, %v", vs, err)
	}
	if got, err := s.GetResumeVersion(ctx, 1); err != nil || got.PublishedVia != "seed" {
		t.Errorf("version 1: %+v, %v", got, err)
	}
}

// Publishes racing from the same revision: exactly one lands.
func TestResumeConcurrentPublish(t *testing.T) {
	s, _ := resumeStore(t)
	ctx := context.Background()
	if _, err := s.SaveResumeDraft(ctx, []byte(`{"v":2}`), 1, "web"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() { _, errs[i] = s.PublishResume(ctx, 2, "web") })
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrUnchanged):
			t.Errorf("unexpected error: %v", err)
		}
	}
	if vs, _ := s.ListResumeVersions(ctx); ok != 1 || len(vs) != 2 {
		t.Errorf("%d publishes landed, %d versions; want 1 and 2", ok, len(vs))
	}
}

func TestResumePDF(t *testing.T) {
	s, _ := resumeStore(t)
	ctx := context.Background()
	if _, err := s.LatestResumePDF(ctx); !errors.Is(err, ErrNotFound) {
		t.Errorf("no PDFs yet: %v", err)
	}
	if err := s.SetResumePDF(ctx, 1, ResumePDF{Status: "ready", Key: "resume/a.pdf", Pages: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveResumeDraft(ctx, []byte(`{"v":2}`), 1, "web"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishResume(ctx, 2, "web"); err != nil {
		t.Fatal(err)
	}
	// Version 2 is printing: version 1's PDF still serves.
	if err := s.MarkResumePDFPending(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if v, err := s.LatestResumePDF(ctx); err != nil || v.Version != 1 || v.PDF.Key != "resume/a.pdf" {
		t.Errorf("while printing: %+v, %v", v, err)
	}
	// A failed reprint of version 1 keeps its PDF.
	if err := s.SetResumePDF(ctx, 1, ResumePDF{Status: "failed", Error: "timeout"}); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.GetResumeVersion(ctx, 1); v.PDF.Key != "resume/a.pdf" || v.PDF.Status != "failed" || v.PDF.Error != "timeout" {
		t.Errorf("after a failed reprint: %+v", v.PDF)
	}
	if err := s.SetResumePDF(ctx, 2, ResumePDF{Status: "ready", Key: "resume/b.pdf", Pages: 2}); err != nil {
		t.Fatal(err)
	}
	v, err := s.LatestResumePDF(ctx)
	if err != nil || v.Version != 2 || v.PDF.Pages != 2 || v.PDF.GeneratedAt == nil {
		t.Errorf("after printing: %+v, %v", v, err)
	}
	if err := s.MarkResumePDFPending(ctx, 9); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing version: %v", err)
	}
}
