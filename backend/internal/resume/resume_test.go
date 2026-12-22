package resume_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"anuragpradhan.dev/backend/internal/resume"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

// Seed is a known-good resume.
func Seed(testing.TB) []byte { return storetest.ResumeSeed() }

// TestGeneratedCodeIsCurrent fails when schema/resume.schema.json changed
// without `pnpm gen:types`. The frontend has the same check in pnpm test.
func TestGeneratedCodeIsCurrent(t *testing.T) {
	out := filepath.Join(t.TempDir(), "resume_gen.go")
	cmd := exec.Command("go", "tool", "go-jsonschema", "-p", "resume", "--tags", "json", "--capitalization", "URL",
		"--schema-root-type", "https://anuragpradhan.dev/schema/resume.json=Resume", "-o", out, resume.SchemaPath)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go-jsonschema: %v\n%s", err, msg)
	}
	want, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("resume_gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("resume_gen.go is out of date with schema/resume.schema.json: run `pnpm gen:types` from the repository root")
	}
}

func TestSeedParses(t *testing.T) {
	r, err := resume.Parse(Seed(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Anurag Pradhan" || len(r.Experience) == 0 || len(r.Links) == 0 {
		t.Errorf("seed parsed oddly: %+v", r)
	}
}

// edit returns the seed with fn applied to it as a generic JSON object.
func edit(t *testing.T, fn func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(Seed(t), &m); err != nil {
		t.Fatal(err)
	}
	fn(m)
	out, _ := json.Marshal(m)
	return out
}

func TestParseRejects(t *testing.T) {
	for name, fn := range map[string]func(m map[string]any){
		"missing name":          func(m map[string]any) { delete(m, "name") },
		"empty name":            func(m map[string]any) { m["name"] = "" },
		"future schema version": func(m map[string]any) { m["schema_version"] = 3 },
		"javascript link": func(m map[string]any) {
			m["links"] = []any{map[string]any{"label": "x", "name": "X", "href": "javascript:alert(1)", "print": "x"}}
		},
		"unknown section": func(m map[string]any) {
			m["layout"] = map[string]any{"main": []any{"talks"}, "side": []any{}, "screen": []any{"talks"}}
		},
		"section placed twice": func(m map[string]any) {
			m["layout"] = map[string]any{"main": []any{"skills"}, "side": []any{"skills"}, "screen": []any{"skills"}}
		},
		"screen missing a section": func(m map[string]any) {
			m["layout"] = map[string]any{"main": []any{"experience"}, "side": []any{"skills"}, "screen": []any{"skills"}}
		},
		"screen lists a hidden section": func(m map[string]any) {
			m["layout"] = map[string]any{"main": []any{"experience"}, "side": []any{}, "screen": []any{"experience", "skills"}}
		},
		"empty bullet": func(m map[string]any) {
			m["schema_version"] = 2
			m["experience"] = []any{map[string]any{
				"title": "T", "org": "O", "start": "2020", "end": "2021", "location": "L", "bullets": []any{""},
			}}
			m["projects"] = []any{}
		},
		"old-shape bullet in a current resume": func(m map[string]any) {
			m["schema_version"] = 2 // so nothing upgrades the seed's {lead, text} bullets
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := resume.Parse(edit(t, fn))
			var invalid *resume.InvalidError
			if !errors.As(err, &invalid) {
				t.Errorf("err = %v, want an *InvalidError", err)
			}
		})
	}
}

