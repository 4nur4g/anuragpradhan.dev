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
		"future schema version": func(m map[string]any) { m["schema_version"] = 2 },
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
		"bullet without text": func(m map[string]any) {
			role := m["experience"].([]any)[0].(map[string]any)
			role["bullets"] = []any{map[string]any{"lead": "Only a lead"}}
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
