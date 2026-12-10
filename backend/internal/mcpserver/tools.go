package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"path"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"anuragpradhan.dev/backend/internal/curation"
	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/oauth"
	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/safefetch"
	"anuragpradhan.dev/backend/internal/store"
)

const instructions = `Tools for writing and publishing posts on the anuragpradhan.dev blog, as its admin.

Never put customer names, logos, data, or screenshots of customer projects in a post.

Posts are markdown. Every post has a revision that goes up with each save. Read a post (get_post) before changing it, and pass the revision you read: a save is refused if the post changed since, so nobody's edit is lost. After a refusal, read the post again and redo the change.

save_post and edit_post keep a post's status. Saving a published post updates the live site at once, so be careful with published posts. A new post starts as a draft; publish_post makes it public, unpublish_post takes it back to a draft. There is no delete.

Images: add_image_from_url copies an image from a public https URL. For an image the user has on their own device, call request_image_upload and give them the link, then call get_image_upload once they say it's done. Both give a markdown snippet to put in the post.

Diagrams: a fenced code block with the language mermaid is drawn as a diagram, in the site's colours, light and dark. Text after "mermaid" on the opening fence is the caption, e.g. ` + "```mermaid How a patch is applied" + `. Saving draws new or changed diagrams; one that doesn't parse stays a code block, and the save's warning gives mermaid's error. If the warning says diagrams are queued, they're drawn in the background: don't save again for that; get_post shows a diagrams field until they're done, with mermaid's error for any that don't parse. A hand-drawn diagram the user made is an Excalidraw SVG export with "Embed scene" on, uploaded like any image; it's inverted for dark mode, so export on a transparent background.`

// addTools registers the blog's tools on srv.
func (s *Server) addTools(srv *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	mcp.AddTool(srv, &mcp.Tool{Name: "list_posts", Annotations: readOnly,
		Description: "List the blog's posts, drafts included: undated drafts first, then newest first."}, s.listPosts)
	mcp.AddTool(srv, &mcp.Tool{Name: "get_post", Annotations: readOnly,
		Description: "Read one post: its details, revision and full markdown."}, s.getPost)
	mcp.AddTool(srv, &mcp.Tool{Name: "save_post",
		Description: "Create a post (revision 0; it starts as a draft) or save changes to one. " +
			"Fields left out keep their current values. Keeps the post's status: saving a published post updates the live site at once."}, s.savePost)
	mcp.AddTool(srv, &mcp.Tool{Name: "edit_post",
		Description: "Change parts of a post's markdown by find and replace, without resending all of it. " +
			"Each old_text must occur exactly once unless replace_all is set. Edits apply in order, all or none. Keeps the post's status."}, s.editPost)
	mcp.AddTool(srv, &mcp.Tool{Name: "publish_post",
		Description: "Make a draft public. It goes live on published_at: today if not given and the post has no date yet. A future date schedules it."}, s.publishPost)
	mcp.AddTool(srv, &mcp.Tool{Name: "unpublish_post",
		Description: "Take a published post off the site, back to a draft. Its date is kept."}, s.unpublishPost)
	mcp.AddTool(srv, &mcp.Tool{Name: "request_image_upload",
		Description: "Make a one-time link (valid 10 minutes) where the user can upload an image from their device for a post. " +
			"Give them the link; when they say it's done, call get_image_upload."}, s.requestUpload)
	mcp.AddTool(srv, &mcp.Tool{Name: "get_image_upload", Annotations: readOnly,
		Description: "Check an upload link from request_image_upload. Once done, it gives the image's markdown to put in the post."}, s.getUpload)
	mcp.AddTool(srv, &mcp.Tool{Name: "add_image_from_url",
		Description: "Copy an image (PNG, JPEG, GIF, WebP or SVG, up to 10 MB) from a public https URL into a post's images. Gives the markdown to put in the post.",
		Annotations: &mcp.ToolAnnotations{OpenWorldHint: ptr(true)}}, s.addImageFromURL)
}

func ptr[T any](v T) *T { return &v }

