package store

import (
	"strings"
	"testing"
)

func TestUnknownTags(t *testing.T) {
	list := []string{"go", "realtime"}
	for _, c := range []struct {
		name                    string
		list, current, proposed []string
		unknown                 string
	}{
		{"no list enforces nothing", nil, nil, []string{"anything"}, ""},
		{"listed tags", list, nil, []string{"realtime", "go"}, ""},
		{"a tag the post carries", list, []string{"legacy"}, []string{"go", "legacy"}, ""},
		{"a new unlisted tag", list, []string{"legacy"}, []string{"legacy", "new", "newer", "new"}, "new,newer"},
	} {
		e := UnknownTags("p", c.list, c.current, c.proposed)
		got := ""
		if e != nil {
			got = strings.Join(e.Unknown, ",")
		}
		if got != c.unknown {
			t.Errorf("%s: unknown = %q, want %q", c.name, got, c.unknown)
		}
	}
	msg := UnknownTags("my-post", []string{"realtime", "go"}, nil, []string{"x"}).Error()
	if msg != `my-post: tag "x" not on the tag list. Use tags from the list (go, realtime), or add a new tag to the list first` {
		t.Errorf("message = %q", msg)
	}
}
