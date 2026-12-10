package frontmatter

import (
	"strings"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	raw := "---\nslug: hello-world\ntitle: Hello\ntags: [go, infra]\nstatus: published\npublished_at: 2026-09-12\n---\n\nBody here.\n"
	m, body, err := Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if m.Slug != "hello-world" || m.Title != "Hello" || len(m.Tags) != 2 {
		t.Errorf("meta = %+v", m)
	}
	if m.PublishedAt == nil || m.PublishedAt.Format("2006-01-02") != "2026-09-12" {
		t.Errorf("published_at = %v", m.PublishedAt)
	}
	if string(body) != "Body here.\n" {
		t.Errorf("body = %q", body)
	}
	if err := m.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

func TestParseDefaultsToDraft(t *testing.T) {
	m, _, err := Parse([]byte("---\ntitle: T\nslug: t\n---\nx"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Status != "draft" {
		t.Errorf("status = %q, want draft", m.Status)
	}
}

func TestParseHandlesCRLF(t *testing.T) {
	_, body, err := Parse([]byte("---\r\ntitle: T\r\n---\r\nline\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "line\n" {
		t.Errorf("body = %q", body)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"no frontmatter": "# Just markdown",
		"unterminated":   "---\ntitle: T\n",
		"typo'd field":   "---\ntitel: T\n---\n",
		"bad yaml":       "---\ntitle: [\n---\n",
	}
	for name, raw := range cases {
		if _, _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name, raw, want string
	}{
		{"bad slug", "---\nslug: Hello World\ntitle: T\n---\n", "slug"},
		{"no title", "---\nslug: ok\n---\n", "title"},
		{"published without date", "---\nslug: ok\ntitle: T\nstatus: published\n---\n", "published_at"},
		{"unknown status", "---\nslug: ok\ntitle: T\nstatus: live\n---\n", "status"},
	}
	for _, tc := range cases {
		m, _, err := Parse([]byte(tc.raw))
		if err != nil {
			t.Fatalf("%s: parse: %v", tc.name, err)
		}
		err = m.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want mention of %q", tc.name, err, tc.want)
		}
	}
}

func TestFormatRoundTrips(t *testing.T) {
	day := time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)
	m := Meta{Slug: "a-post", Title: "Colours: why they shift", Description: "It's \"complicated\"",
		Tags: []string{"go", "video"}, Status: "published", PublishedAt: &day, Revision: 7}
	out, err := Format(m, []byte("Body.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "\npublished_at: 2026-10-06\n") {
		t.Errorf("date not written as a plain date:\n%s", out)
	}
	got, body, err := Parse(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got.Title != m.Title || got.Description != m.Description || strings.Join(got.Tags, ",") != "go,video" ||
		got.Revision != 7 || !got.PublishedAt.Equal(day) || string(body) != "Body.\n" {
		t.Errorf("round trip = %+v, body %q\n%s", got, body, out)
	}
}

func TestReservedSlug(t *testing.T) {
	m := Meta{Slug: "tags", Title: "T", Status: "draft"}
	if err := m.Validate(); err == nil || !strings.Contains(err.Error(), "reserved") {
		t.Errorf("slug tags: %v, want it refused as reserved", err)
	}
	m.Slug = "tags-i-use"
	if err := m.Validate(); err != nil {
		t.Errorf("slug tags-i-use: %v", err)
	}
}