// Resumes stored before schema_version 2 had {lead, text} bullets; the seed
// in migration 0006 is one.
func TestParseUpgradesOldBullets(t *testing.T) {
	r, err := resume.Parse(Seed(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.SchemaVersion != 2 {
		t.Errorf("schema_version = %d, want 2", r.SchemaVersion)
	}
	got := r.Experience[0].Bullets
	if got[0] != "**Led the rebuild of the guide editor's storage engine**, from whole-document saves to server-authoritative patches; migrated ~379k guides in one night with no data lost." {
		t.Errorf("bullet with a lead: %q", got[0])
	}
	if !strings.HasPrefix(got[1], "Built the real-time layer from scratch") {
		t.Errorf("bullet without a lead: %q", got[1])
	}
	// Policybazaar's lead ends without punctuation: the bold wraps all of it.
	if b := r.Experience[2].Bullets[0]; !strings.HasPrefix(b, "**Cut API response times by 46% (900 ms → 500 ms)** and development time") {
		t.Errorf("lead without trailing punctuation: %q", b)
	}
	// Upgrading is stable: what it produces parses to the same thing.
	again, _ := json.Marshal(r)
	r2, err := resume.Parse(again)
	if out, _ := json.Marshal(r2); err != nil || string(out) != string(again) {
		t.Errorf("re-parsing an upgraded resume changed it: %v", err)
	}
}

func TestParseFillsNullLists(t *testing.T) {
	r, err := resume.Parse(edit(t, func(m map[string]any) { m["projects"] = nil; m["links"] = nil }))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(r)
	if !strings.Contains(string(out), `"projects":[]`) || !strings.Contains(string(out), `"links":[]`) {
		t.Errorf("null lists should encode as []: %s", out)
	}
}

func TestPublicDropsDraftRoles(t *testing.T) {
	r, err := resume.Parse(edit(t, func(m map[string]any) {
		m["experience"].([]any)[0].(map[string]any)["draft"] = true
	}))
	if err != nil {
		t.Fatal(err)
	}
	pub := resume.Public(r)
	if len(pub.Experience) != len(r.Experience)-1 || pub.Experience[0].Org == r.Experience[0].Org {
		t.Errorf("Public kept the draft role: %v", pub.Experience)
	}
	if len(r.Experience) < 2 || *r.Experience[0].Draft != true {
		t.Error("Public changed the resume it was given")
	}
}

type countPurger struct{ n int }

func (p *countPurger) Tags(context.Context, ...string) error { p.n++; return nil }

func TestDraftPublishRestore(t *testing.T) {
	ctx := context.Background()
	p := &countPurger{}
	svc := &resume.Service{Store: storetest.NewResume(Seed(t)), Purge: p}

	d, err := svc.Draft(ctx)
	if err != nil || d.Revision != 1 || d.PublishedRevision != 1 {
		t.Fatalf("seeded draft: %+v, %v", d, err)
	}

	// An invalid draft is refused and saves nothing.
	if _, err := svc.SaveDraft(ctx, edit(t, func(m map[string]any) { m["name"] = "" }), 1, "web"); err == nil {
		t.Fatal("saved an invalid draft")
	}

	renamed := edit(t, func(m map[string]any) { m["tagline"] = "New tagline" })
	rev, err := svc.SaveDraft(ctx, renamed, 1, "web")
	if err != nil || rev != 2 {
		t.Fatalf("save: rev %d, %v", rev, err)
	}
	if _, err := svc.SaveDraft(ctx, renamed, 1, "mcp"); !errors.Is(err, store.ErrConflict) {
		t.Errorf("stale save: %v, want ErrConflict", err)
	}
	if p.n != 0 {
		t.Error("saving a draft purged the cache; readers can't see drafts")
	}

	// Readers still see version 1 until a publish.
	if v, _ := svc.Latest(ctx); v.Version != 1 || v.Resume.Tagline == "New tagline" {
		t.Errorf("latest before publish: v%d %q", v.Version, v.Resume.Tagline)
	}
	if _, err := svc.Publish(ctx, 1, "web"); !errors.Is(err, store.ErrConflict) {
		t.Errorf("publish from a stale revision: %v, want ErrConflict", err)
	}
	pub, err := svc.Publish(ctx, 2, "web")
	if err != nil || pub.Version.Version != 2 || pub.Version.Resume.Tagline != "New tagline" || p.n != 1 {
		t.Fatalf("publish: %+v, purges %d, %v", pub, p.n, err)
	}
	if d, _ := svc.Draft(ctx); d.PublishedRevision != 2 {
		t.Errorf("draft after publish: published_revision %d, want 2", d.PublishedRevision)
	}
	if _, err := svc.Publish(ctx, 2, "web"); !errors.Is(err, store.ErrUnchanged) || p.n != 1 {
		t.Errorf("publishing twice: %v, purges %d; want ErrUnchanged and no second purge", err, p.n)
	}

	// Restoring version 1 publishes it again as version 3, and makes it the draft.
	res, err := svc.Restore(ctx, 1, 2, "web")
	if err != nil || res.Version.Version != 3 || res.DraftRevision != 3 || res.Version.Resume.Tagline == "New tagline" {
		t.Fatalf("restore: %+v, %v", res, err)
	}
	if d, _ := svc.Draft(ctx); d.Revision != 3 || d.PublishedRevision != 3 || d.Resume.Tagline == "New tagline" {
		t.Errorf("draft after restore: %+v", d)
	}
	if _, err := svc.Restore(ctx, 99, 3, "web"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("restore a missing version: %v, want ErrNotFound", err)
	}

	vs, err := svc.Versions(ctx)
	if err != nil || len(vs) != 3 || vs[0].Version != 3 || vs[0].Resume != nil {
		t.Errorf("versions: %+v, %v", vs, err)
	}
}

type memBucket struct{ objects map[string][]byte }

func (b *memBucket) Put(_ context.Context, key, _ string, body []byte) error {
	b.objects[key] = body
	return nil
}

type fakePrinter struct {
	urls []string
	fail error
	pdf  string
}

func (p *fakePrinter) Print(_ context.Context, url string) ([]byte, error) {
	p.urls = append(p.urls, url)
	return []byte(p.pdf), p.fail
}

const onePagePDF = "%PDF-1.7\n1 0 obj << /Type /Pages >>\n2 0 obj << /Type /Page >>\n%%EOF"

func TestPublishPrintsAPDF(t *testing.T) {
	ctx := context.Background()
	st := storetest.NewResume(Seed(t))
	printer := &fakePrinter{pdf: onePagePDF}
	bucket := &memBucket{objects: map[string][]byte{}}
	p := &countPurger{}
	svc := &resume.Service{Store: st, Purge: p, Printing: &resume.Printing{
		Printer: printer, Bucket: bucket, SiteURL: "https://site.test", Secret: "s3cret",
		Go: func(f func()) { f() },
	}}

	// Startup prints version 1, which migration 0006 left without a PDF.
	svc.PrintMissing(ctx)
	v1, err := svc.LatestPDF(ctx)
	if err != nil || v1.Version != 1 || v1.PDF.Status != "ready" || v1.PDF.Pages != 1 {
		t.Fatalf("after PrintMissing: %+v, %v", v1, err)
	}
	if want := "https://site.test/resume?print=" + resume.PrintToken("s3cret", 1); printer.urls[0] != want {
		t.Errorf("printed %s, want %s", printer.urls[0], want)
	}
	if string(bucket.objects[v1.PDF.Key]) != onePagePDF || !strings.HasPrefix(v1.PDF.Key, "resume/resume.") {
		t.Errorf("stored %q under %s", bucket.objects[v1.PDF.Key], v1.PDF.Key)
	}
	svc.PrintMissing(ctx)
	if len(printer.urls) != 1 {
		t.Error("PrintMissing printed a version that has a PDF")
	}

	// A publish prints the new version; a failed print keeps v1's PDF serving.
	if _, err := svc.SaveDraft(ctx, edit(t, func(m map[string]any) { m["tagline"] = "v2" }), 1, "web"); err != nil {
		t.Fatal(err)
	}
	printer.fail = errors.New("navigation timeout")
	pub, err := svc.Publish(ctx, 2, "web")
	if err != nil {
		t.Fatal(err)
	}
	v2, _ := svc.Version(ctx, pub.Version.Version)
	if v2.PDF.Status != "failed" || v2.PDF.Error != "navigation timeout" {
		t.Errorf("failed print: %+v", v2.PDF)
	}
	if latest, _ := svc.LatestPDF(ctx); latest.Version != 1 {
		t.Errorf("after a failed print /resume.pdf serves v%d, want v1", latest.Version)
	}

	// The next startup retries the failed print, and purges the cached /resume.pdf.
	printer.fail = nil
	purges := p.n
	svc.PrintMissing(ctx)
	if latest, _ := svc.LatestPDF(ctx); latest.Version != 2 || latest.PDF.Status != "ready" || p.n != purges+1 {
		t.Errorf("after retry: v%d %s, purges %d", latest.Version, latest.PDF.Status, p.n-purges)
	}
	if err := svc.PrintVersion(ctx, 9); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("printing a missing version: %v", err)
	}
}

// The site checks the same token (frontend/src/lib/print.test.ts pins the
// same value), so the two must never drift.
func TestPrintTokenMatchesSite(t *testing.T) {
	if got := resume.PrintToken("test-secret", 7); got != "7.49c3745becc6a0242cc645c77ec3b09f" {
		t.Errorf("PrintToken(test-secret, 7) = %s", got)
	}
}

// logo is optional, and only ever a file the site bundles under /logos/.
func TestEducationLogo(t *testing.T) {
	withLogo := func(logo any) []byte {
		return edit(t, func(m map[string]any) {
			edu := m["education"].([]any)
			edu[0].(map[string]any)["logo"] = logo
		})
	}
	r, err := resume.Parse(withLogo("/logos/iit-roorkee.svg"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Education[0].Logo == nil || *r.Education[0].Logo != "/logos/iit-roorkee.svg" {
		t.Errorf("logo = %v", r.Education[0].Logo)
	}

	// Absent stays absent: never written back as "" or null.
	plain, err := resume.Parse(Seed(t))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(plain.Education)
	if strings.Contains(string(out), "logo") {
		t.Errorf("an entry without a logo encodes one: %s", out)
	}

	for _, bad := range []any{"", "https://upload.wikimedia.org/x.svg", "//cdn.example/logos/x.svg", "/logos/x.gif",
		"/logos/../x.svg", "/logos/X.svg", "/logos/x.svg?v=1", "/logos/x.svg\n", "logos/x.svg", 42} {
		_, err := resume.Parse(withLogo(bad))
		var invalid *resume.InvalidError
		if !errors.As(err, &invalid) {
			t.Errorf("logo %q: err = %v, want an *InvalidError", bad, err)
		}
	}
}
