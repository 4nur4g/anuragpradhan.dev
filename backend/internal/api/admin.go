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

	"anuragpradhan.dev/backend/internal/editing"
	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/purge"
	"anuragpradhan.dev/backend/internal/render"
	"anuragpradhan.dev/backend/internal/storage"
	"anuragpradhan.dev/backend/internal/store"
)

// The admin routes back the site's in-browser editor. Only the site calls
// them, server-side, with a token it shares with this service: the private
// network is shared with other projects, so being on it proves nothing.

// AdminStore is what the admin routes read beyond Store.
type AdminStore interface {
	ListAll(ctx context.Context) ([]store.Post, error)
	GetAny(ctx context.Context, slug string) (store.Post, error)
	DiagramJobs(ctx context.Context) (map[string]store.DiagramJob, error)
	ForgetDiagramJob(ctx context.Context, slug string) error
}

// Purger clears cached pages; *purge.Client is one.
type Purger = editing.Purger

type admin struct {
	token string
	store AdminStore
	pub   *publishing.Publisher
	edit  *editing.Service
	oauth Authorizer // nil unless EnableOAuth was called
}

// EnableAdmin turns on the /admin/api routes. Without it they don't exist.
// p may be nil: nothing caches this environment.
func (s *Server) EnableAdmin(token string, st AdminStore, pub *publishing.Publisher, p Purger) {
	s.admin = &admin{token: token, store: st, pub: pub, edit: &editing.Service{Store: st, Pub: pub, Purge: p}}
}

// maxMarkdownBytes caps a saved or previewed post body.
const maxMarkdownBytes = 2 << 20

