package mcpserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"anuragpradhan.dev/backend/internal/curation"
	"anuragpradhan.dev/backend/internal/store"
)

// The curation tools mirror the admin API's curation routes one to one
// (internal/api/curation.go), through the same internal/curation service:
// the same rules, revision checks and cache purges.

const curationInstructions = `

Curation arranges posts for readers in three ways. Each has a revision: pass the one you last read, and after a refusal read again and redo the change.
- Tags: a managed list (list_tags). A post may only be given tags on the list; save_post refuses others and names the valid ones. Two or three tags a post is plenty. Only add a tag to the list (save_tag) when the user asks. merge_tag folds one tag into another; set_post_tags retags many posts at once.
- Series: posts meant to be read in order (list_series, get_series). A post is in at most one series. save_series replaces a whole series; set_post_series adds, moves or removes one post.
- Start here: the homepage's 1 to 6 posts for a new reader, 4 or 5 is best (get_start_here, set_start_here).
Readers only see published posts in all three: a draft keeps its place but is hidden, and a series is renumbered around it.`

func (s *Server) addCurationTools(srv *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	destructive := &mcp.ToolAnnotations{DestructiveHint: ptr(true)}

	mcp.AddTool(srv, &mcp.Tool{Name: "list_tags", Annotations: readOnly,
		Description: "List the managed tag list with how many posts carry each tag, the list's revision, and tags posts still carry that aren't on the list."}, s.listTags)
	mcp.AddTool(srv, &mcp.Tool{Name: "save_tag",
		Description: "Add a tag to the list, or change a tag's label and description. Needs the list's revision from list_tags."}, s.saveTag)
	mcp.AddTool(srv, &mcp.Tool{Name: "merge_tag", Annotations: destructive,
		Description: "Move every post from one tag to another, then delete the first tag. The posts changed move on a revision."}, s.mergeTag)
	mcp.AddTool(srv, &mcp.Tool{Name: "delete_tag", Annotations: destructive,
		Description: "Delete a tag from the list. Refused while any post carries it: merge it or retag those posts first."}, s.deleteTag)
	mcp.AddTool(srv, &mcp.Tool{Name: "set_post_tags",
		Description: "Retag many posts at once, all or none: each change replaces one post's tags and carries the revision you read it at. Refused as a whole if any post changed since."}, s.setPostTags)

	mcp.AddTool(srv, &mcp.Tool{Name: "list_series", Annotations: readOnly,
		Description: "List every series in homepage order, with its parts (drafts included and marked) and revision."}, s.listSeries)
	mcp.AddTool(srv, &mcp.Tool{Name: "get_series", Annotations: readOnly,
		Description: "Read one series: its details, parts in order and revision."}, s.getSeries)
	mcp.AddTool(srv, &mcp.Tool{Name: "save_series",
		Description: "Create a series (revision 0) or replace one whole: title, description, homepage position and its posts in order. " +
			"Refused if a post is already in another series, unless move is set."}, s.saveSeries)
	mcp.AddTool(srv, &mcp.Tool{Name: "delete_series", Annotations: destructive,
		Description: "Delete a series. Only the grouping goes; its posts are untouched."}, s.deleteSeries)
	mcp.AddTool(srv, &mcp.Tool{Name: "set_post_series",
		Description: "Put one post into a series as a given part (or the last), move it, or take it out with series empty. " +
			"revision is that series' revision: the one it goes into, or the one it leaves."}, s.setPostSeries)

	mcp.AddTool(srv, &mcp.Tool{Name: "get_start_here", Annotations: readOnly,
		Description: "Read the homepage's Start here list, in order, with its revision."}, s.getStartHere)
	mcp.AddTool(srv, &mcp.Tool{Name: "set_start_here",
		Description: "Replace the Start here list with 1 to 6 posts, in order (4 or 5 read best)."}, s.setStartHere)
}

// curationErr explains a refused change in words Claude can act on. what
// names the thing looked up, for a not-found.
func curationErr(err error, what string) error {
	var conflict *store.ConflictError
	switch {
	case errors.As(err, &conflict):
		return fmt.Errorf("%s. Read it again and redo the change", conflict.Msg)
	case errors.Is(err, store.ErrNotFound):
		return fmt.Errorf("there's no %s", what)
	}
	return err
}

