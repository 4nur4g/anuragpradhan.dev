package publishing

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"anuragpradhan.dev/backend/internal/frontmatter"
	"anuragpradhan.dev/backend/internal/render"
)

// MaxDiagramSource caps one mermaid block's source.
const MaxDiagramSource = 64 << 10

// MissingDiagrams lists the mermaid blocks in a post's body that have no
// stored drawing yet, each once, in order.
func (p *Publisher) MissingDiagrams(ctx context.Context, slug string, body []byte) ([]string, error) {
	if !frontmatter.ValidSlug(slug) {
		return nil, &InvalidError{fmt.Errorf("slug %q must be lowercase words joined by hyphens", slug)}
	}
	missing := []string{}
	for _, src := range render.MermaidBlocks(body) {
		ok, err := p.Bucket.Exists(ctx, render.DiagramKey(slug, src))
		if err != nil {
			return nil, err
		}
		if !ok {
			missing = append(missing, src)
		}
	}
	return missing, nil
}

// PutDiagram stores one diagram's drawings, light and dark, under the key
// its source gives. Both are cleaned first (render.CleanSVG); one that
// fails is refused, and the diagram stays a code block.
func (p *Publisher) PutDiagram(ctx context.Context, slug, source, light, dark string) error {
	if !frontmatter.ValidSlug(slug) {
		return &InvalidError{fmt.Errorf("slug %q must be lowercase words joined by hyphens", slug)}
	}
	if strings.TrimSpace(source) == "" || len(source) > MaxDiagramSource {
		return &InvalidError{fmt.Errorf("a diagram's source must be 1 byte to %d KB", MaxDiagramSource>>10)}
	}
	var d render.Diagram
	var err error
	if d.Light, err = render.CleanSVG(light); err != nil {
		return &InvalidError{fmt.Errorf("light drawing: %w", err)}
	}
	if d.Dark, err = render.CleanSVG(dark); err != nil {
		return &InvalidError{fmt.Errorf("dark drawing: %w", err)}
	}
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return p.Bucket.Put(ctx, render.DiagramKey(slug, source), "application/json", data)
}
