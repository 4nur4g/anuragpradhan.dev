// Package frontmatter splits a post into its YAML header and markdown body.
package frontmatter

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"time"

	"go.yaml.in/yaml/v3"
)

// Meta is the YAML header of a post file.
type Meta struct {
	Slug        string     `yaml:"slug"`
	Title       string     `yaml:"title"`
	Description string     `yaml:"description"`
	Tags        []string   `yaml:"tags"`
	Status      string     `yaml:"status"`
	PublishedAt *time.Time `yaml:"published_at"`
	// Revision is the database revision the file was pulled at. The CLI
	// uses it to refuse overwriting edits made in the browser since.
	Revision int `yaml:"revision,omitempty"`
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// ValidSlug reports whether s is lowercase words joined by hyphens.
func ValidSlug(s string) bool { return slugPattern.MatchString(s) }

// ReservedSlug reports whether a post can't have this slug because an admin
// route sits where its URL would: PUT /admin/api/posts/tags is the bulk
// retag, so a post named "tags" could never be saved.
func ReservedSlug(s string) bool { return s == "tags" }

// Parse returns the header and the markdown body. The file must start with a
// `---` line and the header must end with another `---` line.
func Parse(raw []byte) (Meta, []byte, error) {
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	if !bytes.HasPrefix(raw, []byte("---\n")) {
		return Meta{}, nil, errors.New("missing frontmatter: file must start with ---")
	}
	rest := raw[len("---\n"):]

	end := bytes.Index(rest, []byte("\n---\n"))
	var header, body []byte
	switch {
	case end >= 0:
		header, body = rest[:end], rest[end+len("\n---\n"):]
	case bytes.HasSuffix(rest, []byte("\n---")):
		header = rest[:len(rest)-len("\n---")]
	default:
		return Meta{}, nil, errors.New("unterminated frontmatter: no closing ---")
	}

	var m Meta
	dec := yaml.NewDecoder(bytes.NewReader(header))
	dec.KnownFields(true) // a typo like `titel:` is an error, not a silent no-op
	if err := dec.Decode(&m); err != nil {
		return Meta{}, nil, fmt.Errorf("frontmatter: %w", err)
	}
	if m.Status == "" {
		m.Status = "draft"
	}
	return m, bytes.TrimLeft(body, "\n"), nil
}

// Validate checks the rules the database also enforces, so mistakes surface
// at publish time with a readable message.
func (m Meta) Validate() error {
	var errs []error
	switch {
	case !ValidSlug(m.Slug):
		errs = append(errs, fmt.Errorf("slug %q must be lowercase words joined by hyphens", m.Slug))
	case ReservedSlug(m.Slug):
		errs = append(errs, fmt.Errorf("slug %q is reserved; choose another", m.Slug))
	}
	if m.Title == "" {
		errs = append(errs, errors.New("title is required"))
	}
	switch m.Status {
	case "draft":
	case "published":
		if m.PublishedAt == nil {
			errs = append(errs, errors.New("published posts need published_at"))
		}
	default:
		errs = append(errs, fmt.Errorf("status %q must be draft or published", m.Status))
	}
	return errors.Join(errs...)
}

// Format writes a post file: the header Parse reads, then the body. Dates
// are written as plain dates, as an author would type them.
func Format(m Meta, body []byte) ([]byte, error) {
	header := struct {
		Slug        string     `yaml:"slug"`
		Title       string     `yaml:"title"`
		Description string     `yaml:"description,omitempty"`
		Tags        []string   `yaml:"tags,flow,omitempty"`
		Status      string     `yaml:"status"`
		PublishedAt *yaml.Node `yaml:"published_at,omitempty"`
		Revision    int        `yaml:"revision,omitempty"`
	}{m.Slug, m.Title, m.Description, m.Tags, m.Status, nil, m.Revision}
	if m.PublishedAt != nil {
		// Tagged as a timestamp, or the encoder quotes it as a string.
		header.PublishedAt = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: m.PublishedAt.UTC().Format(time.DateOnly)}
	}

	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(header); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	buf.WriteString("---\n\n")
	buf.Write(body)
	return buf.Bytes(), nil
}
