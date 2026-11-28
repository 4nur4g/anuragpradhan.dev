package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"anuragpradhan.dev/backend/internal/resume"
	"anuragpradhan.dev/backend/internal/store"
)

// The resume (internal/resume). Readers get the newest published version
// with draft roles left out; the admin routes edit the draft, publish it,
// and list or restore old versions.

// maxResumeBytes caps a saved resume; the real one is under 10 KB.
const maxResumeBytes = 256 << 10

// EnableResume turns on GET /api/resume, and the admin resume routes when
// EnableAdmin is also called.
func (s *Server) EnableResume(svc *resume.Service) { s.resume = svc }

func (s *Server) resumeRoutes(r *gin.Engine) {
	r.GET("/api/resume", s.getResume)
	r.GET("/api/resume.pdf", s.getResumePDF)
	if s.admin == nil {
		return
	}
	g := r.Group("/admin/api/resume", s.requireToken)
	g.GET("", s.adminResume)
	g.PUT("", s.adminSaveResume)
	g.POST("/publish", s.adminPublishResume)
	g.GET("/versions", s.adminResumeVersions)
	g.GET("/versions/:version", s.adminResumeVersion)
	g.POST("/versions/:version/restore", s.adminRestoreResume)
	g.POST("/versions/:version/pdf", s.adminPrintResume)
}

type resumeVersionJSON struct {
	Version      int            `json:"version"`
	PublishedAt  time.Time      `json:"published_at"`
	PublishedVia string         `json:"published_via"`
	PDF          resumePDFJSON  `json:"pdf"`
	Resume       *resume.Resume `json:"resume,omitempty"`
}

type resumePDFJSON struct {
	Status      string     `json:"status"`
	Error       string     `json:"error,omitempty"`
	Pages       int        `json:"pages,omitempty"`
	GeneratedAt *time.Time `json:"generated_at,omitempty"`
}

func toResumeVersionJSON(v resume.Version) resumeVersionJSON {
	if v.PDF.GeneratedAt != nil {
		t := v.PDF.GeneratedAt.UTC()
		v.PDF.GeneratedAt = &t
	}
	return resumeVersionJSON{
		Version: v.Version, PublishedAt: v.PublishedAt.UTC(), PublishedVia: v.PublishedVia, Resume: v.Resume,
		PDF: resumePDFJSON{Status: v.PDF.Status, Error: v.PDF.Error, Pages: v.PDF.Pages, GeneratedAt: v.PDF.GeneratedAt},
	}
}

func (s *Server) getResume(c *gin.Context) {
	v, err := s.resume.Latest(c.Request.Context())
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		internalError(c, "get resume", err)
		return
	}
	pub := resume.Public(*v.Resume)
	v.Resume = &pub
	c.JSON(http.StatusOK, toResumeVersionJSON(v))
}

// getResumePDF streams the newest printed PDF, for the site's /resume.pdf.
func (s *Server) getResumePDF(c *gin.Context) {
	ctx := c.Request.Context()
	v, err := s.resume.LatestPDF(ctx)
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "no PDF yet"})
		return
	}
	if err != nil {
		internalError(c, "resume pdf", err)
		return
	}
	obj, err := s.bucket.Open(ctx, v.PDF.Key)
	if err != nil {
		// A row pointing at a missing object is a bug, not a 404.
		internalError(c, "read resume pdf "+v.PDF.Key, err)
		return
	}
	defer obj.Body.Close()
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Length", strconv.FormatInt(obj.Size, 10))
	c.Header("X-Resume-Version", strconv.Itoa(v.Version))
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, obj.Body)
}

// adminPrintResume prints a version to PDF again, in the background: for a
// print that failed. 202; the versions list shows how it went.
func (s *Server) adminPrintResume(c *gin.Context) {
	n, ok := versionParam(c)
	if !ok {
		return
	}
	err := s.resume.PrintVersion(c.Request.Context(), n)
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"status": "pending"})
}

type resumeDraftJSON struct {
	Revision          int           `json:"revision"`
	PublishedRevision int           `json:"published_revision"`
	UpdatedAt         time.Time     `json:"updated_at"`
	EditedVia         string        `json:"edited_via"`
	Resume            resume.Resume `json:"resume"`
}

