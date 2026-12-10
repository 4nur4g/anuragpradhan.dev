// Package api serves post metadata and rendered post HTML. Its public routes
// are read-only; writes come from the publisher CLI or, when enabled, the
// admin routes behind the site's editor (admin.go).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"anuragpradhan.dev/backend/internal/curation"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/resume"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
)

// Store is the subset of *store.Store the API needs.
type Store interface {
	Ping(ctx context.Context) error
	ListPublished(ctx context.Context) ([]store.Post, error)
	GetPublished(ctx context.Context, slug string) (store.Post, error)
}

// Bucket is the subset of *storage.Client the API needs.
type Bucket interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Open(ctx context.Context, key string) (storage.Object, error)
}

// Server holds the handlers' dependencies.
type Server struct {
	store    Store
	bucket   Bucket
	renderer *render.Renderer
	cache    htmlCache
	admin    *admin            // nil unless EnableAdmin was called
	resume   *resume.Service   // nil unless EnableResume was called
	curation *curation.Service // nil unless EnableCuration was called
}

// New builds a Server.
func New(s Store, b Bucket, r *render.Renderer) *Server {
	return &Server{store: s, bucket: b, renderer: r, cache: htmlCache{m: map[string]cached{}}}
}

// Handler returns the HTTP routes.
func (s *Server) Handler() http.Handler {
	r := gin.New()
	r.Use(gin.Recovery(), accessLog())

	r.GET("/healthz", s.health)
	r.GET("/api/posts", s.listPosts)
	r.GET("/api/posts/:slug", s.getPost)
	// Serves post images from the bucket, for the site's /assets route to
	// relay. Browsers never call this directly; production pages use the CDN.
	r.GET("/assets/*key", s.asset)
	if s.curation != nil {
		s.curationRoutes(r)
	}
	if s.admin != nil {
		s.adminRoutes(r)
	}
	if s.resume != nil {
		s.resumeRoutes(r)
	}
	return r
}

