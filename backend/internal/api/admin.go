package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/store"
)

// The admin routes back the site's in-browser editor. Only the site calls
// them, server-side, with a token it shares with this service: the private
// network is shared with other projects, so being on it proves nothing.

// AdminStore is what the admin routes read beyond Store.
type AdminStore interface {
	ListAll(ctx context.Context) ([]store.Post, error)
	GetAny(ctx context.Context, slug string) (store.Post, error)
}

// Purger clears cached pages; *purge.Client is one.
type Purger interface {
	Tags(ctx context.Context, tags ...string) error
}

type admin struct {
	token string
	store AdminStore
	pub   *publishing.Publisher
	purge Purger // nil: nothing caches this environment
}

// EnableAdmin turns on the /admin/api routes. Without it they don't exist.
func (s *Server) EnableAdmin(token string, st AdminStore, pub *publishing.Publisher, p Purger) {
	s.admin = &admin{token: token, store: st, pub: pub, purge: p}
}

// maxMarkdownBytes caps a saved or previewed post body.
const maxMarkdownBytes = 2 << 20

func (s *Server) adminRoutes(r *gin.Engine) {
	g := r.Group("/admin/api", s.requireToken)
	g.GET("/posts", s.adminList)
	g.GET("/posts/:slug", s.adminGet)
	g.PUT("/posts/:slug", s.adminSave)
	g.POST("/posts/:slug/images", s.adminUpload)
	g.POST("/preview", s.adminPreview)
}

// requireToken answers 404, not 401, so the routes don't advertise themselves.
func (s *Server) requireToken(c *gin.Context) {
	got := c.GetHeader("X-Admin-Token")
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(s.admin.token)) != 1 {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	c.Next()
}

type adminPostJSON struct {
	postJSON
	Status    string `json:"status"`
	Revision  int    `json:"revision"`
	EditedVia string `json:"edited_via"`
	Markdown  string `json:"markdown,omitempty"`
}

func (s *Server) toAdminJSON(p store.Post) adminPostJSON {
	return adminPostJSON{postJSON: s.toJSON(p), Status: p.Status, Revision: p.Revision, EditedVia: p.EditedVia}
}

func (s *Server) adminList(c *gin.Context) {
	posts, err := s.admin.store.ListAll(c.Request.Context())
	if err != nil {
		internalError(c, "admin: list posts", err)
		return
	}
	out := make([]adminPostJSON, len(posts))
	for i, p := range posts {
		out[i] = s.toAdminJSON(p)
	}
	c.JSON(http.StatusOK, out)
}

// adminGet returns a post whatever its status, with its markdown, and with
// rendered HTML too when asked (?html=1), for viewing drafts on the site.
func (s *Server) adminGet(c *gin.Context) {
	ctx := c.Request.Context()
	p, err := s.admin.store.GetAny(ctx, c.Param("slug"))
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		internalError(c, "admin: get post", err)
		return
	}
	body, err := s.bucket.Get(ctx, p.R2Key)
	if err != nil {
		internalError(c, "admin: read post body "+p.R2Key, err)
		return
	}
	out := s.toAdminJSON(p)
	out.Markdown = string(body)
	if c.Query("html") == "1" {
		html, ok := s.cache.get(p.Slug, p.UpdatedAt)
		if !ok {
			if html, err = s.renderer.HTML(p.Slug, body); err != nil {
				internalError(c, "admin: render "+p.Slug, err)
				return
			}
			s.cache.put(p.Slug, p.UpdatedAt, html)
		}
		out.ContentHTML = html
	}
	c.JSON(http.StatusOK, out)
}

type saveRequest struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Status      string   `json:"status"`
	PublishedAt string   `json:"published_at"` // YYYY-MM-DD on the author's calendar, or ""
	Markdown    string   `json:"markdown"`
	// Revision is the one the editor loaded; 0 creates a new post.
	Revision int `json:"revision"`
}

