package oauth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"
)

// Paths on the MCP server's address.
const (
	TokenPath    = "/oauth/token"
	RegisterPath = "/oauth/register"
	// ResourceMetadataPath is where a client that got a 401 from /mcp looks
	// for how to sign in (RFC 9728, the path-suffixed form for /mcp).
	ResourceMetadataPath = "/.well-known/oauth-protected-resource/mcp"
)

// Mount adds the discovery documents and the token and registration
// endpoints to mux.
func (s *Server) Mount(mux *http.ServeMux) {
	mux.HandleFunc("GET "+ResourceMetadataPath, s.serveResourceMetadata)
	// Some clients look at the root form before reading WWW-Authenticate.
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.serveResourceMetadata)
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.serveServerMetadata)
	mux.HandleFunc("POST "+TokenPath, s.serveToken)
	mux.HandleFunc("POST "+RegisterPath, s.serveRegister)
	for _, p := range []string{ResourceMetadataPath, "/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server", TokenPath, RegisterPath} {
		mux.HandleFunc("OPTIONS "+p, preflight)
	}
}

// ResourceMetadataURL is what a 401 from /mcp points at.
func (s *Server) ResourceMetadataURL() string { return s.Issuer + ResourceMetadataPath }

// Discovery and the token endpoint are public by design and carry no
// cookies, so any origin may read them (browser-based MCP clients do).
func cors(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, MCP-Protocol-Version")
}

func preflight(w http.ResponseWriter, _ *http.Request) {
	cors(w)
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	cors(w)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) serveResourceMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.Resource,
		"authorization_servers":    []string{s.Issuer},
		"bearer_methods_supported": []string{"header"},
		"resource_name":            "anuragpradhan.dev blog",
	})
}

func (s *Server) serveServerMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         s.Issuer,
		"authorization_endpoint":                         s.AuthorizeURL,
		"token_endpoint":                                 s.Issuer + TokenPath,
		"registration_endpoint":                          s.Issuer + RegisterPath,
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":               []string{"S256"},
		"token_endpoint_auth_methods_supported":          []string{"none"},
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	})
}

func (s *Server) serveToken(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, TokenError{"invalid_request", "expected a form body"})
		return
	}
	f := r.PostForm
	var (
		res TokenResponse
		err error
	)
	switch f.Get("grant_type") {
	case "authorization_code":
		res, err = s.ExchangeCode(r.Context(), f.Get("code"), f.Get("client_id"), f.Get("redirect_uri"), f.Get("code_verifier"), f.Get("resource"))
	case "refresh_token":
		res, err = s.Refresh(r.Context(), f.Get("refresh_token"), f.Get("client_id"), f.Get("resource"))
	default:
		err = &TokenError{"unsupported_grant_type", "use authorization_code or refresh_token"}
	}
	var te *TokenError
	switch {
	case errors.As(err, &te):
		writeJSON(w, http.StatusBadRequest, te)
	case err != nil:
		slog.Error("oauth: token", "err", err)
		writeJSON(w, http.StatusInternalServerError, TokenError{"server_error", ""})
	default:
		writeJSON(w, http.StatusOK, res)
	}
}

func (s *Server) serveRegister(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, TokenError{"invalid_client_metadata", "expected a JSON body"})
		return
	}
	c, err := s.Register(r.Context(), req)
	var te *TokenError
	switch {
	case errors.As(err, &te):
		writeJSON(w, http.StatusBadRequest, te)
	case err != nil:
		slog.Error("oauth: register", "err", err)
		writeJSON(w, http.StatusInternalServerError, TokenError{"server_error", ""})
	default:
		writeJSON(w, http.StatusCreated, map[string]any{
			"client_id":                  c.ID,
			"client_id_issued_at":        time.Now().Unix(),
			"client_name":                c.Name,
			"redirect_uris":              c.RedirectURIs,
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"response_types":             []string{"code"},
			"token_endpoint_auth_method": "none",
		})
	}
}