// ── shapes ────────────────────────────────────────────────────────────────

type placeInfo struct {
	Series   string `json:"series" jsonschema:"the series' slug"`
	Title    string `json:"title" jsonschema:"the series' title"`
	Part     int    `json:"part"`
	Of       int    `json:"of" jsonschema:"how many parts, drafts included"`
	Revision int    `json:"revision" jsonschema:"the series' revision, for set_post_series and save_series"`
}

func placeOf(p curation.Place) *placeInfo {
	return &placeInfo{Series: p.Series, Title: p.Title, Part: p.Part, Of: p.Of, Revision: p.Revision}
}

type partInfo struct {
	Part     int    `json:"part"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Status   string `json:"status" jsonschema:"draft or published"`
	Live     bool   `json:"live" jsonschema:"readers can see it now; parts that aren't are hidden from them"`
	Revision int    `json:"revision" jsonschema:"the post's revision"`
}

func partsOf(in []store.Part) []partInfo {
	out := make([]partInfo, len(in))
	for i, p := range in {
		out[i] = partInfo{Part: p.Part, Slug: p.Slug, Title: p.Title, Status: p.Status, Live: p.Live, Revision: p.Revision}
	}
	return out
}

type changedOut struct {
	Revision int    `json:"revision,omitempty" jsonschema:"the new revision"`
	Warning  string `json:"warning,omitempty"`
}

type postRevision struct {
	Slug     string `json:"slug"`
	Revision int    `json:"revision" jsonschema:"the post's new revision"`
}

func postRevisions(in []store.PostRevision) []postRevision {
	out := make([]postRevision, len(in))
	for i, p := range in {
		out[i] = postRevision(p)
	}
	return out
}

// ── tags ──────────────────────────────────────────────────────────────────

type tagInfo struct {
	Slug        string `json:"slug"`
	Label       string `json:"label" jsonschema:"what readers see"`
	Description string `json:"description"`
	Posts       int    `json:"posts" jsonschema:"posts carrying it, drafts included"`
	Published   int    `json:"published" jsonschema:"of those, on the site"`
}

type unlistedInfo struct {
	Slug  string `json:"slug"`
	Posts int    `json:"posts"`
}

type listTagsOut struct {
	Revision int            `json:"revision" jsonschema:"the tag list's revision"`
	Tags     []tagInfo      `json:"tags"`
	Unlisted []unlistedInfo `json:"unlisted" jsonschema:"tags posts carry that aren't on the list; retag those posts"`
}

func (s *Server) listTags(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listTagsOut, error) {
	list, err := s.curation.Tags(ctx)
	if err != nil {
		return nil, listTagsOut{}, err
	}
	out := listTagsOut{Revision: list.Revision, Tags: []tagInfo{}, Unlisted: []unlistedInfo{}}
	for _, t := range list.Tags {
		out.Tags = append(out.Tags, tagInfo{t.Slug, t.Label, t.Description, t.Posts, t.Published})
	}
	for _, t := range list.Unlisted {
		out.Unlisted = append(out.Unlisted, unlistedInfo(t))
	}
	return nil, out, nil
}

type saveTagIn struct {
	Slug        string `json:"slug" jsonschema:"the tag: lowercase words joined by hyphens, e.g. real-time"`
	Label       string `json:"label" jsonschema:"what readers see, e.g. Real-time & concurrency"`
	Description string `json:"description,omitempty" jsonschema:"a sentence on what the tag covers"`
	Revision    int    `json:"revision" jsonschema:"the tag list's revision from list_tags"`
}

func (s *Server) saveTag(ctx context.Context, _ *mcp.CallToolRequest, in saveTagIn) (*mcp.CallToolResult, changedOut, error) {
	ch, err := s.curation.SaveTag(ctx, in.Slug, curation.TagInput{Label: in.Label, Description: in.Description}, in.Revision)
	if err != nil {
		return nil, changedOut{}, curationErr(err, "tag "+in.Slug)
	}
	return nil, changedOut(ch), nil
}

type mergeTagIn struct {
	Slug     string `json:"slug" jsonschema:"the tag to merge away"`
	Into     string `json:"into" jsonschema:"the tag its posts get instead; must be on the list"`
	Revision int    `json:"revision" jsonschema:"the tag list's revision from list_tags"`
}

type mergeTagOut struct {
	Revision int            `json:"revision" jsonschema:"the tag list's new revision"`
	Posts    []postRevision `json:"posts" jsonschema:"the posts retagged, at their new revisions"`
	Warning  string         `json:"warning,omitempty"`
}

func (s *Server) mergeTag(ctx context.Context, _ *mcp.CallToolRequest, in mergeTagIn) (*mcp.CallToolResult, mergeTagOut, error) {
	m, err := s.curation.MergeTag(ctx, in.Slug, in.Into, in.Revision, "mcp")
	if err != nil {
		return nil, mergeTagOut{}, curationErr(err, "tag "+in.Slug)
	}
	return nil, mergeTagOut{Revision: m.Revision, Posts: postRevisions(m.Posts), Warning: m.Warning}, nil
}

type deleteTagIn struct {
	Slug     string `json:"slug"`
	Revision int    `json:"revision" jsonschema:"the tag list's revision from list_tags"`
}

func (s *Server) deleteTag(ctx context.Context, _ *mcp.CallToolRequest, in deleteTagIn) (*mcp.CallToolResult, changedOut, error) {
	ch, err := s.curation.DeleteTag(ctx, in.Slug, in.Revision)
	if err != nil {
		return nil, changedOut{}, curationErr(err, "tag "+in.Slug)
	}
	return nil, changedOut(ch), nil
}

type tagChangeIn struct {
	Slug     string   `json:"slug" jsonschema:"the post"`
	Revision int      `json:"revision" jsonschema:"the post's revision you last read"`
	Tags     []string `json:"tags" jsonschema:"all of its tags afterwards"`
}

type setPostTagsIn struct {
	Changes []tagChangeIn `json:"changes"`
}

type setPostTagsOut struct {
	Posts   []postRevision `json:"posts"`
	Warning string         `json:"warning,omitempty"`
}

func (s *Server) setPostTags(ctx context.Context, _ *mcp.CallToolRequest, in setPostTagsIn) (*mcp.CallToolResult, setPostTagsOut, error) {
	changes := make([]store.TagChange, len(in.Changes))
	for i, c := range in.Changes {
		changes[i] = store.TagChange(c)
	}
	out, err := s.curation.SetPostTags(ctx, changes, "mcp")
	if err != nil {
		return nil, setPostTagsOut{}, curationErr(err, "such post")
	}
	return nil, setPostTagsOut{Posts: postRevisions(out.Posts), Warning: out.Warning}, nil
}

// ── series ────────────────────────────────────────────────────────────────

type seriesInfo struct {
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Position    int        `json:"position" jsonschema:"order on the homepage, low first"`
	Revision    int        `json:"revision"`
	Parts       []partInfo `json:"parts"`
}

func seriesOf(sr store.Series) seriesInfo {
	return seriesInfo{Slug: sr.Slug, Title: sr.Title, Description: sr.Description, Position: sr.Position, Revision: sr.Revision, Parts: partsOf(sr.Parts)}
}

type listSeriesOut struct {
	Series []seriesInfo `json:"series"`
}

func (s *Server) listSeries(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, listSeriesOut, error) {
	all, err := s.curation.Series(ctx)
	if err != nil {
		return nil, listSeriesOut{}, err
	}
	out := listSeriesOut{Series: []seriesInfo{}}
	for _, sr := range all {
		out.Series = append(out.Series, seriesOf(sr))
	}
	return nil, out, nil
}

func (s *Server) getSeries(ctx context.Context, _ *mcp.CallToolRequest, in slugIn) (*mcp.CallToolResult, seriesInfo, error) {
	sr, err := s.curation.GetSeries(ctx, in.Slug)
	if err != nil {
		return nil, seriesInfo{}, curationErr(err, fmt.Sprintf("series %q; list_series lists them", in.Slug))
	}
	return nil, seriesOf(sr), nil
}

type saveSeriesIn struct {
	Slug        string   `json:"slug" jsonschema:"the series: lowercase words joined by hyphens"`
	Revision    int      `json:"revision" jsonschema:"0 to create a series; otherwise the revision you last read"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Position    int      `json:"position,omitempty" jsonschema:"order on the homepage, low first"`
	Posts       []string `json:"posts" jsonschema:"the slugs of its posts, part 1 first"`
	Move        bool     `json:"move,omitempty" jsonschema:"take posts out of another series they're in, instead of refusing"`
}

