package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"anuragpradhan.dev/backend/internal/publishing"
	"anuragpradhan.dev/backend/internal/storage"
)

const excalidrawInstructions = `

Excalidraw: draw_excalidraw makes a hand-drawn-style drawing from Excalidraw elements and gives back its markdown snippet and a picture of it. Look at the picture and fix overlaps or cut-off text before putting the snippet in the post. Use mermaid for flows, sequences and state machines, which it lays out itself; use Excalidraw for free-form pictures where placement matters: architecture sketches, boxes in boxes, annotated diagrams. To change a drawing, read it with get_excalidraw, edit the elements, and draw it again under the same name, then replace the old snippet in the post with the new one.`

// excalidrawElements is the tool's description of the element format.
const excalidrawElements = `Excalidraw elements, in its skeleton format. Coordinates are pixels, x right and y down; leave 40+ px between shapes.
- Shapes: {"type":"rectangle"|"ellipse"|"diamond","id":"api","x":0,"y":0,"width":180,"height":80,"label":{"text":"API"}}. Optional: "backgroundColor" ("#a5d8ff" blue, "#b2f2bb" green, "#ffec99" yellow, "#ffc9c9" red, "#e9ecef" grey), "strokeColor", "strokeStyle" ("dashed"), "roundness" ({"type":3} for rounded corners).
- Arrows and lines: {"type":"arrow","x":180,"y":40,"width":140,"height":0,"start":{"id":"api"},"end":{"id":"db"},"label":{"text":"reads"}}. start and end bind to shapes by id; x, y, width and height give the line's start and extent. "endArrowhead": null for none, "startArrowhead": "arrow" for both ends. "type":"line" has no arrowheads. Bent lines: "points":[[0,0],[60,0],[60,80]] relative to x, y.
- Text: {"type":"text","x":0,"y":200,"text":"A note","fontSize":20}. fontFamily: 5 hand-drawn (default), 6 plain, 8 code.
- Frames group shapes under a title: {"type":"frame","children":["api","db"],"name":"Railway"}. Without x, y, width and height a frame fits itself around its children; a frame hides the parts of its children outside it. A dashed rectangle ("strokeStyle":"dashed") is a grouping box that arrows can attach to.
Give each shape an id when an arrow or frame refers to it. Text wraps only where you put \n.`

type drawExcalidrawIn struct {
	Slug     string           `json:"slug" jsonschema:"the post the drawing is for"`
	Name     string           `json:"name" jsonschema:"the drawing's name: lowercase words joined by hyphens, e.g. site-architecture. Drawing again under the same name makes a new version"`
	Elements []map[string]any `json:"elements" jsonschema:"the drawing's elements; see the tool description"`
}

type drawExcalidrawOut struct {
	Ref      string `json:"ref" jsonschema:"the image's name as the post refers to it"`
	Markdown string `json:"markdown" jsonschema:"put this in the post where the drawing goes; replace the alt text with a description of the drawing"`
}

type getExcalidrawIn struct {
	Slug string `json:"slug"`
	Name string `json:"name" jsonschema:"the name it was drawn under"`
}

type getExcalidrawOut struct {
	Elements []map[string]any `json:"elements" jsonschema:"as last drawn"`
	Ref      string           `json:"ref" jsonschema:"the image the latest version made"`
}

func (s *Server) addExcalidrawTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{Name: "draw_excalidraw",
		Description: "Make a hand-drawn-style drawing for a post from Excalidraw elements. Returns the markdown to put in the post, and a picture of the drawing to check. " +
			"Readers see it as an image (inverted on a dark page), and it opens in Excalidraw for hand edits. " + excalidrawElements}, s.drawExcalidraw)
	mcp.AddTool(srv, &mcp.Tool{Name: "get_excalidraw", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
		Description: "Read the elements of a drawing made with draw_excalidraw, to change and draw it again."}, s.getExcalidraw)
}

func (s *Server) drawExcalidraw(ctx context.Context, _ *mcp.CallToolRequest, in drawExcalidrawIn) (*mcp.CallToolResult, drawExcalidrawOut, error) {
	if _, err := s.store.GetAny(ctx, in.Slug); err != nil {
		return nil, drawExcalidrawOut{}, fmt.Errorf("there's no post with slug %q; save it first", in.Slug)
	}
	elements, err := json.Marshal(in.Elements)
	if err != nil {
		return nil, drawExcalidrawOut{}, err
	}
	sk, err := s.sketch.Excalidraw(ctx, in.Slug, in.Name, elements)
	var invalid *publishing.InvalidError
	if errors.As(err, &invalid) {
		return nil, drawExcalidrawOut{}, errors.New(invalid.Error())
	}
	if err != nil {
		return nil, drawExcalidrawOut{}, err
	}
	img := imageResult(sk.Ref)
	out := drawExcalidrawOut{Ref: img.Ref, Markdown: img.Markdown}
	// Not json.Marshal: it would write the & in the image's link as \u0026.
	var text strings.Builder
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(out)
	return &mcp.CallToolResult{Content: []mcp.Content{
		&mcp.TextContent{Text: strings.TrimSpace(text.String())},
		&mcp.ImageContent{Data: sk.PNG, MIMEType: "image/png"},
	}}, out, nil
}

func (s *Server) getExcalidraw(ctx context.Context, _ *mcp.CallToolRequest, in getExcalidrawIn) (*mcp.CallToolResult, getExcalidrawOut, error) {
	sc, err := s.pub.GetExcalidraw(ctx, in.Slug, in.Name)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, getExcalidrawOut{}, fmt.Errorf("%s has no drawing named %q made with draw_excalidraw", in.Slug, in.Name)
	}
	if err != nil {
		return nil, getExcalidrawOut{}, err
	}
	out := getExcalidrawOut{Ref: sc.Ref}
	if err := json.Unmarshal(sc.Elements, &out.Elements); err != nil {
		return nil, getExcalidrawOut{}, err
	}
	return nil, out, nil
}
