package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/resume"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

func resumeSetup(t *testing.T) (*fakePurger, http.Handler) {
	t.Helper()
	st := &memStore{posts: map[string]store.Post{}}
	b := &memBucket{objects: map[string][]byte{}}
	p := &fakePurger{}
	s := New(st, b, render.New(""))
	s.EnableAdmin(token, st, &publishing.Publisher{Bucket: b, Store: st}, p)
	s.EnableResume(&resume.Service{Store: storetest.NewResume(storetest.ResumeSeed()), Purge: p})
	return p, s.Handler()
}

// seedWith returns the seed resume with fn applied, as a generic object.
func seedWith(t *testing.T, fn func(m map[string]any)) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(storetest.ResumeSeed(), &m); err != nil {
		t.Fatal(err)
	}
	fn(m)
	return m
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return v
}

func TestPublicResumeHidesDraftRoles(t *testing.T) {
	_, h := resumeSetup(t)
	draftRole := seedWith(t, func(m map[string]any) {
		m["experience"].([]any)[0].(map[string]any)["draft"] = true
	})
	if rec := sendJSON(h, http.MethodPut, "/admin/api/resume", map[string]any{"resume": draftRole, "revision": 1}); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	if rec := sendJSON(h, http.MethodPost, "/admin/api/resume/publish", map[string]any{"revision": 2}); rec.Code != http.StatusOK {
		t.Fatalf("publish: %d %s", rec.Code, rec.Body)
	}

	pub := decode[resumeVersionJSON](t, send(h, http.MethodGet, "/api/resume", "", nil, "").Body.Bytes())
	adm := decode[resumeVersionJSON](t, send(h, http.MethodGet, "/admin/api/resume/versions/latest", token, nil, "").Body.Bytes())
	if pub.Version != 2 || adm.Version != 2 {
		t.Fatalf("versions: public %d, admin %d", pub.Version, adm.Version)
	}
	if len(pub.Resume.Experience) != len(adm.Resume.Experience)-1 {
		t.Errorf("public has %d roles, admin %d: the draft role should be hidden from readers only",
			len(pub.Resume.Experience), len(adm.Resume.Experience))
	}
}

func TestResumeEditFlow(t *testing.T) {
	purger, h := resumeSetup(t)

	draft := decode[resumeDraftJSON](t, send(h, http.MethodGet, "/admin/api/resume", token, nil, "").Body.Bytes())
	if draft.Revision != 1 || draft.PublishedRevision != 1 || draft.Resume.Name == "" {
		t.Fatalf("draft: %+v", draft)
	}

	// Invalid: 422 with a message the editor can show.
	bad := seedWith(t, func(m map[string]any) { m["site"] = "http://insecure.example" })
	rec := sendJSON(h, http.MethodPut, "/admin/api/resume", map[string]any{"resume": bad, "revision": 1})
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Invalid resume") {
		t.Errorf("invalid save: %d %s", rec.Code, rec.Body)
	}

	good := seedWith(t, func(m map[string]any) { m["tagline"] = "Edited on the web" })
	if rec := sendJSON(h, http.MethodPut, "/admin/api/resume", map[string]any{"resume": good, "revision": 1}); rec.Code != http.StatusOK {
		t.Fatalf("save: %d %s", rec.Code, rec.Body)
	}
	// A second editor still on revision 1 gets a conflict naming the current one.
	rec = sendJSON(h, http.MethodPut, "/admin/api/resume", map[string]any{"resume": good, "revision": 1})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"revision":2`) {
		t.Errorf("stale save: %d %s", rec.Code, rec.Body)
	}

	// Readers don't see the draft until it's published.
	if pub := decode[resumeVersionJSON](t, send(h, http.MethodGet, "/api/resume", "", nil, "").Body.Bytes()); pub.Resume.Tagline == "Edited on the web" {
		t.Error("an unpublished draft is public")
	}
	if purger.calls != 0 {
		t.Errorf("draft saves purged the cache %d times", purger.calls)
	}

	rec = sendJSON(h, http.MethodPost, "/admin/api/resume/publish", map[string]any{"revision": 2})
	if rec.Code != http.StatusOK || purger.calls != 1 {
		t.Fatalf("publish: %d %s, purges %d", rec.Code, rec.Body, purger.calls)
	}
	if pub := decode[resumeVersionJSON](t, send(h, http.MethodGet, "/api/resume", "", nil, "").Body.Bytes()); pub.Version != 2 || pub.Resume.Tagline != "Edited on the web" {
		t.Errorf("after publish readers see v%d %q", pub.Version, pub.Resume.Tagline)
	}

	// Restore version 1: published again as version 3.
	rec = sendJSON(h, http.MethodPost, "/admin/api/resume/versions/1/restore", map[string]any{"revision": 2})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"revision":3`) {
		t.Fatalf("restore: %d %s", rec.Code, rec.Body)
	}
	list := decode[[]resumeVersionJSON](t, send(h, http.MethodGet, "/admin/api/resume/versions", token, nil, "").Body.Bytes())
	if len(list) != 3 || list[0].Version != 3 || list[0].Resume != nil || list[0].PDF.Status != "none" {
		t.Errorf("versions: %+v", list)
	}
	for _, path := range []string{"/admin/api/resume/versions/9", "/admin/api/resume/versions/abc"} {
		if rec := send(h, http.MethodGet, path, token, nil, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", path, rec.Code)
		}
	}
}

