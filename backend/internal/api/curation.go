package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"anuragpradhan.dev/backend/internal/curation"
	"anuragpradhan.dev/backend/internal/store"
)

// Curation: tags, series and Start here (internal/curation). Readers get
// what's on the site through /api; the editor changes it through
// /admin/api, through the same service the MCP server uses.

// EnableCuration turns on the curation routes: the public ones, and the
// admin ones if EnableAdmin was called too.
func (s *Server) EnableCuration(c *curation.Service) { s.curation = c }

func (s *Server) curationRoutes(r *gin.Engine) {
	r.GET("/api/home", s.home)
	r.GET("/api/series/:slug", s.publicSeries)
	r.GET("/api/tags", s.publicTags)
	r.GET("/api/tags/:slug", s.publicTag)
}

func (s *Server) adminCurationRoutes(g *gin.RouterGroup) {
	g.GET("/tags", s.adminTags)
	g.PUT("/tags/:slug", s.adminSaveTag)
	g.POST("/tags/:slug/merge", s.adminMergeTag)
	g.DELETE("/tags/:slug", s.adminDeleteTag)
	g.PUT("/posts/tags", s.adminRetag)
	g.GET("/series", s.adminListSeries)
	g.GET("/series/:slug", s.adminGetSeries)
	g.PUT("/series/:slug", s.adminSaveSeries)
	g.DELETE("/series/:slug", s.adminDeleteSeries)
	g.PUT("/posts/:slug/series", s.adminSetPostSeries)
	g.GET("/start-here", s.adminStartHere)
	g.PUT("/start-here", s.adminSetStartHere)
}

// curationError answers a refused change: 422 for a broken rule, 409 for a
// stale revision (with the current one, when known), 404 for a missing tag,
// series or post.
func curationError(c *gin.Context, what string, err error) {
	var (
		inv      *curation.InvalidError
		conflict *store.ConflictError
	)
	switch {
	case errors.As(err, &inv):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": inv.Error()})
	case errors.As(err, &conflict):
		out := gin.H{"error": conflict.Error()}
		if conflict.Revision > 0 {
			out["revision"] = conflict.Revision
		}
		c.JSON(http.StatusConflict, out)
	case errors.Is(err, store.ErrConflict):
		c.JSON(http.StatusConflict, gin.H{"error": "This changed since you loaded it."})
	case errors.Is(err, store.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
	default:
		internalError(c, what, err)
	}
}

func bind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(v); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "bad request: " + err.Error()})
		return false
	}
	return true
}

func withWarning(out gin.H, warning string) gin.H {
	if warning != "" {
		out["warning"] = warning
	}
	return out
}

// ── shapes ────────────────────────────────────────────────────────────────

type navJSON struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

// placeJSON is where a post stands in its series. Revision (the series')
// is only in admin answers.
type placeJSON struct {
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Part     int      `json:"part"`
	Of       int      `json:"of"`
	Prev     *navJSON `json:"prev"`
	Next     *navJSON `json:"next"`
	Revision int      `json:"revision,omitempty"`
}

func toPlace(p curation.Place, admin bool) *placeJSON {
	out := &placeJSON{Slug: p.Series, Title: p.Title, Part: p.Part, Of: p.Of}
	if p.Prev != nil {
		out.Prev = &navJSON{p.Prev.Slug, p.Prev.Title}
	}
	if p.Next != nil {
		out.Next = &navJSON{p.Next.Slug, p.Next.Title}
	}
	if admin {
		out.Revision = p.Revision
	}
	return out
}

