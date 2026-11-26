package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"anuragpradhan.dev/backend/internal/safefetch"
	"anuragpradhan.dev/backend/internal/store"
	"anuragpradhan.dev/backend/internal/store/storetest"
)

const (
	claudeCodeID = "https://claude.ai/oauth/claude-code-client-metadata"
	claudeAIID   = "https://claude.ai/oauth/mcp-oauth-client-metadata"
	callback     = "https://claude.ai/api/mcp/auth_callback"
)

// docs serves client metadata documents by URL.
type docs map[string]string

func (d docs) Get(_ context.Context, rawURL string, _ int64) (safefetch.Response, error) {
	body, ok := d[rawURL]
	if !ok {
		return safefetch.Response{}, errors.New("404")
	}
	u, _ := url.Parse(rawURL)
	return safefetch.Response{Body: []byte(body), ContentType: "application/json", URL: u}, nil
}

func newServer() (*Server, *storetest.Secrets) {
	st := storetest.NewSecrets()
	return New(st, docs{
		claudeCodeID:                  `{"client_id":"` + claudeCodeID + `","client_name":"Claude Code","redirect_uris":["http://localhost/callback","http://127.0.0.1/callback"]}`,
		claudeAIID:                    `{"client_id":"` + claudeAIID + `","client_name":"Claude","redirect_uris":["` + callback + `"]}`,
		"https://evil.example/client": `{"client_id":"https://evil.example/client","client_name":"Evil","redirect_uris":["https://evil.example/cb"]}`,
		"https://liar.example/client": `{"client_id":"https://someone-else.example/client","redirect_uris":["` + callback + `"]}`,
	}, "https://mcp.example.dev/", "https://example.dev"), st
}