func (s *Server) adminRoutes(r *gin.Engine) {
	g := r.Group("/admin/api", s.requireToken)
	g.GET("/posts", s.adminList)
	g.GET("/posts/:slug", s.adminGet)
	g.PUT("/posts/:slug", s.adminSave)
	g.POST("/posts/:slug/images", s.adminUpload)
	g.POST("/posts/:slug/diagrams/missing", s.adminMissingDiagrams)
	g.PUT("/posts/:slug/diagrams", s.adminPutDiagram)
	g.GET("/posts/:slug/excalidraw/:name/:hash", s.adminExcalidrawScene)
	g.POST("/preview", s.adminPreview)
	g.POST("/oauth/authorize", s.adminAuthorize) // 404 until EnableOAuth
	if s.curation != nil {
		s.adminCurationRoutes(g)
	}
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
	// Diagrams is set in the list, for a post whose mermaid diagrams aren't
	// all drawn (internal/drawqueue): "drawing" (queued), "errors" (some
	// don't parse) or "failed" (the browser kept failing).
	Diagrams string `json:"diagrams,omitempty"`
	// StartHere is the post's place in Start here (from 1), set on a single
	// post that's in it.
	StartHere int `json:"start_here,omitempty"`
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
	jobs, err := s.admin.store.DiagramJobs(c.Request.Context())
	if err != nil {
		internalError(c, "admin: list diagram jobs", err)
		return
	}
	out := make([]adminPostJSON, len(posts))
	for i, p := range posts {
		out[i] = s.toAdminJSON(p)
		if j, ok := jobs[p.Slug]; ok {
			switch {
			case j.Pending():
				out[i].Diagrams = "drawing"
			case j.State == "failed":
				out[i].Diagrams = "failed"
			default:
				out[i].Diagrams = "errors"
			}
		}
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
	if s.curation != nil {
		if err := s.curationOf(c, &out); err != nil {
			internalError(c, "admin: curation of "+p.Slug, err)
			return
		}
	}
	if c.Query("html") == "1" {
		html, ok := s.cache.get(p.Slug, p.UpdatedAt)
		if !ok {
			var complete bool
			if html, complete, err = s.render(ctx, p.Slug, body); err != nil {
				internalError(c, "admin: render "+p.Slug, err)
				return
			}
			if complete {
				s.cache.put(p.Slug, p.UpdatedAt, html)
			}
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

	saved, err := s.admin.edit.Save(c.Request.Context(), publishing.Draft{Meta: meta, Body: []byte(req.Markdown)}, req.Revision, "web")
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

	out := gin.H{"revision": saved.Revision}
	if saved.Warning != "" {
		out["warning"] = saved.Warning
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
	html, _, err := s.render(c.Request.Context(), req.Slug, []byte(req.Markdown))
	if err != nil {
		internalError(c, "admin: preview", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"html": html})
}

// adminMissingDiagrams lists the mermaid blocks in {markdown} that have no
// stored drawing, for the editor to draw.
func (s *Server) adminMissingDiagrams(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMarkdownBytes+64<<10)
	var req struct {
		Markdown string `json:"markdown"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request: " + err.Error()})
		return
	}
	missing, err := s.admin.pub.MissingDiagrams(c.Request.Context(), c.Param("slug"), []byte(req.Markdown))
	var invalid *publishing.InvalidError
	switch {
	case errors.As(err, &invalid):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": invalid.Error()})
	case err != nil:
		internalError(c, "admin: missing diagrams", err)
	default:
		c.JSON(http.StatusOK, gin.H{"missing": missing})
	}
}

// adminPutDiagram stores one diagram the editor drew, then makes sure
// nothing keeps serving the page without it.
func (s *Server) adminPutDiagram(c *gin.Context) {
	// Twice the drawings' own limit: JSON escapes every quote in them.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2*(2*render.MaxSVGBytes+publishing.MaxDiagramSource))
	var req struct {
		Source string `json:"source"`
		Light  string `json:"light"`
		Dark   string `json:"dark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request: " + err.Error()})
		return
	}
	ctx := c.Request.Context()
	slug := c.Param("slug")
	err := s.admin.pub.PutDiagram(ctx, slug, req.Source, req.Light, req.Dark)
	var invalid *publishing.InvalidError
	switch {
	case errors.As(err, &invalid):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": invalid.Error()})
		return
	case err != nil:
		internalError(c, "admin: put diagram", err)
		return
	}
	s.cache.drop(slug)
	out := gin.H{"ok": true}
	if p, err := s.admin.store.GetAny(ctx, slug); err == nil && p.Status == "published" && s.admin.edit.Purge != nil {
		if err := s.admin.edit.Purge.Tags(ctx, purge.HTML); err != nil {
			slog.Error("purge after diagram", "slug", slug, "err", err)
			out["warning"] = editing.PurgeWarning
		}
	}
	c.JSON(http.StatusOK, out)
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

// adminExcalidrawScene returns the elements of a drawing being made over
// MCP, for the site's drawing page (publishing.Drawing.Excalidraw).
func (s *Server) adminExcalidrawScene(c *gin.Context) {
	b, err := s.admin.pub.ExcalidrawScene(c.Request.Context(), c.Param("slug"), c.Param("name"), c.Param("hash"))
	if errors.Is(err, storage.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		internalError(c, "admin: excalidraw scene", err)
		return
	}
	c.Data(http.StatusOK, "application/json", append(append([]byte(`{"elements":`), b...), '}'))
}

// curationOf adds where a post stands in its series (drafts counted) and
// in Start here, for the editor's settings drawer.
func (s *Server) curationOf(c *gin.Context, out *adminPostJSON) error {
	ctx := c.Request.Context()
	pl, ok, err := s.curation.PlaceOf(ctx, out.Slug)
	if err != nil {
		return err
	}
	if ok {
		out.Series = toPlace(pl, true)
	}
	sh, err := s.curation.StartHere(ctx)
	if err != nil {
		return err
	}
	for _, p := range sh.Posts {
		if p.Slug == out.Slug {
			out.StartHere = p.Part
		}
	}
	return nil
}
