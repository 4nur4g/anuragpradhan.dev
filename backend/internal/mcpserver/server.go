// Package mcpserver is the blog's MCP server: tools for writing and
// publishing posts from Claude, as the admin. It's a thin layer over the
// same code the site's editor uses (internal/editing, internal/publishing),
// and is served on its own port, the only one of this service that's public
// (mcp.anuragpradhan.dev). The editor's admin routes stay on the private
// port.
//
// What's on the MCP port:
//
//	POST /mcp                     the tools (Streamable HTTP), bearer token required
//	/.well-known/…, /oauth/…      sign-in discovery, tokens (internal/oauth)
//	GET, POST /upload/{token}     one-time image upload links (upload.go)
//
// Anything else is 404.
package mcpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"anuragpradhan.dev/backend/internal/curation"
	"anuragpradhan.dev/backend/internal/editing"
	"anuragpradhan.dev/backend/internal/oauth"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/resume"
	"anuragpradhan.dev/backend/internal/store"
)

// Store is what the tools and upload links read and write.
type Store interface {
	ListAll(ctx context.Context) ([]store.Post, error)
	GetAny(ctx context.Context, slug string) (store.Post, error)
	DiagramJobs(ctx context.Context) (map[string]store.DiagramJob, error)
	DiagramJobFor(ctx context.Context, slug string) (store.DiagramJob, bool, error)
	PutSecret(ctx context.Context, hash []byte, sec store.Secret) error
	GetSecret(ctx context.Context, hash []byte, kind string) (store.Secret, error)
	FinishUpload(ctx context.Context, hash []byte, result string) error
}

// Bucket reads post bodies.
type Bucket interface {
	Get(ctx context.Context, key string) ([]byte, error)
}

// Config is everything the MCP server is built from.
type Config struct {
	Store  Store
	Bucket Bucket
	Edit   *editing.Service
	Resume *resume.Service // nil leaves out the resume tools
	// Curation changes tags, series and Start here. Nil leaves out the
	// curation tools, and the series field on posts.
	Curation *curation.Service
	Auth     *oauth.Server
	Fetch    oauth.Fetcher // fetches images for add_image_from_url
	// Sketch makes Excalidraw drawings in a browser (draw_excalidraw). Nil
	// leaves the Excalidraw tools out.
	Sketch *publishing.Drawing
	// BaseURL is the server's public address; SiteURL the site's, for
	// links to posts ("" leaves links out).
	BaseURL, SiteURL string
	// Loc is the author's time zone: "today" for publish_post.
	Loc *time.Location
}

// Server serves the MCP port.
type Server struct {
	store    Store
	bucket   Bucket
	edit     *editing.Service
	resume   *resume.Service
	curation *curation.Service
	pub      *publishing.Publisher
	auth     *oauth.Server
	fetch    oauth.Fetcher
	sketch   *publishing.Drawing
	baseURL  string
	siteURL  string
	loc      *time.Location
	mcp      *mcp.Server
}

// New builds the server.
func New(c Config) *Server {
	s := &Server{
		store: c.Store, bucket: c.Bucket, edit: c.Edit, resume: c.Resume, curation: c.Curation, pub: c.Edit.Pub, auth: c.Auth, fetch: c.Fetch, sketch: c.Sketch,
		baseURL: strings.TrimSuffix(c.BaseURL, "/"), siteURL: strings.TrimSuffix(c.SiteURL, "/"), loc: c.Loc,
	}
	if s.loc == nil {
		s.loc = time.UTC
	}
	text := instructions
	if c.Sketch != nil {
		text += excalidrawInstructions
	}
	if s.resume != nil {
		text += resumeInstructions
	}
	if s.curation != nil {
		text += curationInstructions
	}
	s.mcp = mcp.NewServer(&mcp.Implementation{Name: "anuragpradhan-blog", Title: "anuragpradhan.dev blog", Version: "1.0.0"},
		&mcp.ServerOptions{Instructions: text})
	s.addTools(s.mcp)
	if s.sketch != nil {
		s.addExcalidrawTools(s.mcp)
	}
	if s.resume != nil {
		s.addResumeTools(s.mcp)
	}
	if s.curation != nil {
		s.addCurationTools(s.mcp)
	}
	return s
}

// Handler returns the MCP port's routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.auth.Mount(mux)

	tools := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s.mcp }, &mcp.StreamableHTTPOptions{
		// No sessions: every POST stands alone, as the current spec has it,
		// so a redeploy never strands a client.
		Stateless:    true,
		JSONResponse: true,
		// Behind Railway's edge requests don't come from localhost; locally
		// the Host header is localhost anyway.
		MaxRequestBodyBytes: 4 << 20,
	})
	bearer := auth.RequireBearerToken(s.verify, &auth.RequireBearerTokenOptions{ResourceMetadataURL: s.auth.ResourceMetadataURL()})
	mux.Handle("/mcp", bearer(tools))

	mux.HandleFunc("GET /upload/{token}", s.uploadPage)
	mux.HandleFunc("POST /upload/{token}", s.upload)
	return accessLog(mux)
}

// verify adapts oauth.Server.Check to the SDK's bearer middleware.
func (s *Server) verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	exp, err := s.auth.Check(ctx, token)
	if errors.Is(err, oauth.ErrInvalidToken) {
		return nil, auth.ErrInvalidToken
	}
	if err != nil {
		slog.Error("mcp: check token", "err", err)
		return nil, err
	}
	return &auth.TokenInfo{Expiration: exp, UserID: "admin"}, nil
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		p := r.URL.Path
		if strings.HasPrefix(p, "/upload/") {
			p = "/upload/…" // the path is the secret
		}
		slog.Info("mcp request", "method", r.Method, "path", p, "status", sw.status,
			"duration", time.Since(start).Round(time.Microsecond).String())
	})
}