type postJSON struct {
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Tags        []string   `json:"tags"`
	ReadingTime int        `json:"reading_time"`
	PublishedAt *time.Time `json:"published_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	OGImage     string     `json:"og_image"`
	ContentHTML string     `json:"content_html,omitempty"`
	// Headings and Words come with ContentHTML, from the same render: the
	// post's h2 and h3 sections, and its length, for a table of contents.
	Headings []render.Heading `json:"headings,omitempty"`
	Words    int              `json:"words,omitempty"`
	// Series is set on a single post that's part of a series.
	Series *placeJSON `json:"series,omitempty"`
}

func (s *Server) toJSON(p store.Post) postJSON {
	tags := p.Tags
	if tags == nil {
		tags = []string{}
	}
	// UTC throughout: a post dated 2026-10-01 is stored as midnight UTC, and
	// must not become Sep 30 for anyone formatting it in a western timezone.
	var published *time.Time
	if p.PublishedAt != nil {
		t := p.PublishedAt.UTC()
		published = &t
	}
	var ogImage string
	if p.OGKey != "" {
		ogImage = s.renderer.AssetURL(p.OGKey)
	}
	return postJSON{
		Slug: p.Slug, Title: p.Title, Description: p.Description, Tags: tags,
		ReadingTime: p.ReadingTime, PublishedAt: published, UpdatedAt: p.UpdatedAt.UTC(),
		OGImage: ogImage,
	}
}

func (s *Server) health(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		slog.Error("healthz: database unreachable", "err", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) listPosts(c *gin.Context) {
	posts, err := s.store.ListPublished(c.Request.Context())
	if err != nil {
		internalError(c, "list posts", err)
		return
	}
	out := make([]postJSON, len(posts))
	for i, p := range posts {
		out[i] = s.toJSON(p)
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) getPost(c *gin.Context) {
	ctx := c.Request.Context()
	slug := c.Param("slug")

	p, err := s.store.GetPublished(ctx, slug)
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		internalError(c, "get post", err)
		return
	}

	doc, ok := s.cache.get(slug, p.UpdatedAt)
	if !ok {
		body, err := s.bucket.Get(ctx, p.R2Key)
		if err != nil {
			// A row pointing at a missing object is a publishing bug, not a 404.
			internalError(c, "read post body "+p.R2Key, err)
			return
		}
		var complete bool
		if doc, complete, err = s.render(ctx, p.Slug, body); err != nil {
			internalError(c, "render "+p.Slug, err)
			return
		}
		if complete {
			s.cache.put(slug, p.UpdatedAt, doc)
		}
	}

	out := s.toJSON(p)
	out.withDoc(doc)
	if s.curation != nil {
		pl, ok, err := s.curation.PublicPlace(ctx, slug)
		if err != nil {
			internalError(c, "get post series", err)
			return
		}
		if ok {
			out.Series = toPlace(pl, false)
		}
	}
	c.JSON(http.StatusOK, out)
}

// render renders a post with its stored diagram drawings. complete is false
// while some diagram has none, so the caller doesn't cache a page that will
// change as soon as one is drawn. A drawing that can't be read leaves its
// block as code rather than failing the page.
func (s *Server) render(ctx context.Context, slug string, body []byte) (doc render.Doc, complete bool, err error) {
	sources := render.MermaidBlocks(body)
	drawn := make(map[string]render.Diagram, len(sources))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, src := range sources {
		wg.Go(func() {
			key := render.DiagramKey(slug, src)
			data, err := s.bucket.Get(ctx, key)
			var d render.Diagram
			switch {
			case errors.Is(err, storage.ErrNotFound):
				return
			case err != nil:
				slog.Error("read diagram "+key, "err", err)
				return
			case json.Unmarshal(data, &d) != nil:
				slog.Error("read diagram "+key, "err", "not a diagram")
				return
			}
			mu.Lock()
			drawn[src] = d
			mu.Unlock()
		})
	}
	wg.Wait()
	doc, err = s.renderer.Render(slug, body, drawn)
	return doc, len(drawn) == len(sources), err
}

func (p *postJSON) withDoc(d render.Doc) {
	p.ContentHTML, p.Headings, p.Words = d.HTML, d.Headings, d.Words
}

func (s *Server) asset(c *gin.Context) {
	key := strings.TrimPrefix(c.Param("key"), "/")
	if !strings.HasPrefix(key, "images/") || strings.Contains(key, "..") {
		c.Status(http.StatusNotFound)
		return
	}
	obj, err := s.bucket.Open(c.Request.Context(), key)
	if errors.Is(err, storage.ErrNotFound) {
		c.Status(http.StatusNotFound)
		return
	}
	if err != nil {
		internalError(c, "read asset "+key, err)
		return
	}
	defer obj.Body.Close()

	c.Header("Content-Type", obj.ContentType)
	c.Header("Content-Length", strconv.FormatInt(obj.Size, 10))
	c.Header("Cache-Control", "public, max-age=31536000, immutable") // names are content-hashed
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, obj.Body)
}

func itoa(n int) string { return strconv.Itoa(n) }

func internalError(c *gin.Context, what string, err error) {
	slog.Error(what, "err", err)
	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
}

func accessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if c.Request.URL.Path == "/healthz" {
			return // Railway probes this constantly
		}
		slog.Info("request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration", time.Since(start).Round(time.Microsecond).String(),
		)
	}
}

// htmlCache keeps rendered posts per slug. An entry is reused only while the
// post's updated_at is unchanged, so a republish invalidates it automatically.
type htmlCache struct {
	mu sync.RWMutex
	m  map[string]cached
}

type cached struct {
	updatedAt time.Time
	doc       render.Doc
}

func (h *htmlCache) get(slug string, updatedAt time.Time) (render.Doc, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	e, ok := h.m[slug]
	if !ok || !e.updatedAt.Equal(updatedAt) {
		return render.Doc{}, false
	}
	return e.doc, true
}

// drop forgets a post's HTML, for a change updated_at doesn't show.
func (h *htmlCache) drop(slug string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.m, slug)
}

func (h *htmlCache) put(slug string, updatedAt time.Time, doc render.Doc) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.m[slug] = cached{updatedAt: updatedAt, doc: doc}
}