type tagJSON struct {
	Slug        string `json:"slug"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Count       int    `json:"count"` // posts on the site
}

type partJSON struct {
	postJSON
	Part int `json:"part"`
}

// adminPartJSON is a post in a list as the editor sees it, drafts marked.
type adminPartJSON struct {
	adminPostJSON
	Part int  `json:"part"`
	Live bool `json:"live"`
}

func (s *Server) adminParts(parts []store.Part) []adminPartJSON {
	out := make([]adminPartJSON, len(parts))
	for i, p := range parts {
		out[i] = adminPartJSON{adminPostJSON: s.toAdminJSON(p.Post), Part: p.Part, Live: p.Live}
	}
	return out
}

type adminSeriesJSON struct {
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Position    int             `json:"position"`
	Revision    int             `json:"revision"`
	UpdatedAt   time.Time       `json:"updated_at"`
	Posts       []adminPartJSON `json:"posts"`
}

func (s *Server) toAdminSeries(sr store.Series) adminSeriesJSON {
	return adminSeriesJSON{
		Slug: sr.Slug, Title: sr.Title, Description: sr.Description, Position: sr.Position,
		Revision: sr.Revision, UpdatedAt: sr.UpdatedAt.UTC(), Posts: s.adminParts(sr.Parts),
	}
}

func revisions(in []store.PostRevision) []gin.H {
	out := make([]gin.H, len(in))
	for i, p := range in {
		out[i] = gin.H{"slug": p.Slug, "revision": p.Revision}
	}
	return out
}

// ── public ────────────────────────────────────────────────────────────────

func (s *Server) home(c *gin.Context) {
	h, err := s.curation.Home(c.Request.Context())
	if err != nil {
		internalError(c, "home", err)
		return
	}
	posts := make([]postJSON, len(h.StartHere))
	for i, p := range h.StartHere {
		posts[i] = s.toJSON(p)
	}
	series := make([]gin.H, len(h.Series))
	for i, sr := range h.Series {
		series[i] = gin.H{"slug": sr.Slug, "title": sr.Title, "description": sr.Description, "count": sr.Count}
	}
	c.JSON(http.StatusOK, gin.H{"start_here": posts, "series": series})
}

func (s *Server) publicSeries(c *gin.Context) {
	sr, err := s.curation.PublicSeries(c.Request.Context(), c.Param("slug"))
	if err != nil {
		curationError(c, "series", err)
		return
	}
	parts := make([]partJSON, len(sr.Parts))
	for i, p := range sr.Parts {
		parts[i] = partJSON{postJSON: s.toJSON(p.Post), Part: p.Part}
	}
	c.JSON(http.StatusOK, gin.H{"slug": sr.Slug, "title": sr.Title, "description": sr.Description, "posts": parts})
}

func (s *Server) publicTags(c *gin.Context) {
	tags, err := s.curation.PublicTags(c.Request.Context())
	if err != nil {
		internalError(c, "tags", err)
		return
	}
	out := make([]tagJSON, len(tags))
	for i, t := range tags {
		out[i] = tagJSON{t.Slug, t.Label, t.Description, t.Published}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) publicTag(c *gin.Context) {
	t, posts, err := s.curation.PublicTag(c.Request.Context(), c.Param("slug"))
	if err != nil {
		curationError(c, "tag", err)
		return
	}
	out := make([]postJSON, len(posts))
	for i, p := range posts {
		out[i] = s.toJSON(p)
	}
	c.JSON(http.StatusOK, gin.H{"slug": t.Slug, "label": t.Label, "description": t.Description, "count": t.Published, "posts": out})
}

// ── admin: tags ───────────────────────────────────────────────────────────

func (s *Server) adminTags(c *gin.Context) {
	list, err := s.curation.Tags(c.Request.Context())
	if err != nil {
		internalError(c, "admin: tags", err)
		return
	}
	tags := make([]gin.H, len(list.Tags))
	for i, t := range list.Tags {
		tags[i] = gin.H{"slug": t.Slug, "label": t.Label, "description": t.Description,
			"posts": t.Posts, "published": t.Published, "updated_at": t.UpdatedAt.UTC()}
	}
	unlisted := make([]gin.H, len(list.Unlisted))
	for i, t := range list.Unlisted {
		unlisted[i] = gin.H{"slug": t.Slug, "posts": t.Posts}
	}
	c.JSON(http.StatusOK, gin.H{"revision": list.Revision, "tags": tags, "unlisted": unlisted})
}

func (s *Server) adminSaveTag(c *gin.Context) {
	var req struct {
		Label       string `json:"label"`
		Description string `json:"description"`
		Revision    int    `json:"revision"` // the tag list's
	}
	if !bind(c, &req) {
		return
	}
	ch, err := s.curation.SaveTag(c.Request.Context(), c.Param("slug"), curation.TagInput{Label: req.Label, Description: req.Description}, req.Revision)
	if err != nil {
		curationError(c, "admin: save tag", err)
		return
	}
	c.JSON(http.StatusOK, withWarning(gin.H{"revision": ch.Revision}, ch.Warning))
}

func (s *Server) adminMergeTag(c *gin.Context) {
	var req struct {
		Into     string `json:"into"`
		Revision int    `json:"revision"`
	}
	if !bind(c, &req) {
		return
	}
	m, err := s.curation.MergeTag(c.Request.Context(), c.Param("slug"), req.Into, req.Revision, "web")
	if err != nil {
		curationError(c, "admin: merge tag", err)
		return
	}
	c.JSON(http.StatusOK, withWarning(gin.H{"revision": m.Revision, "posts": revisions(m.Posts)}, m.Warning))
}

func (s *Server) adminDeleteTag(c *gin.Context) {
	var req struct {
		Revision int `json:"revision"`
	}
	if !bind(c, &req) {
		return
	}
	ch, err := s.curation.DeleteTag(c.Request.Context(), c.Param("slug"), req.Revision)
	if err != nil {
		curationError(c, "admin: delete tag", err)
		return
	}
	c.JSON(http.StatusOK, withWarning(gin.H{"revision": ch.Revision}, ch.Warning))
}

func (s *Server) adminRetag(c *gin.Context) {
	var req struct {
		Changes []struct {
			Slug     string   `json:"slug"`
			Revision int      `json:"revision"`
			Tags     []string `json:"tags"`
		} `json:"changes"`
	}
	if !bind(c, &req) {
		return
	}
	changes := make([]store.TagChange, len(req.Changes))
	for i, ch := range req.Changes {
		changes[i] = store.TagChange{Slug: ch.Slug, Revision: ch.Revision, Tags: ch.Tags}
	}
	out, err := s.curation.SetPostTags(c.Request.Context(), changes, "web")
	if err != nil {
		curationError(c, "admin: retag", err)
		return
	}
	c.JSON(http.StatusOK, withWarning(gin.H{"posts": revisions(out.Posts)}, out.Warning))
}

// ── admin: series ─────────────────────────────────────────────────────────

func (s *Server) adminListSeries(c *gin.Context) {
	all, err := s.curation.Series(c.Request.Context())
	if err != nil {
		internalError(c, "admin: series", err)
		return
	}
	out := make([]adminSeriesJSON, len(all))
	for i, sr := range all {
		out[i] = s.toAdminSeries(sr)
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) adminGetSeries(c *gin.Context) {
	sr, err := s.curation.GetSeries(c.Request.Context(), c.Param("slug"))
	if err != nil {
		curationError(c, "admin: get series", err)
		return
	}
	c.JSON(http.StatusOK, s.toAdminSeries(sr))
}

func (s *Server) adminSaveSeries(c *gin.Context) {
	var req struct {
		Revision    int      `json:"revision"` // 0 creates
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Position    int      `json:"position"`
		Posts       []string `json:"posts"`
		Move        bool     `json:"move"`
	}
	if !bind(c, &req) {
		return
	}
	ch, err := s.curation.SaveSeries(c.Request.Context(), c.Param("slug"), curation.SeriesInput{
		Title: req.Title, Description: req.Description, Position: req.Position, Posts: req.Posts, Move: req.Move,
	}, req.Revision)
	if err != nil {
		curationError(c, "admin: save series", err)
		return
	}
	c.JSON(http.StatusOK, withWarning(gin.H{"revision": ch.Revision}, ch.Warning))
}

func (s *Server) adminDeleteSeries(c *gin.Context) {
	var req struct {
		Revision int `json:"revision"`
	}
	if !bind(c, &req) {
		return
	}
	ch, err := s.curation.DeleteSeries(c.Request.Context(), c.Param("slug"), req.Revision)
	if err != nil {
		curationError(c, "admin: delete series", err)
		return
	}
	c.JSON(http.StatusOK, withWarning(gin.H{"ok": true}, ch.Warning))
}

func (s *Server) adminSetPostSeries(c *gin.Context) {
	var req struct {
		Series *string `json:"series"` // null takes the post out of its series
		Part   int     `json:"part"`   // 0 or left out: the last part
		// Revision is the series' changed: the one the post goes into, or
		// for null, the one it leaves.
		Revision int `json:"revision"`
	}
	if !bind(c, &req) {
		return
	}
	series := ""
	if req.Series != nil {
		series = *req.Series
	}
	ctx := c.Request.Context()
	slug := c.Param("slug")
	pl, err := s.curation.SetPostSeries(ctx, slug, series, req.Part, req.Revision)
	if err != nil {
		curationError(c, "admin: set post series", err)
		return
	}
	out := gin.H{"series": nil}
	if pl.Place != nil {
		full, ok, err := s.curation.PlaceOf(ctx, slug)
		if err != nil {
			internalError(c, "admin: set post series", err)
			return
		}
		if ok {
			out["series"] = toPlace(full, true)
		}
	}
	c.JSON(http.StatusOK, withWarning(out, pl.Warning))
}

// ── admin: Start here ─────────────────────────────────────────────────────

func (s *Server) adminStartHere(c *gin.Context) {
	sh, err := s.curation.StartHere(c.Request.Context())
	if err != nil {
		internalError(c, "admin: start here", err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"revision": sh.Revision, "posts": s.adminParts(sh.Posts)})
}

func (s *Server) adminSetStartHere(c *gin.Context) {
	var req struct {
		Revision int      `json:"revision"`
		Posts    []string `json:"posts"`
	}
	if !bind(c, &req) {
		return
	}
	ch, err := s.curation.SetStartHere(c.Request.Context(), req.Posts, req.Revision)
	if err != nil {
		curationError(c, "admin: set start here", err)
		return
	}
	c.JSON(http.StatusOK, withWarning(gin.H{"revision": ch.Revision}, ch.Warning))
}
