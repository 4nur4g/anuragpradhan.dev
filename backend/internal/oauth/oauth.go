// Package oauth is the authorization server behind the MCP server: how
// Claude gets a token to call the blog's tools.
//
// It is standard MCP authorization (OAuth 2.1 with PKCE), split across the
// two services:
//
//   - The site (frontend/src/pages/oauth/authorize.astro) shows the sign-in
//     page, checks the admin password with the editor's own login and
//     lockout, and asks this package, over the private network, for a
//     one-time code (Authorize). It always asks for the password: no
//     session cookie is ever enough to hand out a token.
//   - The API serves the discovery documents, exchanges codes for tokens
//     and refreshes them (Handler), and checks every MCP request's token
//     (Check).
//
// Codes and tokens are random strings; only their SHA-256 is stored
// (migrations/0005_oauth.up.sql). Access tokens last an hour. Refresh
// tokens last 30 days, are replaced on every use, and replaying a used one
// revokes everything issued since that sign-in.
//
// Which apps may sign in is decided by where the code may be sent:
// AllowedRedirect. Codes only ever go to Claude's own callback or to a
// program on the same computer (Claude Code), so a password typed into a
// look-alike page still can't send a code anywhere else.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"anuragpradhan.dev/backend/internal/safefetch"
	"anuragpradhan.dev/backend/internal/store"
)

// Lifetimes.
const (
	CodeTTL    = 2 * time.Minute
	AccessTTL  = time.Hour
	RefreshTTL = 30 * 24 * time.Hour
)

// Store is the subset of *store.Store sign-in needs.
type Store interface {
	PutSecret(ctx context.Context, hash []byte, sec store.Secret) error
	GetSecret(ctx context.Context, hash []byte, kind string) (store.Secret, error)
	UseSecret(ctx context.Context, hash []byte, kind string) (store.Secret, error)
	RevokeFamily(ctx context.Context, family string) error
	PruneSecrets(ctx context.Context) error
	PutClient(ctx context.Context, c store.Client) error
	GetClient(ctx context.Context, id string) (store.Client, error)
}

// Fetcher reads client metadata documents; *safefetch.Client is one.
type Fetcher interface {
	Get(ctx context.Context, rawURL string, limit int64) (safefetch.Response, error)
}

// Server issues and checks tokens for one MCP server.
type Server struct {
	store Store
	fetch Fetcher
	// Issuer is the MCP server's base URL (https://mcp.anuragpradhan.dev).
	// It's also this authorization server's identifier.
	Issuer string
	// Resource is the MCP endpoint tokens are for: Issuer + "/mcp".
	Resource string
	// AuthorizeURL is the site's sign-in page.
	AuthorizeURL string

	mu      sync.Mutex
	clients map[string]cachedClient // metadata documents, by URL
}

type cachedClient struct {
	client  Client
	fetched time.Time
}

// New returns a Server. mcpURL is the MCP server's public base URL and
// siteURL the site's, both without a trailing slash.
func New(st Store, f Fetcher, mcpURL, siteURL string) *Server {
	mcpURL = strings.TrimSuffix(mcpURL, "/")
	return &Server{
		store:        st,
		fetch:        f,
		Issuer:       mcpURL,
		Resource:     mcpURL + "/mcp",
		AuthorizeURL: strings.TrimSuffix(siteURL, "/") + "/oauth/authorize",
		clients:      map[string]cachedClient{},
	}
}

// NewSecret returns a random secret: prefix plus 32 random bytes.
func NewSecret(prefix string) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand doesn't fail on supported platforms
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

// Hash is how a secret is stored and looked up.
func Hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// ── who may sign in ───────────────────────────────────────────────────────

// claudeCallbacks are where claude.ai (web, desktop and mobile apps) sends
// the browser back after sign-in.
var claudeCallbacks = map[string]bool{
	"https://claude.ai/api/mcp/auth_callback":  true,
	"https://claude.com/api/mcp/auth_callback": true,
}

// AllowedRedirect reports whether a code may ever be sent to uri: Claude's
// callback, or a loopback address on the signing-in computer (RFC 8252),
// which is how Claude Code receives it.
func AllowedRedirect(uri string) bool {
	if claudeCallbacks[uri] {
		return true
	}
	_, ok := loopback(uri)
	return ok
}

// loopback parses an http://localhost, 127.0.0.1 or [::1] URI.
func loopback(uri string) (*url.URL, bool) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Fragment != "" {
		return nil, false
	}
	switch u.Hostname() {
	case "localhost", "127.0.0.1", "::1":
		return u, true
	}
	return nil, false
}