func (s *Server) saveSeries(ctx context.Context, _ *mcp.CallToolRequest, in saveSeriesIn) (*mcp.CallToolResult, changedOut, error) {
	ch, err := s.curation.SaveSeries(ctx, in.Slug, curation.SeriesInput{
		Title: in.Title, Description: in.Description, Position: in.Position, Posts: in.Posts, Move: in.Move,
	}, in.Revision)
	if err != nil {
		return nil, changedOut{}, curationErr(err, fmt.Sprintf("series %q; create it with revision 0", in.Slug))
	}
	return nil, changedOut(ch), nil
}

type deleteSeriesIn struct {
	Slug     string `json:"slug"`
	Revision int    `json:"revision" jsonschema:"the series' revision you last read"`
}

func (s *Server) deleteSeries(ctx context.Context, _ *mcp.CallToolRequest, in deleteSeriesIn) (*mcp.CallToolResult, changedOut, error) {
	ch, err := s.curation.DeleteSeries(ctx, in.Slug, in.Revision)
	if err != nil {
		return nil, changedOut{}, curationErr(err, fmt.Sprintf("series %q", in.Slug))
	}
	return nil, changedOut(ch), nil
}

type setPostSeriesIn struct {
	Slug     string `json:"slug" jsonschema:"the post"`
	Series   string `json:"series" jsonschema:"the series to put it in; empty takes it out of its series"`
	Part     int    `json:"part,omitempty" jsonschema:"its part number, from 1; left out, it becomes the last part"`
	Revision int    `json:"revision" jsonschema:"the revision of the series it goes into, or for an empty series, of the one it leaves"`
}

