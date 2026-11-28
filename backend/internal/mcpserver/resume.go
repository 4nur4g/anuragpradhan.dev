package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"anuragpradhan.dev/backend/internal/resume"
	"anuragpradhan.dev/backend/internal/store"
)

// The resume tools edit the resume as the site's /admin/resume does,
// through the same internal/resume service: the same checks, revision lock,
// publish, cache purge and PDF print.

const resumeInstructions = `

The resume (anuragpradhan.dev/resume and resume.pdf) has a working draft and published versions. get_resume reads the draft and its revision; update_resume replaces the whole draft (send the full resume back, changed) and readers see nothing until publish_resume. Publishing prints a fresh resume.pdf. A bullet is one string and may use inline markdown: **bold**, *italic*, [text](https://link). A role with "draft": true is hidden from readers. list_resume_versions and restore_resume_version undo a bad publish: restoring publishes the old version again as the newest.`

func (s *Server) addResumeTools(srv *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(srv, &mcp.Tool{Name: "get_resume", Annotations: readOnly,
		Description: "Read the resume: the working draft with its revision (pass it to update_resume and publish_resume), " +
			"and which version readers see. With version, read that published version instead."}, s.getResume)
	mcp.AddTool(srv, &mcp.Tool{Name: "update_resume",
		Description: "Replace the resume's draft with a whole resume (get_resume's, changed). Readers see nothing until publish_resume. " +
			"Refused if the draft changed since the revision you read, or if the resume doesn't fit the schema."}, s.updateResume)
	mcp.AddTool(srv, &mcp.Tool{Name: "publish_resume",
		Description: "Publish the resume's draft: readers see it at once, and resume.pdf is printed again in the background."}, s.publishResume)
	mcp.AddTool(srv, &mcp.Tool{Name: "list_resume_versions", Annotations: readOnly,
		Description: "List the resume's published versions, newest (live) first, with how each one's PDF printed."}, s.listResumeVersions)
	mcp.AddTool(srv, &mcp.Tool{Name: "restore_resume_version",
		Description: "Publish an old version of the resume again, as the newest, and make it the draft. Replaces unpublished changes in the draft."}, s.restoreResumeVersion)
}

type resumeDraftOut struct {
	Revision           int           `json:"revision" jsonschema:"the draft's revision: pass it to update_resume, publish_resume and restore_resume_version"`
	UnpublishedChanges bool          `json:"unpublished_changes" jsonschema:"the draft differs from what readers see"`
	LiveVersion        int           `json:"live_version" jsonschema:"the published version readers see"`
	EditedVia          string        `json:"edited_via" jsonschema:"what saved the draft last: seed, web (the site's editor) or mcp"`
	UpdatedAt          string        `json:"updated_at"`
	Resume             resume.Resume `json:"resume"`
}

type resumeVersionOut struct {
	Version      int            `json:"version"`
	PublishedAt  string         `json:"published_at"`
	PublishedVia string         `json:"published_via" jsonschema:"seed, web or mcp"`
	PDF          string         `json:"pdf" jsonschema:"how its PDF printed: none, pending, ready or failed"`
	PDFPages     int            `json:"pdf_pages,omitempty"`
	PDFError     string         `json:"pdf_error,omitempty"`
	Resume       *resume.Resume `json:"resume,omitempty"`
}

func versionOut(v resume.Version) resumeVersionOut {
	return resumeVersionOut{
		Version: v.Version, PublishedAt: v.PublishedAt.UTC().Format(time.RFC3339), PublishedVia: v.PublishedVia,
		PDF: v.PDF.Status, PDFPages: v.PDF.Pages, PDFError: v.PDF.Error, Resume: v.Resume,
	}
}

type getResumeIn struct {
	Version int `json:"version,omitempty" jsonschema:"a published version to read instead of the draft"`
}

type getResumeOut struct {
	Draft   *resumeDraftOut   `json:"draft,omitempty"`
	Version *resumeVersionOut `json:"version,omitempty"`
}

func (s *Server) getResume(ctx context.Context, _ *mcp.CallToolRequest, in getResumeIn) (*mcp.CallToolResult, getResumeOut, error) {
	if in.Version > 0 {
		v, err := s.resume.Version(ctx, in.Version)
		if errors.Is(err, store.ErrNotFound) {
			return nil, getResumeOut{}, fmt.Errorf("there is no version %d; list_resume_versions lists them", in.Version)
		}
		if err != nil {
			return nil, getResumeOut{}, err
		}
		out := versionOut(v)
		return nil, getResumeOut{Version: &out}, nil
	}
	d, err := s.draftOut(ctx)
	return nil, getResumeOut{Draft: d}, err
}