// matchRedirect reports whether uri is one the client registered. A
// loopback URI matches whatever its port, since a native app picks a free
// port each time (RFC 8252 §7.3).
func matchRedirect(registered []string, uri string) bool {
	got, gotLoop := loopback(uri)
	for _, r := range registered {
		if r == uri {
			return true
		}
		if want, ok := loopback(r); ok && gotLoop && want.Hostname() == got.Hostname() && want.Path == got.Path {
			return true
		}
	}
	return false
}

// Client is an app that can sign in.
type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
}

// clientMetadataTTL is how long a fetched metadata document is trusted.
const clientMetadataTTL = 10 * time.Minute

// client looks up a client by id: an https URL is a Client ID Metadata
// Document, fetched and checked; anything else was registered with
// ServeRegister.
func (s *Server) client(ctx context.Context, id string) (Client, error) {
	if !strings.HasPrefix(id, "https://") {
		c, err := s.store.GetClient(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return Client{}, errors.New("this app isn't registered")
		}
		if err != nil {
			return Client{}, err
		}
		return Client{ID: c.ID, Name: c.Name, RedirectURIs: c.RedirectURIs}, nil
	}

	s.mu.Lock()
	cached, ok := s.clients[id]
	s.mu.Unlock()
	if ok && time.Since(cached.fetched) < clientMetadataTTL {
		return cached.client, nil
	}

	u, err := url.Parse(id)
	if err != nil || u.Host == "" || u.Fragment != "" || u.User != nil {
		return Client{}, errors.New("the app's id is not a valid URL")
	}
	res, err := s.fetch.Get(ctx, id, 64<<10)
	if err != nil {
		// The detail goes to the log, not to the sign-in page.
		slog.Warn("oauth: client metadata", "client", id, "err", err)
		return Client{}, fmt.Errorf("couldn't read the app's details from %s", u.Host)
	}
	var doc struct {
		ClientID     string   `json:"client_id"`
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.Unmarshal(res.Body, &doc); err != nil {
		return Client{}, fmt.Errorf("the app's details at %s aren't valid JSON", u.Host)
	}
	if doc.ClientID != id {
		return Client{}, errors.New("the app's details name a different app")
	}
	if len(doc.RedirectURIs) == 0 {
		return Client{}, errors.New("the app's details list no redirect_uris")
	}
	c := Client{ID: id, Name: doc.ClientName, RedirectURIs: doc.RedirectURIs}
	if c.Name == "" {
		c.Name = u.Host
	}
	s.mu.Lock()
	s.clients[id] = cachedClient{client: c, fetched: time.Now()}
	s.mu.Unlock()
	return c, nil
}

// ── the sign-in page's half ───────────────────────────────────────────────

// AuthorizeRequest is the sign-in page's query, relayed by the site.
type AuthorizeRequest struct {
	ResponseType        string `json:"response_type"`
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	Resource            string `json:"resource"`
	// Approve is set once the password checked out: mint a code. Without
	// it the request is only checked, to decide what the page shows.
	Approve bool `json:"approve"`
}

// AuthorizeResult tells the site what to show, or where to send the code.
type AuthorizeResult struct {
	ClientName string `json:"client_name"`
	Issuer     string `json:"issuer"`
	Code       string `json:"code,omitempty"`
}

// AuthorizeError is a request the sign-in page must refuse. Redirect says
// whether the error may be sent back to the app (RFC 6749 §4.1.2.1): only
// once the redirect URI itself is known to be good.
type AuthorizeError struct {
	Code        string `json:"error"`
	Description string `json:"error_description"`
	Redirect    bool   `json:"redirect"`
}

func (e *AuthorizeError) Error() string { return e.Code + ": " + e.Description }

var pkceChallenge = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// Authorize checks a sign-in request and, when Approve is set, issues a
// one-time code for it. The caller has already checked the password.
func (s *Server) Authorize(ctx context.Context, r AuthorizeRequest) (AuthorizeResult, error) {
	if r.ClientID == "" || r.RedirectURI == "" {
		return AuthorizeResult{}, &AuthorizeError{"invalid_request", "client_id and redirect_uri are required", false}
	}
	c, err := s.client(ctx, r.ClientID)
	if err != nil {
		return AuthorizeResult{}, &AuthorizeError{"invalid_client", err.Error(), false}
	}
	if !AllowedRedirect(r.RedirectURI) {
		return AuthorizeResult{}, &AuthorizeError{"invalid_request", "this blog only signs in Claude and apps on this computer", false}
	}
	if !matchRedirect(c.RedirectURIs, r.RedirectURI) {
		return AuthorizeResult{}, &AuthorizeError{"invalid_request", "redirect_uri isn't one the app registered", false}
	}

	switch {
	case r.ResponseType != "code":
		return AuthorizeResult{}, &AuthorizeError{"unsupported_response_type", "response_type must be code", true}
	case r.CodeChallengeMethod != "S256" || !pkceChallenge.MatchString(r.CodeChallenge):
		return AuthorizeResult{}, &AuthorizeError{"invalid_request", "PKCE with S256 is required", true}
	case r.Resource != "" && !s.sameResource(r.Resource):
		return AuthorizeResult{}, &AuthorizeError{"invalid_target", "resource must be " + s.Resource, true}
	}

	out := AuthorizeResult{ClientName: c.Name, Issuer: s.Issuer}
	if !r.Approve {
		return out, nil
	}
	code := NewSecret("bcode_")
	err = s.store.PutSecret(ctx, Hash(code), store.Secret{
		Kind:          store.SecretCode,
		Family:        hex.EncodeToString(Hash(NewSecret(""))[:16]),
		ClientID:      c.ID,
		RedirectURI:   r.RedirectURI,
		CodeChallenge: r.CodeChallenge,
		Resource:      s.Resource,
		ExpiresAt:     time.Now().Add(CodeTTL),
	})
	if err != nil {
		return AuthorizeResult{}, err
	}
	slog.Info("oauth: code issued", "client", c.ID)
	out.Code = code
	return out, nil
}

// sameResource compares resource indicators, ignoring a trailing slash.
func (s *Server) sameResource(r string) bool {
	return strings.TrimSuffix(r, "/") == s.Resource
}

// ── tokens ────────────────────────────────────────────────────────────────

// TokenResponse is the token endpoint's answer (RFC 6749 §5.1).
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
}