// adminResume returns the draft, draft roles included.
func (s *Server) adminResume(c *gin.Context) {
	d, err := s.resume.Draft(c.Request.Context())
	if errors.Is(err, store.ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	if err != nil {
		internalError(c, "admin: get resume draft", err)
		return
	}
	c.JSON(http.StatusOK, resumeDraftJSON{
		Revision: d.Revision, PublishedRevision: d.PublishedRevision,
		UpdatedAt: d.UpdatedAt.UTC(), EditedVia: d.EditedVia, Resume: d.Resume,
	})
}

func (s *Server) adminSaveResume(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxResumeBytes)
	var req struct {
		Resume json.RawMessage `json:"resume"`
		// Revision is the draft revision the editor loaded.
		Revision int `json:"revision"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil || len(req.Resume) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "expected {resume, revision}"})
		return
	}
	rev, err := s.resume.SaveDraft(c.Request.Context(), req.Resume, req.Revision, "web")
	if s.resumeError(c, "admin: save resume draft", err) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"revision": rev})
}

func (s *Server) adminPublishResume(c *gin.Context) {
	var req struct {
		Revision int `json:"revision"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "expected {revision}"})
		return
	}
	p, err := s.resume.Publish(c.Request.Context(), req.Revision, "web")
	if s.resumeError(c, "admin: publish resume", err) {
		return
	}
	s.publishedJSON(c, p)
}

func (s *Server) adminRestoreResume(c *gin.Context) {
	n, ok := versionParam(c)
	if !ok {
		return
	}
	var req struct {
		Revision int `json:"revision"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "expected {revision}"})
		return
	}
	p, err := s.resume.Restore(c.Request.Context(), n, req.Revision, "web")
	if s.resumeError(c, "admin: restore resume", err) {
		return
	}
	s.publishedJSON(c, p)
}

func (s *Server) publishedJSON(c *gin.Context, p resume.Published) {
	v := toResumeVersionJSON(p.Version)
	v.Resume = nil // the editor already has it
	out := gin.H{"version": v, "revision": p.DraftRevision}
	if p.Warning != "" {
		out["warning"] = p.Warning
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) adminResumeVersions(c *gin.Context) {
	vs, err := s.resume.Versions(c.Request.Context())
	if err != nil {
		internalError(c, "admin: list resume versions", err)
		return
	}
	out := make([]resumeVersionJSON, len(vs))
	for i, v := range vs {
		out[i] = toResumeVersionJSON(v)
	}
	c.JSON(http.StatusOK, out)
}

// adminResumeVersion returns one version, draft roles included. "latest"
// is the version readers see.
func (s *Server) adminResumeVersion(c *gin.Context) {
	ctx := c.Request.Context()
	var v resume.Version
	var err error
	if c.Param("version") == "latest" {
		v, err = s.resume.Latest(ctx)
	} else {
		n, ok := versionParam(c)
		if !ok {
			return
		}
		v, err = s.resume.Version(ctx, n)
	}
	if s.resumeError(c, "admin: get resume version", err) {
		return
	}
	c.JSON(http.StatusOK, toResumeVersionJSON(v))
}

func versionParam(c *gin.Context) (int, bool) {
	n, err := strconv.Atoi(c.Param("version"))
	if err != nil || n < 1 {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return 0, false
	}
	return n, true
}

// resumeError answers for err and reports whether it did.
func (s *Server) resumeError(c *gin.Context, what string, err error) bool {
	var invalid *resume.InvalidError
	switch {
	case err == nil:
		return false
	case errors.As(err, &invalid):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": invalid.Error()})
	case errors.Is(err, store.ErrConflict):
		msg := "The resume changed since you loaded it."
		out := gin.H{"error": msg}
		if d, derr := s.resume.Draft(c.Request.Context()); derr == nil {
			out["error"] = "The resume was changed elsewhere (now revision " + itoa(d.Revision) + "). Reload to get it."
			out["revision"] = d.Revision
		}
		c.JSON(http.StatusConflict, out)
	case errors.Is(err, store.ErrUnchanged):
		c.JSON(http.StatusConflict, gin.H{"error": "Nothing to publish: readers already see this version."})
	case errors.Is(err, store.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	default:
		internalError(c, what, err)
	}
	return true
}