type setPostSeriesOut struct {
	Series  *placeInfo `json:"series" jsonschema:"where the post is now; null for no series"`
	Warning string     `json:"warning,omitempty"`
}

func (s *Server) setPostSeries(ctx context.Context, _ *mcp.CallToolRequest, in setPostSeriesIn) (*mcp.CallToolResult, setPostSeriesOut, error) {
	pl, err := s.curation.SetPostSeries(ctx, in.Slug, in.Series, in.Part, in.Revision)
	if err != nil {
		return nil, setPostSeriesOut{}, curationErr(err, fmt.Sprintf("post %q", in.Slug))
	}
	out := setPostSeriesOut{Warning: pl.Warning}
	if pl.Place != nil {
		out.Series = placeOf(curation.Place{Place: *pl.Place})
	}
	return nil, out, nil
}

// ── Start here ────────────────────────────────────────────────────────────

type startHereOut struct {
	Revision int        `json:"revision"`
	Posts    []partInfo `json:"posts"`
}

func (s *Server) getStartHere(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, startHereOut, error) {
	sh, err := s.curation.StartHere(ctx)
	if err != nil {
		return nil, startHereOut{}, err
	}
	return nil, startHereOut{Revision: sh.Revision, Posts: partsOf(sh.Posts)}, nil
}

type setStartHereIn struct {
	Revision int      `json:"revision" jsonschema:"the list's revision from get_start_here"`
	Posts    []string `json:"posts" jsonschema:"1 to 6 post slugs, in order"`
}

func (s *Server) setStartHere(ctx context.Context, _ *mcp.CallToolRequest, in setStartHereIn) (*mcp.CallToolResult, changedOut, error) {
	ch, err := s.curation.SetStartHere(ctx, in.Posts, in.Revision)
	if err != nil {
		return nil, changedOut{}, curationErr(err, "Start here")
	}
	return nil, changedOut(ch), nil
}