func (s *Server) draftOut(ctx context.Context) (*resumeDraftOut, error) {
	d, err := s.resume.Draft(ctx)
	if err != nil {
		return nil, err
	}
	live, err := s.resume.Latest(ctx)
	if err != nil {
		return nil, err
	}
	return &resumeDraftOut{
		Revision: d.Revision, UnpublishedChanges: d.Revision != d.PublishedRevision, LiveVersion: live.Version,
		EditedVia: d.EditedVia, UpdatedAt: d.UpdatedAt.UTC().Format(time.RFC3339), Resume: d.Resume,
	}, nil
}

type updateResumeIn struct {
	Revision int           `json:"revision" jsonschema:"the draft revision you last read with get_resume"`
	Resume   resume.Resume `json:"resume" jsonschema:"the whole resume, as get_resume gave it, with your changes"`
}

type updateResumeOut struct {
	Revision int `json:"revision" jsonschema:"the draft's new revision"`
}

func (s *Server) updateResume(ctx context.Context, _ *mcp.CallToolRequest, in updateResumeIn) (*mcp.CallToolResult, updateResumeOut, error) {
	data, err := json.Marshal(in.Resume)
	if err != nil {
		return nil, updateResumeOut{}, err
	}
	rev, err := s.resume.SaveDraft(ctx, data, in.Revision, "mcp")
	if err != nil {
		return nil, updateResumeOut{}, s.resumeErr(ctx, err)
	}
	return nil, updateResumeOut{Revision: rev}, nil
}

type resumeRevIn struct {
	Revision int `json:"revision" jsonschema:"the draft revision you last read with get_resume"`
}

type publishedOut struct {
	Version  resumeVersionOut `json:"version" jsonschema:"the version readers now see"`
	Revision int              `json:"revision" jsonschema:"the draft's revision now"`
	Warning  string           `json:"warning,omitempty"`
}

func (s *Server) publishResume(ctx context.Context, _ *mcp.CallToolRequest, in resumeRevIn) (*mcp.CallToolResult, publishedOut, error) {
	p, err := s.resume.Publish(ctx, in.Revision, "mcp")
	if err != nil {
		return nil, publishedOut{}, s.resumeErr(ctx, err)
	}
	return nil, publishedOutOf(p), nil
}

type restoreIn struct {
	Version  int `json:"version" jsonschema:"the published version to restore"`
	Revision int `json:"revision" jsonschema:"the draft revision you last read with get_resume"`
}

func (s *Server) restoreResumeVersion(ctx context.Context, _ *mcp.CallToolRequest, in restoreIn) (*mcp.CallToolResult, publishedOut, error) {
	p, err := s.resume.Restore(ctx, in.Version, in.Revision, "mcp")
	if errors.Is(err, store.ErrNotFound) {
		return nil, publishedOut{}, fmt.Errorf("there is no version %d; list_resume_versions lists them", in.Version)
	}
	if err != nil {
		return nil, publishedOut{}, s.resumeErr(ctx, err)
	}
	return nil, publishedOutOf(p), nil
}

func publishedOutOf(p resume.Published) publishedOut {
	v := versionOut(p.Version)
	v.Resume = nil
	return publishedOut{Version: v, Revision: p.DraftRevision, Warning: p.Warning}
}

type versionsOut struct {
	Versions []resumeVersionOut `json:"versions"`
}

func (s *Server) listResumeVersions(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, versionsOut, error) {
	vs, err := s.resume.Versions(ctx)
	if err != nil {
		return nil, versionsOut{}, err
	}
	out := versionsOut{Versions: make([]resumeVersionOut, len(vs))}
	for i, v := range vs {
		out.Versions[i] = versionOut(v)
	}
	return nil, out, nil
}

// resumeErr says what to do about a refused write.
func (s *Server) resumeErr(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, store.ErrConflict):
		if d, derr := s.resume.Draft(ctx); derr == nil {
			return fmt.Errorf("the draft changed since you read it (now revision %d): read it again with get_resume and redo the change", d.Revision)
		}
		return errors.New("the draft changed since you read it: read it again with get_resume and redo the change")
	case errors.Is(err, store.ErrUnchanged):
		return errors.New("nothing to publish: readers already see this draft")
	}
	return err // an *resume.InvalidError says what's wrong
}