// ── shapes ────────────────────────────────────────────────────────────────

type postInfo struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Status      string   `json:"status" jsonschema:"draft or published"`
	PublishedAt string   `json:"published_at,omitempty" jsonschema:"the date it goes or went live, YYYY-MM-DD"`
	Live        bool     `json:"live" jsonschema:"readers can see it now: published and its date has arrived"`
	Revision    int      `json:"revision"`
	EditedVia   string   `json:"edited_via" jsonschema:"what saved it last: cli, web (the site's editor) or mcp"`
	UpdatedAt   string   `json:"updated_at"`
	URL         string   `json:"url,omitempty" jsonschema:"where it is on the site; drafts show only to the signed-in admin"`
	// Diagrams is set by get_post and list_posts, only when not every
	// mermaid diagram in the post is drawn.
	Diagrams *diagramsInfo `json:"diagrams,omitempty" jsonschema:"only when some mermaid diagrams aren't drawn"`
	// Series is set by get_post and list_posts for a post in a series.
	Series *placeInfo `json:"series,omitempty" jsonschema:"the series it's part of, drafts counted"`
}

type diagramsInfo struct {
	Status   string     `json:"status" jsonschema:"drawing: queued, nothing to do but wait. errors: the diagrams in not_drawn don't parse and show as code; fix them. failed: the browser kept failing (error says why); saving the post again retries"`
	Error    string     `json:"error,omitempty"`
	NotDrawn []notDrawn `json:"not_drawn,omitempty"`
}

type notDrawn struct {
	Diagram string `json:"diagram" jsonschema:"how the diagram's source starts"`
	Error   string `json:"error"`
}

// diagrams describes a post's draw job for Claude; nil for no job.
func diagrams(j store.DiagramJob, ok bool) *diagramsInfo {
	switch {
	case !ok:
		return nil
	case j.Pending():
		return &diagramsInfo{Status: "drawing", Error: j.Error}
	case j.State == "failed":
		return &diagramsInfo{Status: "failed", Error: j.Error}
	}
	out := &diagramsInfo{Status: "errors"}
	for _, f := range j.Failures {
		out.NotDrawn = append(out.NotDrawn, notDrawn{Diagram: publishing.DiagramFailure{Source: f.Source}.Brief(), Error: f.Error})
	}
	return out
}