func (s *Server) adminSave(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMarkdownBytes+64<<10)
	var req saveRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request: " + err.Error()})
		return
	}
	if req.Revision < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "revision must be 0 or more"})
		return
	}

	meta := frontmatter.Meta{
		Slug: c.Param("slug"), Title: strings.TrimSpace(req.Title), Description: strings.TrimSpace(req.Description),
		Tags: cleanTags(req.Tags), Status: req.Status,
	}
	if req.PublishedAt != "" {
		// Stored as midnight UTC, like a frontmatter date (see internal/store).
		day, err := time.Parse(time.DateOnly, req.PublishedAt)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "published_at must be a date like 2026-10-06"})
			return
		}
		meta.PublishedAt = &day
	}

	ctx := c.Request.Context()
	// A draft that stays a draft changes nothing a reader sees, so it doesn't
	// purge the edge cache. The editor autosaves drafts every few seconds.
	public := true
	if meta.Status == "draft" {
		prev, err := s.admin.store.GetAny(ctx, meta.Slug)
		public = err == nil && prev.Status == "published"
	}
	rev, err := s.admin.pub.Save(ctx, publishing.Draft{Meta: meta, Body: []byte(req.Markdown)}, req.Revision, "web")
	var invalid *publishing.InvalidError
	switch {
	case errors.As(err, &invalid):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": invalid.Error()})
		return
	case errors.Is(err, store.ErrConflict):
		s.conflict(c, meta.Slug, req.Revision)
		return
	case err != nil:
		internalError(c, "admin: save "+meta.Slug, err)
		return
	}

	out := gin.H{"revision": rev}
	if s.admin.purge != nil && public {
		if err := s.admin.purge.Tags(ctx, purge.HTML); err != nil {
			// Saved all the same; readers see it within the edge TTL.
			slog.Error("admin: purge after save", "slug", meta.Slug, "err", err)
			out["warning"] = "Saved, but Cloudflare still has the old pages; they update within the hour."
		}
	}
	c.JSON(http.StatusOK, out)
}

// conflict explains a 409: the slug is taken, or the post moved on.
func (s *Server) conflict(c *gin.Context, slug string, loaded int) {
	cur, err := s.admin.store.GetAny(c.Request.Context(), slug)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "This post changed since you loaded it."})
		return
	}
	msg := "This post was changed elsewhere (now revision " + itoa(cur.Revision) + ", you loaded " + itoa(loaded) + ")."
	if loaded == 0 {
		msg = "A post with this slug already exists."
	}
	c.JSON(http.StatusConflict, gin.H{"error": msg, "revision": cur.Revision})
}

func (s *Server) adminUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, publishing.MaxImageBytes+1<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "Images must be under 10 MB."})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "expected a multipart field named file"})
		return
	}
	f, err := fh.Open()
	if err != nil {
		internalError(c, "admin: open upload", err)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		internalError(c, "admin: read upload", err)
		return
	}

	ref, err := s.admin.pub.UploadImage(c.Request.Context(), c.Param("slug"), fh.Filename, data)
	var invalid *publishing.InvalidError
	switch {
	case errors.As(err, &invalid):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": invalid.Error()})
	case err != nil:
		internalError(c, "admin: upload image", err)
	default:
		c.JSON(http.StatusOK, gin.H{"ref": ref})
	}
}

// adminPreview renders markdown exactly as the post page would, writing nothing.
func (s *Server) adminPreview(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMarkdownBytes+64<<10)
	var req struct {
		Slug     string `json:"slug"`
		Markdown string `json:"markdown"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request: " + err.Error()})
		return
	}
	if !frontmatter.ValidSlug(req.Slug) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "Give the post a slug first: images are resolved under it."})
		return
	}
	html, err := s.renderer.HTML(req.Slug, []byte(req.Markdown))
	if err != nil {
		internalError(c, "admin: preview", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"html": html})
}

// cleanTags trims tags and drops empty and repeated ones.
func cleanTags(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out
}