// TokenError is the token endpoint's refusal (RFC 6749 §5.2).
type TokenError struct {
	Code        string `json:"error"`
	Description string `json:"error_description,omitempty"`
}

func (e *TokenError) Error() string { return e.Code + ": " + e.Description }

func invalidGrant(desc string) error { return &TokenError{"invalid_grant", desc} }

// ExchangeCode trades a code for tokens: the authorization_code grant.
func (s *Server) ExchangeCode(ctx context.Context, code, clientID, redirectURI, verifier, resource string) (TokenResponse, error) {
	if code == "" || verifier == "" {
		return TokenResponse{}, &TokenError{"invalid_request", "code and code_verifier are required"}
	}
	sec, err := s.store.UseSecret(ctx, Hash(code), store.SecretCode)
	switch {
	case errors.Is(err, store.ErrSecretUsed):
		// A code used twice may have been stolen: revoke what it gave out.
		slog.Warn("oauth: code replayed; revoking its tokens", "client", sec.ClientID)
		if err := s.store.RevokeFamily(ctx, sec.Family); err != nil {
			return TokenResponse{}, err
		}
		return TokenResponse{}, invalidGrant("code already used")
	case errors.Is(err, store.ErrNotFound):
		return TokenResponse{}, invalidGrant("code is unknown or expired")
	case err != nil:
		return TokenResponse{}, err
	}
	switch {
	case sec.ClientID != clientID:
		return TokenResponse{}, invalidGrant("code was issued to another client")
	case sec.RedirectURI != redirectURI:
		return TokenResponse{}, invalidGrant("redirect_uri doesn't match the authorization request")
	case !pkceOK(verifier, sec.CodeChallenge):
		return TokenResponse{}, invalidGrant("code_verifier doesn't match")
	case resource != "" && !s.sameResource(resource):
		return TokenResponse{}, &TokenError{"invalid_target", "resource must be " + s.Resource}
	}
	return s.issue(ctx, sec.Family, sec.ClientID)
}