func (s *Server) info(p store.Post) postInfo {
	tags := p.Tags
	if tags == nil {
		tags = []string{}
	}
	out := postInfo{
		Slug: p.Slug, Title: p.Title, Description: p.Description, Tags: tags, Status: p.Status,
		Revision: p.Revision, EditedVia: p.EditedVia, UpdatedAt: p.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if p.PublishedAt != nil {
		out.PublishedAt = p.PublishedAt.UTC().Format(time.DateOnly)
		out.Live = p.Status == "published" && !p.PublishedAt.After(s.today())
	}
	if s.siteURL != "" {
		out.URL = s.siteURL + "/blog/" + p.Slug
	}
	return out
}

// today is the date on the author's calendar, stored as dates are: midnight UTC.
func (s *Server) today() time.Time {
	y, m, d := time.Now().In(s.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func parseDate(v string) (*time.Time, error) {
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(v))
	if err != nil {
		return nil, fmt.Errorf("published_at must be a date like 2026-10-06, not %q", v)
	}
	return &day, nil
}

type slugIn struct {
	Slug string `json:"slug" jsonschema:"the post's slug: lowercase words joined by hyphens"`
}

type revIn struct {
	Slug     string `json:"slug" jsonschema:"the post's slug"`
	Revision int    `json:"revision" jsonschema:"the revision you last read with get_post"`
}

type savedOut struct {
	Post    postInfo `json:"post"`
	Warning string   `json:"warning,omitempty"`
}

// ── reading ───────────────────────────────────────────────────────────────

type listIn struct {
	Status string `json:"status,omitempty" jsonschema:"only posts with this status: draft or published"`
}

type listOut struct {
	Posts []postInfo `json:"posts"`
}

func (s *Server) listPosts(ctx context.Context, _ *mcp.CallToolRequest, in listIn) (*mcp.CallToolResult, listOut, error) {
	if in.Status != "" && in.Status != "draft" && in.Status != "published" {
		return nil, listOut{}, errors.New("status must be draft or published")
	}
	posts, err := s.store.ListAll(ctx)
	if err != nil {
		return nil, listOut{}, err
	}
	jobs, err := s.store.DiagramJobs(ctx)
	if err != nil {
		return nil, listOut{}, err
	}
	var places map[string]curation.Place
	if s.curation != nil {
		if places, err = s.curation.Places(ctx); err != nil {
			return nil, listOut{}, err
		}
	}
	out := listOut{Posts: []postInfo{}}
	for _, p := range posts {
		if in.Status == "" || p.Status == in.Status {
			info := s.info(p)
			j, ok := jobs[p.Slug]
			info.Diagrams = diagrams(j, ok)
			if pl, ok := places[p.Slug]; ok {
				info.Series = placeOf(pl)
			}
			out.Posts = append(out.Posts, info)
		}
	}
	return nil, out, nil
}

type getOut struct {
	Post     postInfo `json:"post"`
	Markdown string   `json:"markdown"`
}

func (s *Server) getPost(ctx context.Context, _ *mcp.CallToolRequest, in slugIn) (*mcp.CallToolResult, getOut, error) {
	p, body, err := s.load(ctx, in.Slug)
	if err != nil {
		return nil, getOut{}, err
	}
	info := s.info(p)
	j, ok, err := s.store.DiagramJobFor(ctx, p.Slug)
	if err != nil {
		return nil, getOut{}, err
	}
	info.Diagrams = diagrams(j, ok)
	if s.curation != nil {
		pl, ok, err := s.curation.PlaceOf(ctx, p.Slug)
		if err != nil {
			return nil, getOut{}, err
		}
		if ok {
			info.Series = placeOf(pl)
		}
	}
	return nil, getOut{Post: info, Markdown: string(body)}, nil
}

// load reads a post's row and markdown.
func (s *Server) load(ctx context.Context, slug string) (store.Post, []byte, error) {
	p, err := s.store.GetAny(ctx, slug)
	if errors.Is(err, store.ErrNotFound) {
		return store.Post{}, nil, fmt.Errorf("there's no post with slug %q", slug)
	}
	if err != nil {
		return store.Post{}, nil, err
	}
	body, err := s.bucket.Get(ctx, p.R2Key)
	if err != nil {
		return store.Post{}, nil, fmt.Errorf("read %s's markdown: %w", slug, err)
	}
	return p, body, nil
}

// loadAt is load for a change: it refuses if the post moved past revision.
func (s *Server) loadAt(ctx context.Context, slug string, revision int) (store.Post, []byte, error) {
	if revision < 1 {
		return store.Post{}, nil, errors.New("revision is required: read the post with get_post first")
	}
	p, body, err := s.load(ctx, slug)
	if err != nil {
		return store.Post{}, nil, err
	}
	if p.Revision != revision {
		return store.Post{}, nil, staleError(slug, revision, p.Revision)
	}
	return p, body, nil
}

func staleError(slug string, loaded, now int) error {
	return fmt.Errorf("%s changed since you read it (you have revision %d, it's now %d). Read it again with get_post and redo the change", slug, loaded, now)
}

func metaOf(p store.Post) frontmatter.Meta {
	return frontmatter.Meta{Slug: p.Slug, Title: p.Title, Description: p.Description, Tags: p.Tags, Status: p.Status, PublishedAt: p.PublishedAt}
}

// ── writing ───────────────────────────────────────────────────────────────

// save writes through the same path as the site's editor and explains a
// refusal in words Claude can act on.
func (s *Server) save(ctx context.Context, meta frontmatter.Meta, body []byte, expected int) (savedOut, error) {
	saved, err := s.edit.Save(ctx, publishing.Draft{Meta: meta, Body: body}, expected, "mcp")
	var invalid *publishing.InvalidError
	switch {
	case errors.As(err, &invalid):
		return savedOut{}, errors.New(invalid.Error())
	case errors.Is(err, store.ErrConflict):
		cur, gerr := s.store.GetAny(ctx, meta.Slug)
		if gerr != nil {
			return savedOut{}, errors.New("the post changed while saving; read it again with get_post")
		}
		if expected == 0 {
			return savedOut{}, fmt.Errorf("a post with slug %q already exists (revision %d); read it with get_post to change it", meta.Slug, cur.Revision)
		}
		return savedOut{}, staleError(meta.Slug, expected, cur.Revision)
	case err != nil:
		return savedOut{}, err
	}
	p, err := s.store.GetAny(ctx, meta.Slug)
	if err != nil {
		return savedOut{}, err
	}
	// No editor is open to draw the post's diagrams, so they're drawn here.
	warnings := []string{saved.Warning, s.edit.DrawDiagrams(ctx, meta.Slug, body)}
	return savedOut{Post: s.info(p), Warning: strings.TrimSpace(strings.Join(warnings, "\n"))}, nil
}

type saveIn struct {
	Slug        string   `json:"slug" jsonschema:"the post's slug: lowercase words joined by hyphens; it becomes the URL and can't be changed later"`
	Revision    int      `json:"revision" jsonschema:"0 to create a new post; otherwise the revision you last read with get_post"`
	Title       *string  `json:"title,omitempty" jsonschema:"required for a new post"`
	Description *string  `json:"description,omitempty" jsonschema:"one sentence shown under the title and in link previews"`
	Tags        []string `json:"tags,omitempty"`
	PublishedAt *string  `json:"published_at,omitempty" jsonschema:"YYYY-MM-DD; for a draft, the date it will go live once published"`
	Markdown    *string  `json:"markdown,omitempty" jsonschema:"the whole post body in markdown, without frontmatter; required for a new post"`
}

func (s *Server) savePost(ctx context.Context, _ *mcp.CallToolRequest, in saveIn) (*mcp.CallToolResult, savedOut, error) {
	var (
		meta frontmatter.Meta
		body []byte
	)
	switch {
	case in.Revision < 0:
		return nil, savedOut{}, errors.New("revision must be 0 or more")
	case in.Revision == 0:
		if in.Title == nil || in.Markdown == nil {
			return nil, savedOut{}, errors.New("a new post needs a title and markdown")
		}
		meta = frontmatter.Meta{Slug: in.Slug, Status: "draft"}
	default:
		p, b, err := s.loadAt(ctx, in.Slug, in.Revision)
		if err != nil {
			return nil, savedOut{}, err
		}
		meta, body = metaOf(p), b
	}

	if in.Title != nil {
		meta.Title = strings.TrimSpace(*in.Title)
	}
	if in.Description != nil {
		meta.Description = strings.TrimSpace(*in.Description)
	}
	if in.Tags != nil {
		meta.Tags = cleanTags(in.Tags)
	}
	if in.PublishedAt != nil {
		if *in.PublishedAt == "" {
			meta.PublishedAt = nil
		} else {
			day, err := parseDate(*in.PublishedAt)
			if err != nil {
				return nil, savedOut{}, err
			}
			meta.PublishedAt = day
		}
	}
	if in.Markdown != nil {
		body = []byte(*in.Markdown)
	}
	out, err := s.save(ctx, meta, body, in.Revision)
	return nil, out, err
}

type textEdit struct {
	OldText    string `json:"old_text" jsonschema:"exact text to find in the markdown, including whitespace"`
	NewText    string `json:"new_text" jsonschema:"what to put in its place; empty deletes it"`
	ReplaceAll bool   `json:"replace_all,omitempty" jsonschema:"replace every occurrence instead of requiring exactly one"`
}

type editIn struct {
	Slug     string     `json:"slug" jsonschema:"the post's slug"`
	Revision int        `json:"revision" jsonschema:"the revision you last read with get_post"`
	Edits    []textEdit `json:"edits" jsonschema:"applied in order, each to the result of the one before"`
}

func (s *Server) editPost(ctx context.Context, _ *mcp.CallToolRequest, in editIn) (*mcp.CallToolResult, savedOut, error) {
	if len(in.Edits) == 0 {
		return nil, savedOut{}, errors.New("give at least one edit")
	}
	p, body, err := s.loadAt(ctx, in.Slug, in.Revision)
	if err != nil {
		return nil, savedOut{}, err
	}
	text, err := applyEdits(string(body), in.Edits)
	if err != nil {
		return nil, savedOut{}, err
	}
	out, err := s.save(ctx, metaOf(p), []byte(text), in.Revision)
	return nil, out, err
}

// applyEdits applies find-and-replace edits in order, all or none.
func applyEdits(text string, edits []textEdit) (string, error) {
	for i, e := range edits {
		if e.OldText == "" {
			return "", fmt.Errorf("edit %d: old_text is empty", i+1)
		}
		n := strings.Count(text, e.OldText)
		switch {
		case n == 0:
			return "", fmt.Errorf("edit %d: old_text isn't in the post (nothing was changed)", i+1)
		case n > 1 && !e.ReplaceAll:
			return "", fmt.Errorf("edit %d: old_text occurs %d times; add more context to make it unique, or set replace_all (nothing was changed)", i+1, n)
		}
		text = strings.ReplaceAll(text, e.OldText, e.NewText)
	}
	return text, nil
}

type publishIn struct {
	Slug        string `json:"slug" jsonschema:"the post's slug"`
	Revision    int    `json:"revision" jsonschema:"the revision you last read with get_post"`
	PublishedAt string `json:"published_at,omitempty" jsonschema:"YYYY-MM-DD to go live on; defaults to the post's date, or today if it has none"`
}

func (s *Server) publishPost(ctx context.Context, _ *mcp.CallToolRequest, in publishIn) (*mcp.CallToolResult, savedOut, error) {
	p, body, err := s.loadAt(ctx, in.Slug, in.Revision)
	if err != nil {
		return nil, savedOut{}, err
	}
	meta := metaOf(p)
	if p.Status == "published" && in.PublishedAt == "" {
		return nil, savedOut{}, fmt.Errorf("%s is already published; to change its date, pass published_at", p.Slug)
	}
	meta.Status = "published"
	switch {
	case in.PublishedAt != "":
		if meta.PublishedAt, err = parseDate(in.PublishedAt); err != nil {
			return nil, savedOut{}, err
		}
	case meta.PublishedAt == nil:
		today := s.today()
		meta.PublishedAt = &today
	}
	out, err := s.save(ctx, meta, body, in.Revision)
	return nil, out, err
}

func (s *Server) unpublishPost(ctx context.Context, _ *mcp.CallToolRequest, in revIn) (*mcp.CallToolResult, savedOut, error) {
	p, body, err := s.loadAt(ctx, in.Slug, in.Revision)
	if err != nil {
		return nil, savedOut{}, err
	}
	if p.Status != "published" {
		return nil, savedOut{}, fmt.Errorf("%s is already a draft", p.Slug)
	}
	meta := metaOf(p)
	meta.Status = "draft"
	out, err := s.save(ctx, meta, body, in.Revision)
	return nil, out, err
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

// ── images ────────────────────────────────────────────────────────────────

type imageOut struct {
	Ref      string `json:"ref" jsonschema:"the image's name as the post refers to it"`
	Markdown string `json:"markdown" jsonschema:"put this in the post where the image goes; replace the alt text"`
}

func imageResult(ref string) imageOut {
	return imageOut{Ref: ref, Markdown: "![Describe the image](" + ref + ")"}
}

// UploadTTL is how long an upload link works.
const UploadTTL = 10 * time.Minute

type uploadOut struct {
	UploadID  string `json:"upload_id" jsonschema:"pass to get_image_upload"`
	URL       string `json:"url" jsonschema:"give this to the user to open"`
	ExpiresAt string `json:"expires_at"`
	Curl      string `json:"curl" jsonschema:"the same upload from a terminal"`
}

func (s *Server) requestUpload(ctx context.Context, _ *mcp.CallToolRequest, in slugIn) (*mcp.CallToolResult, uploadOut, error) {
	if !frontmatter.ValidSlug(in.Slug) {
		return nil, uploadOut{}, fmt.Errorf("slug %q must be lowercase words joined by hyphens", in.Slug)
	}
	token := oauth.NewSecret("bupl_")
	expires := time.Now().Add(UploadTTL)
	if err := s.store.PutSecret(ctx, oauth.Hash(token), store.Secret{Kind: store.SecretUpload, Slug: in.Slug, ExpiresAt: expires}); err != nil {
		return nil, uploadOut{}, err
	}
	url := s.baseURL + "/upload/" + token
	return nil, uploadOut{
		UploadID:  token,
		URL:       url,
		ExpiresAt: expires.UTC().Format(time.RFC3339),
		Curl:      "curl -F file=@image.png " + url,
	}, nil
}

type uploadIn struct {
	UploadID string `json:"upload_id" jsonschema:"from request_image_upload"`
}

type uploadStatusOut struct {
	Status   string `json:"status" jsonschema:"waiting (not uploaded yet), done, or expired"`
	Ref      string `json:"ref,omitempty"`
	Slug     string `json:"slug,omitempty"`
	Markdown string `json:"markdown,omitempty"`
}

func (s *Server) getUpload(ctx context.Context, _ *mcp.CallToolRequest, in uploadIn) (*mcp.CallToolResult, uploadStatusOut, error) {
	sec, err := s.store.GetSecret(ctx, oauth.Hash(in.UploadID), store.SecretUpload)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, uploadStatusOut{Status: "expired"}, nil
	case err != nil:
		return nil, uploadStatusOut{}, err
	case sec.UsedAt == nil:
		return nil, uploadStatusOut{Status: "waiting", Slug: sec.Slug}, nil
	}
	img := imageResult(sec.Result)
	return nil, uploadStatusOut{Status: "done", Slug: sec.Slug, Ref: img.Ref, Markdown: img.Markdown}, nil
}

type fromURLIn struct {
	Slug     string `json:"slug" jsonschema:"the post the image is for"`
	URL      string `json:"url" jsonschema:"a public https URL of the image itself"`
	Filename string `json:"filename,omitempty" jsonschema:"a readable name such as gamma-curves.png; defaults to the URL's"`
}

var imageExt = map[string]string{
	"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp", "image/svg+xml": ".svg",
}

func (s *Server) addImageFromURL(ctx context.Context, _ *mcp.CallToolRequest, in fromURLIn) (*mcp.CallToolResult, imageOut, error) {
	if !frontmatter.ValidSlug(in.Slug) {
		return nil, imageOut{}, fmt.Errorf("slug %q must be lowercase words joined by hyphens", in.Slug)
	}
	res, err := s.fetch.Get(ctx, in.URL, publishing.MaxImageBytes)
	switch {
	case errors.Is(err, safefetch.ErrTooBig):
		return nil, imageOut{}, fmt.Errorf("the image is over %d MB", publishing.MaxImageBytes>>20)
	case err != nil:
		return nil, imageOut{}, fmt.Errorf("couldn't fetch the image: %w", err)
	}
	name := in.Filename
	if name == "" {
		name = path.Base(res.URL.Path)
	}
	// Name it by what was actually served when the name doesn't say.
	if mt, _, err := mime.ParseMediaType(res.ContentType); err == nil {
		if ext, ok := imageExt[mt]; ok && publishing.ContentType(name) != mt {
			name = strings.TrimSuffix(name, path.Ext(name)) + ext
		}
	}
	ref, err := s.pub.UploadImage(ctx, in.Slug, name, res.Body)
	if err != nil {
		return nil, imageOut{}, err
	}
	return nil, imageResult(ref), nil
}