func pkce() (verifier, challenge string) {
	verifier = strings.Repeat("v", 20) + "0123456789abcdefghijklmnopqrstuvwxyz"
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func request(clientID, redirect, challenge string) AuthorizeRequest {
	return AuthorizeRequest{
		ResponseType: "code", ClientID: clientID, RedirectURI: redirect,
		CodeChallenge: challenge, CodeChallengeMethod: "S256", Resource: "https://mcp.example.dev/mcp",
	}
}

// signIn runs the sign-in page's half and returns a code.
func signIn(t *testing.T, s *Server, clientID, redirect, challenge string) string {
	t.Helper()
	r := request(clientID, redirect, challenge)
	r.Approve = true
	res, err := s.Authorize(context.Background(), r)
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	if res.Code == "" || res.Issuer != "https://mcp.example.dev" {
		t.Fatalf("authorize = %+v", res)
	}
	return res.Code
}

func TestSignInRefreshAndReplay(t *testing.T) {
	ctx := context.Background()
	s, _ := newServer()
	verifier, challenge := pkce()

	check, err := s.Authorize(ctx, request(claudeAIID, callback, challenge))
	if err != nil || check.ClientName != "Claude" || check.Code != "" {
		t.Fatalf("check only = %+v, %v; want the client's name and no code", check, err)
	}

	code := signIn(t, s, claudeAIID, callback, challenge)
	if _, err := s.ExchangeCode(ctx, code, claudeAIID, callback, verifier+"x", ""); !isGrantError(err, "invalid_grant") {
		t.Fatalf("wrong verifier: %v, want invalid_grant", err)
	}
	// That failed attempt used the code up: a code is single-use whatever happens.
	code = signIn(t, s, claudeAIID, callback, challenge)
	tok, err := s.ExchangeCode(ctx, code, claudeAIID, callback, verifier, "https://mcp.example.dev/mcp")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Check(ctx, tok.AccessToken); err != nil {
		t.Fatalf("fresh access token refused: %v", err)
	}
	if _, err := s.Check(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("a refresh token must not work as an access token: %v", err)
	}

	next, err := s.Refresh(ctx, tok.RefreshToken, claudeAIID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Check(ctx, next.AccessToken); err != nil {
		t.Fatalf("refreshed access token refused: %v", err)
	}

	// Replaying the first refresh token (as a thief would) revokes the lot.
	if _, err := s.Refresh(ctx, tok.RefreshToken, claudeAIID, ""); !isGrantError(err, "invalid_grant") {
		t.Fatalf("replayed refresh: %v, want invalid_grant", err)
	}
	for _, at := range []string{tok.AccessToken, next.AccessToken} {
		if _, err := s.Check(ctx, at); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("access token still works after a replay: %v", err)
		}
	}
	if _, err := s.Refresh(ctx, next.RefreshToken, claudeAIID, ""); !isGrantError(err, "invalid_grant") {
		t.Errorf("newest refresh token still works after a replay: %v", err)
	}
}

func TestCodeReplayRevokesTokens(t *testing.T) {
	ctx := context.Background()
	s, _ := newServer()
	verifier, challenge := pkce()
	code := signIn(t, s, claudeAIID, callback, challenge)
	tok, err := s.ExchangeCode(ctx, code, claudeAIID, callback, verifier, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExchangeCode(ctx, code, claudeAIID, callback, verifier, ""); !isGrantError(err, "invalid_grant") {
		t.Fatalf("second exchange: %v, want invalid_grant", err)
	}
	if _, err := s.Check(ctx, tok.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("tokens from a replayed code still work: %v", err)
	}
}

func TestExchangeChecksTheRequest(t *testing.T) {
	ctx := context.Background()
	s, st := newServer()
	verifier, challenge := pkce()
	for name, try := range map[string]func(code string) error{
		"other client": func(code string) error {
			_, err := s.ExchangeCode(ctx, code, claudeCodeID, callback, verifier, "")
			return err
		},
		"other redirect": func(code string) error {
			_, err := s.ExchangeCode(ctx, code, claudeAIID, "http://localhost:1/callback", verifier, "")
			return err
		},
		"expired": func(code string) error {
			st.Expire(store.SecretCode)
			_, err := s.ExchangeCode(ctx, code, claudeAIID, callback, verifier, "")
			return err
		},
	} {
		code := signIn(t, s, claudeAIID, callback, challenge)
		if err := try(code); !isGrantError(err, "invalid_grant") {
			t.Errorf("%s: %v, want invalid_grant", name, err)
		}
	}
	code := signIn(t, s, claudeAIID, callback, challenge)
	if _, err := s.ExchangeCode(ctx, code, claudeAIID, callback, verifier, "https://elsewhere.example/mcp"); !isGrantError(err, "invalid_target") {
		t.Errorf("other resource: %v, want invalid_target", err)
	}
}

func TestAuthorizeRefusals(t *testing.T) {
	ctx := context.Background()
	s, _ := newServer()
	_, challenge := pkce()
	cases := []struct {
		name     string
		req      AuthorizeRequest
		code     string
		redirect bool
	}{
		{"unknown registered client", request("dcr_nope", callback, challenge), "invalid_client", false},
		{"metadata naming another client", request("https://liar.example/client", callback, challenge), "invalid_client", false},
		{"unreachable metadata", request("https://gone.example/client", callback, challenge), "invalid_client", false},
		// Registered in its own metadata, but not somewhere a code may go.
		{"foreign redirect", request("https://evil.example/client", "https://evil.example/cb", challenge), "invalid_request", false},
		{"redirect the client didn't list", request(claudeCodeID, callback, challenge), "invalid_request", false},
		{"no PKCE", request(claudeAIID, callback, ""), "invalid_request", true},
		{"plain PKCE", func() AuthorizeRequest {
			r := request(claudeAIID, callback, challenge)
			r.CodeChallengeMethod = "plain"
			return r
		}(), "invalid_request", true},
		{"token flow", func() AuthorizeRequest {
			r := request(claudeAIID, callback, challenge)
			r.ResponseType = "token"
			return r
		}(), "unsupported_response_type", true},
		{"other resource", func() AuthorizeRequest {
			r := request(claudeAIID, callback, challenge)
			r.Resource = "https://x.example/mcp"
			return r
		}(), "invalid_target", true},
	}
	for _, c := range cases {
		c.req.Approve = true
		_, err := s.Authorize(ctx, c.req)
		var ae *AuthorizeError
		if !errors.As(err, &ae) || ae.Code != c.code || ae.Redirect != c.redirect {
			t.Errorf("%s: %v, want %s (redirect %v)", c.name, err, c.code, c.redirect)
		}
	}
}

func TestLoopbackRedirectAnyPort(t *testing.T) {
	s, _ := newServer()
	_, challenge := pkce()
	for _, uri := range []string{"http://localhost:53682/callback", "http://127.0.0.1:9/callback"} {
		if _, err := s.Authorize(context.Background(), request(claudeCodeID, uri, challenge)); err != nil {
			t.Errorf("%s: %v", uri, err)
		}
	}
	if _, err := s.Authorize(context.Background(), request(claudeCodeID, "http://localhost:53682/other", challenge)); err == nil {
		t.Error("a different loopback path was accepted")
	}
}

func TestAllowedRedirect(t *testing.T) {
	for uri, want := range map[string]bool{
		"https://claude.ai/api/mcp/auth_callback":     true,
		"https://claude.com/api/mcp/auth_callback":    true,
		"http://localhost:1234/callback":              true,
		"http://127.0.0.1/cb":                         true,
		"http://[::1]:80/cb":                          true,
		"https://claude.ai/api/mcp/auth_callback?x=1": false,
		"https://claude.ai.evil.example/cb":           false,
		"https://localhost/cb":                        false,
		"http://localhost.evil.example/cb":            false,
		"http://user@localhost/cb":                    false,
		"http://10.0.0.1/cb":                          false,
	} {
		if got := AllowedRedirect(uri); got != want {
			t.Errorf("AllowedRedirect(%q) = %v, want %v", uri, got, want)
		}
	}
}

func TestRegister(t *testing.T) {
	ctx := context.Background()
	s, _ := newServer()
	if _, err := s.Register(ctx, RegisterRequest{RedirectURIs: []string{"https://evil.example/cb"}}); !isGrantError(err, "invalid_redirect_uri") {
		t.Fatalf("foreign redirect: %v, want invalid_redirect_uri", err)
	}
	a, err := s.Register(ctx, RegisterRequest{ClientName: "Claude", RedirectURIs: []string{callback}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.Register(ctx, RegisterRequest{ClientName: "Claude", RedirectURIs: []string{callback}})
	if a.ID != b.ID || !strings.HasPrefix(a.ID, "dcr_") {
		t.Errorf("ids %q, %q: want one stable dcr_ id for the same registration", a.ID, b.ID)
	}
	verifier, challenge := pkce()
	code := signIn(t, s, a.ID, callback, challenge)
	if _, err := s.ExchangeCode(ctx, code, a.ID, callback, verifier, ""); err != nil {
		t.Fatal(err)
	}
}

func TestEndpoints(t *testing.T) {
	s, _ := newServer()
	mux := http.NewServeMux()
	s.Mount(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var meta map[string]any
	getJSON(t, srv.URL+"/.well-known/oauth-authorization-server", &meta)
	if meta["issuer"] != "https://mcp.example.dev" || meta["authorization_endpoint"] != "https://example.dev/oauth/authorize" ||
		meta["token_endpoint"] != "https://mcp.example.dev/oauth/token" || meta["client_id_metadata_document_supported"] != true {
		t.Errorf("server metadata = %v", meta)
	}
	var res map[string]any
	getJSON(t, srv.URL+ResourceMetadataPath, &res)
	if res["resource"] != "https://mcp.example.dev/mcp" {
		t.Errorf("resource metadata = %v", res)
	}

	verifier, challenge := pkce()
	code := signIn(t, s, claudeCodeID, "http://localhost:5555/callback", challenge)
	resp, err := http.PostForm(srv.URL+TokenPath, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "client_id": {claudeCodeID},
		"redirect_uri": {"http://localhost:5555/callback"}, "code_verifier": {verifier},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var tok TokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil || resp.StatusCode != 200 || tok.TokenType != "Bearer" || tok.ExpiresIn != 3600 {
		t.Fatalf("token endpoint: %d %+v %v", resp.StatusCode, tok, err)
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Error("token response must not be cached")
	}

	resp, _ = http.PostForm(srv.URL+TokenPath, url.Values{"grant_type": {"password"}})
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("password grant: %d, want 400", resp.StatusCode)
	}
}

func getJSON(t *testing.T, u string, v any) {
	t.Helper()
	resp, err := http.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

func isGrantError(err error, code string) bool {
	var te *TokenError
	return errors.As(err, &te) && te.Code == code
}