// Refresh trades a refresh token for new tokens. The old one is used up.
func (s *Server) Refresh(ctx context.Context, refresh, clientID, resource string) (TokenResponse, error) {
	if refresh == "" {
		return TokenResponse{}, &TokenError{"invalid_request", "refresh_token is required"}
	}
	sec, err := s.store.UseSecret(ctx, Hash(refresh), store.SecretRefresh)
	switch {
	case errors.Is(err, store.ErrSecretUsed):
		slog.Warn("oauth: refresh token replayed; revoking its sign-in", "client", sec.ClientID)
		if err := s.store.RevokeFamily(ctx, sec.Family); err != nil {
			return TokenResponse{}, err
		}
		return TokenResponse{}, invalidGrant("refresh token already used; sign in again")
	case errors.Is(err, store.ErrNotFound):
		return TokenResponse{}, invalidGrant("refresh token is unknown or expired; sign in again")
	case err != nil:
		return TokenResponse{}, err
	}
	if clientID != "" && sec.ClientID != clientID {
		return TokenResponse{}, invalidGrant("refresh token was issued to another client")
	}
	if resource != "" && !s.sameResource(resource) {
		return TokenResponse{}, &TokenError{"invalid_target", "resource must be " + s.Resource}
	}
	return s.issue(ctx, sec.Family, sec.ClientID)
}

func (s *Server) issue(ctx context.Context, family, clientID string) (TokenResponse, error) {
	access, refresh := NewSecret("bat_"), NewSecret("brt_")
	now := time.Now()
	for _, t := range []struct {
		secret, kind string
		ttl          time.Duration
	}{{access, store.SecretAccess, AccessTTL}, {refresh, store.SecretRefresh, RefreshTTL}} {
		err := s.store.PutSecret(ctx, Hash(t.secret), store.Secret{
			Kind: t.kind, Family: family, ClientID: clientID, Resource: s.Resource, ExpiresAt: now.Add(t.ttl),
		})
		if err != nil {
			return TokenResponse{}, err
		}
	}
	if err := s.store.PruneSecrets(ctx); err != nil {
		slog.Error("oauth: prune expired secrets", "err", err) // harmless; next time
	}
	return TokenResponse{AccessToken: access, TokenType: "Bearer", ExpiresIn: int(AccessTTL.Seconds()), RefreshToken: refresh}, nil
}

// ErrInvalidToken is Check's answer for anything but a live access token.
var ErrInvalidToken = errors.New("invalid or expired token")

// Check returns when a bearer token expires, or ErrInvalidToken.
func (s *Server) Check(ctx context.Context, token string) (time.Time, error) {
	sec, err := s.store.GetSecret(ctx, Hash(token), store.SecretAccess)
	if errors.Is(err, store.ErrNotFound) {
		return time.Time{}, ErrInvalidToken
	}
	if err != nil {
		return time.Time{}, err
	}
	if sec.Resource != s.Resource {
		return time.Time{}, ErrInvalidToken
	}
	return sec.ExpiresAt, nil
}

// pkceOK checks a code_verifier against its S256 challenge (RFC 7636).
func pkceOK(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	got := base64.RawURLEncoding.EncodeToString(sum[:])
	return subtle.ConstantTimeCompare([]byte(got), []byte(challenge)) == 1
}

// ── registration ──────────────────────────────────────────────────────────

// RegisterRequest is a dynamic client registration (RFC 7591), for apps
// that don't identify themselves with a metadata URL.
type RegisterRequest struct {
	RedirectURIs []string `json:"redirect_uris"`
	ClientName   string   `json:"client_name"`
}

// Register stores a client and returns its id. Only redirect URIs a code
// could be sent to anyway are accepted (AllowedRedirect), so registering
// grants nothing by itself. The same registration gets the same id, so a
// client that registers on every connect doesn't fill the table.
func (s *Server) Register(ctx context.Context, r RegisterRequest) (Client, error) {
	if len(r.RedirectURIs) == 0 || len(r.RedirectURIs) > 10 {
		return Client{}, &TokenError{"invalid_redirect_uri", "give between 1 and 10 redirect_uris"}
	}
	for _, uri := range r.RedirectURIs {
		if !AllowedRedirect(uri) {
			return Client{}, &TokenError{"invalid_redirect_uri", "this blog only signs in Claude and apps on this computer: " + uri}
		}
	}
	name := r.ClientName
	if len(name) > 100 {
		name = name[:100]
	}
	h := sha256.New()
	h.Write([]byte(name))
	for _, uri := range r.RedirectURIs {
		h.Write([]byte{0})
		h.Write([]byte(uri))
	}
	c := Client{ID: "dcr_" + hex.EncodeToString(h.Sum(nil)[:16]), Name: name, RedirectURIs: r.RedirectURIs}
	if c.Name == "" {
		c.Name = "An unnamed app"
	}
	if err := s.store.PutClient(ctx, store.Client{ID: c.ID, Name: c.Name, RedirectURIs: c.RedirectURIs}); err != nil {
		return Client{}, err
	}
	return c, nil
}
