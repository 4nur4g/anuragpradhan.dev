package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"anuragpradhan.dev/backend/internal/oauth"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/store"
)

type fakeAuthorizer struct{ got oauth.AuthorizeRequest }

func (f *fakeAuthorizer) Authorize(_ context.Context, r oauth.AuthorizeRequest) (oauth.AuthorizeResult, error) {
	f.got = r
	if r.ClientID == "bad" {
		return oauth.AuthorizeResult{}, &oauth.AuthorizeError{Code: "invalid_client", Description: "no", Redirect: false}
	}
	return oauth.AuthorizeResult{ClientName: "Claude", Issuer: "https://mcp.test", Code: "bcode_x"}, nil
}

func TestAdminAuthorize(t *testing.T) {
	_, _, _, h := adminSetup()
	if rec := sendJSON(h, http.MethodPost, "/admin/api/oauth/authorize", map[string]any{}); rec.Code != http.StatusNotFound {
		t.Errorf("without EnableOAuth: %d, want 404", rec.Code)
	}

	st := &memStore{posts: map[string]store.Post{}}
	b := &memBucket{objects: map[string][]byte{}}
	s := New(st, b, render.New(""))
	s.EnableAdmin(token, st, &publishing.Publisher{Bucket: b, Store: st}, nil)
	h = s.Handler()
	a := &fakeAuthorizer{}
	s.EnableOAuth(a) // after Handler, as cmd/api does

	if rec := send(h, http.MethodPost, "/admin/api/oauth/authorize", "", nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("without the admin token: %d, want 404", rec.Code)
	}
	rec := sendJSON(h, http.MethodPost, "/admin/api/oauth/authorize", map[string]any{"client_id": "c", "approve": true})
	var res oauth.AuthorizeResult
	json.Unmarshal(rec.Body.Bytes(), &res)
	if rec.Code != 200 || res.Code != "bcode_x" || !a.got.Approve || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("approve: %d %s", rec.Code, rec.Body)
	}
	rec = sendJSON(h, http.MethodPost, "/admin/api/oauth/authorize", map[string]any{"client_id": "bad"})
	var refused oauth.AuthorizeError
	json.Unmarshal(rec.Body.Bytes(), &refused)
	if rec.Code != 400 || refused.Code != "invalid_client" || refused.Redirect {
		t.Errorf("refusal: %d %s", rec.Code, rec.Body)
	}
}