func TestResumeAdminRoutesNeedTheToken(t *testing.T) {
	_, h := resumeSetup(t)
	for _, path := range []string{"/admin/api/resume", "/admin/api/resume/versions", "/admin/api/resume/versions/latest"} {
		if rec := send(h, http.MethodGet, path, "", nil, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s without token: %d, want 404", path, rec.Code)
		}
	}
	if rec := send(h, http.MethodGet, "/api/resume", "", nil, ""); rec.Code != http.StatusOK {
		t.Errorf("public resume: %d", rec.Code)
	}
}

type stubPrinter struct{}

func (stubPrinter) Print(context.Context, string) ([]byte, error) {
	return []byte("%PDF-1.7\n2 0 obj << /Type /Page >>\n%%EOF"), nil
}

func TestResumePDFRoutes(t *testing.T) {
	st := &memStore{posts: map[string]store.Post{}}
	b := &memBucket{objects: map[string][]byte{}}
	s := New(st, b, render.New(""))
	s.EnableAdmin(token, st, &publishing.Publisher{Bucket: b, Store: st}, nil)
	s.EnableResume(&resume.Service{Store: storetest.NewResume(storetest.ResumeSeed()), Printing: &resume.Printing{
		Printer: stubPrinter{}, Bucket: b, SiteURL: "https://site.test", Secret: token, Go: func(f func()) { f() },
	}})
	h := s.Handler()

	if rec := send(h, http.MethodGet, "/api/resume.pdf", "", nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("before any print: %d, want 404", rec.Code)
	}
	if rec := send(h, http.MethodPost, "/admin/api/resume/versions/1/pdf", token, nil, ""); rec.Code != http.StatusAccepted {
		t.Fatalf("print: %d %s", rec.Code, rec.Body)
	}
	rec := send(h, http.MethodGet, "/api/resume.pdf", "", nil, "")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/pdf" ||
		!strings.HasPrefix(rec.Body.String(), "%PDF-") || rec.Header().Get("X-Resume-Version") != "1" {
		t.Errorf("pdf: %d %v %q", rec.Code, rec.Header(), rec.Body.String()[:8])
	}
	list := decode[[]resumeVersionJSON](t, send(h, http.MethodGet, "/admin/api/resume/versions", token, nil, "").Body.Bytes())
	if list[0].PDF.Status != "ready" || list[0].PDF.Pages != 1 {
		t.Errorf("versions: %+v", list[0].PDF)
	}
	if rec := send(h, http.MethodPost, "/admin/api/resume/versions/7/pdf", token, nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("missing version: %d", rec.Code)
	}
}
